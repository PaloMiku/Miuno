/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/pkg/storage"
)

func TestParseByteRange(t *testing.T) {
	tests := []struct {
		name   string
		header string
		size   int64
		start  int64
		length int64
		state  byteRangeState
	}{
		{name: "closed range", header: "bytes=2-5", size: 10, start: 2, length: 4, state: byteRangeSatisfiable},
		{name: "open ended range", header: "bytes=7-", size: 10, start: 7, length: 3, state: byteRangeSatisfiable},
		{name: "suffix range", header: "bytes=-3", size: 10, start: 7, length: 3, state: byteRangeSatisfiable},
		{name: "suffix longer than object", header: "bytes=-99", size: 10, start: 0, length: 10, state: byteRangeSatisfiable},
		{name: "end is clamped", header: "bytes=8-15", size: 10, start: 8, length: 2, state: byteRangeSatisfiable},
		{name: "start past end", header: "bytes=10-", size: 10, state: byteRangeUnsatisfiable},
		{name: "end before start", header: "bytes=8-4", size: 10, state: byteRangeUnsatisfiable},
		{name: "empty object", header: "bytes=0-", size: 0, state: byteRangeUnsatisfiable},
		{name: "unknown object size", header: "bytes=0-", size: -1, state: byteRangeIgnored},
		{name: "unknown unit is ignored", header: "items=0-1", size: 10, state: byteRangeIgnored},
		{name: "malformed range is ignored", header: "bytes=one-two", size: 10, state: byteRangeIgnored},
		{name: "signed start is ignored", header: "bytes=+1-2", size: 10, state: byteRangeIgnored},
		{name: "signed end is ignored", header: "bytes=1-+2", size: 10, state: byteRangeIgnored},
		{name: "multiple ranges are ignored", header: "bytes=0-1,4-5", size: 10, state: byteRangeIgnored},
		{name: "no range", size: 10, state: byteRangeIgnored},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, state := parseByteRange(test.header, test.size)
			if got.start != test.start || got.length != test.length || state != test.state {
				t.Fatalf("parseByteRange(%q, %d) = %+v, %v; want start=%d length=%d state=%v",
					test.header, test.size, got, state, test.start, test.length, test.state)
			}
		})
	}
}

func TestServeFileContentsWritesPartialResponse(t *testing.T) {
	server := &Server{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	request := httptest.NewRequest(http.MethodGet, "/files/key", nil)
	recorder := httptest.NewRecorder()
	server.serveFileContents(recorder, request, &sqlc.DriveFile{
		Name: "video.mp4", Type: "video/mp4",
	}, roleOriginal, "key", io.NopCloser(strings.NewReader("234")), storage.Info{Size: 10}, &byteRange{start: 2, length: 3})

	response := recorder.Result()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusPartialContent || string(body) != "234" ||
		response.Header.Get("Content-Range") != "bytes 2-4/10" ||
		response.Header.Get("Accept-Ranges") != "bytes" || response.Header.Get("Content-Length") != "3" {
		t.Fatalf("partial response = %d, headers = %v, body = %q", response.StatusCode, response.Header, body)
	}
}

func TestFileReadCapacityRejectsWhenFull(t *testing.T) {
	server := &Server{fileReadSlots: make(chan struct{}, 1)}
	server.fileReadSlots <- struct{}{}
	if release, ok := server.acquireFileRead(); ok {
		release()
		t.Fatal("acquired a full file stream slot")
	}
	<-server.fileReadSlots
	release, ok := server.acquireFileRead()
	if !ok {
		t.Fatal("did not acquire the free file stream slot")
	}
	release()
}
