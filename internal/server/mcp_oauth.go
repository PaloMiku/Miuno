/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The OAuth 2.1 authorization layer of the MCP endpoint.
//
// MCP clients discover the authorization server from the protected resource
// metadata, register themselves dynamically, and send the user through the
// authorization endpoint. The authorization endpoint delegates the sign in
// and the consent screen to MiAuth, which already owns the browser session,
// and exchanges the resulting MiAuth token for a short-lived authorization
// code bound to PKCE, the client and the MCP resource.

const (
	mcpOAuthPath              = "/mcp/oauth"
	mcpOAuthAuthorizationTTL  = 10 * time.Minute
	mcpOAuthCodeTTL           = 2 * time.Minute
	mcpOAuthMaxBodyBytes      = 64 << 10
	mcpOAuthMaxRedirectURIs   = 5
	mcpOAuthMaxRedirectURILen = 512
	mcpOAuthMinVerifierLen    = 43
	mcpOAuthMaxVerifierLen    = 128
)

var (
	errMCPOAuthPendingInvalid   = errors.New("mcp oauth: pending authorization is missing or expired")
	errMCPOAuthTokenUnavailable = errors.New("mcp oauth: MiAuth token is not available")
)

// mcpOAuthScopes lists the scopes the MCP resource accepts in the canonical
// order. The scope names are coarse: each one expands to the permissions of
// the allowlisted endpoints of that direction, derived from the API registry.
var mcpOAuthScopes = []string{"read", "write"}

// mcpOAuthRoutes registers the discovery, registration and token routes of
// OAuth on the router of the server, inside the API middlewares so that the
// access log and the cross origin headers cover them.
func (s *Server) mcpOAuthRoutes() {
	s.mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.serveMCPProtectedResourceMetadata)
	s.mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", s.serveMCPProtectedResourceMetadata)
	s.mux.HandleFunc("GET /.well-known/oauth-authorization-server/mcp/oauth", s.serveMCPAuthorizationServerMetadata)
	s.mux.HandleFunc("GET /.well-known/openid-configuration/mcp/oauth", s.serveMCPAuthorizationServerMetadata)
	s.mux.HandleFunc("GET /mcp/oauth/.well-known/oauth-authorization-server", s.serveMCPAuthorizationServerMetadata)
	s.mux.HandleFunc("POST /mcp/oauth/register", s.serveMCPOAuthRegister)
	s.mux.HandleFunc("GET /mcp/oauth/authorize", s.serveMCPOAuthAuthorize)
	s.mux.HandleFunc("GET /mcp/oauth/callback", s.serveMCPOAuthCallback)
	s.mux.HandleFunc("POST /mcp/oauth/token", s.serveMCPOAuthToken)
	s.mux.HandleFunc("POST /mcp/oauth/revoke", s.serveMCPOAuthRevoke)
}

func (s *Server) mcpOAuthBaseURL(r *http.Request) string {
	if base := strings.TrimSuffix(strings.TrimSpace(s.instanceURL()), "/"); base != "" {
		return base
	}
	if r == nil || r.Host == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) mcpOAuthResource(r *http.Request) string {
	base := s.mcpOAuthBaseURL(r)
	if base == "" {
		return ""
	}
	return base + "/mcp"
}

func (s *Server) mcpProtectedResourceMetadataURL(r *http.Request) string {
	base := s.mcpOAuthBaseURL(r)
	if base == "" {
		return ""
	}
	return base + "/.well-known/oauth-protected-resource/mcp"
}

func (s *Server) mcpOAuthQueries() (*sqlc.Queries, bool) {
	if s.deps == nil || s.deps.Queries == nil || s.pool() == nil {
		return nil, false
	}
	return s.deps.Queries, true
}

func (s *Server) mcpOAuthLimit(w http.ResponseWriter, r *http.Request, name string, max int, window time.Duration) bool {
	actor := ratelimit.ActorKey(s.clientAddress(r))
	decision := s.checkRateLimit("mcp-oauth:"+name+":"+actor, window, max)
	if !decision.Allowed {
		setRetryAfter(w, decision.Reset)
		return false
	}
	return true
}

func (s *Server) serveMCPProtectedResourceMetadata(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "metadata", 120, time.Minute) {
		writeMCPOAuthJSONError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many requests. Try again later.")
		return
	}
	base := s.mcpOAuthBaseURL(r)
	if base == "" {
		writeMCPOAuthJSONError(w, http.StatusInternalServerError, "server_error", "The instance URL is not configured.")
		return
	}
	writeMCPOAuthJSON(w, http.StatusOK, map[string]any{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base + mcpOAuthPath},
		"scopes_supported":         mcpOAuthScopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Miuno MCP",
	})
}

func (s *Server) serveMCPAuthorizationServerMetadata(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "metadata", 120, time.Minute) {
		writeMCPOAuthJSONError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many requests. Try again later.")
		return
	}
	base := s.mcpOAuthBaseURL(r)
	if base == "" {
		writeMCPOAuthJSONError(w, http.StatusInternalServerError, "server_error", "The instance URL is not configured.")
		return
	}
	issuer := base + mcpOAuthPath
	writeMCPOAuthJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         issuer,
		"authorization_endpoint":                         issuer + "/authorize",
		"token_endpoint":                                 issuer + "/token",
		"registration_endpoint":                          issuer + "/register",
		"revocation_endpoint":                            issuer + "/revoke",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"scopes_supported":                               mcpOAuthScopes,
		"authorization_response_iss_parameter_supported": true,
	})
}

type mcpOAuthRegistrationRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	Scope                   string   `json:"scope"`
}

func (s *Server) serveMCPOAuthRegister(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "register", 30, time.Minute) {
		writeMCPOAuthJSONError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many registration requests.")
		return
	}
	queries, ok := s.mcpOAuthQueries()
	if !ok {
		writeMCPOAuthJSONError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "The authorization service is unavailable.")
		return
	}

	var req mcpOAuthRegistrationRequest
	if err := decodeMCPOAuthJSON(w, r, &req); err != nil {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}

	name := strings.TrimSpace(req.ClientName)
	if name == "" {
		name = "MCP client"
	}
	if len(name) > 128 || hasControlChar(name) {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_client_metadata", "client_name is invalid.")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > mcpOAuthMaxRedirectURIs {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_redirect_uri", "Between one and five redirect_uris are required.")
		return
	}
	uris := make([]string, 0, len(req.RedirectURIs))
	seenURIs := make(map[string]struct{}, len(req.RedirectURIs))
	for _, uri := range req.RedirectURIs {
		if err := validateMCPRedirectURI(uri); err != nil {
			writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_redirect_uri", err.Error())
			return
		}
		if _, seen := seenURIs[uri]; seen {
			continue
		}
		seenURIs[uri] = struct{}{}
		uris = append(uris, uri)
	}
	if len(uris) == 0 {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_redirect_uri", "A redirect_uri is required.")
		return
	}

	if err := validateMCPGrantTypes(req.GrantTypes); err != nil {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}
	if err := validateMCPResponseTypes(req.ResponseTypes); err != nil {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}
	if method := strings.TrimSpace(req.TokenEndpointAuthMethod); method != "" && method != "none" {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_client_metadata", "Only public clients with token_endpoint_auth_method none are supported.")
		return
	}
	scopes, err := parseMCPOAuthScope(req.Scope)
	if err != nil {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}

	clientID, err := secure.Upper(32)
	if err != nil {
		s.logger.Error("draw the identifier of an MCP OAuth client", "error", err)
		writeMCPOAuthJSONError(w, http.StatusInternalServerError, "server_error", "Could not register the client.")
		return
	}
	clientID = "mcp_" + clientID
	if err := queries.McpOAuthClientCreate(r.Context(), sqlc.McpOAuthClientCreateParams{
		ID:           clientID,
		Name:         name,
		RedirectURIs: uris,
	}); err != nil {
		s.logger.Error("register an MCP OAuth client", "error", err)
		writeMCPOAuthJSONError(w, http.StatusInternalServerError, "server_error", "Could not register the client.")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeMCPOAuthJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  clientID,
		"client_name":                name,
		"redirect_uris":              uris,
		"grant_types":                []string{"authorization_code"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"scope":                      strings.Join(scopes, " "),
	})
}

func (s *Server) serveMCPOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "authorize", 60, time.Minute) {
		writeMCPOAuthPage(w, http.StatusTooManyRequests, "Too many authorization requests. Please try again later.")
		return
	}
	queries, ok := s.mcpOAuthQueries()
	if !ok {
		writeMCPOAuthPage(w, http.StatusServiceUnavailable, "The authorization service is unavailable.")
		return
	}
	base := s.mcpOAuthBaseURL(r)
	if base == "" {
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The instance URL is not configured.")
		return
	}

	query := r.URL.Query()
	clientID := strings.TrimSpace(query.Get("client_id"))
	redirectURI := query.Get("redirect_uri")
	if clientID == "" || redirectURI == "" {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The authorization request is missing client_id or redirect_uri.")
		return
	}
	client, err := queries.McpOAuthClientGet(r.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The OAuth client is unknown.")
		return
	}
	if err != nil {
		s.logger.Error("read an MCP OAuth client", "error", err)
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The authorization request could not be read.")
		return
	}
	registeredRedirectURI, ok := registeredString(client.RedirectURIs, redirectURI)
	if !ok {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The redirect_uri is not registered for this client.")
		return
	}
	redirectURI = registeredRedirectURI

	state := query.Get("state")
	if len(state) > 1024 {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The state parameter is too long.")
		return
	}
	redirectError := func(code, description string) {
		redirectMCPOAuthError(w, r, base+mcpOAuthPath, redirectURI, state, code, description)
	}
	if query.Get("response_type") != "code" {
		redirectError("unsupported_response_type", "Only the authorization code response type is supported.")
		return
	}
	if query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" {
		redirectError("invalid_request", "PKCE with code_challenge_method S256 is required.")
		return
	}
	challenge := query.Get("code_challenge")
	if len(challenge) != 43 || !isBase64URL(challenge) {
		redirectError("invalid_request", "The code_challenge is not a valid S256 challenge.")
		return
	}
	scopes, err := parseMCPOAuthScope(query.Get("scope"))
	if err != nil {
		redirectError("invalid_scope", err.Error())
		return
	}
	resource := s.mcpOAuthResource(r)
	if requested := query.Get("resource"); requested != "" && requested != resource {
		redirectError("invalid_target", "The resource is not served by this authorization server.")
		return
	}

	session, err := randomURLToken(32)
	if err != nil {
		s.logger.Error("draw the session of an MCP authorization request", "error", err)
		redirectError("server_error", "The authorization request could not be created.")
		return
	}
	session = auth.MCPSessionPrefix + session
	if err := queries.McpOAuthPurgeExpired(r.Context()); err != nil {
		s.logger.Warn("purge expired MCP OAuth requests", "error", err)
	}
	if err := queries.McpOAuthAuthorizationCreate(r.Context(), sqlc.McpOAuthAuthorizationCreateParams{
		ID:            session,
		ClientID:      client.ID,
		RedirectURI:   redirectURI,
		Scope:         scopes,
		State:         state,
		CodeChallenge: challenge,
		Resource:      resource,
		ExpiresAt:     sqlc.At(time.Now().Add(mcpOAuthAuthorizationTTL)),
	}); err != nil {
		s.logger.Error("create an MCP authorization request", "error", err)
		redirectError("server_error", "The authorization request could not be created.")
		return
	}

	permissions := s.mcpOAuthScopePermissions(scopes)
	miauthQuery := url.Values{}
	miauthQuery.Set("callback", base+"/mcp/oauth/callback")
	miauthQuery.Set("name", client.Name)
	miauthQuery.Set("permission", strings.Join(permissions, ","))
	target := base + "/miauth/" + url.PathEscape(session) + "?" + miauthQuery.Encode()
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) serveMCPOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "callback", 60, time.Minute) {
		writeMCPOAuthPage(w, http.StatusTooManyRequests, "Too many requests. Try again later.")
		return
	}
	queries, ok := s.mcpOAuthQueries()
	if !ok {
		writeMCPOAuthPage(w, http.StatusServiceUnavailable, "The authorization service is unavailable.")
		return
	}
	base := s.mcpOAuthBaseURL(r)
	if base == "" {
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The instance URL is not configured.")
		return
	}
	session := strings.TrimSpace(r.URL.Query().Get("session"))
	if session == "" {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The authorization callback is missing its session.")
		return
	}

	code, err := randomURLToken(32)
	if err != nil {
		s.logger.Error("draw an MCP authorization code", "error", err)
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The authorization could not be completed.")
		return
	}
	codeHash := hashOAuthCode(code)

	var (
		pending sqlc.McpOAuthAuthorizationLockRow
		issued  bool
	)
	err = db.Transaction(r.Context(), s.pool(), func(tx pgx.Tx) error {
		q := queries.WithTx(tx)
		row, err := q.McpOAuthAuthorizationLock(r.Context(), session)
		if errors.Is(err, pgx.ErrNoRows) {
			return errMCPOAuthPendingInvalid
		}
		if err != nil {
			return fmt.Errorf("lock pending authorization: %w", err)
		}
		pending = row
		permissions := s.mcpOAuthScopePermissions(row.Scope)
		if len(permissions) == 0 {
			return errors.New("mcp oauth: the requested scope has no permissions")
		}
		taken, err := q.AccessTokenTakeFetchedWithPermission(r.Context(), sqlc.AccessTokenTakeFetchedWithPermissionParams{
			Permission: permissions,
			Session:    session,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errMCPOAuthTokenUnavailable
		}
		if err != nil {
			return fmt.Errorf("take MiAuth token: %w", err)
		}
		if err := q.McpOAuthCodeCreate(r.Context(), sqlc.McpOAuthCodeCreateParams{
			CodeHash:      codeHash,
			ClientID:      row.ClientID,
			UserID:        taken.UserID,
			RedirectURI:   row.RedirectURI,
			Scope:         row.Scope,
			CodeChallenge: row.CodeChallenge,
			Resource:      row.Resource,
			AccessTokenID: taken.ID,
			ExpiresAt:     sqlc.At(time.Now().Add(mcpOAuthCodeTTL)),
		}); err != nil {
			return fmt.Errorf("create authorization code: %w", err)
		}
		if err := q.McpOAuthTokenCreate(r.Context(), sqlc.McpOAuthTokenCreateParams{
			AccessTokenID: taken.ID,
			ClientID:      row.ClientID,
			Scope:         row.Scope,
			Resource:      row.Resource,
		}); err != nil {
			return fmt.Errorf("map access token to client: %w", err)
		}
		if err := q.McpOAuthAuthorizationDelete(r.Context(), session); err != nil {
			return fmt.Errorf("delete pending authorization: %w", err)
		}
		issued = true
		return nil
	})
	if err != nil {
		if errors.Is(err, errMCPOAuthPendingInvalid) {
			writeMCPOAuthPage(w, http.StatusBadRequest, "This authorization request is unknown or has expired.")
			return
		}
		if errors.Is(err, errMCPOAuthTokenUnavailable) {
			if pending.RedirectURI != "" {
				redirectMCPOAuthError(w, r, base+mcpOAuthPath, pending.RedirectURI, pending.State, "access_denied", "The MiAuth authorization was not completed.")
				return
			}
			writeMCPOAuthPage(w, http.StatusBadRequest, "The MiAuth authorization was not completed.")
			return
		}
		s.logger.Error("complete the MCP authorization callback", "error", err)
		if pending.RedirectURI != "" {
			redirectMCPOAuthError(w, r, base+mcpOAuthPath, pending.RedirectURI, pending.State, "server_error", "The authorization could not be completed.")
			return
		}
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The authorization could not be completed.")
		return
	}
	if !issued {
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The authorization could not be completed.")
		return
	}

	target, err := url.Parse(pending.RedirectURI)
	if err != nil {
		writeMCPOAuthPage(w, http.StatusInternalServerError, "The redirect URI is invalid.")
		return
	}
	values := target.Query()
	values.Set("code", code)
	if pending.State != "" {
		values.Set("state", pending.State)
	}
	values.Set("iss", base+mcpOAuthPath)
	target.RawQuery = values.Encode()
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func (s *Server) serveMCPOAuthToken(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "token", 120, time.Minute) {
		writeMCPOAuthJSONError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many token requests.")
		return
	}
	queries, ok := s.mcpOAuthQueries()
	if !ok {
		writeMCPOAuthJSONError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "The authorization service is unavailable.")
		return
	}
	form, err := readMCPOAuthForm(w, r)
	if err != nil {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if form.Get("grant_type") != "authorization_code" {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "unsupported_grant_type", "Only the authorization_code grant type is supported.")
		return
	}
	code := form.Get("code")
	if code == "" {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_request", "code is required.")
		return
	}
	clientID := strings.TrimSpace(form.Get("client_id"))
	if clientID == "" {
		if username, password, basic := r.BasicAuth(); basic && password == "" {
			clientID = strings.TrimSpace(username)
		}
	}
	if clientID == "" {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_request", "client_id is required.")
		return
	}
	redirectURI := form.Get("redirect_uri")
	if redirectURI == "" {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_request", "redirect_uri is required.")
		return
	}
	verifier := form.Get("code_verifier")
	if len(verifier) < mcpOAuthMinVerifierLen || len(verifier) > mcpOAuthMaxVerifierLen || !isPKCEVerifier(verifier) {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_grant", "The code_verifier is missing or invalid.")
		return
	}
	// The form is consumed inside the transaction; r.PostForm stays readable.
	requestedResource := form.Get("resource")
	codeHash := hashOAuthCode(code)

	var tokenRow sqlc.McpOAuthTokenGetRow
	err = db.Transaction(r.Context(), s.pool(), func(tx pgx.Tx) error {
		q := queries.WithTx(tx)
		row, err := q.McpOAuthCodeLock(r.Context(), codeHash)
		if errors.Is(err, pgx.ErrNoRows) {
			return pgx.ErrNoRows
		}
		if err != nil {
			return fmt.Errorf("lock authorization code: %w", err)
		}
		if row.ClientID != clientID || row.RedirectURI != redirectURI {
			return pgx.ErrNoRows
		}
		expected := pkceS256(verifier)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(row.CodeChallenge)) != 1 {
			return pgx.ErrNoRows
		}
		if requestedResource != "" && requestedResource != row.Resource {
			return errMCPOAuthResourceMismatch
		}
		if err := q.McpOAuthCodeDelete(r.Context(), row.CodeHash); err != nil {
			return fmt.Errorf("consume authorization code: %w", err)
		}
		token, err := q.McpOAuthTokenGet(r.Context(), row.AccessTokenID)
		if err != nil {
			return fmt.Errorf("read issued token: %w", err)
		}
		tokenRow = token
		return nil
	})
	if err != nil {
		if errors.Is(err, errMCPOAuthResourceMismatch) {
			writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_target", "The resource does not match the authorization request.")
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_grant", "The authorization code is invalid, expired or does not match the client.")
			return
		}
		s.logger.Error("exchange an MCP authorization code", "error", err)
		writeMCPOAuthJSONError(w, http.StatusInternalServerError, "server_error", "The authorization code could not be exchanged.")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeMCPOAuthJSON(w, http.StatusOK, map[string]any{
		"access_token": tokenRow.Token,
		"token_type":   "Bearer",
		"scope":        strings.Join(tokenRow.Scope, " "),
	})
}

var errMCPOAuthResourceMismatch = errors.New("mcp oauth: resource does not match")

func (s *Server) serveMCPOAuthRevoke(w http.ResponseWriter, r *http.Request) {
	if !s.mcpOAuthLimit(w, r, "revoke", 60, time.Minute) {
		writeMCPOAuthJSONError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many revocation requests.")
		return
	}
	queries, ok := s.mcpOAuthQueries()
	if !ok {
		writeMCPOAuthJSONError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "The authorization service is unavailable.")
		return
	}
	form, err := readMCPOAuthForm(w, r)
	if err != nil {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	token := form.Get("token")
	if token == "" {
		writeMCPOAuthJSONError(w, http.StatusBadRequest, "invalid_request", "token is required.")
		return
	}
	clientID := strings.TrimSpace(form.Get("client_id"))
	if err := queries.McpOAuthTokenRevoke(r.Context(), sqlc.McpOAuthTokenRevokeParams{
		Token:    token,
		ClientID: clientID,
	}); err != nil {
		s.logger.Error("revoke an MCP OAuth token", "error", err)
		writeMCPOAuthJSONError(w, http.StatusInternalServerError, "server_error", "The token could not be revoked.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

func decodeMCPOAuthJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if contentType := strings.TrimSpace(r.Header.Get("Content-Type")); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || (mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json")) {
			return errors.New("the request body must be JSON")
		}
	}
	body := http.MaxBytesReader(w, r.Body, mcpOAuthMaxBodyBytes)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		return errors.New("the request body is not valid JSON")
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("the request body holds more than one JSON value")
	}
	return nil
}

func readMCPOAuthForm(w http.ResponseWriter, r *http.Request) (url.Values, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" {
		return nil, errors.New("the request body must be application/x-www-form-urlencoded")
	}
	r.Body = http.MaxBytesReader(w, r.Body, mcpOAuthMaxBodyBytes)
	if err := r.ParseForm(); err != nil {
		return nil, errors.New("the form body is invalid or too large")
	}
	return r.PostForm, nil
}

func parseMCPOAuthScope(raw string) ([]string, error) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return []string{"read"}, nil
	}
	seen := make(map[string]bool, len(mcpOAuthScopes))
	for _, scope := range fields {
		if scope != "read" && scope != "write" {
			return nil, fmt.Errorf("unsupported scope %q", scope)
		}
		seen[scope] = true
	}
	out := make([]string, 0, len(mcpOAuthScopes))
	for _, scope := range mcpOAuthScopes {
		if seen[scope] {
			out = append(out, scope)
		}
	}
	return out, nil
}

func validateMCPGrantTypes(grantTypes []string) error {
	if len(grantTypes) == 0 {
		return nil
	}
	hasCode := false
	for _, grant := range grantTypes {
		switch strings.TrimSpace(grant) {
		case "authorization_code":
			hasCode = true
		case "refresh_token":
			// Accepted during registration for clients that request it by
			// default, although the server does not issue refresh tokens.
		default:
			return fmt.Errorf("unsupported grant type %q", grant)
		}
	}
	if !hasCode {
		return errors.New("the authorization_code grant type is required")
	}
	return nil
}

func validateMCPResponseTypes(responseTypes []string) error {
	if len(responseTypes) == 0 {
		return nil
	}
	for _, responseType := range responseTypes {
		if responseType != "code" {
			return fmt.Errorf("unsupported response type %q", responseType)
		}
	}
	return nil
}

func isValidRedirectURI(raw string) bool {
	return validateMCPRedirectURI(raw) == nil
}

func validateMCPRedirectURI(raw string) error {
	if raw == "" || len(raw) > mcpOAuthMaxRedirectURILen {
		return errors.New("redirect_uri is empty or too long")
	}
	if strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "\r\n\t\x00#") || strings.Contains(raw, "*") {
		return errors.New("redirect_uri is not a valid absolute URI")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.User != nil || u.Fragment != "" {
		return errors.New("redirect_uri must be an absolute URI without user information or fragment")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
		if u.Hostname() == "" {
			return errors.New("an https redirect_uri must have a host")
		}
	case "http":
		host := strings.ToLower(u.Hostname())
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return errors.New("an http redirect_uri is allowed only for loopback hosts")
		}
	case "javascript", "data", "vbscript", "file", "blob", "about", "mailto", "tel", "sms":
		return errors.New("redirect_uri uses a forbidden scheme")
	default:
		if u.Opaque != "" || (u.Host == "" && u.Path == "") {
			return errors.New("redirect_uri has no host or path")
		}
	}
	return nil
}

func (s *Server) mcpOAuthScopePermissions(scopes []string) []string {
	registry := s.registry
	if registry == nil {
		registry = api.Default
	}
	if registry == nil {
		return nil
	}
	seen := make(map[string]bool)
	add := func(names []string) {
		for _, name := range names {
			spec, ok := registry.Lookup(name)
			if !ok || spec.AppPermission == "" {
				continue
			}
			seen[spec.AppPermission] = true
		}
	}
	for _, scope := range scopes {
		switch scope {
		case "read":
			add(mcpAllowedRead)
		case "write":
			add(mcpAllowedWrite)
		}
	}
	out := make([]string, 0, len(seen))
	for permission := range seen {
		out = append(out, permission)
	}
	sort.Strings(out)
	return out
}

func redirectMCPOAuthError(w http.ResponseWriter, r *http.Request, issuer, redirectURI, state, code, description string) {
	target, err := url.Parse(redirectURI)
	if err != nil {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The redirect URI is invalid.")
		return
	}
	values := target.Query()
	values.Set("error", code)
	if description != "" {
		values.Set("error_description", description)
	}
	if state != "" {
		values.Set("state", state)
	}
	values.Set("iss", issuer)
	target.RawQuery = values.Encode()
	redirect := target.String()
	if !isValidRedirectURI(redirect) {
		writeMCPOAuthPage(w, http.StatusBadRequest, "The redirect URI is invalid.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, redirect, http.StatusFound)
}

func writeMCPOAuthJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeMCPOAuthJSONError(w http.ResponseWriter, status int, code, description string) {
	body := map[string]any{"error": code}
	if description != "" {
		body["error_description"] = description
	}
	writeMCPOAuthJSON(w, status, body)
}

func writeMCPOAuthPage(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Miuno MCP authorization</title></head>
<body style="font-family:system-ui,sans-serif;max-width:36rem;margin:4rem auto;padding:0 1.5rem;line-height:1.6">
<h1>Miuno MCP authorization</h1>
<p>%s</p>
</body>
</html>
`, html.EscapeString(message))
}

func randomURLToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashOAuthCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func pkceS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func registeredString(values []string, target string) (string, bool) {
	for _, value := range values {
		if subtle.ConstantTimeCompare([]byte(value), []byte(target)) == 1 && len(value) == len(target) {
			return value, true
		}
	}
	return "", false
}

func hasControlChar(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isBase64URL(value string) bool {
	for _, r := range value {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return value != ""
}

func isPKCEVerifier(value string) bool {
	for _, r := range value {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' || r == '_' || r == '~' {
			continue
		}
		return false
	}
	return value != ""
}
