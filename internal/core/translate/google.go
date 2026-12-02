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
)

// GoogleAddress is the address of the free web endpoint of Google Translate.
//
// It is the endpoint that the page of the translation of Google asks, and it is
// not an API that Google documents: it asks for no key, and it promises
// nothing. Google may change the shape of the answer, refuse the address of an
// instance that asks too much, or stop answering it at all, without a notice
// and without a version for the change to be read against.
//
// An instance that names this provider translates the notes as long as the
// endpoint answers, and the port reads its answer defensively for that reason:
// a shape that is not the one of today is an error of the translation rather
// than a crash of the endpoint.
//
// An instance that needs a translation it can count on names DeepL, a server of
// LibreTranslate or a service of a language model instead.
const GoogleAddress = "https://translate.googleapis.com/translate_a/single"

// google translates with the free web endpoint of Google Translate.
type google struct {
	client  *http.Client
	address string
}

// Translate translates the text into the language.
func (g *google) Translate(ctx context.Context, targetLang, text string) (*Result, error) {
	query := url.Values{}
	query.Set("client", "gtx")
	// The language of the text is detected rather than named, the way the
	// upstream backend asks DeepL to detect it.
	query.Set("sl", "auto")
	query.Set("tl", baseLanguage(targetLang))
	query.Set("dt", "t")
	query.Set("q", text)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.address+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}
	req.Header.Set("Accept", "application/json, */*")

	res, err := g.client.Do(req)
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

	return parseGoogleAnswer(body)
}

// parseGoogleAnswer reads the answer of the web endpoint.
//
// The answer is an array of arrays: the first element holds the segments of the
// translation, each of them starting with the translated text, and the third
// element holds the language that the endpoint detected. The rest of the array
// holds the details of the translation that this port does not read.
func parseGoogleAnswer(body []byte) (*Result, error) {
	var answer []any
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}

	segments, ok := firstOf(answer)
	if !ok {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	out := Result{}
	for _, raw := range segments {
		segment, ok := raw.([]any)
		if !ok || len(segment) == 0 {
			continue
		}
		text, ok := segment[0].(string)
		if !ok {
			continue
		}
		out.Text += text
	}
	if out.Text == "" {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	if len(answer) > 2 {
		if lang, ok := answer[2].(string); ok {
			out.SourceLang = lang
		}
	}

	return &out, nil
}

// firstOf returns the list of the segments of an answer of the web endpoint.
func firstOf(answer []any) ([]any, bool) {
	if len(answer) == 0 {
		return nil, false
	}
	segments, ok := answer[0].([]any)
	return segments, ok && len(segments) > 0
}
