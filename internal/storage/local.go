/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

type Local struct {
	folder  string
	base    string
	id      string
	durable bool
	// syncFile and syncDir are the calls that commit the object and its
	// directory entry. They are fields so that a test can make one of them
	// fail without a failing disk.
	syncFile func(*os.File) error
	syncDir  func(*os.Root) error
}

// NewLocal opens the storage in the durable mode, which is the mode an
// instance runs unless the operator asks for the relaxed one.
func NewLocal(folder, baseURL string) *Local {
	return NewLocalWithPolicy(folder, baseURL, true)
}

// NewLocalWithPolicy opens the storage in the durable or the relaxed mode.
//
// A durable storage commits the contents and the name of a file to the disk
// device before Put answers, so an upload that succeeded is still there after
// the machine loses power. A relaxed storage answers after the page cache took
// the file and leaves the commit to the operating system, which is faster and
// loses the file on a power loss that comes before the writeback.
func NewLocalWithPolicy(folder, baseURL string, durable bool) *Local {
	if absolute, err := filepath.Abs(folder); err == nil {
		folder = absolute
	}
	return &Local{
		folder:   folder,
		base:     strings.TrimSuffix(baseURL, "/"),
		id:       backendID("local", folder),
		durable:  durable,
		syncFile: func(file *os.File) error { return file.Sync() },
		syncDir:  syncDirectory,
	}
}

func (s *Local) ID() string     { return s.id }
func (s *Local) Kind() string   { return "local" }
func (s *Local) Folder() string { return s.folder }

// DurableWrites reports whether Put commits the file and its name to the disk
// before it answers.
func (s *Local) DurableWrites() bool    { return s.durable }
func (s *Local) Key(name string) string { return name }
func (s *Local) URL(key string) string  { return s.base + "/files/" + key }
func (*Local) Capabilities() publicstorage.Capabilities {
	return publicstorage.Capabilities{RangeRead: publicstorage.CapabilitySupported}
}

// Path is retained for callers that only need the legacy relative layout.
func (s *Local) Path(key string) (string, error) {
	if err := validateKey(key); err != nil || strings.Contains(key, "/") ||
		strings.Contains(key, "..") || strings.HasPrefix(key, ".upload-") {
		return "", ErrInvalidKey
	}
	return filepath.Join(s.folder, key), nil
}

func (s *Local) Put(ctx context.Context, key string, src io.ReadSeeker, _ Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.Path(key); err != nil {
		return err
	}
	if err := os.MkdirAll(s.folder, 0o750); err != nil {
		return localError("create storage directory", err)
	}
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return localError("open storage root", err)
	}
	defer func() { _ = root.Close() }()

	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return localError("create temporary object name", err)
	}
	temp := fmt.Sprintf(".upload-%x", suffix)
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return localError("create temporary object", err)
	}
	defer func() { _ = root.Remove(temp) }()
	_, writeErr := io.Copy(file, contextReader{ctx: ctx, src: src})
	var syncErr error
	if writeErr == nil && s.durable {
		syncErr = s.syncFile(file)
	}
	if err := errors.Join(writeErr, syncErr, file.Close(), ctx.Err()); err != nil {
		return localError("write object", err)
	}

	// Link publishes a complete file and refuses to replace another object.
	// The bytes reach the key only after the copy succeeded, so a reader never
	// sees a partial object.
	//
	// In the durable mode the contents are on the disk before the name is
	// published, and the directory is synced before Put answers. A failure of
	// the directory sync is answered with an error although the name is
	// already in place: the caller must treat the upload as not published and
	// let the storage journal reclaim or retain the object, which is what the
	// upload compensation does.
	if err := root.Link(temp, key); err != nil {
		return localError("publish object", err)
	}
	if s.durable {
		if err := s.syncDir(root); err != nil {
			return localError("sync storage directory", err)
		}
	}
	return nil
}

func syncDirectory(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// openRegular opens a file of the storage after checking it is a regular file.
//
// The root confines the open to the folder: a symbolic link that leaves it is
// refused by the root itself, and the opened file decides the kind. The check
// is made on the open descriptor rather than on a separate lstat, so a file
// that is replaced between the two calls cannot be read as another kind.
func (s *Local) openRegular(ctx context.Context, key string) (*os.File, os.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if _, err := s.Path(key); err != nil {
		return nil, nil, err
	}
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return nil, nil, localError("open object", err)
	}
	defer func() { _ = root.Close() }()

	file, err := root.Open(key)
	if err != nil {
		return nil, nil, localError("open object", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, localError("read object metadata", err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, ErrInvalidKey
	}
	return file, info, nil
}

func (s *Local) OpenFile(ctx context.Context, key string) (*os.File, error) {
	file, _, err := s.openRegular(ctx, key)
	return file, err
}

func (s *Local) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	file, info, err := s.openRegular(ctx, key)
	if err != nil {
		return nil, Info{}, err
	}
	return &mappedReadCloser{ReadCloser: file, mapError: func(err error) error { return localError("read object", err) }}, Info{Size: info.Size()}, nil
}

func (s *Local) OpenRange(ctx context.Context, key string, start, length int64) (io.ReadCloser, Info, error) {
	file, stat, err := s.openRegular(ctx, key)
	if err != nil {
		return nil, Info{}, err
	}
	size := stat.Size()
	if start < 0 || length <= 0 || start >= size || length > size-start {
		_ = file.Close()
		return nil, Info{}, ErrRangeNotSatisfiable
	}
	var head [512]byte
	n, readErr := file.ReadAt(head[:], 0)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		_ = file.Close()
		return nil, Info{}, localError("read object metadata", readErr)
	}
	return &mappedReadCloser{ReadCloser: readCloser{Reader: io.NewSectionReader(file, start, length), Closer: file},
			mapError: func(err error) error { return localError("read object range", err) }},
		Info{Size: size, ContentType: http.DetectContentType(head[:n])}, nil
}

// Head reads the kind of the contents, which the request handler needs for a
// thumbnail or a public preview and not for an original.
func (s *Local) Head(ctx context.Context, key string) (Info, error) {
	file, info, err := s.openRegular(ctx, key)
	if err != nil {
		return Info{}, err
	}
	defer file.Close()

	var head [512]byte
	n, err := file.ReadAt(head[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Info{}, localError("read object metadata", err)
	}
	return Info{Size: info.Size(), ContentType: http.DetectContentType(head[:n])}, nil
}

func (s *Local) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.Path(key); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return localError("open storage root", err)
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(key)
	if errors.Is(err, os.ErrNotExist) {
		return localError("sync storage directory", syncDirectory(root))
	}
	if err != nil {
		return localError("inspect object before deleting", err)
	}
	if !info.Mode().IsRegular() {
		return ErrInvalidKey
	}
	if err := root.Remove(key); err != nil && !errors.Is(err, os.ErrNotExist) {
		return localError("delete object", err)
	}
	return localError("sync storage directory", syncDirectory(root))
}

func (s *Local) Health(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return localError("check storage health", err)
	}
	return localError("check storage health", root.Close())
}

func localError(operation string, err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, os.ErrNotExist) {
		return operationError("local", operation, ErrNotFound, err)
	}
	if errors.Is(err, os.ErrPermission) {
		return operationError("local", operation, ErrAuth, err)
	}
	return operationError("local", operation, nil, err)
}

var _ Store = (*Local)(nil)
var _ publicstorage.RangeStore = (*Local)(nil)
var _ publicstorage.CapabilityReporter = (*Local)(nil)
