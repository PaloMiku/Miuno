/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package translate

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The addresses of the free web endpoint of Bing Translator.
//
// The token is asked from the edge of Microsoft, and the translation is asked
// from the API of Cognitive Translator with that token. It is not an API that
// Microsoft documents for public use: it asks for no key, and it promises
// nothing. An instance that needs a translation it can count on names a service
// of a language model instead.
const (
	// BingAuthAddress is the address that issues the token of the translator.
	BingAuthAddress = "https://edge.microsoft.com/translate/auth"
	// BingTranslateAddress is the address of the translator.
	BingTranslateAddress = "https://api-edge.cognitive.microsofttranslator.com/translate"
)

// bing translates with the free web endpoint of Bing Translator.
type bing struct {
	client      *http.Client
	authAddress string
	address     string

	mu    sync.Mutex
	token string
	until time.Time
}

// Translate translates the text into the language.
func (b *bing) Translate(ctx context.Context, targetLang, text string) (*Result, error) {
	token, err := b.tokenOf(ctx)
	if err != nil {
		return nil, err
	}

	payload, err := json.Marshal([]map[string]string{{"Text": text}})
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}

	query := url.Values{}
	query.Set("api-version", "3.0")
	query.Set("to", bingLanguage(targetLang))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.address+"?"+query.Encode(), strings.NewReader(string(payload)))
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("translate: ask the translator: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}
	if res.StatusCode == http.StatusUnauthorized {
		b.clearToken()
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("translate: the translator answered with %d", res.StatusCode)
	}

	return parseBingAnswer(body)
}

// tokenOf returns the token of the translator, asking for a new one when the
// held one is spent or close to spending.
func (b *bing) tokenOf(ctx context.Context) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.token != "" && time.Now().Before(b.until) {
		return b.token, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.authAddress, nil)
	if err != nil {
		return "", fmt.Errorf("translate: build the request: %w", err)
	}
	req.Header.Set("Accept", "*/*")

	res, err := b.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("translate: ask the translator: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", fmt.Errorf("translate: read the answer: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translate: the translator answered with %d", res.StatusCode)
	}

	token := strings.TrimSpace(string(body))
	if token == "" {
		return "", fmt.Errorf("translate: the translator held no token")
	}

	b.token = token
	b.until = tokenExpiry(token)
	return token, nil
}

// clearToken forgets the held token so that the next ask receives a new one.
func (b *bing) clearToken() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.token = ""
	b.until = time.Time{}
}

// tokenExpiry reads the expiry of the token, and answers ten minutes from now
// when the token does not carry one.
func tokenExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) >= 2 {
		if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			var claims struct {
				Exp int64 `json:"exp"`
			}
			if err := json.Unmarshal(raw, &claims); err == nil && claims.Exp > 0 {
				// The token is retired a minute before it is spent.
				return time.Unix(claims.Exp-60, 0)
			}
		}
	}
	return time.Now().Add(10 * time.Minute)
}

// bingLanguage maps the language code to the one that the translator reads.
//
// The translator names the Chinese of the mainland and the one of Taiwan
// separately, and it reads the language without the region of the code.
func bingLanguage(lang string) string {
	switch baseLanguage(lang) {
	case "zh":
		return "zh-Hans"
	default:
		return baseLanguage(lang)
	}
}

// parseBingAnswer reads the answer of the translator.
//
// The answer is an array that holds one entry per text that was sent, with the
// language that the translator detected and the translation of the segment.
func parseBingAnswer(body []byte) (*Result, error) {
	var answer []struct {
		DetectedLanguage struct {
			Language string `json:"language"`
		} `json:"detectedLanguage"`
		Translations []struct {
			Text string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}
	if len(answer) == 0 || len(answer[0].Translations) == 0 {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	return &Result{
		SourceLang: answer[0].DetectedLanguage.Language,
		Text:       answer[0].Translations[0].Text,
	}, nil
}
