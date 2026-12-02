/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"fmt"
	"testing"
)

// TestPageOfFollowsLeavesTheExtraAccountOutOfThePage checks that the row the
// query reads beyond the size of the page only tells whether there is a next
// page.
//
// The cursor is the identifier of the relation of the last account of the
// page, because the query orders and filters the relations by that column.
func TestPageOfFollowsLeavesTheExtraAccountOutOfThePage(t *testing.T) {
	cases := []struct {
		name       string
		count      int
		wantCount  int
		wantCursor string
	}{
		{name: "no accounts", count: 0, wantCount: 0},
		{name: "a short page", count: 9, wantCount: 9},
		{name: "a full page", count: 10, wantCount: 10},
		{name: "a full page and one more", count: 11, wantCount: 10, wantCursor: "relation-9"},
		{name: "twelve accounts", count: 12, wantCount: 10, wantCursor: "relation-9"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			accounts := make([]followedAccount, 0, c.count)
			for i := 0; i < c.count; i++ {
				accounts = append(accounts, followedAccount{
					ID:         fmt.Sprintf("user-%d", i),
					RelationID: fmt.Sprintf("relation-%d", i),
				})
			}

			page, cursor := pageOfFollows(accounts)
			if len(page) != c.wantCount {
				t.Errorf("the page holds %d accounts, want %d", len(page), c.wantCount)
			}
			if cursor != c.wantCursor {
				t.Errorf("the cursor is %q, want %q", cursor, c.wantCursor)
			}
			for i, account := range page {
				if account.ID != fmt.Sprintf("user-%d", i) {
					t.Errorf("the account at %d is %q, want %q", i, account.ID, fmt.Sprintf("user-%d", i))
				}
			}
		})
	}
}
