/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api_test

import (
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
)

// The table of the parameters and the registry of the endpoints answer the same
// question from two sides.
//
// An endpoint that the registry holds and the table does not describe is read
// against nothing, so the client is refused for a parameter the endpoint never
// named, and the description of the instance hides the endpoint as well. An
// endpoint that the table describes and the registry does not hold is an entry
// nobody keeps in step.
//
// The test lives in api_test rather than in api: the registry and the endpoints
// point at each other, and a test inside the package of the registry would close
// a circle that the dependency tree does not close.
func TestTableDescribesEveryEndpoint(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)

	for _, name := range registry.Names() {
		if _, ok := api.ParamsOf(name); !ok {
			t.Errorf("the endpoint %q is served and the table of the parameters does not describe it", name)
		}
	}

	for name := range api.EndpointParams {
		if _, ok := registry.Lookup(name); !ok {
			t.Errorf("the table of the parameters describes the endpoint %q, which the instance does not serve", name)
		}
	}
}

// The reader of a request walks the parameters of an endpoint in the order of the
// table, so a name declared twice is a rule read twice: the second one checks the
// request and the first one is what a reader of the table reads. A parameter
// without a name has no rule, and one without a type cannot be turned from the
// text of the request.
func TestNoParameterIsDeclaredTwice(t *testing.T) {
	for name, params := range api.EndpointParams {
		seen := make(map[string]bool, len(params))
		for _, param := range params {
			switch {
			case param.Name == "":
				t.Errorf("the endpoint %q declares a parameter without a name", name)
			case param.Type == "":
				t.Errorf("the endpoint %q declares the parameter %q without a type", name, param.Name)
			case seen[param.Name]:
				t.Errorf("the endpoint %q declares the parameter %q twice", name, param.Name)
			}
			seen[param.Name] = true
		}
	}
}

// The client sends the answers of a captcha as nothing when the instance names no
// captcha: its types write `string | null` where the types of the upstream
// backend write `string`.
//
// A rule that refused nothing here would refuse every sign in and every sign up
// of such an instance before the handler ran. The generator reads the types of
// the client, so it writes these parameters as nullable, and this test holds the
// table to that.
func TestCaptchaAnswersMayHoldNothing(t *testing.T) {
	for _, name := range []string{"signup", "signin-flow"} {
		declared, ok := api.ParamsOf(name)
		if !ok {
			t.Fatalf("the table of the parameters does not describe the endpoint %q", name)
		}

		answers := 0
		for _, param := range declared {
			if !strings.HasSuffix(param.Name, "-response") {
				continue
			}
			answers++
			if !param.Nullable {
				t.Errorf("the endpoint %q declares the answer %q of a captcha as a parameter that may not hold nothing", name, param.Name)
			}
		}
		if answers == 0 {
			t.Errorf("the endpoint %q declares no answer of a captcha", name)
		}
	}
}

// A request that carries nothing as the answer of a captcha belongs to a client
// of an instance that names no captcha, so the instance answers it rather than
// refuses it.
//
// The request carries every other parameter that the types of the client require,
// so the captcha rule is the only one this test can hit.
func TestCaptchaAnswerOfNothingIsAccepted(t *testing.T) {
	for _, name := range []string{"signup", "signin-flow"} {
		params := api.Params{
			"username":             "someone",
			"password":             "a password",
			"hcaptcha-response":    nil,
			"g-recaptcha-response": nil,
			"turnstile-response":   nil,
			"m-captcha-response":   nil,
		}
		if err := api.ValidateParams(name, params); err != nil {
			t.Errorf("the endpoint %q refuses a request whose answers of a captcha hold nothing: %v", name, err)
		}
	}
}
