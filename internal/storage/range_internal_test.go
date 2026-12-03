/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWebDAVOpenRange(t *testing.T) {
	store, err := NewWebDAV(WebDAVConfig{URL: "https://dav.example", Root: "/files"}, "")
	if err != nil {
		t.Fatal(err)
	}
	store.client.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("Range") != "bytes=2-5" {
			t.Errorf("Range header = %q", request.Header.Get("Range"))
		}
		return &http.Response{
			StatusCode: http.StatusPartialContent,
			Header:     http.Header{"Content-Range": []string{"bytes 2-5/10"}, "Content-Type": []string{"text/plain"}},
			Body:       io.NopCloser(strings.NewReader("2345")),
			Request:    request,
		}, nil
	})
	reader, info, err := store.OpenRange(context.Background(), "object", 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "2345" || info.Size != 10 || info.ContentType != "text/plain" {
		t.Fatalf("range = %q, info = %+v", body, info)
	}
}

func TestWebDAVOpenRangeReportsUnsupportedWhenServerIgnoresRange(t *testing.T) {
	store, err := NewWebDAV(WebDAVConfig{URL: "https://dav.example", Root: "/files"}, "")
	if err != nil {
		t.Fatal(err)
	}
	store.client.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("complete")),
			Request:    request,
		}, nil
	})
	if reader, _, err := store.OpenRange(context.Background(), "object", 2, 4); reader != nil || !errors.Is(err, ErrUnsupported) {
		if reader != nil {
			reader.Close()
		}
		t.Fatalf("range reader = %v, error = %v", reader, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
