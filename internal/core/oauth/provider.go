/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
)

// ProviderInfo is the public description of a service.
type ProviderInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// provider is one resolved external service.
type provider struct {
	ID               string
	Type             string
	Name             string
	ClientID         string
	ClientSecret     string
	Scopes           []string
	Issuer           string
	DiscoveryURL     string
	AuthorizationURL string
	TokenURL         string
	UserinfoURL      string
	UserIDClaim      string
	UsernameClaim    string
	TokenAuthMethod  string
}

// discoveryDocument holds the endpoints an OIDC issuer publishes.
type discoveryDocument struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

// cachedDiscovery holds a discovery document until it expires.
type cachedDiscovery struct {
	document discoveryDocument
	expires  time.Time
}

// providerTemplate answers the defaults of a type of service.
func providerTemplate(providerType string) provider {
	switch providerType {
	case config.OAuthTypeGithub:
		return provider{
			Type:             config.OAuthTypeGithub,
			Name:             "GitHub",
			Scopes:           []string{"read:user"},
			AuthorizationURL: "https://github.com/login/oauth/authorize",
			TokenURL:         "https://github.com/login/oauth/access_token",
			UserinfoURL:      "https://api.github.com/user",
			UserIDClaim:      "id",
			UsernameClaim:    "login",
			TokenAuthMethod:  config.OAuthTokenAuthClientSecretPost,
		}
	case config.OAuthTypeGoogle:
		return provider{
			Type:             config.OAuthTypeGoogle,
			Name:             "Google",
			Scopes:           []string{"openid", "email", "profile"},
			AuthorizationURL: "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:         "https://oauth2.googleapis.com/token",
			UserinfoURL:      "https://openidconnect.googleapis.com/v1/userinfo",
			UserIDClaim:      "sub",
			UsernameClaim:    "name",
			TokenAuthMethod:  config.OAuthTokenAuthClientSecretPost,
		}
	case config.OAuthTypeOIDC:
		return provider{
			Type:            config.OAuthTypeOIDC,
			Scopes:          []string{"openid", "profile", "email"},
			UserIDClaim:     "sub",
			UsernameClaim:   "preferred_username",
			TokenAuthMethod: config.OAuthTokenAuthClientSecretPost,
		}
	case config.OAuthTypeOAuth2:
		return provider{
			Type:            config.OAuthTypeOAuth2,
			UserIDClaim:     "id",
			UsernameClaim:   "name",
			TokenAuthMethod: config.OAuthTokenAuthClientSecretPost,
		}
	}
	return provider{}
}

// configuredProvider finds the entry of a provider in the configuration.
func (s *Service) configuredProvider(id string) (config.OAuthProviderConfig, bool) {
	if s.cfg == nil {
		return config.OAuthProviderConfig{}, false
	}
	for _, entry := range s.cfg.OAuth.Providers {
		if entry.ID == id {
			return entry, true
		}
	}
	return config.OAuthProviderConfig{}, false
}

// resolveProvider builds the service of a provider from the configuration and
// the built-in templates.
//
// GitHub and Google keep the credentials the administration saved in the meta
// table as a fallback, so an existing instance keeps working without a change
// to its configuration file.
func (s *Service) resolveProvider(ctx context.Context, id string) (provider, error) {
	entry, configured := s.configuredProvider(id)
	if !configured && id != config.OAuthTypeGithub && id != config.OAuthTypeGoogle {
		return provider{}, ErrNoSuchProvider
	}

	providerType := id
	if configured && entry.Type != "" {
		providerType = entry.Type
	}
	p := providerTemplate(providerType)
	p.ID = id
	if configured {
		if entry.Type != "" {
			p.Type = entry.Type
		}
		if entry.Name != "" {
			p.Name = entry.Name
		}
		p.ClientID = entry.ClientID
		p.ClientSecret = entry.ClientSecret
		if len(entry.Scopes) > 0 {
			p.Scopes = append([]string(nil), entry.Scopes...)
		}
		if entry.Issuer != "" {
			p.Issuer = entry.Issuer
		}
		if entry.DiscoveryURL != "" {
			p.DiscoveryURL = entry.DiscoveryURL
		}
		if entry.AuthorizationURL != "" {
			p.AuthorizationURL = entry.AuthorizationURL
		}
		if entry.TokenURL != "" {
			p.TokenURL = entry.TokenURL
		}
		if entry.UserinfoURL != "" {
			p.UserinfoURL = entry.UserinfoURL
		}
		if entry.UserIDClaim != "" {
			p.UserIDClaim = entry.UserIDClaim
		}
		if entry.UsernameClaim != "" {
			p.UsernameClaim = entry.UsernameClaim
		}
		if entry.TokenAuthMethod != "" {
			p.TokenAuthMethod = entry.TokenAuthMethod
		}
	}
	if p.Name == "" {
		p.Name = id
	}
	if p.TokenAuthMethod == "" {
		p.TokenAuthMethod = config.OAuthTokenAuthClientSecretPost
	}

	if p.Type == config.OAuthTypeGithub || p.Type == config.OAuthTypeGoogle {
		if p.ClientID == "" || p.ClientSecret == "" {
			instance, err := meta.Load(ctx, s.pool)
			if err != nil {
				return provider{}, err
			}
			var clientID, clientSecret *string
			if p.Type == config.OAuthTypeGithub {
				clientID, clientSecret = instance.GithubClientID, instance.GithubClientSecret
			} else {
				clientID, clientSecret = instance.GoogleClientID, instance.GoogleClientSecret
			}
			if clientID == nil || *clientID == "" || clientSecret == nil || *clientSecret == "" {
				return provider{}, ErrNotConfigured
			}
			p.ClientID, p.ClientSecret = *clientID, *clientSecret
		}
	}
	if p.ClientID == "" || p.ClientSecret == "" {
		return provider{}, ErrNotConfigured
	}

	return p, nil
}

// AvailableProviders lists the services an account may sign in with.
func (s *Service) AvailableProviders(ctx context.Context) ([]ProviderInfo, error) {
	out := make([]ProviderInfo, 0)
	seen := map[string]bool{}

	if s.cfg != nil {
		for _, entry := range s.cfg.OAuth.Providers {
			if entry.ID == "" || seen[entry.ID] {
				continue
			}
			p, err := s.resolveProvider(ctx, entry.ID)
			if err != nil {
				if errors.Is(err, ErrNotConfigured) {
					continue
				}
				return nil, err
			}
			out = append(out, ProviderInfo{ID: p.ID, Name: p.Name, Type: p.Type})
			seen[entry.ID] = true
		}
	}

	for _, id := range []string{config.OAuthTypeGithub, config.OAuthTypeGoogle} {
		if seen[id] {
			continue
		}
		if _, configured := s.configuredProvider(id); configured {
			continue
		}
		p, err := s.resolveProvider(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotConfigured) {
				continue
			}
			return nil, err
		}
		out = append(out, ProviderInfo{ID: p.ID, Name: p.Name, Type: p.Type})
	}

	return out, nil
}

// endpointsOf answers the authorization, token and userinfo addresses of a
// provider, reading the discovery document of an OIDC issuer when needed.
func (s *Service) endpointsOf(ctx context.Context, p provider) (authorization, token, userinfo string, err error) {
	authorization, token, userinfo = p.AuthorizationURL, p.TokenURL, p.UserinfoURL
	if p.Type != config.OAuthTypeOIDC {
		if !validEndpoint(authorization) || !validEndpoint(token) || !validEndpoint(userinfo) {
			return "", "", "", fmt.Errorf("oauth: the endpoints of the provider %q are incomplete", p.ID)
		}
		return authorization, token, userinfo, nil
	}

	if !validEndpoint(authorization) || !validEndpoint(token) || !validEndpoint(userinfo) {
		document, err := s.discoveryOf(ctx, p)
		if err != nil {
			return "", "", "", err
		}
		if authorization == "" {
			authorization = document.AuthorizationEndpoint
		}
		if token == "" {
			token = document.TokenEndpoint
		}
		if userinfo == "" {
			userinfo = document.UserinfoEndpoint
		}
	}
	if !validEndpoint(authorization) || !validEndpoint(token) || !validEndpoint(userinfo) {
		return "", "", "", fmt.Errorf("oauth: the provider %q does not name the endpoints it needs", p.ID)
	}
	return authorization, token, userinfo, nil
}

// discoveryOf reads the discovery document of an OIDC issuer and keeps it for
// an hour.
func (s *Service) discoveryOf(ctx context.Context, p provider) (discoveryDocument, error) {
	address := p.DiscoveryURL
	if address == "" {
		address = strings.TrimRight(p.Issuer, "/") + "/.well-known/openid-configuration"
	}
	if !validEndpoint(address) {
		return discoveryDocument{}, fmt.Errorf("oauth: the discovery address of the provider %q is not valid", p.ID)
	}

	s.discoveryMu.Lock()
	cached, ok := s.discovery[address]
	s.discoveryMu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.document, nil
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return discoveryDocument{}, fmt.Errorf("oauth: read the discovery document: %w", err)
	}
	request.Header.Set("Accept", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return discoveryDocument{}, fmt.Errorf("oauth: read the discovery document: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return discoveryDocument{}, fmt.Errorf("oauth: read the discovery document: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return discoveryDocument{}, fmt.Errorf("oauth: the discovery document answered with %d", response.StatusCode)
	}

	var document discoveryDocument
	if err := json.Unmarshal(body, &document); err != nil {
		return discoveryDocument{}, fmt.Errorf("oauth: read the discovery document: %w", err)
	}
	if p.Issuer != "" && document.Issuer != "" &&
		strings.TrimRight(p.Issuer, "/") != strings.TrimRight(document.Issuer, "/") {
		return discoveryDocument{}, fmt.Errorf("oauth: the discovery document names the issuer %q, not %q", document.Issuer, p.Issuer)
	}

	s.discoveryMu.Lock()
	s.discovery[address] = cachedDiscovery{document: document, expires: time.Now().Add(time.Hour)}
	s.discoveryMu.Unlock()

	return document, nil
}

// validEndpoint reports whether an endpoint is an absolute https address (or
// http on a loopback host).
func validEndpoint(value string) bool {
	return config.ValidOAuthURL(value)
}
