/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage_test

import (
	"context"
	"errors"
	"io"
	"mime"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/storage"
)

func TestLocalContract(t *testing.T) {
	store := storage.NewLocal(t.TempDir(), "https://miuno.example")
	testContract(t, store)
}

func TestLocalOpenRange(t *testing.T) {
	ctx := context.Background()
	store := storage.NewLocal(t.TempDir(), "")
	if err := store.Put(ctx, "range-object", strings.NewReader("0123456789"), storage.Options{}); err != nil {
		t.Fatal(err)
	}
	reader, info, err := store.OpenRange(ctx, "range-object", 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "3456" || info.Size != 10 {
		t.Fatalf("range = %q, info = %+v", body, info)
	}
	if _, _, err := store.OpenRange(ctx, "range-object", 9, 2); !errors.Is(err, storage.ErrRangeNotSatisfiable) {
		t.Fatalf("out of bounds range: %v", err)
	}
}

func testContract(t *testing.T, store storage.Store) {
	t.Helper()
	ctx := context.Background()
	const key = "object.png"
	data := "\x89PNG\r\n\x1a\n" + strings.Repeat("abcdefgh", 1<<21)
	if _, err := store.Head(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("missing head: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.Put(cancelled, key, strings.NewReader(data), storage.Options{ContentType: "image/png"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled put: %v", err)
	}
	if err := store.Put(ctx, "../object.png", strings.NewReader(data), storage.Options{}); !errors.Is(err, storage.ErrInvalidKey) {
		t.Fatalf("traversal key: %v", err)
	}
	if err := store.Put(ctx, key, strings.NewReader(data), storage.Options{ContentType: "image/png"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, key, strings.NewReader("replacement"), storage.Options{}); err == nil {
		t.Fatal("replacement unexpectedly succeeded")
	}
	if _, _, err := store.Open(cancelled, key); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled open: %v", err)
	}
	if err := store.Put(ctx, "empty", strings.NewReader(""), storage.Options{}); err != nil {
		t.Fatalf("empty put: %v", err)
	}
	if info, err := store.Head(ctx, "empty"); err != nil || info.Size != 0 {
		t.Fatalf("empty head: %+v, %v", info, err)
	}
	if err := store.Delete(ctx, "empty"); err != nil {
		t.Fatalf("empty delete: %v", err)
	}
	for range 2 {
		info, err := store.Head(ctx, key)
		if err != nil || info.Size != int64(len(data)) {
			t.Fatalf("head: %+v, %v", info, err)
		}
		if contentType, _, _ := mime.ParseMediaType(info.ContentType); contentType != "image/png" {
			t.Fatalf("content type: %q", info.ContentType)
		}
		reader, _, err := store.Open(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, reader)
		reader.Close()
		if err != nil || n != int64(len(data)) {
			t.Fatalf("read: %d, %v", n, err)
		}
	}
	for range 2 {
		if err := store.Delete(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := store.Open(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("deleted open: %v", err)
	}
}

func TestLocalFailedWriteIsNotPublished(t *testing.T) {
	store := storage.NewLocal(t.TempDir(), "")
	ctx := context.Background()
	if err := store.Put(ctx, "picture", failingReader{}, storage.Options{}); err == nil {
		t.Fatal("put succeeded")
	}
	if _, err := store.Head(ctx, "picture"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("partial content is visible: %v", err)
	}
}

type failingReader struct{}

func (failingReader) Read(p []byte) (int, error) {
	return copy(p, "partial"), io.ErrUnexpectedEOF
}
func (failingReader) Seek(int64, int) (int64, error) { return 0, nil }
