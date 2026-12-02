/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package runtime

import (
	"context"
	"errors"
	"log/slog"
	"sync"
)

// State is the state of a background component of the instance.
type State string

const (
	// StateStarting is the state of a component whose work was asked for
	// and has not reported back yet.
	StateStarting State = "starting"
	// StateRunning is the state of a component whose work is running.
	StateRunning State = "running"
	// StateStopped is the state of a component that was stopped on purpose.
	StateStopped State = "stopped"
	// StateFailed is the state of a component that left with a failure. A
	// component that failed never comes back on its own, and the readiness
	// of the instance reports it until the operator acts.
	StateFailed State = "failed"
)

// Component is one background piece of the instance: the workers of the
// queues, the scheduler of the jobs of the system, the reader of the events
// of the other nodes.
type Component struct {
	name  string
	state State
	err   error
}

// Lifecycle holds the background components of the instance, so that a
// goroutine that dies in the night is a state an operator can read out of
// the readiness of the instance, and a line in a log that scrolls away.
//
// The registry knows nothing about how a component is started or stopped: it
// holds the name, the state and the failure, and the readiness of the
// instance reads them.
type Lifecycle struct {
	mu         sync.Mutex
	components map[string]*Component
}

// NewLifecycle returns a registry of background components.
func NewLifecycle() *Lifecycle {
	return &Lifecycle{components: map[string]*Component{}}
}

// Go runs the work of a component of the given name in a goroutine of its
// own, and holds the state of it while it runs.
//
// A work that leaves with an error is a component in the state failed, and
// the error is logged at the moment it happens. A work that leaves because
// the context of the instance was canceled is a component in the state
// stopped, which is the shutdown of the instance and no failure.
//
// The answer of Go is a channel that closes when the work of the component
// left, so the shutdown of the instance waits for one component before it
// stops the one that follows it.
func (l *Lifecycle) Go(name string, ctx context.Context, logger *slog.Logger, work func(ctx context.Context) error) <-chan struct{} {
	done := make(chan struct{})

	l.mu.Lock()
	l.components[name] = &Component{name: name, state: StateStarting}
	l.mu.Unlock()

	go func() {
		defer close(done)

		l.setState(name, StateRunning, nil)
		err := work(ctx)
		if err == nil || errors.Is(err, context.Canceled) {
			l.setState(name, StateStopped, nil)
			return
		}
		if logger != nil {
			logger.Error("the background component left with a failure", "component", name, "error", err)
		}
		l.setState(name, StateFailed, err)
	}()

	return done
}

// NotReady names the components whose state keeps the instance from serving
// the traffic: the ones that failed, and the ones that were asked for and
// never reported running.
//
// An instance that holds no component of the given names answers with
// nothing, which is the answer of an instance whose components are all well.
func (l *Lifecycle) NotReady(names ...string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	var notReady []string
	for _, name := range names {
		c, held := l.components[name]
		if !held {
			notReady = append(notReady, name+": never started")
			continue
		}
		switch c.state {
		case StateStarting:
			notReady = append(notReady, name+": still starting")
		case StateFailed:
			notReady = append(notReady, name+": "+c.err.Error())
		}
	}
	return notReady
}

// FailedCount answers how many components failed, for the measures of the
// instance.
func (l *Lifecycle) FailedCount() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()

	count := 0.0
	for _, c := range l.components {
		if c.state == StateFailed {
			count++
		}
	}
	return count
}

// setState holds the state of one component.
func (l *Lifecycle) setState(name string, state State, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.components[name].state = state
	l.components[name].err = err
}
