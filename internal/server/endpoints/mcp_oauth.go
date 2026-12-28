/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

const mcpOAuthCodeTTL = 2 * time.Minute

var errMCPOAuthAuthorizationUnknown = errors.New("the authorization request is unknown or has expired")

func mcpOAuthIssuer(req *api.Request) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(req.Deps.Config.URL), "/")
	if base == "" {
		return "", fmt.Errorf("endpoints: the MCP OAuth issuer is not configured")
	}
	return base + "/mcp/oauth", nil
}

func mcpOAuthAuthorizationUnknown() error {
	return apierr.NewInvalidParamWithReason(errMCPOAuthAuthorizationUnknown.Error())
}

// mcpOAuthAuthorization answers the details of a pending MCP authorization
// request. The consent page reads it without a credential before the account
// approves or denies the request.
func mcpOAuthAuthorization(ctx context.Context, req *api.Request) (any, error) {
	id, _ := req.Params.String("id")
	row, err := req.Deps.Queries.McpOAuthAuthorizationGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, mcpOAuthAuthorizationUnknown()
	}
	if err != nil {
		return nil, fmt.Errorf("endpoints: read the MCP authorization: %w", err)
	}

	return map[string]any{
		"clientName":  row.ClientName,
		"redirectUri": row.RedirectURI,
		"scopes":      row.Scope,
		"permissions": api.MCPOAuthScopePermissions(req.Deps.Registry, row.Scope),
		"resource":    row.Resource,
		"expiresAt":   isoTime(row.ExpiresAt.Time),
	}, nil
}

// mcpOAuthApprove issues an MCP access token and authorization code for the
// signed-in account, then answers the redirect URL of the OAuth client.
func mcpOAuthApprove(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	id, _ := req.Params.String("id")
	issuer, err := mcpOAuthIssuer(req)
	if err != nil {
		return nil, err
	}

	code, err := secure.Upper(32)
	if err != nil {
		return nil, fmt.Errorf("endpoints: draw the MCP authorization code: %w", err)
	}
	accessToken, err := secure.Upper(32)
	if err != nil {
		return nil, fmt.Errorf("endpoints: draw the MCP access token: %w", err)
	}
	now := sqlc.Now()
	accessTokenID := mid.AID(now.Time)
	codeSum := sha256.Sum256([]byte(code))
	codeHash := hex.EncodeToString(codeSum[:])

	var row sqlc.McpOAuthAuthorizationLockRow
	err = db.Transaction(ctx, req.Deps.Pool, func(tx pgx.Tx) error {
		q := req.Deps.Queries.WithTx(tx)
		locked, err := q.McpOAuthAuthorizationLock(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errMCPOAuthAuthorizationUnknown
		}
		if err != nil {
			return fmt.Errorf("lock the MCP authorization: %w", err)
		}
		row = locked
		permissions := api.MCPOAuthScopePermissions(req.Deps.Registry, locked.Scope)
		if len(permissions) == 0 {
			return fmt.Errorf("the MCP authorization has no permissions")
		}
		name := locked.ClientName
		if err := q.AccessTokenCreateFull(ctx, sqlc.AccessTokenCreateFullParams{
			ID:         accessTokenID,
			LastUsedAt: now,
			Session:    nil,
			UserID:     me.ID,
			Token:      accessToken,
			Hash:       accessToken,
			Name:       &name,
			Permission: permissions,
		}); err != nil {
			return fmt.Errorf("insert the MCP access token: %w", err)
		}
		if err := q.McpOAuthCodeCreate(ctx, sqlc.McpOAuthCodeCreateParams{
			CodeHash:      codeHash,
			ClientID:      locked.ClientID,
			UserID:        me.ID,
			RedirectURI:   locked.RedirectURI,
			Scope:         locked.Scope,
			CodeChallenge: locked.CodeChallenge,
			Resource:      locked.Resource,
			AccessTokenID: accessTokenID,
			ExpiresAt:     sqlc.At(now.Time.Add(mcpOAuthCodeTTL)),
		}); err != nil {
			return fmt.Errorf("insert the MCP authorization code: %w", err)
		}
		if err := q.McpOAuthTokenCreate(ctx, sqlc.McpOAuthTokenCreateParams{
			AccessTokenID: accessTokenID,
			ClientID:      locked.ClientID,
			Scope:         locked.Scope,
			Resource:      locked.Resource,
		}); err != nil {
			return fmt.Errorf("insert the MCP OAuth token: %w", err)
		}
		if err := q.McpOAuthAuthorizationDelete(ctx, id); err != nil {
			return fmt.Errorf("delete the MCP authorization: %w", err)
		}
		return nil
	})
	if errors.Is(err, errMCPOAuthAuthorizationUnknown) {
		return nil, mcpOAuthAuthorizationUnknown()
	}
	if err != nil {
		return nil, fmt.Errorf("endpoints: approve the MCP authorization: %w", err)
	}

	if err := req.Deps.Notifications.Create(ctx, me.ID, sqlc.Notification{
		Type: "createToken",
	}); err != nil {
		return nil, fmt.Errorf("endpoints: notify the MCP token creation: %w", err)
	}

	redirectURL, err := mcpOAuthRedirectURL(row.RedirectURI, row.State, issuer, map[string]string{
		"code": code,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"redirectUrl": redirectURL}, nil
}

// mcpOAuthDeny cancels a pending MCP authorization and answers the redirect
// URL of the OAuth client with the access_denied error.
func mcpOAuthDeny(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	_ = me
	id, _ := req.Params.String("id")
	issuer, err := mcpOAuthIssuer(req)
	if err != nil {
		return nil, err
	}

	var row sqlc.McpOAuthAuthorizationLockRow
	err = db.Transaction(ctx, req.Deps.Pool, func(tx pgx.Tx) error {
		q := req.Deps.Queries.WithTx(tx)
		locked, err := q.McpOAuthAuthorizationLock(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errMCPOAuthAuthorizationUnknown
		}
		if err != nil {
			return fmt.Errorf("lock the MCP authorization: %w", err)
		}
		row = locked
		if err := q.McpOAuthAuthorizationDelete(ctx, id); err != nil {
			return fmt.Errorf("delete the MCP authorization: %w", err)
		}
		return nil
	})
	if errors.Is(err, errMCPOAuthAuthorizationUnknown) {
		return nil, mcpOAuthAuthorizationUnknown()
	}
	if err != nil {
		return nil, fmt.Errorf("endpoints: deny the MCP authorization: %w", err)
	}

	redirectURL, err := mcpOAuthRedirectURL(row.RedirectURI, row.State, issuer, map[string]string{
		"error": "access_denied",
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"redirectUrl": redirectURL}, nil
}

func mcpOAuthRedirectURL(redirectURI, state, issuer string, values map[string]string) (string, error) {
	target, err := url.Parse(redirectURI)
	if err != nil {
		return "", fmt.Errorf("endpoints: parse the MCP redirect URI: %w", err)
	}
	query := target.Query()
	for key, value := range values {
		query.Set(key, value)
	}
	if state != "" {
		query.Set("state", state)
	}
	query.Set("iss", issuer)
	target.RawQuery = query.Encode()
	return target.String(), nil
}
