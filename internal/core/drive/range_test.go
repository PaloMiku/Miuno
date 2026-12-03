/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

func TestOpenStoreRangeStreamsRequestedBytes(t *testing.T) {
	store := &rangeTestStore{data: "0123456789"}
	reader, info, err := openStoreRange(context.Background(), store, "object", 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "3456" || info.Size != 10 || store.opened != 1 {
		t.Fatalf("range = %q, info = %+v, opened = %d", body, info, store.opened)
	}
}

func TestOpenStoreRangeUsesNativeRangeCapability(t *testing.T) {
	store := &rangeTestStore{data: "0123456789", native: true}
	reader, info, err := openStoreRange(context.Background(), store, "object", 6, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "678" || info.Size != 10 || store.rangeCalls != 1 || store.opened != 0 {
		t.Fatalf("range = %q, info = %+v, native calls = %d, full opens = %d", body, info, store.rangeCalls, store.opened)
	}
}

func TestOpenStoreRangeReportsTruncatedNativeRead(t *testing.T) {
	store := &rangeTestStore{data: "0123456789", native: true, nativeRangeData: "67"}
	reader, _, err := openStoreRange(context.Background(), store, "object", 6, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if body, err := io.ReadAll(reader); string(body) != "67" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated range = %q, error = %v", body, err)
	}
}

func TestOpenStoreRangeFallsBackWhenNativeRangeIsUnsupported(t *testing.T) {
	store := &rangeTestStore{data: "0123456789", native: true, rangeErr: publicstorage.ErrUnsupported}
	reader, info, err := openStoreRange(context.Background(), store, "object", 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "23456" || info.Size != 10 || store.rangeCalls != 1 || store.opened != 1 {
		t.Fatalf("range = %q, info = %+v, native calls = %d, full opens = %d", body, info, store.rangeCalls, store.opened)
	}
}

func TestOpenStoreRangeRejectsOutOfBoundsRequest(t *testing.T) {
	store := &rangeTestStore{data: "0123456789"}
	reader, _, err := openStoreRange(context.Background(), store, "object", 9, 2)
	if reader != nil {
		reader.Close()
		t.Fatal("out of bounds range returned a reader")
	}
	if !errors.Is(err, publicstorage.ErrRangeNotSatisfiable) {
		t.Fatalf("range error = %v", err)
	}
}

type rangeTestStore struct {
	data            string
	native          bool
	rangeErr        error
	nativeRangeData string
	opened          int
	rangeCalls      int
}

func (*rangeTestStore) ID() string            { return "test" }
func (*rangeTestStore) Kind() string          { return "test" }
func (*rangeTestStore) Key(key string) string { return key }
func (*rangeTestStore) URL(key string) string { return key }
func (*rangeTestStore) Put(context.Context, string, io.ReadSeeker, publicstorage.Options) error {
	return nil
}
func (s *rangeTestStore) Open(context.Context, string) (io.ReadCloser, publicstorage.Info, error) {
	s.opened++
	return io.NopCloser(strings.NewReader(s.data)), publicstorage.Info{Size: int64(len(s.data))}, nil
}
func (s *rangeTestStore) Head(context.Context, string) (publicstorage.Info, error) {
	return publicstorage.Info{Size: int64(len(s.data))}, nil
}
func (*rangeTestStore) Delete(context.Context, string) error { return nil }
func (*rangeTestStore) Health(context.Context) error         { return nil }
func (s *rangeTestStore) OpenRange(_ context.Context, _ string, start, length int64) (io.ReadCloser, publicstorage.Info, error) {
	s.rangeCalls++
	if s.rangeErr != nil {
		return nil, publicstorage.Info{}, s.rangeErr
	}
	if !s.native {
		return nil, publicstorage.Info{}, publicstorage.ErrUnsupported
	}
	data := s.nativeRangeData
	if data == "" {
		data = s.data[start : start+length]
	}
	return io.NopCloser(strings.NewReader(data)), publicstorage.Info{Size: int64(len(s.data))}, nil
}

var _ publicstorage.Store = (*rangeTestStore)(nil)
var _ publicstorage.RangeStore = (*rangeTestStore)(nil)
