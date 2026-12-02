/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package captcha

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestProviderIsTheFirstEnabledOne holds the provider of the settings against
// the rules of the upstream CaptchaService: the provider is the first one
// that the instance turned on, in the order the upstream knows it.
func TestProviderIsTheFirstEnabledOne(t *testing.T) {
	tests := []struct {
		name     string
		settings Settings
		want     string
	}{
		{"no provider", Settings{}, ProviderNone},
		{"hcaptcha", Settings{EnableHcaptcha: true}, ProviderHcaptcha},
		{"mcaptcha", Settings{EnableMcaptcha: true}, ProviderMcaptcha},
		{"recaptcha", Settings{EnableRecaptcha: true}, ProviderRecaptcha},
		{"turnstile", Settings{EnableTurnstile: true}, ProviderTurnstile},
		{"cap", Settings{EnableCap: true}, ProviderCap},
		{"the first one wins", Settings{EnableRecaptcha: true, EnableCap: true}, ProviderRecaptcha},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.settings.Provider(); got != test.want {
				t.Errorf("the provider of the settings is %q, want %q", got, test.want)
			}
		})
	}
}

// TestVerifyWithoutAProviderPasses holds a verify of an instance that names
// no captcha against the rule of the upstream backend: the instance asks no
// provider and answers the request whatever the answers of the client are.
func TestVerifyWithoutAProviderPasses(t *testing.T) {
	service := NewService()

	err := service.Verify(context.Background(), Settings{}, Answers{})
	if err != nil {
		t.Errorf("the verify of an instance without a provider refused the request: %v", err)
	}
}

// TestVerifyRefusesAMissingAnswer holds a verify whose client named no answer
// against the rule of the upstream backend: the provider is asked with
// nothing and the verify is refused before any request leaves.
func TestVerifyRefusesAMissingAnswer(t *testing.T) {
	settings := Settings{EnableHcaptcha: true, HcaptchaSecretKey: "secret"}

	err := NewService().Verify(context.Background(), settings, Answers{})
	failure, ok := err.(*Error)
	if !ok {
		t.Fatalf("the verify of a missing answer answered %v, want a failure of the captcha", err)
	}
	if failure.Code != CodeNoResponseProvided {
		t.Errorf("the failure of a missing answer is %q, want %q", failure.Code, CodeNoResponseProvided)
	}
}

// captchaServer answers the check of a provider with the verdict the test
// names.
func captchaServer(t *testing.T, verdict string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("the request of the provider holds no form: %v", err)
		}
		if got := r.Form.Get("secret"); got != "secret" {
			t.Errorf("the request of the provider names the secret %q, want %q", got, "secret")
		}
		if got := r.Form.Get("response"); got != "an-answer" {
			t.Errorf("the request of the provider names the answer %q, want %q", got, "an-answer")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(verdict))
	}))
	t.Cleanup(server.Close)

	return server
}

// TestVerifyAsksTheProvider holds the check of an answer against the rule of
// the upstream CaptchaService: the answer is sent to the provider as a form,
// and the verdict of the provider is the verdict of the verify.
func TestVerifyAsksTheProvider(t *testing.T) {
	tests := []struct {
		name     string
		verdict  string
		wantCode string
	}{
		{"a good answer", `{"success": true}`, ""},
		{"a refused answer", `{"success": false, "error-codes": ["bad"]}`, CodeVerificationFailed},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := captchaServer(t, test.verdict)

			service := NewService()
			service.hcaptchaAddress = server.URL

			answer := "an-answer"
			settings := Settings{EnableHcaptcha: true, HcaptchaSecretKey: "secret"}
			answers := Answers{Hcaptcha: &answer}

			err := service.Verify(context.Background(), settings, answers)
			if test.wantCode == "" {
				if err != nil {
					t.Errorf("the verify of a good answer refused it: %v", err)
				}
				return
			}

			failure, ok := err.(*Error)
			if !ok {
				t.Fatalf("the verify of a refused answer answered %v, want a failure of the captcha", err)
			}
			if failure.Code != test.wantCode {
				t.Errorf("the failure of a refused answer is %q, want %q", failure.Code, test.wantCode)
			}
		})
	}
}

// TestSaveHoldsTheParametersAgainstTheProvider holds the change of the
// settings against the rules of the upstream CaptchaService.save: the change
// names every parameter the provider needs, and the provider is asked before
// the settings are written down.
func TestSaveHoldsTheParametersAgainstTheProvider(t *testing.T) {
	secret := "secret"
	result := "an-answer"

	tests := []struct {
		name     string
		provider string
		params   SaveParams
		wantCode string
	}{
		{
			name:     "a provider the backend does not know",
			provider: "testcaptcha",
			wantCode: CodeInvalidProvider,
		},
		{
			name:     "hcaptcha without the parameters",
			provider: ProviderHcaptcha,
			wantCode: CodeInvalidParameters,
		},
		{
			name:     "hcaptcha with the parameters",
			provider: ProviderHcaptcha,
			params:   SaveParams{Secret: &secret, CaptchaResult: &result},
			wantCode: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := captchaServer(t, `{"success": true}`)

			service := NewService()
			service.hcaptchaAddress = server.URL

			err := service.Save(context.Background(), test.provider, test.params)
			if test.wantCode == "" {
				if err != nil {
					t.Errorf("the change of the settings was refused: %v", err)
				}
				return
			}

			failure, ok := err.(*Error)
			if !ok {
				t.Fatalf("the change of the settings answered %v, want a failure of the captcha", err)
			}
			if failure.Code != test.wantCode {
				t.Errorf("the failure of the change is %q, want %q", failure.Code, test.wantCode)
			}
		})
	}
}
