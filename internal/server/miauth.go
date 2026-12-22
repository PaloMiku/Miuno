/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/user"
)

// serveMiauthCheck hands the token of a MiAuth session to the application that
// asked for it.
//
// The upstream backend serves this route outside of the registry of the
// endpoints, because the application that redeems the token has no account of
// the instance yet: it only knows the session it made up. The route is
// therefore registered on the router of the server, which keeps it behind the
// middlewares of the API, so that it is written down like every other call
// and answers to the browsers with the headers of the cross origin.
//
// The rules are the ones of the upstream ApiServerService.miauthCheck.
//
// Source: packages/backend/src/server/api/ApiServerService.ts
func (s *Server) serveMiauthCheck(w http.ResponseWriter, r *http.Request) {
	if !s.allowRouteRequest(w, r, "miauth-check", publicRouteLimitMax, publicRouteLimitWindow) {
		writeError(w, NewRateLimitExceeded())
		return
	}
	session := strings.TrimSpace(r.PathValue("session"))
	// MCP sessions must be redeemed through the PKCE-bound OAuth flow.
	if session == "" || auth.IsMCPSession(&session) {
		writeMiauthCheck(w, false, "", nil)
		return
	}

	if s.pool() == nil {
		s.logger.Error("exchange the session of MiAuth", "error", "the instance holds no database")
		writeError(w, NewInternalError())
		return
	}

	// The token is taken in one statement, so that two applications that ask
	// for the same session at the same time do not both get it.
	taken, err := s.deps.Queries.AccessTokenTakeFetched(r.Context(), session)
	if errors.Is(err, pgx.ErrNoRows) {
		// The session holds no token, or the token was taken already.
		writeMiauthCheck(w, false, "", nil)
		return
	}
	if err != nil {
		s.logger.Error("take the token of the session of MiAuth", "error", err)
		writeError(w, NewInternalError())
		return
	}
	token, userID := taken.Token, taken.UserID

	service := s.deps.Users
	account, err := service.FindByID(r.Context(), userID)
	if err != nil {
		s.logger.Error("read the account of the token of MiAuth", "error", err)
		writeError(w, NewInternalError())
		return
	}
	if account == nil {
		s.logger.Error("read the account of the token of MiAuth", "error", "the account is gone")
		writeError(w, NewInternalError())
		return
	}

	// The application may not see the private fields of the account, so the
	// account is packed as it is packed for a caller that is nobody.
	packed, err := service.Pack(r.Context(), account, user.PackOptions{
		Schema: user.SchemaDetailed,
	})
	if err != nil {
		s.logger.Error("pack the account of the token of MiAuth", "error", err)
		writeError(w, NewInternalError())
		return
	}

	writeMiauthCheck(w, true, token, packed)
}

// writeMiauthCheck writes the answer of the exchange of a session.
//
// The answer of the upstream backend is the one of a call that succeeded
// either way, so the status of it is always 200.
func writeMiauthCheck(w http.ResponseWriter, ok bool, token string, packed map[string]any) {
	body := map[string]any{"ok": ok}
	if ok {
		body["token"] = token
		body["user"] = packed
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(body)
}
