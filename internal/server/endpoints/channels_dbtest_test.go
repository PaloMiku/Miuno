//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

//go:embed testdata/sql/channels_dbtest_test/anEndpointAccount-01.sql
var sqlFixturechannelsdbtesttestanEndpointAccount01 string

//go:embed testdata/sql/channels_dbtest_test/anEndpointChannel-01.sql
var sqlFixturechannelsdbtesttestanEndpointChannel01 string

//go:embed testdata/sql/channels_dbtest_test/TestAReadCallMarksTheChannelRead-01.sql
var sqlFixturechannelsdbtesttestTestAReadCallMarksTheChannelRead01 string

//go:embed testdata/sql/channels_dbtest_test/TestAReadCallKeepsTheOlderMarker-01.sql
var sqlFixturechannelsdbtesttestTestAReadCallKeepsTheOlderMarker01 string

//go:embed testdata/sql/channels_dbtest_test/anEndpointNote-01.sql
var sqlFixturechannelsdbtesttestanEndpointNote01 string

//go:embed testdata/sql/channels_dbtest_test/aThreadReply-01.sql
var sqlFixturechannelsdbtesttestaThreadReply01 string

//go:embed testdata/sql/channels_dbtest_test/TestTheTimelineOfAChannelFiltersByHashtagAndFile-01.sql
var sqlFixturechannelsdbtesttestTestTheTimelineOfAChannelFiltersByHashtagAndFile01 string

//go:embed testdata/sql/channels_dbtest_test/TestTheChannelListsPaginateToAnEmptyPage-01.sql
var sqlFixturechannelsdbtesttestTestTheChannelListsPaginateToAnEmptyPage01 string

// anAccount writes an account down and answers with it.
func anEndpointAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestanEndpointAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := sqlc.New(pool).UserOfID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return &account
}

// aChannel writes a channel down and answers with it.
func anEndpointChannel(t *testing.T, ctx context.Context, pool *db.Pool, owner *sqlc.User, name string) *sqlc.Channel {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestanEndpointChannel01, id, owner.ID, name); err != nil {
		t.Fatalf("write the channel %s: %v", name, err)
	}

	found, err := channel.NewService(pool, sqlc.New(pool), &config.Config{}, nil).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the channel %s: %v", name, err)
	}
	if found == nil {
		t.Fatalf("the channel %s is not there", name)
	}
	return found
}

// aReadCall reads the channel as the caller.
func aReadCall(ctx context.Context, deps *api.Deps, caller *sqlc.User, channelID string) (any, error) {
	return channelsRead(ctx, &api.Request{
		Params: api.Params{"channelId": channelID},
		User:   &api.User{ID: caller.ID},
		Deps:   deps,
	})
}

// TestAReadCallMarksTheChannelRead checks that the marker of the read call
// is written, so that the channel no longer holds an unread note for the
// account that read it.
func TestAReadCallMarksTheChannelRead(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "reader")
	favorite := anEndpointChannel(t, ctx, pool, alice, "read me")
	favorite.LastNotedAt = sqlc.At(time.Now().Add(-time.Minute))
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestTestAReadCallMarksTheChannelRead01,
		favorite.LastNotedAt, favorite.ID); err != nil {
		t.Fatalf("write the last note of the channel: %v", err)
	}

	deps := &api.Deps{Pool: pool, Queries: queries, Config: &config.Config{}, Users: user.NewService(pool, queries, &config.Config{}), Channels: channel.NewService(pool, queries, &config.Config{}, nil)}

	if _, err := aReadCall(ctx, deps, alice, favorite.ID); err != nil {
		t.Fatalf("read the channel: %v", err)
	}

	unread, err := queries.ChannelUnreadFollowingExists(ctx, alice.ID)
	if err != nil {
		t.Fatalf("read the unread channels: %v", err)
	}
	if unread {
		t.Fatal("the channel is unread although the call read it")
	}
}

// TestAReadCallKeepsTheOlderMarker checks that reading a channel cannot
// make the account unread a note it already saw.
func TestAReadCallKeepsTheOlderMarker(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "older")
	read := anEndpointChannel(t, ctx, pool, alice, "older marker")
	future := time.Now().Add(time.Minute).Truncate(time.Microsecond)

	if err := queries.ChannelReadUpsert(ctx, sqlc.ChannelReadUpsertParams{
		ID:         mid.AID(time.Now()),
		UserID:     alice.ID,
		ChannelID:  read.ID,
		LastReadAt: sqlc.At(future),
	}); err != nil {
		t.Fatalf("write the first marker: %v", err)
	}

	deps := &api.Deps{Pool: pool, Queries: queries, Config: &config.Config{}, Users: user.NewService(pool, queries, &config.Config{}), Channels: channel.NewService(pool, queries, &config.Config{}, nil)}
	if _, err := aReadCall(ctx, deps, alice, read.ID); err != nil {
		t.Fatalf("read the channel: %v", err)
	}

	var got time.Time
	if err := pool.QueryRow(ctx, sqlFixturechannelsdbtesttestTestAReadCallKeepsTheOlderMarker01,
		alice.ID, read.ID).Scan(&got); err != nil {
		t.Fatalf("read the marker: %v", err)
	}
	if got.UnixMicro() != future.UnixMicro() {
		t.Fatalf("the marker is %s, want it to stay at %s", got, future)
	}
}

// TestAReadCallNeedsACaller checks that the read marker belongs to an
// account and not to a visitor.
func TestAReadCallNeedsACaller(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anEndpointAccount(t, ctx, pool, "visitor")
	read := anEndpointChannel(t, ctx, pool, alice, "visitor marker")

	_, err := channelsRead(ctx, &api.Request{
		Params: api.Params{"channelId": read.ID},
		Deps:   &api.Deps{Pool: pool, Queries: sqlc.New(pool), Config: &config.Config{}},
	})
	if err == nil {
		t.Fatal("the visitor read the channel")
	}

	apiError, ok := err.(*apierr.APIError)
	if !ok || apiError.HTTPStatusCode != http.StatusUnauthorized {
		t.Fatalf("the failure is %v, want the one that asks for credentials", err)
	}
}

// anEndpointNote writes a note of the channel down and answers with it.
func anEndpointNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, channelID, visibility string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestanEndpointNote01, id, author.ID, visibility, channelID); err != nil {
		t.Fatalf("write the note: %v", err)
	}
	return id
}

// aThreadReply writes a reply of the thread down and answers with it.
func aThreadReply(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, channelID, rootID string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestaThreadReply01, id, author.ID, channelID, rootID); err != nil {
		t.Fatalf("write the reply: %v", err)
	}
	return id
}

// channelDeps holds the services an endpoint of the channels needs.
func channelDeps(pool *db.Pool, queries *sqlc.Queries) *api.Deps {
	cfg := &config.Config{}
	notes := note.NewService(pool, queries, cfg)
	return &api.Deps{
		Pool:     pool,
		Queries:  queries,
		Config:   cfg,
		Users:    user.NewService(pool, queries, cfg),
		Channels: channel.NewService(pool, queries, cfg, notes),
		Notes:    notes,
	}
}

// anUpdateCall changes the channel as the caller.
func anUpdateCall(ctx context.Context, deps *api.Deps, caller *sqlc.User, params api.Params) (any, error) {
	return channelsUpdate(ctx, &api.Request{
		Params: params,
		User:   &api.User{ID: caller.ID},
		Deps:   deps,
	})
}

// TestAnUpdateKeepsTheChannelSettings checks that the rules and the posting
// rule of a channel reach the row. The editor sends the whole form on every
// save, so a value that the endpoint drops is a value the owner cannot change.
func TestAnUpdateKeepsTheChannelSettings(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "owner")
	owned := anEndpointChannel(t, ctx, pool, alice, "settings")
	deps := channelDeps(pool, queries)

	if _, err := anUpdateCall(ctx, deps, alice, api.Params{
		"channelId":         owned.ID,
		"postingPermission": "members",
		"rules":             []any{"Be kind.", "No spam."},
	}); err != nil {
		t.Fatalf("update the channel: %v", err)
	}

	updated, err := queries.ChannelOfIDAny(ctx, owned.ID)
	if err != nil {
		t.Fatalf("read the channel: %v", err)
	}
	if updated.PostingPermission != channel.PostingPermissionMembers {
		t.Fatalf("the posting permission is %q, want %q", updated.PostingPermission, channel.PostingPermissionMembers)
	}
	if len(updated.Rules) != 2 || updated.Rules[0] != "Be kind." || updated.Rules[1] != "No spam." {
		t.Fatalf("the rules are %v", updated.Rules)
	}
}

// TestAnUpdatePinsOnlyTheNotesOfTheChannel checks that a pin cannot publish a
// note of another channel or a note that the visitors may not read.
func TestAnUpdatePinsOnlyTheNotesOfTheChannel(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "pinner")
	owned := anEndpointChannel(t, ctx, pool, alice, "pins")
	other := anEndpointChannel(t, ctx, pool, alice, "other pins")
	deps := channelDeps(pool, queries)

	ownNote := anEndpointNote(t, ctx, pool, alice, owned.ID, "public")
	otherNote := anEndpointNote(t, ctx, pool, alice, other.ID, "public")
	privateNote := anEndpointNote(t, ctx, pool, alice, owned.ID, "followers")

	if _, err := anUpdateCall(ctx, deps, alice, api.Params{
		"channelId":     owned.ID,
		"pinnedNoteIds": []any{otherNote},
	}); err == nil {
		t.Fatal("a note of another channel was pinned")
	}

	if _, err := anUpdateCall(ctx, deps, alice, api.Params{
		"channelId":     owned.ID,
		"pinnedNoteIds": []any{privateNote},
	}); err == nil {
		t.Fatal("a note the visitors may not read was pinned")
	}

	if _, err := anUpdateCall(ctx, deps, alice, api.Params{
		"channelId":     owned.ID,
		"pinnedNoteIds": []any{ownNote},
	}); err != nil {
		t.Fatalf("pin the note of the channel: %v", err)
	}

	updated, err := queries.ChannelOfIDAny(ctx, owned.ID)
	if err != nil {
		t.Fatalf("read the channel: %v", err)
	}
	if len(updated.PinnedNoteIDs) != 1 || updated.PinnedNoteIDs[0] != ownNote {
		t.Fatalf("the pinned notes are %v, want [%s]", updated.PinnedNoteIDs, ownNote)
	}
}

// TestAnUpdateRefusesTooManyPins checks the bound of the pinned list.
func TestAnUpdateRefusesTooManyPins(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "many pins")
	owned := anEndpointChannel(t, ctx, pool, alice, "many pins")
	deps := channelDeps(pool, queries)

	ids := make([]any, 0, channel.MaxPinnedNotes+1)
	for range channel.MaxPinnedNotes + 1 {
		ids = append(ids, mid.AID(time.Now()))
	}

	_, err := anUpdateCall(ctx, deps, alice, api.Params{
		"channelId":     owned.ID,
		"pinnedNoteIds": ids,
	})
	if err == nil {
		t.Fatal("a channel pinned more notes than the bound")
	}
	var apiError *apierr.APIError
	if !errors.As(err, &apiError) || apiError.HTTPStatusCode != http.StatusBadRequest {
		t.Fatalf("the failure is %v, want the one of a bad parameter", err)
	}
}

// anEndpointCall calls one of the channel endpoints as the caller.
func anEndpointCall(ctx context.Context, deps *api.Deps, caller *sqlc.User, params api.Params, handler func(context.Context, *api.Request) (any, error)) (any, error) {
	var user *api.User
	if caller != nil {
		user = &api.User{ID: caller.ID}
	}
	return handler(ctx, &api.Request{Params: params, User: user, Deps: deps})
}

// TestTheMembersOfAChannelKeepTheirRoles checks that the member page carries
// the role of every member in the order the accounts joined the channel.
func TestTheMembersOfAChannelKeepTheirRoles(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "member owner")
	bob := anEndpointAccount(t, ctx, pool, "bob")
	carol := anEndpointAccount(t, ctx, pool, "carol")
	owned := anEndpointChannel(t, ctx, pool, alice, "roles")
	deps := channelDeps(pool, queries)
	service := deps.Channels

	if err := service.Follow(ctx, bob.ID, owned.ID); err != nil {
		t.Fatalf("join the channel: %v", err)
	}
	if err := service.Follow(ctx, carol.ID, owned.ID); err != nil {
		t.Fatalf("join the channel: %v", err)
	}
	if err := service.SetMemberRole(ctx, owned, bob.ID, channel.RoleModerator); err != nil {
		t.Fatalf("appoint the moderator: %v", err)
	}

	raw, err := anEndpointCall(ctx, deps, nil, api.Params{"channelId": owned.ID}, channelsMembers)
	if err != nil {
		t.Fatalf("read the members: %v", err)
	}
	list, ok := raw.([]map[string]any)
	if !ok {
		t.Fatalf("the members are %T", raw)
	}
	if len(list) != 3 {
		t.Fatalf("the page holds %d members, want the owner and the two members", len(list))
	}
	if list[0]["role"] != channel.RoleOwner || list[1]["role"] != channel.RoleMember || list[2]["role"] != channel.RoleModerator {
		t.Fatalf("the roles are %v, %v and %v", list[0]["role"], list[1]["role"], list[2]["role"])
	}
	owner, _ := list[0]["user"].(map[string]any)
	first, _ := list[1]["user"].(map[string]any)
	second, _ := list[2]["user"].(map[string]any)
	if owner["id"] != alice.ID || first["id"] != carol.ID || second["id"] != bob.ID {
		t.Fatalf("the page holds %v, %v and %v", owner["id"], first["id"], second["id"])
	}

	// The packed channel carries the role of the caller, so a client does not
	// have to ask for the members to know whether it may moderate.
	packed, err := service.Pack(ctx, owned, channel.PackOptions{Me: bob})
	if err != nil {
		t.Fatalf("pack the channel for the moderator: %v", err)
	}
	if packed["isModerator"] != true {
		t.Fatalf("the packed channel does not name the moderator: %v", packed["isModerator"])
	}
	packed, err = service.Pack(ctx, owned, channel.PackOptions{Me: alice})
	if err != nil {
		t.Fatalf("pack the channel for the owner: %v", err)
	}
	if packed["isModerator"] != false {
		t.Fatalf("the owner is packed as a moderator: %v", packed["isModerator"])
	}
}

// TestOnlyTheOwnerAppointsAModerator checks that a member and a moderator may
// not hand out roles, and that the owner is not a membership row.
func TestOnlyTheOwnerAppointsAModerator(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "role owner")
	bob := anEndpointAccount(t, ctx, pool, "role bob")
	carol := anEndpointAccount(t, ctx, pool, "role carol")
	owned := anEndpointChannel(t, ctx, pool, alice, "role rules")
	deps := channelDeps(pool, queries)
	service := deps.Channels

	for _, member := range []*sqlc.User{bob, carol} {
		if err := service.Follow(ctx, member.ID, owned.ID); err != nil {
			t.Fatalf("join the channel: %v", err)
		}
	}
	if err := service.SetMemberRole(ctx, owned, bob.ID, channel.RoleModerator); err != nil {
		t.Fatalf("appoint the moderator: %v", err)
	}

	// A moderator manages the content and the members, not the roles.
	_, err := anEndpointCall(ctx, deps, bob, api.Params{
		"channelId": owned.ID,
		"userId":    carol.ID,
		"role":      channel.RoleModerator,
	}, channelsMemberUpdate)
	var apiError *apierr.APIError
	if !errors.As(err, &apiError) || apiError.Code != "ACCESS_DENIED" {
		t.Fatalf("a moderator appointed a moderator: %v", err)
	}

	// The owner may appoint one.
	if _, err := anEndpointCall(ctx, deps, alice, api.Params{
		"channelId": owned.ID,
		"userId":    carol.ID,
		"role":      channel.RoleModerator,
	}, channelsMemberUpdate); err != nil {
		t.Fatalf("the owner appointed a moderator: %v", err)
	}

	// The owner is the channel, not a role of a row.
	_, err = anEndpointCall(ctx, deps, alice, api.Params{
		"channelId": owned.ID,
		"userId":    alice.ID,
		"role":      channel.RoleModerator,
	}, channelsMemberUpdate)
	if !errors.As(err, &apiError) || apiError.Code != "CANNOT_CHANGE_OWNER" {
		t.Fatalf("the role of the owner changed: %v", err)
	}

	// An account that is not a member has no role to change.
	_, err = anEndpointCall(ctx, deps, alice, api.Params{
		"channelId": owned.ID,
		"userId":    mid.AID(time.Now()),
		"role":      channel.RoleModerator,
	}, channelsMemberUpdate)
	if !errors.As(err, &apiError) || apiError.Code != "NO_SUCH_MEMBER" {
		t.Fatalf("the role of a stranger changed: %v", err)
	}
}

// TestAModeratorKeepsTheMembers checks that a moderator removes a member but
// not another moderator, and that the owner keeps the moderators.
func TestAModeratorKeepsTheMembers(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "keep owner")
	bob := anEndpointAccount(t, ctx, pool, "keep bob")
	carol := anEndpointAccount(t, ctx, pool, "keep carol")
	dave := anEndpointAccount(t, ctx, pool, "keep dave")
	owned := anEndpointChannel(t, ctx, pool, alice, "keep members")
	deps := channelDeps(pool, queries)
	service := deps.Channels

	for _, member := range []*sqlc.User{bob, carol, dave} {
		if err := service.Follow(ctx, member.ID, owned.ID); err != nil {
			t.Fatalf("join the channel: %v", err)
		}
	}
	for _, moderator := range []*sqlc.User{bob, dave} {
		if err := service.SetMemberRole(ctx, owned, moderator.ID, channel.RoleModerator); err != nil {
			t.Fatalf("appoint the moderator: %v", err)
		}
	}

	// A moderator keeps the members.
	if _, err := anEndpointCall(ctx, deps, bob, api.Params{
		"channelId": owned.ID,
		"userId":    carol.ID,
	}, channelsMemberRemove); err != nil {
		t.Fatalf("the moderator removed a member: %v", err)
	}

	// A moderator does not remove another moderator.
	_, err := anEndpointCall(ctx, deps, bob, api.Params{
		"channelId": owned.ID,
		"userId":    dave.ID,
	}, channelsMemberRemove)
	var apiError *apierr.APIError
	if !errors.As(err, &apiError) || apiError.Code != "ACCESS_DENIED" {
		t.Fatalf("a moderator removed a moderator: %v", err)
	}

	// The owner removes a moderator, and the counter follows.
	if _, err := anEndpointCall(ctx, deps, alice, api.Params{
		"channelId": owned.ID,
		"userId":    dave.ID,
	}, channelsMemberRemove); err != nil {
		t.Fatalf("the owner removed a moderator: %v", err)
	}

	updated, err := queries.ChannelOfIDAny(ctx, owned.ID)
	if err != nil {
		t.Fatalf("read the channel: %v", err)
	}
	if updated.UsersCount != 1 {
		t.Fatalf("the member count is %d, want 1", updated.UsersCount)
	}

	// The owner may not be removed from the channel they own.
	_, err = anEndpointCall(ctx, deps, alice, api.Params{
		"channelId": owned.ID,
		"userId":    alice.ID,
	}, channelsMemberRemove)
	if !errors.As(err, &apiError) || apiError.Code != "CANNOT_CHANGE_OWNER" {
		t.Fatalf("the owner removed themselves: %v", err)
	}
}

// TestTheAuthorOfAThreadClosesIt checks that the author closes the thread,
// that a stranger may not, and that the flag reaches the row.
func TestTheAuthorOfAThreadClosesIt(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "thread owner")
	bob := anEndpointAccount(t, ctx, pool, "thread author")
	carol := anEndpointAccount(t, ctx, pool, "thread stranger")
	owned := anEndpointChannel(t, ctx, pool, alice, "thread close")
	deps := channelDeps(pool, queries)
	root := anEndpointNote(t, ctx, pool, bob, owned.ID, "public")
	aThreadReply(t, ctx, pool, carol, owned.ID, root)

	_, err := anEndpointCall(ctx, deps, carol, api.Params{
		"noteId": root,
		"closed": true,
	}, channelsThreadClose)
	var apiError *apierr.APIError
	if !errors.As(err, &apiError) || apiError.Code != "ACCESS_DENIED" {
		t.Fatalf("a stranger closed the thread: %v", err)
	}

	if _, err := anEndpointCall(ctx, deps, bob, api.Params{
		"noteId": root,
		"closed": true,
	}, channelsThreadClose); err != nil {
		t.Fatalf("the author closed the thread: %v", err)
	}

	updated, err := queries.NoteOfID(ctx, root)
	if err != nil {
		t.Fatalf("read the thread: %v", err)
	}
	if !updated.IsClosed {
		t.Fatal("the thread is open although it was closed")
	}
}

// TestTheAuthorChoosesTheAnswer checks that only the author of the question
// accepts a reply of the same thread, and that the answer can be cleared.
func TestTheAuthorChoosesTheAnswer(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "answer owner")
	bob := anEndpointAccount(t, ctx, pool, "answer author")
	carol := anEndpointAccount(t, ctx, pool, "answer replier")
	owned := anEndpointChannel(t, ctx, pool, alice, "answer channel")
	other := anEndpointChannel(t, ctx, pool, alice, "answer other")
	deps := channelDeps(pool, queries)
	root := anEndpointNote(t, ctx, pool, bob, owned.ID, "public")
	reply := aThreadReply(t, ctx, pool, carol, owned.ID, root)
	stranger := anEndpointNote(t, ctx, pool, carol, other.ID, "public")

	_, err := anEndpointCall(ctx, deps, carol, api.Params{
		"noteId":   root,
		"answerId": reply,
	}, channelsThreadAnswer)
	var apiError *apierr.APIError
	if !errors.As(err, &apiError) || apiError.Code != "ACCESS_DENIED" {
		t.Fatalf("a replier chose the answer: %v", err)
	}

	_, err = anEndpointCall(ctx, deps, bob, api.Params{
		"noteId":   root,
		"answerId": stranger,
	}, channelsThreadAnswer)
	if !errors.As(err, &apiError) || apiError.Code != "INVALID_PARAM" {
		t.Fatalf("a note of another channel was accepted: %v", err)
	}

	if _, err := anEndpointCall(ctx, deps, bob, api.Params{
		"noteId":   root,
		"answerId": reply,
	}, channelsThreadAnswer); err != nil {
		t.Fatalf("the author accepted the answer: %v", err)
	}

	updated, err := queries.NoteOfID(ctx, root)
	if err != nil {
		t.Fatalf("read the thread: %v", err)
	}
	if updated.AcceptedAnswerID == nil || *updated.AcceptedAnswerID != reply {
		t.Fatalf("the accepted answer is %v, want %q", updated.AcceptedAnswerID, reply)
	}

	if _, err := anEndpointCall(ctx, deps, bob, api.Params{
		"noteId": root,
	}, channelsThreadAnswer); err != nil {
		t.Fatalf("the author cleared the answer: %v", err)
	}

	updated, err = queries.NoteOfID(ctx, root)
	if err != nil {
		t.Fatalf("read the thread: %v", err)
	}
	if updated.AcceptedAnswerID != nil {
		t.Fatalf("the accepted answer is %v, want none", updated.AcceptedAnswerID)
	}
}

// TestTheTimelineOfAChannelFiltersByHashtagAndFile checks that the hashtag and
// the file narrow the page before it is cut, and that the two of them hold
// together.
func TestTheTimelineOfAChannelFiltersByHashtagAndFile(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "hashtag timeline")
	owned := anEndpointChannel(t, ctx, pool, alice, "hashtag timeline")
	service := channelDeps(pool, queries).Channels

	plain := mid.AID(time.Now())
	withFile := mid.AID(time.Now())
	other := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestTestTheTimelineOfAChannelFiltersByHashtagAndFile01,
		plain, withFile, other, alice.ID, owned.ID); err != nil {
		t.Fatalf("write the notes: %v", err)
	}

	news := "news"
	notes, err := service.Timeline(ctx, owned, alice, channel.TimelineOptions{Hashtag: &news, Limit: 10})
	if err != nil {
		t.Fatalf("read the timeline of the hashtag: %v", err)
	}
	if len(notes) != 2 {
		t.Fatalf("the timeline of the hashtag holds %v", notes)
	}

	notes, err = service.Timeline(ctx, owned, alice, channel.TimelineOptions{WithFiles: true, Limit: 10})
	if err != nil {
		t.Fatalf("read the timeline of the files: %v", err)
	}
	if len(notes) != 2 {
		t.Fatalf("the timeline of the files holds %v", notes)
	}

	notes, err = service.Timeline(ctx, owned, alice, channel.TimelineOptions{Hashtag: &news, WithFiles: true, Limit: 10})
	if err != nil {
		t.Fatalf("read the timeline of the hashtag and the files: %v", err)
	}
	if len(notes) != 1 || notes[0].ID != withFile {
		t.Fatalf("the timeline of the hashtag and the files holds %v", notes)
	}
}

// TestUnfollowingTwiceKeepsTheMemberCount checks that a repeated unfollow is
// not counted twice, so the member count describes the members that are there.
func TestUnfollowingTwiceKeepsTheMemberCount(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "member")
	followed := anEndpointChannel(t, ctx, pool, alice, "members")
	service := channel.NewService(pool, queries, &config.Config{}, nil)

	if err := service.Follow(ctx, alice.ID, followed.ID); err != nil {
		t.Fatalf("follow the channel: %v", err)
	}
	if err := service.Unfollow(ctx, alice.ID, followed.ID); err != nil {
		t.Fatalf("unfollow the channel: %v", err)
	}
	if err := service.Unfollow(ctx, alice.ID, followed.ID); err != nil {
		t.Fatalf("unfollow the channel twice: %v", err)
	}

	updated, err := queries.ChannelOfIDAny(ctx, followed.ID)
	if err != nil {
		t.Fatalf("read the channel: %v", err)
	}
	if updated.UsersCount != 0 {
		t.Fatalf("the member count is %d, want 0", updated.UsersCount)
	}
}

// TestTheChannelListsPaginateToAnEmptyPage reproduces the report of the
// channels that load forever: the client walks a list with the identifier of
// the last row it holds, and the page that follows the last row of the
// instance has to be empty. A list that answers with a row the page before
// already gave keeps the client asking forever, and one channel fills the
// page with copies of itself.
func TestTheChannelListsPaginateToAnEmptyPage(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "walker")
	solo := anEndpointChannel(t, ctx, pool, alice, "solo")
	noteID := anEndpointNote(t, ctx, pool, alice, solo.ID, "public")
	if _, err := pool.Exec(ctx, sqlFixturechannelsdbtesttestTestTheChannelListsPaginateToAnEmptyPage01, solo.ID); err != nil {
		t.Fatalf("write the last note of the channel: %v", err)
	}
	if err := channel.NewService(pool, queries, &config.Config{}, nil).Follow(ctx, alice.ID, solo.ID); err != nil {
		t.Fatalf("follow the channel: %v", err)
	}

	deps := channelDeps(pool, queries)
	caller := &api.User{ID: alice.ID}

	read := func(t *testing.T, handler func(context.Context, *api.Request) (any, error), params api.Params) []any {
		t.Helper()
		out, err := handler(ctx, &api.Request{Params: params, User: caller, Deps: deps})
		if err != nil {
			t.Fatalf("read the page %v: %v", params, err)
		}
		switch rows := out.(type) {
		case []any:
			return rows
		case []map[string]any:
			wrapped := make([]any, 0, len(rows))
			for _, row := range rows {
				wrapped = append(wrapped, row)
			}
			return wrapped
		default:
			t.Fatalf("the page holds %T, not a list of rows", out)
			return nil
		}
	}

	if featured := read(t, channelsFeatured, api.Params{}); len(featured) != 1 {
		t.Fatalf("featured holds %d channels, want 1", len(featured))
	}

	if followed := read(t, channelsFollowed, api.Params{"limit": float64(10)}); len(followed) != 1 {
		t.Fatalf("followed holds %d channels, want 1", len(followed))
	}
	if rest := read(t, channelsFollowed, api.Params{"limit": float64(30), "untilId": solo.ID}); len(rest) != 0 {
		t.Fatalf("the page after the last followed channel holds %d rows: the list walks in circles", len(rest))
	}

	if owned := read(t, channelsOwned, api.Params{"limit": float64(10)}); len(owned) != 1 {
		t.Fatalf("owned holds %d channels, want 1", len(owned))
	}
	if rest := read(t, channelsOwned, api.Params{"limit": float64(30), "untilId": solo.ID}); len(rest) != 0 {
		t.Fatalf("the page after the last owned channel holds %d rows: the list walks in circles", len(rest))
	}

	if found := read(t, channelsSearch, api.Params{"query": "solo", "type": "nameAndDescription", "limit": float64(10)}); len(found) != 1 {
		t.Fatalf("search holds %d channels, want 1", len(found))
	}
	if rest := read(t, channelsSearch, api.Params{"query": "solo", "type": "nameAndDescription", "limit": float64(30), "untilId": solo.ID}); len(rest) != 0 {
		t.Fatalf("the page after the last found channel holds %d rows: the list walks in circles", len(rest))
	}

	if notes := read(t, channelsTimeline, api.Params{"channelId": solo.ID, "limit": float64(5)}); len(notes) != 1 {
		t.Fatalf("the channel holds %d notes on the first page, want 1", len(notes))
	}
	if rest := read(t, channelsTimeline, api.Params{"channelId": solo.ID, "limit": float64(30), "untilId": noteID}); len(rest) != 0 {
		t.Fatalf("the page after the last note holds %d rows: the timeline walks in circles", len(rest))
	}
}

// TestTheOwnedChannelListWalksEveryRowOnce walks a list that holds more rows
// than one page, and checks that every row of it arrives exactly once: a
// client that walks a list twice reads the same channel twice.
func TestTheOwnedChannelListWalksEveryRowOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anEndpointAccount(t, ctx, pool, "collector")
	deps := channelDeps(pool, queries)
	caller := &api.User{ID: alice.ID}

	const total = 35
	ids := make([]string, 0, total)
	for i := 0; i < total; i++ {
		channel := anEndpointChannel(t, ctx, pool, alice, fmt.Sprintf("page %02d", i))
		ids = append(ids, channel.ID)
	}

	// The client of the channels page reads ten rows first and thirty after.
	page := make([]string, 0, total)
	params := api.Params{"limit": float64(10)}
	for {
		rows, err := channelsOwned(ctx, &api.Request{Params: params, User: caller, Deps: deps})
		if err != nil {
			t.Fatalf("read the page: %v", err)
		}
		list, ok := rows.([]any)
		if !ok {
			t.Fatalf("the page holds %T, not a list of rows", rows)
		}
		if len(list) == 0 {
			break
		}
		for _, row := range list {
			packed, ok := row.(map[string]any)
			if !ok {
				t.Fatalf("the page holds %T, not a channel", row)
			}
			id, _ := packed["id"].(string)
			page = append(page, id)
		}
		if len(page) > total {
			t.Fatalf("the list answered %d rows for %d channels: the pages walk in circles", len(page), total)
		}
		params = api.Params{"limit": float64(30), "untilId": page[len(page)-1]}
	}

	if len(page) != total {
		t.Fatalf("the pages hold %d rows, want %d", len(page), total)
	}
	seen := make(map[string]bool, total)
	for _, id := range page {
		if seen[id] {
			t.Fatalf("the channel %s arrives twice: the pages overlap", id)
		}
		seen[id] = true
	}
}
