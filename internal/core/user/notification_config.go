/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

// NormalizeNotificationReceiveConfig turns stored filters for retired user
// lists into a rule that keeps notifications disabled.
func NormalizeNotificationReceiveConfig(config map[string]any) map[string]any {
	out := make(map[string]any, len(config))
	for kind, value := range config {
		rule, ok := value.(map[string]any)
		if ok && rule["type"] == "list" {
			out[kind] = map[string]any{"type": "never"}
			continue
		}
		out[kind] = value
	}
	return out
}
