/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"net/http"
	"strings"
)

// ServeUserPage answers with the page of the account that the path of the
// request names.
//
// The path of the request holds the address of the account and it may hold
// the name of a part of the page after it.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) ServeUserPage(w http.ResponseWriter, r *http.Request) {
	s.serveUserPage(w, r)
}

// ServeBasePage answers with the base page of the instance.
//
// The upstream backend renders the base page of the instance for every path
// that no route of it serves.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) ServeBasePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s.renderBase(w, r, false)
}

// ServeNotePage answers with the page of the note that the path of the
// request names.
//
// The path of the request holds the identifier of the note after the path of
// the notes.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) ServeNotePage(w http.ResponseWriter, r *http.Request) {
	s.serveNotePage(w, r)
}

// ServeUserByIDPage answers with the page of the account that the identifier
// of the path of the request names.
//
// The upstream backend serves the page of an account under the path of the
// document of it, and it sends the caller to the page of the account when
// the identifier names one.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) ServeUserByIDPage(w http.ResponseWriter, r *http.Request) {
	s.serveUserByIDPage(w, r)
}

// serveUserByIDPage answers with the page of the account that the identifier
// of the path of the request names.
//
// The upstream backend sends the caller to the page of the account when the
// account is there, and it answers with the status of a request for
// something that is not there when it is not.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveUserByIDPage(w http.ResponseWriter, r *http.Request) {
	id := pathTail(r.URL.Path, "/users/")
	if id == "" {
		s.renderBase(w, r, false)
		return
	}

	pool := s.pool()
	if pool == nil {
		s.renderBase(w, r, false)
		return
	}

	accounts := s.deps.Users
	account, err := accounts.FindByID(r.Context(), id)
	if err != nil {
		s.describeError("look up the account of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if account == nil || account.IsSuspended {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// The upstream backend sends the caller to the page of the account.
	host := ""
	if account.Host != nil {
		host = *account.Host
	}
	target := "/@" + account.Username
	if host != "" {
		target += "@" + host
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// pathTail returns the text that lies after the given prefix in the given
// path.
//
// The framework of the port names the parts of the paths of the routes with
// braces, and it accepts a brace only where a whole part of the path lies.
// The path of the document of an account holds a part of a name, so the
// identifier of the account is read out of the path of the request.
func pathTail(path, prefix string) string {
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	return strings.TrimPrefix(path, prefix)
}

// noteIDOf returns the identifier of the note that the path of the request
// names.
//
// The route of the page of a note shares its path with the route of the
// document of it, and the server of the port serves them with one handler.
// The handler reads the identifier out of the path of the request, because
// the framework of the port names the parts of the paths of the routes with
// braces and the route of the page of a note is not registered on it.
func noteIDOf(r *http.Request) string {
	return pathTail(r.URL.Path, "/notes/")
}
