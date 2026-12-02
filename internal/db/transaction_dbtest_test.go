//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package db_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/jackc/pgx/v5"
)

// TestTransactionRetriesARealDeadlock locks two rows in opposite orders. The
// deadlock victim is retried as a whole transaction and both commits land.
func TestTransactionRetriesARealDeadlock(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx,
		`CREATE TABLE s1_lock_probe (id integer PRIMARY KEY, value integer NOT NULL DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO s1_lock_probe (id) VALUES (1), (2)`); err != nil {
		t.Fatal(err)
	}

	run := func(first, second int) error {
		return db.Transaction(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE s1_lock_probe SET value = value + 1 WHERE id = $1`, first); err != nil {
				return err
			}
			time.Sleep(100 * time.Millisecond)
			_, err := tx.Exec(ctx, `UPDATE s1_lock_probe SET value = value + 1 WHERE id = $1`, second)
			return err
		})
	}

	start := make(chan struct{})
	var (
		wait sync.WaitGroup
		errs [2]error
	)
	wait.Add(2)
	go func() { defer wait.Done(); <-start; errs[0] = run(1, 2) }()
	go func() { defer wait.Done(); <-start; errs[1] = run(2, 1) }()
	close(start)
	wait.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("a deadlocked transaction was not retried: %v", err)
		}
	}

	var first, second int
	if err := pool.QueryRow(ctx, `SELECT value FROM s1_lock_probe WHERE id = 1`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT value FROM s1_lock_probe WHERE id = 2`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if first != 2 || second != 2 {
		t.Fatalf("the two transactions committed %d and %d, want 2 and 2", first, second)
	}
}
