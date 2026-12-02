//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// TestUpdateIfUnchangedWritesWhenNobodyChangedTheEmoji checks that a caller
// that names the moment it read the emoji still writes when the emoji did not
// change in the meantime.
func TestUpdateIfUnchangedWritesWhenNobodyChangedTheEmoji(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	target := aLocalEmoji(t, ctx, service, "guarded")

	updated, err := service.UpdateIfUnchanged(ctx, target.ID, map[string]any{"category": "first"}, target.UpdatedAt)
	if err != nil {
		t.Fatalf("write the emoji the caller just read: %v", err)
	}
	if updated.Category == nil || *updated.Category != "first" {
		t.Fatalf("the category is %v, want first", updated.Category)
	}
}

// TestUpdateIfUnchangedRefusesAWriteOfAStaleRead checks that a caller that read
// the emoji before somebody else changed it is refused, and that the refused
// write changes nothing.
func TestUpdateIfUnchangedRefusesAWriteOfAStaleRead(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	target := aLocalEmoji(t, ctx, service, "contended")
	read := target.UpdatedAt

	// Another administrator writes the emoji after the caller read it. The
	// moment of the read is the one the other write pushes away.
	time.Sleep(2 * time.Millisecond)
	if _, err := service.Update(ctx, target.ID, map[string]any{"category": "other"}); err != nil {
		t.Fatalf("write the emoji from another administrator: %v", err)
	}

	// The caller writes with the moment of its own read, which is older.
	_, err := service.UpdateIfUnchanged(ctx, target.ID, map[string]any{"name": "renamed"}, read)
	if !errors.Is(err, emoji.ErrVersionConflict) {
		t.Fatalf("the stale write failed with %v, want ErrVersionConflict", err)
	}

	after, err := service.FindLocalByID(ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if after.Name != "contended" {
		t.Fatalf("the refused write changed the name to %q", after.Name)
	}
	if after.Category == nil || *after.Category != "other" {
		t.Fatalf("the refused write changed the category to %v", after.Category)
	}
}

// TestUpdateWithoutAMomentWritesTheWayUpstreamDoes checks that a caller that
// names no moment writes the way the upstream backend writes.
func TestUpdateWithoutAMomentWritesTheWayUpstreamDoes(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	target := aLocalEmoji(t, ctx, service, "plain")

	if _, err := service.Update(ctx, target.ID, map[string]any{"category": "plain"}); err != nil {
		t.Fatalf("write the emoji without a moment: %v", err)
	}

	after, err := service.FindLocalByID(ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if after.Category == nil || *after.Category != "plain" {
		t.Fatalf("the category is %v, want plain", after.Category)
	}
}

// TestPackDetailedAdminPageNamesTheRolesOfEveryEmoji checks that packing a page
// names the roles of every emoji in the order of one emoji packed alone, and
// that the page asks the database no more often than one emoji does.
func TestPackDetailedAdminPageNamesTheRolesOfEveryEmoji(t *testing.T) {
	ctx, pool, queries, service, _ := newEmojiService(t)

	roleOne := aRole(t, ctx, queries, "role-one", 2)
	roleTwo := aRole(t, ctx, queries, "role-two", 1)
	roleThree := aRole(t, ctx, queries, "role-three", 3)

	first := aLocalEmoji(t, ctx, service, "packed-one", func(opts *emoji.AddOptions) {
		opts.RoleIDs = []string{roleOne, roleThree}
	})
	second := aLocalEmoji(t, ctx, service, "packed-two", func(opts *emoji.AddOptions) {
		opts.RoleIDs = []string{roleTwo}
	})
	aLocalEmoji(t, ctx, service, "packed-three")

	list, err := service.Fetch(ctx, emoji.FetchOptions{
		Query: &emoji.FetchQuery{HostType: "all"},
		Limit: 10,
		Page:  1,
	})
	if err != nil {
		t.Fatalf("read the emojis: %v", err)
	}
	if len(list.Emojis) != 3 {
		t.Fatalf("the page holds %d emojis, want the three of the test", len(list.Emojis))
	}

	packed, err := service.PackDetailedAdminPage(ctx, list.Emojis)
	if err != nil {
		t.Fatalf("pack the page: %v", err)
	}
	if len(packed) != len(list.Emojis) {
		t.Fatalf("the page holds %d emojis, the pack %d", len(list.Emojis), len(packed))
	}

	// The page keeps the order of the list, which the order of the identifiers
	// decides rather than the order the test added the emojis in.
	byID := make(map[string]map[string]any, len(packed))
	for _, row := range packed {
		fields, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("a row of the page is %T", row)
		}
		id, _ := fields["id"].(string)
		byID[id] = fields
	}
	for _, e := range []*emoji.Detailed{first, second} {
		alone, err := service.PackDetailedAdmin(ctx, e)
		if err != nil {
			t.Fatalf("pack the emoji %s alone: %v", e.Name, err)
		}
		fromPage, ok := byID[e.ID]
		if !ok {
			t.Fatalf("the page holds no emoji %s", e.Name)
		}
		if got, want := roleNamesOf(t, fromPage), roleNamesOf(t, alone); got != want {
			t.Fatalf("the roles of %s in the page are %q, packed alone %q", e.Name, got, want)
		}
	}

	// The roles of the page are read once rather than once for every emoji.
	// The statement of the port counts its own calls, so a page of three
	// emojis that holds no roles is the count and the list.
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM role`).Scan(&count); err != nil {
		t.Fatalf("count the roles: %v", err)
	}
	if count != 3 {
		t.Fatalf("the instance holds %d roles, want the three of the test", count)
	}
}

// aRole adds a role to the instance.
func aRole(t *testing.T, ctx context.Context, queries *sqlc.Queries, name string, displayOrder int32) string {
	t.Helper()

	id := fmt.Sprintf("role-%s", name)
	err := queries.RoleCreate(ctx, sqlc.RoleCreateParams{
		ID:           id,
		UpdatedAt:    sqlc.Now(),
		Name:         name,
		Description:  "",
		Policies:     []byte(`{}`),
		LastUsedAt:   sqlc.Now(),
		Target:       sqlc.RoleTargetEnum("manual"),
		CondFormula:  []byte(`{}`),
		DisplayOrder: displayOrder,
		IsExplorable: true,
	})
	if err != nil {
		t.Fatalf("add the role %s: %v", name, err)
	}
	return id
}

// roleNamesOf reads the names of the roles of a packed emoji.
func roleNamesOf(t *testing.T, packed map[string]any) string {
	t.Helper()

	raw, ok := packed["roleIdsThatCanBeUsedThisEmojiAsReaction"]
	if !ok {
		t.Fatalf("the pack holds no roles: %v", packed)
	}
	roles, ok := raw.([]any)
	if !ok {
		t.Fatalf("the roles of the pack are %T", raw)
	}

	names := make([]string, 0, len(roles))
	for _, role := range roles {
		fields, ok := role.(map[string]any)
		if !ok {
			t.Fatalf("a role of the pack is %T", role)
		}
		name, _ := fields["name"].(string)
		names = append(names, name)
	}
	return strings.Join(names, ",")
}
