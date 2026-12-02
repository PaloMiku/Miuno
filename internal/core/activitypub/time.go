/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"strconv"
	"time"
)

// unixToISO turns the number of the seconds since the epoch into the moment
// of it, the way the upstream backend does it.
//
// The upstream backend calls the call of the time with the number of the
// seconds since the epoch, and it renders it as the moment of it.
//
// Source: packages/backend/src/core/MfmService.ts
func unixToISO(text string) string {
	seconds, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return ""
	}
	return time.Unix(seconds, 0).UTC().Format("2006-01-02T15:04:05.000Z")
}
