/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package policy holds the policies of the roles and of the instance.
//
// The upstream backend keeps the default policies in the RoleService and the
// policies of the instance in the meta table. The port keeps the defaults
// here, so that the meta domain may read the policies of the instance
// without knowing the role domain.
package policy

import (
	"encoding/json"
	"fmt"
)

// Default holds the policies a user has without any role.
//
// The values mirror the DEFAULT_POLICIES constant of the upstream RoleService
// (packages/backend/src/core/RoleService.ts).
var Default = map[string]any{
	"gtlAvailable":               true,
	"ltlAvailable":               true,
	"canPublicNote":              true,
	"mentionLimit":               20,
	"canInvite":                  false,
	"inviteLimit":                0,
	"inviteLimitCycle":           60 * 24 * 7,
	"inviteExpirationTime":       0,
	"canManageCustomEmojis":      false,
	"canManageAvatarDecorations": false,
	"canSearchNotes":             false,
	"canSearchUsers":             true,
	"canUseTranslator":           true,
	"canHideAds":                 false,
	"canCreateChannel":           true,
	"driveCapacityMb":            100,
	"maxFileSizeMb":              30,
	"alwaysMarkNsfw":             false,
	"canUpdateBioMedia":          true,
	"pinLimit":                   5,
	"antennaLimit":               5,
	"wordMuteLimit":              200,
	"webhookLimit":               3,
	"clipLimit":                  10,
	"noteEachClipsLimit":         200,
	"rateLimitFactor":            1,
	"avatarDecorationLimit":      1,
	"canImportAntennas":          false,
	"canImportBlocking":          false,
	"canImportFollowing":         false,
	"canImportMuting":            false,
	"canImportUserLists":         false,
	"chatAvailability":           "available",
	"userListLimit":              10,
	"userEachUserListsLimit":     50,

	"uploadableFileTypes": []string{
		"text/*",
		"application/json",
		"image/*",
		"video/*",
		"audio/*",
	},
	"noteDraftLimit":           10,
	"scheduledNoteLimit":       1,
	"watermarkAvailable":       true,
	"canPublishToMarket":       false,
	"canInstallFromMarket":     true,
	"canCreateNoteLottery":     true,
	"noteLotteryLimit":         5,
	"noteLotteryMaxDuration":   30 * 24 * 60 * 60,
	"noteLotteryMaxWinners":    100,
	"noteLotteryMinAccountAge": 7 * 24 * 60 * 60,

	// The policy is not one of the upstream TypeScript, which has no
	// translator that is paid by the token: it is the guard of the instance
	// against a user who translates the timeline through a service of a
	// language model. It is false by default and it is separate from
	// canUseTranslator, so that an instance that lets everybody translate a
	// note with a free service lets nobody spend the budget of the model.
	"canUseAiTranslate": false,

	// The summary of a note is paid by the token of the model as well, and
	// the policy of it is kept apart from the translation so that a role may
	// allow one of the two features and refuse the other.
	"canUseAiSummary": false,
}

// Names lists every policy, in the order of the upstream type.
var Names = []string{
	"gtlAvailable",
	"ltlAvailable",
	"canPublicNote",
	"mentionLimit",
	"canInvite",
	"inviteLimit",
	"inviteLimitCycle",
	"inviteExpirationTime",
	"canManageCustomEmojis",
	"canManageAvatarDecorations",
	"canSearchNotes",
	"canSearchUsers",
	"canUseTranslator",
	"canHideAds",
	"canCreateChannel",
	"driveCapacityMb",
	"maxFileSizeMb",
	"alwaysMarkNsfw",
	"canUpdateBioMedia",
	"pinLimit",
	"antennaLimit",
	"wordMuteLimit",
	"webhookLimit",
	"clipLimit",
	"noteEachClipsLimit",
	"userListLimit",
	"userEachUserListsLimit",
	"rateLimitFactor",
	"avatarDecorationLimit",
	"canImportAntennas",
	"canImportBlocking",
	"canImportFollowing",
	"canImportMuting",
	"canImportUserLists",
	"chatAvailability",
	"uploadableFileTypes",
	"noteDraftLimit",
	"scheduledNoteLimit",
	"watermarkAvailable",
	"canPublishToMarket",
	"canInstallFromMarket",
	"canCreateNoteLottery",
	"noteLotteryLimit",
	"noteLotteryMaxDuration",
	"noteLotteryMaxWinners",
	"noteLotteryMinAccountAge",
	// The policy of this port comes after the ones of the upstream type, so
	// that the order of the upstream list is kept.
	"canUseAiTranslate",
	"canUseAiSummary",
}

// Merge returns the policies of the instance.
//
// The upstream backend publishes the default policies with the policies of
// the instance laid over them, without the roles of a user. The values of the
// instance may be wrapped in the priority shape of a role, so the wrapper is
// taken off.
func Merge(instancePolicies json.RawMessage) (map[string]any, error) {
	out, err := normalise(Default)
	if err != nil {
		return nil, err
	}

	if len(instancePolicies) == 0 {
		return out, nil
	}

	var overrides map[string]any
	if err := json.Unmarshal(instancePolicies, &overrides); err != nil {
		// The column holds the policies of the instance, so a value that
		// cannot be read is ignored, the way the upstream backend ignores a
		// policy it cannot read.
		return out, nil
	}

	for name, value := range overrides {
		if _, supported := Default[name]; supported {
			out[name] = Unwrap(value)
		}
	}
	return out, nil
}

// Filter drops policy values the instance does not support.
func Filter(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for name, value := range values {
		if _, supported := Default[name]; supported {
			out[name] = value
		}
	}
	return out
}

// Unwrap takes the priority shape of a role policy off a value.
func Unwrap(value any) any {
	obj, ok := value.(map[string]any)
	if !ok {
		return value
	}
	if inner, ok := obj["value"]; ok {
		return inner
	}
	return value
}

// normalise converts the default policies into the plain shape of the values
// that are read from the database.
func normalise(policies map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(policies)
	if err != nil {
		return nil, fmt.Errorf("policy: read the default policies: %w", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("policy: read the default policies: %w", err)
	}
	return out, nil
}
