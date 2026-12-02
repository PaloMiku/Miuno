/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"net/http"
)

// AcceptsHTML reports whether the caller of the request wants a page of the
// browser rather than a document of the federation.
//
// The upstream backend derives the kind of the answer out of the header
// `Accept` of the request, and it answers with the document of the federation
// when the caller asks for it and with the page of the browser otherwise.
//
// The server of the port needs the answer of this question, because the
// routes of the federation and the routes of the pages of the browser share
// the paths of the notes, of the accounts and of the addresses of the
// accounts.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func AcceptsHTML(r *http.Request) bool { return acceptsHTML(r) }
