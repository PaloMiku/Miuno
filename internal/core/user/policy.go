/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"encoding/json"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/policy"
)

// DefaultPolicies holds the policies a user has without any role.
//
// The values live in the policy package, so that the meta domain may read the
// policies of the instance without knowing the role domain.
var DefaultPolicies = policy.Default

// policyNames lists every policy, in the order of the upstream type.
var policyNames = policy.Names

// rolePolicy is one policy of a role.
//
// The upstream role model stores the policies as
// `{ useDefault: boolean, priority: number, value: any }`.
type rolePolicy struct {
	UseDefault bool `json:"useDefault"`
	Priority   int  `json:"priority"`
	Value      any  `json:"value"`
}

// Policies resolves the policies of a user.
//
// The base policies come from the instance settings, the roles of the user
// override them according to their priority.
type Policies struct {
	// base holds the policies of the instance.
	base map[string]any
	// maxFileSizeMb is the limit of the instance, which caps the limit of
	// the roles.
	maxFileSizeMb float64
}

// NewPolicies returns a Policies that starts from the instance settings.
//
// The instance policies are the plain values the upstream backend stores in
// the meta table. A value that is wrapped in the priority shape of a role is
// unwrapped, so that both shapes are accepted.
func NewPolicies(instancePolicies json.RawMessage, maxFileSizeMb int64) *Policies {
	base, err := policy.Merge(instancePolicies)
	if err != nil {
		// The default policies are a constant of this package, so this
		// cannot happen.
		panic("user: read the default policies: " + err.Error())
	}

	limit := float64(30)
	if maxFileSizeMb > 0 {
		limit = float64(maxFileSizeMb) / (1024 * 1024)
	}

	return &Policies{base: base, maxFileSizeMb: limit}
}

// Resolve computes the policies of a user from the policies of its roles.
func (p *Policies) Resolve(rolePolicies []map[string]any) map[string]any {
	out := make(map[string]any, len(policyNames))
	for _, name := range policyNames {
		out[name] = p.resolveOne(name, rolePolicies)
	}
	return out
}

// resolveOne computes a single policy.
func (p *Policies) resolveOne(name string, rolePolicies []map[string]any) any {
	base := p.base[name]

	values := make([]any, 0, len(rolePolicies))
	priorities := map[int][]any{}

	for _, raw := range rolePolicies {
		// A role that does not define the policy falls back to the policy
		// of the instance, with the lowest priority.
		policy := rolePolicy{UseDefault: true}
		if entry, ok := raw[name]; ok {
			decoded, err := decodeRolePolicy(entry)
			if err != nil {
				continue
			}
			policy = decoded
		}
		value := base
		if !policy.UseDefault {
			value = policy.Value
		}
		values = append(values, value)
		priorities[policy.Priority] = append(priorities[policy.Priority], value)
	}

	if len(values) == 0 {
		values = []any{base}
	}

	// The upstream implementation lets the highest priority win: a policy
	// with priority two overrides the ones with priority one, which override
	// the policies without a priority.
	if len(priorities[2]) > 0 {
		values = priorities[2]
	} else if len(priorities[1]) > 0 {
		values = priorities[1]
	}

	return aggregatePolicy(name, values, p.maxFileSizeMb)
}

// decodeRolePolicy reads the priority shape of a role policy.
func decodeRolePolicy(entry any) (rolePolicy, error) {
	switch v := entry.(type) {
	case map[string]any:
		var policy rolePolicy
		raw, err := json.Marshal(v)
		if err != nil {
			return rolePolicy{}, err
		}
		if err := json.Unmarshal(raw, &policy); err != nil {
			return rolePolicy{}, err
		}
		return policy, nil
	default:
		return rolePolicy{}, fmt.Errorf("user: unsupported role policy %T", entry)
	}
}

// aggregatePolicy combines the values of one policy.
//
// The aggregations mirror the ones of the upstream getUserPolicies.
func aggregatePolicy(name string, values []any, maxFileSizeMb float64) any {
	switch name {
	case "chatAvailability":
		for _, value := range values {
			if policy, ok := value.(string); ok && policy == "available" {
				return "available"
			}
		}
		for _, value := range values {
			if policy, ok := value.(string); ok && policy == "readonly" {
				return "readonly"
			}
		}
		return "unavailable"
	case "uploadableFileTypes":
		seen := map[string]bool{}
		out := []string{}
		for _, value := range values {
			list, ok := value.([]any)
			if !ok {
				continue
			}
			for _, item := range list {
				text, ok := item.(string)
				if !ok {
					continue
				}
				if text == "" || seen[text] {
					continue
				}
				seen[text] = true
				out = append(out, text)
			}
		}
		return out
	case "maxFileSizeMb":
		return minFloat(maxFileSizeMb, maxFloat(values))
	case "mentionLimit", "inviteLimit", "inviteLimitCycle", "inviteExpirationTime",
		"driveCapacityMb", "pinLimit", "antennaLimit", "wordMuteLimit",
		"webhookLimit", "clipLimit", "noteEachClipsLimit",
		"userListLimit", "userEachUserListsLimit",
		"rateLimitFactor", "avatarDecorationLimit",
		"noteDraftLimit", "scheduledNoteLimit",
		"noteLotteryLimit", "noteLotteryMaxDuration", "noteLotteryMaxWinners",
		"noteLotteryMinAccountAge":
		return maxFloat(values)
	default:
		for _, value := range values {
			if b, ok := value.(bool); ok && b {
				return true
			}
		}
		return false
	}
}

// maxFloat returns the largest number of the values.
func maxFloat(values []any) float64 {
	out := 0.0
	for _, value := range values {
		f, ok := policyNumber(value)
		if ok && f > out {
			out = f
		}
	}
	return out
}

// policyNumber reads a number of a policy.
func policyNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// minFloat returns the smaller of the two numbers.
func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
