/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package pagination_test

import (
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/pagination"
)

// The rules of the pagination are the ones of the upstream QueryService
// (packages/backend/src/core/QueryService.ts), and every list of the port
// follows them. These tests hold the rules down, because a list that walks
// the wrong way shows the wrong notes to the clients of the instance, and a
// list that holds the wrong end shows a page that is not a page.

// The identifiers of the rows of a list are the ends of the list.
//
// The upstream backend looks at the identifiers first and at the moments only
// when it finds no identifier at all, so a client that names an identifier
// and a moment gets the list the identifier describes.
func TestTheIdentifierWinsOverTheMoment(t *testing.T) {
	since := "since-id"
	until := "until-id"
	moment := time.Date(2026, time.November, 6, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name       string
		params     pagination.Params
		wantSince  *string
		wantUntil  *string
		wantAscent bool
	}{
		{
			name:      "the identifier of the newest row and the moment of the oldest one",
			params:    pagination.Params{SinceID: &since, UntilDate: &moment},
			wantSince: &since,
			wantUntil: nil,
		},
		{
			name:      "the identifier of the oldest row and the moment of the newest one",
			params:    pagination.Params{UntilID: &until, SinceDate: &moment},
			wantSince: nil,
			wantUntil: &until,
		},
		{
			name:      "the identifier of the newest row and the moment of the newest one",
			params:    pagination.Params{SinceID: &since, SinceDate: &moment},
			wantSince: &since,
			wantUntil: nil,
		},
		{
			name:      "the identifier of the oldest row and the moment of the oldest one",
			params:    pagination.Params{UntilID: &until, UntilDate: &moment},
			wantSince: nil,
			wantUntil: &until,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bounds := pagination.Resolve(c.params)

			if !sameID(bounds.SinceID, c.wantSince) {
				t.Errorf("the newest row of the list: got %v, want %v", bounds.SinceID, c.wantSince)
			}
			if !sameID(bounds.UntilID, c.wantUntil) {
				t.Errorf("the oldest row of the list: got %v, want %v", bounds.UntilID, c.wantUntil)
			}
		})
	}
}

// A list that names the row it starts at and nothing that ends it walks up.
//
// Every other list walks down, which is the order the upstream backend gives
// to a list that names both ends, to a list that names the oldest row alone,
// and to a list that names neither end at all.
func TestTheListWalksUpOnlyWhenItNamesTheNewestRowAlone(t *testing.T) {
	since := "since-id"
	until := "until-id"
	moment := time.Date(2026, time.November, 6, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name       string
		params     pagination.Params
		wantAscent bool
	}{
		{
			name:       "the newest row alone",
			params:     pagination.Params{SinceID: &since},
			wantAscent: true,
		},
		{
			name:       "the newest row and the oldest one",
			params:     pagination.Params{SinceID: &since, UntilID: &until},
			wantAscent: false,
		},
		{
			name:       "the oldest row alone",
			params:     pagination.Params{UntilID: &until},
			wantAscent: false,
		},
		{
			name:       "no row at all",
			params:     pagination.Params{},
			wantAscent: false,
		},
		{
			name:       "the moment of the newest row alone",
			params:     pagination.Params{SinceDate: &moment},
			wantAscent: true,
		},
		{
			name:       "the moment of the newest row and the moment of the oldest one",
			params:     pagination.Params{SinceDate: &moment, UntilDate: &moment},
			wantAscent: false,
		},
		{
			name:       "the moment of the oldest row alone",
			params:     pagination.Params{UntilDate: &moment},
			wantAscent: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bounds := pagination.Resolve(c.params)
			if bounds.Ascending != c.wantAscent {
				t.Errorf("the list walks up: got %v, want %v", bounds.Ascending, c.wantAscent)
			}
		})
	}
}

// The moments of a list become the identifiers of the rows of the moment.
//
// The upstream backend compares the rows with the identifier of the row of
// the moment, which is what the moments are turned into here.
func TestTheMomentBecomesTheIdentifierOfTheRowOfIt(t *testing.T) {
	moment := time.Date(2026, time.November, 6, 12, 0, 0, 0, time.UTC)

	bounds := pagination.Resolve(pagination.Params{SinceDate: &moment})
	if bounds.SinceID == nil {
		t.Fatal("the newest row of the list: got nothing, want the identifier of the moment")
	}
	if len(*bounds.SinceID) == 0 {
		t.Error("the newest row of the list: got an empty identifier")
	}
}

// sameID answers whether two identifiers are the same one.
//
// A missing identifier and an empty one are not the same one, because a list
// that names no end at all and a list that names the empty end of it are two
// different lists.
func sameID(got, want *string) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}
