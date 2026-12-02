/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package storage defines the public storage extension contract for Miuno.
package storage

import (
	"context"
	"encoding/json"
	"io"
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

// Store reads and writes immutable objects in a physical storage namespace.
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

// Settings contains the JSON-encoded instance settings visible to a backend.
// Backend-specific fields can be decoded into a private config struct.
type Settings map[string]json.RawMessage

func (s Settings) Decode(target any) error {
	encoded, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, target)
}

// Backend connects instance settings to object storage and Drive metadata.
type Backend interface {
	Kind() string
	Matches(Settings) bool
	SelectionPriority() int
	Current(Settings, string) (Store, error)
	Previous(Settings, string) []Store
	ObjectID(mime, name string) (string, error)
	StoredInternal() bool
}
