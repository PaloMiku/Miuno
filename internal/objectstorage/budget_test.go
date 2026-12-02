/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package objectstorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sync/semaphore"
)

// fakeS3 answers the requests of a multipart upload and records what the
// client asked of it.
type fakeS3 struct {
	mu            sync.Mutex
	nextUpload    int
	uploads       map[string]string
	aborted       map[string]bool
	completed     map[string]bool
	activeParts   int
	maxParts      int
	failPart      int
	failedParts   int
	delay         time.Duration
	block         chan struct{}
	partEntered   chan struct{}
	expectedBytes map[string]int64
	written       map[string]int64
}

func newFakeS3() *fakeS3 {
	return &fakeS3{
		uploads:       map[string]string{},
		aborted:       map[string]bool{},
		completed:     map[string]bool{},
		partEntered:   make(chan struct{}, 64),
		expectedBytes: map[string]int64{},
		written:       map[string]int64{},
	}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	values, _ := url.ParseQuery(r.URL.RawQuery)
	_, partNumber := values["partNumber"]
	switch {
	case r.Method == http.MethodPost && values.Has("uploads"):
		f.mu.Lock()
		f.nextUpload++
		id := fmt.Sprintf("upload-%d", f.nextUpload)
		f.uploads[id] = r.URL.Path
		f.mu.Unlock()
		io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>`+id+`</UploadId></InitiateMultipartUploadResult>`)
	case partNumber:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.activeParts++
		if f.activeParts > f.maxParts {
			f.maxParts = f.activeParts
		}
		f.written[values.Get("uploadId")] += int64(len(body))
		f.mu.Unlock()
		f.partEntered <- struct{}{}
		if f.block != nil {
			select {
			case <-f.block:
			case <-r.Context().Done():
			}
		}
		if f.delay > 0 {
			select {
			case <-time.After(f.delay):
			case <-r.Context().Done():
			}
		}
		f.mu.Lock()
		f.activeParts--
		fail := f.failPart != 0 && f.failedParts == 0
		if fail {
			f.failedParts++
		}
		f.mu.Unlock()
		if fail {
			http.Error(w, "injected part failure", http.StatusInternalServerError)
			return
		}
		w.Header().Set("ETag", `"`+values.Get("partNumber")+`"`)
	case r.Method == http.MethodDelete:
		f.mu.Lock()
		f.aborted[values.Get("uploadId")] = true
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost:
		f.mu.Lock()
		f.completed[values.Get("uploadId")] = true
		f.mu.Unlock()
		io.WriteString(w, `<CompleteMultipartUploadResult><ETag>"x"</ETag></CompleteMultipartUploadResult>`)
	default:
		http.Error(w, "unexpected request", http.StatusBadRequest)
	}
}

func (f *fakeS3) state() (maxParts, uploads, aborts, completes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxParts, len(f.uploads), len(f.aborted), len(f.completed)
}

func newBudgetClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	client, err := New(Config{
		Endpoint: strings.TrimPrefix(server.URL, "http://"), Bucket: "bucket",
		Region: "us-east-1", AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// swapBudget replaces the shared budget for the length of the test.
func swapBudget(t *testing.T, bytes int64) {
	t.Helper()
	previous := multipartBudget
	multipartBudget = semaphore.NewWeighted(bytes)
	multipartWait.parts.Store(0)
	multipartWait.waited.Store(0)
	multipartWait.blocked.Store(0)
	t.Cleanup(func() { multipartBudget = previous })
}

func TestMultipartBudgetCapsTheBuffersOfTheInstance(t *testing.T) {
	server := newFakeS3()
	// The parts are held at the object storage until the test has seen how
	// many of them the budget lets travel at once, so no scheduling gap of
	// a loaded machine can stand in for the budget.
	server.block = make(chan struct{})
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	swapBudget(t, 2*multipartPartSize)
	client := newBudgetClient(t, httpServer)

	contents := bytes.NewReader(make([]byte, 6*multipartPartSize))
	done := make(chan error, 1)
	go func() {
		done <- client.PutObject(context.Background(), "object", contents, ObjectOptions{})
	}()
	// The budget of two parts lets two parts reach the object storage; the
	// third waits for a buffer, so the count stays at two while the parts
	// are held.
	for range 2 {
		select {
		case <-server.partEntered:
		case <-time.After(5 * time.Second):
			t.Fatal("the parts did not reach the object storage")
		}
	}
	maxParts, _, _, _ := server.state()
	close(server.block)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	_, _, _, completes := server.state()
	if maxParts != 2 {
		t.Fatalf("concurrent part buffers = %d, want the budget of 2", maxParts)
	}
	if completes != 1 {
		t.Fatalf("completed uploads = %d", completes)
	}
	parts, waited, _ := UploadBudgetStats()
	if parts != 6 {
		t.Fatalf("budgeted parts = %d, want 6", parts)
	}
	if waited <= 0 {
		t.Fatal("six parts under a budget of two recorded no wait")
	}
}

func TestMultipartBudgetWaitIsCancelable(t *testing.T) {
	server := newFakeS3()
	blocked := make(chan struct{})
	server.block = blocked
	unblock := sync.OnceFunc(func() { close(blocked) })
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	swapBudget(t, multipartPartSize)
	client := newBudgetClient(t, httpServer)

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	t.Cleanup(func() {
		unblock()
		cancelFirst()
	})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- client.PutObject(firstCtx, "first", bytes.NewReader(make([]byte, 4*multipartPartSize)), ObjectOptions{})
	}()
	select {
	case <-server.partEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first part never reached the object storage")
	}

	secondCtx, cancelSecond := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancelSecond()
	err := client.PutObject(secondCtx, "second", bytes.NewReader(make([]byte, 2*multipartPartSize)), ObjectOptions{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the waiting upload returned %v", err)
	}
	_, _, aborts, _ := server.state()
	if aborts != 1 {
		t.Fatalf("the waiting upload left %d aborts", aborts)
	}
	if _, _, blocked := UploadBudgetStats(); blocked == 0 {
		t.Fatal("the waiting part was not counted as blocked")
	}

	unblock()
	cancelFirst()
	if err := <-firstDone; err == nil {
		t.Fatal("the canceled upload succeeded")
	}
}

func TestMultipartBudgetReleasesAfterAFailedPart(t *testing.T) {
	server := newFakeS3()
	server.failPart = 2
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	swapBudget(t, multipartPartSize)
	client := newBudgetClient(t, httpServer)

	err := client.PutObject(context.Background(), "object", bytes.NewReader(make([]byte, 5*multipartPartSize)), ObjectOptions{})
	if err == nil {
		t.Fatal("the upload succeeded although a part failed")
	}
	_, _, aborts, completes := server.state()
	if aborts != 1 || completes != 0 {
		t.Fatalf("aborts = %d, completes = %d", aborts, completes)
	}
	if err := client.PutObject(context.Background(), "next", bytes.NewReader(make([]byte, 2*multipartPartSize)), ObjectOptions{}); err != nil {
		t.Fatalf("the budget stayed taken after the failure: %v", err)
	}
}

func TestMultipartBudgetServesConcurrentUploads(t *testing.T) {
	server := newFakeS3()
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	swapBudget(t, multipartBudgetBytes)
	client := newBudgetClient(t, httpServer)

	const uploads = 8
	var wg sync.WaitGroup
	errs := make(chan error, uploads)
	for range uploads {
		wg.Go(func() {
			contents := bytes.NewReader(make([]byte, 3*multipartPartSize))
			errs <- client.PutObject(context.Background(), "object", contents, ObjectOptions{})
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	parts, _, _ := UploadBudgetStats()
	if parts != uploads*3 {
		t.Fatalf("budgeted parts = %d, want %d", parts, uploads*3)
	}
	if _, count, _, completes := server.state(); count != uploads || completes != uploads {
		t.Fatalf("uploads = %d, completes = %d", count, completes)
	}
}
