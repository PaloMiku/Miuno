//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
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
	"github.com/PaloMiku/miuno/internal/mid"
)

func aStoredFile(t *testing.T, ctx context.Context, files *drive.Service, name string) *sqlc.DriveFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("contents of "+name), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{Path: path, Name: name})
	if err != nil {
		t.Fatalf("create the stored file: %v", err)
	}
	return file
}

func aNoteWithFile(t *testing.T, ctx context.Context, pool *db.Pool, userID, fileID string) string {
	t.Helper()
	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
		id, userID, []string{fileID}); err != nil {
		t.Fatalf("write the note: %v", err)
	}
	return id
}

func aStorageInstance(t *testing.T, reclaim bool, graceSeconds int) (context.Context, *db.Pool, *sqlc.Queries, *drive.Service, *config.Config, string) {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	folder := t.TempDir()
	// The storage settings live in the row of the settings of the instance,
	// so a service built later reads the same folder without a configuration.
	dbsettings.DriveStorage(t, ctx, pool, folder)
	cfg := &config.Config{URL: "https://files.example"}
	return ctx, pool, q, drive.NewService(pool, q, cfg, nil), cfg, folder
}

func objectExists(t *testing.T, folder, key string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(folder, key))
	return err == nil
}

func aPicture(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for x := 0; x < 64; x++ {
		for y := 0; y < 64; y++ {
			picture.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(y * 4), B: 120, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		t.Fatalf("make the picture: %v", err)
	}
	return out.Bytes()
}

// TestMissingDerivativeIsRebuilt checks that a missing thumbnail is rebuilt
// with new keys, and that a missing original is reported without a fake
// repair.
func TestMissingDerivativeIsRebuilt(t *testing.T) {
	ctx, _, q, files, _, folder := aStorageInstance(t, true, 3600)
	path := filepath.Join(t.TempDir(), "picture.png")
	if err := os.WriteFile(path, aPicture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{Path: path, Name: "picture.png"})
	if err != nil {
		t.Fatalf("create the picture: %v", err)
	}
	if file.ThumbnailAccessKey == nil || *file.ThumbnailAccessKey == "" {
		t.Fatalf("the picture has no thumbnail to remove")
	}
	oldThumbnail := *file.ThumbnailAccessKey
	if err := files.Storage().Delete(ctx, oldThumbnail); err != nil {
		t.Fatalf("remove the thumbnail: %v", err)
	}

	review, err := files.ReviewDerivatives(ctx, "", 10, false)
	if err != nil {
		t.Fatalf("review the derivatives: %v", err)
	}
	found := false
	for _, item := range review.Items {
		if item.FileID == file.ID {
			found = true
			if item.Status != "derivative_missing" {
				t.Fatalf("the missing thumbnail is %q", item.Status)
			}
		}
	}
	if !found {
		t.Fatalf("the file is not on the review page")
	}

	repaired, err := files.RepairDerivatives(ctx, file.ID)
	if err != nil {
		t.Fatalf("repair the derivatives: %v", err)
	}
	if !repaired.Repaired || repaired.Status != "repaired" {
		t.Fatalf("the repair is %+v", repaired)
	}
	updated, err := q.DriveFileOfID(ctx, file.ID)
	if err != nil {
		t.Fatalf("read the repaired file: %v", err)
	}
	if updated.ThumbnailAccessKey == nil || *updated.ThumbnailAccessKey == oldThumbnail {
		t.Fatalf("the thumbnail key was not replaced")
	}
	if !objectExists(t, folder, *updated.ThumbnailAccessKey) {
		t.Fatalf("the new thumbnail is not in the storage")
	}

	again, err := files.RepairDerivatives(ctx, file.ID)
	if err != nil || !again.Repaired {
		t.Fatalf("a repeated repair: %+v, %v", again, err)
	}
	second, err := q.DriveFileOfID(ctx, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.ThumbnailAccessKey == nil || *second.ThumbnailAccessKey == *updated.ThumbnailAccessKey {
		t.Fatalf("the repeated repair did not replace the thumbnail")
	}

	if err := files.Storage().Delete(ctx, *second.ThumbnailAccessKey); err != nil {
		t.Fatal(err)
	}
	if err := files.Storage().Delete(ctx, *updated.AccessKey); err != nil {
		t.Fatal(err)
	}
	missing, err := files.RepairDerivatives(ctx, file.ID)
	if err != nil {
		t.Fatalf("repair a file without an original: %v", err)
	}
	if missing.Repaired || missing.Status != "original_missing" {
		t.Fatalf("a file without an original was reported as %+v", missing)
	}
	after, err := q.DriveFileOfID(ctx, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ThumbnailAccessKey == nil || *after.ThumbnailAccessKey != *second.ThumbnailAccessKey {
		t.Fatalf("a failed repair changed the row")
	}
}

// TestPublishedReferencesKeepTheObjectAndManualReclaimIsRefused checks that a
// note reference protects a published object, that deleting the note removes
// the reference, and that a previously published object stays retained.
func TestPublishedReferencesKeepTheObjectAndManualReclaimIsRefused(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 1)
	owner := anAccount(t, ctx, pool, "reference_owner")
	file := aStoredFile(t, ctx, files, "referenced.txt")
	aNoteWithFile(t, ctx, pool, owner.ID, file.ID)

	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatalf("delete the referenced file: %v", err)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil {
		t.Fatalf("read the location: %v", err)
	}
	if location.State != "retained" || location.LastError == nil || *location.LastError != "references_present" {
		t.Fatalf("the referenced location is %+v, want retained/references_present", location)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatalf("the referenced object was removed")
	}

	var noteID string
	if err := pool.QueryRow(ctx, `SELECT id FROM note WHERE $1 = ANY("fileIds")`, file.ID).Scan(&noteID); err != nil {
		t.Fatalf("read the note: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM note WHERE id = $1`, noteID); err != nil {
		t.Fatalf("delete the note: %v", err)
	}
	references, err := q.DriveReferenceCount(ctx, file.ID)
	if err != nil || references != 0 {
		t.Fatalf("the reference count after the note delete is %d, %v", references, err)
	}

	requeued, err := files.RequeueRetained(ctx, file.ID, nil)
	if err != nil || requeued {
		t.Fatalf("published object was eligible for requeue: %v, %v", requeued, err)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatal("the previously published object did not survive")
	}
}

// TestPublishedWithoutReclaimKeepsTheObject checks the safe default: a
// published object whose references are gone is still retained, because a
// free-text address cannot be followed.
func TestPublishedWithoutReclaimKeepsTheObject(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, false, 0)
	file := aStoredFile(t, ctx, files, "default.txt")

	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatalf("delete the file: %v", err)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil {
		t.Fatalf("read the location: %v", err)
	}
	if location.State != "retained" || location.LastError == nil || *location.LastError != "published_reclaim_disabled" {
		t.Fatalf("the location is %+v, want retained/published_reclaim_disabled", location)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatalf("the default policy removed the published object")
	}
	_ = pool
}

// TestConfiguredPublishedReclaimStillKeepsTheObject checks the release safety guard.
func TestConfiguredPublishedReclaimStillKeepsTheObject(t *testing.T) {
	ctx, _, q, files, _, folder := aStorageInstance(t, true, 1)
	file := aStoredFile(t, ctx, files, "unreferenced.txt")

	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if location.State != "retained" || location.LastError == nil || *location.LastError != "published_reclaim_disabled" {
		t.Fatalf("state = %s, want retained/published_reclaim_disabled", location.State)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatal("the published object was deleted")
	}
}

// TestANewReferenceIsRefusedDuringReclaim checks the fence: a row that names
// a quarantined file is refused, so no reference can appear after the check.
func TestANewReferenceIsRefusedDuringReclaim(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 3600)
	owner := anAccount(t, ctx, pool, "fence_owner")
	file := aStoredFile(t, ctx, files, "fenced.txt")

	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatalf("delete the file: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
		mid.AID(time.Now()), owner.ID, []string{file.ID}); err == nil {
		t.Fatalf("a note referenced the quarantined file")
	}
	references, err := q.DriveReferenceCount(ctx, file.ID)
	if err != nil || references != 0 {
		t.Fatalf("the refused note wrote a reference: %d, %v", references, err)
	}
}

// TestConcurrentReferenceAndReclaimNeverLoseTheObject runs the two writes
// together. If the note commits, the object is retained; if the deletion
// commits first, the note is refused. The object is never removed while the
// note names it.
func TestConcurrentReferenceAndReclaimNeverLoseTheObject(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 3600)
	owner := anAccount(t, ctx, pool, "race_owner")

	for attempt := 0; attempt < 4; attempt++ {
		file := aStoredFile(t, ctx, files, "race-"+time.Now().Format("150405.000000")+".txt")
		var (
			wait      sync.WaitGroup
			deleteErr error
			insertErr error
		)
		wait.Add(2)
		go func() {
			defer wait.Done()
			deleteErr = files.DeleteFile(ctx, file)
		}()
		go func() {
			defer wait.Done()
			insertErr = func() error {
				id := mid.AID(time.Now())
				_, err := pool.Exec(ctx,
					`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
					id, owner.ID, []string{file.ID})
				return err
			}()
		}()
		wait.Wait()
		if deleteErr != nil {
			t.Fatalf("the deletion failed: %v", deleteErr)
		}

		var notes int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM note WHERE $1 = ANY("fileIds")`, file.ID).Scan(&notes); err != nil {
			t.Fatalf("count the notes: %v", err)
		}
		location, err := q.DriveStorageOfFile(ctx, file.ID)
		if err != nil {
			t.Fatalf("read the location: %v", err)
		}
		if notes > 0 {
			if insertErr != nil {
				t.Fatalf("a note exists but its write failed: %v", insertErr)
			}
			if location.State != "retained" || !objectExists(t, folder, *file.AccessKey) {
				t.Fatalf("a note references the file but the object is %s", location.State)
			}
		} else if insertErr == nil {
			t.Fatalf("the note write succeeded without a row")
		}
	}
}

// TestStaleWritingIsRetainedForReview checks that recovery never deletes a
// reservation whose write outcome is unknown.
func TestStaleWritingIsRetainedForReview(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 0)
	backend := files.Storage().ID()
	kind := "local"
	if err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
		FileID: "stale-writing", BackendID: &backend, BackendKind: &kind,
		ObjectKeys: []string{"stale-key"}, PublicURLs: []string{"https://files.example/files/stale-key"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE drive_storage SET next_attempt = now() - interval '2 hours' WHERE file_id = 'stale-writing'`); err != nil {
		t.Fatal(err)
	}
	ctxWorker, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		done <- files.RunStorageRecovery(ctxWorker, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		entry, err := q.DriveStorageOfFile(ctx, "stale-writing")
		if err == nil && entry.State == "retained" && entry.LastError != nil && *entry.LastError == "stale_writing" {
			break
		}
		if time.Now().After(deadline) {
			if err != nil {
				t.Fatalf("the stale reservation was not read: %v", err)
			}
			t.Fatalf("the stale reservation stayed in %s", entry.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatal("the test context expired")
	}
}
