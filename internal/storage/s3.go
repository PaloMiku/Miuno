/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/objectstorage"

	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

type S3 struct {
	client     *objectstorage.Client
	publicRead bool
}

func NewS3(cfg objectstorage.Config) (*S3, error) {
	if cfg.Bucket == "" || strings.ContainsAny(cfg.Bucket, "/\\?#@") ||
		strings.ContainsAny(cfg.Endpoint, "/\\?#@") || (cfg.AccessKey == "") != (cfg.SecretKey == "") {
		return nil, ErrConfig
	}
	client, err := objectstorage.New(cfg)
	if err != nil {
		return nil, ErrConfig
	}
	return &S3{client: client, publicRead: cfg.SetPublicRead}, nil
}

func (s *S3) ID() string             { return backendID(s.Kind(), s.client.Namespace()) }
func (s *S3) Kind() string           { return "s3" }
func (s *S3) Key(name string) string { return s.client.Key(name) }
func (s *S3) URL(key string) string  { return s.client.BaseURL() + "/" + key }
func (*S3) Capabilities() publicstorage.Capabilities {
	return publicstorage.Capabilities{
		RangeRead: publicstorage.CapabilitySupported, MultipartWrite: publicstorage.CapabilitySupported,
	}
}

func (s *S3) Put(ctx context.Context, key string, src io.ReadSeeker, opts Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateKey(key); err != nil {
		return err
	}
	return s3Error(s.client.PutObject(ctx, key, src, objectstorage.ObjectOptions{
		ContentType:        opts.ContentType,
		ContentDisposition: opts.ContentDisposition,
		CacheControl:       opts.CacheControl,
		PublicRead:         s.publicRead,
	}), "put object")
}

func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	return s.read(ctx, http.MethodGet, key)
}

func (s *S3) OpenRange(ctx context.Context, key string, start, length int64) (io.ReadCloser, Info, error) {
	if err := validateKey(key); err != nil {
		return nil, Info{}, err
	}
	response, err := s.client.ReadRange(ctx, key, start, length)
	if err != nil {
		return nil, Info{}, s3Error(err, "read range")
	}
	size, err := parseContentRange(response.Header.Get("Content-Range"), start, length)
	if err != nil {
		_ = response.Body.Close()
		return nil, Info{}, err
	}
	return &mappedReadCloser{ReadCloser: response.Body, mapError: func(err error) error { return s3Error(err, "read object range") }},
		Info{Size: size, ContentType: response.Header.Get("Content-Type")}, nil
}

func (s *S3) Head(ctx context.Context, key string) (Info, error) {
	body, info, err := s.read(ctx, http.MethodHead, key)
	if err == nil {
		err = body.Close()
	}
	return info, err
}

func (s *S3) read(ctx context.Context, method, key string) (io.ReadCloser, Info, error) {
	if err := validateKey(key); err != nil {
		return nil, Info{}, err
	}
	resp, err := s.client.Read(ctx, method, key)
	if err != nil {
		return nil, Info{}, s3Error(err, "read object")
	}
	return &mappedReadCloser{ReadCloser: resp.Body, mapError: func(err error) error { return s3Error(err, "read object body") }},
		Info{Size: resp.ContentLength, ContentType: resp.Header.Get("Content-Type")}, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	err := s3Error(s.client.DeleteObject(ctx, key), "delete object")
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *S3) Health(ctx context.Context) error {
	resp, err := s.client.Read(ctx, http.MethodHead, "")
	if err != nil {
		return s3Error(err, "check bucket health")
	}
	return resp.Body.Close()
}

func s3Error(err error, operation string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, objectstorage.ErrRangeUnsupported) {
		return operationError("s3", operation, ErrUnsupported, err)
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	var status objectstorage.StatusError
	if errors.As(err, &status) {
		switch status {
		case http.StatusNotFound:
			return operationError("s3", operation, ErrNotFound, err)
		case http.StatusUnauthorized, http.StatusForbidden:
			return operationError("s3", operation, ErrAuth, err)
		case http.StatusRequestedRangeNotSatisfiable:
			return operationError("s3", operation, ErrRangeNotSatisfiable, err)
		case http.StatusInsufficientStorage:
			return operationError("s3", operation, ErrQuotaExceeded, err)
		case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
			http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return operationError("s3", operation, ErrConnection, err)
		}
		return operationError("s3", operation, nil, err)
	}
	var network net.Error
	if errors.As(err, &network) {
		return operationError("s3", operation, ErrConnection, err)
	}
	return operationError("s3", operation, nil, err)
}

var _ Store = (*S3)(nil)
var _ publicstorage.RangeStore = (*S3)(nil)
var _ publicstorage.CapabilityReporter = (*S3)(nil)
