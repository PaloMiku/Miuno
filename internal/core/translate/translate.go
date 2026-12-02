/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package translate translates the notes of the instance.
//
// The upstream backend translates the notes with the service of DeepL. This
// port asks the same service when the instance names it, and it also asks the
// three services that an instance may name instead: the free web endpoint of
// Google Translate, a server of LibreTranslate, and a service of a language
// model that speaks the API of OpenAI.
//
// The four of them answer the same way, so the endpoint of the notes does not
// know which one translated the note.
//
// Source: packages/backend/src/core/NoteService.ts (the translate endpoint of
// the notes) and packages/backend/src/server/api/endpoints/notes/translate.ts.
package translate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
)

// Timeout is the time the translator may take to answer.
const Timeout = 30 * time.Second

// ErrUnavailable is the answer of an instance that holds no translator.
var ErrUnavailable = errors.New("translate: the instance holds no translator")

// ErrQuotaExceeded is the answer of a translation that the quota of the user
// does not hold.
var ErrQuotaExceeded = errors.New("translate: the quota of the user is spent")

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

	// DeepLKey is the key of DeepL, which the table of the settings of the
	// instance holds rather than the configuration file.
	DeepLKey string
	// DeepLPro tells whether the key belongs to the paid plan.
	DeepLPro bool

	// LibreTranslateURL is the address of the server of LibreTranslate, and
	// LibreTranslateAPIKey is the key of it.
	LibreTranslateURL    string
	LibreTranslateAPIKey string

	// AIBaseURL, AIModel and AIAPIKey name the service of the language model.
	AIBaseURL string
	AIModel   string
	AIAPIKey  string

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

	// UserID names the user who asks. It names the quota of the ask, and the
	// quota is only spent by a provider that is paid by the token.
	UserID string
	// Limiter counts the quota of the user, and a nil limiter counts nothing.
	Limiter *ratelimit.Limiter
	// MaxPerHour is the number of translations the user may ask for in an
	// hour.
	MaxPerHour int
}

// Service translates the notes of the instance with the provider it holds.
type Service struct {
	provider Provider
	// isAI tells whether the provider is a service of a language model, which
	// is the one whose quota the instance guards.
	isAI bool
	// tag names the answer of the provider in the cache, so that a result that
	// one provider answered is not served for another one.
	tag string
}

// FromConfig returns the translator that the instance holds.
//
// The answer is nil, with no error, when the instance holds no translator: an
// instance that names DeepL and holds no key of it answers the endpoint of the
// translation as unavailable rather than refusing to start, which is what the
// upstream backend does.
func FromConfig(cfg *config.Config, deepLKey string, deepLPro bool) (*Service, error) {
	opts := Options{
		Provider: config.TranslateDeepL,
		DeepLKey: deepLKey,
		DeepLPro: deepLPro,
	}

	if cfg != nil {
		opts.Provider = cfg.Translate.Provider
		opts.LibreTranslateURL = cfg.Translate.LibreTranslate.URL
		opts.LibreTranslateAPIKey = cfg.Translate.LibreTranslate.APIKey
		opts.AIBaseURL = cfg.Translate.AI.BaseURL
		opts.AIModel = cfg.Translate.AI.Model
		opts.AIAPIKey = cfg.Translate.AI.APIKey
	}

	return New(opts)
}

// New returns the translator that the options name.
//
// The answer is nil, with no error, when the options name a translator that
// the instance cannot ask: DeepL without a key. A configuration that names a
// translator whose section is incomplete is refused by the validation of the
// configuration, so it does not reach this point.
func New(opts Options) (*Service, error) {
	provider := opts.Provider
	if provider == "" {
		provider = config.TranslateDeepL
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: Timeout}
	}

	switch provider {
	case config.TranslateDeepL:
		if opts.DeepLKey == "" {
			return nil, nil
		}
		address := FreeAddress
		if opts.DeepLPro {
			address = ProAddress
		}
		return &Service{
			provider: &deepL{client: client, key: opts.DeepLKey, address: address},
			tag:      provider,
		}, nil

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

	case config.TranslateAI:
		return &Service{
			provider: &ai{
				client:  client,
				baseURL: opts.AIBaseURL,
				model:   opts.AIModel,
				apiKey:  opts.AIAPIKey,
			},
			isAI: true,
			tag:  provider + "|" + opts.AIBaseURL + "|" + opts.AIModel,
		}, nil
	}

	return nil, fmt.Errorf("translate: the provider %q is not known", provider)
}

// IsAI reports whether the translator is a service of a language model.
//
// The answer decides whether the role of the caller has to allow the
// translation, and whether the ask spends the quota of the user.
func (s *Service) IsAI() bool { return s != nil && s.isAI }

// Translate translates the text of a request.
//
// The answer of the cache is served before the quota is asked, so that a text
// that was translated once costs the user nothing the second time: the quota
// guards the service that is paid by the token, and a translation that the
// service is not asked for costs nothing.
func (s *Service) Translate(ctx context.Context, req Request) (*Result, error) {
	if s == nil || s.provider == nil {
		return nil, ErrUnavailable
	}

	key := cacheKey(s.tag, baseLanguage(req.TargetLang), req.Text)
	if result, ok := answers.Get(key); ok {
		return &result, nil
	}

	if s.isAI && !ratelimit.AllowAITranslate(req.Limiter, req.UserID, req.MaxPerHour) {
		return nil, ErrQuotaExceeded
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
// The upstream endpoint does the same before it asks DeepL, and none of the
// four providers wants the region.
func baseLanguage(lang string) string {
	if i := strings.IndexByte(lang, '-'); i >= 0 {
		return lang[:i]
	}
	return lang
}
