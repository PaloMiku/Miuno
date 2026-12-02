/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/account"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The identifiers of the errors of the endpoints of the authentication.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchCode = "97c1f576-e4b8-4b8a-a6dc-9cb65e7f6f85"
)

// requestResetPassword asks for a new password.
//
// The rules are the ones of the upstream request-reset-password endpoint.
//
// The upstream implementation sends a mail with the link to the client and
// waits for no answer, so a failure of the mail server does not fail the
// call.
func requestResetPassword(ctx context.Context, req *api.Request) (any, error) {
	username, ok := req.Params.String("username")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	email, ok := req.Params.String("email")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := account.New(req.Deps.Pool, req.Deps.Queries)

	request, err := service.RequestPasswordReset(ctx, username, email)
	if err != nil {
		return nil, err
	}

	// The upstream implementation sends no mail when no account matches the
	// name and the address, so that the call does not tell the caller which
	// of the two was wrong.
	if request != nil {
		link := req.Deps.Config.URL + "/reset-password/" + request.Token

		err := req.Deps.Mails.Send(ctx, email,
			"Password reset requested",
			`To reset password, please click this link:<br><a href="`+link+`">`+link+`</a>`,
			"To reset password, please click this link: "+link)
		if err != nil {
			loggerOf(req).Error("the mail of the new password could not be sent", "error", err)
		}
	}

	return nil, nil
}

// resetPassword sets the password of an account.
//
// The rules are the ones of the upstream reset-password endpoint.
//
// The upstream implementation looks the request up with a method that throws
// when there is none, and it throws when the request is too old. Its web
// framework answers both with an internal error, and so does this port.
func resetPassword(ctx context.Context, req *api.Request) (any, error) {
	token, ok := req.Params.String("token")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := account.New(req.Deps.Pool, req.Deps.Queries)

	err := service.ResetPassword(ctx, token, password)
	switch {
	case errors.Is(err, account.ErrNoSuchRequest), errors.Is(err, account.ErrRequestExpired):
		return nil, apierr.NewInternalError()
	case err != nil:
		return nil, err
	}

	return nil, nil
}

// verifyEmail verifies the address of the mail of an account.
//
// The rules are the ones of the upstream verify-email endpoint.
func verifyEmail(ctx context.Context, req *api.Request) (any, error) {
	code, ok := req.Params.String("code")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := account.New(req.Deps.Pool, req.Deps.Queries)

	userID, err := service.VerifyEmail(ctx, code)
	if errors.Is(err, account.ErrNoSuchCode) {
		return nil, newAccountError("No such code.", "NO_SUCH_CODE", errIDNoSuchCode)
	}
	if err != nil {
		return nil, err
	}

	// The upstream implementation tells the connections of the account that
	// its profile changed.
	users := req.Deps.Users

	owner, err := users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if owner != nil {
		packed, err := users.Pack(ctx, owner, user.PackOptions{
			Schema:         user.SchemaMeDetailed,
			IncludeSecrets: true,
			Me:             owner,
		})
		if err != nil {
			return nil, err
		}

		stream.Default.Publish(stream.Event{
			Type: "mainStream",
			Body: stream.MainStreamEvent{
				UserID: userID,
				Type:   "meUpdated",
				Body:   packed,
			},
		})
	}

	return nil, nil
}

// signupPending completes a signup that waits for a mail.
//
// The rules are the ones of the upstream signup-pending route.
//
// The upstream backend registers this route outside of the API call service,
// so a failure is answered by the default error handler of the web framework
// and not by the API error envelope.
func signupPending(ctx context.Context, req *api.Request) (any, error) {
	code, ok := req.Params.String("code")
	if !ok {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}

	service := account.New(req.Deps.Pool, req.Deps.Queries)

	pending, err := service.PendingSignup(ctx, code)
	if err != nil {
		return nil, pendingError(err)
	}

	users := req.Deps.Users

	hash := pending.Password
	created, token, err := users.Signup(ctx, user.SignupOptions{
		Username:     pending.Username,
		PasswordHash: &hash,
	})
	if err != nil {
		return nil, pendingError(err)
	}

	// The upstream backend takes the pending signup away once the account
	// is made, so that the code may be used only once.
	if err := service.DeletePendingSignup(ctx, pending.ID); err != nil {
		return nil, err
	}

	// The upstream implementation gives the account the address of the mail
	// of the pending signup and marks it verified, because the client could
	// only answer with the code that was sent to that address.
	if err := req.Deps.Queries.UserProfileEmailSetVerified(ctx, sqlc.UserProfileEmailSetVerifiedParams{
		Email:  pending.Email,
		UserID: created.ID,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: give the address to the account: %w", err)
	}

	// The upstream implementation binds the invitation code to the account
	// that used it.
	tickets := req.Deps.Invites

	ticket, err := tickets.FindByPendingUser(ctx, pending.ID)
	if err != nil {
		return nil, err
	}
	if ticket != nil {
		if err := tickets.Use(ctx, ticket.ID, created.ID); err != nil {
			return nil, err
		}
	}

	// The upstream implementation signs the account in, which records the
	// sign in and tells the account that it signed in.
	if err := users.RecordSignin(ctx, created.ID, req.RemoteAddr, req.Header, true); err != nil {
		return nil, err
	}

	if err := req.Deps.Notifications.Create(ctx, created.ID, sqlc.Notification{
		Type: "login",
	}); err != nil {
		return nil, err
	}

	return map[string]any{
		"finished": true,
		"id":       created.ID,
		"i":        token,
	}, nil
}

// miauthGenToken draws an access token for the account of the caller.
//
// The rules are the ones of the upstream miauth/gen-token endpoint.
//
// The endpoint only the native application token of an account may call, so
// that an application cannot draw a token of its own.
func miauthGenToken(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The upstream schema declares the session as required but nullable, and
	// the web application sends null when it draws a token for a plugin.
	// Required means the field must be there; null is a value of it.
	if !req.Params.Has("session") {
		return nil, apierr.NewInvalidParam()
	}
	session, err := nullableStringParam(req.Params, "session")
	if err != nil {
		return nil, err
	}

	permission, ok := stringArrayParam(req.Params, "permission")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The upstream backend draws the token of the access token from the
	// mixed case alphanumeric alphabet.
	accessToken, err := secure.Upper(32)
	if err != nil {
		return nil, fmt.Errorf("endpoints: draw the token: %w", err)
	}

	now := sqlc.Now()

	var (
		name        *string
		description *string
		iconURL     *string
	)
	if value, ok := req.Params.String("name"); ok {
		name = &value
	}
	if value, ok := req.Params.String("description"); ok {
		description = &value
	}
	if value, ok := req.Params.String("iconUrl"); ok {
		iconURL = &value
	}

	if err := req.Deps.Queries.AccessTokenCreateFull(ctx, sqlc.AccessTokenCreateFullParams{
		ID:          mid.AID(now.Time),
		LastUsedAt:  now,
		Session:     session,
		UserID:      me.ID,
		Token:       accessToken,
		Hash:        accessToken,
		Name:        name,
		Description: description,
		IconURL:     iconURL,
		Permission:  permission,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: insert the access token: %w", err)
	}

	// The upstream implementation tells the account that a token was made
	// for it.
	if err := req.Deps.Notifications.Create(ctx, me.ID, sqlc.Notification{
		Type: "createToken",
	}); err != nil {
		return nil, err
	}

	return map[string]any{
		"token": accessToken,
	}, nil
}

// resetDB empties the database of the instance.
//
// The rules are the ones of the upstream reset-db endpoint.
//
// The upstream implementation only empties the database when it runs with
// NODE_ENV=testing, and it refuses every other run with an error. This build
// has no test mode, so it refuses the call the same way.
func resetDB(_ context.Context, _ *api.Request) (any, error) {
	return nil, &api.RawError{
		StatusCode: http.StatusNotImplemented,
		Body: rawErrorBody(http.StatusNotImplemented,
			"This build has no test mode, so it cannot empty the database."),
	}
}

// pendingError renders the error of the completion of a signup that waits for
// a mail.
//
// The upstream backend catches every failure of the route and answers it with
// a bad request that holds the text of the failure.
func pendingError(err error) error {
	if err == nil {
		return nil
	}

	return &api.RawError{
		StatusCode: http.StatusBadRequest,
		Body:       rawErrorBody(http.StatusBadRequest, err.Error()),
	}
}
