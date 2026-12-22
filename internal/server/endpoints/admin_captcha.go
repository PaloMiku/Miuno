/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// maxCaptchaGateTTLSeconds bounds the lifetime of a passed open-screen gate.
const maxCaptchaGateTTLSeconds = 10 * 365 * 24 * 60 * 60

// The identifiers of the errors of the endpoints of the captcha of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDCaptchaInvalidProvider    = "14bf7ae1-80cc-4363-acb2-4fd61d086af0"
	errIDCaptchaInvalidParameters  = "26654194-410e-44e2-b42e-460ff6f92476"
	errIDCaptchaNoResponseProvided = "40acbba8-0937-41fb-bb3f-474514d40afe"
	errIDCaptchaRequestFailed      = "0f4fe2f1-2c15-4d6e-b714-efbfcde231cd"
	errIDCaptchaVerificationFailed = "c41c067f-24f3-4150-84b2-b5a3ae8c2214"
	errIDCaptchaUnknown            = "f868d509-e257-42a9-99c1-42614b031a97"
)

// captchaProviders lists the providers of the captcha that the port knows.
//
// The provider of the test of the upstream backend is not among them: the
// port ships no captcha of the test (see docs/divergence.md).
var captchaProviders = []string{"none", "hcaptcha", "mcaptcha", "recaptcha", "turnstile", "cap"}

// adminCaptchaCurrent shows the settings of the captcha of the instance.
//
// The rules are the ones of the upstream admin/captcha/current endpoint: the
// provider of the instance is the first one that is turned on.
func adminCaptchaCurrent(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	settings, err := meta.LoadAdmin(ctx, req.Deps.Queries)
	if err != nil {
		return nil, err
	}

	// The provider of the instance is the first one that is turned on, and
	// the rule of it lives in the service of the captcha: the endpoint reads
	// the settings the way the verify of the captcha reads them, so that the
	// answer of the endpoint and the rule of the verify cannot drift apart.
	//
	// The keys are read out of the settings of the administration under the
	// names of the columns, because the answer of the endpoint holds them
	// under the names of the endpoint and a key that the row holds as
	// nothing is a key the endpoint answers with nothing.
	captchaSettings := captcha.SettingsOfAdmin(settings)
	provider := captchaSettings.Provider()

	difficulty := captcha.DefaultChallengeDifficulty
	if req.Deps != nil && req.Deps.Config != nil && req.Deps.Config.Captcha.ChallengeDifficulty > 0 {
		difficulty = req.Deps.Config.Captcha.ChallengeDifficulty
	}
	if value, ok := settings["capDifficulty"].(float64); ok &&
		value >= captcha.MinChallengeDifficulty && value <= captcha.MaxChallengeDifficulty {
		difficulty = int(value)
	}

	gateTTLSeconds := int(24 * time.Hour / time.Second)
	if req.Deps != nil && req.Deps.Config != nil {
		gateTTLSeconds = int(req.Deps.Config.CaptchaGateTTL() / time.Second)
	}
	if value, ok := settings["captchaGateTtlSeconds"].(float64); ok &&
		value >= 0 && value <= maxCaptchaGateTTLSeconds {
		gateTTLSeconds = int(value)
	}

	return map[string]any{
		"provider":       provider,
		"gate":           settings["enableCaptchaGate"],
		"gateTtlSeconds": gateTTLSeconds,
		"hcaptcha": map[string]any{
			"siteKey":   settings["hcaptchaSiteKey"],
			"secretKey": settings["hcaptchaSecretKey"],
		},
		"mcaptcha": map[string]any{
			"siteKey":     settings["mcaptchaSitekey"],
			"secretKey":   settings["mcaptchaSecretKey"],
			"instanceUrl": settings["mcaptchaInstanceUrl"],
		},
		"recaptcha": map[string]any{
			"siteKey":   settings["recaptchaSiteKey"],
			"secretKey": settings["recaptchaSecretKey"],
		},
		"turnstile": map[string]any{
			"siteKey":   settings["turnstileSiteKey"],
			"secretKey": settings["turnstileSecretKey"],
		},
		"cap": map[string]any{
			"siteKey":     settings["capSitekey"],
			"secretKey":   settings["capSecretKey"],
			"instanceUrl": settings["capInstanceUrl"],
			"difficulty":  difficulty,
		},
	}, nil
}

// adminCaptchaSave changes the settings of the captcha of the instance.
//
// The rules are the ones of the upstream admin/captcha/save endpoint: the
// provider of the instance is the one that the caller names, and the other ones
// are turned off.
//
// The upstream backend asks the provider of the captcha whether the answer of
// the client is a good one, and it only writes the settings when it is.
func adminCaptchaSave(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	provider, err := requiredStringParam(req.Params, "provider")
	if err != nil {
		return nil, err
	}
	if !isCaptchaProvider(provider) {
		// The upstream backend refuses a provider that it does not know before
		// the question reaches the service of the captcha, because the shape of
		// the parameter holds the list of the providers that it knows.
		return nil, apierr.NewInvalidParam()
	}

	captchaResult, err := optionalTextParam(req.Params, "captchaResult")
	if err != nil {
		return nil, err
	}
	sitekey, err := optionalTextParam(req.Params, "sitekey")
	if err != nil {
		return nil, err
	}
	secret, err := optionalTextParam(req.Params, "secret")
	if err != nil {
		return nil, err
	}
	instanceURL, err := optionalTextParam(req.Params, "instanceUrl")
	if err != nil {
		return nil, err
	}
	gate, err := optionalFlagParam(req.Params, "gate")
	if err != nil {
		return nil, err
	}
	gateTTL, err := optionalNumberParam(req.Params, "gateTtlSeconds")
	if err != nil {
		return nil, err
	}
	if gateTTL.Set && !gateTTL.Null {
		value, ok := gateTTL.Value.(int)
		if !ok || value < 0 || value > maxCaptchaGateTTLSeconds {
			return nil, apierr.NewInvalidParam()
		}
	}
	difficulty, err := optionalNumberParam(req.Params, "difficulty")
	if err != nil {
		return nil, err
	}
	if difficulty.Set && !difficulty.Null {
		value, ok := difficulty.Value.(int)
		if !ok || value < captcha.MinChallengeDifficulty || value > captcha.MaxChallengeDifficulty {
			return nil, apierr.NewInvalidParam()
		}
	}

	// The upstream backend asks the provider of the captcha whether the answer
	// of the client is a good one, and it writes the settings only when it is.
	if err := req.Deps.Captchas.Save(ctx, provider, captcha.SaveParams{
		SiteKey:       captchaText(sitekey),
		Secret:        captchaText(secret),
		InstanceURL:   captchaText(instanceURL),
		CaptchaResult: captchaText(captchaResult),
	}); err != nil {
		return nil, captchaAPIError(err)
	}

	sets := map[string]any{
		"enableHcaptcha":  provider == "hcaptcha",
		"enableMcaptcha":  provider == "mcaptcha",
		"enableRecaptcha": provider == "recaptcha",
		"enableTurnstile": provider == "turnstile",
		"enableCap":       provider == "cap",
	}
	if gate.Set && !gate.Null {
		if value, ok := gate.Value.(bool); ok {
			sets["enableCaptchaGate"] = value
		}
	}
	if gateTTL.Set {
		if gateTTL.Null {
			sets["captchaGateTtlSeconds"] = nil
		} else {
			sets["captchaGateTtlSeconds"] = int32(gateTTL.Value.(int))
		}
	}

	switch provider {
	case "hcaptcha":
		putCaptchaKey(sets, "hcaptchaSiteKey", sitekey)
		putCaptchaKey(sets, "hcaptchaSecretKey", secret)
	case "mcaptcha":
		putCaptchaKey(sets, "mcaptchaSitekey", sitekey)
		putCaptchaKey(sets, "mcaptchaSecretKey", secret)
		putCaptchaKey(sets, "mcaptchaInstanceUrl", instanceURL)
	case "recaptcha":
		putCaptchaKey(sets, "recaptchaSiteKey", sitekey)
		putCaptchaKey(sets, "recaptchaSecretKey", secret)
	case "turnstile":
		putCaptchaKey(sets, "turnstileSiteKey", sitekey)
		putCaptchaKey(sets, "turnstileSecretKey", secret)
	case "cap":
		putCaptchaKey(sets, "capSitekey", sitekey)
		putCaptchaKey(sets, "capSecretKey", secret)
		putCaptchaKey(sets, "capInstanceUrl", instanceURL)
		if difficulty.Set {
			if difficulty.Null {
				sets["capDifficulty"] = nil
			} else {
				sets["capDifficulty"] = int32(difficulty.Value.(int))
			}
		}
	}

	if err := meta.UpdateAdmin(ctx, req.Deps.Queries, sets); err != nil {
		return nil, err
	}

	return nil, nil
}

// isCaptchaProvider reports whether the port knows the provider of the captcha.
func isCaptchaProvider(provider string) bool {
	for _, name := range captchaProviders {
		if name == provider {
			return true
		}
	}
	return false
}

// putCaptchaKey writes the key of a provider into the settings, when the
// caller named it.
//
// The rules are the ones of the upstream CaptchaService: a key that the caller
// did not name stays as it is.
func putCaptchaKey(sets map[string]any, column string, value optional) {
	if !value.Set {
		return
	}
	if value.Null {
		sets[column] = nil
		return
	}
	sets[column] = value.Value
}

// newCaptchaError renders an error of the endpoints of the captcha.
func newCaptchaError(message, code, id string, status int) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: status,
	}
}
