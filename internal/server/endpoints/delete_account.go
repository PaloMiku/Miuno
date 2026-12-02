/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/dbqueue"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// adminAccountsDelete deletes an account.
//
// The rules are the ones of the upstream admin/accounts/delete endpoint: the
// root account of the instance and the system account may not be deleted, and
// the action is written to the log of the moderators.
func adminAccountsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	target, err := accounts.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		// The upstream backend throws an error of its own, so the failure is
		// one of the apierr.
		return nil, apierr.NewInternalError()
	}

	service := req.Deps.DeleteAccounts
	if err := service.Delete(ctx, target, me); err != nil {
		return nil, deleteAccountError(err)
	}

	if err := enqueuePurge(ctx, req, target, false); err != nil {
		return nil, deleteAccountError(err)
	}

	return nil, nil
}

// adminDeleteAccount deletes an account.
//
// The rules are the ones of the upstream admin/delete-account endpoint: an
// account that is already deleted is left alone, and the action is written to
// the log of the moderators.
func adminDeleteAccount(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	target, err := accounts.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		// The upstream backend looks the account up and fails when it is not
		// there, so the failure is one of the apierr.
		return nil, apierr.NewInternalError()
	}
	if target.IsDeleted {
		return nil, nil
	}

	service := req.Deps.DeleteAccounts
	if err := service.Delete(ctx, target, me); err != nil {
		return nil, deleteAccountError(err)
	}

	if err := enqueuePurge(ctx, req, target, false); err != nil {
		return nil, deleteAccountError(err)
	}

	return nil, nil
}

// iDeleteAccount deletes the account of the caller.
//
// The rules are the ones of the upstream i/delete-account endpoint: the
// second factor of the account has to be given, the password of the account
// has to be the right one, and the account of the caller is deleted.
func iDeleteAccount(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	password, err := requiredStringParam(req.Params, "password")
	if err != nil {
		return nil, err
	}

	token, err := nullableStringParam(req.Params, "token")
	if err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	profile, err := accounts.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewInternalError()
	}

	if profile.TwoFactorEnabled {
		if token == nil {
			// The upstream backend throws an error of its own, so the failure
			// is one of the apierr.
			return nil, apierr.NewInternalError()
		}
		// The token that erased the account of an account is a token that
		// may not say yes twice: a caller that read one out of the
		// authenticator of the account could erase the account of the
		// account twice within the window of the token.
		if profile.TwoFactorSecret == nil || !user.VerifyTOTPOnce(me.ID, *profile.TwoFactorSecret, *token, time.Now()) {
			return nil, apierr.NewInternalError()
		}
	}

	if me.IsDeleted {
		return nil, nil
	}

	if profile.Password == nil || !passwd.Verify(*profile.Password, password) {
		// The upstream backend throws an error of its own, so the failure is
		// one of the apierr.
		return nil, apierr.NewInternalError()
	}

	service := req.Deps.DeleteAccounts
	if err := service.Delete(ctx, me, nil); err != nil {
		return nil, deleteAccountError(err)
	}

	if err := enqueuePurge(ctx, req, me, false); err != nil {
		return nil, deleteAccountError(err)
	}

	return nil, nil
}

// enqueuePurge puts the work of taking an account away into the queue of the
// database.
//
// The rules are the ones of the upstream createDeleteAccountJob of the
// service `QueueService`: the work waits in the queue of the database, and
// the account of another instance is only marked as deleted, because an
// account that is taken away for good comes back when the other instance
// federates with the instance again.
//
// The instance takes the account away itself when it holds no queue, so that
// the account does not stay in the database of the instance for ever.
func enqueuePurge(ctx context.Context, req *api.Request, target *sqlc.User, soft bool) error {
	if req.Deps == nil || req.Deps.Queue == nil {
		// The instance holds no queue, so it takes the account away itself.
		service := req.Deps.DeleteAccounts
		return service.Purge(ctx, target)
	}

	data := map[string]any{
		"user": map[string]any{
			"id": target.ID,
		},
		"soft": soft,
	}

	if _, err := req.Deps.Queue.Add(ctx, "db", dbqueue.JobDeleteAccount, data, queue.Options{}); err != nil {
		return fmt.Errorf("endpoints: put the deletion of the account into the queue: %w", err)
	}
	return nil
}

// deleteAccountError renders the failure of the deletion of an account.
//
// The upstream backend throws an error of its own when the account of the
// root of the instance or the account of the system is deleted, so the failure
// is one of the apierr.
func deleteAccountError(err error) error {
	if errors.Is(err, deleteaccount.ErrCannotDeleteRootAccount) ||
		errors.Is(err, deleteaccount.ErrCannotDeleteSystemAccount) {
		return apierr.NewInternalError()
	}
	return err
}
