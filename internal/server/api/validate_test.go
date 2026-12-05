/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api_test

import (
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestUpdateMuteWordsParams(t *testing.T) {
	for _, name := range []string{"mutedWords", "hardMutedWords"} {
		t.Run(name, func(t *testing.T) {
			words := []any{"/spoiler/i", []any{"plot", "twist"}}
			if err := api.ValidateParams("i/update", api.Params{name: words}); err != nil {
				t.Fatalf("valid mute words rejected: %v", err)
			}
			if err := api.ValidateParams("i/update", api.Params{name: "spoiler"}); err == nil {
				t.Fatal("mute words accepted as a string")
			}
		})
	}
}

func TestLotteryNoteParametersDescribeAndValidateNestedSettings(t *testing.T) {
	validLottery := map[string]any{
		"endsAt":      float64(1_900_000_000_000),
		"winnerCount": float64(2),
	}
	if err := api.ValidateParams("notes/create", api.Params{"lottery": validLottery}); err != nil {
		t.Fatalf("valid lottery settings rejected: %v", err)
	}

	if err := api.ValidateParams("notes/create", api.Params{"lottery": map[string]any{"endsAt": float64(1_900_000_000_000)}}); err == nil || !strings.Contains(err.Error(), "lottery.winnerCount is required") {
		t.Fatalf("lottery without winnerCount error is %v", err)
	}
	if err := api.ValidateParams("notes/create", api.Params{"lottery": "not an object"}); err == nil {
		t.Fatal("lottery settings accepted a string")
	}
}

// The upstream writes the default of a list or of a map as a literal of its own
// source, and the port reads it back as the value that the type of the parameter
// declares.
//
// A default read as a text is a default the port refuses the request of, because
// the rule of the type says list and the value is a text. Eight endpoints were
// written that way: the seven of the registry of the instance and the list of the
// emoji of the administration.
func TestListDefaultIsList(t *testing.T) {
	// The schema of v2/admin/emoji/list gives the keys of the sort the
	// value of a list of one text.
	params := api.Params{}

	if err := api.ValidateParams("v2/admin/emoji/list", params); err != nil {
		t.Fatalf("a request that leaves out a parameter the schema gives a value to is refused: %v", err)
	}

	sortKeys, ok := params["sortKeys"].([]any)
	if !ok {
		t.Fatalf("the default of the list is not a list: %T", params["sortKeys"])
	}
	if len(sortKeys) != 1 || sortKeys[0] != "-id" {
		t.Fatalf("the default of the list is not the one of the upstream: %v", sortKeys)
	}
}

// An empty list is the default of an empty list: the scope of the registry is the
// scopes a request asks for, and a request that asks for none of them asks for all
// of them.
func TestEmptyListDefaultIsEmptyList(t *testing.T) {
	// The schema of i/registry/get gives the scope of the registry the
	// value of an empty list.
	params := api.Params{"key": "a.key"}

	if err := api.ValidateParams("i/registry/get", params); err != nil {
		t.Fatalf("a request that leaves out a parameter the schema gives a value to is refused: %v", err)
	}

	scope, ok := params["scope"].([]any)
	if !ok {
		t.Fatalf("the default of the list is not a list: %T", params["scope"])
	}
	if len(scope) != 0 {
		t.Fatalf("the default of the list is not an empty list: %v", scope)
	}
}

// The dispatcher refuses a request that leaves out a parameter the schema
// requires, with the invalid parameter error and before the handler runs, as the
// upstream does.
//
// The endpoints of the port answered such a request with their own refusal until
// 2026-10-31; the rule applies since 2026-11-01.
func TestRequiredParameterIsRefused(t *testing.T) {
	// The schema of notes/show requires the identifier of the note.
	params := api.Params{}

	err := api.ValidateParams("notes/show", params)
	if err == nil {
		t.Fatal("a request that leaves out a parameter the schema requires is accepted")
	}
	if !strings.Contains(err.Error(), "noteId") {
		t.Fatalf("the refusal names the parameter that is missing: %v", err)
	}
}

// The upstream writes an endpoint that accepts one of several shapes of the
// request as the branches of an `anyOf`, and one branch is enough: the parameter
// of another branch is not missing.
//
// The schema of users/show names three of them, and the client sends one.
func TestOneAlternativeIsEnough(t *testing.T) {
	for _, params := range []api.Params{
		{"userId": "8f3w2bq1x9"},
		{"userIds": []any{"8f3w2bq1x9"}},
		{"username": "someone"},
	} {
		if err := api.ValidateParams("users/show", params); err != nil {
			t.Fatalf("a request that holds one of the alternatives is refused: %v", err)
		}
	}

	if err := api.ValidateParams("users/show", api.Params{}); err == nil {
		t.Fatal("a request that holds none of the alternatives is accepted")
	}
}

// The upstream validates with the defaults of the schema turned on, so a parameter
// that the schema requires and that it gives a value to is in the request once the
// default of it is applied.
func TestRequiredParameterWithDefaultIsAccepted(t *testing.T) {
	// The schema of i/registry/get requires the scope of the registry and
	// gives it the value of an empty list.
	params := api.Params{"key": "a.key"}

	if err := api.ValidateParams("i/registry/get", params); err != nil {
		t.Fatalf("a request that leaves out a parameter the schema gives a value to is refused: %v", err)
	}
}

// A parameter that the schema requires may still hold nothing, and a request that
// carries nothing in it is accepted.
func TestNullableRequiredParameterMayHoldNothing(t *testing.T) {
	// The schema of admin/roles/create requires the colour of the role and
	// says that it may hold nothing.
	params := api.Params{
		"name":                      "a role",
		"description":               "a role of the instance",
		"color":                     nil,
		"iconUrl":                   nil,
		"target":                    "manual",
		"condFormula":               map[string]any{},
		"isPublic":                  false,
		"isModerator":               false,
		"isAdministrator":           false,
		"asBadge":                   false,
		"canEditMembersByModerator": false,
		"displayOrder":              float64(0),
		"policies":                  map[string]any{},
	}

	if err := api.ValidateParams("admin/roles/create", params); err != nil {
		t.Fatalf("a required parameter that holds nothing is refused: %v", err)
	}
}

// The list of the parameters that a request has to carry is held to before the
// rules of the parameters themselves, the way the `ajv` of the upstream holds
// `required` before `properties`.
//
// A request that leaves out a parameter the schema requires and gives another
// parameter a value the schema refuses is refused for the one it leaves out.
func TestMissingParameterRefusedBeforeWrongOne(t *testing.T) {
	// The schema of charts/user/drive requires the span of the chart and
	// the account that it is the chart of, and the limit of it is a number.
	params := api.Params{
		"span":  "day",
		"limit": "many",
	}

	err := api.ValidateParams("charts/user/drive", params)
	if err == nil {
		t.Fatal("a request that breaks a rule of the schema is accepted")
	}
	if !strings.Contains(err.Error(), "userId is required") {
		t.Fatalf("the refusal names the parameter that is missing and not the one that is wrong: %v", err)
	}
}

// A request of an endpoint that the instance does not serve is left alone: there
// is no schema to hold it with.
func TestUnknownEndpointRequestIsLeftAlone(t *testing.T) {
	if err := api.ValidateParams("no/such/endpoint", api.Params{"anything": "at all"}); err != nil {
		t.Fatalf("a request of an endpoint that the registry does not know is refused: %v", err)
	}
}
