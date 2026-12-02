/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package obs

import (
	"context"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
)

// DefaultHealthTimeout bounds the answer of the probe of the dependencies of the
// instance.
//
// The probe is read by an orchestrator that kills the instance when the probe
// takes too long, so a dependency of the instance that hangs must fail the probe
// rather than hold it. The two seconds are the bound that the probe had while it
// lived in the server of the API (`internal/server/server.go`,
// `healthCheckTimeout`), and it keeps it so that the answer of the path does not
// change with the move.
const DefaultHealthTimeout = 2 * time.Second

// pinger is a connection that answers whether it is alive.
//
// The backend of the queues of the instance is handed to the probe as the
// interface of the queues (`internal/core/queue.Backend`), which answers about
// the jobs of the queues and says nothing about the Redis under it. The backend
// of the Redis of the instance holds an answer of its own - `Ping` - and the
// probe asks for it rather than for the interface, so that the probe does not
// name the package of the Redis, and so that a backend that keeps the jobs
// somewhere else is a backend that the probe does not fail on.
type pinger interface {
	Ping(ctx context.Context) error
}

// Probe tells whether the instance reaches what it needs.
//
// The rules are the ones of the upstream backend, which connects to its database
// and to its Redis at the start up and stops when one of them is out of reach
// (packages/backend/scripts/check_connect.js). The upstream backend has no probe
// path, so the path and the body of the answer are the ones of this port, and the
// plan names them: a plain text body and the status 200 or 503, which the probes
// of the orchestrators read (../docs/plan/04-architecture-hardening.md, stage
// A2).
//
// The two dependencies are asked in parallel, because the bound of the answer is
// the bound of one of them rather than the sum of the two: an instance whose
// database and Redis are both gone answers in the time of the slower one.
type Probe struct {
	// pool is the database of the instance, and it is nil when the instance
	// holds no database.
	pool *db.Pool

	// queue is the backend of the queues of the instance, and it is nil when
	// the instance names no Redis for them.
	queue any

	// timeout bounds the answer of the dependencies together.
	timeout time.Duration
}

// ProbeOptions are the choices of a probe.
type ProbeOptions struct {
	// Pool is the database of the instance.
	//
	// A missing pool is not a failure of the instance: the probe of an
	// instance that runs its commands is read before the pool is opened.
	Pool *db.Pool

	// Queue is the backend of the queues of the instance, and it is handed as
	// the interface of the queues rather than as the backend of the Redis.
	//
	// A backend that holds no answer of the liveness is read as a backend
	// that is alive, because the probe has nothing to ask it.
	Queue any

	// Timeout bounds the answer of the dependencies together.
	Timeout time.Duration
}

// NewProbe returns a probe of the dependencies of the instance.
func NewProbe(opts ProbeOptions) *Probe {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultHealthTimeout
	}
	return &Probe{pool: opts.Pool, queue: opts.Queue, timeout: opts.Timeout}
}

// NewProbeOf returns a probe of the dependencies of the instance that the
// configuration names.
//
// The probe is built from the settings of the instance that the configuration
// carries, and the dependencies are handed to it by the start up of the
// instance, because the configuration holds no connection.
func NewProbeOf(cfg *config.Config, pool *db.Pool, queue any) *Probe {
	if cfg == nil {
		return NewProbe(ProbeOptions{Pool: pool, Queue: queue})
	}
	return NewProbe(ProbeOptions{Pool: pool, Queue: queue, Timeout: cfg.HealthTimeout()})
}

// HealthyReport is the answer of one probe.
//
// The failures are named after the dependency that failed, in the order of the
// dependencies of the instance, so that an operator reads which one is out of
// reach rather than that one of them is.
type HealthyReport struct {
	// Failures names the dependencies that did not answer, one line each.
	//
	// The lines are the lines of the body of the answer of the health path, and
	// an empty list is an instance that reaches everything it needs.
	Failures []string
}

// Healthy reports whether the probe found nothing that is out of reach.
func (r HealthyReport) Healthy() bool { return len(r.Failures) == 0 }

// String renders the report as the body of the answer of the health path.
//
// The body of a healthy instance is `OK`, which is the body the path answered
// with while it lived in the server of the API, and the body of an instance that
// is not healthy names the dependency that is out of reach, one per line.
func (r HealthyReport) String() string {
	if r.Healthy() {
		return "OK"
	}
	return strings.Join(r.Failures, "\n") + "\n"
}

// Health asks the dependencies of the instance and answers with the report and
// with the status of the answer of the path.
//
// The status is the one that the orchestrators read: 200 when every dependency
// answers and 503 when one of them does not. The answer carries the status rather
// than setting it, so that the caller of the probe - the server of the API or a
// test of it - serves the answer in the shape that its own path has.
func (p *Probe) Health(ctx context.Context) (HealthyReport, int) {
	var (
		mu       sync.Mutex
		failures []string
		wg       sync.WaitGroup
	)

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	record := func(name string, err error) {
		if err == nil {
			return
		}
		mu.Lock()
		failures = append(failures, name+": "+err.Error())
		mu.Unlock()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		record("postgres", p.pingDatabase(ctx))
	}()
	go func() {
		defer wg.Done()
		record("redis", p.pingRedis(ctx))
	}()
	wg.Wait()

	if len(failures) == 0 {
		return HealthyReport{}, http.StatusOK
	}

	// The dependencies are recorded in the order of the finish of the two
	// calls, and the order of the list is the order that the plan names them in
	// (../docs/plan/04-architecture-hardening.md, stage A2), so that an
	// operator who reads the body twice reads it the same way.
	sort.Strings(failures)

	return HealthyReport{Failures: failures}, http.StatusServiceUnavailable
}

// Handler answers with the health of the instance on the path of the probe.
//
// The shape of the answer is the one that the path had while it lived in the
// server of the API (`internal/server/server.go`, `serveHealth`), because the
// probes of the deployments read that path already: the content type is the
// plain text, a healthy instance answers `OK` with the status 200, and an
// instance that is not healthy answers with the status 503 and with the
// dependencies that are out of reach, one per line.
//
// The answer of an instance that is not healthy carries `Cache-Control: no-store`
// the way the answer of the stream does, because a probe that a cache holds is a
// probe that tells a load balancer about an instance that was healthy when the
// cache was filled.
func (p *Probe) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		report, status := p.Health(r.Context())

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !report.Healthy() {
			w.Header().Set("Cache-Control", "no-store")
		}

		w.WriteHeader(status)
		_, _ = io.WriteString(w, report.String())
	})
}

// pingDatabase tells whether the database of the instance answers.
//
// An instance that holds no database is not unhealthy by that alone: the routes
// of the instance may be served before the pool is opened, and the probe of an
// instance that runs its commands reads the same path.
func (p *Probe) pingDatabase(ctx context.Context) error {
	if p.pool == nil {
		return nil
	}
	return p.pool.Ping(ctx)
}

// pingRedis tells whether the Redis of the queues of the instance answers.
//
// An instance that names no Redis runs its work in its process (see the queues in
// `internal/core/queue`), so it holds no connection that may fail. A backend that
// is not a pinger is read the same way, because the probe has nothing to ask it
// and a dependency that the instance does not read may not fail the instance.
func (p *Probe) pingRedis(ctx context.Context) error {
	if p.queue == nil {
		return nil
	}

	conn, ok := p.queue.(pinger)
	if !ok {
		return nil
	}

	return conn.Ping(ctx)
}
