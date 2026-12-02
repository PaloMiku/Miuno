/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/core/policy"
)

// Every policy the instance counts in numbers comes back as a number.
//
// The aggregation of the role policies falls back on the boolean "some role
// holds it" unless the name is one the port counts, and the limit of an
// endpoint reads anything that is not a number as zero, so a number that
// nobody registered in aggregatePolicy locks the feature out of the account.
// The defaults are the values the instance ships, so this walks all of them
// instead of naming the ones somebody remembered.
func TestEveryNumericPolicyResolvesToANumber(t *testing.T) {
	resolved := NewPolicies(nil, 0).Resolve(nil)

	for _, name := range policy.Names {
		want, numeric := numberOf(policy.Default[name])
		if !numeric {
			continue
		}

		value, ok := resolved[name].(float64)
		if !ok {
			t.Errorf("%s counts in numbers but resolves to %#v", name, resolved[name])
			continue
		}
		if value != want {
			t.Errorf("%s resolves to %v without a role, the default is %v", name, value, want)
		}
	}
}

// TestChatAvailabilityResolvesToTheHighestChoice checks the three values of
// the policy, in the order the upstream aggregateChatAvailability ranks them.
func TestChatAvailabilityResolvesToTheHighestChoice(t *testing.T) {
	if got := NewPolicies(nil, 0).Resolve(nil)["chatAvailability"]; got != "available" {
		t.Fatalf("the default chat availability resolves to %#v", got)
	}

	cases := []struct {
		values []any
		want   string
	}{
		{values: []any{"unavailable", "readonly"}, want: "readonly"},
		{values: []any{"unavailable", "readonly", "available"}, want: "available"},
		{values: []any{"unavailable"}, want: "unavailable"},
		{values: []any{nil}, want: "unavailable"},
	}
	for _, test := range cases {
		if got := aggregatePolicy("chatAvailability", test.values, 0); got != test.want {
			t.Fatalf("the values %v resolve to %#v, want %q", test.values, got, test.want)
		}
	}
}

// numberOf reads a value of the defaults as a number.
func numberOf(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}
