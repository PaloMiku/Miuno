/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package storage defines the public storage extension contract for Miuno.
package storage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

var (
	ErrObjectNotFound       = errors.New("storage: object not found")
	ErrAccessDenied         = errors.New("storage: access denied")
	ErrBackendUnavailable   = errors.New("storage: backend unavailable")
	ErrQuotaExceeded        = errors.New("storage: quota exceeded")
	ErrUnsupported          = errors.New("storage: operation is unsupported")
	ErrRangeNotSatisfiable  = errors.New("storage: byte range is not satisfiable")
	ErrInvalidConfiguration = errors.New("storage: invalid configuration")
)

// OperationError adds safe provider and operation context while preserving
// the underlying error for errors.Is and errors.As.
type OperationError struct {
	Provider  string
	BackendID string
	Operation string
	Err       error
}

func (e *OperationError) Error() string {
	provider := strings.TrimSpace(e.Provider)
	if e.BackendID != "" {
		provider += "[" + e.BackendID + "]"
	}
	name := strings.TrimSpace(provider + " " + e.Operation)
	if e.Err == nil {
		return name
	}
	if name == "" {
		return e.Err.Error()
	}
	return name + ": " + e.Err.Error()
}

func (e *OperationError) Unwrap() error { return e.Err }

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

// RangeStore reads a byte range without requiring callers to read the whole
// object. Info.Size remains the total size of the object, not the range.
type RangeStore interface {
	OpenRange(context.Context, string, int64, int64) (io.ReadCloser, Info, error)
}

// CapabilityState distinguishes an implemented capability from an unsupported
// one and a capability that depends on the remote server.
type CapabilityState string

const (
	CapabilityUnsupported CapabilityState = "unsupported"
	CapabilitySupported   CapabilityState = "supported"
	CapabilityConditional CapabilityState = "conditional"
)

// Capabilities describes operations beyond the required Store contract.
type Capabilities struct {
	RangeRead      CapabilityState `json:"rangeRead"`
	MultipartWrite CapabilityState `json:"multipartWrite"`
	PresignedURL   CapabilityState `json:"presignedURL"`
	ObjectCopy     CapabilityState `json:"objectCopy"`
}

// CapabilityReporter lets a provider describe the capabilities of this store
// instance. Conditional capabilities must still report ErrUnsupported when
// the remote service does not provide them.
type CapabilityReporter interface {
	Capabilities() Capabilities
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

// InstanceFactory builds a store from settings owned by one configured
// backend instance. Backends that do not implement it can continue to serve
// the legacy, single-instance configuration through Backend.Current.
type InstanceFactory interface {
	NewInstance(Settings, string) (Store, error)
}
