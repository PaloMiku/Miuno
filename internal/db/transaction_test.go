/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type retryBeginner struct{}

func (retryBeginner) Begin(context.Context) (pgx.Tx, error) { return retryTx{}, nil }

type retryTx struct{ pgx.Tx }

func (retryTx) Commit(context.Context) error   { return nil }
func (retryTx) Rollback(context.Context) error { return nil }

func TestTransactionRetriesADeadlock(t *testing.T) {
	calls := 0
	err := Transaction(context.Background(), retryBeginner{}, func(pgx.Tx) error {
		calls++
		if calls < 3 {
			return &pgconn.PgError{Code: "40P01"}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}
	if calls != 3 {
		t.Fatalf("the transaction ran %d times, want 3", calls)
	}
}

func TestTransactionDoesNotRetryAnotherError(t *testing.T) {
	calls := 0
	want := errors.New("not retryable")
	err := Transaction(context.Background(), retryBeginner{}, func(pgx.Tx) error {
		calls++
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("transaction error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("the transaction ran %d times, want 1", calls)
	}
}

func TestTransactionStopsRetryingWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	err := Transaction(ctx, retryBeginner{}, func(pgx.Tx) error {
		calls++
		return &pgconn.PgError{Code: "40001"}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("transaction error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("the transaction ran %d times, want 1", calls)
	}
}
