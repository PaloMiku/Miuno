/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package obs holds the observability of the instance: the profile endpoint
// that an operator reads on demand, and the health probe that an orchestrator
// reads on every cycle.
//
// Neither is upstream. The upstream backend serves no profile endpoint and no
// probe of the health of its dependencies, so nothing of the wire depends on
// this package and it names its own paths. The rule that comes from upstream is
// the one that keeps the observations away from the API the way the stream is
// kept away from it: the instance serves the upstream client unchanged, so the
// observations of the instance are served on addresses of their own rather than
// through the port of the client.
//
// The package depends on the standard library, on `internal/config` and on
// `internal/db`, and on nothing else. `internal/server` may read the probe of it
// later, and a package that the server reads cannot read the server.
package obs

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
)

// The default addresses of the profile of the instance.
//
// The plan names the port 9464 for the profile of the instance
// (../docs/plan/04-architecture-hardening.md, stage A1), which is the port that
// GoToSocial serves the profile of its instance on, so an operator who knows one
// instance knows the other. The variables of the process are served on the port
// next to it; `Profile` writes down why the two are apart.
const (
	DefaultProfileAddr     = "127.0.0.1:9464"
	DefaultProfileVarsAddr = "127.0.0.1:9465"

	// profileGrace bounds the shutdown of an observation of the instance.
	//
	// A profile is a download that an operator starts and may walk away from,
	// and the shutdown of the instance may not wait for a download that nobody
	// reads. The grace is the one the shutdown of the server of the API gives
	// the requests of the API.
	profileGrace = 5 * time.Second

	// observationReadHeaderTimeout bounds the header of the request of an
	// observation.
	//
	// The server of the API bounds it the same way (`internal/server/server.go`,
	// `ListenAndServe`), because a client that sends half of a request holds a
	// connection of the observation. The rest of the request has no bound: a
	// profile takes as long as the sampling of the runtime takes.
	observationReadHeaderTimeout = 10 * time.Second
)

// Profile is the profile of the instance.
//
// It is one type for the two halves of the profile - the profile of the runtime
// and the variables of the process - because the two share the life of the
// instance: each of them listens on the address that the configuration names,
// and each of them stops with the process.
//
// The two halves are kept on addresses apart because they are read by different
// callers at different moments:
//
//   - The profile of the runtime holds the stack of every goroutine, the command
//     line of the process and the heap, and it is read by an operator who holds
//     the machine and who is asked to look at an instance that is slow. It is
//     expensive, it is sampled rather than counted, and it is never polled.
//
//   - The variables of the process hold the counters of the process, and they
//     are read by whatever watches the instance on every cycle.
//
// An agent that is told where the profile of an instance is told the port of the
// profile, which is the port of the standard library of Go, and it reads the
// variables from the port next to it on the cycles of its own. One port for the
// two would make a watcher that reads the counters hold a request open on the
// port that an operator takes a heap sample from, and it would put the agent of
// the operator in front of the path that the profile of the runtime is read on.
// The plan leaves the split to this package
// (../docs/plan/04-architecture-hardening.md, stage A1), and this is the split.
//
// The router of each half is built in this package rather than left to the blank
// import of `net/http/pprof` and `net/http/expvar`, because those imports write
// the profile of the process and the document of its variables into
// `http.DefaultServeMux`. The default router is the router that every package of
// the process reaches, so the profile would be served by whatever answers on the
// default router, which is the one place where it cannot be kept off the
// network. The handlers of the standard library are taken one by one instead,
// and they are the ones that Go documents for a server that is not the default
// one (`net/http/pprof`: "If you are not using DefaultServeMux, you will have to
// register handlers with the mux you are using").
//
// Source: net/http/pprof, net/http/expvar
type Profile struct {
	// profile is the endpoint of the profile of the runtime, and it is nil
	// when the configuration names no address for it.
	profile *observation

	// vars is the endpoint of the variables of the process, and it is nil
	// when the configuration names no address for it.
	vars *observation

	// ctx ends the life of the profile: the profile stops when the context
	// ends, so that a caller that forgets to stop the profile of an instance
	// that is shutting down does not hold the process open.
	ctx context.Context
}

// NewProfile returns the profile of the instance that listens on the two
// addresses.
//
// An empty address switches that half off, which is how an instance that is not
// being profiled runs. An address that is not a loopback address is refused
// with ErrNotLoopback.
//
// One address for the two halves is refused rather than served: two listeners on
// one address is a port that one of them takes away from the other, and an
// operator who wrote one address twice deserves to read that the two are named
// one at a time. An operator who wants one port names the address of one half
// and leaves the other empty, which is what the split is for.
//
// The port zero is not one address: it asks the machine for a port, and two
// listeners that both ask get two ports. It is the port of a test and of a
// machine that names the port of the instance itself, so it is not refused.
func NewProfile(ctx context.Context, addr, varsAddr string) (*Profile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if addr != "" && addr == varsAddr && !portIsZero(addr) {
		return nil, fmt.Errorf("obs: the profile and the variables need an address each, and both are set to %q", addr)
	}

	p := &Profile{ctx: ctx}

	if addr != "" {
		profile, err := newObservation("profile.addr", addr, profileHandler())
		if err != nil {
			return nil, err
		}
		p.profile = profile
	}

	if varsAddr != "" {
		vars, err := newObservation("profile.varsAddr", varsAddr, varsHandler())
		if err != nil {
			return nil, err
		}
		p.vars = vars
	}

	return p, nil
}

// NewProfileOf returns the profile of the instance that the configuration
// names.
//
// The addresses are read through the accessors of the configuration
// (`internal/config`), so that the defaults of the instance live in one place
// and this package holds no copy of them. A missing configuration reads as an
// instance that serves no profile, which is the state of an instance that runs
// its commands.
func NewProfileOf(ctx context.Context, cfg *config.Config) (*Profile, error) {
	if cfg == nil {
		return NewProfile(ctx, "", "")
	}
	return NewProfile(ctx, cfg.ProfileAddr(), cfg.ProfileVarsAddr())
}

// Start binds the addresses and serves the profile in the background.
//
// The answer is the failure of the start up rather than a state of the profile:
// a port that is taken is a failure of the instance that runs it, and an
// observation that failed to bind is the one thing that the profile is read to
// tell apart from an observation that holds no data. Whether such a failure is
// worth stopping the instance for is the decision of the caller of the start up
// of the instance, and this function does not make that decision for it.
func (p *Profile) Start() error {
	for _, o := range p.observations() {
		if err := o.start(); err != nil {
			_ = p.stopObservations()
			return err
		}
	}

	go func() {
		<-p.ctx.Done()
		_ = p.Stop()
	}()

	return nil
}

// Stop shuts the profile down.
//
// It may be called on a profile that was never started, and more than once,
// because the shutdown of the instance stops what it started and the end of the
// context stops it as well. The observations stop one at a time, so that an
// observation that does not stop does not keep the others from stopping.
func (p *Profile) Stop() error {
	return p.stopObservations()
}

// Addrs answers with the address of the profile of the runtime and with the
// address of the variables of the process, with the empty strings for the
// halves that are switched off.
//
// It answers after the start with the addresses that the listeners hold, so that
// an instance that names the port 0 reads the ports that the machine chose for
// it.
func (p *Profile) Addrs() (addr, varsAddr string) {
	if p.profile != nil {
		addr = p.profile.address()
	}
	if p.vars != nil {
		varsAddr = p.vars.address()
	}
	return addr, varsAddr
}

// observations answers with the endpoints that the configuration switched on.
func (p *Profile) observations() []*observation {
	all := make([]*observation, 0, 2)
	if p.profile != nil {
		all = append(all, p.profile)
	}
	if p.vars != nil {
		all = append(all, p.vars)
	}
	return all
}

// stopObservations stops the endpoints and joins their failures.
func (p *Profile) stopObservations() error {
	return joinErrors(func(yield func(err error)) {
		for _, o := range p.observations() {
			yield(o.stop())
		}
	})
}

// observation is one endpoint of the profile: one router on one address.
//
// The listener is opened here rather than by the server of Go opening it on
// `ListenAndServe`, because the port has to be known to be bound before the
// instance claims to run, and because the shutdown has to close the listener
// that this instance opened rather than one that it found.
type observation struct {
	// setting is the name of the setting of the configuration that the
	// address came from, so that a failure to bind names the line that the
	// operator reads.
	setting string

	// addr is the address that the configuration names.
	addr string

	// handler is the router of the observation.
	handler http.Handler

	// server is the server that serves the handler, and it is nil until the
	// listener is opened.
	server *http.Server

	// listener is the listener of the address, and it is nil until it is
	// opened.
	listener net.Listener
}

// newObservation prepares an endpoint and checks the address.
//
// The address is checked here rather than in the constructor of the profile, so
// that a second half of the profile cannot forget the check, and it is checked
// before the listener is opened, because a refusal that comes after the port is
// bound leaves the port bound by a process that is about to fail.
func newObservation(setting, addr string, handler http.Handler) (*observation, error) {
	if !IsLoopback(addr) {
		return nil, fmt.Errorf("%w: the setting %s is %q", ErrNotLoopback, setting, addr)
	}
	return &observation{setting: setting, addr: addr, handler: handler}, nil
}

// start binds the address and serves the observation in the background.
func (o *observation) start() error {
	ln, err := net.Listen("tcp", o.addr)
	if err != nil {
		return fmt.Errorf("obs: bind the setting %s on %s: %w", o.setting, o.addr, err)
	}

	o.listener = ln
	o.server = &http.Server{
		Handler:           o.handler,
		ReadHeaderTimeout: observationReadHeaderTimeout,
	}

	go func() {
		// The server answers with ErrServerClosed when it is shut down, which
		// is the way it is stopped rather than a failure of it.
		_ = o.server.Serve(ln)
	}()

	return nil
}

// stop shuts the observation down and waits for the requests that it serves.
func (o *observation) stop() error {
	if o.server == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), profileGrace)
	defer cancel()

	if err := o.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("obs: shut down the setting %s on %s: %w", o.setting, o.addr, err)
	}
	return nil
}

// address answers with the address that the listener holds, or with the address
// that the configuration names when the listener was not opened.
func (o *observation) address() string {
	if o.listener == nil {
		return o.addr
	}
	return o.listener.Addr().String()
}
