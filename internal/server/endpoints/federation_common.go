/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "strings"

// The helpers that the endpoints of the federation share with the other
// endpoints of the port.

// likeEscape escapes the wildcards of a text of a pattern of SQL.
//
// The rules are the ones of the upstream sqlLikeEscape
// (packages/backend/src/misc/sql-like-escape.ts).
func likeEscape(text string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(text)
}
