/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/objectstorage"
	"github.com/PaloMiku/miuno/internal/storage"
)

func TestS3Contract(t *testing.T) {
	endpoint := os.Getenv("MIUNO_STORAGE_TEST_S3")
	if endpoint == "" {
		t.Skip("set MIUNO_STORAGE_TEST_S3 to a disposable loopback S3 emulator")
	}
	if !strings.HasPrefix(endpoint, "127.0.0.1:") {
		t.Fatal("the fixture must use a disposable loopback endpoint")
	}
	bucket := fmt.Sprintf("miuno-contract-%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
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
		t.Fatalf("create disposable bucket: %d", res.StatusCode)
	}
	store, err := storage.NewS3(s3Config(endpoint, bucket))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Health(ctx); err != nil {
		t.Fatal(err)
	}
	testContract(t, store)
	key := "interrupted-multipart"
	src := &interruptedReader{Reader: strings.NewReader(strings.Repeat("x", 16<<20)), remaining: 9 << 20}
	if err := store.Put(ctx, key, src, storage.Options{}); err == nil {
		t.Fatal("an interrupted multipart upload was published")
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("partial multipart object is visible: %v", err)
	}

}

func TestS3FailureClassification(t *testing.T) {
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	store, err := storage.NewS3(s3Config(strings.TrimPrefix(denied.URL, "http://"), "bucket"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := store.Health(ctx); !errors.Is(err, storage.ErrAuth) {
		t.Errorf("health error = %v", err)
	}
	if err := store.Put(ctx, "object", strings.NewReader(strings.Repeat("x", 9<<20)), storage.Options{}); !errors.Is(err, storage.ErrAuth) {
		t.Errorf("multipart auth error = %v", err)
	}
	denied.Close()
	if err := store.Health(ctx); !errors.Is(err, storage.ErrConnection) {
		t.Errorf("connection error = %v", err)
	}
}

func TestS3OpenRangeRequestsAndReportsTheExactRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "bytes=2-5" {
			t.Errorf("Range header = %q", got)
		}
		w.Header().Set("Content-Range", "bytes 2-5/10")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, "2345")
	}))
	defer server.Close()
	store, err := storage.NewS3(s3Config(strings.TrimPrefix(server.URL, "http://"), "bucket"))
	if err != nil {
		t.Fatal(err)
	}
	reader, info, err := store.OpenRange(context.Background(), "object", 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "2345" || info.Size != 10 || info.ContentType != "application/octet-stream" {
		t.Fatalf("range = %q, info = %+v", body, info)
	}
}

func TestS3OpenRangeReportsUnsupportedWhenServerIgnoresRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "complete object")
	}))
	defer server.Close()
	store, err := storage.NewS3(s3Config(strings.TrimPrefix(server.URL, "http://"), "bucket"))
	if err != nil {
		t.Fatal(err)
	}
	if reader, _, err := store.OpenRange(context.Background(), "object", 2, 4); reader != nil || !errors.Is(err, storage.ErrUnsupported) {
		if reader != nil {
			reader.Close()
		}
		t.Fatalf("range reader = %v, error = %v", reader, err)
	}
}

func s3Config(endpoint, bucket string) objectstorage.Config {
	return objectstorage.Config{
		Endpoint: endpoint, Bucket: bucket, Region: "us-east-1",
		AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
	}
}

type interruptedReader struct {
	*strings.Reader
	remaining int
}

func (r *interruptedReader) Read(p []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n, err := r.Reader.Read(p[:min(len(p), r.remaining)])
	r.remaining -= n
	return n, err
}

func TestS3Deadline(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer slow.Close()
	store, err := storage.NewS3(s3Config(strings.TrimPrefix(slow.URL, "http://"), "bucket"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := store.Health(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error = %v", err)
	}
}

func TestS3IdentitySeparatesLocationFromPresentation(t *testing.T) {
	cfg := s3Config("127.0.0.1:55596", "reference-bucket")
	build := func(config objectstorage.Config) *storage.S3 {
		t.Helper()
		store, err := storage.NewS3(config)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	original := build(cfg)
	oldKey := original.Key("sample")
	cfg.BaseURL, cfg.Prefix = "https://cdn.example", "new-prefix"
	cfg.AccessKey, cfg.SecretKey = "next-access", "next-secret"
	cfg.ForcePathStyle = false
	changed := build(cfg)
	if changed.ID() != original.ID() ||
		changed.Key("sample") == oldKey ||
		changed.URL(oldKey) != "https://cdn.example/sample" {
		t.Fatal("presentation and credentials changed the physical identity")
	}
	cfg.Bucket = "another-bucket"
	if bucket := build(cfg); bucket.ID() == original.ID() {
		t.Fatal("bucket change did not change the identity")
	}
	cfg.Bucket = "reference-bucket"
	cfg.Endpoint = "127.0.0.1:55595"
	if endpoint := build(cfg); endpoint.ID() == original.ID() {
		t.Fatal("endpoint change did not change the identity")
	}
}
