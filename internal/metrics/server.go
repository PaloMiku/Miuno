/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Server serves the measures of the instance on a port of its own.
//
// The measures are not served on the port of the instance, the way the
// upstream backend serves its administration on a port of its own: a scraper
// that is allowed to read the measures is not a client of the API, and the
// port of the API is the one that faces the network.
type Server struct {
	addr   string
	logger *slog.Logger
	http   *http.Server

	// err is the server of the last Start, so that Stop may close it.
	cancel context.CancelFunc
	done   chan struct{}
}

// ErrNotLoopback reports an address that the measures are not served on.
var ErrNotLoopback = errors.New("metrics: the address of the measures has to be a loopback address")

// NewServer returns a server of the measures for the given address.
//
// The address is the one the configuration names, and it is the address the
// caller has already resolved: the package does not read the configuration.
// An empty address means that the instance serves no measure, and Start
// answers with nothing for it.
func NewServer(addr string, logger *slog.Logger) (*Server, error) {
	if logger == nil {
		logger = slog.Default()
	}

	if addr != "" {
		if err := checkLoopback(addr); err != nil {
			return nil, err
		}
	}

	return &Server{addr: addr, logger: logger, done: make(chan struct{})}, nil
}

// checkLoopback refuses an address that the network may reach.
//
// The measures of the instance name the queues, the pool and the build of the
// instance, which is the inventory of a deployment rather than the answer of
// an endpoint, so the port that serves them is bound to the loopback address
// and a reverse proxy is what puts it in front of an operator.
func checkLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("metrics: parse %q: %w", addr, err)
	}

	var ip net.IP
	if host == "localhost" {
		ip = net.IPv4(127, 0, 0, 1)
	} else if ip = net.ParseIP(host); ip == nil {
		return fmt.Errorf("metrics: %q is not an address of the machine", addr)
	}
	if !ip.IsLoopback() {
		return fmt.Errorf("%w: %q", ErrNotLoopback, addr)
	}
	return nil
}

// Addr returns the address the measures are served on.
func (s *Server) Addr() string { return s.addr }

// Start serves the measures until the context is done.
//
// It answers with nil when the instance names no address, because an instance
// that serves no measure is an instance that was told to serve none.
func (s *Server) Start(ctx context.Context) error {
	if s.addr == "" {
		return nil
	}

	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("metrics: listen on %s: %w", s.addr, err)
	}

	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", Handler())

	s.http = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	go func() {
		defer close(s.done)
		s.logger.Info("serving the measures", "addr", listener.Addr().String())
		if err := s.http.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Error("the server of the measures stopped", "error", err)
		}
	}()

	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		if err := s.http.Shutdown(shutdownCtx); err != nil {
			s.logger.Warn("the server of the measures did not shut down", "error", err)
		}
	}()

	return nil
}

// Stop stops the server of the measures.
//
// It does nothing to a server that was never started, so that the shutdown
// path of the instance reads the same whether the measures are served or not.
func (s *Server) Stop() error {
	if s.cancel == nil {
		return nil
	}

	s.cancel()
	<-s.done
	return nil
}
