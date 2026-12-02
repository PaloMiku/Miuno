/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"errors"
	"net/http"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The names of the answers of the client to the captcha of the instance.
//
// The rules are the ones of the upstream backend, which reads the answers out
// of the body of the request under these names.
const (
	captchaAnswerHcaptcha  = "hcaptcha-response"
	captchaAnswerRecaptcha = "g-recaptcha-response"
	captchaAnswerTurnstile = "turnstile-response"
	captchaAnswerMcaptcha  = "m-captcha-response"
	captchaAnswerCap       = "cap-response"
)

// captchaAnswers reads the answers of the client to the captcha of the
// instance.
//
// The rules are the ones of the upstream backend, which reads the answers out
// of the body of the request.
func captchaAnswers(params api.Params) captcha.Answers {
	return captcha.Answers{
		Hcaptcha:  captchaAnswer(params, captchaAnswerHcaptcha),
		Recaptcha: captchaAnswer(params, captchaAnswerRecaptcha),
		Turnstile: captchaAnswer(params, captchaAnswerTurnstile),
		Mcaptcha:  captchaAnswer(params, captchaAnswerMcaptcha),
		Cap:       captchaAnswer(params, captchaAnswerCap),
	}
}

// captchaAnswer reads an answer of the client that may be missing.
//
// An answer that is not a text is no answer at all, the way the upstream
// backend reads it.
func captchaAnswer(params api.Params, name string) *string {
	value, ok := params[name]
	if !ok || value == nil {
		return nil
	}

	text, ok := value.(string)
	if !ok {
		return nil
	}

	return &text
}

// captchaRawError renders the failure of the captcha for the routes that the
// upstream backend registers outside of the API call service.
//
// The rules are the ones of the upstream backend, whose default error handler
// answers with the shape below.
func captchaRawError(err error) error {
	var failure *captcha.Error
	if !errors.As(err, &failure) {
		return err
	}

	return &api.RawError{
		StatusCode: http.StatusBadRequest,
		Body:       rawErrorBody(http.StatusBadRequest, failure.Message),
	}
}

// captchaAPIError renders the failure of the captcha for the endpoints of the
// administration.
//
// The rules are the ones of the upstream admin/captcha/save endpoint, which
// answers every failure of the captcha with an error of its own kind.
func captchaAPIError(err error) error {
	var failure *captcha.Error
	if !errors.As(err, &failure) {
		return err
	}

	switch failure.Code {
	case captcha.CodeInvalidProvider:
		return newCaptchaError(failure.Message, captcha.CodeInvalidProvider, errIDCaptchaInvalidProvider, 400)
	case captcha.CodeInvalidParameters:
		return newCaptchaError(failure.Message, captcha.CodeInvalidParameters, errIDCaptchaInvalidParameters, 400)
	case captcha.CodeNoResponseProvided:
		return newCaptchaError(failure.Message, captcha.CodeNoResponseProvided, errIDCaptchaNoResponseProvided, 400)
	case captcha.CodeRequestFailed:
		return newCaptchaError(failure.Message, captcha.CodeRequestFailed, errIDCaptchaRequestFailed, 500)
	case captcha.CodeVerificationFailed:
		return newCaptchaError(failure.Message, captcha.CodeVerificationFailed, errIDCaptchaVerificationFailed, 400)
	default:
		return newCaptchaError(failure.Message, captcha.CodeUnknown, errIDCaptchaUnknown, 500)
	}
}

// captchaText returns the text of a parameter a client may send or leave out.
//
// A parameter that the client left out, or that it sent as null, holds no text
// at all.
func captchaText(value optional) *string {
	if !value.Set || value.Null {
		return nil
	}

	text, ok := value.Value.(string)
	if !ok {
		return nil
	}

	return &text
}
