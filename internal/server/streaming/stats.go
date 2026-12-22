/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"context"
	"math"
	"runtime"
	"runtime/metrics"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/serverinfo"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The intervals of the measures of the instance.
//
// The upstream backend reads the measures of the instance every two seconds
// and the measures of the queues every ten seconds.
const (
	// serverStatsInterval is the time between two measures of the instance.
	serverStatsInterval = 2 * time.Second
	// queueStatsInterval is the time between two measures of the queues.
	queueStatsInterval = 10 * time.Second
	// queueStatsTimeout is the time the measures of the queues wait for the
	// backend to answer.
	queueStatsTimeout = 5 * time.Second
)

// publishServerStats publishes the measures of the instance.
//
// The rules are the ones of the upstream ServerStatsService: the measures are
// read every two seconds, and they are only read when the instance asks for
// them. The setting is read on every tick so that turning the statistics on
// or off takes effect without a restart.
func (s *Server) publishServerStats(ctx context.Context) {
	ticker := time.NewTicker(serverStatsInterval)
	defer ticker.Stop()

	reader := newCPUReader()
	traffic := serverinfo.NewTrafficReader()
	for {
		settings, err := meta.Load(ctx, s.pool)
		if err != nil {
			if ctx.Err() == nil {
				s.logger.Error("read the settings of the instance", "error", err)
			}
		} else if settings.EnableServerMachineStats {
			s.publishStats(ctx, "serverStats", serverStats(reader.read(), traffic.Read()))
		} else {
			s.clearStats("serverStats")
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// publishQueueStats publishes the measures of the queues.
//
// The rules are the ones of the upstream QueueStatsService: the measures are
// read every ten seconds.
func (s *Server) publishQueueStats(ctx context.Context) {
	ticker := time.NewTicker(queueStatsInterval)
	defer ticker.Stop()

	for {
		s.publishStats(ctx, "queueStats", s.queueStats(ctx))

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// publishStats publishes one measure of the instance.
func (s *Server) publishStats(ctx context.Context, name string, body map[string]any) {
	if ctx.Err() != nil {
		return
	}

	s.rememberStats(name, body)

	s.hub.Publish(stream.Event{
		Type: name,
		Body: stream.StatsEvent{Type: name, Body: body},
	})
}

// statsLogLength is the number of measures that are kept.
//
// The upstream backend keeps the measures of the last two hundred ticks.
const statsLogLength = 200

// clearStats forgets the measures of a channel that are no longer published.
func (s *Server) clearStats(name string) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()

	delete(s.statsLogs, name)
}

// rememberStats keeps the measure in the log of its channel.
func (s *Server) rememberStats(name string, body map[string]any) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()

	log := append([]map[string]any{body}, s.statsLogs[name]...)
	if len(log) > statsLogLength {
		log = log[:statsLogLength]
	}
	s.statsLogs[name] = log
}

// statsLog returns the measures that were published.
//
// The rules are the ones of the upstream ServerStatsService: the measures of
// the last ticks are kept, and the client asks for as many of them as it
// wants.
func (s *Server) statsLog(name string, length *int) []map[string]any {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()

	log := s.statsLogs[name]

	count := len(log)
	if length != nil && *length >= 0 && *length < count {
		count = *length
	}

	out := make([]map[string]any, 0, len(log))
	out = append(out, log[:count]...)
	return out
}

// serverStats returns the measures of the instance.
//
// The rules are the ones of the upstream ServerStatsService: the use of the
// processor, the use of the memory, the traffic of the network and the traffic
// of the disk are told.
func serverStats(cpu float64, traffic serverinfo.Traffic) map[string]any {
	return map[string]any{
		"cpu": cpu,
		"mem": memoryStats(),
		"net": map[string]any{
			"rx": round(traffic.NetRx, 1),
			"tx": round(traffic.NetTx, 1),
		},
		"fs": map[string]any{
			"r": round(traffic.FsRead, 1),
			"w": round(traffic.FsWrite, 1),
		},
	}
}

// memoryStats returns the use of the memory of the process.
//
// The rules are the ones of the upstream ServerStatsService: the memory that
// is in use and the memory that is active are told in bytes.
func memoryStats() map[string]any {
	samples := []metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/memory/classes/heap/objects:bytes"},
	}
	metrics.Read(samples)

	total := metricFloat(samples[0])
	released := metricFloat(samples[1])
	objects := metricFloat(samples[2])

	// The memory the process holds from the machine.
	used := total - released
	if used < 0 {
		used = 0
	}

	return map[string]any{
		"used":   round(used, 1),
		"active": round(objects, 1),
	}
}

// queueStats returns the measures of the queues.
//
// The rules are the ones of the upstream QueueStatsService: the measures of
// the queue of the deliveries and of the queue of the inbox are told, and the
// jobs that became active since the previous tick are counted beside the
// jobs that wait, that are active and that are delayed.
//
// An instance that runs no queue of the jobs tells zero for every measure.
func (s *Server) queueStats(ctx context.Context) map[string]any {
	backend := s.queueBackend()
	return map[string]any{
		"deliver": s.queueStatsOf(ctx, backend, "deliver"),
		"inbox":   s.queueStatsOf(ctx, backend, "inbox"),
	}
}

// queueBackend returns the storage of the jobs of the queues of the instance.
func (s *Server) queueBackend() queue.Backend {
	if s == nil || s.deps == nil {
		return nil
	}
	return s.deps.Queue
}

// queueStatsOf returns the measures of one queue.
func (s *Server) queueStatsOf(ctx context.Context, backend queue.Backend, name string) map[string]any {
	if backend == nil {
		return emptyQueueStats()
	}

	readCtx, cancel := context.WithTimeout(ctx, queueStatsTimeout)
	defer cancel()

	counts, err := backend.Counts(readCtx, name)
	if err != nil {
		if ctx.Err() == nil && s.logger != nil {
			s.logger.Warn("read the measures of the queue", "queue", name, "error", err)
		}
		return emptyQueueStats()
	}

	activeSincePrevTick := 0
	if activity, ok := backend.(queue.TickActivity); ok {
		activeSincePrevTick = activity.ActiveSincePrevTick(name)
	}

	return map[string]any{
		"activeSincePrevTick": activeSincePrevTick,
		"active":              counts.Active,
		"waiting":             counts.Waiting,
		"delayed":             counts.Delayed,
	}
}

// emptyQueueStats returns the measures of a queue that holds no job.
func emptyQueueStats() map[string]any {
	return map[string]any{
		"activeSincePrevTick": 0,
		"active":              0,
		"waiting":             0,
		"delayed":             0,
	}
}

// cpuReader reads the use of the processor of the process.
//
// The upstream backend reads the use of the processor of the machine, which
// the runtime of Go does not tell. The port reads the use of the processor of
// the process instead, which is the part of the machine the instance uses.
type cpuReader struct {
	// previous holds the seconds of the processor the process used the last
	// time it was read.
	previous float64
	// at holds the moment the processor was read the last time.
	at time.Time
	// started holds the seconds of the processor the process used when the
	// reader was made, for the average of the whole run of the process.
	started float64
	// since holds the moment the reader was made.
	since time.Time
}

// newCPUReader returns a reader that already read the processor once.
func newCPUReader() *cpuReader {
	r := &cpuReader{}
	seconds := cpuSeconds()
	r.previous, r.started = seconds, seconds
	r.at, r.since = time.Now(), time.Now()
	return r
}

// read returns the use of the processor of the process, in percent.
//
// The rules are the ones of the upstream ServerStatsService: the use of the
// processor of the machine is told in percent, with three decimals.
//
// The counter of the runtime is written when the runtime accounts for the time
// it used rather than continuously, so a short window sees no change at all and
// then the whole of it. The reading therefore falls back to the average of the
// whole run of the process, which is a number that moves even when the window
// of the reading has seen nothing.
func (r *cpuReader) read() float64 {
	now := time.Now()
	seconds := cpuSeconds()

	elapsed := now.Sub(r.at).Seconds()
	used := seconds - r.previous

	r.previous = seconds
	r.at = now

	if elapsed <= 0 {
		return 0
	}

	// The upstream backend reads the use of the processor of the machine, so
	// the use of the process is scaled to the number of the processors of the
	// machine.
	value := (used / elapsed) * 100 / float64(runtime.NumCPU())
	if used <= 0 {
		total := now.Sub(r.since).Seconds()
		if total <= 0 {
			return 0
		}
		value = ((seconds - r.started) / total) * 100 / float64(runtime.NumCPU())
	}
	return round(value, 3)
}

// cpuSeconds returns the seconds of the processor the process used.
func cpuSeconds() float64 {
	samples := []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}}
	metrics.Read(samples)
	return metricFloat(samples[0])
}

// metricFloat reads a measure of the runtime as a number.
//
// The measures of the runtime are not all of one kind: the bytes of the memory
// are counted as an unsigned integer, and a reader that took the floating point
// kind alone read every number of the memory as zero, which is a chart of the
// memory that never moves.
//
// A measure that is not there reads as zero.
func metricFloat(sample metrics.Sample) float64 {
	switch sample.Value.Kind() {
	case metrics.KindFloat64:
		return sample.Value.Float64()
	case metrics.KindUint64:
		return float64(sample.Value.Uint64())
	default:
		return 0
	}
}

// round rounds a number to the given number of decimals.
//
// The rule is the one of the upstream ServerStatsService, which rounds the
// measures of the instance.
func round(value float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(value*factor) / factor
}
