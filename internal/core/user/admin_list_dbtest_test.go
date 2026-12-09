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

//go:embed testdata/sql/admin_list_dbtest_test/TestAdminListKeepsEveryAccountWhenTheHostIsEmpty-01.sql
var sqlFixtureadminlistdbtesttestTestAdminListKeepsEveryAccountWhenTheHostIsEmpty01 string

// TestAdminListKeepsEveryAccountWhenTheHostIsEmpty checks the list of the
// accounts of the administration against a host that the caller did not name.
//
// The form of the list of the accounts of the administration is drawn with its
// field of the host empty, and the field is sent as the empty text rather than
// left out: an empty host is no host at all, so the list holds the accounts of
// every instance instead of the accounts of the instance whose name is the
// empty text.
//
// A host that the caller names still keeps the accounts of that instance alone.
func TestAdminListKeepsEveryAccountWhenTheHostIsEmpty(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := user.NewService(pool, sqlc.New(pool), &config.Config{})

	localID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureadminlistdbtesttestTestAdminListKeepsEveryAccountWhenTheHostIsEmpty01,
		localID, "admin-list-local", "admin-list-local", nil); err != nil {
		t.Fatalf("write the account of this instance: %v", err)
	}

	remoteHost := "elsewhere.example"
	remoteID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureadminlistdbtesttestTestAdminListKeepsEveryAccountWhenTheHostIsEmpty01,
		remoteID, "admin-list-remote", "admin-list-remote", remoteHost); err != nil {
		t.Fatalf("write the account of the other instance: %v", err)
	}

	empty := ""
	accounts, err := service.AdminList(ctx, user.AdminListOptions{
		Limit:    10,
		State:    "all",
		Sort:     "+createdAt",
		Origin:   "local",
		Hostname: &empty,
	})
	if err != nil {
		t.Fatalf("list the accounts for an empty host: %v", err)
	}
	if len(accounts) == 0 {
		t.Fatal("the list of the accounts is empty for a host that the caller did not name")
	}
	if accounts[0].ID != localID {
		t.Fatalf("the list of the accounts holds %q, want the account of this instance %q", accounts[0].ID, localID)
	}

	accounts, err = service.AdminList(ctx, user.AdminListOptions{
		Limit:    10,
		State:    "all",
		Sort:     "+createdAt",
		Origin:   "remote",
		Hostname: &remoteHost,
	})
	if err != nil {
		t.Fatalf("list the accounts for the host of the other instance: %v", err)
	}
	if len(accounts) != 1 || accounts[0].ID != remoteID {
		t.Fatalf("the list of the accounts of %q holds %d accounts, want only %q", remoteHost, len(accounts), remoteID)
	}
}
