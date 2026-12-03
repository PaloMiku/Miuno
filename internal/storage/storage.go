/*
 * SPDX-FileCopyrightText: Miuno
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

	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

var (
	ErrInvalidKey           = errors.New("storage: invalid object key")
	ErrNotFound             = publicstorage.ErrObjectNotFound
	ErrConfig               = errors.New("storage: invalid configuration")
	ErrConnection           = publicstorage.ErrBackendUnavailable
	ErrAuth                 = publicstorage.ErrAccessDenied
	ErrQuotaExceeded        = publicstorage.ErrQuotaExceeded
	ErrOperation            = errors.New("storage: operation failed")
	ErrUnsupported          = publicstorage.ErrUnsupported
	ErrRangeNotSatisfiable  = publicstorage.ErrRangeNotSatisfiable
	ErrInvalidConfiguration = publicstorage.ErrInvalidConfiguration
)

type Info = publicstorage.Info
type Options = publicstorage.Options
type Store = publicstorage.Store

func operationError(provider, operation string, classification, cause error) error {
	if cause == nil {
		return nil
	}
	detail := &publicstorage.OperationError{Provider: provider, Operation: operation, Err: cause}
	if classification == nil {
		return detail
	}
	return fmt.Errorf("%w: %w", classification, detail)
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

type readCloser struct {
	io.Reader
	io.Closer
}

type mappedReadCloser struct {
	io.ReadCloser
	mapError func(error) error
}

func (r *mappedReadCloser) Read(buffer []byte) (int, error) {
	n, err := r.ReadCloser.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		err = r.mapError(err)
	}
	return n, err
}

func (r *mappedReadCloser) Close() error {
	if err := r.ReadCloser.Close(); err != nil {
		return r.mapError(err)
	}
	return nil
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}
