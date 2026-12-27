/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The identifiers of the errors of the endpoints of the credentials of an
// account.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDIncorrectPasswordUpdateEmail  = "e54c1d7e-e7d6-4103-86b6-0a95069b4ad3"
	errIDUnavailableEmail              = "a2defefb-f220-8849-0af6-17f816099323"
	errIDEmailRequired                 = "324c7a88-59f2-492f-903f-89134f93e47e"
	errIDRevokeTokenCredentialRequired = "6f1f0d3a-3d5b-4b1f-9c3e-2a6d1e5b8c47"
	errIDRevokeTokenPermissionDenied   = "fc20d118-5705-4462-b6c5-2b5b43092cf3"
)

// emailVerifyCodeLength is the number of the characters of the code of the
// verification of a mail address.
//
// The rules are the ones of the upstream i/update-email endpoint.
const emailVerifyCodeLength = 16

// iChangePassword changes the password of the account of the caller.
//
// The rules are the ones of the upstream i/change-password endpoint.
func iChangePassword(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	current, ok := req.Params.String("currentPassword")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	updated, ok := req.Params.String("newPassword")
	if !ok || updated == "" {
		return nil, apierr.NewInvalidParam()
	}

	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	// The upstream implementation refuses a wrong password with a plain
	// error, which its framework answers with an internal error. This port
	// answers with a failure of the caller, which holds the same meaning.
	if !passwd.Verify(profileHash(profile), current) {
		return nil, newCredentialError("Incorrect password.", "INCORRECT_PASSWORD", "")
	}

	hash, err := passwd.Hash(updated)
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Queries.UserPasswordSet(ctx, sqlc.UserPasswordSetParams{
		Password: &hash,
		UserID:   me.ID,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: change the password: %w", err)
	}

	return nil, nil
}

// iUpdateEmail changes the address of the mail of the account of the caller.
//
// The rules are the ones of the upstream i/update-email endpoint.
//
// The upstream implementation sends a mail with the code of the verification
// to the address, so the address is stored unverified until the client answers
// with the code.
func iUpdateEmail(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newCredentialError("Incorrect password.", "INCORRECT_PASSWORD", errIDIncorrectPasswordUpdateEmail)
	}

	address, hasAddress := req.Params.String("email")

	if hasAddress {
		// The upstream backend asks the services of the mail about the address
		// and it looks the domain of it up, and the port asks them in the same
		// way.
		available, _, err := req.Deps.Instances.
			EmailAvailable(ctx, address)
		if err != nil {
			return nil, err
		}

		if !available {
			return nil, newCredentialError("Unavailable email address.", "UNAVAILABLE", errIDUnavailableEmail)
		}
	} else {
		instance, err := meta.Load(ctx, req.Deps.Pool)
		if err != nil {
			return nil, err
		}

		if instance.EmailRequiredForSignup {
			return nil, newCredentialError("Email address is required.", "EMAIL_REQUIRED", errIDEmailRequired)
		}
	}

	if err := req.Deps.Queries.UserProfileEmailChange(ctx, sqlc.UserProfileEmailChangeParams{
		Email:  address,
		UserID: me.ID,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: change the mail address: %w", err)
	}

	packed, err := service.Pack(ctx, me, user.PackOptions{
		Schema:         user.SchemaMeDetailed,
		IncludeSecrets: true,
		Me:             me,
	})
	if err != nil {
		return nil, err
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: me.ID,
			Type:   "meUpdated",
			Body:   packed,
		},
	})

	if hasAddress {
		// The upstream implementation sends a mail with the code of the
		// verification to the address. It waits for no answer, so a failure
		// of the mail server does not fail the call.
		code, err := secure.Lower(emailVerifyCodeLength)
		if err != nil {
			return nil, fmt.Errorf("endpoints: draw the code of the verification: %w", err)
		}

		if err := req.Deps.Queries.UserProfileEmailVerifyCodeSet(ctx, sqlc.UserProfileEmailVerifyCodeSetParams{
			Code:   code,
			UserID: me.ID,
		}); err != nil {
			return nil, fmt.Errorf("endpoints: remember the code of the verification: %w", err)
		}

		link := req.Deps.Config.URL + "/verify-email/" + code

		err = req.Deps.Mails.Send(ctx, address,
			"Email verification",
			`To verify email, please click this link:<br><a href="`+link+`">`+link+`</a>`,
			"To verify email, please click this link: "+link)
		if err != nil {
			loggerOf(req).Error("the mail of the verification could not be sent", "error", err)
		}
	}

	return packed, nil
}

// iSigninHistory shows the sign ins of the account of the caller.
//
// The rules are the ones of the upstream i/signin-history endpoint.
func iSigninHistory(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := signinHistoryParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	history, err := service.SigninHistory(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(history))

	for _, signin := range history {
		out = append(out, map[string]any{
			"id":        signin.ID,
			"createdAt": signin.CreatedAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"ip":        signin.IP,
			"headers":   signin.Headers,
			"success":   signin.Success,
		})
	}

	return out, nil
}

// iRegenerateToken draws a new native application token for the account of the
// caller.
//
// The rules are the ones of the upstream i/regenerate-token endpoint.
func iRegenerateToken(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newCredentialError("Incorrect password.", "INCORRECT_PASSWORD", "")
	}

	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	token, err := secure.Lower(16)
	if err != nil {
		return nil, fmt.Errorf("endpoints: draw the token: %w", err)
	}

	if err := req.Deps.Queries.UserTokenSet(ctx, sqlc.UserTokenSetParams{
		ID:    me.ID,
		Token: &token,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: change the token: %w", err)
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: me.ID,
			Type:   "myTokenRegenerated",
			Body:   map[string]any{},
		},
	})

	return nil, nil
}

// iRevokeToken takes an access token of the account of the caller away.
//
// The rules are the ones of the upstream i/revoke-token endpoint.
//
// The endpoint does not demand a credential of its own, because the access
// token of the caller may be the one that is taken away.
func iRevokeToken(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, &apierr.APIError{
			Message:        "Credential required.",
			Code:           "CREDENTIAL_REQUIRED",
			ID:             errIDRevokeTokenCredentialRequired,
			Kind:           apierr.KindClient,
			HTTPStatusCode: http.StatusUnauthorized,
		}
	}

	var targetID string

	tokenID, hasTokenID := req.Params.String("tokenId")
	token, hasToken := req.Params.String("token")

	switch {
	case hasTokenID:
		row, err := req.Deps.Queries.AccessTokenOfIDAndUser(ctx, sqlc.AccessTokenOfIDAndUserParams{
			ID:     tokenID,
			UserID: me.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("endpoints: look up the access token: %w", err)
		}
		targetID = row.ID
	case hasToken && token != "":
		row, err := req.Deps.Queries.AccessTokenOfTokenAndUser(ctx, sqlc.AccessTokenOfTokenAndUserParams{
			Token:  token,
			UserID: me.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("endpoints: look up the access token: %w", err)
		}
		targetID = row.ID
	default:
		return nil, apierr.NewInvalidParam()
	}

	// An application may only take away the token that it uses itself.
	if req.User != nil && req.User.AccessTokenID != "" && req.User.AccessTokenID != targetID {
		return nil, &apierr.APIError{
			Message:        "Permission denied.",
			Code:           "PERMISSION_DENIED",
			ID:             errIDRevokeTokenPermissionDenied,
			Kind:           apierr.KindPermission,
			HTTPStatusCode: http.StatusForbidden,
		}
	}

	if err := req.Deps.Queries.AccessTokenDeleteOfID(ctx, targetID); err != nil {
		return nil, fmt.Errorf("endpoints: take the access token away: %w", err)
	}

	return nil, nil
}

// signinHistoryParams reads the pagination of the history of the sign ins.
func signinHistoryParams(req *api.Request) (user.SigninHistoryOptions, error) {
	out := user.SigninHistoryOptions{Limit: 10}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	return out, nil
}

// newCredentialError renders an error of the endpoints of the credentials of
// an account.
func newCredentialError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
