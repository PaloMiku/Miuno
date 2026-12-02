/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
	}))
}

func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	return s.read(ctx, http.MethodGet, key)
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
		return nil, Info{}, s3Error(err)
	}
	return resp.Body, Info{Size: resp.ContentLength, ContentType: resp.Header.Get("Content-Type")}, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	err := s3Error(s.client.DeleteObject(ctx, key))
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *S3) Health(ctx context.Context) error {
	resp, err := s.client.Read(ctx, http.MethodHead, "")
	if err != nil {
		return s3Error(err)
	}
	return resp.Body.Close()
}

func s3Error(err error) error {
	if err == nil {
		return nil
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
			return ErrNotFound
		case http.StatusUnauthorized, http.StatusForbidden:
			return ErrAuth
		}
	}
	var network net.Error
	if errors.As(err, &network) {
		return ErrConnection
	}
	return ErrOperation
}

var _ Store = (*S3)(nil)
