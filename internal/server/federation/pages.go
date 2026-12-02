/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"net/http"
)

// The handlers of the routes of the federation that the pages of the browser
// share the paths with.
//
// The upstream backend registers the routes of the federation and the routes
// of the pages of the browser on the same router, and it tells them apart by
// the header `Accept` of the request. The port serves them with one handler
// that asks for the header, so the handlers of the federation have to be
// reachable from outside of the package.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/web/ClientServerService.ts

// ServeNote answers with the document of a note of the instance.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) ServeNote(w http.ResponseWriter, r *http.Request) { s.serveNote(w, r) }

// ServeUser answers with the document of an account of the instance.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) ServeUser(w http.ResponseWriter, r *http.Request) { s.serveUser(w, r) }

// ServeAcctPath answers with the document of the account that the address of
// the page of it names.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) ServeAcctPath(w http.ResponseWriter, r *http.Request) { s.serveAcctPath(w, r) }
