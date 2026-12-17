/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package perfconfig keeps the applied performance settings of the instance.
//
// The database holds the desired settings and the version that the trigger on
// meta bumps with every update. The instance reads the row, adopts only a
// newer version, and refreshes at once when it handles the update.
package perfconfig

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

const (
	// syncInterval is the longest refresh waits before reading a new version.
	syncInterval = 2 * time.Second
	// syncTimeout bounds one read.
	syncTimeout = 3 * time.Second
)

// Settings are the performance settings a node applies.
type Settings struct {
	// Version is the configVersion of the meta row.
	Version int64
	// EnableFanoutTimeline turns the timeline cache path on.
	EnableFanoutTimeline bool
	// EnableFanoutTimelineDBFallback allows the timeline cache to fall back
	// to the database.
	EnableFanoutTimelineDBFallback bool
	// PerLocalUserUserTimelineCacheMax limits the local user timeline cache.
	PerLocalUserUserTimelineCacheMax int32
	// PerRemoteUserUserTimelineCacheMax limits the remote user timeline cache.
	PerRemoteUserUserTimelineCacheMax int32
	// PerUserHomeTimelineCacheMax limits the home timeline cache.
	PerUserHomeTimelineCacheMax int32
	// PerUserListTimelineCacheMax limits the list timeline cache.
	PerUserListTimelineCacheMax int32
	// EnableReactionsBuffering keeps reaction counter movements in the
	// durable outbox.
	EnableReactionsBuffering bool
}

// DefaultSettings are the defaults of schema/final.sql for a node that has
// not read the meta row yet.
func DefaultSettings() Settings {
	return Settings{
		EnableFanoutTimeline:              true,
		EnableFanoutTimelineDBFallback:    true,
		PerLocalUserUserTimelineCacheMax:  300,
		PerRemoteUserUserTimelineCacheMax: 100,
		PerUserHomeTimelineCacheMax:       300,
		PerUserListTimelineCacheMax:       300,
	}
}

// Manager reads and applies the performance settings of the instance.
type Manager struct {
	pool    *db.Pool
	queries *sqlc.Queries
	logger  *slog.Logger

	current        atomic.Pointer[Settings]
	appliedVersion atomic.Int64
	initialized    atomic.Bool

	mu   sync.Mutex
	wake chan struct{}
}

// NewManager builds a manager for the instance.
func NewManager(pool *db.Pool, queries *sqlc.Queries, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	m := &Manager{
		pool:    pool,
		queries: queries,
		logger:  logger,
		wake:    make(chan struct{}, 1),
	}
	defaults := DefaultSettings()
	m.current.Store(&defaults)
	return m
}

// Current answers the settings the instance applies.
func (m *Manager) Current() Settings {
	if current := m.current.Load(); current != nil {
		return *current
	}
	return DefaultSettings()
}

// Notify asks the run loop to sync without waiting for the next tick.
func (m *Manager) Notify() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Refresh reads the meta row and applies a newer version immediately.
func (m *Manager) Refresh(ctx context.Context) error {
	return m.sync(ctx)
}

// Run refreshes the settings until the context is done.
func (m *Manager) Run(ctx context.Context) error {
	ticker := time.NewTicker(syncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-m.wake:
		case <-ticker.C:
		}

		syncCtx, cancel := context.WithTimeout(ctx, syncTimeout)
		err := m.sync(syncCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			m.logger.Warn("the performance settings of the instance were not refreshed", "error", err)
		}
	}
}

func (m *Manager) sync(ctx context.Context) error {
	row, err := m.queries.MetaRuntimeConfig(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, loadErr := meta.Load(ctx, m.pool); loadErr != nil {
			return fmt.Errorf("perfconfig: create the settings row: %w", loadErr)
		}
		row, err = m.queries.MetaRuntimeConfig(ctx)
	}
	if err != nil {
		return fmt.Errorf("perfconfig: read the settings row: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	next := Settings{
		Version:                           row.ConfigVersion,
		EnableFanoutTimeline:              row.EnableFanoutTimeline,
		EnableFanoutTimelineDBFallback:    row.EnableFanoutTimelineDbFallback,
		PerLocalUserUserTimelineCacheMax:  row.PerLocalUserUserTimelineCacheMax,
		PerRemoteUserUserTimelineCacheMax: row.PerRemoteUserUserTimelineCacheMax,
		PerUserHomeTimelineCacheMax:       row.PerUserHomeTimelineCacheMax,
		PerUserListTimelineCacheMax:       row.PerUserListTimelineCacheMax,
		EnableReactionsBuffering:          row.EnableReactionsBuffering,
	}

	applied := m.appliedVersion.Load()
	if !m.initialized.Load() || next.Version > applied {
		m.current.Store(&next)
		m.appliedVersion.Store(next.Version)
		m.initialized.Store(true)
		if applied != 0 || next.Version != 0 {
			m.logger.Info("applied the performance settings", "version", next.Version)
		}
	}

	return nil
}
