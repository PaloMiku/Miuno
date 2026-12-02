/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the accounts of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminNoSuchUser             = "ccafc7fe-5074-4edd-9dc0-8ef9ef6a701d"
	errIDAdminAccountOpsAccessDenied = "cda8f8ce-89a6-4f92-8055-33bbe0c1464d"
)

// adminUnsetMFA turns the second factor of an account off.
//
// The rules are the ones of the upstream admin/unset-mfa endpoint: the keys of
// the account are taken away and the second factor is turned off, and an
// administrator may not do that to another administrator.
func adminUnsetMFA(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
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
		return nil, newAdminError("No such user.", "NO_SUCH_USER", errIDAdminNoSuchUser)
	}

	if err := refuseOtherAdministrator(ctx, accounts, me.ID, target.ID); err != nil {
		return nil, err
	}

	// The upstream backend takes every key of the account away and turns the
	// second factor and the sign in without a password off.
	if err := req.Deps.Queries.UserSecurityKeysDelete(ctx, target.ID); err != nil {
		return nil, err
	}
	if err := req.Deps.Queries.UserMfaUnset(ctx, target.ID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "unsetMfa", map[string]any{
		"userId":       target.ID,
		"userUsername": target.Username,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminUnsetUserAvatar takes the avatar of an account away.
//
// The rules are the ones of the upstream admin/unset-user-avatar endpoint.
func adminUnsetUserAvatar(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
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

	if target.AvatarID == nil {
		return nil, nil
	}

	if err := req.Deps.Queries.UserAvatarClear(ctx, target.ID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "unsetUserAvatar", map[string]any{
		"userId":       target.ID,
		"userUsername": target.Username,
		"fileId":       target.AvatarID,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminUnsetUserBanner takes the banner of an account away.
//
// The rules are the ones of the upstream admin/unset-user-banner endpoint.
func adminUnsetUserBanner(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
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

	if target.BannerID == nil {
		return nil, nil
	}

	if err := req.Deps.Queries.UserBannerClear(ctx, target.ID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "unsetUserBanner", map[string]any{
		"userId":       target.ID,
		"userUsername": target.Username,
		"fileId":       target.BannerID,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminResetPassword gives an account a new password.
//
// The rules are the ones of the upstream admin/reset-password endpoint: the
// password has eight characters, and an administrator may not do that to
// another administrator.
func adminResetPassword(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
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
		return nil, newAdminError("No such user.", "NO_SUCH_USER", errIDAdminNoSuchUser)
	}

	if err := refuseOtherAdministrator(ctx, accounts, me.ID, target.ID); err != nil {
		return nil, err
	}

	password, err := secure.Rndstr(8, secure.UpperChars)
	if err != nil {
		return nil, err
	}

	hash, err := passwd.Hash(password)
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Queries.UserPasswordSet(ctx, sqlc.UserPasswordSetParams{
		Password: &hash,
		UserID:   target.ID,
	}); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "resetPassword", map[string]any{
		"userId":       target.ID,
		"userUsername": target.Username,
	}); err != nil {
		return nil, err
	}

	return map[string]any{
		"password": password,
	}, nil
}

// adminSendEmail sends a mail.
//
// The rules are the ones of the upstream admin/send-email endpoint: only a
// moderator may call it, and the text of the client is the body of the mail
// in the markup of a page and in plain text.
//
// The upstream backend waits for the mail, so a failure of the mail server
// fails the call.
func adminSendEmail(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	to, err := requiredStringParam(req.Params, "to")
	if err != nil {
		return nil, err
	}

	subject, err := requiredStringParam(req.Params, "subject")
	if err != nil {
		return nil, err
	}

	text, err := requiredStringParam(req.Params, "text")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Mails.Send(ctx, to, subject, text, text)
	if err != nil {
		loggerOf(req).Error("the mail of the administration could not be sent", "error", err)
		return nil, apierr.NewInternalError()
	}

	return nil, nil
}

// refuseOtherAdministrator refuses the change of an administrator by another
// administrator.
//
// The rules are the ones of the upstream admin/unset-mfa endpoint and of the
// upstream admin/reset-password endpoint.
func refuseOtherAdministrator(ctx context.Context, accounts *user.Service, meID, targetID string) error {
	if meID == targetID {
		return nil
	}

	administrator, err := accounts.IsAdministrator(ctx, targetID)
	if err != nil {
		return err
	}
	if administrator {
		return newAdminError("Access denied.", "ACCESS_DENIED", errIDAdminAccountOpsAccessDenied)
	}
	return nil
}
