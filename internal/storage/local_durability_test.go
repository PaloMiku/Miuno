/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// syncTrace records the order of the commit calls of a Local and whether the
// key of the upload was visible at each of them.
type syncTrace struct {
	folder     string
	key        string
	fileErr    error
	folderErr  error
	events     []string
	keyPresent []bool
}

func (t *syncTrace) install(local *Local) {
	local.syncFile = func(*os.File) error {
		t.record("file")
		return t.fileErr
	}
	local.syncDir = func(*os.Root) error {
		t.record("folder")
		return t.folderErr
	}
}

func (t *syncTrace) record(event string) {
	t.events = append(t.events, event)
	_, err := os.Lstat(filepath.Join(t.folder, t.key))
	t.keyPresent = append(t.keyPresent, err == nil)
}

func newTracedLocal(t *testing.T, durable bool) (*Local, *syncTrace) {
	t.Helper()
	folder := t.TempDir()
	local := NewLocalWithPolicy(folder, "https://example.test", durable)
	trace := &syncTrace{folder: folder, key: "object"}
	trace.install(local)
	return local, trace
}

func upload(t *testing.T, local *Local, key string) error {
	t.Helper()
	return local.Put(context.Background(), key, strings.NewReader("payload"), Options{})
}

func assertNoTempFile(t *testing.T, folder string) {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".upload-") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestLocalDurablePutCommitsContentsThenName(t *testing.T) {
	local, trace := newTracedLocal(t, true)
	if err := upload(t, local, "object"); err != nil {
		t.Fatal(err)
	}
	if len(trace.events) != 2 || trace.events[0] != "file" || trace.events[1] != "folder" {
		t.Fatalf("commit order = %v", trace.events)
	}
	if trace.keyPresent[0] {
		t.Fatal("the name was visible before the contents were synced")
	}
	if !trace.keyPresent[1] {
		t.Fatal("the name was not visible when the folder was synced")
	}
	assertNoTempFile(t, local.Folder())
}

func TestLocalDurablePutFailsBeforePublishingWhenContentsDoNotSync(t *testing.T) {
	local, trace := newTracedLocal(t, true)
	trace.fileErr = errors.New("injected file sync failure")
	if err := upload(t, local, "object"); !errors.Is(err, trace.fileErr) {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(local.Folder(), "object")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("an object was published although its contents did not reach the disk")
	}
	assertNoTempFile(t, local.Folder())
}

func TestLocalDurablePutReportsFolderSyncFailureAfterPublishing(t *testing.T) {
	local, trace := newTracedLocal(t, true)
	trace.folderErr = errors.New("injected folder sync failure")
	if err := upload(t, local, "object"); !errors.Is(err, trace.folderErr) {
		t.Fatalf("error = %v", err)
	}
	// The name is linked before the folder is synced, so the object exists
	// although the upload is answered as failed. The storage journal of the
	// caller reclaims or retains it; the test pins that contract.
	if _, err := os.Stat(filepath.Join(local.Folder(), "object")); err != nil {
		t.Fatalf("linked object: %v", err)
	}
	assertNoTempFile(t, local.Folder())
}

func TestLocalRelaxedPutSkipsTheCommit(t *testing.T) {
	local, trace := newTracedLocal(t, false)
	trace.fileErr = errors.New("the relaxed mode must not sync the contents")
	trace.folderErr = errors.New("the relaxed mode must not sync the folder")
	if err := upload(t, local, "object"); err != nil {
		t.Fatal(err)
	}
	if len(trace.events) != 0 {
		t.Fatalf("the relaxed mode called the commit: %v", trace.events)
	}
	if _, err := os.Stat(filepath.Join(local.Folder(), "object")); err != nil {
		t.Fatal(err)
	}
	assertNoTempFile(t, local.Folder())
}

// cancelingReader cancels the upload after answering the first read.
type cancelingReader struct {
	*strings.Reader
	cancel context.CancelFunc
	reads  int
}

func (r *cancelingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.reads++
	if r.reads == 1 {
		r.cancel()
	}
	return n, err
}

func TestLocalDurablePutCanceledBeforePublishLeavesNoObject(t *testing.T) {
	local, trace := newTracedLocal(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	src := &cancelingReader{Reader: strings.NewReader(strings.Repeat("x", 1<<16)), cancel: cancel}
	if err := local.Put(ctx, "object", src, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if len(trace.events) != 0 {
		t.Fatalf("the canceled upload reached the commit: %v", trace.events)
	}
	if _, err := os.Lstat(filepath.Join(local.Folder(), "object")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a canceled upload was published")
	}
	assertNoTempFile(t, local.Folder())
}

func TestLocalDurablePutKeepsTheFirstObject(t *testing.T) {
	local, _ := newTracedLocal(t, true)
	if err := upload(t, local, "object"); err != nil {
		t.Fatal(err)
	}
	if err := local.Put(context.Background(), "object", strings.NewReader("replacement"), Options{}); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second put = %v", err)
	}
	contents, _, err := local.Open(context.Background(), "object")
	if err != nil {
		t.Fatal(err)
	}
	defer contents.Close()
	data, err := io.ReadAll(contents)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "payload" {
		t.Fatalf("the first object was replaced: %q", data)
	}
}
