/*
 * SPDX-FileCopyrightText: Miuno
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
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/netguard"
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

	discoveryMu sync.Mutex
	discovery   map[string]cachedDiscovery
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg != nil {
		transport.DialContext = netguard.New(cfg.AllowedPrivateNetworks).DialContext
	}
	return &Service{
		pool:      pool,
		queries:   queries,
		cfg:       cfg,
		client:    &http.Client{Timeout: 15 * time.Second, Transport: transport},
		discovery: map[string]cachedDiscovery{},
	}
}

// redirectOf names the address a service answers the instance on.
func redirectOf(cfg *config.Config, provider string) string {
	return strings.TrimRight(cfg.URL, "/") + "/oauth/" + provider + "/callback"
}

// AuthorizeURL writes the address the browser of an account is sent to.
//
// The state is written down before the address is answered, so that an answer
// nobody asked for is refused when it arrives.
func (s *Service) AuthorizeURL(ctx context.Context, providerID string, userID *string, binding bool) (string, error) {
	p, err := s.resolveProvider(ctx, providerID)
	if err != nil {
		return "", err
	}
	authorization, _, _, err := s.endpointsOf(ctx, p)
	if err != nil {
		return "", err
	}

	state, err := newState()
	if err != nil {
		return "", err
	}
	verifier, err := newCodeVerifier()
	if err != nil {
		return "", err
	}

	if _, err := s.queries.OAuthStateDeleteExpired(ctx); err != nil {
		return "", fmt.Errorf("oauth: remove expired states: %w", err)
	}
	if err := s.queries.OAuthStateCreate(ctx, sqlc.OAuthStateCreateParams{
		ID:           state,
		Provider:     providerID,
		UserID:       userID,
		Binding:      binding,
		CodeVerifier: verifier,
	}); err != nil {
		return "", fmt.Errorf("oauth: keep the state: %w", err)
	}

	target, err := url.Parse(authorization)
	if err != nil {
		return "", fmt.Errorf("oauth: the authorization address of %q is not valid: %w", providerID, err)
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return "", fmt.Errorf("oauth: the authorization address of %q is not valid: %w", providerID, err)
	}
	query.Set("client_id", p.ClientID)
	query.Set("redirect_uri", redirectOf(s.cfg, providerID))
	query.Set("state", state)
	query.Set("code_challenge", codeChallenge(verifier))
	query.Set("code_challenge_method", codeChallengeMethod)
	if len(p.Scopes) > 0 {
		query.Set("scope", strings.Join(p.Scopes, " "))
	}
	if p.Type != config.OAuthTypeGithub {
		query.Set("response_type", "code")
	}
	target.RawQuery = query.Encode()
	return target.String(), nil
}

// TakeState reads the state of an answer and takes it away.
//
// A state is asked for once: the row of it is read and taken away by one
// answer, and every answer after the first finds nothing.
func (s *Service) TakeState(ctx context.Context, state, provider string) (userID *string, binding bool, codeVerifier string, err error) {
	row, err := s.queries.OAuthStateTake(ctx, sqlc.OAuthStateTakeParams{
		ID:       state,
		Provider: provider,
	})
	if err != nil {
		return nil, false, "", ErrNoSuchState
	}
	if row.CodeVerifier == "" {
		return nil, false, "", ErrNoSuchState
	}

	if row.UserID != nil && *row.UserID != "" {
		userID = row.UserID
	}
	return userID, row.Binding, row.CodeVerifier, nil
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
func (s *Service) Exchange(ctx context.Context, providerID, code, codeVerifier string) (Identity, error) {
	p, err := s.resolveProvider(ctx, providerID)
	if err != nil {
		return Identity{}, err
	}
	_, tokenURL, userinfoURL, err := s.endpointsOf(ctx, p)
	if err != nil {
		return Identity{}, err
	}

	token, err := s.tokenOf(ctx, p, tokenURL, redirectOf(s.cfg, providerID), code, codeVerifier)
	if err != nil {
		return Identity{}, err
	}
	return s.identityOf(ctx, p, userinfoURL, token)
}

// tokenOf trades the answer of a service for the token of it.
func (s *Service) tokenOf(ctx context.Context, p provider, endpoint, redirect, code, codeVerifier string) (string, error) {
	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirect},
	}
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}
	useBasic := p.TokenAuthMethod == config.OAuthTokenAuthClientSecretBasic
	if useBasic {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return "", fmt.Errorf("oauth: ask for the token: %w", err)
		}
		request.SetBasicAuth(url.QueryEscape(p.ClientID), url.QueryEscape(p.ClientSecret))
		return s.readToken(request)
	}
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("oauth: ask for the token: %w", err)
	}
	return s.readToken(request)
}

// readToken posts a token request and reads the token out of the answer.
func (s *Service) readToken(request *http.Request) (string, error) {
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("oauth: ask for the token: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("oauth: read the token: %w", err)
	}

	var token, refusal, description string
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var out struct {
			AccessToken      string `json:"access_token"`
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		if err := json.Unmarshal(trimmed, &out); err != nil {
			return "", fmt.Errorf("oauth: read the token: the service answered with %d", response.StatusCode)
		}
		token, refusal, description = out.AccessToken, out.Error, out.ErrorDescription
	} else {
		values, err := url.ParseQuery(string(trimmed))
		if err != nil {
			return "", fmt.Errorf("oauth: read the token: the service answered with %d", response.StatusCode)
		}
		token, refusal, description = values.Get("access_token"), values.Get("error"), values.Get("error_description")
	}

	if token == "" {
		if refusal != "" {
			if description != "" {
				return "", fmt.Errorf("oauth: the service refused the token: %s: %s", refusal, description)
			}
			return "", fmt.Errorf("oauth: the service refused the token: %s", refusal)
		}
		return "", fmt.Errorf("oauth: the service refused the token with %d", response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oauth: the service answered the token with %d", response.StatusCode)
	}
	return token, nil
}

// identityOf reads the identity of an account of a service from its userinfo
// document.
func (s *Service) identityOf(ctx context.Context, p provider, endpoint, token string) (Identity, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Identity{}, fmt.Errorf("oauth: read the identity: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return Identity{}, fmt.Errorf("oauth: read the identity: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return Identity{}, fmt.Errorf("oauth: read the identity: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("oauth: the identity of %q answered with %d", p.ID, response.StatusCode)
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var claims map[string]any
	if err := decoder.Decode(&claims); err != nil {
		return Identity{}, fmt.Errorf("oauth: read the identity of %q: %w", p.ID, err)
	}

	userID := claimString(claims, p.UserIDClaim)
	if userID == "" {
		return Identity{}, fmt.Errorf("oauth: the identity of %q holds no %q claim", p.ID, p.UserIDClaim)
	}

	username := claimString(claims, p.UsernameClaim)
	if username == "" {
		for _, name := range []string{"preferred_username", "username", "login", "name", "email"} {
			if username = claimString(claims, name); username != "" {
				break
			}
		}
	}
	if username == "" {
		username = userID
	}

	return Identity{
		ProviderUserID:   userID,
		ProviderUsername: username,
	}, nil
}

// claimString reads a string or number claim out of a userinfo document.
//
// A claim path may name a nested field with dots, such as "user.id".
func claimString(claims map[string]any, path string) string {
	if path == "" {
		return ""
	}
	var current any = claims
	for _, part := range strings.Split(path, ".") {
		fields, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, ok = fields[part]
		if !ok || current == nil {
			return ""
		}
	}
	switch value := current.(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	}
	return ""
}

// newState answers a fresh state.
func newState() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("oauth: draw a state: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// codeChallengeMethod is the only PKCE challenge method the instance sends.
const codeChallengeMethod = "S256"

// newCodeVerifier answers a fresh PKCE verifier, which is 43 characters of
// the unreserved alphabet of the RFC 7636.
func newCodeVerifier() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("oauth: draw a code verifier: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// codeChallenge answers the S256 challenge of the verifier.
func codeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
