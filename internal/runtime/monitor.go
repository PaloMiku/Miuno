/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package runtime

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Monitor holds the answer of the Redis the instance needs, so the reach of
// it is a state the readiness of the instance reads and the operator sees in
// the log at the moment it changes.
//
// The client of the Redis reconnects on its own, and the silence of a client
// that talks to nothing is the silence that hides an instance whose queues
// hold no jobs. The monitor asks the Redis whether it answers, once in an
// interval, and every change of the answer is a line in the log.
type Monitor struct {
	name    string
	ping    func(ctx context.Context) error
	every   time.Duration
	logger  *slog.Logger
	timeout time.Duration

	mu       sync.Mutex
	up       bool
	lastFlip time.Time
	flips    int
}

// NewMonitor returns a monitor of one dependency, asked once in the interval
// the caller names.
func NewMonitor(name string, ping func(ctx context.Context) error, every, timeout time.Duration, logger *slog.Logger) *Monitor {
	return &Monitor{
		name:    name,
		ping:    ping,
		every:   every,
		timeout: timeout,
		logger:  logger,
	}
}

// Up answers whether the dependency answered the last time it was asked.
func (m *Monitor) Up() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.up
}

// Flips answers how often the answer of the dependency changed, for the
// measures of the instance: a dependency that flips is a dependency that
// comes and goes.
func (m *Monitor) Flips() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return float64(m.flips)
}

// Run asks the dependency once in the interval, until the context of the
// instance is over.
func (m *Monitor) Run(ctx context.Context) {
	m.ask(ctx)
	tick := time.NewTicker(m.every)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.ask(ctx)
		}
	}
}

// ask asks the dependency once, and holds the change of the answer.
func (m *Monitor) ask(ctx context.Context) {
	askCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	err := m.ping(askCtx)
	if ctx.Err() != nil {
		return
	}

	m.mu.Lock()
	was := m.up
	now := err == nil
	if was == now {
		m.mu.Unlock()
		return
	}
	m.up = now
	m.lastFlip = time.Now()
	m.flips++
	m.mu.Unlock()

	if m.logger == nil {
		return
	}
	if now {
		m.logger.Info("the dependency answers again", "dependency", m.name)
	} else {
		m.logger.Error("the dependency does not answer", "dependency", m.name, "error", err)
	}
}
