/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/server/federation"
)

// The paths of the instance that the pages of the browser and the documents
// of the federation share.
//
// The upstream backend serves the page of the browser and the document of
// ActivityPub under the same path, and it tells them apart by the header
// `Accept` of the request. The port does the same, because the software of
// the other networks asks for the document and the browser asks for the page.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/web/ClientServerService.ts
const (
	// NotesPath is the path of the page of a note and of the document of it.
	NotesPath = "/notes/"

	// UsersPath is the path of the page of an account and of the document of
	// it.
	UsersPath = "/users/"

	// AcctPath is the path of the page of an account and of the document of
	// it, when the address of the account names it.
	AcctPath = "/@"
)

// serveSharedPath serves the paths that the pages of the instance and the
// documents of the federation share, and the paths that no route of the
// instance serves.
//
// The upstream backend asks the caller with the header `Accept` and answers
// with the document of the federation when the caller wants it, and with the
// page of the browser otherwise. It renders the page of the browser for every
// path that no route of it serves.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/web/ClientServerService.ts
func (s *Server) serveSharedPath(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	switch {
	case strings.HasPrefix(path, NotesPath):
		// The document of a note of the instance and the page of it.
		//
		// The upstream backend serves the page of the note under the same
		// path as the document of it.
		if !federation.AcceptsHTML(r) {
			s.federation.ServeNote(w, r)
			return
		}
		s.pages.ServeNotePage(w, r)

	case strings.HasPrefix(path, UsersPath):
		// The document of an account of the instance and the page of it.
		//
		// The upstream backend serves the page of the account under the same
		// path as the document of it.
		//
		// The routes of the other documents of the account are registered on
		// the router of the server, and the router answers with them before
		// this handler is reached.
		rest := strings.TrimPrefix(path, UsersPath)
		switch {
		case strings.Contains(rest, "/"):
			// A path of the account that no route of the instance serves.
			//
			// The upstream backend renders the page of the browser for every
			// path that no route of it serves.
			s.pages.ServeBasePage(w, r)
		case !federation.AcceptsHTML(r):
			s.federation.ServeUser(w, r)
		default:
			s.pages.ServeUserByIDPage(w, r)
		}

	case strings.HasPrefix(path, AcctPath):
		// The document of an account that the address names and the page of
		// it.
		if !federation.AcceptsHTML(r) {
			s.federation.ServeAcctPath(w, r)
			return
		}

		s.pages.ServeUserPage(w, r)

	default:
		// The upstream backend renders the page of the browser for every
		// path that no route of it serves.
		s.pages.ServeBasePage(w, r)
	}
}

// webRoutes registers the routes of the pages of the instance.
//
// The upstream backend registers the pages of it on the router of the web
// framework of the instance, and the port registers them on the same router
// as the rest of the routes of the instance.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Server) webRoutes() {
	s.pages.Register(s)
}
