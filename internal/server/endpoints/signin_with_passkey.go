/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/webauthn"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The identifiers of the errors of the sign in with a passkey route.
//
// The upstream backend registers the route outside of the API call service,
// so the errors are plain objects that only hold the identifier of the error.
const (
	errIDPasskeyBadContext     = "1658cc2e-4495-461f-aee4-d403cdf073c1"
	errIDPasskeyNoChallenge    = "2d16e51c-007b-4edd-afd2-f7dd02c947f6"
	errIDPasskeyUnknownKey     = "36b96a7d-b547-412d-aeed-2d611cdc8cdc"
	errIDPasskeyFailed         = "b18c89a7-5b5e-4cec-bb5b-0419f332d430"
	errIDPasskeyNotVerified    = "932c904e-9460-45b7-9ce6-7ed33be7eb2c"
	errIDPasskeyNoSuchUser     = "652f899f-66d4-490e-993e-6606c8ec04c3"
	errIDPasskeyNoPasswordLess = "2d84773e-f7b7-4d0b-8f72-bb69b584c912"
)

// passkeyLimiter limits the sign ins with a passkey of an address.
//
// The upstream backend keeps the counters in Redis, so that the limit holds
// across several instances. This build keeps them in the Redis of the instance
// when it names one, and in the process when it names none.
//
// See the note on the limiter of the sign in (`signinLimiter`).
var passkeyLimiter = ratelimit.NewLimiter()

// signinWithPasskey authenticates an account with a credential.
//
// The rules are the ones of the upstream SigninWithPasskeyApiService: a
// request without a credential asks the browser for one, and a request with a
// credential signs the account of it in.
func signinWithPasskey(ctx context.Context, req *api.Request) (any, error) {
	// The upstream backend restricts the cross origin requests of the route to
	// the address of the instance.
	req.ResponseHeader.Set("Access-Control-Allow-Origin", req.Deps.Config.URL)
	req.ResponseHeader.Set("Access-Control-Allow-Credentials", "true")

	if err := checkPasskeyRateLimit(req); err != nil {
		return nil, err
	}

	service := req.Deps.WebAuthns

	// The browser asks for a credential.
	raw, present := req.Params["credential"]
	if !present || raw == nil {
		options, contextID, err := service.InitiateSignInWithPasskey(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"option":  options,
			"context": contextID,
		}, nil
	}

	// The context is always made by the instance, so anything that is not a
	// random UUID of the version four is refused.
	contextID, ok := req.Params.String("context")
	if !ok || !webauthn.ValidContext(contextID) {
		return nil, signinError(http.StatusBadRequest, errIDPasskeyBadContext)
	}

	assertion, err := passkeyAssertion(raw)
	if err != nil {
		return nil, signinError(http.StatusBadRequest, errIDPasskeyBadContext)
	}

	userID, err := service.VerifySignInWithPasskey(ctx, contextID, assertion)
	if err != nil {
		switch {
		case errors.Is(err, webauthn.ErrChallengeNotFound):
			return nil, signinError(http.StatusForbidden, errIDPasskeyNoChallenge)
		case errors.Is(err, webauthn.ErrNoSuchCredential):
			return nil, signinError(http.StatusForbidden, errIDPasskeyUnknownKey)
		case errors.Is(err, webauthn.ErrNotVerified):
			// The answer is well made, but the signature of it is not the
			// one of the credential, so the instance does not know the
			// account of it.
			return nil, signinError(http.StatusForbidden, errIDPasskeyNotVerified)
		default:
			return nil, signinError(http.StatusForbidden, errIDPasskeyFailed)
		}
	}

	users := req.Deps.Users

	account, err := users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, signinError(http.StatusForbidden, errIDPasskeyNoSuchUser)
	}
	if account.IsSuspended {
		return nil, signinError(http.StatusForbidden, errIDSuspended)
	}

	profile, err := users.Profile(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, signinError(http.StatusForbidden, errIDPasskeyNoSuchUser)
	}

	signinRequest := user.SigninRequest{
		RemoteAddr: req.RemoteAddr,
		Header:     req.Header,
	}

	// The account was authenticated, but the sign in without a password is
	// not allowed.
	if !profile.UsePasswordLessLogin {
		if err := users.FailSignin(ctx, account, signinRequest); err != nil {
			return nil, err
		}
		return nil, signinError(http.StatusForbidden, errIDPasskeyNoPasswordLess)
	}

	outcome, err := users.FinishSignin(ctx, account, signinRequest)
	if err != nil {
		return nil, err
	}

	// The account is told that it signed in.
	//
	// The upstream backend makes the notification in the sign in service,
	// which is registered outside of the API call service.
	if err := req.Deps.Notifications.Create(ctx, outcome.ID, sqlc.Notification{
		Type: "login",
	}); err != nil {
		return nil, err
	}

	return map[string]any{
		"signinResponse": map[string]any{
			"finished": true,
			"id":       outcome.ID,
			"i":        outcome.Token,
		},
	}, nil
}

// passkeyAssertion reads the answer of the browser.
//
// The rules are the ones of the upstream AuthenticationResponseJSON, which the
// browser sends to the instance.
func passkeyAssertion(raw any) (webauthn.Assertion, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return webauthn.Assertion{}, err
	}

	var assertion webauthn.Assertion
	if err := json.Unmarshal(encoded, &assertion); err != nil {
		return webauthn.Assertion{}, err
	}
	if assertion.ID == "" {
		return webauthn.Assertion{}, errors.New("endpoints: the answer of the browser holds no credential")
	}
	return assertion, nil
}

// checkPasskeyRateLimit applies the rate limit of the sign in with a passkey.
//
// The upstream backend allows one attempt every two hundred and fifty
// milliseconds and two hundred attempts per half an hour for every address.
func checkPasskeyRateLimit(req *api.Request) error {
	if !req.Deps.Config.IPRateLimitEnabled() {
		return nil
	}

	actor := ratelimit.ActorKey(req.RemoteAddr)
	for _, limiter := range limitersOf(req, passkeyLimiter) {
		if !limiter.Limit(actor+":passkey:min", 250*time.Millisecond, 1) {
			return tooManyAttemptsError()
		}
		if !limiter.Limit(actor+":passkey", 30*time.Minute, 200) {
			return tooManyAttemptsError()
		}
	}
	return nil
}
