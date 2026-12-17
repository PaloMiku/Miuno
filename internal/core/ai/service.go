/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package ai integrates OpenAI-compatible language model services into the
// instance.
//
// Providers are configured by the administration, and each feature is served
// by an ordered list of routes with a fallback from the first provider that
// fails to the next. The package owns the provider configuration, the route
// resolution, the quota, the cache and the calls of the providers.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/metrics"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// The features the instance serves with a language model.
const (
	FeatureTranslate = "translate"
	FeatureSummary   = "summary"
)

// RequestTimeout is the time one request to a provider may take.
// maxResponseBytes bounds the answer of a provider that is read into memory.
// maxRoutes bounds the fallback chain of one feature.
const (
	RequestTimeout      = 30 * time.Second
	maxResponseBytes    = 2 << 20
	maxRoutes           = 8
	maxProviderName     = 128
	maxProviderURL      = 1024
	maxProviderKey      = 1024
	maxModelName        = 256
	maxLimitPerHour     = 100000
	maxInputCharacters  = 100000
	chatCompletionsPath = "/chat/completions"
	modelsPath          = "/models"
)

// The defaults of the features that the administration did not change.
const (
	defaultSummaryLimitPerHour = 5
	defaultSummaryMaxInput     = 3000
	defaultTranslateMaxInput   = 6000
)

var (
	// ErrNoSuchProvider reports that a provider with the identifier is not
	// configured.
	ErrNoSuchProvider = errors.New("ai: no such provider")
	// ErrInvalidProvider reports a provider configuration the instance
	// refuses.
	ErrInvalidProvider = errors.New("ai: invalid provider")
	// ErrInvalidFeature reports a feature the instance does not serve.
	ErrInvalidFeature = errors.New("ai: invalid feature")
	// ErrInvalidSetting reports a feature setting the instance refuses.
	ErrInvalidSetting = errors.New("ai: invalid feature setting")
	// ErrInvalidRoute reports a route the instance refuses.
	ErrInvalidRoute = errors.New("ai: invalid route")
	// ErrFeatureDisabled reports that the administration turned the feature
	// off.
	ErrFeatureDisabled = errors.New("ai: the feature is disabled")
	// ErrUnavailable reports that no provider answered a feature.
	ErrUnavailable = errors.New("ai: no provider is available")
	// ErrQuotaExceeded reports that the user spent the quota of the feature
	// for the hour.
	ErrQuotaExceeded = errors.New("ai: the quota of the user is spent")
)

// Route is one entry of the fallback chain of a feature.
type Route struct {
	ProviderID string
	Model      string
}

// FeatureInfo is the administration view of a feature.
type FeatureInfo struct {
	Feature       string
	Enabled       bool
	LimitPerHour  int
	MaxInputChars int
	Routes        []Route
}

// TranslateRequest asks for the translation of one text.
type TranslateRequest struct {
	TargetLang string
	Text       string
	UserID     string
	Limiter    *ratelimit.Limiter
}

// TranslateResult is the answer of a translation.
type TranslateResult struct {
	SourceLang string
	Text       string
}

// SummaryRequest asks for the summary of one text.
type SummaryRequest struct {
	Text    string
	UserID  string
	Limiter *ratelimit.Limiter
}

// SummaryResult is the answer of a summary.
type SummaryResult struct {
	Summary string
}

// Service owns the providers, the feature routes and the calls of them.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	logger  *slog.Logger
	client  *http.Client
	cache   *cache
}

// NewService returns the AI service of the instance.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	client := &http.Client{Timeout: RequestTimeout}
	if cfg != nil {
		client.Transport = &http.Transport{
			DialContext: netguard.New(cfg.AllowedPrivateNetworks).DialContext,
		}
	}
	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		logger:  logger,
		client:  client,
		cache:   newCache(cacheEntries, cacheTTL),
	}
}

// Features lists the AI features of the instance with their settings.
func Features() []string {
	return []string{FeatureTranslate, FeatureSummary}
}

func featureDefaults(feature string) (limitPerHour, maxInputChars int, known bool) {
	switch feature {
	case FeatureTranslate:
		return config.DefaultAITranslateLimitPerHour, defaultTranslateMaxInput, true
	case FeatureSummary:
		return defaultSummaryLimitPerHour, defaultSummaryMaxInput, true
	default:
		return 0, 0, false
	}
}

// Providers lists the configured providers.
func (s *Service) Providers(ctx context.Context) ([]sqlc.AiProvider, error) {
	items, err := s.queries.AIProviderList(ctx)
	if err != nil {
		return nil, fmt.Errorf("ai: list the providers: %w", err)
	}
	return items, nil
}

// CreateProvider adds a provider.
func (s *Service) CreateProvider(ctx context.Context, name, baseURL, apiKey string) (sqlc.AiProvider, error) {
	name = strings.TrimSpace(name)
	normalized, err := normalizeBaseURL(baseURL)
	if err != nil {
		return sqlc.AiProvider{}, err
	}
	if name == "" || utf8.RuneCountInString(name) > maxProviderName || utf8.RuneCountInString(apiKey) > maxProviderKey {
		return sqlc.AiProvider{}, ErrInvalidProvider
	}

	now := time.Now()
	created, err := s.queries.AIProviderCreate(ctx, sqlc.AIProviderCreateParams{
		ID:        mid.AID(now),
		Name:      name,
		BaseUrl:   normalized,
		ApiKey:    apiKey,
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return sqlc.AiProvider{}, providerStoreError("create", err)
	}
	return created, nil
}

// UpdateProvider changes the fields the caller names; a nil field is kept.
func (s *Service) UpdateProvider(ctx context.Context, id string, name, baseURL, apiKey *string) (sqlc.AiProvider, error) {
	existing, err := s.queries.AIProviderGet(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.AiProvider{}, ErrNoSuchProvider
		}
		return sqlc.AiProvider{}, fmt.Errorf("ai: read the provider: %w", err)
	}

	if name != nil {
		value := strings.TrimSpace(*name)
		if value == "" || utf8.RuneCountInString(value) > maxProviderName {
			return sqlc.AiProvider{}, ErrInvalidProvider
		}
		existing.Name = value
	}
	if baseURL != nil {
		value, err := normalizeBaseURL(*baseURL)
		if err != nil {
			return sqlc.AiProvider{}, err
		}
		existing.BaseURL = value
	}
	if apiKey != nil {
		if utf8.RuneCountInString(*apiKey) > maxProviderKey {
			return sqlc.AiProvider{}, ErrInvalidProvider
		}
		existing.APIKey = *apiKey
	}

	now := time.Now()
	updated, err := s.queries.AIProviderUpdate(ctx, sqlc.AIProviderUpdateParams{
		ID:        existing.ID,
		Name:      existing.Name,
		BaseUrl:   existing.BaseURL,
		ApiKey:    existing.APIKey,
		UpdatedAt: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return sqlc.AiProvider{}, providerStoreError("update", err)
	}
	return updated, nil
}

// DeleteProvider removes a provider and the routes of it.
func (s *Service) DeleteProvider(ctx context.Context, id string) error {
	removed, err := s.queries.AIProviderDelete(ctx, id)
	if err != nil {
		return fmt.Errorf("ai: delete the provider: %w", err)
	}
	if removed == 0 {
		return ErrNoSuchProvider
	}
	return nil
}

// TestProvider asks the models endpoint of a provider.
func (s *Service) TestProvider(ctx context.Context, id string) error {
	provider, err := s.queries.AIProviderGet(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchProvider
		}
		return fmt.Errorf("ai: read the provider: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.BaseURL+modelsPath, nil)
	if err != nil {
		return fmt.Errorf("ai: build the test request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if provider.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+provider.APIKey)
	}

	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("ai: test the provider: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ai: the provider answered with status %d", res.StatusCode)
	}
	return nil
}

// FeatureList returns every known feature with the settings and the routes.
func (s *Service) FeatureList(ctx context.Context) ([]FeatureInfo, error) {
	settings, err := s.queries.AIFeatureSettingList(ctx)
	if err != nil {
		return nil, fmt.Errorf("ai: list the feature settings: %w", err)
	}
	routeRows, err := s.queries.AIFeatureRouteList(ctx)
	if err != nil {
		return nil, fmt.Errorf("ai: list the feature routes: %w", err)
	}

	byFeature := make(map[string]sqlc.AiFeatureSetting, len(settings))
	for _, setting := range settings {
		byFeature[setting.Feature] = setting
	}
	routesByFeature := make(map[string][]Route, len(routeRows))
	for _, row := range routeRows {
		routesByFeature[row.Feature] = append(routesByFeature[row.Feature], Route{
			ProviderID: row.ProviderID,
			Model:      row.Model,
		})
	}

	out := make([]FeatureInfo, 0, len(Features()))
	for _, feature := range Features() {
		defaultLimit, defaultChars, _ := featureDefaults(feature)
		info := FeatureInfo{
			Feature:       feature,
			Enabled:       true,
			LimitPerHour:  defaultLimit,
			MaxInputChars: defaultChars,
			Routes:        []Route{},
		}
		if setting, ok := byFeature[feature]; ok {
			info.Enabled = setting.Enabled
			info.LimitPerHour = int(setting.LimitPerHour)
			info.MaxInputChars = int(setting.MaxInputChars)
		}
		if routes, ok := routesByFeature[feature]; ok {
			info.Routes = routes
		}
		out = append(out, info)
	}
	return out, nil
}

// UpdateFeature replaces the settings and the route chain of a feature.
func (s *Service) UpdateFeature(ctx context.Context, feature string, enabled bool, limitPerHour, maxInputChars int, routes []Route) (FeatureInfo, error) {
	if _, _, known := featureDefaults(feature); !known {
		return FeatureInfo{}, ErrInvalidFeature
	}
	if limitPerHour < 0 || limitPerHour > maxLimitPerHour || maxInputChars <= 0 || maxInputChars > maxInputCharacters || len(routes) > maxRoutes {
		return FeatureInfo{}, ErrInvalidSetting
	}

	seen := make(map[string]bool, len(routes))
	cleaned := make([]Route, 0, len(routes))
	for _, route := range routes {
		model := strings.TrimSpace(route.Model)
		if route.ProviderID == "" || model == "" || utf8.RuneCountInString(model) > maxModelName {
			return FeatureInfo{}, ErrInvalidRoute
		}
		key := route.ProviderID + "\x00" + model
		if seen[key] {
			return FeatureInfo{}, ErrInvalidRoute
		}
		seen[key] = true
		if _, err := s.queries.AIProviderGet(ctx, route.ProviderID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return FeatureInfo{}, ErrInvalidRoute
			}
			return FeatureInfo{}, fmt.Errorf("ai: read the provider of a route: %w", err)
		}
		cleaned = append(cleaned, Route{ProviderID: route.ProviderID, Model: model})
	}

	now := time.Now()
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.AIFeatureRouteDelete(ctx, feature); err != nil {
			return err
		}
		for position, route := range cleaned {
			if err := q.AIFeatureRouteInsert(ctx, sqlc.AIFeatureRouteInsertParams{
				Feature:    feature,
				Position:   int32(position),
				ProviderID: route.ProviderID,
				Model:      route.Model,
			}); err != nil {
				return err
			}
		}
		_, err := q.AIFeatureSettingUpsert(ctx, sqlc.AIFeatureSettingUpsertParams{
			Feature:       feature,
			Enabled:       enabled,
			LimitPerHour:  int32(limitPerHour),
			MaxInputChars: int32(maxInputChars),
			UpdatedAt:     pgtype.Timestamptz{Time: now, Valid: true},
		})
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23505") {
			return FeatureInfo{}, ErrInvalidRoute
		}
		return FeatureInfo{}, fmt.Errorf("ai: update the feature: %w", err)
	}

	return FeatureInfo{
		Feature:       feature,
		Enabled:       enabled,
		LimitPerHour:  limitPerHour,
		MaxInputChars: maxInputChars,
		Routes:        cleaned,
	}, nil
}

// TranslateConfigured reports whether the administration configured the
// translation feature in the database.
//
// An instance that names no row keeps the translator of its configuration
// file, which is the way the instance translated before the feature existed.
func (s *Service) TranslateConfigured(ctx context.Context) (bool, error) {
	r, err := s.resolve(ctx, FeatureTranslate)
	if err != nil {
		return false, err
	}
	return r.configured, nil
}

type resolvedRoute struct {
	provider sqlc.AIFeatureRouteProvidersRow
	model    string
}

type resolvedFeature struct {
	configured    bool
	enabled       bool
	limitPerHour  int
	maxInputChars int
	routes        []resolvedRoute
}

func (s *Service) resolve(ctx context.Context, feature string) (*resolvedFeature, error) {
	defaultLimit, defaultChars, known := featureDefaults(feature)
	if !known {
		return nil, ErrInvalidFeature
	}

	out := &resolvedFeature{
		enabled:       true,
		limitPerHour:  defaultLimit,
		maxInputChars: defaultChars,
	}

	setting, err := s.queries.AIFeatureSettingGet(ctx, feature)
	switch {
	case err == nil:
		out.configured = true
		out.enabled = setting.Enabled
		out.limitPerHour = int(setting.LimitPerHour)
		out.maxInputChars = int(setting.MaxInputChars)
	case errors.Is(err, pgx.ErrNoRows):
	default:
		return nil, fmt.Errorf("ai: read the feature setting: %w", err)
	}

	rows, err := s.queries.AIFeatureRouteProviders(ctx, feature)
	if err != nil {
		return nil, fmt.Errorf("ai: read the feature routes: %w", err)
	}
	if len(rows) > 0 {
		out.configured = true
		out.routes = make([]resolvedRoute, 0, len(rows))
		for _, row := range rows {
			out.routes = append(out.routes, resolvedRoute{provider: row, model: row.Model})
		}
	}
	return out, nil
}

func (r *resolvedFeature) available() error {
	if !r.enabled {
		return ErrFeatureDisabled
	}
	if len(r.routes) == 0 {
		return ErrUnavailable
	}
	return nil
}

func routeTag(routes []resolvedRoute) string {
	parts := make([]string, 0, len(routes))
	for _, route := range routes {
		parts = append(parts, route.provider.ProviderID+":"+route.model)
	}
	return strings.Join(parts, ",")
}

// Translate translates a text with the configured translation routes.
func (s *Service) Translate(ctx context.Context, req TranslateRequest) (*TranslateResult, error) {
	r, err := s.resolve(ctx, FeatureTranslate)
	if err != nil {
		metrics.AIRecord(FeatureTranslate, false)
		return nil, err
	}
	if err := r.available(); err != nil {
		metrics.AIRecord(FeatureTranslate, false)
		return nil, err
	}

	targetLang := baseLanguage(req.TargetLang)
	text := truncateRunes(req.Text, r.maxInputChars)
	key := cacheKey(FeatureTranslate, routeTag(r.routes), targetLang, text)
	if cached, ok := s.cache.Get(key); ok {
		if result, ok := cached.(TranslateResult); ok {
			metrics.AIRecord(FeatureTranslate, true)
			return &result, nil
		}
	}

	if !ratelimit.AllowAIFeature(req.Limiter, FeatureTranslate, req.UserID, r.limitPerHour) {
		metrics.AIRecord(FeatureTranslate, false)
		return nil, ErrQuotaExceeded
	}

	content, err := s.complete(ctx, FeatureTranslate, r.routes, translateSystemPrompt(targetLang), text)
	if err != nil {
		metrics.AIRecord(FeatureTranslate, false)
		return nil, err
	}
	result := parseTranslateAnswer(content)
	metrics.AIRecord(FeatureTranslate, true)
	s.cache.Put(key, result)
	return &result, nil
}

// Summarize summarizes a text with the configured summary routes.
func (s *Service) Summarize(ctx context.Context, req SummaryRequest) (*SummaryResult, error) {
	r, err := s.resolve(ctx, FeatureSummary)
	if err != nil {
		metrics.AIRecord(FeatureSummary, false)
		return nil, err
	}
	if err := r.available(); err != nil {
		metrics.AIRecord(FeatureSummary, false)
		return nil, err
	}

	text := truncateRunes(req.Text, r.maxInputChars)
	key := cacheKey(FeatureSummary, routeTag(r.routes), "default", text)
	if cached, ok := s.cache.Get(key); ok {
		if result, ok := cached.(SummaryResult); ok {
			metrics.AIRecord(FeatureSummary, true)
			return &result, nil
		}
	}

	if !ratelimit.AllowAIFeature(req.Limiter, FeatureSummary, req.UserID, r.limitPerHour) {
		metrics.AIRecord(FeatureSummary, false)
		return nil, ErrQuotaExceeded
	}

	content, err := s.complete(ctx, FeatureSummary, r.routes, summarySystemPrompt, text)
	if err != nil {
		metrics.AIRecord(FeatureSummary, false)
		return nil, err
	}
	result := parseSummaryAnswer(content)
	metrics.AIRecord(FeatureSummary, true)
	s.cache.Put(key, result)
	return &result, nil
}

func (s *Service) complete(ctx context.Context, feature string, routes []resolvedRoute, system, text string) (string, error) {
	var lastErr error
	for _, route := range routes {
		if ctx.Err() != nil {
			return "", fmt.Errorf("ai: ask the provider: %w", ctx.Err())
		}
		content, err := s.chat(ctx, route, system, text)
		if err == nil {
			return content, nil
		}
		lastErr = err
		s.logger.Warn("ai provider failed", "feature", feature, "providerId", route.provider.ProviderID, "error", err)
		if !retryable(err) {
			break
		}
	}
	if lastErr == nil {
		lastErr = ErrUnavailable
	}
	return "", fmt.Errorf("%w: %v", ErrUnavailable, lastErr)
}

type providerError struct {
	status int
}

func (e *providerError) Error() string {
	return fmt.Sprintf("ai: the provider answered with status %d", e.status)
}

func retryable(err error) bool {
	var pe *providerError
	if errors.As(err, &pe) {
		return pe.status == http.StatusTooManyRequests || pe.status >= http.StatusInternalServerError
	}
	return !errors.Is(err, context.Canceled)
}

func (s *Service) chat(ctx context.Context, route resolvedRoute, system, text string) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"model": route.model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": text},
		},
		"temperature": 0,
	})
	if err != nil {
		return "", fmt.Errorf("ai: build the request: %w", err)
	}

	address := route.provider.BaseURL + chatCompletionsPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("ai: build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if route.provider.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+route.provider.APIKey)
	}

	res, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ai: ask the provider: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return "", &providerError{status: res.StatusCode}
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("ai: read the answer: %w", err)
	}

	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return "", fmt.Errorf("ai: read the answer: %w", err)
	}
	if len(answer.Choices) == 0 {
		return "", errors.New("ai: the provider answered with no message")
	}
	return answer.Choices[0].Message.Content, nil
}

func translateSystemPrompt(lang string) string {
	return `You translate text and nothing else. ` +
		`Translate the text of the user into the language with the ISO 639-1 code ` + fmt.Sprintf("%q", lang) + `. ` +
		`Answer with a JSON object and nothing else, in this shape: ` +
		`{"sourceLang":"<the ISO 639-1 code of the language of the text>","text":"<the translation>"}. ` +
		`Keep the line breaks, the emoji and the @ and # of the text. ` +
		`Do not explain, do not add a note, and do not wrap the answer in a code block.`
}

const summarySystemPrompt = `You summarize a note and nothing else. ` +
	`Summarize the text of the user concisely in the language of the text. ` +
	`Keep the key facts, the names, and the @ and # of the text. ` +
	`Answer with a JSON object and nothing else, in this shape: {"summary":"<the summary>"}. ` +
	`Do not explain, do not add a note, and do not wrap the answer in a code block.`

func parseTranslateAnswer(content string) TranslateResult {
	text := unwrapCodeBlock(content)
	var answer struct {
		SourceLang string `json:"sourceLang"`
		Text       string `json:"text"`
	}
	if err := json.Unmarshal([]byte(text), &answer); err == nil && answer.Text != "" {
		return TranslateResult{SourceLang: answer.SourceLang, Text: answer.Text}
	}
	return TranslateResult{Text: text}
}

func parseSummaryAnswer(content string) SummaryResult {
	text := unwrapCodeBlock(content)
	var answer struct {
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(text), &answer); err == nil && answer.Summary != "" {
		return SummaryResult{Summary: answer.Summary}
	}
	return SummaryResult{Summary: text}
}

func unwrapCodeBlock(content string) string {
	text := strings.TrimSpace(content)
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```"))
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```"), "```"))
	return text
}

func baseLanguage(lang string) string {
	lang = strings.TrimSpace(lang)
	if i := strings.IndexByte(lang, '-'); i >= 0 {
		return lang[:i]
	}
	return lang
}

func truncateRunes(text string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	return string(runes[:max])
}

func normalizeBaseURL(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" || len(text) > maxProviderURL {
		return "", ErrInvalidProvider
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", ErrInvalidProvider
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", ErrInvalidProvider
	}
	return strings.TrimRight(text, "/"), nil
}

func providerStoreError(action string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrInvalidProvider
	}
	return fmt.Errorf("ai: %s the provider: %w", action, err)
}
