//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user_test

import (
	"context"
	_ "embed"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/find_by_username_dbtest_test/TestFindByUsernamePrefersTheLocalAccount-01.sql
var sqlFixturefindbyusernamedbtesttestTestFindByUsernamePrefersTheLocalAccount01 string

// TestFindByUsernamePrefersTheLocalAccount checks that a name that two
// instances hold resolves to the account of this instance.
//
// The name alone does not name an account of the federation: the accounts of
// the other instances hold the name as well, so the lookup of the endpoint
// that is given no host reads the accounts of this instance and nothing else.
//
// The account of the other instance is written first, because the row of the
// table that comes back first is the one a query without a filter or an order
// answers with: the copy of the accounts of a source leaves that row where the
// query meets it before the local one.
func TestFindByUsernamePrefersTheLocalAccount(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := user.NewService(pool, sqlc.New(pool), &config.Config{})

	host := "elsewhere.example"
	remoteID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturefindbyusernamedbtesttestTestFindByUsernamePrefersTheLocalAccount01, remoteID, "Satou", "satou", host); err != nil {
		t.Fatalf("write the account of the other instance: %v", err)
	}

	localID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturefindbyusernamedbtesttestTestFindByUsernamePrefersTheLocalAccount01, localID, "Satou", "satou", nil); err != nil {
		t.Fatalf("write the account of this instance: %v", err)
	}

	account, err := service.FindByUsername(ctx, "Satou")
	if err != nil {
		t.Fatalf("look the account up by its name: %v", err)
	}
	if account == nil {
		t.Fatal("the account of this instance was not found")
	}
	if account.ID != localID {
		t.Fatalf("the name resolved to %q (host %v), want the account of this instance %q",
			account.ID, account.Host, localID)
	}
	if account.Host != nil {
		t.Fatalf("the account of this instance carries the host %q", *account.Host)
	}
}
