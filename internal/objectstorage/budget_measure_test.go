/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package objectstorage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sync/semaphore"
)

// discardS3 answers every request of a multipart upload and reads the bodies
// away, so the measurement sees the memory of the client and not of the
// bucket.
type discardS3 struct {
	mu       sync.Mutex
	next     int
	inflight int
	peak     int
}

func (f *discardS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	values, _ := url.ParseQuery(r.URL.RawQuery)
	switch {
	case r.Method == http.MethodPost && values.Has("uploads"):
		f.mu.Lock()
		f.next++
		id := f.next
		f.mu.Unlock()
		fmt.Fprintf(w, `<InitiateMultipartUploadResult><UploadId>%d</UploadId></InitiateMultipartUploadResult>`, id)
	case values.Has("partNumber"):
		f.mu.Lock()
		f.inflight++
		if f.inflight > f.peak {
			f.peak = f.inflight
		}
		f.mu.Unlock()
		_, _ = io.Copy(io.Discard, r.Body)
		f.mu.Lock()
		f.inflight--
		f.mu.Unlock()
		w.Header().Set("ETag", `"`+values.Get("partNumber")+`"`)
	case r.Method == http.MethodPost:
		_, _ = io.Copy(io.Discard, r.Body)
		io.WriteString(w, `<CompleteMultipartUploadResult><ETag>"x"</ETag></CompleteMultipartUploadResult>`)
	default:
		_, _ = io.Copy(io.Discard, r.Body)
	}
}

// zeroSource reads a file of zeroes without holding it in memory.
type zeroSource struct {
	size   int64
	offset int64
}

func (z *zeroSource) Read(p []byte) (int, error) {
	if z.offset >= z.size {
		return 0, io.EOF
	}
	count := min(int64(len(p)), z.size-z.offset)
	clear(p[:count])
	z.offset += count
	return int(count), nil
}

func (z *zeroSource) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		z.offset = offset
	case io.SeekCurrent:
		z.offset += offset
	case io.SeekEnd:
		z.offset = z.size + offset
	}
	if z.offset < 0 {
		return 0, fmt.Errorf("objectstorage: negative offset")
	}
	return z.offset, nil
}

type memoryPeak struct {
	mu   sync.Mutex
	heap uint64
	rss  uint64
	stop chan struct{}
	done chan struct{}
}

func startMemoryPeak() *memoryPeak {
	peak := &memoryPeak{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(peak.done)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-peak.stop:
				return
			case <-ticker.C:
				var stats runtime.MemStats
				runtime.ReadMemStats(&stats)
				rss := currentRSS()
				peak.mu.Lock()
				if stats.HeapAlloc > peak.heap {
					peak.heap = stats.HeapAlloc
				}
				if rss > peak.rss {
					peak.rss = rss
				}
				peak.mu.Unlock()
			}
		}
	}()
	return peak
}

func (p *memoryPeak) finish() (heap, rss uint64) {
	close(p.stop)
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.heap, p.rss
}

func currentRSS() uint64 {
	raw, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}

func TestUploadMemoryBudget(t *testing.T) {
	if os.Getenv("MIUNO_STORAGE_PERF") == "" {
		t.Skip("set MIUNO_STORAGE_PERF=1 to measure the upload budget")
	}
	server := &discardS3{}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	client := newBudgetClient(t, httpServer)

	sizes := []int64{512 << 10, 4 << 20, 32 << 20, 128 << 20}
	concurrencies := []int{1, 4, 8, 16, 32}
	t.Log("mode,concurrency,size_mib,wall_ms,p50_ms,p95_ms,throughput_mib_s,errors,peak_heap_mib,peak_rss_mib,budget_parts,budget_wait_ms,budget_blocked,peak_inflight_parts")
	for _, mode := range []string{"budgeted", "unbounded"} {
		for _, concurrency := range concurrencies {
			for _, size := range sizes {
				runUploadCell(t, client, server, mode, concurrency, size)
			}
		}
	}
}

func runUploadCell(t *testing.T, client *Client, server *discardS3, mode string, concurrency int, size int64) {
	t.Helper()
	previous := multipartBudget
	if mode == "unbounded" {
		// The memory of every part of every upload, which is the behavior
		// before the budget existed.
		multipartBudget = semaphore.NewWeighted(1 << 40)
	} else {
		multipartBudget = semaphore.NewWeighted(multipartBudgetBytes)
	}
	multipartWait.parts.Store(0)
	multipartWait.waited.Store(0)
	multipartWait.blocked.Store(0)
	server.mu.Lock()
	server.peak = 0
	server.mu.Unlock()

	runtime.GC()
	debug.FreeOSMemory()
	peak := startMemoryPeak()
	latencies := make([]time.Duration, concurrency)
	errs := make([]error, concurrency)
	var wg sync.WaitGroup
	start := time.Now()
	for index := range concurrency {
		wg.Go(func() {
			began := time.Now()
			errs[index] = client.PutObject(context.Background(), "object", &zeroSource{size: size}, ObjectOptions{})
			latencies[index] = time.Since(began)
		})
	}
	wg.Wait()
	wall := time.Since(start)
	heap, rss := peak.finish()
	multipartBudget = previous

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := latencies[len(latencies)/2]
	p95 := latencies[(len(latencies)*95+99)/100-1]
	failures := 0
	for _, err := range errs {
		if err != nil {
			failures++
		}
	}
	parts, waited, blocked := UploadBudgetStats()
	server.mu.Lock()
	inflight := server.peak
	server.mu.Unlock()
	total := float64(size) * float64(concurrency)
	t.Logf("%s,%d,%.2f,%.1f,%.1f,%.1f,%.1f,%d,%.1f,%.1f,%d,%.1f,%d,%d",
		mode, concurrency, float64(size)/1024/1024, float64(wall.Microseconds())/1000,
		float64(p50.Microseconds())/1000, float64(p95.Microseconds())/1000,
		total/1024/1024/wall.Seconds(), failures,
		float64(heap)/1024/1024, float64(rss)/1024/1024, parts,
		float64(waited.Microseconds())/1000, blocked, inflight)
	if failures != 0 {
		t.Fatalf("%d of %d uploads failed", failures, concurrency)
	}
}
