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

// The identifiers of the errors of the sign in route.
//
// The upstream backend registers the route outside of the API call service,
// so the errors are plain objects that only hold the identifier of the
// error.
const (
	errIDNoSuchUser      = "6cc579cc-885d-43d8-95c2-b8c7fc963280"
	errIDSuspended       = "e03a5f46-d309-4865-9b69-56282d94e1eb"
	errIDWrongPassword   = "932c904e-9460-45b7-9ce6-7ed33be7eb2c"
	errIDWrongToken      = "cdf1235b-ac71-46d4-a3a6-84ccce48df6f"
	errIDWrongPasskey    = "93b86c4b-72f9-40eb-9815-798928603d1e"
	errIDTooManyAttempts = "22d05606-fbcf-421a-a2db-b32610dcfd1b"
)

// signinLimiter limits the sign in attempts of an address.
//
// The upstream backend keeps the counters in Redis, so that the limit holds
// across several instances. This build keeps them in the Redis of the instance
// when it names one, and in the process when it names none.
//
// The limiter is a package level value because the endpoints of this package
// are functions that take their dependencies as an argument, and the limiter of
// the sign in is asked for by a helper that takes only the request. The
// limiter that the request carries replaces it when the instance names a
// Redis (see `limiterOf`).
var signinLimiter = ratelimit.NewLimiter()

// signinFlow authenticates an account.
//
// The upstream backend registers this route outside of the API call service,
// so the errors are plain objects that only hold the identifier of the error.
func signinFlow(ctx context.Context, req *api.Request) (any, error) {
	// The upstream backend restricts the cross origin requests of the sign
	// in route to the address of the instance.
	req.ResponseHeader.Set("Access-Control-Allow-Origin", req.Deps.Config.URL)
	req.ResponseHeader.Set("Access-Control-Allow-Credentials", "true")

	if err := checkSigninRateLimit(req); err != nil {
		return nil, err
	}

	username, ok := req.Params.String("username")
	if !ok {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}

	password, err := optionalString(req.Params, "password")
	if err != nil {
		return nil, err
	}

	token, err := optionalString(req.Params, "token")
	if err != nil {
		return nil, err
	}

	credential, err := optionalCredential(req.Params)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	outcome, err := service.Signin(ctx, user.SigninRequest{
		Username:   username,
		Password:   password,
		Token:      token,
		Credential: credential,
		Captcha:    captchaAnswers(req.Params),
		RemoteAddr: req.RemoteAddr,
		Header:     req.Header,
	})
	if err != nil {
		switch {
		case errors.Is(err, user.ErrNoSuchUser):
			return nil, signinError(http.StatusNotFound, errIDNoSuchUser)
		case errors.Is(err, user.ErrSuspended):
			return nil, signinError(http.StatusForbidden, errIDSuspended)
		case errors.Is(err, user.ErrWrongPassword):
			return nil, signinError(http.StatusForbidden, errIDWrongPassword)
		case errors.Is(err, user.ErrWrongToken):
			return nil, signinError(http.StatusForbidden, errIDWrongToken)
		case errors.Is(err, user.ErrWrongPasskey):
			return nil, signinError(http.StatusForbidden, errIDWrongPasskey)
		default:
			// The upstream backend asks the provider of the captcha before it
			// tells whether the password was right, and it answers a failed
			// captcha with the shape of the default error handler of the web
			// framework.
			return nil, captchaRawError(err)
		}
	}

	if !outcome.Finished {
		answer := map[string]any{
			"finished": false,
			"next":     outcome.Next,
		}
		// The step of a passkey holds the request of a credential, so that
		// the browser knows which credentials it may use.
		if outcome.AuthRequest != nil {
			answer["authRequest"] = outcome.AuthRequest
		}
		return answer, nil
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
		"finished": true,
		"id":       outcome.ID,
		"i":        outcome.Token,
	}, nil
}

// optionalString reads a parameter that may be missing.
//
// It reports an error when the parameter is present but is not a string,
// which the upstream implementation answers with a bad request.
func optionalString(params api.Params, name string) (*string, error) {
	value, present := params[name]
	if !present || value == nil {
		return nil, nil
	}
	text, ok := value.(string)
	if !ok {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}
	return &text, nil
}

// optionalCredential reads the answer of the browser to a request of a
// credential.
//
// It returns nil when the client does not send one, and it reports an error
// when the answer is not a valid one.
func optionalCredential(params api.Params) (*webauthn.Assertion, error) {
	value, present := params["credential"]
	if !present || value == nil {
		return nil, nil
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}

	var assertion webauthn.Assertion
	if err := json.Unmarshal(encoded, &assertion); err != nil {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}

	return &assertion, nil
}

// signinError renders the error of the sign in route.
func signinError(status int, id string) error {
	return &api.RawError{
		StatusCode: status,
		Body: map[string]any{
			"error": map[string]any{
				"id": id,
			},
		},
	}
}

// checkSigninRateLimit applies the rate limit of the sign in route.
//
// The upstream backend allows one attempt per second and ten attempts per
// hour for every address.
func checkSigninRateLimit(req *api.Request) error {
	if !req.Deps.Config.IPRateLimitEnabled() {
		return nil
	}

	actor := ratelimit.ActorKey(req.RemoteAddr)
	for _, limiter := range limitersOf(req, signinLimiter) {
		if !limiter.Limit(actor+":signin:min", time.Second, 1) {
			return tooManyAttemptsError()
		}
		if !limiter.Limit(actor+":signin", time.Hour, 10) {
			return tooManyAttemptsError()
		}
	}
	return nil
}

// limiterOf answers with the limiter of the request, or with the given one.
//
// The limiter of the dependencies of the request is the limiter that counts in
// the Redis of the instance, and the given one is the limiter of the process
// that the endpoints of this package keep for the case of an instance that
// names no Redis.
func limiterOf(req *api.Request, fallback *ratelimit.Limiter) *ratelimit.Limiter {
	if req == nil || req.Deps == nil || req.Deps.Limiter == nil {
		return fallback
	}
	return req.Deps.Limiter
}

// limitersOf answers with every limiter that has to allow a hit.
//
// The limiter of the request counts in Redis when the instance names one, and
// a Redis that cannot be reached lets the hit through. The process limiter is
// kept beside it for the routes whose limit must survive the loss of the
// Redis, so that a broken Redis does not remove the limit of the sign in.
//
// A request that carries a process limiter uses it alone: the process limiter
// of the request is already a local limit, and a second one would only count
// the same hit twice.
func limitersOf(req *api.Request, fallback *ratelimit.Limiter) []*ratelimit.Limiter {
	shared := limiterOf(req, nil)
	switch {
	case shared == nil:
		if fallback == nil {
			return nil
		}
		return []*ratelimit.Limiter{fallback}
	case shared.IsProcess():
		return []*ratelimit.Limiter{shared}
	case fallback == nil:
		return []*ratelimit.Limiter{shared}
	default:
		return []*ratelimit.Limiter{fallback, shared}
	}
}

// tooManyAttemptsError renders the error of a rate limited sign in.
func tooManyAttemptsError() error {
	return &api.RawError{
		StatusCode: http.StatusTooManyRequests,
		Body: map[string]any{
			"error": map[string]any{
				"message": "Too many failed attempts to sign in. Try again later.",
				"code":    "TOO_MANY_AUTHENTICATION_FAILURES",
				"id":      errIDTooManyAttempts,
			},
		},
	}
}
