/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"net/http"
	"strings"
)

// The paths of the routes of the federation whose paths the pages of the
// browser share.
//
// The upstream backend serves the document of ActivityPub and the page of the
// browser under the same path, and it tells them apart by the header `Accept`
// of the request. The port serves them with one handler of the server of the
// port, and the routes of the federation that share their paths with the
// pages of the browser are not registered on the router of it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/web/ClientServerService.ts
const (
	// NotesPath is the path of the document of a note and of the page of it.
	NotesPath = "/notes/"

	// UsersPath is the path of the document of an account and of the page of
	// it.
	UsersPath = "/users/"
)

// noteIDOf returns the identifier of the note that the path of the request
// names.
//
// The route of the document of a note shares its path with the route of the
// page of it, and the server of the port serves them with one handler. The
// handler reads the identifier out of the path of the request, because the
// framework of the port names the parts of the paths of the routes with
// braces and the route of the document of a note is not registered on it.
func noteIDOf(r *http.Request) string {
	return strings.TrimPrefix(r.URL.Path, NotesPath)
}

// userIDOf returns the identifier of the account that the path of the request
// names.
//
// The route of the document of an account shares its path with the route of
// the page of it, and the server of the port serves them with one handler.
func userIDOf(r *http.Request) string {
	return strings.TrimPrefix(r.URL.Path, UsersPath)
}
