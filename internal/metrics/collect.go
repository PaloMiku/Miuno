/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/core/queue"
)

const (
	prefix = "miuno_"

	goroutinesName = "go_goroutines"
	allocName      = "go_memstats_alloc_bytes"
	sysName        = "go_memstats_sys_bytes"
	gcName         = "go_gc_cycles_total"

	buildName = prefix + "build_info"
	startName = prefix + "process_start_time_seconds"

	requestsName = prefix + "http_requests_total"
	durationName = prefix + "http_request_duration_seconds"

	poolName = prefix + "db_pool_conns"

	streamConnectionsName = prefix + "stream_connections"
	streamChannelsName    = prefix + "stream_channels"
	streamOverflowName    = prefix + "stream_overflow_total"
	streamClosedName      = prefix + "stream_closed_total"
	streamDroppedName     = prefix + "stream_publish_dropped_total"

	rateLimitFailOpenName = prefix + "ratelimit_fail_open_total"

	queueJobsName = prefix + "queue_jobs"

	helpBuild             = "The build of the instance, with a value of one."
	helpStart             = "The moment the process of the instance started, in seconds since the epoch."
	helpGoroutines        = "The number of the goroutines that run."
	helpAlloc             = "The bytes of the heap that are in use."
	helpSys               = "The bytes of the memory that Go took from the operating system."
	helpGC                = "The number of the collections of the garbage."
	helpRequests          = "The requests of the instance, by method and by status code."
	helpDuration          = "The time a request of the instance takes, in seconds."
	helpPool              = "The connections of the pool of the database, in every state."
	helpConnections       = "The connections of the stream that are open."
	helpSubscriptions     = "The channels the connections of the stream are subscribed to."
	helpOverflow          = "The connections of the stream that were closed because the client did not read its messages."
	helpDropped           = "The events of the stream that were dropped because the hub did not take them in time."
	helpClosed            = "The connections of the stream that ended, by the code of the close frame."
	helpQueue             = "The jobs of the queues of the instance, by queue and by state."
	helpRateLimitFailOpen = "The checks of the limits that were answered without the count of them, because the Redis of the limits did not answer."
)

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// Methods are the values of the label of the method of a request.
var Methods = []string{
	"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "OTHER",
}

func methodOf(method string) string {
	for _, known := range Methods {
		if method == known {
			return method
		}
	}
	return "OTHER"
}

func statusOf(status int) string {
	if status < 100 || status > 999 {
		status = 500
	}
	return string([]byte{byte('0' + status/100), byte('0' + status/10%10), byte('0' + status%10)})
}

// Label is one label of a declared measure.
type Label struct {
	Name  string
	Value string
}

// L returns a label of a declared measure.
func L(name, value string) Label { return Label{Name: name, Value: value} }

var registry = prometheus.NewRegistry()

func register(c prometheus.Collector) {
	if err := registry.Register(c); err != nil {
		panic(fmt.Sprintf("metrics: %v", err))
	}
}

// Handler returns the HTTP handler that serves the measures.
func Handler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}

// DeclareGaugeFunc registers a gauge whose value is asked for at every scrape.
func DeclareGaugeFunc(name, help string, read func() float64, labels ...Label) {
	constLabels := make(prometheus.Labels, len(labels))
	for _, label := range labels {
		constLabels[label.Name] = label.Value
	}
	register(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name:        name,
		Help:        help,
		ConstLabels: constLabels,
	}, read))
}

var (
	requests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: requestsName,
		Help: helpRequests,
	}, []string{"method", "status"})
	durations = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    durationName,
		Help:    helpDuration,
		Buckets: durationBuckets,
	}, []string{"method"})

	streamConnections = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: streamConnectionsName,
		Help: helpConnections,
	})
	streamOverflow = prometheus.NewCounter(prometheus.CounterOpts{
		Name: streamOverflowName,
		Help: helpOverflow,
	})
	streamDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: streamDroppedName,
		Help: helpDropped,
	})
	streamClosed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: streamClosedName,
		Help: helpClosed,
	}, []string{"code"})
	rateLimitFailOpen = prometheus.NewCounter(prometheus.CounterOpts{
		Name: rateLimitFailOpenName,
		Help: helpRateLimitFailOpen,
	})
)

// Serve records one request of the HTTP surface of the instance.
func Serve(method string, status int, elapsed float64) {
	name, code := methodOf(method), statusOf(status)
	requests.WithLabelValues(name, code).Inc()
	durations.WithLabelValues(name).Observe(elapsed)
}

// StreamConnectionOpened records a connection of the stream that was opened.
func StreamConnectionOpened() { streamConnections.Inc() }

// StreamConnectionClosed records a connection of the stream that was closed.
func StreamConnectionClosed() { streamConnections.Dec() }

// StreamOverflow records a connection of the stream that was closed because
// its client did not read the messages of it.
func StreamOverflow() { streamOverflow.Inc() }

// StreamPublishDropped records an event that the hub of the stream dropped
// because its writer did not take it in time.
func StreamPublishDropped() { streamDropped.Inc() }

// RateLimitFailOpen records a check of the limits that the limiter answered
// without the count of it.
func RateLimitFailOpen() { rateLimitFailOpen.Inc() }

// StreamClosed records one connection of the stream that ended, by the code
// of the close frame of the peer.
func StreamClosed(code int) {
	streamClosed.WithLabelValues(closeCodeOf(code)).Inc()
}

func closeCodeOf(code int) string {
	switch code {
	case 1000, 1001, 1002, 1003, 1005, 1006, 1007, 1008, 1009, 1010, 1011, 1012, 1013, 1014, 1015:
		return strconv.Itoa(code)
	case -1:
		return "none"
	default:
		return "other"
	}
}

// PoolStat is the pool of the database as the measures read it.
type PoolStat interface {
	Stat() *pgxpool.Stat
}

// ObservePool registers the measures of the pool of the database.
func ObservePool(pool PoolStat) {
	if pool == nil {
		return
	}

	for _, state := range poolStates {
		state := state
		DeclareGaugeFunc(poolName, helpPool,
			func() float64 { return float64(state.take(pool.Stat())) },
			L("state", state.name))
	}
}

var poolStates = []struct {
	name string
	take func(*pgxpool.Stat) int32
}{
	{"acquired", func(s *pgxpool.Stat) int32 { return s.AcquiredConns() }},
	{"idle", func(s *pgxpool.Stat) int32 { return s.IdleConns() }},
	{"total", func(s *pgxpool.Stat) int32 { return s.TotalConns() }},
	{"max", func(s *pgxpool.Stat) int32 { return s.MaxConns() }},
	{"constructing", func(s *pgxpool.Stat) int32 { return s.ConstructingConns() }},
}

const queueCountTimeout = time.Second

// QueueCounter asks the queues of the instance for the counts of a queue.
type QueueCounter func(ctx context.Context, name string) (queue.Counts, error)

var queueStateNames = []string{"waiting", "active", "completed", "failed", "delayed"}

type queueCollector struct {
	counts QueueCounter
	desc   *prometheus.Desc
}

func (c queueCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc }

func (c queueCollector) Collect(ch chan<- prometheus.Metric) {
	held := make([]queue.Counts, len(queue.Types))
	failed := make([]bool, len(queue.Types))

	var wg sync.WaitGroup
	for i, name := range queue.Types {
		i, name := i, name
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), queueCountTimeout)
			defer cancel()

			answer, err := c.counts(ctx, name)
			if err != nil {
				failed[i] = true
				return
			}
			held[i] = answer
		}()
	}
	wg.Wait()

	for i, name := range queue.Types {
		for _, state := range queueStateNames {
			value := math.NaN()
			if !failed[i] {
				value = countOf(held[i], state)
			}
			ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, value, name, state)
		}
	}
}

// ObserveQueues registers the measures of the queues of the instance.
func ObserveQueues(counts QueueCounter) {
	if counts == nil {
		return
	}
	register(queueCollector{
		counts: counts,
		desc:   prometheus.NewDesc(queueJobsName, helpQueue, []string{"queue", "state"}, nil),
	})
}

func countOf(held queue.Counts, state string) float64 {
	switch state {
	case "waiting":
		return float64(held.Waiting)
	case "active":
		return float64(held.Active)
	case "completed":
		return float64(held.Completed)
	case "failed":
		return float64(held.Failed)
	default:
		return float64(held.Delayed)
	}
}

var startedAt = time.Now()

func registerRuntime() {
	var stats runtime.MemStats
	read := func() runtime.MemStats {
		runtime.ReadMemStats(&stats)
		return stats
	}

	DeclareGaugeFunc(buildName, helpBuild, func() float64 { return 1 },
		L("name", appinfo.Name),
		L("version", appinfo.Version),
		L("go_version", runtime.Version()))

	DeclareGaugeFunc(startName, helpStart, func() float64 { return float64(startedAt.UnixNano()) / 1e9 })
	DeclareGaugeFunc(goroutinesName, helpGoroutines, func() float64 { return float64(runtime.NumGoroutine()) })
	DeclareGaugeFunc(allocName, helpAlloc, func() float64 { return float64(read().Alloc) })
	DeclareGaugeFunc(sysName, helpSys, func() float64 { return float64(read().Sys) })

	register(prometheus.NewCounterFunc(prometheus.CounterOpts{
		Name: gcName,
		Help: helpGC,
	}, func() float64 { return float64(read().NumGC) }))
}

// Init registers the measures of the instance.
func Init(subscriptions func() float64) {
	initOnce.Do(func() {
		registerRuntime()
		register(requests)
		register(durations)
		for _, method := range Methods {
			durations.WithLabelValues(method)
		}

		register(streamConnections)
		register(streamOverflow)
		register(streamDropped)
		register(streamClosed)
		register(rateLimitFailOpen)
		if subscriptions != nil {
			DeclareGaugeFunc(streamChannelsName, helpSubscriptions, subscriptions)
		}
	})
}

var initOnce sync.Once

const (
	perfQueryTimeout = 2 * time.Second

	perfCacheHitsName             = prefix + "perf_cache_hits_total"
	perfCacheMissesName           = prefix + "perf_cache_misses_total"
	perfCacheLoadsName            = prefix + "perf_cache_loads_total"
	perfCacheErrorsName           = prefix + "perf_cache_errors_total"
	perfCacheRedisErrorsName      = prefix + "perf_cache_redis_errors_total"
	perfCacheBypassesName         = prefix + "perf_cache_bypasses_total"
	perfCacheMergedName           = prefix + "perf_cache_merged_total"
	perfCacheEntriesName          = prefix + "perf_cache_entries"
	perfCacheBytesName            = prefix + "perf_cache_bytes"
	perfCacheRedisOpenName        = prefix + "perf_cache_redis_open"
	perfCacheRedisEnabledName     = prefix + "perf_cache_redis_enabled"
	reactionOutboxPendingName     = prefix + "reaction_outbox_pending"
	reactionOutboxFailedName      = prefix + "reaction_outbox_failed"
	reactionOutboxOldestAgeName   = prefix + "reaction_outbox_oldest_age_seconds"
	reactionOutboxLastAppliedName = prefix + "reaction_outbox_last_applied_age_seconds"
	perfConfigVersionName         = prefix + "perf_config_version"

	helpPerfCacheHits             = "The hits of the performance cache, by layer."
	helpPerfCacheMisses           = "The misses of the performance cache."
	helpPerfCacheLoads            = "The loads of a value of the performance cache from its source."
	helpPerfCacheErrors           = "The errors of the loaders of the performance cache."
	helpPerfCacheRedisErrors      = "The errors of the Redis of the performance cache."
	helpPerfCacheBypasses         = "The reads of the performance cache that bypassed it."
	helpPerfCacheMerged           = "The calls of the performance cache that joined a load already running."
	helpPerfCacheEntries          = "The entries of the in-process cache of the performance cache."
	helpPerfCacheBytes            = "The bytes of the entries of the in-process cache."
	helpPerfCacheRedisOpen        = "Whether the circuit of the Redis of the performance cache is open."
	helpPerfCacheRedisEnabled     = "Whether the performance cache has a Redis."
	helpReactionOutboxPending     = "The reaction counter movements that wait to be applied."
	helpReactionOutboxFailed      = "The pending reaction counter movements whose last attempt failed."
	helpReactionOutboxOldestAge   = "The age in seconds of the oldest pending reaction counter movement."
	helpReactionOutboxLastApplied = "The age in seconds of the last applied reaction counter movement."
	helpPerfConfigVersion         = "The version of the performance settings, by side."
)

// CacheState is the snapshot of the performance cache that the measures read.
type CacheState struct {
	HitsL1       uint64
	HitsL2       uint64
	Misses       uint64
	Loads        uint64
	Errors       uint64
	RedisErrors  uint64
	Bypassed     uint64
	Merged       uint64
	Entries      int
	Bytes        int64
	RedisOpen    bool
	RedisEnabled bool
}

// OutboxState is the snapshot of the reaction outbox that the measures read.
type OutboxState struct {
	Pending         int64
	Failed          int64
	OldestPendingAt time.Time
	LastAppliedAt   time.Time
}

// ConfigVersionState is the snapshot of the performance settings version.
type ConfigVersionState struct {
	DesiredVersion int64
	AppliedVersion int64
}

// PerformanceReport is the snapshot that the measures of the performance
// subsystem read once for one scrape.
type PerformanceReport struct {
	Cache         CacheState
	Outbox        OutboxState
	ConfigVersion ConfigVersionState
	DatabaseOK    bool
}

type perfCollector struct {
	read func(context.Context) PerformanceReport

	cacheHits             *prometheus.Desc
	cacheMisses           *prometheus.Desc
	cacheLoads            *prometheus.Desc
	cacheErrors           *prometheus.Desc
	cacheRedisErrors      *prometheus.Desc
	cacheBypasses         *prometheus.Desc
	cacheMerged           *prometheus.Desc
	cacheEntries          *prometheus.Desc
	cacheBytes            *prometheus.Desc
	cacheRedisOpen        *prometheus.Desc
	cacheRedisEnabled     *prometheus.Desc
	reactionOutboxPending *prometheus.Desc
	reactionOutboxFailed  *prometheus.Desc
	reactionOutboxOldest  *prometheus.Desc
	reactionOutboxLast    *prometheus.Desc
	configVersion         *prometheus.Desc
}

func newPerfCollector(read func(context.Context) PerformanceReport) *perfCollector {
	return &perfCollector{
		read:                  read,
		cacheHits:             prometheus.NewDesc(perfCacheHitsName, helpPerfCacheHits, []string{"layer"}, nil),
		cacheMisses:           prometheus.NewDesc(perfCacheMissesName, helpPerfCacheMisses, nil, nil),
		cacheLoads:            prometheus.NewDesc(perfCacheLoadsName, helpPerfCacheLoads, nil, nil),
		cacheErrors:           prometheus.NewDesc(perfCacheErrorsName, helpPerfCacheErrors, nil, nil),
		cacheRedisErrors:      prometheus.NewDesc(perfCacheRedisErrorsName, helpPerfCacheRedisErrors, nil, nil),
		cacheBypasses:         prometheus.NewDesc(perfCacheBypassesName, helpPerfCacheBypasses, nil, nil),
		cacheMerged:           prometheus.NewDesc(perfCacheMergedName, helpPerfCacheMerged, nil, nil),
		cacheEntries:          prometheus.NewDesc(perfCacheEntriesName, helpPerfCacheEntries, nil, nil),
		cacheBytes:            prometheus.NewDesc(perfCacheBytesName, helpPerfCacheBytes, nil, nil),
		cacheRedisOpen:        prometheus.NewDesc(perfCacheRedisOpenName, helpPerfCacheRedisOpen, nil, nil),
		cacheRedisEnabled:     prometheus.NewDesc(perfCacheRedisEnabledName, helpPerfCacheRedisEnabled, nil, nil),
		reactionOutboxPending: prometheus.NewDesc(reactionOutboxPendingName, helpReactionOutboxPending, nil, nil),
		reactionOutboxFailed:  prometheus.NewDesc(reactionOutboxFailedName, helpReactionOutboxFailed, nil, nil),
		reactionOutboxOldest:  prometheus.NewDesc(reactionOutboxOldestAgeName, helpReactionOutboxOldestAge, nil, nil),
		reactionOutboxLast:    prometheus.NewDesc(reactionOutboxLastAppliedName, helpReactionOutboxLastApplied, nil, nil),
		configVersion:         prometheus.NewDesc(perfConfigVersionName, helpPerfConfigVersion, []string{"kind"}, nil),
	}
}

func (c *perfCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.cacheHits
	ch <- c.cacheMisses
	ch <- c.cacheLoads
	ch <- c.cacheErrors
	ch <- c.cacheRedisErrors
	ch <- c.cacheBypasses
	ch <- c.cacheMerged
	ch <- c.cacheEntries
	ch <- c.cacheBytes
	ch <- c.cacheRedisOpen
	ch <- c.cacheRedisEnabled
	ch <- c.reactionOutboxPending
	ch <- c.reactionOutboxFailed
	ch <- c.reactionOutboxOldest
	ch <- c.reactionOutboxLast
	ch <- c.configVersion
}

func (c *perfCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), perfQueryTimeout)
	defer cancel()
	report := c.read(ctx)

	counter := func(desc *prometheus.Desc, value float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(desc, prometheus.CounterValue, value, labels...)
	}
	gauge := func(desc *prometheus.Desc, value float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, labels...)
	}

	counter(c.cacheHits, float64(report.Cache.HitsL1), "l1")
	counter(c.cacheHits, float64(report.Cache.HitsL2), "l2")
	counter(c.cacheMisses, float64(report.Cache.Misses))
	counter(c.cacheLoads, float64(report.Cache.Loads))
	counter(c.cacheErrors, float64(report.Cache.Errors))
	counter(c.cacheRedisErrors, float64(report.Cache.RedisErrors))
	counter(c.cacheBypasses, float64(report.Cache.Bypassed))
	counter(c.cacheMerged, float64(report.Cache.Merged))

	gauge(c.cacheEntries, float64(report.Cache.Entries))
	gauge(c.cacheBytes, float64(report.Cache.Bytes))
	gauge(c.cacheRedisOpen, boolValue(report.Cache.RedisOpen))
	gauge(c.cacheRedisEnabled, boolValue(report.Cache.RedisEnabled))

	databaseValue := func(take func(*PerformanceReport) float64) float64 {
		if !report.DatabaseOK {
			return math.NaN()
		}
		return take(&report)
	}
	gauge(c.reactionOutboxPending, databaseValue(func(r *PerformanceReport) float64 {
		return float64(r.Outbox.Pending)
	}))
	gauge(c.reactionOutboxFailed, databaseValue(func(r *PerformanceReport) float64 {
		return float64(r.Outbox.Failed)
	}))
	gauge(c.reactionOutboxOldest, databaseValue(func(r *PerformanceReport) float64 {
		if r.Outbox.Pending == 0 {
			return 0
		}
		if r.Outbox.OldestPendingAt.IsZero() {
			return math.NaN()
		}
		return time.Since(r.Outbox.OldestPendingAt).Seconds()
	}))
	gauge(c.reactionOutboxLast, databaseValue(func(r *PerformanceReport) float64 {
		if r.Outbox.LastAppliedAt.IsZero() {
			return math.NaN()
		}
		return time.Since(r.Outbox.LastAppliedAt).Seconds()
	}))
	gauge(c.configVersion, databaseValue(func(r *PerformanceReport) float64 {
		return float64(r.ConfigVersion.DesiredVersion)
	}), "desired")
	gauge(c.configVersion, float64(report.ConfigVersion.AppliedVersion), "applied")
}

// ObservePerformance registers the measures of the performance cache, the
// reaction outbox and the settings convergence.
func ObservePerformance(read func(context.Context) PerformanceReport) {
	if read == nil {
		return
	}
	register(newPerfCollector(read))
}

func boolValue(value bool) float64 {
	if value {
		return 1
	}
	return 0
}
