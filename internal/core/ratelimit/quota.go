/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package ratelimit

import "time"

// AITranslateWindow is the window of the quota of the AI translation of a user.
//
// The window is the hour of the setting, and it is a constant because the
// number of the translations is the setting: an instance that tuned the window
// as well would have two numbers to read to know what a user may do.
const AITranslateWindow = time.Hour

// AITranslateKey renders the key of the quota of a user.
//
// The key is named after the quota rather than after the endpoint that spends
// it, so that the quota holds whatever the endpoint is named and so that it
// does not share a window with the limit of the endpoint itself, which is a
// wider allowance.
func AITranslateKey(userID string) string {
	return "ai-translate:" + userID
}

// AllowAITranslate records an AI translation of a user and reports whether the
// quota of the user holds it.
//
// A nil limiter counts nothing and the answer is that the quota holds: the
// caller holds no limiter only when the instance runs without one, and a
// translation that is answered with an error because the counter of it is
// missing is worse than a translation that is not counted.
func AllowAITranslate(l *Limiter, userID string, max int) bool {
	if l == nil || userID == "" {
		return true
	}
	return l.Limit(AITranslateKey(userID), AITranslateWindow, max)
}

// AIFeatureKey renders the key of the quota of one AI feature of a user.
func AIFeatureKey(feature, userID string) string {
	return "ai:" + feature + ":" + userID
}

// AllowAIFeature records a use of an AI feature by a user and reports whether
// the quota of the user holds it.
func AllowAIFeature(l *Limiter, feature, userID string, max int) bool {
	if l == nil || userID == "" {
		return true
	}
	return l.Limit(AIFeatureKey(feature, userID), AITranslateWindow, max)
}
