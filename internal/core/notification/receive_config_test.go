/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification

import "testing"

func TestReceiveRuleDisablesRetiredUserListFilter(t *testing.T) {
	rule := receiveRule([]byte(`{"mention":{"type":"list","userListId":"old-list"}}`), "mention")
	if rule.Type != "never" {
		t.Fatalf("retired list rule type = %q, want %q", rule.Type, "never")
	}
}

func TestFilterReceiveConfigDisablesRetiredUserListFilter(t *testing.T) {
	filtered := FilterReceiveConfig(map[string]any{
		"mention": map[string]any{"type": "list", "userListId": "old-list"},
	})
	rule, ok := filtered["mention"].(map[string]any)
	if !ok {
		t.Fatalf("mention rule has type %T, want map[string]any", filtered["mention"])
	}
	if rule["type"] != "never" {
		t.Fatalf("retired list rule type = %v, want %q", rule["type"], "never")
	}
	if _, ok := rule["userListId"]; ok {
		t.Fatal("retired list ID remains in the normalized rule")
	}
}
