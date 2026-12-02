//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
	"github.com/PaloMiku/miuno/internal/storage"
)

func TestStoragePublicationCompensationAndRetention(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	folder := t.TempDir()
	dbsettings.DriveStorage(t, ctx, pool, folder)
	files := drive.NewService(pool, q, &config.Config{URL: "https://files.example"}, nil)
	owner := anAccount(t, ctx, pool, "storage_owner")
	content := "file contents for concurrent upload"
	path := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	upload := drive.CreateOptions{User: owner, Path: path, Name: "source.txt", Force: true}

	t.Run("concurrent upload and duplicate DB insert compensation", func(t *testing.T) {
		var wg sync.WaitGroup
		const count = 3
		results := make(chan *sqlc.DriveFile, count)
		errs := make(chan error, count)
		for range count {
			wg.Go(func() {
				file, err := files.Create(ctx, upload)
				results <- file
				errs <- err
			})
		}
		wg.Wait()
		var first *sqlc.DriveFile
		for range count {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
			file := <-results
			if first == nil {
				first = file
			} else if file.ID != first.ID {
				t.Fatalf("duplicate published file: %s and %s", first.ID, file.ID)
			}
		}
		location, err := q.DriveStorageOfFile(ctx, first.ID)
		if err != nil || location.State != "ready" || len(location.ObjectKeys) != 1 || location.ObjectKeys[0] != *first.AccessKey {
			t.Fatalf("published location: %+v, %v", location, err)
		}
		read, err := files.ReadOriginal(ctx, first, 1024)
		if err != nil || string(read) != content {
			t.Fatalf("read: %q, %v", read, err)
		}
		pending, err := files.StorageJobs(ctx, "pending", "", 10)
		if err != nil || len(pending) != count-1 {
			t.Fatalf("pending: %+v, %v", pending, err)
		}
		storageWorker(t, files, func() bool {
			deleted, err := files.StorageJobs(ctx, "deleted", "", 10)
			return err == nil && len(deleted) == count-1
		})
		entries, err := os.ReadDir(folder)
		if err != nil || len(entries) != 1 || entries[0].Name() != *first.AccessKey {
			t.Fatalf("objects after compensation: %v, %v", entries, err)
		}

		for range count {
			wg.Go(func() { errs <- files.DeleteFile(ctx, first) })
		}
		wg.Wait()
		for range count {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		if file, err := files.FindFile(ctx, first.ID); err != nil || file != nil {
			t.Fatalf("deleted Drive file: %+v, %v", file, err)
		}
		location, err = q.DriveStorageOfFile(ctx, first.ID)
		if err != nil || location.State != "retained" {
			t.Fatalf("retained location: %+v, %v", location, err)
		}
		if _, err := os.Stat(filepath.Join(folder, *first.AccessKey)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStorageRecoveryRejectsReferencesAndWrongBackend(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	q := sqlc.New(pool)
	folder := t.TempDir()
	dbsettings.DriveStorage(t, ctx, pool, folder)
	local := storage.NewLocal(folder, "")
	files := drive.NewService(pool, q, &config.Config{}, nil)
	put := func(key string) {
		t.Helper()
		if err := local.Put(ctx, key, strings.NewReader("contents"), storage.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	queue := func(id, key, backend string) {
		t.Helper()
		kind := "local"
		if err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
			FileID: id, BackendID: &backend, BackendKind: &kind, ObjectKeys: []string{key}, PublicURLs: []string{local.URL(key)},
		}); err != nil {
			t.Fatal(err)
		}
		if err := q.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{FileID: id, FromState: "writing"}); err != nil {
			t.Fatal(err)
		}
	}
	put("shared")
	put("wrong-place")
	queue("job-reference", "shared", local.ID())
	queue("job-location", "wrong-place", storage.NewLocal(t.TempDir(), "").ID())
	if err := q.DriveFileCreate(ctx, sqlc.DriveFileCreateParams{
		ID: "reference", Name: "shared.txt", Type: "text/plain", Properties: []byte("{}"),
		StoredInternal: true, URL: local.URL("shared"),
	}); err != nil {
		t.Fatal(err)
	}
	storageWorker(t, files, func() bool {
		shared, err := q.DriveStorageOfFile(ctx, "job-reference")
		location, locErr := q.DriveStorageOfFile(ctx, "job-location")
		return err == nil && locErr == nil && shared.State == "retained" &&
			location.Attempts == 1 && location.LastError != nil && *location.LastError == "backend_unavailable"
	})
	for _, key := range []string{"shared", "wrong-place"} {
		if _, err := local.Head(ctx, key); err != nil {
			t.Fatalf("protected object %s: %v", key, err)
		}
	}

	// Make a failed attempt eligible again, as after a worker restart and
	// elapsed retry delay. An unavailable location stays protected.
	job, err := q.DriveStorageOfFile(ctx, "job-location")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.DriveStorageFinish(ctx, sqlc.DriveStorageFinishParams{
		FileID: job.FileID, Attempt: job.Attempts, State: "pending",
	}); err != nil {
		t.Fatal(err)
	}
	restarted := drive.NewService(pool, q, &config.Config{}, nil)
	storageWorker(t, restarted, func() bool {
		entry, err := q.DriveStorageOfFile(ctx, "job-location")
		return err == nil && entry.Attempts == 2 && entry.LastError != nil
	})
	if _, err := local.Head(ctx, "wrong-place"); err != nil {
		t.Fatalf("retry touched the wrong namespace: %v", err)
	}
}

func storageWorker(t *testing.T, files *drive.Service, ready func() bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- files.RunStorageRecovery(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))) }()
	defer func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("storage recovery: %v", err)
		}
	}()
	timeout := time.After(5 * time.Second)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !ready() {
		select {
		case <-timeout:
			t.Fatal("storage recovery did not reach the expected state")
		case <-tick.C:
		}
	}
}

func TestFailedPutKeepsTheJournalForRecovery(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a root process writes the unwritable folder")
	}
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	folder := t.TempDir()
	dbsettings.DriveStorage(t, ctx, pool, folder)
	files := drive.NewService(pool, q, &config.Config{}, nil)
	owner := anAccount(t, ctx, pool, "failed_put_owner")
	path := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(path, []byte("the folder refuses the object"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	if _, err := files.Create(ctx, drive.CreateOptions{User: owner, Path: path, Name: "source.txt", Force: true}); err == nil {
		t.Fatal("an upload into an unwritable folder succeeded")
	}

	// The failed Put may have reached the folder, so the reservation is kept
	// for review rather than queued for deletion, and no Drive row points at
	// an object that does not exist.
	locations, err := q.DriveStorageList(ctx, sqlc.DriveStorageListParams{
		AfterID: "", State: "retained", PageSize: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 1 {
		t.Fatalf("journal after the failed Put: %+v", locations)
	}
	location := locations[0]
	if location.LastError == nil || *location.LastError != "put_outcome_unknown" {
		t.Fatalf("journal reason after the failed Put: %v", location.LastError)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("the failed upload left objects: %v", entries)
	}
}

func TestStoredS3ReadUsesRecordedBackend(t *testing.T) {
	endpoint := os.Getenv("MIUNO_STORAGE_TEST_S3")
	if !strings.HasPrefix(endpoint, "127.0.0.1:") {
		t.Skip("needs a disposable loopback S3 fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	a := fmt.Sprintf("miuno-drive-a-%d", time.Now().UnixNano())
	b := fmt.Sprintf("miuno-drive-b-%d", time.Now().UnixNano())
	for _, bucket := range []string{a, b} {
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
			t.Fatalf("create test bucket: %d", res.StatusCode)
		}
	}
	if _, err := meta.Load(ctx, pool); err != nil {
		t.Fatal(err)
	}
	selectS3 := func(bucket string, enabled bool) {
		t.Helper()
		if err := meta.UpdateAdmin(ctx, q, map[string]any{
			"useObjectStorage": enabled, "objectStorageBucket": bucket, "objectStorageEndpoint": endpoint,
			"objectStorageRegion": "us-east-1", "objectStorageAccessKey": "test", "objectStorageSecretKey": "test",
			"objectStorageUseSSL": false, "objectStorageS3ForcePathStyle": true,
		}); err != nil {
			t.Fatal(err)
		}
	}

	folder := t.TempDir()
	dbsettings.DriveStorage(t, ctx, pool, folder)
	cfg := &config.Config{URL: "https://files.example"}
	service := drive.NewService(pool, q, cfg, nil)
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("S3 content"), 0o600); err != nil {
		t.Fatal(err)
	}
	selectS3(a, true)
	file, err := service.CreateSystem(ctx, drive.SystemCreateOptions{Path: path, Name: "sample.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if file.StoredInternal || file.IsLink || !strings.Contains(file.URL, "/"+a+"/") {
		t.Fatalf("S3 compatibility fields: %+v", file)
	}
	assertCanRead := func(s *drive.Service) {
		t.Helper()
		data, err := s.ReadOriginal(ctx, file, int64(file.Size))
		if err != nil || string(data) != "S3 content" {
			t.Fatalf("read the recorded S3 location: %v, %q", err, data)
		}
	}
	selectS3(a, false)
	assertCanRead(service)
	selectS3(b, true)
	if _, err := service.ReadOriginal(ctx, file, int64(file.Size)); !errors.Is(err, drive.ErrStorageLocationUnknown) {
		t.Fatalf("unconfigured location: %v", err)
	}

	dbsettings.DriveSettings(t, ctx, pool, map[string]any{
		"driveFolder": folder,
		"drivePreviousS3": []any{map[string]any{
			"endpoint": endpoint, "region": "us-east-1", "bucket": a,
			"accessKey": "test", "secretKey": "test", "forcePathStyle": true,
		}},
	})
	assertCanRead(service)
}
