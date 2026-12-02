//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user_test

import (
	"context"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestSignupMakesFirstAccountAdministratorImmediately(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)

	service := user.NewService(pool, sqlc.New(pool), &config.Config{})
	password := "devlab-rootcachetest"
	account, _, err := service.Signup(ctx, user.SignupOptions{Username: "rootcachetest", Password: &password})
	if err != nil {
		t.Fatalf("create first account: %v", err)
	}

	instance, err := meta.Load(ctx, pool)
	if err != nil {
		t.Fatalf("load instance metadata after signup: %v", err)
	}
	if instance.RootUserID == nil || *instance.RootUserID != account.ID {
		t.Fatalf("root user ID = %v, want %q immediately after signup", instance.RootUserID, account.ID)
	}

	administrator, err := service.IsAdministrator(ctx, account.ID)
	if err != nil {
		t.Fatalf("check first account administrator role: %v", err)
	}
	if !administrator {
		t.Fatal("first account was not recognized as administrator immediately after signup")
	}
}
