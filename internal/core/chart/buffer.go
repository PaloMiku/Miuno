/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PaloMiku/miuno/internal/db"
)

// The writes of the charts are counted in the memory of the process and
// written down in one go, the way the upstream backend holds the changes of
// its charts in the memory and writes them down every twenty minutes
// (packages/backend/src/core/chart/ChartManagementService.ts). A change that
// is in the memory when the process ends is a change that is lost, and the
// charts of the instance are statistics that tolerate it, the way the charts
// of the upstream backend tolerate it. A change that lands in the memory
// before a period ended is written into the row of the period that was
// current at the flush, the way the upstream backend writes it (its core.ts
// names the handling of that window as a task it has not done yet).
const (
	// saveInterval is the time between the flushes of the memory of the
	// charts. The value is the one of the upstream backend.
	saveInterval = 20 * time.Minute

	// maxBufferedCharts is the number of the charts whose changes may wait
	// in the memory before the memory is written down out of turn. The
	// charts of the accounts are one entry each, so an instance that holds
	// room for its accounts holds room for the memory of their charts.
	maxBufferedCharts = 8192
)

var (
	// buffering reports whether the writes of the charts are counted in the
	// memory of the process.
	buffering atomic.Bool

	// flushPool is the pool the flush writes through. It is the pool of the
	// instance, which the caller that turns the buffering on hands over.
	flushPool atomic.Pointer[db.Pool]

	// bufferMu guards the memory of the charts.
	bufferMu sync.Mutex

	// buffered holds the changes that wait for the flush, by the chart and
	// the group they belong to.
	buffered map[bufferKey]*bufferedChart

	// bufferStart starts the flusher of the memory at the first change.
	bufferStart sync.Once
)

// bufferKey names the chart and the group a change belongs to.
type bufferKey struct {
	chart string
	group string
}

// bufferedChart holds the changes of one chart and one group.
type bufferedChart struct {
	def     *Definition
	amounts map[string]int
	items   map[string]map[string]struct{}
	values  map[string]int
}

// StartBuffering counts the writes of the charts in the memory of the
// process. The caller hands the pool of the instance, which the flushes
// write through.
//
// The flusher starts at the first change that lands in the memory.
func StartBuffering(pool *db.Pool) {
	flushPool.Store(pool)
	bufferMu.Lock()
	if buffered == nil {
		buffered = map[bufferKey]*bufferedChart{}
	}
	bufferMu.Unlock()
	buffering.Store(true)
	bufferStart.Do(func() {
		go runFlusher()
	})
}

// runFlusher writes the memory of the charts down every interval.
func runFlusher() {
	ticker := time.NewTicker(saveInterval)
	defer ticker.Stop()
	for range ticker.C {
		flushAll(context.WithoutCancel(context.Background()))
	}
}

// bufferCommit counts a change in the memory of the charts.
func bufferCommit(def *Definition, group *string, commit Commit) {
	key := bufferKey{chart: def.Name, group: groupValue(group)}

	bufferMu.Lock()
	defer bufferMu.Unlock()

	if buffered == nil {
		buffered = map[bufferKey]*bufferedChart{}
	}
	entry, ok := buffered[key]
	if !ok {
		entry = &bufferedChart{
			def:     def,
			amounts: map[string]int{},
			items:   map[string]map[string]struct{}{},
			values:  map[string]int{},
		}
		buffered[key] = entry
	}
	for name, value := range commit.Values {
		entry.values[name] = value
	}
	for name, amount := range commit.Amounts {
		entry.amounts[name] += amount
	}
	for name, items := range commit.Items {
		if entry.items[name] == nil {
			entry.items[name] = map[string]struct{}{}
		}
		for _, item := range items {
			entry.items[name][item] = struct{}{}
		}
	}

	// A memory that holds the changes of too many charts is a memory that
	// the flush of the interval did not keep up with, and it is written
	// down out of turn rather than grown without a bound.
	if len(buffered) > maxBufferedCharts {
		go flushAll(context.WithoutCancel(context.Background()))
	}
}

// flushAll writes the memory of the charts down.
//
// The changes of a chart and a group land in the row of the period that is
// current at the flush, and the flush goes on when one chart fails, for a
// chart that failed keeps its changes in the memory for the next flush.
func flushAll(ctx context.Context) {
	pool := flushPool.Load()
	if pool == nil {
		return
	}

	bufferMu.Lock()
	pending := buffered
	buffered = map[bufferKey]*bufferedChart{}
	bufferMu.Unlock()

	for key, entry := range pending {
		items := map[string][]string{}
		for name, set := range entry.items {
			list := make([]string, 0, len(set))
			for item := range set {
				list = append(list, item)
			}
			items[name] = list
		}

		var group *string
		if key.group != "" {
			group = &key.group
		}
		counter := &Counter{pool: pool, def: entry.def}
		commit := Commit{Amounts: entry.amounts, Items: items, Values: entry.values}
		if err := counter.commitDirect(ctx, commit, group); err != nil {
			slog.Default().Warn("the charts of the instance were not written down", "chart", key.chart, "group", key.group, "error", err)
		}
	}
}
