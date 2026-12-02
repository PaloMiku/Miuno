/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
	if err := os.MkdirAll(s.folder, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	temp := fmt.Sprintf(".upload-%x", suffix)
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }()
	_, writeErr := io.Copy(file, contextReader{ctx: ctx, src: src})
	var syncErr error
	if writeErr == nil && s.durable {
		syncErr = s.syncFile(file)
	}
	if err := errors.Join(writeErr, syncErr, file.Close(), ctx.Err()); err != nil {
		return err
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
		return err
	}
	if s.durable {
		if err := s.syncDir(root); err != nil {
			return fmt.Errorf("storage: sync the folder of the file: %w", err)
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
		return nil, nil, localError(err)
	}
	defer func() { _ = root.Close() }()

	file, err := root.Open(key)
	if err != nil {
		return nil, nil, localError(err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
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
	return file, Info{Size: info.Size()}, nil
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
		return Info{}, err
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
		return err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(key)
	if errors.Is(err, os.ErrNotExist) {
		return syncDirectory(root)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrInvalidKey
	}
	if err := root.Remove(key); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncDirectory(root)
}

func (s *Local) Health(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return ErrAuth
		}
		return ErrConfig
	}
	return root.Close()
}

func localError(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

var _ Store = (*Local)(nil)
