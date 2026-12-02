/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package oauth signs an account in with a service beside the instance.
//
// The sign in of a service is a question of the instance rather than of the
// account: the instance holds the pair of the key and the secret of the
// service, the account holds only the mark of the service that names it. A
// mark is made by the answer of the service the first time an account arrives
// through it, and it is read by every sign in that follows.
package oauth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The providers the instance signs an account in with.
const (
	ProviderGithub = "github"
	ProviderGoogle = "google"
)

// ErrNoSuchProvider names a provider the instance does not sign in with.
var ErrNoSuchProvider = errors.New("oauth: the instance does not sign in with the provider")

// ErrNoSuchState names an answer nobody asked for.
var ErrNoSuchState = errors.New("oauth: the state of the answer is not one the instance asked for")

// ErrNotConfigured names a service the instance holds no key and no secret of.
var ErrNotConfigured = errors.New("oauth: the service is not configured on the instance")

// ErrNoSuchBinding names an account that holds no mark of a service.
var ErrNoSuchBinding = errors.New("oauth: the account holds no mark of the service")

// Binding is the mark of a service an account holds.
type Binding struct {
	ID               string `json:"id"`
	Provider         string `json:"provider"`
	ProviderUserID   string `json:"providerUserId"`
	ProviderUsername string `json:"providerUsername"`
	CreatedAt        string `json:"createdAt"`
}

// Identity is the account of a service that answered a sign in.
type Identity struct {
	ProviderUserID   string
	ProviderUsername string
}

// Service signs an account in with a service.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	client  *http.Client
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		client:  &http.Client{Timeout: 15 * time.Second},
	}
}

// Settings are the key and the secret of a service.
type Settings struct {
	ClientID     string
	ClientSecret string
}

// settingsOf reads the key and the secret of a service.
func (s *Service) settingsOf(ctx context.Context, provider string) (Settings, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return Settings{}, err
	}

	switch provider {
	case ProviderGithub:
		if instance.GithubClientID == nil || *instance.GithubClientID == "" ||
			instance.GithubClientSecret == nil || *instance.GithubClientSecret == "" {
			return Settings{}, ErrNotConfigured
		}
		return Settings{ClientID: *instance.GithubClientID, ClientSecret: *instance.GithubClientSecret}, nil
	case ProviderGoogle:
		if instance.GoogleClientID == nil || *instance.GoogleClientID == "" ||
			instance.GoogleClientSecret == nil || *instance.GoogleClientSecret == "" {
			return Settings{}, ErrNotConfigured
		}
		return Settings{ClientID: *instance.GoogleClientID, ClientSecret: *instance.GoogleClientSecret}, nil
	}

	return Settings{}, ErrNoSuchProvider
}

// redirectOf names the address a service answers the instance on.
func redirectOf(cfg *config.Config, provider string) string {
	return strings.TrimRight(cfg.URL, "/") + "/oauth/" + provider + "/callback"
}

// AuthorizeURL writes the address the browser of an account is sent to.
//
// The state is written down before the address is answered, so that an answer
// nobody asked for is refused when it arrives.
func (s *Service) AuthorizeURL(ctx context.Context, provider string, userID *string, binding bool) (string, error) {
	settings, err := s.settingsOf(ctx, provider)
	if err != nil {
		return "", err
	}

	state, err := newState()
	if err != nil {
		return "", err
	}

	if err := s.queries.OAuthStateCreate(ctx, sqlc.OAuthStateCreateParams{
		ID:       state,
		Provider: provider,
		UserID:   userID,
		Binding:  binding,
	}); err != nil {
		return "", fmt.Errorf("oauth: keep the state: %w", err)
	}

	redirect := redirectOf(s.cfg, provider)

	switch provider {
	case ProviderGithub:
		return "https://github.com/login/oauth/authorize?" + url.Values{
			"client_id":    {settings.ClientID},
			"redirect_uri": {redirect},
			"state":        {state},
			"scope":        {"read:user"},
		}.Encode(), nil
	case ProviderGoogle:
		return "https://accounts.google.com/o/oauth2/v2/auth?" + url.Values{
			"client_id":     {settings.ClientID},
			"redirect_uri":  {redirect},
			"response_type": {"code"},
			"scope":         {"openid email profile"},
			"state":         {state},
		}.Encode(), nil
	}

	return "", ErrNoSuchProvider
}

// TakeState reads the state of an answer and takes it away.
//
// A state is asked for once: the row of it is read and taken away by one
// answer, and every answer after the first finds nothing.
func (s *Service) TakeState(ctx context.Context, state, provider string) (userID *string, binding bool, err error) {
	row, err := s.queries.OAuthStateTake(ctx, sqlc.OAuthStateTakeParams{
		ID:       state,
		Provider: provider,
	})
	if err != nil {
		return nil, false, ErrNoSuchState
	}

	if row.UserID != nil && *row.UserID != "" {
		userID = row.UserID
	}
	return userID, row.Binding, nil
}

// Bind writes the mark of a service into the profile of an account.
//
// An account holds one mark of a service: the account that arrives through a
// service it is bound to already keeps the mark it holds, and the mark of a
// service that another account holds is refused.
func (s *Service) Bind(ctx context.Context, userID, provider string, identity Identity) (created bool, err error) {
	created = false

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		existing, err := q.OAuthUserOfForUpdate(ctx, sqlc.OAuthUserOfForUpdateParams{
			Provider:       provider,
			ProviderUserID: identity.ProviderUserID,
		})
		if err == nil {
			if existing != userID {
				return errors.New("oauth: the account of the service is bound to another account of the instance")
			}
			return nil
		}

		// The account holds the mark already; nothing to write.
		_, err = q.OAuthUserIDForUpdate(ctx, sqlc.OAuthUserIDForUpdateParams{
			UserID:   userID,
			Provider: provider,
		})
		if err == nil {
			return nil
		}

		err = q.OAuthUserCreate(ctx, sqlc.OAuthUserCreateParams{
			ID:               mid.AID(time.Now()),
			UserID:           userID,
			Provider:         provider,
			ProviderUserID:   identity.ProviderUserID,
			ProviderUsername: &identity.ProviderUsername,
		})
		if err != nil {
			return fmt.Errorf("oauth: write the mark: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return false, err
	}

	return created, nil
}

// Unbind takes the mark of a service away from an account.
func (s *Service) Unbind(ctx context.Context, userID, provider string) error {
	rows, err := s.queries.OAuthUserDelete(ctx, sqlc.OAuthUserDeleteParams{
		UserID:   userID,
		Provider: provider,
	})
	if err != nil {
		return fmt.Errorf("oauth: take the mark away: %w", err)
	}
	if rows == 0 {
		return ErrNoSuchBinding
	}
	return nil
}

// UserIDOf answers the account a mark of a service names.
func (s *Service) UserIDOf(ctx context.Context, provider string, identity Identity) (string, error) {
	userID, err := s.queries.OAuthUserOf(ctx, sqlc.OAuthUserOfParams{
		Provider:       provider,
		ProviderUserID: identity.ProviderUserID,
	})
	if err != nil {
		return "", ErrNoSuchBinding
	}
	return userID, nil
}

// BindingsOf answers the marks an account holds.
func (s *Service) BindingsOf(ctx context.Context, userID string) ([]Binding, error) {
	rows, err := s.queries.OAuthUserBindings(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("oauth: read the marks: %w", err)
	}

	out := make([]Binding, 0, len(rows))
	for _, row := range rows {
		out = append(out, Binding{
			ID:               row.ID,
			Provider:         row.Provider,
			ProviderUserID:   row.ProviderUserID,
			ProviderUsername: row.ProviderUsername,
			CreatedAt:        sqlc.Moment(row.CreatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		})
	}

	return out, nil
}

// Exchange trades the answer of a service for the identity of an account of it.
func (s *Service) Exchange(ctx context.Context, provider, code string) (Identity, error) {
	settings, err := s.settingsOf(ctx, provider)
	if err != nil {
		return Identity{}, err
	}

	redirect := redirectOf(s.cfg, provider)

	var token string
	switch provider {
	case ProviderGithub:
		token, err = s.tokenOf(ctx,
			"https://github.com/login/oauth/access_token",
			url.Values{
				"client_id":     {settings.ClientID},
				"client_secret": {settings.ClientSecret},
				"code":          {code},
				"redirect_uri":  {redirect},
			}, true)
		if err != nil {
			return Identity{}, err
		}
		return s.githubIdentity(ctx, token)
	case ProviderGoogle:
		token, err = s.tokenOf(ctx,
			"https://oauth2.googleapis.com/token",
			url.Values{
				"code":          {code},
				"client_id":     {settings.ClientID},
				"client_secret": {settings.ClientSecret},
				"redirect_uri":  {redirect},
				"grant_type":    {"authorization_code"},
			}, false)
		if err != nil {
			return Identity{}, err
		}
		return s.googleIdentity(ctx, token)
	}

	return Identity{}, ErrNoSuchProvider
}

// tokenOf trades the answer of a service for the token of it.
func (s *Service) tokenOf(ctx context.Context, endpoint string, form url.Values, acceptJSON bool) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("oauth: ask for the token: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if acceptJSON {
		request.Header.Set("Accept", "application/json")
	}

	response, err := s.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("oauth: ask for the token: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("oauth: read the token: %w", err)
	}

	var out struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("oauth: read the token: the service answered with %d", response.StatusCode)
	}
	if out.AccessToken == "" {
		if out.Error != "" {
			return "", fmt.Errorf("oauth: the service refused the token: %s", out.Error)
		}
		return "", fmt.Errorf("oauth: the service refused the token with %d", response.StatusCode)
	}

	return out.AccessToken, nil
}

// githubIdentity reads the identity of an account from GitHub.
func (s *Service) githubIdentity(ctx context.Context, token string) (Identity, error) {
	body, err := s.getJSON(ctx, "https://api.github.com/user", token)
	if err != nil {
		return Identity{}, err
	}

	var out struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.ID == 0 {
		return Identity{}, fmt.Errorf("oauth: read the identity of GitHub: %w", err)
	}

	return Identity{
		ProviderUserID:   fmt.Sprintf("%d", out.ID),
		ProviderUsername: out.Login,
	}, nil
}

// googleIdentity reads the identity of an account from Google.
func (s *Service) googleIdentity(ctx context.Context, token string) (Identity, error) {
	body, err := s.getJSON(ctx, "https://openidconnect.googleapis.com/v1/userinfo", token)
	if err != nil {
		return Identity{}, err
	}

	var out struct {
		Sub   string `json:"sub"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Sub == "" {
		return Identity{}, fmt.Errorf("oauth: read the identity of Google: %w", err)
	}

	name := out.Name
	if name == "" {
		name = out.Email
	}

	return Identity{
		ProviderUserID:   out.Sub,
		ProviderUsername: name,
	}, nil
}

// getJSON reads a document of a service with the token of the instance.
func (s *Service) getJSON(ctx context.Context, endpoint, token string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("oauth: read the identity: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("oauth: read the identity: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("oauth: read the identity: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oauth: the service answered with %d", response.StatusCode)
	}

	return body, nil
}

// newState answers a fresh state.
func newState() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("oauth: draw a state: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
