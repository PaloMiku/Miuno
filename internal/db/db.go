/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package db holds the database access layer.
package db

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool is the database connection pool of the backend.
type Pool = pgxpool.Pool

// connsPerProcs is the number of the connections of the pool per processor.
//
// The upstream backend holds no such rule: it keeps the number of the
// connections of its pool in the options of the database, and the default of the
// driver is ten for every instance. GoToSocial sizes its pool as eight times the
// processors of the machine, and the port follows it, because the number of the
// connections is what the database pays for and the processors of the machine are
// the bound of what the instance may do with them at once
// (../docs/plan/04-architecture-hardening.md, stage A6).
const connsPerProcs = 8

// maxDefaultConns caps the default pool when the configuration names no
// maximum.
//
// PostgreSQL defaults max_connections to 100. Sizing the pool at eight
// connections per processor leaves little room for administration and other
// clients once a machine has more than eight processors, so the default stops
// at 64. An operator whose database allows more connections names the size in
// db.maxConns.
const maxDefaultConns = 64

// minConnShare is the fraction of the connections of the pool that the pool
// keeps open.
//
// The pool keeps a quarter of its connections open rather than the whole of it,
// because a connection that is opened on the way to the database is a call that
// waits for a handshake of the database, and the calls that the instance serves
// most of the time are short. A quarter of the connections is enough for the
// calls that come at once in the steady state of an instance, and the rest of the
// pool is opened when a burst of the calls asks for it, which is what the max
// connections are for.
//
// The upstream backend keeps no minimum, because the pool of the driver of Node
// keeps a connection open while its idle time is not over. The minimum is what
// keeps a pool warm across a quiet period of the instance: a pool that fell to no
// connection opens every connection of a burst on the handshake of the database.
const minConnShare = 4

// Options configure the connection pool.
type Options struct {
	// DSN is the connection string of the database.
	DSN string
	// MaxConns limits the number of connections in the pool.
	//
	// Zero or less asks for the size of the pool of the instance, which is
	// eight times the processors of the machine (connsPerProcs), capped at
	// maxDefaultConns.
	MaxConns int32
	// MinConns is the number of connections the pool keeps open.
	//
	// A non-negative minimum that does not exceed MaxConns is kept. A
	// negative minimum, or one above MaxConns, is ignored as if it were
	// zero, because a minimum outside the bounds of the pool describes a
	// configuration mistake rather than a size to clamp. Zero, whether
	// given or reached that way, asks for a quarter of MaxConns, and at
	// least one connection.
	MinConns int32
	// ConnectTimeout bounds the time spent establishing a connection.
	ConnectTimeout time.Duration
}

// Connect opens the connection pool.
func Connect(ctx context.Context, opts Options) (*Pool, error) {
	if opts.DSN == "" {
		return nil, fmt.Errorf("db: the connection string is required")
	}

	opts.MaxConns, opts.MinConns = sizePool(opts.MaxConns, opts.MinConns, runtime.GOMAXPROCS(0))
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = 10 * time.Second
	}

	cfg, err := pgxpool.ParseConfig(opts.DSN)
	if err != nil {
		return nil, fmt.Errorf("db: parse the connection string: %w", err)
	}
	cfg.MaxConns = opts.MaxConns
	cfg.MinConns = opts.MinConns
	cfg.ConnConfig.ConnectTimeout = opts.ConnectTimeout

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: connect: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}

	return pool, nil
}

// sizePool answers with the two bounds of the pool.
//
// It is written apart from `Connect` because the sizes are the decision that a
// reader of the measures of the instance argues about - the maximum of the pool
// against the connections the database may serve - and it is a decision that needs
// no database to check.
//
// The rules, in the order they are applied:
//
//  1. A maximum that the caller names wins, so that an operator whose database
//     is small may say so.
//  2. A maximum that the caller does not name is eight times the processors that
//     the runtime may use, which is the size that GoToSocial gives its pool and
//     the reason this port left the ten of the driver behind, capped at
//     maxDefaultConns so that the default stays below the default connection
//     limit of PostgreSQL.
//  3. A minimum that the caller names is kept when it fits under the maximum, and
//     a minimum that does not fit is dropped rather than clamped: a caller that
//     asks for more connections than the pool may hold has made a mistake, and a
//     silent clamp would hide it.
//  4. A minimum that the caller does not name is a quarter of the maximum, and at
//     least one: a pool that keeps nothing open opens every connection of a burst
//     on the handshake of the database.
func sizePool(maxConns, minConns int32, procs int) (int32, int32) {
	if maxConns < 1 {
		if procs < 1 {
			// A runtime that may use no processor still runs: the rule of
			// the size is kept at one processor rather than at a pool of
			// no connection.
			procs = 1
		}
		maxConns = connsPerProcs * int32(procs)
		if maxConns > maxDefaultConns {
			maxConns = maxDefaultConns
		}
	}

	if minConns < 0 || minConns > maxConns {
		minConns = 0
	}
	if minConns == 0 {
		minConns = maxConns / minConnShare
		if minConns < 1 {
			minConns = 1
		}
	}

	return maxConns, minConns
}

// Beginner starts a database transaction.
//
// Both the connection pool and a single connection implement it.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

const (
	transactionAttempts  = 4
	transactionBaseDelay = 25 * time.Millisecond
)

// Transaction runs fn inside a database transaction, rolling back on error.
//
// A deadlock (40P01) or a serialization failure (40001) retries the whole
// transaction with a bounded, jittered backoff. fn has to be idempotent and
// must not perform irreversible external effects; the transaction rules of
// the repository already keep network calls outside the transaction.
func Transaction(ctx context.Context, db Beginner, fn func(tx pgx.Tx) error) error {
	var err error
	for attempt := 1; attempt <= transactionAttempts; attempt++ {
		err = transactionOnce(ctx, db, fn)
		if err == nil || !retryableTransactionError(err) {
			return err
		}
		if ctx.Err() != nil {
			return fmt.Errorf("db: transaction retry: %w", ctx.Err())
		}
		if attempt == transactionAttempts {
			return err
		}
		delay := transactionBaseDelay << (attempt - 1)
		timer := time.NewTimer(delay + time.Duration(rand.Int64N(int64(delay)+1)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("db: transaction retry: %w", ctx.Err())
		case <-timer.C:
		}
	}
	return err
}

func transactionOnce(ctx context.Context, db Beginner, fn func(tx pgx.Tx) error) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("db: begin: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("db: commit: %w", err)
	}
	return nil
}

// retryableTransactionError tells whether the whole transaction may run again.
// The errors are the deadlock and the serialization failure of PostgreSQL.
func retryableTransactionError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "40P01" || pgErr.Code == "40001"
}
