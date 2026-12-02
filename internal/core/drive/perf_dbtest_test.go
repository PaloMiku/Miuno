//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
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
)

// These tests measure the Drive paths of the two backends. They are opt-in
// because they write hundreds of megabytes.
//
//	MIUNO_STORAGE_PERF=1 MIUNO_TEST_DATABASE=<server> \
//	  go test -tags dbtest -run 'TestStorage(Performance|Concurrency)' -v ./internal/core/drive
//
// The database needs pg_stat_statements; the test resets it before each
// operation and counts the calls of its own database. S3 runs only when
// MIUNO_STORAGE_TEST_S3 names a disposable loopback endpoint.

type perfSize struct {
	name string
	size int
}

func perfSizes() []perfSize {
	return []perfSize{
		{"512KiB", 512 << 10},
		{"4MiB", 4 << 20},
		{"32MiB", 32 << 20},
	}
}

func TestStoragePerformanceBaseline(t *testing.T) {
	if os.Getenv("MIUNO_STORAGE_PERF") == "" {
		t.Skip("set MIUNO_STORAGE_PERF=1 to measure the storage paths")
	}
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	if _, err := pool.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS pg_stat_statements`); err != nil {
		t.Skipf("pg_stat_statements is unavailable: %v", err)
	}

	sizes := perfSizes()
	sources := make(map[int]string, len(sizes))
	for _, entry := range sizes {
		sources[entry.size] = aPerformanceFile(t, entry.size)
	}

	local := drive.NewService(pool, q, perfDriveConfig(t, ctx, pool), nil)
	measureBackend(t, ctx, pool, local, nil, "local", sizes, sources)

	endpoint := os.Getenv("MIUNO_STORAGE_TEST_S3")
	if !strings.HasPrefix(endpoint, "127.0.0.1:") {
		t.Logf("s3: skipped, set MIUNO_STORAGE_TEST_S3 to a disposable loopback endpoint")
		return
	}
	bucket := fmt.Sprintf("miuno-perf-%d", time.Now().UnixNano())
	createBucket(t, ctx, endpoint, bucket)
	s3store := configureS3(t, ctx, q, endpoint, bucket)
	s3 := drive.NewService(pool, q, &config.Config{URL: "https://files.example"}, nil)
	measureBackend(t, ctx, pool, s3, s3store, "s3", sizes, sources)
}

// perfDriveConfig writes the storage settings of the measured service. The
// relaxed durability mode is opt-in so that the cost of the commit can be
// measured against the durable default.
func perfDriveConfig(t *testing.T, ctx context.Context, pool *db.Pool) *config.Config {
	t.Helper()
	dbsettings.DriveSettings(t, ctx, pool, map[string]any{
		"driveFolder":                aPerfFolder(t),
		"driveAllowNonDurableWrites": os.Getenv("MIUNO_STORAGE_PERF_RELAXED") != "",
	})
	return &config.Config{URL: "https://files.example"}
}

// measureBackend runs the sequential matrix for one backend.
//
// Published objects are retained by S1, so the cleanup of each sample removes
// the bytes through the recorded backend without counting it as Drive work.
func measureBackend(t *testing.T, ctx context.Context, pool *db.Pool, files *drive.Service, s3 *storage.S3, backend string, sizes []perfSize, sources map[int]string) {
	t.Helper()
	cleanup := func(file *sqlc.DriveFile) {
		location, err := sqlc.New(pool).DriveStorageOfFile(ctx, file.ID)
		if err != nil {
			return
		}
		for _, key := range location.ObjectKeys {
			if backend == "s3" {
				_ = s3.Delete(ctx, key)
			} else {
				_ = files.Storage().Delete(ctx, key)
			}
		}
	}
	for _, entry := range sizes {
		const samples = 41
		upload := make([]time.Duration, 0, samples)
		download := make([]time.Duration, 0, samples)
		firstByte := make([]time.Duration, 0, samples)
		lookup := make([]time.Duration, 0, samples)
		retire := make([]time.Duration, 0, samples)
		var uploadSQL, downloadSQL, lookupSQL, retireSQL []int64
		var uploadAlloc, downloadAlloc []uint64
		for sample := 0; sample < samples; sample++ {
			resetCounters(t, ctx, pool)
			allocBefore := allocBytes()
			started := time.Now()
			file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{Path: sources[entry.size], Name: "perf-" + entry.name + ".bin"})
			if err != nil {
				t.Fatalf("%s %s upload: %v", backend, entry.name, err)
			}
			upload = append(upload, time.Since(started))
			uploadAlloc = append(uploadAlloc, allocBytes()-allocBefore)
			uploadSQL = append(uploadSQL, countSQL(t, ctx, pool))

			resetCounters(t, ctx, pool)
			allocBefore = allocBytes()
			started = time.Now()
			content, err := files.ReadOriginal(ctx, file, int64(entry.size))
			if err != nil || len(content) != entry.size {
				t.Fatalf("%s %s download: %d bytes, %v", backend, entry.name, len(content), err)
			}
			if sum := md5.Sum(content); hex.EncodeToString(sum[:]) != file.MD5 {
				t.Fatalf("%s %s download: the bytes differ from the uploaded file", backend, entry.name)
			}
			download = append(download, time.Since(started))
			downloadAlloc = append(downloadAlloc, allocBytes()-allocBefore)
			downloadSQL = append(downloadSQL, countSQL(t, ctx, pool))

			resetCounters(t, ctx, pool)
			started = time.Now()
			reader, _, err := files.OpenObject(ctx, mustObject(t, ctx, files, *file.AccessKey), *file.AccessKey)
			if err != nil {
				t.Fatalf("%s %s first byte: %v", backend, entry.name, err)
			}
			var one [1]byte
			if _, err := reader.Read(one[:]); err != nil {
				t.Fatalf("%s %s first byte read: %v", backend, entry.name, err)
			}
			firstByte = append(firstByte, time.Since(started))
			_ = reader.Close()

			resetCounters(t, ctx, pool)
			started = time.Now()
			if _, err := files.FindObject(ctx, *file.AccessKey); err != nil {
				t.Fatalf("%s %s lookup: %v", backend, entry.name, err)
			}
			lookup = append(lookup, time.Since(started))
			lookupSQL = append(lookupSQL, countSQL(t, ctx, pool))

			resetCounters(t, ctx, pool)
			started = time.Now()
			if err := files.DeleteFile(ctx, file); err != nil {
				t.Fatalf("%s %s delete: %v", backend, entry.name, err)
			}
			retire = append(retire, time.Since(started))
			retireSQL = append(retireSQL, countSQL(t, ctx, pool))
			if location, err := sqlc.New(pool).DriveStorageOfFile(ctx, file.ID); err != nil || location.State != "retained" {
				t.Fatalf("%s %s retire state: %+v, %v", backend, entry.name, location, err)
			}
			cleanup(file)
		}
		upload, uploadAlloc = upload[3:], uploadAlloc[3:]
		download, downloadAlloc = download[3:], downloadAlloc[3:]
		firstByte, lookup, retire = firstByte[3:], lookup[3:], retire[3:]
		t.Logf("%s %s upload p50=%s p95=%s p99=%s throughput=%.1f MiB/s sql=%d alloc=%s",
			backend, entry.name, p50(upload), p95(upload), p99(upload), mibPerSecond(entry.size, p50(upload)),
			medianInt64(uploadSQL[3:]), humanBytes(medianUint64(uploadAlloc)))
		t.Logf("%s %s download p50=%s p95=%s p99=%s throughput=%.1f MiB/s sql=%d alloc=%s",
			backend, entry.name, p50(download), p95(download), p99(download), mibPerSecond(entry.size, p50(download)),
			medianInt64(downloadSQL[3:]), humanBytes(medianUint64(downloadAlloc)))
		t.Logf("%s %s first-byte p50=%s p95=%s p99=%s", backend, entry.name, p50(firstByte), p95(firstByte), p99(firstByte))
		t.Logf("%s %s lookup p50=%s p95=%s sql=%d", backend, entry.name, p50(lookup), p95(lookup), medianInt64(lookupSQL[3:]))
		t.Logf("%s %s retire p50=%s p95=%s sql=%d", backend, entry.name, p50(retire), p95(retire), medianInt64(retireSQL[3:]))
	}

	t.Logf("%s goroutines=%d", backend, runtime.NumGoroutine())
	resetCounters(t, ctx, pool)
	started := time.Now()
	if _, err := files.ReconcileStorage(ctx, "", 50); err != nil {
		t.Fatalf("%s reconcile: %v", backend, err)
	}
	t.Logf("%s maintenance-report time=%s sql=%d", backend, time.Since(started), countSQL(t, ctx, pool))
}

// TestStorageConcurrencyBaseline measures the same upload and download paths
// with 1, 4 and 16 concurrent callers.
func TestStorageConcurrencyBaseline(t *testing.T) {
	if os.Getenv("MIUNO_STORAGE_PERF") == "" {
		t.Skip("set MIUNO_STORAGE_PERF=1 to measure the storage paths")
	}
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	if _, err := pool.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS pg_stat_statements`); err != nil {
		t.Skipf("pg_stat_statements is unavailable: %v", err)
	}

	sizes := []perfSize{{"512KiB", 512 << 10}, {"4MiB", 4 << 20}}
	sources := make(map[int]string, len(sizes))
	for _, entry := range sizes {
		sources[entry.size] = aPerformanceFile(t, entry.size)
	}

	local := drive.NewService(pool, q, perfDriveConfig(t, ctx, pool), nil)
	measureConcurrency(t, ctx, pool, local, nil, "local", sizes, sources)

	endpoint := os.Getenv("MIUNO_STORAGE_TEST_S3")
	if !strings.HasPrefix(endpoint, "127.0.0.1:") {
		t.Logf("s3: skipped, set MIUNO_STORAGE_TEST_S3 to a disposable loopback endpoint")
		return
	}
	bucket := fmt.Sprintf("miuno-conc-%d", time.Now().UnixNano())
	createBucket(t, ctx, endpoint, bucket)
	s3store := configureS3(t, ctx, q, endpoint, bucket)
	s3 := drive.NewService(pool, q, &config.Config{URL: "https://files.example"}, nil)
	measureConcurrency(t, ctx, pool, s3, s3store, "s3", sizes, sources)
}

func measureConcurrency(t *testing.T, ctx context.Context, pool *db.Pool, files *drive.Service, s3 *storage.S3, backend string, sizes []perfSize, sources map[int]string) {
	t.Helper()
	for _, entry := range sizes {
		for _, workers := range []int{1, 4, 16} {
			const operations = 16
			created := make([]*sqlc.DriveFile, operations)
			uploads := make([]time.Duration, operations)
			downloads := make([]time.Duration, operations)
			uploadErrs := 0
			downloadErrs := 0

			resetCounters(t, ctx, pool)
			started := time.Now()
			runWorkers(t, workers, operations, func(index int) {
				at := time.Now()
				file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{Path: sources[entry.size], Name: "conc-" + entry.name + ".bin"})
				uploads[index] = time.Since(at)
				if err != nil {
					uploadErrs++
					return
				}
				created[index] = file
			})
			uploadElapsed := time.Since(started)
			uploadSQL := countSQL(t, ctx, pool)

			resetCounters(t, ctx, pool)
			started = time.Now()
			runWorkers(t, workers, operations, func(index int) {
				if created[index] == nil {
					return
				}
				at := time.Now()
				content, err := files.ReadOriginal(ctx, created[index], int64(entry.size))
				downloads[index] = time.Since(at)
				if err != nil || len(content) != entry.size {
					downloadErrs++
				}
			})
			downloadElapsed := time.Since(started)
			downloadSQL := countSQL(t, ctx, pool)

			t.Logf("%s %s concurrency=%d upload p50=%s p95=%s throughput=%.1f MiB/s sql=%d errors=%d",
				backend, entry.name, workers, p50(uploads), p95(uploads),
				float64(operations*entry.size)/(1<<20)/uploadElapsed.Seconds(), uploadSQL, uploadErrs)
			t.Logf("%s %s concurrency=%d download p50=%s p95=%s throughput=%.1f MiB/s sql=%d errors=%d",
				backend, entry.name, workers, p50(downloads), p95(downloads),
				float64(operations*entry.size)/(1<<20)/downloadElapsed.Seconds(), downloadSQL, downloadErrs)

			for _, file := range created {
				if file == nil {
					continue
				}
				if err := files.DeleteFile(ctx, file); err != nil {
					t.Fatalf("%s cleanup delete: %v", backend, err)
				}
				if location, err := sqlc.New(pool).DriveStorageOfFile(ctx, file.ID); err == nil {
					for _, key := range location.ObjectKeys {
						if backend == "s3" {
							_ = s3.Delete(ctx, key)
						} else {
							_ = files.Storage().Delete(ctx, key)
						}
					}
				}
			}
		}
	}
}

func runWorkers(t *testing.T, workers, operations int, work func(int)) {
	t.Helper()
	var wg sync.WaitGroup
	next := make(chan int)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range next {
				work(index)
			}
		}()
	}
	for index := 0; index < operations; index++ {
		next <- index
	}
	close(next)
	wg.Wait()
}

func configureS3(t *testing.T, ctx context.Context, q *sqlc.Queries, endpoint, bucket string) *storage.S3 {
	t.Helper()
	if err := meta.UpdateAdmin(ctx, q, map[string]any{
		"useObjectStorage": true, "objectStorageBucket": bucket, "objectStorageEndpoint": endpoint,
		"objectStorageRegion": "us-east-1", "objectStorageAccessKey": "test", "objectStorageSecretKey": "test",
		"objectStorageUseSSL": false, "objectStorageS3ForcePathStyle": true,
	}); err != nil {
		t.Fatalf("configure S3: %v", err)
	}
	store, err := storage.NewS3(objectstorage.Config{
		Endpoint: endpoint, Region: "us-east-1", Bucket: bucket,
		AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
	})
	if err != nil {
		t.Fatalf("build the S3 cleanup store: %v", err)
	}
	return store
}

func mustObject(t *testing.T, ctx context.Context, files *drive.Service, key string) *drive.FileObject {
	t.Helper()
	object, err := files.FindObject(ctx, key)
	if err != nil || object == nil {
		t.Fatalf("find the object %s: %v", key, err)
	}
	return object
}

// aPerfFolder returns a directory on a disk-backed filesystem. The default
// t.TempDir lives on tmpfs on many machines, where fsync costs nothing and an
// upload measurement would hide the durability work of the local backend.
// MIUNO_STORAGE_PERF_DIR names the parent to use instead.
func aPerfFolder(t *testing.T) string {
	t.Helper()
	parent := os.Getenv("MIUNO_STORAGE_PERF_DIR")
	if parent == "" {
		return t.TempDir()
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("create the performance directory: %v", err)
	}
	folder, err := os.MkdirTemp(parent, "drive-")
	if err != nil {
		t.Fatalf("create the performance directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	return folder
}

func aPerformanceFile(t *testing.T, size int) string {
	t.Helper()
	block := make([]byte, 64<<10)
	if _, err := rand.Read(block); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), fmt.Sprintf("perf-%d.bin", size))
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for written := 0; written < size; {
		chunk := min(len(block), size-written)
		if _, err := out.Write(block[:chunk]); err != nil {
			out.Close()
			t.Fatal(err)
		}
		written += chunk
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func resetCounters(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `SELECT pg_stat_statements_reset()`); err != nil {
		t.Fatalf("reset the statement counters: %v", err)
	}
}

func countSQL(t *testing.T, ctx context.Context, pool *db.Pool) int64 {
	t.Helper()
	var calls int64
	if err := pool.QueryRow(ctx, `SELECT coalesce(sum(calls), 0) FROM pg_stat_statements
		WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&calls); err != nil {
		t.Fatalf("count the statements: %v", err)
	}
	return calls
}

func allocBytes() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.TotalAlloc
}

func humanBytes(bytes uint64) string {
	if bytes >= 1<<20 {
		return fmt.Sprintf("%.2f MiB", float64(bytes)/(1<<20))
	}
	if bytes >= 1<<10 {
		return fmt.Sprintf("%.1f KiB", float64(bytes)/(1<<10))
	}
	return fmt.Sprintf("%d B", bytes)
}

func p50(samples []time.Duration) time.Duration { return percentile(samples, 0.50) }
func p95(samples []time.Duration) time.Duration { return percentile(samples, 0.95) }
func p99(samples []time.Duration) time.Duration { return percentile(samples, 0.99) }

func medianInt64(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)/2]
}

func medianUint64(values []uint64) uint64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]uint64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)/2]
}

func percentile(samples []time.Duration, fraction float64) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	index := int(float64(len(sorted)) * fraction)
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func mibPerSecond(bytes int, elapsed time.Duration) float64 {
	if elapsed <= 0 {
		return 0
	}
	return float64(bytes) / (1 << 20) / elapsed.Seconds()
}
