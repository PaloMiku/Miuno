/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// The addresses of the translator.
//
// The values are the ones of the upstream notes/translate endpoint.
const (
	// FreeAddress is the address of the free plan of the translator.
	FreeAddress = "https://api-free.deepl.com/v2/translate"
	// ProAddress is the address of the paid plan of the translator.
	ProAddress = "https://api.deepl.com/v2/translate"
)

// deepL translates with the service of DeepL.
type deepL struct {
	client  *http.Client
	key     string
	address string
}

// Translate translates the text into the language.
//
// The rules are the ones of the upstream notes/translate endpoint: the key of
// the translator is sent in the header of the request, and the answer names the
// language that the translator detected.
func (d *deepL) Translate(ctx context.Context, targetLang, text string) (*Result, error) {
	form := url.Values{}
	form.Set("text", text)
	form.Set("target_lang", baseLanguage(targetLang))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.address, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}
	req.Header.Set("Authorization", "DeepL-Auth-Key "+d.key)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json, */*")

	res, err := d.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("translate: ask the translator: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("translate: the translator answered with %d", res.StatusCode)
	}

	var answer struct {
		Translations []struct {
			DetectedSourceLanguage string `json:"detected_source_language"`
			Text                   string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}
	if len(answer.Translations) == 0 {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	return &Result{
		SourceLang: answer.Translations[0].DetectedSourceLanguage,
		Text:       answer.Translations[0].Text,
	}, nil
}
