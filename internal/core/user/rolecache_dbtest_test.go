//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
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

//go:embed testdata/sql/rolecache_dbtest_test/TestTheRolesOfAnAccountAreKeptUntilTheyAreForgotten-01.sql
var sqlFixturerolecachedbtesttestTestTheRolesOfAnAccountAreKeptUntilTheyAreForgotten01 string

// TestTheRolesOfAnAccountAreKeptUntilTheyAreForgotten checks that the roles
// of an account are read from the tables once and answered from the memory of
// the process afterwards, and that forgetting them reads them again.
//
// The write of the assignment is made through the queries rather than through
// the role domain, so that the read after it meets a table that changed
// behind the back of the cache: that is the state a second process of the
// instance is in, and the cache is expected to answer for a moment with what
// it read.
func TestTheRolesOfAnAccountAreKeptUntilTheyAreForgotten(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)

	// The pool is the one of the binary, so the entries of a test that ran
	// before this one are still keyed by it.
	user.ForgetRoles()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturerolecachedbtesttestTestTheRolesOfAnAccountAreKeptUntilTheyAreForgotten01, id, "role-holder"); err != nil {
		t.Fatalf("write the account: %v", err)
	}

	now := sqlc.Now()
	roleID := mid.AID(now.Time)
	if err := queries.RoleCreate(ctx, sqlc.RoleCreateParams{
		ID:          roleID,
		UpdatedAt:   now,
		Name:        "a role",
		LastUsedAt:  now,
		Policies:    []byte("{}"),
		CondFormula: []byte("{}"),
		Target:      sqlc.RoleTargetEnumManual,
	}); err != nil {
		t.Fatalf("write the role: %v", err)
	}

	assignmentID := mid.AID(now.Time)
	if err := queries.RoleAssignmentCreate(ctx, sqlc.RoleAssignmentCreateParams{
		ID:     assignmentID,
		RoleID: roleID,
		UserID: id,
	}); err != nil {
		t.Fatalf("write the assignment: %v", err)
	}

	service := user.NewService(pool, queries, &config.Config{})

	read := func(step string) int {
		t.Helper()
		roles, err := service.Roles(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		return len(roles)
	}

	if got := read("read the roles"); got != 1 {
		t.Fatalf("the account holds %d roles, want the one that was assigned", got)
	}

	if err := queries.RoleAssignmentDelete(ctx, assignmentID); err != nil {
		t.Fatalf("delete the assignment: %v", err)
	}

	if got := read("read the roles again"); got != 1 {
		t.Fatalf("the account holds %d roles, want the one the process kept", got)
	}

	user.ForgetRoles()

	if got := read("read the roles after they were forgotten"); got != 0 {
		t.Fatalf("the account holds %d roles, want none", got)
	}
}
