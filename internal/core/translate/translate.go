/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package translate translates the notes of the instance.
//
// The port translates the notes with the free web endpoint of Google Translate,
// which it asks by default, and it also asks a server of LibreTranslate that an
// instance may name instead.
//
// The two of them answer the same way, so the endpoint of the notes does not
// know which one translated the note.
//
// Source: packages/backend/src/core/NoteService.ts (the translate endpoint of
// the notes) and packages/backend/src/server/api/endpoints/notes/translate.ts.
package translate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
)

// Timeout is the time the translator may take to answer.
const Timeout = 30 * time.Second

// maxAnswerBytes bounds the answer of a translator that is read into memory.
const maxAnswerBytes = 1 << 20

// readAnswer reads the answer of a translator and refuses one that is larger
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

// ErrUnavailable is the answer of an instance that holds no translator.
var ErrUnavailable = errors.New("translate: the instance holds no translator")

// Result is the answer of the translator.
type Result struct {
	// SourceLang is the language of the text that was sent.
	SourceLang string `json:"sourceLang"`
	// Text is the translation of the text.
	Text string `json:"text"`
}

// Provider translates a text into a language.
type Provider interface {
	// Translate translates the text into the language.
	//
	// The language is a code of the instance that answers with the languages
	// of the client, and it may carry the region of the language: "zh-CN" is
	// the Chinese of the mainland. A provider that does not know the region,
	// which is all of them, reads the language without it.
	Translate(ctx context.Context, targetLang, text string) (*Result, error)
}

// Options names the translator of the instance.
type Options struct {
	// Provider is the name of the translator, which is one of the constants
	// of the configuration.
	Provider string

	// LibreTranslateURL is the address of the server of LibreTranslate, and
	// LibreTranslateAPIKey is the key of it.
	LibreTranslateURL    string
	LibreTranslateAPIKey string

	// HTTPClient asks the service, and a nil value asks with the client of
	// this package.
	HTTPClient *http.Client
}

// Request is one ask of a translation.
type Request struct {
	// TargetLang is the language the text is translated into.
	TargetLang string
	// Text is the text to translate.
	Text string
}

// Service translates the notes of the instance with the provider it holds.
type Service struct {
	provider Provider
	// tag names the answer of the provider in the cache, so that a result that
	// one provider answered is not served for another one.
	tag string
}

// FromConfig returns the translator that the instance holds.
//
// The answer is nil, with no error, when the instance holds no translator.
func FromConfig(cfg *config.Config) (*Service, error) {
	opts := Options{
		Provider: config.TranslateGoogle,
	}

	if cfg != nil {
		opts.Provider = cfg.Translate.Provider
		opts.LibreTranslateURL = cfg.Translate.LibreTranslate.URL
		opts.LibreTranslateAPIKey = cfg.Translate.LibreTranslate.APIKey
	}

	return New(opts)
}

// New returns the translator that the options name.
//
// The answer is nil, with no error, when the options name no translator. A
// configuration that names a translator whose section is incomplete is refused
// by the validation of the configuration, so it does not reach this point.
func New(opts Options) (*Service, error) {
	provider := opts.Provider
	if provider == "" {
		provider = config.TranslateGoogle
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: Timeout}
	}

	switch provider {
	case config.TranslateGoogle:
		return &Service{
			provider: &google{client: client, address: GoogleAddress},
			tag:      provider,
		}, nil

	case config.TranslateLibreTranslate:
		return &Service{
			provider: &libreTranslate{
				client:  client,
				address: opts.LibreTranslateURL,
				apiKey:  opts.LibreTranslateAPIKey,
			},
			tag: provider,
		}, nil

	}

	return nil, fmt.Errorf("translate: the provider %q is not known", provider)
}

// Translate translates the text of a request.
func (s *Service) Translate(ctx context.Context, req Request) (*Result, error) {
	if s == nil || s.provider == nil {
		return nil, ErrUnavailable
	}

	key := cacheKey(s.tag, baseLanguage(req.TargetLang), req.Text)
	if result, ok := answers.Get(key); ok {
		return &result, nil
	}

	result, err := s.provider.Translate(ctx, req.TargetLang, req.Text)
	if err != nil {
		return nil, err
	}

	answers.Put(key, *result)
	return result, nil
}

// baseLanguage drops the region of a language code.
//
// The upstream endpoint does the same before it asks a translator, and neither
// of the two providers wants the region.
func baseLanguage(lang string) string {
	if i := strings.IndexByte(lang, '-'); i >= 0 {
		return lang[:i]
	}
	return lang
}
