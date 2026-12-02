/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/server/api"
)

type failingQueue struct {
	queue.Backend
	err error
}

func (f *failingQueue) Ping(context.Context) error { return f.err }

func TestHealthProbeNamesDependenciesWithoutLeakingErrors(t *testing.T) {
	const (
		dbPassword    = "probe-db-value"
		redisPassword = "probe-redis-value"
	)

	cfg, err := pgxpool.ParseConfig(
		"postgres://miuno:" + dbPassword + "@127.0.0.1:1/miuno?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.ConnectTimeout = 500 * time.Millisecond
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	s := New(&config.Config{})
	s.SetDeps(&api.Deps{
		Pool:  pool,
		Queue: &failingQueue{err: errors.New("redis://:" + redisPassword + "@127.0.0.1:1")},
	})
	var logs bytes.Buffer
	s.SetLogger(slog.New(slog.NewTextHandler(&logs, nil)))

	w := httptest.NewRecorder()
	s.serveHealth(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	if got, want := w.Body.String(), "postgres: unavailable\nredis: unavailable\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if strings.Contains(w.Body.String(), dbPassword) || strings.Contains(w.Body.String(), redisPassword) {
		t.Errorf("body leaked a dependency error: %q", w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if !strings.Contains(logs.String(), "dependency=postgres") ||
		!strings.Contains(logs.String(), redisPassword) {
		t.Errorf("log does not hold the dependency errors: %s", logs.String())
	}
}

func TestReadinessProbeSanitizesBackgroundFailures(t *testing.T) {
	const secret = "worker stopped at /srv/miuno/private/state"

	s := New(&config.Config{})
	var logs bytes.Buffer
	s.SetLogger(slog.New(slog.NewTextHandler(&logs, nil)))
	s.SetRuntimeProbe(&RuntimeProbe{
		Mode: "full",
		NotReady: func() []string {
			return []string{
				"delivery: " + secret,
				"inbox: " + secret,
			}
		},
	})

	w := httptest.NewRecorder()
	s.serveReadiness(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	if got, want := w.Body.String(), "frontend: unavailable\nbackground: unavailable\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Errorf("body leaked a background failure: %q", w.Body.String())
	}
	if got := strings.Count(logs.String(), secret); got != 2 {
		t.Errorf("background failures logged %d times, want 2: %s", got, logs.String())
	}
}

func TestReadinessProbeSanitizesFrontendFailure(t *testing.T) {
	s := New(&config.Config{})
	var logs bytes.Buffer
	s.SetLogger(slog.New(slog.NewTextHandler(&logs, nil)))

	w := httptest.NewRecorder()
	s.serveReadiness(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	if got, want := w.Body.String(), "frontend: unavailable\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if !strings.Contains(logs.String(), "frontend.dir is not configured") {
		t.Errorf("log does not hold the frontend error: %s", logs.String())
	}
}

func TestProbesKeepHealthyAnswers(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"vite/manifest.json", "vite/loader/boot.js"} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("health", func(t *testing.T) {
		s := New(&config.Config{})

		w := httptest.NewRecorder()
		s.serveHealth(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if w.Code != http.StatusOK || w.Body.String() != "OK" {
			t.Fatalf("health = %d %q, want 200 OK", w.Code, w.Body.String())
		}
	})

	t.Run("restricted health", func(t *testing.T) {
		s := New(&config.Config{})
		s.SetRuntimeProbe(&RuntimeProbe{Restricted: "limited"})

		w := httptest.NewRecorder()
		s.serveHealth(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if w.Code != http.StatusOK || w.Body.String() != "OK (limited)\n" {
			t.Fatalf("health = %d %q, want 200 OK (limited)", w.Code, w.Body.String())
		}
	})

	t.Run("readiness", func(t *testing.T) {
		s := New(&config.Config{Frontend: config.FrontendConfig{Dir: dir}})
		s.SetRuntimeProbe(&RuntimeProbe{Mode: "full"})

		w := httptest.NewRecorder()
		s.serveReadiness(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if w.Code != http.StatusOK || w.Body.String() != "READY (full)" {
			t.Fatalf("readiness = %d %q, want 200 READY (full)", w.Code, w.Body.String())
		}
	})
}
