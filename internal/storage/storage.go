/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package storage manages file contents separately from Drive metadata.
package storage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
)

var (
	ErrInvalidKey = errors.New("storage: invalid object key")
	ErrNotFound   = errors.New("storage: object not found")
	ErrConfig     = errors.New("storage: invalid configuration")
	ErrConnection = errors.New("storage: connection failed")
	ErrAuth       = errors.New("storage: authentication or access failed")
	ErrOperation  = errors.New("storage: operation failed")
)

type Info struct {
	Size        int64
	ContentType string
}

type Options struct {
	ContentType        string
	ContentDisposition string
	CacheControl       string
}

// Store writes and reads immutable objects. ID identifies a physical namespace
// independently of public addresses and credentials.
type Store interface {
	ID() string
	Kind() string
	Key(name string) string
	URL(key string) string
	Put(context.Context, string, io.ReadSeeker, Options) error
	Open(context.Context, string) (io.ReadCloser, Info, error)
	Head(context.Context, string) (Info, error)
	Delete(context.Context, string) error
	Health(context.Context) error
}

func backendID(kind, target string) string {
	return fmt.Sprintf("%s:%x", kind, sha256.Sum256([]byte(target)))
}

func validateKey(key string) error {
	if key == "" || strings.ContainsAny(key, "\\") || strings.ContainsFunc(key, unicode.IsControl) {
		return ErrInvalidKey
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return ErrInvalidKey
		}
	}
	return nil
}

type contextReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}
