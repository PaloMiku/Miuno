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
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/admin_privilege_dbtest_test/TestAdminListCountsTheRootUserAsAdministrator-01.sql
var sqlFixtureadminprivilegedbtesttestTestAdminListCountsTheRootUserAsAdministrator01 string

// TestAdminListCountsTheRootUserAsAdministrator checks that the list of the
// accounts of a privilege answers the way the lookup of the privilege answers.
//
// The first account of the instance is made its root user by the sign up, and
// the lookups of the administrator and of the moderator answer for it without
// a role of its own. An instance that was migrated from a source that holds no
// role has such a root user and no assignment at all, so a list that reads the
// assignments alone answers with nothing for the accounts that hold the
// privilege of the instance.
func TestAdminListCountsTheRootUserAsAdministrator(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	service := user.NewService(pool, queries, &config.Config{})

	// The settings of the instance are cached by the process, so the root
	// user written below is forgotten for the answer that follows.
	meta.Forget()
	t.Cleanup(meta.Forget)

	writeAccount := func(id, name string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sqlFixtureadminprivilegedbtesttestTestAdminListCountsTheRootUserAsAdministrator01,
			id, name, name, nil); err != nil {
			t.Fatalf("write the account %s: %v", name, err)
		}
	}

	rootID := mid.AID(time.Now())
	writeAccount(rootID, "privilege-root")

	plainID := mid.AID(time.Now())
	writeAccount(plainID, "privilege-plain")

	// The row of the settings of the instance is made when it is read, and
	// the root user is written into it by the rules of the sign up.
	if _, err := queries.MetaCreate(ctx); err != nil {
		t.Fatalf("make the settings of the instance: %v", err)
	}
	if err := queries.UserRootSet(ctx, &rootID); err != nil {
		t.Fatalf("set the root user: %v", err)
	}
	meta.Forget()

	for _, state := range []string{"admin", "adminOrModerator", "moderator"} {
		accounts, err := service.AdminList(ctx, user.AdminListOptions{
			Limit: 10,
			State: state,
			Sort:  "+createdAt",
		})
		if err != nil {
			t.Fatalf("list the accounts of %q: %v", state, err)
		}
		if len(accounts) != 1 {
			t.Fatalf("the list of the accounts of %q holds %d accounts, want the root user alone", state, len(accounts))
		}
		if accounts[0].ID != rootID {
			t.Fatalf("the list of the accounts of %q holds %q, want the root user %q", state, accounts[0].ID, rootID)
		}
	}

	accounts, err := service.AdminList(ctx, user.AdminListOptions{
		Limit: 10,
		State: "all",
		Sort:  "+createdAt",
	})
	if err != nil {
		t.Fatalf("list the accounts of the instance: %v", err)
	}
	found := false
	for _, account := range accounts {
		if account.ID == plainID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the list of the accounts of the instance holds %d accounts, and the account without a role is not one of them", len(accounts))
	}
}
