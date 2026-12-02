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

// AIChatPath is the path of the endpoint of a service that speaks the API of
// OpenAI.
const AIChatPath = "/chat/completions"

// aiTranslates is the instruction of the service of the language model.
//
// The answer is asked as a JSON object rather than as a text, because the
// endpoint of the notes answers with the language of the text as well as with
// the translation, and a model that is asked for the two in one answer gives
// them both. The shape is asked in the instruction rather than with the
// `response_format` of the API, because that field is not in every service that
// speaks the rest of the API, and a request that names a field the service does
// not know is refused.
const aiSystemPrompt = `You translate text and nothing else. ` +
	`Translate the text of the user into the language with the ISO 639-1 code %q. ` +
	`Answer with a JSON object and nothing else, in this shape: ` +
	`{"sourceLang":"<the ISO 639-1 code of the language of the text>","text":"<the translation>"}. ` +
	`Keep the line breaks, the emoji and the @ and # of the text. ` +
	`Do not explain, do not add a note, and do not wrap the answer in a code block.`

// ai translates with a service of a language model.
type ai struct {
	client  *http.Client
	baseURL string
	model   string
	apiKey  string
}

// Translate translates the text into the language.
func (a *ai) Translate(ctx context.Context, targetLang, text string) (*Result, error) {
	lang := baseLanguage(targetLang)

	payload, err := json.Marshal(map[string]any{
		"model": a.model,
		"messages": []map[string]string{
			{"role": "system", "content": fmt.Sprintf(aiSystemPrompt, lang)},
			{"role": "user", "content": text},
		},
		// A translation is not a text that the service should vary.
		"temperature": 0,
	})
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}

	address := strings.TrimSuffix(a.baseURL, "/") + AIChatPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("translate: build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)

	res, err := a.client.Do(req)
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
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("translate: read the answer: %w", err)
	}
	if len(answer.Choices) == 0 {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	return parseAIAnswer(answer.Choices[0].Message.Content)
}

// parseAIAnswer reads the answer of the model.
//
// The model is asked for a JSON object, and a model may answer with the object
// wrapped in the code block of a markdown document or with the translation
// alone. The translation alone is a usable answer and the endpoint of the notes
// translates the note, so the text is taken as it is rather than refused: the
// language of the text is the only field that is lost.
func parseAIAnswer(content string) (*Result, error) {
	text := unwrapCodeBlock(content)
	if text == "" {
		return nil, fmt.Errorf("translate: the translator held no translation")
	}

	var answer struct {
		SourceLang string `json:"sourceLang"`
		Text       string `json:"text"`
	}
	if err := json.Unmarshal([]byte(text), &answer); err == nil && answer.Text != "" {
		return &Result{SourceLang: answer.SourceLang, Text: answer.Text}, nil
	}

	return &Result{Text: text}, nil
}

// unwrapCodeBlock takes the code block of a markdown document off an answer.
func unwrapCodeBlock(content string) string {
	text := strings.TrimSpace(content)
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```"))
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```"), "```"))
	return text
}
