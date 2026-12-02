//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"context"
	"crypto/md5" //nolint:gosec // The historical Drive compatibility digest.
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
	"github.com/PaloMiku/miuno/internal/objectstorage"
	"github.com/PaloMiku/miuno/internal/storage"
	"github.com/jackc/pgx/v5"
)

// TestStorageTransitionsRejectIllegalMoves checks that every state change is
// conditional on the state it leaves, so a duplicated or out-of-order worker
// call cannot move a job backwards.
func TestStorageTransitionsRejectIllegalMoves(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 0)
	backend := files.Storage().ID()
	kind := "local"
	reserve := func(id string) {
		t.Helper()
		if err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
			FileID: id, BackendID: &backend, BackendKind: &kind,
			ObjectKeys: []string{id + "-key"}, PublicURLs: []string{files.Storage().URL(id + "-key")},
		}); err != nil {
			t.Fatal(err)
		}
	}

	reserve("future")
	if err := q.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{
		FileID: "future", FromState: "writing",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE drive_storage SET next_attempt = now() + interval '1 hour' WHERE file_id = 'future'`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.DriveStorageClaim(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a future job was claimed: %v", err)
	}

	reserve("write-once")
	if rows, err := q.DriveStorageMakeReady(ctx, "write-once"); err != nil || rows != 1 {
		t.Fatalf("the first publish is %d, %v", rows, err)
	}
	if rows, err := q.DriveStorageMakeReady(ctx, "write-once"); err != nil || rows != 0 {
		t.Fatalf("a second publish is %d, %v", rows, err)
	}
	// A compensation that runs after the commit succeeded must find nothing
	// to enqueue, because the row is no longer writing.
	if err := q.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{
		FileID: "write-once", FromState: "writing",
	}); err != nil {
		t.Fatal(err)
	}
	if entry, err := q.DriveStorageOfFile(ctx, "write-once"); err != nil || entry.State != "ready" {
		t.Fatalf("a late compensation enqueued a published row: %+v, %v", entry, err)
	}
	if rows, err := q.DriveStorageQuarantine(ctx, sqlc.DriveStorageQuarantineParams{
		FileID: "write-once", DelaySeconds: 1,
	}); err != nil || rows != 1 {
		t.Fatalf("the ready row was not quarantined: %d, %v", rows, err)
	}
	if rows, err := q.DriveStorageQuarantine(ctx, sqlc.DriveStorageQuarantineParams{
		FileID: "write-once", DelaySeconds: 1,
	}); err != nil || rows != 0 {
		t.Fatalf("a quarantined row was quarantined again: %d, %v", rows, err)
	}

	reserve("pending-only")
	if err := q.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{
		FileID: "pending-only", FromState: "writing",
	}); err != nil {
		t.Fatal(err)
	}
	if rows, err := q.DriveStorageQuarantine(ctx, sqlc.DriveStorageQuarantineParams{
		FileID: "pending-only", DelaySeconds: 1,
	}); err != nil || rows != 0 {
		t.Fatalf("a pending row was quarantined: %d, %v", rows, err)
	}
	reason := "manual"
	if err := q.DriveStorageRetain(ctx, sqlc.DriveStorageRetainParams{
		FileID: "pending-only", FromState: "ready", Reason: &reason,
	}); err != nil {
		t.Fatal(err)
	}
	entry, err := q.DriveStorageOfFile(ctx, "pending-only")
	if err != nil || entry.State != "pending" {
		t.Fatalf("an illegal retain changed the state: %+v, %v", entry, err)
	}

}

// TestOnlyOneWorkerClaimsAJob checks the lease: two transactions claim at the
// same time and only one receives the row.
func TestOnlyOneWorkerClaimsAJob(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 0)
	backend := files.Storage().ID()
	kind := "local"
	if err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
		FileID: "claim-race", BackendID: &backend, BackendKind: &kind,
		ObjectKeys: []string{"claim-key"}, PublicURLs: []string{files.Storage().URL("claim-key")},
	}); err != nil {
		t.Fatal(err)
	}
	if err := q.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{
		FileID: "claim-race", FromState: "writing",
	}); err != nil {
		t.Fatal(err)
	}

	var (
		start = make(chan struct{})
		wait  sync.WaitGroup
		mu    sync.Mutex
		held  int
	)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Errorf("begin: %v", err)
				return
			}
			defer tx.Rollback(ctx)
			<-start
			job, err := q.WithTx(tx).DriveStorageClaim(ctx)
			if errors.Is(err, pgx.ErrNoRows) {
				return
			}
			if err != nil {
				t.Errorf("claim: %v", err)
				return
			}
			if job.FileID != "claim-race" {
				t.Errorf("claimed %s", job.FileID)
			}
			mu.Lock()
			held++
			mu.Unlock()
			time.Sleep(100 * time.Millisecond)
		}()
	}
	close(start)
	wait.Wait()
	if held != 1 {
		t.Fatalf("%d transactions claimed the same job", held)
	}
}

// TestCrashAfterDeleteBeforeFinish checks that a worker which deleted the
// objects and stopped before recording the result is recovered by a later
// pass, because deleting an absent object is not a failure.
func TestCrashAfterDeleteBeforeFinish(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
	backend := files.Storage().ID()
	kind := "local"
	key := "crash-key"
	if err := files.Storage().Put(ctx, key, strings.NewReader("crash contents"), storage.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
		FileID: "crash-job", BackendID: &backend, BackendKind: &kind,
		ObjectKeys: []string{key}, PublicURLs: []string{files.Storage().URL(key)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := q.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{
		FileID: "crash-job", FromState: "writing",
	}); err != nil {
		t.Fatal(err)
	}
	// The first worker claims and removes the object, then dies before
	// DriveStorageFinish.
	job, err := q.DriveStorageClaim(ctx)
	if err != nil || job.FileID != "crash-job" {
		t.Fatalf("the first claim is %+v, %v", job, err)
	}
	if err := files.Storage().Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE drive_storage SET next_attempt = now() - interval '1 second' WHERE file_id = 'crash-job'`); err != nil {
		t.Fatal(err)
	}

	storageWorker(t, files, func() bool {
		entry, err := q.DriveStorageOfFile(ctx, "crash-job")
		return err == nil && entry.State == "deleted"
	})
	if objectExists(t, folder, key) {
		t.Fatalf("the object stayed after the recovered deletion")
	}
}

// TestRepairKeepsADerivativeThatAnotherRowStillNames checks key reuse: an old
// derivative is removed only when no other row names it.
func TestRepairKeepsADerivativeThatAnotherRowStillNames(t *testing.T) {
	ctx, _, q, files, _, folder := aStorageInstance(t, true, 0)
	path := filepath.Join(t.TempDir(), "shared.png")
	if err := os.WriteFile(path, aPicture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{Path: path, Name: "shared.png"})
	if err != nil {
		t.Fatal(err)
	}
	if file.ThumbnailAccessKey == nil {
		t.Fatalf("the picture has no thumbnail")
	}
	oldThumbnail := *file.ThumbnailAccessKey
	// A second row names the same object, as a copied row would.
	if err := q.DriveFileCreate(ctx, sqlc.DriveFileCreateParams{
		ID: "sharing-row", MD5: file.MD5, Name: "sharing.png", Type: "image/png", Size: file.Size,
		Properties: []byte("{}"), AccessKey: &oldThumbnail,
	}); err != nil {
		t.Fatal(err)
	}
	repaired, err := files.RepairDerivatives(ctx, file.ID)
	if err != nil || !repaired.Repaired {
		t.Fatalf("repair: %+v, %v", repaired, err)
	}
	if !objectExists(t, folder, oldThumbnail) {
		t.Fatalf("the repair removed a derivative that another row names")
	}
	// The row that names the key still exists; the repair must not have
	// changed it.
	sharing, err := q.DriveFileOfID(ctx, "sharing-row")
	if err != nil || sharing.AccessKey == nil || *sharing.AccessKey != oldThumbnail {
		t.Fatalf("the sharing row is %+v, %v", sharing, err)
	}
}

// TestLegacyLocalFolderChangeKeepsTheOldLocation checks that a configured
// previous folder is verified and bound without trusting the recorded URL.
func TestLegacyLocalFolderChangeKeepsTheOldLocation(t *testing.T) {
	ctx := context.Background()
	pool, q, folder := aBareStorage(t)
	oldFolder := t.TempDir()
	oldStore := storage.NewLocal(oldFolder, "")
	content := "historical local content"
	if err := oldStore.Put(ctx, "old-object", strings.NewReader(content), storage.Options{}); err != nil {
		t.Fatal(err)
	}
	key := "old-object"
	sum := md5.Sum([]byte(content))
	insertLegacyFile(t, ctx, q, "legacy-local", sum, content, true, "https://untrusted.example/files/old-object", &key)

	dbsettings.DriveSettings(t, ctx, pool, map[string]any{
		"driveFolder": folder, "drivePreviousFolders": []string{oldFolder},
	})
	files := drive.NewService(pool, q, &config.Config{URL: "https://files.example"}, nil)
	review, err := files.ReviewStorage(ctx, "", 10, false)
	if err != nil {
		t.Fatalf("review: %v", err)
	}
	if len(review.Items) != 1 || review.Items[0].Reason != "local_verified" || review.Backfilled != 0 {
		t.Fatalf("read-only review: %+v", review)
	}
	if _, err := q.DriveStorageOfFile(ctx, "legacy-local"); err == nil {
		t.Fatalf("the read-only review bound the file")
	}

	review, err = files.ReviewStorage(ctx, "", 10, true)
	if err != nil || review.Backfilled != 1 {
		t.Fatalf("backfill: %+v, %v", review, err)
	}
	location, err := q.DriveStorageOfFile(ctx, "legacy-local")
	if err != nil || location.State != "ready" || location.BackendID == nil || *location.BackendID != oldStore.ID() {
		t.Fatalf("the location is %+v, %v", location, err)
	}
	file, err := files.FindFile(ctx, "legacy-local")
	if err != nil || file == nil {
		t.Fatalf("find: %v", err)
	}
	data, err := files.ReadOriginal(ctx, file, 128)
	if err != nil || string(data) != content {
		t.Fatalf("read through the previous folder: %q, %v", data, err)
	}
}

// TestLegacyS3IsVerifiedFromTheConfiguredBucket checks S3 backfill: the
// configured bucket and key decide the location, never the recorded URL.
func TestLegacyS3IsVerifiedFromTheConfiguredBucket(t *testing.T) {
	endpoint := os.Getenv("MIUNO_STORAGE_TEST_S3")
	if !strings.HasPrefix(endpoint, "127.0.0.1:") {
		t.Skip("needs a disposable loopback S3 fixture")
	}
	ctx := context.Background()
	pool, q, folder := aBareStorage(t)
	currentBucket := s3BucketName("legacy-current")
	previousBucket := s3BucketName("legacy-previous")
	for _, bucket := range []string{currentBucket, previousBucket} {
		createBucket(t, ctx, endpoint, bucket)
	}
	previousStore, err := storage.NewS3(objectstorage.Config{
		Endpoint: endpoint, Region: "us-east-1", Bucket: previousBucket,
		AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	content := "historical S3 content"
	key := "legacy/s3-object"
	if err := previousStore.Put(ctx, key, strings.NewReader(content), storage.Options{}); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte(content))
	// The URL names the current bucket at a different key on purpose.
	insertLegacyFile(t, ctx, q, "legacy-s3", sum, content, false,
		"http://"+endpoint+"/"+currentBucket+"/not-the-key", &key)

	dbsettings.DriveSettings(t, ctx, pool, map[string]any{
		"driveFolder": folder,
		"drivePreviousS3": []any{map[string]any{
			"endpoint": endpoint, "region": "us-east-1", "bucket": previousBucket,
			"accessKey": "test", "secretKey": "test", "forcePathStyle": true,
		}},
	})
	files := drive.NewService(pool, q, &config.Config{URL: "https://files.example"}, nil)
	review, err := files.ReviewStorage(ctx, "", 10, false)
	if err != nil {
		t.Fatalf("review: %v", err)
	}
	if len(review.Items) != 1 || review.Items[0].Reason != "s3_verified" {
		t.Fatalf("review: %+v", review)
	}
	review, err = files.ReviewStorage(ctx, "", 10, true)
	if err != nil || review.Backfilled != 1 {
		t.Fatalf("backfill: %+v, %v", review, err)
	}
	location, err := q.DriveStorageOfFile(ctx, "legacy-s3")
	if err != nil || location.State != "ready" || location.BackendID == nil || *location.BackendID != previousStore.ID() {
		t.Fatalf("the location is %+v, %v", location, err)
	}
	file, err := files.FindFile(ctx, "legacy-s3")
	if err != nil || file == nil {
		t.Fatal(err)
	}
	data, err := files.ReadOriginal(ctx, file, 128)
	if err != nil || string(data) != content {
		t.Fatalf("read through the previous S3 bucket: %q, %v", data, err)
	}

	// An object that lives nowhere is never bound, even when a URL exists.
	missingKey := "legacy/absent"
	insertLegacyFile(t, ctx, q, "legacy-missing", sum, content, false,
		"http://"+endpoint+"/"+currentBucket+"/"+missingKey, &missingKey)
	review, err = files.ReviewStorage(ctx, "", 10, true)
	if err != nil || review.Backfilled != 0 {
		t.Fatalf("missing backfill: %+v, %v", review, err)
	}
	if _, err := q.DriveStorageOfFile(ctx, "legacy-missing"); err == nil {
		t.Fatalf("an absent object was bound from its URL")
	}
}

func aBareStorage(t *testing.T) (*db.Pool, *sqlc.Queries, string) {
	t.Helper()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	folder := t.TempDir()
	dbsettings.DriveStorage(t, context.Background(), pool, folder)
	return pool, sqlc.New(pool), folder
}

func insertLegacyFile(t *testing.T, ctx context.Context, q *sqlc.Queries, id string, sum [16]byte, content string, internal bool, url string, key *string) {
	t.Helper()
	if err := q.DriveFileCreate(ctx, sqlc.DriveFileCreateParams{
		ID: id, MD5: hex.EncodeToString(sum[:]), Name: id + ".bin", Type: "application/octet-stream",
		Size: int32(len(content)), Properties: []byte("{}"), StoredInternal: internal, URL: url, AccessKey: key,
	}); err != nil {
		t.Fatal(err)
	}
}

func createBucket(t *testing.T, ctx context.Context, endpoint, bucket string) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://"+endpoint+"/"+bucket, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create bucket %s: %d", bucket, res.StatusCode)
	}
}

func s3BucketName(prefix string) string {
	return fmt.Sprintf("miuno-%s-%d", prefix, time.Now().UnixNano())
}

func TestWorkerRetainsLegacyPendingAndQuarantinedObjects(t *testing.T) {
	ctx, _, q, files, _, folder := aStorageInstance(t, true, 1)
	backend, kind := files.Storage().ID(), "local"
	for _, id := range []string{"old-pending", "old-quarantine"} {
		if err := files.Storage().Put(ctx, id, strings.NewReader("fixture"), storage.Options{}); err != nil {
			t.Fatal(err)
		}
		if err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
			FileID: id, BackendID: &backend, BackendKind: &kind,
			ObjectKeys: []string{id}, PublicURLs: []string{files.Storage().URL(id)},
		}); err != nil {
			t.Fatal(err)
		}
		if n, err := q.DriveStorageMakeReady(ctx, id); err != nil || n != 1 {
			t.Fatalf("make ready: %d, %v", n, err)
		}
		if n, err := q.DriveStorageQuarantine(ctx, sqlc.DriveStorageQuarantineParams{
			FileID: id,
		}); err != nil || n != 1 {
			t.Fatalf("quarantine: %d, %v", n, err)
		}
		if id == "old-pending" {
			if err := q.DriveStorageFinish(ctx, sqlc.DriveStorageFinishParams{
				FileID: id, State: "pending",
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	storageWorker(t, files, func() bool {
		for _, id := range []string{"old-pending", "old-quarantine"} {
			row, err := q.DriveStorageOfFile(ctx, id)
			if err != nil || row.State != "retained" || row.LastError == nil || *row.LastError != "reclaim_origin_unverified" {
				return false
			}
		}
		return true
	})
	for _, id := range []string{"old-pending", "old-quarantine"} {
		if !objectExists(t, folder, id) {
			t.Fatalf("unverified object %s was deleted", id)
		}
	}
}
