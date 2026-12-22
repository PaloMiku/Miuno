/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package captcha asks the provider of the captcha of the instance whether the
// answer of the client is a good one.
//
// The upstream backend has a service of its own for the captcha, and it asks
// the provider when an account signs up, when an account signs in, and when an
// administrator changes the captcha of the instance. The port asks the same
// way, with the same addresses and with the same shapes of the request and of
// the answer, but the provider of the test of the upstream backend is not
// among them: the port ships no captcha of the test (see docs/divergence.md).
package captcha

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The names of the providers of the captcha that the upstream backend knows.
const (
	// ProviderNone is the name of the provider that asks nothing.
	ProviderNone = "none"
	// ProviderHcaptcha is the name of the provider of the hCaptcha.
	ProviderHcaptcha = "hcaptcha"
	// ProviderMcaptcha is the name of the provider of the mCaptcha.
	ProviderMcaptcha = "mcaptcha"
	// ProviderRecaptcha is the name of the provider of the reCaptcha.
	ProviderRecaptcha = "recaptcha"
	// ProviderTurnstile is the name of the provider of the Turnstile.
	ProviderTurnstile = "turnstile"
	// ProviderCap is the name of the provider of the Cap.
	//
	// The upstream backend does not know this provider: Cap is a self-hosted
	// proof-of-work captcha, and an instance that runs one asks this backend
	// to check the answer of the client against its own server rather than
	// against a service of the outside.
	ProviderCap = "cap"
)

// The names of the failures of the captcha.
//
// The rules are the ones of the upstream CaptchaService, which names every
// failure of the captcha.
const (
	// CodeInvalidProvider reports a provider that the upstream backend does
	// not know.
	CodeInvalidProvider = "INVALID_PROVIDER"
	// CodeInvalidParameters reports parameters that the provider needs and
	// that the caller did not name.
	CodeInvalidParameters = "INVALID_PARAMETERS"
	// CodeNoResponseProvided reports a client that named no answer.
	CodeNoResponseProvided = "NO_RESPONSE_PROVIDED"
	// CodeRequestFailed reports a provider that could not be reached.
	CodeRequestFailed = "REQUEST_FAILED"
	// CodeVerificationFailed reports an answer that the provider refused.
	CodeVerificationFailed = "VERIFICATION_FAILED"
	// CodeUnknown reports a failure that the upstream backend does not know.
	CodeUnknown = "UNKNOWN"
)

// The addresses of the providers of the captcha.
//
// The rules are the ones of the upstream CaptchaService, which asks the
// providers at these addresses.
const (
	hcaptchaAddress  = "https://hcaptcha.com/siteverify"
	recaptchaAddress = "https://www.recaptcha.net/recaptcha/api/siteverify"
	turnstileAddress = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	mcaptchaPath     = "/api/v1/pow/siteverify"
	// capSiteverifyPath is the path of the endpoint of a Cap server that
	// checks the token of the client.
	//
	// The rules are the ones of the standalone server of Cap
	// (standalone/src/siteverify.js of the tree of Cap), which mounts the
	// reCAPTCHA-compatible check at /:siteKey?/siteverify and answers with
	// the document {"success": true|false}.
	capSiteverifyPath = "/siteverify"
)

// The time the port waits for a provider of the captcha.
//
// The rules are the ones of the upstream HttpRequestService, which waits five
// seconds for the answer of a provider.
const timeout = 5 * time.Second

// maxAnswerBytes bounds the answer of a provider of the captcha that is read
// into memory.
const maxAnswerBytes = 64 << 10

// readAnswer reads the answer of a provider and refuses one that is larger
// than the bound.
func readAnswer(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxAnswerBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxAnswerBytes {
		return nil, fmt.Errorf("the answer is larger than %d bytes", maxAnswerBytes)
	}
	return raw, nil
}

// Error is a failure of the captcha.
type Error struct {
	// Code is the name of the failure.
	Code string
	// Message is the text of the failure.
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string { return e.Message }

// Settings holds the settings of the captcha of the instance.
//
// The rules are the ones of the upstream settings of the instance: every
// provider of them may be turned on, and the provider of the instance is the
// first one that is turned on.
type Settings struct {
	// EnableHcaptcha tells whether the instance asks the hCaptcha.
	EnableHcaptcha bool
	// HcaptchaSiteKey is the key of the site of the hCaptcha.
	HcaptchaSiteKey string
	// HcaptchaSecretKey is the secret of the hCaptcha.
	HcaptchaSecretKey string
	// EnableMcaptcha tells whether the instance asks the mCaptcha.
	EnableMcaptcha bool
	// McaptchaSiteKey is the key of the site of the mCaptcha.
	McaptchaSiteKey string
	// McaptchaSecretKey is the secret of the mCaptcha.
	McaptchaSecretKey string
	// McaptchaInstanceURL is the address of the instance of the mCaptcha.
	McaptchaInstanceURL string
	// EnableRecaptcha tells whether the instance asks the reCaptcha.
	EnableRecaptcha bool
	// RecaptchaSiteKey is the key of the site of the reCaptcha.
	RecaptchaSiteKey string
	// RecaptchaSecretKey is the secret of the reCaptcha.
	RecaptchaSecretKey string
	// EnableTurnstile tells whether the instance asks the Turnstile.
	EnableTurnstile bool
	// TurnstileSiteKey is the key of the site of the Turnstile.
	TurnstileSiteKey string
	// TurnstileSecretKey is the secret of the Turnstile.
	TurnstileSecretKey string
	// EnableCap tells whether the instance asks the Cap.
	EnableCap bool
	// CapSiteKey is the key of the site of the Cap.
	CapSiteKey string
	// CapSecretKey is the secret of the Cap.
	CapSecretKey string
	// CapInstanceURL is the address of the server of the Cap.
	CapInstanceURL string
	// EnableGate asks a browser to pass the captcha before the client boots
	// when it has not opened the instance for a long time.
	EnableGate bool
	// GateTTLSeconds is how long a passed gate stays valid, in seconds. A nil
	// value keeps the configured default.
	GateTTLSeconds *int
}

// Provider returns the provider of the captcha of the instance.
//
// The rules are the ones of the upstream CaptchaService, which takes the first
// provider that the instance turned on.
func (s Settings) Provider() string {
	switch {
	case s.EnableHcaptcha:
		return ProviderHcaptcha
	case s.EnableMcaptcha:
		return ProviderMcaptcha
	case s.EnableRecaptcha:
		return ProviderRecaptcha
	case s.EnableTurnstile:
		return ProviderTurnstile
	case s.EnableCap:
		return ProviderCap
	}

	return ProviderNone
}

// Enabled reports whether the instance asks a provider of the captcha that it
// can verify. It reads the settings the way Verify reads them, so a provider
// that is turned on without the keys that verification needs is not an active
// captcha.
func (s Settings) Enabled() bool {
	return (s.EnableHcaptcha && s.HcaptchaSecretKey != "") ||
		(s.EnableMcaptcha && s.McaptchaSecretKey != "" && s.McaptchaSiteKey != "" &&
			s.McaptchaInstanceURL != "") ||
		(s.EnableRecaptcha && s.RecaptchaSecretKey != "") ||
		(s.EnableTurnstile && s.TurnstileSecretKey != "") ||
		(s.EnableCap && (s.CapInstanceURL == "" || s.CapSecretKey != ""))
}

// Answers holds the answers of the client to the captcha of the instance.
//
// The rules are the ones of the upstream backend, which reads the answers out
// of the body of the request.
type Answers struct {
	// Hcaptcha is the answer of the hCaptcha.
	Hcaptcha *string
	// Recaptcha is the answer of the reCaptcha.
	Recaptcha *string
	// Turnstile is the answer of the Turnstile.
	Turnstile *string
	// Mcaptcha is the answer of the mCaptcha.
	Mcaptcha *string
	// Cap is the answer of the Cap.
	Cap *string
}

// Service asks the providers of the captcha.
type Service struct {
	client *http.Client
	// hcaptchaAddress is the address of the hCaptcha.
	hcaptchaAddress string
	// recaptchaAddress is the address of the reCaptcha.
	recaptchaAddress string
	// turnstileAddress is the address of the Turnstile.
	turnstileAddress string
	// builtin is the challenge service that the built-in Cap provider uses.
	builtin     *Builtin
	builtinOnce sync.Once
}

// NewService returns a service that asks the providers of the captcha.
//
// The optional options configure the built-in Cap-compatible challenge
// service. A service built without options uses the defaults of the reference
// server of Cap.
func NewService(options ...BuiltinOptions) *Service {
	s := &Service{
		client:           &http.Client{Timeout: timeout},
		hcaptchaAddress:  hcaptchaAddress,
		recaptchaAddress: recaptchaAddress,
		turnstileAddress: turnstileAddress,
	}
	if len(options) > 0 {
		s.builtin, _ = NewBuiltin(options[0])
	}
	return s
}

// Builtin returns the challenge service of the built-in Cap provider.
//
// Every service shares one challenge service per Service value, so a token
// issued by the challenge routes is consumed by the verification of the same
// Service.
func (s *Service) Builtin() *Builtin {
	s.builtinOnce.Do(func() {
		if s.builtin == nil {
			s.builtin, _ = NewBuiltin(BuiltinOptions{})
		}
	})
	return s.builtin
}

// Verify checks the answers of the client against the providers of the
// instance.
//
// The rules are the ones of the upstream SignupApiService and the upstream
// SigninApiService, which ask every provider that the instance turned on, and
// which ask the hCaptcha, then the mCaptcha, then the reCaptcha, then the
// Turnstile and then the captcha of the test.
func (s *Service) Verify(ctx context.Context, settings Settings, answers Answers) error {
	if settings.EnableHcaptcha && settings.HcaptchaSecretKey != "" {
		if err := s.verifyHcaptcha(ctx, settings.HcaptchaSecretKey, answers.Hcaptcha); err != nil {
			return err
		}
	}

	if settings.EnableMcaptcha && settings.McaptchaSecretKey != "" &&
		settings.McaptchaSiteKey != "" && settings.McaptchaInstanceURL != "" {
		if err := s.verifyMcaptcha(ctx, settings.McaptchaSecretKey, settings.McaptchaSiteKey,
			settings.McaptchaInstanceURL, answers.Mcaptcha); err != nil {
			return err
		}
	}

	if settings.EnableRecaptcha && settings.RecaptchaSecretKey != "" {
		if err := s.verifyRecaptcha(ctx, settings.RecaptchaSecretKey, answers.Recaptcha); err != nil {
			return err
		}
	}

	if settings.EnableTurnstile && settings.TurnstileSecretKey != "" {
		if err := s.verifyTurnstile(ctx, settings.TurnstileSecretKey, answers.Turnstile); err != nil {
			return err
		}
	}

	if settings.EnableCap {
		if settings.CapInstanceURL == "" {
			if err := s.verifyBuiltinCap(answers.Cap); err != nil {
				return err
			}
		} else if settings.CapSecretKey != "" {
			if err := s.verifyCap(ctx, settings.CapSecretKey, settings.CapSiteKey,
				settings.CapInstanceURL, answers.Cap); err != nil {
				return err
			}
		}
	}

	return nil
}

// Save asks the provider of the captcha whether the answer of the client is a
// good one.
//
// The rules are the ones of the upstream CaptchaService.save, which asks the
// provider before the settings of the captcha are written down, and which
// refuses to write them when the answer of the client is not a good one.
func (s *Service) Save(ctx context.Context, provider string, params SaveParams) error {
	switch provider {
	case ProviderNone:
		return nil
	case ProviderHcaptcha:
		if missing(params.Secret) || missing(params.CaptchaResult) {
			return &Error{
				Code:    CodeInvalidParameters,
				Message: "hcaptcha-failed: secret and captureResult are required",
			}
		}
		return s.verifyHcaptcha(ctx, *params.Secret, params.CaptchaResult)
	case ProviderMcaptcha:
		if missing(params.Secret) || missing(params.SiteKey) ||
			missing(params.InstanceURL) || missing(params.CaptchaResult) {
			return &Error{
				Code:    CodeInvalidParameters,
				Message: "mcaptcha-failed: secret, sitekey, instanceUrl and captureResult are required",
			}
		}
		return s.verifyMcaptcha(ctx, *params.Secret, *params.SiteKey, *params.InstanceURL, params.CaptchaResult)
	case ProviderRecaptcha:
		if missing(params.Secret) || missing(params.CaptchaResult) {
			return &Error{
				Code:    CodeInvalidParameters,
				Message: "recaptcha-failed: secret and captureResult are required",
			}
		}
		return s.verifyRecaptcha(ctx, *params.Secret, params.CaptchaResult)
	case ProviderTurnstile:
		if missing(params.Secret) || missing(params.CaptchaResult) {
			return &Error{
				Code:    CodeInvalidParameters,
				Message: "turnstile-failed: secret and captureResult are required",
			}
		}
		return s.verifyTurnstile(ctx, *params.Secret, params.CaptchaResult)
	case ProviderCap:
		if missing(params.CaptchaResult) {
			return &Error{
				Code:    CodeInvalidParameters,
				Message: "cap-failed: captureResult is required",
			}
		}
		if missing(params.InstanceURL) {
			return s.verifyBuiltinCap(params.CaptchaResult)
		}
		if missing(params.Secret) {
			return &Error{
				Code:    CodeInvalidParameters,
				Message: "cap-failed: secret, instanceUrl and captureResult are required",
			}
		}
		return s.verifyCap(ctx, *params.Secret, "", *params.InstanceURL, params.CaptchaResult)
	}

	return &Error{
		Code:    CodeInvalidProvider,
		Message: "Invalid captcha provider: " + provider,
	}
}

// SaveParams holds the parameters of the change of the captcha of the
// instance.
//
// The rules are the ones of the upstream CaptchaService.save.
type SaveParams struct {
	// SiteKey is the key of the site of the provider.
	SiteKey *string
	// Secret is the secret of the provider.
	Secret *string
	// InstanceURL is the address of the instance of the provider.
	InstanceURL *string
	// CaptchaResult is the answer of the client.
	CaptchaResult *string
}

// missing reports whether a parameter of the change of the captcha is missing.
//
// The rules are the ones of the upstream CaptchaService.save, which holds a
// parameter that the caller did not name and a parameter that the caller named
// as an empty text to be missing alike.
func missing(value *string) bool {
	return value == nil || *value == ""
}

// verifyHcaptcha asks the hCaptcha whether the answer of the client is good.
//
// The rules are the ones of the upstream CaptchaService, which sends the
// secret of the instance and the answer of the client as a form.
func (s *Service) verifyHcaptcha(ctx context.Context, secret string, response *string) error {
	if response == nil {
		return &Error{Code: CodeNoResponseProvided, Message: "hcaptcha-failed: no response provided"}
	}

	answer, err := s.form(ctx, s.hcaptchaAddress, secret, *response)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "hcaptcha-request-failed: " + err.Error()}
	}

	if !answer.Success {
		return &Error{
			Code:    CodeVerificationFailed,
			Message: "hcaptcha-failed: " + strings.Join(answer.ErrorCodes, ", "),
		}
	}

	return nil
}

// verifyRecaptcha asks the reCaptcha whether the answer of the client is good.
//
// The rules are the ones of the upstream CaptchaService, which sends the
// secret of the instance and the answer of the client as a form.
func (s *Service) verifyRecaptcha(ctx context.Context, secret string, response *string) error {
	if response == nil {
		return &Error{Code: CodeNoResponseProvided, Message: "recaptcha-failed: no response provided"}
	}

	answer, err := s.form(ctx, s.recaptchaAddress, secret, *response)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "recaptcha-request-failed: " + err.Error()}
	}

	if !answer.Success {
		return &Error{
			Code:    CodeVerificationFailed,
			Message: "recaptcha-failed: " + strings.Join(answer.ErrorCodes, ", "),
		}
	}

	return nil
}

// verifyTurnstile asks the Turnstile whether the answer of the client is good.
//
// The rules are the ones of the upstream CaptchaService, which sends the
// secret of the instance and the answer of the client as a form.
func (s *Service) verifyTurnstile(ctx context.Context, secret string, response *string) error {
	if response == nil {
		return &Error{Code: CodeNoResponseProvided, Message: "turnstile-failed: no response provided"}
	}

	answer, err := s.form(ctx, s.turnstileAddress, secret, *response)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "turnstile-request-failed: " + err.Error()}
	}

	if !answer.Success {
		return &Error{
			Code:    CodeVerificationFailed,
			Message: "turnstile-failed: " + strings.Join(answer.ErrorCodes, ", "),
		}
	}

	return nil
}

// verifyMcaptcha asks the mCaptcha whether the answer of the client is good.
//
// The rules are the ones of the upstream CaptchaService, which sends the key
// of the site, the secret of the instance and the answer of the client as a
// document of the JSON, and which asks the instance of the mCaptcha at the
// path below its address.
func (s *Service) verifyMcaptcha(ctx context.Context, secret, siteKey, instanceURL string, response *string) error {
	if response == nil {
		return &Error{Code: CodeNoResponseProvided, Message: "mcaptcha-failed: no response provided"}
	}

	endpoint, err := url.Parse(instanceURL)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "mcaptcha-failed: " + err.Error()}
	}
	endpoint.Path = mcaptchaPath
	endpoint.RawQuery = ""

	body, err := json.Marshal(map[string]string{
		"key":    siteKey,
		"secret": secret,
		"token":  *response,
	})
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "mcaptcha-failed: " + err.Error()}
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(string(body)))
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "mcaptcha-failed: " + err.Error()}
	}
	request.Header.Set("Content-Type", "application/json")

	response2, err := s.client.Do(request)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "mcaptcha-failed: " + err.Error()}
	}
	defer response2.Body.Close()

	if response2.StatusCode != http.StatusOK {
		return &Error{
			Code:    CodeRequestFailed,
			Message: "mcaptcha-failed: mcaptcha didn't return 200 OK",
		}
	}

	contents, err := readAnswer(response2.Body)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "mcaptcha-failed: " + err.Error()}
	}

	var answer struct {
		Valid bool `json:"valid"`
	}
	if err := json.Unmarshal(contents, &answer); err != nil {
		return &Error{Code: CodeRequestFailed, Message: "mcaptcha-failed: " + err.Error()}
	}

	if !answer.Valid {
		return &Error{Code: CodeVerificationFailed, Message: "mcaptcha-request-failed"}
	}

	return nil
}

// verifyBuiltinCap asks the built-in challenge service whether the answer of
// the client is a live verified token.
func (s *Service) verifyBuiltinCap(response *string) error {
	if response == nil {
		return &Error{Code: CodeNoResponseProvided, Message: "cap-failed: no response provided"}
	}

	if !s.Builtin().ValidateToken(*response) {
		return &Error{Code: CodeVerificationFailed, Message: "cap-failed: invalid token"}
	}

	return nil
}

// verifyCap asks the server of the Cap whether the answer of the client is
// good.
//
// The rules are the ones of the standalone server of Cap
// (standalone/src/siteverify.js of the tree of Cap), which holds the
// reCAPTCHA-compatible check: the caller sends the secret of the site and the
// answer of the client as a form, and the server answers with the document
// {"success": true|false}. The answer is a token that is consumed once, so a
// token that was used already is refused the way a forged one is.
func (s *Service) verifyCap(ctx context.Context, secret, siteKey, instanceURL string, response *string) error {
	if response == nil {
		return &Error{Code: CodeNoResponseProvided, Message: "cap-failed: no response provided"}
	}

	endpoint, err := url.Parse(instanceURL)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "cap-failed: " + err.Error()}
	}
	endpoint.Path = strings.TrimSuffix(endpoint.Path, "/") + capSiteverifyPath
	endpoint.RawQuery = ""

	values := url.Values{}
	values.Set("secret", secret)
	if siteKey != "" {
		values.Set("sitekey", siteKey)
	}
	values.Set("response", *response)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(values.Encode()))
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "cap-failed: " + err.Error()}
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	result, err := s.client.Do(request)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "cap-request-failed: " + err.Error()}
	}
	defer result.Body.Close()

	contents, err := readAnswer(result.Body)
	if err != nil {
		return &Error{Code: CodeRequestFailed, Message: "cap-failed: " + err.Error()}
	}

	// A body that holds no verdict at all is a failure of the question rather
	// than a refusal of the answer: an address that names no server of Cap
	// answers with the page of something else.
	var verdict struct {
		Success *bool  `json:"success"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(contents, &verdict); err != nil || verdict.Success == nil {
		return &Error{
			Code:    CodeRequestFailed,
			Message: fmt.Sprintf("cap-failed: the server answered %d without a verdict", result.StatusCode),
		}
	}

	if !*verdict.Success {
		return &Error{Code: CodeVerificationFailed, Message: "cap-failed: " + verdict.Error}
	}

	return nil
}

// answer is the answer of a provider of the captcha.
type answer struct {
	// Success tells whether the answer of the client is a good one.
	Success bool `json:"success"`
	// ErrorCodes are the reasons of the refusal of the provider.
	ErrorCodes []string `json:"error-codes"`
}

// form asks a provider of the captcha whether the answer of the client is
// good.
//
// The rules are the ones of the upstream CaptchaService, which sends the
// secret of the instance and the answer of the client as a form.
func (s *Service) form(ctx context.Context, address, secret, response string) (answer, error) {
	values := url.Values{}
	values.Set("secret", secret)
	values.Set("response", response)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(values.Encode()))
	if err != nil {
		return answer{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	result, err := s.client.Do(request)
	if err != nil {
		return answer{}, err
	}
	defer result.Body.Close()

	if result.StatusCode < 200 || result.StatusCode >= 300 {
		return answer{}, fmt.Errorf("%d", result.StatusCode)
	}

	contents, err := readAnswer(result.Body)
	if err != nil {
		return answer{}, err
	}

	var body answer
	if err := json.Unmarshal(contents, &body); err != nil {
		return answer{}, err
	}

	return body, nil
}
