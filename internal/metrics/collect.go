/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import (
	"context"
	"math"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/core/queue"
)

// The rules of the names of the measures.
//
// The name of the port is written into the names of the measures of the
// instance, because the measures of several software on one machine share the
// storage of the scrapes. The measures of Go itself keep the names of the
// ecosystem of Go instead: the client library of Prometheus writes them under
// those names, and the dashboards and the alerts that are written for a
// service of Go read them by those names.
const (
	prefix = "miuno_"

	// The name `go_goroutines` is the one of the client library, and it is
	// kept as it is.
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

	noteLotteryDrawAttemptsName       = prefix + "note_lottery_draw_attempts_total"
	noteLotteryNotificationDeliveries = prefix + "note_lottery_notification_deliveries_total"

	aiRequestsName = prefix + "ai_requests_total"

	// The help texts. The format writes one of them for every name and for
	// every series of that name, so they are declared once.
	helpBuild                             = "The build of the instance, with a value of one."
	helpStart                             = "The moment the process of the instance started, in seconds since the epoch."
	helpGoroutines                        = "The number of the goroutines that run."
	helpAlloc                             = "The bytes of the heap that are in use."
	helpSys                               = "The bytes of the memory that Go took from the operating system."
	helpGC                                = "The number of the collections of the garbage."
	helpRequests                          = "The requests of the instance, by method and by status code."
	helpDuration                          = "The time a request of the instance takes, in seconds."
	helpPool                              = "The connections of the pool of the database, in every state."
	helpConnections                       = "The connections of the stream that are open."
	helpSubscriptions                     = "The channels the connections of the stream are subscribed to."
	helpOverflow                          = "The connections of the stream that were closed because the client did not read its messages."
	helpDropped                           = "The events of the stream that were dropped because the hub did not take them in time."
	helpClosed                            = "The connections of the stream that ended, by the code of the close frame."
	helpQueue                             = "The jobs of the queues of the instance, by queue and by state."
	helpRateLimitFailOpen                 = "The checks of the limits that were answered without the count of them, because the Redis of the limits did not answer."
	helpNoteLotteryDrawAttempts           = "The attempts to draw due note lotteries, by outcome."
	helpNoteLotteryNotificationDeliveries = "The note lottery notification deliveries, by outcome."
	helpAIRequests                        = "The requests of the AI features of the instance, by feature and by outcome."
)

// durationBuckets are the buckets of the measure of the time a request takes.
//
// The bounds are the ones of the plan of the hardening (docs/plan, A3): five
// milliseconds under a request of the API, ten seconds over the delivery of a
// picture of the web.
var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// Methods are the values of the label of the method of a request.
//
// A request of a method that is not named here is counted under `OTHER`, so
// that the values of the label in the document are the values above and do
// not follow whatever a client sends.
var Methods = []string{
	"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "OTHER",
}

// methodOf returns the value of the label of the method of a request.
func methodOf(method string) string {
	for _, known := range Methods {
		if method == known {
			return method
		}
	}
	return "OTHER"
}

// statusOf returns the value of the label of the status of a request.
//
// The value is three digits, which is a set of a thousand at most and of a
// dozen in practice: the status a handler answers with comes from the code of
// the standard library and from the envelope of the errors of the upstream
// backend, and both of them are closed sets. A status that is not three
// digits is counted as a server error, because a handler that writes one has
// broken the protocol of the HTTP and the reader of the measures is to see it.
func statusOf(status int) string {
	if status < 100 || status > 999 {
		status = 500
	}
	return string([]byte{byte('0' + status/100), byte('0' + status/10%10), byte('0' + status%10)})
}

// servedPair is the measure of the requests of one pair of the values of the
// labels of a request.
type servedPair struct {
	requests *typed[*Counter]
}

// served holds the pairs of the measures of the labels of the requests.
//
// The pairs come into being as the instance serves the requests of them and
// they stay for as long as the instance runs: the pairs of an instance that
// runs are a few dozen, and a pair that is dropped takes the history of it
// away from the document.
var (
	servedMu sync.Mutex
	served   = map[string]*servedPair{}

	// durations holds the measure of the time of the requests, one series per
	// method.
	//
	// The series is declared once per method and not once per status, because
	// the duration of a request has nothing to do with the status it answered
	// with, and a series per pair of the labels would be a series per pair of
	// a method and of a status that the instance may answer with.
	durations = map[string]*typed[*Histogram]{}
)

// Serve records one request of the HTTP surface of the instance.
//
// The method and the status are the labels of the measures, and the values of
// both of them come from a list this package names: the path of a request is
// not a label, because the number of the paths of an instance grows with the
// traffic of it and every value of a label is a series that a scraper holds.
//
// The path of the health of the instance and the path of the measures are not
// recorded. A scrape of the measures is a request that the document of the
// measures would count, so every scrape would add a sample of a duration that
// the reader is in the middle of reading, and the health of the instance is
// polled by whatever watches the instance at a rate that has nothing to do
// with the traffic of the instance. The connection of the stream is not
// recorded either: it lasts for as long as the browser of a user is open, so
// its duration is a fact about the browser, and the measures of the stream
// count the connections themselves.
func Serve(method string, status int, elapsed float64) {
	name, code := methodOf(method), statusOf(status)
	key := name + "\x00" + code

	servedMu.Lock()
	defer servedMu.Unlock()

	pair, ok := served[key]
	if !ok {
		pair = &servedPair{
			requests: Add(requestsName, helpRequests, L("method", name), L("status", code)),
		}
		served[key] = pair
	}

	pair.requests.value.Inc()
	durationOf(name).value.Observe(elapsed)
}

// durationOf returns the measure of the time of a method, and declares it when
// the method has none.
//
// The caller holds the lock of the served pairs, because the declaration of a
// series walks the registry of the measures and the two declarations of one
// method from two requests would be the second declaration of a series that the
// registry refuses.
func durationOf(method string) *typed[*Histogram] {
	duration, ok := durations[method]
	if !ok {
		duration = DeclareHistogram(durationName, helpDuration, durationBuckets, L("method", method))
		durations[method] = duration
	}
	return duration
}

// The measures of the stream of the instance.
//
// The gauge of the connections is kept here rather than asked for at every
// scrape, because the number of the connections of the stream is the number
// the server of the stream counts at the handshake and at the end of a
// connection, and no other part of the instance sees either moment.
//
// The gauges are declared here and not at the moment the first connection opens,
// because a document that carries a series only after the first connection is a
// document whose reader cannot tell an instance that serves no connection from
// an instance that serves no series of the measure.
var (
	streamConnections = NewGauge()
	// streamOverflow counts the connections that were dropped for a slow
	// client, and it is declared here for the reason the gauges are.
	streamOverflow = Add(streamOverflowName, helpOverflow)
	// streamDropped counts the events that the hub of the stream dropped
	// because the writer of it did not take them in time, and it is declared
	// here for the reason the gauges are.
	streamDropped = Add(streamDroppedName, helpDropped)
	// rateLimitFailOpen counts the checks of the limits that the limiter of
	// the instance answered without the count of them, because the Redis of
	// the counts did not answer. It is declared here and not at the moment
	// the first check fails, for the reason the gauges of the stream are: a
	// document that carries the series only after the Redis stopped is a
	// document whose reader cannot tell an instance that fails open from an
	// instance that holds no limit at all.
	rateLimitFailOpen              = Add(rateLimitFailOpenName, helpRateLimitFailOpen)
	noteLotteryDrawSuccess         = Add(noteLotteryDrawAttemptsName, helpNoteLotteryDrawAttempts, L("result", "success"))
	noteLotteryDrawFailure         = Add(noteLotteryDrawAttemptsName, helpNoteLotteryDrawAttempts, L("result", "failure"))
	noteLotteryNotificationSuccess = Add(noteLotteryNotificationDeliveries, helpNoteLotteryNotificationDeliveries, L("result", "success"))
	noteLotteryNotificationFailure = Add(noteLotteryNotificationDeliveries, helpNoteLotteryNotificationDeliveries, L("result", "failure"))

	aiRequestSuccess = addAIRequests("success")
	aiRequestFailure = addAIRequests("failure")
)

// aiFeatureNames names the AI features whose requests the instance measures.
//
// The values are a closed set, so that the series of the measures are a set
// that an instance holds from the start and not a set that grows with what a
// request asks for.
var aiFeatureNames = []string{"translate", "summary"}

func addAIRequests(result string) map[string]*typed[*Counter] {
	out := make(map[string]*typed[*Counter], len(aiFeatureNames))
	for _, feature := range aiFeatureNames {
		out[feature] = Add(aiRequestsName, helpAIRequests, L("feature", feature), L("result", result))
	}
	return out
}

// AIRecord records the outcome of one request of an AI feature.
func AIRecord(feature string, succeeded bool) {
	if succeeded {
		if c, ok := aiRequestSuccess[feature]; ok {
			c.value.Inc()
		}
		return
	}
	if c, ok := aiRequestFailure[feature]; ok {
		c.value.Inc()
	}
}

// registerStream binds the gauges of the stream to their series.
//
// The measure of the channels is the number of the subscriptions of the hub of
// the stream of the instance, and it is handed as a function rather than read
// from a gauge that the server of the stream wrote: the hub is the one holder
// of the subscriptions, and a copy of a count of it would be a copy taken at
// some moment between the two scrapes.
func registerStream(subscriptions func() float64) {
	DeclareGaugeFunc(streamConnectionsName, helpConnections, streamConnections.Value)
	if subscriptions != nil {
		DeclareGaugeFunc(streamChannelsName, helpSubscriptions, subscriptions)
	}
}

// StreamConnectionOpened records a connection of the stream that was opened.
func StreamConnectionOpened() { streamConnections.Inc() }

// StreamConnectionClosed records a connection of the stream that was closed.
//
// It is the counterpart of the open and it is called once for a connection,
// because a connection that is counted twice closed takes a connection that
// another connection holds.
func StreamConnectionClosed() { streamConnections.Dec() }

// StreamOverflow records a connection of the stream that was closed because
// its client did not read the messages of it.
//
// The measure is the comparison of the back pressure before and after the
// change that hands the client an overflow frame instead of closing the
// connection, so it counts the closures and not the messages that a slow
// client missed: a message that was dropped is not a connection the instance
// gave up on.
func StreamOverflow() { streamOverflow.value.Inc() }

// StreamPublishDropped records an event that the hub of the stream dropped
// because its writer did not take it in time.
//
// The writer spends one round trip to the Redis on every event, so a Redis
// that stopped answering makes it miss the pace of the callers: the hub of the
// stream drops the events of the callers beyond a full queue rather than
// holding the writes of the instance behind the Redis. The measure is how the
// operator learns that the clients of the instance are missing events, which
// a client cannot tell from an event that nobody made.
func StreamPublishDropped() { streamDropped.value.Inc() }

// RateLimitFailOpen records a check of the limits that the limiter answered
// without the count of it.
//
// The limiter of the instance fails open on purpose: a Redis that stopped
// answering holds the counts of the windows, and an instance that refused
// every call for the loss of a count is an outage of the instance over an
// outage of the Redis. The measure is how the operator learns that the
// instance serves without its limits, which a caller cannot tell from a limit
// it never reached.
func RateLimitFailOpen() { rateLimitFailOpen.value.Inc() }

// NoteLotteryDrawSucceeded records a due lottery whose verified proof was persisted.
func NoteLotteryDrawSucceeded() { noteLotteryDrawSuccess.value.Inc() }

// NoteLotteryDrawFailed records a due lottery that could not be drawn in this pass.
func NoteLotteryDrawFailed() { noteLotteryDrawFailure.value.Inc() }

// NoteLotteryNotificationDelivered records a persisted notification delivery.
func NoteLotteryNotificationDelivered() { noteLotteryNotificationSuccess.value.Inc() }

// NoteLotteryNotificationFailed records a notification writer failure.
func NoteLotteryNotificationFailed() { noteLotteryNotificationFailure.value.Inc() }

// streamClosed holds the counter of every code of a close the instance saw.
//
// The counters are declared as the codes are seen for the reason the pairs of
// the requests are: the codes are a closed set, and a series per code of an
// instance that never saw it is a series that says nothing.
var (
	streamClosedMu sync.Mutex
	streamClosed   = map[string]*typed[*Counter]{}
)

// StreamClosed records one connection of the stream that ended, by the code
// of the close frame of the peer.
//
// The value is -1 for a connection that ended without a close frame: a peer
// that hung up is not a close that the protocol named, and a reader of the
// measure wants to tell the two apart.
func StreamClosed(code int) {
	name := closeCodeOf(code)

	streamClosedMu.Lock()
	counter, ok := streamClosed[name]
	if !ok {
		counter = Add(streamClosedName, helpClosed, L("code", name))
		streamClosed[name] = counter
	}
	streamClosedMu.Unlock()

	counter.Inc()
}

// closeCodeOf returns the value of the label of a code of a close.
//
// The codes of the protocol are named as they are, and every other code is
// `other`: a client may close with any code of the range that the protocol
// leaves to the applications, and a series per value that a client chooses is
// a series per client.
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
//
// The method is the one the pool of the port has, and the pool of the port is
// an alias of the pool of pgx, so a caller hands its pool over without this
// package importing the package of the database of the instance.
type PoolStat interface {
	Stat() *pgxpool.Stat
}

// ObservePool registers the measures of the pool of the database.
//
// The states are asked for at every scrape rather than kept here: a pool that
// is asked what it holds answers with a fact about the moment of the
// question, and a copy of a pool is a copy of a pool that has moved on.
//
// It does nothing when the instance holds no pool, so that the assembly of
// the instance reads the same whether the database is there or not.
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

// poolStates are the states of the pool that the instance counts, and the way
// each of them is read.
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

// queueCountTimeout bounds the question this package asks a queue.
//
// The counts live in Redis, and the document of the measures is written in
// the answer of one request: a queue that does not answer may not hold the
// reader of the measures for longer than it takes to serve a request. The
// queues are asked in parallel, so the bound of the document of the queues is
// the bound of one of them rather than the sum of the ten.
const queueCountTimeout = time.Second

// scrapeState is the document of the measures that is being written.
//
// A measure that is asked for rather than counted answers with the answer of
// the question that this package asked once for the document: the counts of
// the queues are five round trips to Redis per queue, and a document that
// asked them once per series would wait for fifty of them.
//
// The state is held in one place of the process and not passed to every series,
// because a series is a declaration of a measure rather than a part of a
// document: the series is declared once and is written by every scrape.
type scrapeState struct {
	queues map[string][]float64
	perf   *PerformanceReport
}

var (
	scrapeMu     sync.Mutex
	scrapeActive *scrapeState
)

// beginScrape returns a state of a document under construction.
func beginScrape() *scrapeState { return &scrapeState{} }

// setScrape makes a state the state of the document that is being written.
//
// The writes happen one at a time and the registry is written into one listener
// per instance, so one state is enough. The state is kept rather than passed
// through the series, because the series are declared once and written by every
// scrape, and the type of a series would have to carry the state through the
// whole registry for the sake of the one measure that asks a question.
func setScrape(state *scrapeState) {
	scrapeMu.Lock()
	scrapeActive = state
	scrapeMu.Unlock()
}

// currentScrape returns the state of the document that is being written, or nil
// when no document is being written.
func currentScrape() *scrapeState {
	scrapeMu.Lock()
	defer scrapeMu.Unlock()
	return scrapeActive
}

// QueueCounter asks the queues of the instance for the counts of a queue.
type QueueCounter func(ctx context.Context, name string) (queue.Counts, error)

// queueStateNames are the values of the label of the state of a job.
//
// The names are the ones of the counts of the domain of the queues, which the
// upstream BullMQ writes, and not the names the administration of the queues
// takes as its parameter: the two sets are not the same set, and the measures
// count what the queue counts.
var queueStateNames = []string{"waiting", "active", "completed", "failed", "delayed"}

// ObserveQueues registers the measures of the queues of the instance.
//
// The counts are asked for at every scrape rather than kept here, because the
// only moment at which a count of a queue is true is the moment it is asked
// for.
//
// The counts of a queue are asked for once per scrape and not once per series:
// the backend of the queues answers a count of a queue with a round trip to
// Redis per state of it, so a series per state would ask the same queue for the
// same five numbers five times, and the document would wait for a hundred and
// fifty round trips. The queues are asked in parallel for the same reason.
//
// A count that a queue does not answer is written as NaN and not as the value
// of the scrape before it: a queue that is out of reach and a queue that
// holds no job are two facts, the reader tells them apart by the two numbers,
// and a measure that repeats the last value it knew answers with the second
// fact for the first one. The degradation lasts one scrape, and the reader
// sees why it happened in the counts of the other queues.
//
// It does nothing when the instance names no queues, so that an instance that
// runs no worker holds no measure of the queues it does not run.
func ObserveQueues(counts QueueCounter) {
	if counts == nil {
		return
	}

	scrapeQueues := func() *scrapeState {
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

				answer, err := counts(ctx, name)
				if err != nil {
					failed[i] = true
					return
				}
				held[i] = answer
			}()
		}
		wg.Wait()

		state := &scrapeState{queues: make(map[string][]float64, len(queue.Types))}
		for i, name := range queue.Types {
			values := make([]float64, len(queueStateNames))
			for j, state := range queueStateNames {
				if failed[i] {
					values[j] = math.NaN()
					continue
				}
				values[j] = countOf(held[i], state)
			}
			state.queues[name] = values
		}
		return state
	}

	for _, name := range queue.Types {
		for j, state := range queueStateNames {
			name, j := name, j
			DeclareGaugeFunc(queueJobsName, helpQueue,
				func() float64 {
					scrape := currentScrape()
					if scrape == nil {
						// A series that is read outside of a document -
						// a test of it - asks its own question.
						scrape = scrapeQueues()
					}
					if scrape.queues == nil {
						scrape.queues = scrapeQueues().queues
					}
					return scrape.queues[name][j]
				},
				L("queue", name), L("state", state))
		}
	}
}

// countOf returns the number of the jobs of one state of a queue.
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

// startedAt is the moment the process of the instance started.
//
// The measures are declared when the package is loaded, which is before the
// process starts the work of the instance, and the two moments are within the
// start of the process of each other: the difference between them is not a
// fact that the reader of the document may use.
var startedAt = time.Now()

// registerRuntime registers the measures of the build and of the runtime.
//
// The heap is read with runtime.ReadMemStats rather than with the metrics of
// runtime/metrics: the numbers the document needs are in the memstats, the
// read stops the world for about a hundred microseconds at a scrape every
// fifteen seconds, and the names of the metrics of runtime/metrics carry the
// shape of the distribution in them, which is a mapping that would have to be
// kept in step with the runtime for four numbers.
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

	// The moment of the start is written in seconds of the epoch, which is
	// the unit of the format of Prometheus.
	DeclareGaugeFunc(startName, helpStart, func() float64 { return float64(startedAt.UnixNano()) / 1e9 })

	DeclareGaugeFunc(goroutinesName, helpGoroutines, func() float64 { return float64(runtime.NumGoroutine()) })
	DeclareGaugeFunc(allocName, helpAlloc, func() float64 { return float64(read().Alloc) })
	DeclareGaugeFunc(sysName, helpSys, func() float64 { return float64(read().Sys) })

	// The number of the collections of the garbage only grows, so it is a
	// counter of the document rather than a gauge, the way the client library
	// of Prometheus writes it.
	//
	// The counter is set from the memstats at every scrape rather than added
	// to at every collection, because there is no hook of the runtime that
	// says a collection happened, and a hook that said so would be a lock on
	// the path of the collector.
	cycles := Add(gcName, helpGC)
	cycles.value.read = func() float64 { return float64(read().NumGC) }
	cycles.value.readable = true
}

// Init registers the measures of the instance.
//
// The measures are registered when the caller of the package starts the
// instance, so that a test that loads the package holds an empty registry and
// a document of its own.
//
// The number of the subscriptions of the stream is handed by the caller, because
// the hub of the stream is the one holder of them and this package does not read
// the server of the stream (see `registerStream`). A nil function leaves the
// measure out, which is the measure that an instance without a stream serves
// none of.
func Init(subscriptions func() float64) {
	initOnce.Do(func() {
		registerRuntime()
		registerStream(subscriptions)

		// The measures of the requests of every method are declared before
		// the instance serves one, so that a document that a reader opens
		// before the first request of a method carries the method already,
		// and so that the declaration of a series never waits for a request
		// that holds the lock of the registry.
		servedMu.Lock()
		for _, method := range Methods {
			durationOf(method)
		}
		servedMu.Unlock()
	})
}

var initOnce sync.Once

// The measures of the performance subsystem.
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

// ObservePerformance registers the measures of the performance cache, the
// reaction outbox and the settings convergence.
//
// The report is asked for once per scrape, so several series of the document
// share one bounded question to the database.
func ObservePerformance(read func(context.Context) PerformanceReport) {
	if read == nil {
		return
	}
	perfOf := func() PerformanceReport {
		if scrape := currentScrape(); scrape != nil {
			if scrape.perf != nil {
				return *scrape.perf
			}
			ctx, cancel := context.WithTimeout(context.Background(), perfQueryTimeout)
			report := read(ctx)
			cancel()
			scrape.perf = &report
			return report
		}
		ctx, cancel := context.WithTimeout(context.Background(), perfQueryTimeout)
		defer cancel()
		return read(ctx)
	}

	counter := func(name, help string, take func(*PerformanceReport) float64, labels ...Label) {
		DeclareCounterFunc(name, help, func() float64 { report := perfOf(); return take(&report) }, labels...)
	}
	counter(perfCacheHitsName, helpPerfCacheHits, func(r *PerformanceReport) float64 { return float64(r.Cache.HitsL1) }, L("layer", "l1"))
	counter(perfCacheHitsName, helpPerfCacheHits, func(r *PerformanceReport) float64 { return float64(r.Cache.HitsL2) }, L("layer", "l2"))
	counter(perfCacheMissesName, helpPerfCacheMisses, func(r *PerformanceReport) float64 { return float64(r.Cache.Misses) })
	counter(perfCacheLoadsName, helpPerfCacheLoads, func(r *PerformanceReport) float64 { return float64(r.Cache.Loads) })
	counter(perfCacheErrorsName, helpPerfCacheErrors, func(r *PerformanceReport) float64 { return float64(r.Cache.Errors) })
	counter(perfCacheRedisErrorsName, helpPerfCacheRedisErrors, func(r *PerformanceReport) float64 { return float64(r.Cache.RedisErrors) })
	counter(perfCacheBypassesName, helpPerfCacheBypasses, func(r *PerformanceReport) float64 { return float64(r.Cache.Bypassed) })
	counter(perfCacheMergedName, helpPerfCacheMerged, func(r *PerformanceReport) float64 { return float64(r.Cache.Merged) })

	DeclareGaugeFunc(perfCacheEntriesName, helpPerfCacheEntries, func() float64 { return float64(perfOf().Cache.Entries) })
	DeclareGaugeFunc(perfCacheBytesName, helpPerfCacheBytes, func() float64 { return float64(perfOf().Cache.Bytes) })
	DeclareGaugeFunc(perfCacheRedisOpenName, helpPerfCacheRedisOpen, func() float64 { return boolValue(perfOf().Cache.RedisOpen) })
	DeclareGaugeFunc(perfCacheRedisEnabledName, helpPerfCacheRedisEnabled, func() float64 { return boolValue(perfOf().Cache.RedisEnabled) })

	databaseValue := func(take func(*PerformanceReport) float64) float64 {
		report := perfOf()
		if !report.DatabaseOK {
			return math.NaN()
		}
		return take(&report)
	}
	DeclareGaugeFunc(reactionOutboxPendingName, helpReactionOutboxPending, func() float64 {
		return databaseValue(func(r *PerformanceReport) float64 { return float64(r.Outbox.Pending) })
	})
	DeclareGaugeFunc(reactionOutboxFailedName, helpReactionOutboxFailed, func() float64 {
		return databaseValue(func(r *PerformanceReport) float64 { return float64(r.Outbox.Failed) })
	})
	DeclareGaugeFunc(reactionOutboxOldestAgeName, helpReactionOutboxOldestAge, func() float64 {
		return databaseValue(func(r *PerformanceReport) float64 {
			if r.Outbox.Pending == 0 {
				return 0
			}
			if r.Outbox.OldestPendingAt.IsZero() {
				return math.NaN()
			}
			return time.Since(r.Outbox.OldestPendingAt).Seconds()
		})
	})
	DeclareGaugeFunc(reactionOutboxLastAppliedName, helpReactionOutboxLastApplied, func() float64 {
		return databaseValue(func(r *PerformanceReport) float64 {
			if r.Outbox.LastAppliedAt.IsZero() {
				return math.NaN()
			}
			return time.Since(r.Outbox.LastAppliedAt).Seconds()
		})
	})
	DeclareGaugeFunc(perfConfigVersionName, helpPerfConfigVersion, func() float64 {
		return databaseValue(func(r *PerformanceReport) float64 { return float64(r.ConfigVersion.DesiredVersion) })
	}, L("kind", "desired"))
	DeclareGaugeFunc(perfConfigVersionName, helpPerfConfigVersion, func() float64 {
		return float64(perfOf().ConfigVersion.AppliedVersion)
	}, L("kind", "applied"))
}

func boolValue(value bool) float64 {
	if value {
		return 1
	}
	return 0
}
