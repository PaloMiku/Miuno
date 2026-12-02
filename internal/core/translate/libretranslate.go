/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// LibreTranslatePath is the path of the endpoint of a LibreTranslate server.
const LibreTranslatePath = "/translate"

// libreTranslate translates with a server of LibreTranslate.
type libreTranslate struct {
	client  *http.Client
	address string
	apiKey  string
}

// Translate translates the text into the language.
//
// The server is the one that the operator runs, so it may be the server of the
// instance itself: it is asked in the request of the translation rather than
// through a queue, because the answer of a translation is what the caller is
// waiting for.
func (l *libreTranslate) Translate(ctx context.Context, targetLang, text string) (*Result, error) {
	payload, err := json.Marshal(map[string]any{
		"q": text,
		// The language of the text is detected rather than named, the way the
		// upstream backend asks DeepL to detect it.
		"source": "auto",
		"target": baseLanguage(targetLang),
		"format": "text",
	})
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}

	address := strings.TrimSuffix(l.address, "/") + LibreTranslatePath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if l.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+l.apiKey)
	}

	res, err := l.client.Do(req)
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
		TranslatedText   string `json:"translatedText"`
		DetectedLanguage *struct {
			Language string `json:"language"`
		} `json:"detectedLanguage"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}
	if answer.TranslatedText == "" {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	out := &Result{Text: answer.TranslatedText}
	if answer.DetectedLanguage != nil {
		out.SourceLang = answer.DetectedLanguage.Language
	}
	return out, nil
}
