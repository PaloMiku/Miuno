/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package policy_test

import (
	"encoding/json"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/policy"
)

// The policy of the translator by a language model is closed by default: the
// instance pays for every token of it.
func TestDefaultHoldsTheAITranslatePolicy(t *testing.T) {
	allowed, ok := policy.Default["canUseAiTranslate"].(bool)
	if !ok {
		t.Fatalf("the default policies hold no canUseAiTranslate")
	}
	if allowed {
		t.Fatalf("canUseAiTranslate is %v by default, want false", allowed)
	}
}

// The policy of the port follows the policies of the upstream type, so that
// the order of that list is kept. The list of the port starts after the last
// name of upstream, and a policy the port adds later is appended after it.
func TestAITranslatePolicyComesAfterTheUpstreamPolicies(t *testing.T) {
	lastUpstream := -1
	position := -1
	for i, name := range policy.Names {
		switch name {
		case "canInstallFromMarket":
			lastUpstream = i
		case "canUseAiTranslate":
			position = i
		}
	}
	if position == -1 {
		t.Fatalf("the names hold no canUseAiTranslate")
	}
	if lastUpstream == -1 {
		t.Fatalf("the names hold no canInstallFromMarket")
	}
	if position <= lastUpstream {
		t.Fatalf("canUseAiTranslate is at %d, before the last upstream name at %d", position, lastUpstream)
	}
}

// A role that turns the policy on wins over the default.
func TestMergeTakesTheRoleValueOfTheAITranslatePolicy(t *testing.T) {
	instance, err := policy.Merge(json.RawMessage(`{"canUseAiTranslate":{"value":true,"priority":1}}`))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if allowed, _ := instance["canUseAiTranslate"].(bool); !allowed {
		t.Fatalf("canUseAiTranslate is %v after the role turned it on, want true", allowed)
	}
}

// A value the port does not know is dropped, and the ones it knows stay.
func TestFilterKeepsTheAITranslatePolicy(t *testing.T) {
	kept := policy.Filter(map[string]any{
		"canUseAiTranslate": true,
		"noSuchPolicy":      true,
	})
	if allowed, ok := kept["canUseAiTranslate"].(bool); !ok || !allowed {
		t.Fatalf("filter kept %v for canUseAiTranslate, want true", kept["canUseAiTranslate"])
	}
	if _, ok := kept["noSuchPolicy"]; ok {
		t.Fatalf("filter kept noSuchPolicy")
	}
}
