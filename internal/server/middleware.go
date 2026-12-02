/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/metrics"
)

// requestIDContextKey holds the name of the request in the context of it.
type requestIDContextKey struct{}

// RequestID answers the name the middleware of the requests gave a request, or
// with nothing when the request went through no such middleware.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDContextKey{}).(string)
	return id
}

// RequestIDMiddleware names every request with an identifier the instance
// made, so that the log line of a request and the notices the handlers of it
// write can be told apart from the ones of the other requests, and so that a
// reader of the log of the instance may follow one request through it.
//
// The name is made here and is not read from the header of the caller: a
// caller that named its own requests would write into the log of the instance
// whatever it wanted to write there. The name goes to the caller in the header
// of the answer, the way the layers in front of the instance name their
// answers.
func RequestIDMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := newRequestID()
			w.Header().Set("X-Request-Id", id)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDContextKey{}, id)))
		})
	}
}

// newRequestID makes the name of a request: 64 bits of the chance of the
// machine, written in the 11 letters of the alphabet of the addresses of the
// web. A clock that has no chance to read names the request with its moment
// instead, for a name that repeats is a name that tells two requests apart not
// at all.
func newRequestID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return base64.RawURLEncoding.EncodeToString(buf[:])
}

// RecoverMiddleware turns a panic into an internal error response instead of
// dropping the connection.
func RecoverMiddleware(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					// The name of the request was written into the header of
					// its answer by the middleware of the names, which runs
					// inside this one: a panic line that carries the name
					// finds the line of the request it belongs to, where a
					// panic line without one stands in the log alone.
					fields := []any{
						"method", r.Method,
						"path", r.URL.Path,
						"panic", rec,
						"stack", string(debug.Stack()),
					}
					if id := w.Header().Get("X-Request-Id"); id != "" {
						fields = append(fields, "requestId", id)
					}
					logger.Error("panic while serving request", fields...)
					writeError(w, NewInternalError())
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// statusRecorder remembers the status code written by a handler.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
	// hijacked reports whether the handler took the connection over.
	//
	// The request of a route that answers with its own protocol never
	// returns a normal answer: the connection is handed to the handler and
	// it lasts as long as the client keeps it, so the measure of the
	// duration of the request is a fact about the client and not about the
	// instance.
	hijacked bool
}

// WriteHeader records the status code.
func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Write records the number of written bytes.
func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// Hijack hands the connection over to the caller.
//
// The wrapper of the writer is what the protocol of a WebSocket needs to
// take the connection over, and a wrapper that does not hand it over makes
// every route that answers with that protocol answer with the status 501
// instead of the handshake: the route is served and the client is told that
// the instance does not know the protocol.
//
// The handshake of the protocol is the answer of the request, so the status
// of the log line is the status of the switch and not the one of the default
// answer of a handler that wrote none.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("the writer of the request does not implement http.Hijacker")
	}
	conn, rw, err := hijacker.Hijack()
	if err == nil {
		s.hijacked = true
		s.status = http.StatusSwitchingProtocols
	}
	return conn, rw, err
}

// Flush sends the bytes that were written.
//
// A writer that is flushed is a writer that a stream of events needs, because
// the events are written one by one and a client that waits for them reads
// them as they come.
func (s *statusRecorder) Flush() {
	if flusher, ok := s.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// LoggingMiddleware writes one structured log line per request, and records the
// measure of the request in the document of the measures.
//
// The measure is recorded here rather than in a middleware of its own, because
// this one already wraps the writer that reads the status and already reads the
// clock: a second wrapper would count the same request twice and would give the
// two measures a duration each.
//
// The paths of the probe of the health and of the measures are counted as well
// as the rest: the probe of an orchestrator is read every few seconds, and the
// reader of the measures reads how often the instance was asked for its health
// from the count of it.
func LoggingMiddleware(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			elapsed := time.Since(start)
			if !rec.hijacked {
				metrics.Serve(r.Method, rec.status, elapsed.Seconds())
			}
			logger.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"bytes", rec.bytes,
				"duration", elapsed.String(),
				"requestId", RequestID(r.Context()),
			)
		})
	}
}

// CORSMiddleware answers preflight requests and adds the cross origin
// headers the browser client needs.
func CORSMiddleware(allowedOrigins []string) Middleware {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	wildcard := false
	for _, o := range allowedOrigins {
		if o == "*" {
			wildcard = true
		}
		allowed[o] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				_, ok := allowed[origin]
				if wildcard || ok {
					if wildcard {
						// The upstream backend lets every origin in and
						// sends no credentials header with it.
						//
						// The Fetch specification refuses a request that
						// carries credentials when the origin of the answer
						// is a star, so a browser client that asks for
						// credentials is refused by the browser itself when
						// both headers are sent.
						w.Header().Set("Access-Control-Allow-Origin", "*")
					} else {
						w.Header().Set("Access-Control-Allow-Origin", origin)
						w.Header().Set("Vary", "Origin")
						w.Header().Set("Access-Control-Allow-Credentials", "true")
					}
				}
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Ignore-Hoek")
			w.Header().Set("Access-Control-Max-Age", "86400")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
