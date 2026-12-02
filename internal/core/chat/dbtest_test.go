//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chat

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/notificationstore"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aProfile-01.sql
var sqlFixturedbtesttestaProfile01 string

//go:embed testdata/sql/dbtest_test/anEmoji-01.sql
var sqlFixturedbtesttestanEmoji01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// testConfig answers with the settings the services of a test read.
func testConfig() *config.Config {
	return &config.Config{
		URL:         "https://miuno.test",
		MaxFileSize: 50 * 1024 * 1024,
	}
}

// aService returns the service of the chat of the instance.
//
// The delay of the unread notice is closed, so that a test reads the markers
// rather than waits for a timer.
func aService(pool *db.Pool) *Service {
	cfg := testConfig()
	queries := sqlc.New(pool)
	users := user.NewService(pool, queries, cfg)
	notifications := notification.NewService(pool, queries, cfg)
	service := NewService(
		queries,
		cfg,
		users,
		following.NewService(pool, queries, cfg),
		blocking.NewService(pool, queries, cfg),
		nil,
		emoji.NewService(pool, queries),
		notifications,
		nil,
	)

	start := time.Now().Add(-time.Hour)
	var tick int64
	service.now = func() time.Time {
		tick++
		return start.Add(time.Duration(tick) * time.Millisecond)
	}
	service.after = func(time.Duration, func()) {}

	notification.SetChatInvitationPacker(pool, service)
	return service
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaProfile01, id); err != nil {
		t.Fatalf("write the profile of %s: %v", name, err)
	}
	account, err := user.NewService(pool, sqlc.New(pool), testConfig()).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// aText answers with a pointer to the text.
func aText(value string) *string {
	return &value
}

// packedText reads a text of a packed message.
func packedText(t *testing.T, value any) *string {
	t.Helper()

	text, ok := value.(*string)
	if !ok {
		t.Fatalf("the packed text is %#v", value)
	}
	return text
}

// follow writes the relation of a follower and a followee down.
func follow(t *testing.T, ctx context.Context, pool *db.Pool, follower, followee *sqlc.User) {
	t.Helper()

	err := sqlc.New(pool).FollowingCreate(ctx, sqlc.FollowingCreateParams{
		ID:          mid.AID(time.Now()),
		FollowerID:  follower.ID,
		FolloweeID:  followee.ID,
		WithReplies: false,
	})
	if err != nil {
		t.Fatalf("write the follow of %s to %s: %v", follower.ID, followee.ID, err)
	}
}

// approve writes the approval of one account for one other account.
func approve(t *testing.T, ctx context.Context, pool *db.Pool, userID, otherID string) {
	t.Helper()

	err := sqlc.New(pool).ChatApprovalCreate(ctx, sqlc.ChatApprovalCreateParams{
		ID:      mid.AID(time.Now()),
		UserID:  userID,
		OtherID: otherID,
	})
	if err != nil {
		t.Fatalf("write the approval of %s for %s: %v", userID, otherID, err)
	}
}

// block writes the block of one account on one other account.
func block(t *testing.T, ctx context.Context, pool *db.Pool, blocker, blockee *sqlc.User) {
	t.Helper()

	err := sqlc.New(pool).BlockingCreate(ctx, sqlc.BlockingCreateParams{
		ID:        mid.AID(time.Now()),
		BlockerID: blocker.ID,
		BlockeeID: blockee.ID,
	})
	if err != nil {
		t.Fatalf("write the block of %s on %s: %v", blocker.ID, blockee.ID, err)
	}
}

// mute writes the mute of one account on one other account.
func mute(t *testing.T, ctx context.Context, pool *db.Pool, muter, mutee *sqlc.User) {
	t.Helper()

	err := sqlc.New(pool).MutingCreate(ctx, sqlc.MutingCreateParams{
		ID:      mid.AID(time.Now()),
		MuterID: muter.ID,
		MuteeID: mutee.ID,
	})
	if err != nil {
		t.Fatalf("write the mute of %s on %s: %v", muter.ID, mutee.ID, err)
	}
}

// anEmoji writes a custom emoji down.
func anEmoji(t *testing.T, ctx context.Context, pool *db.Pool, name string) {
	t.Helper()

	_, err := pool.Exec(ctx, sqlFixturedbtesttestanEmoji01, mid.AID(time.Now()), name, "https://miuno.test/"+name+".png")
	if err != nil {
		t.Fatalf("write the emoji %s: %v", name, err)
	}
}

// TestMessageToUserChecksTheScopeAndKeepsTheApproval writes a conversation
// and checks the rules that open it.
func TestMessageToUserChecksTheScopeAndKeepsTheApproval(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	queries := sqlc.New(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	if _, err := service.CreateMessageToUser(ctx, alice, bob, aText("hello"), nil); !errors.Is(err, ErrCannotChat) {
		t.Fatalf("a message to a mutual conversation that is not there answered %v", err)
	}

	follow(t, ctx, pool, alice, bob)
	follow(t, ctx, pool, bob, alice)

	packed, err := service.CreateMessageToUser(ctx, alice, bob, aText("  hello  "), nil)
	if err != nil {
		t.Fatalf("write the message: %v", err)
	}
	if text := packedText(t, packed["text"]); text == nil || *text != "hello" {
		t.Fatalf("the message is %+v", packed)
	}
	if toUserID := packedText(t, packed["toUserId"]); toUserID == nil || *toUserID != bob.ID {
		t.Fatalf("the message is %+v", packed)
	}
	if packed["fromUserId"] != alice.ID {
		t.Fatalf("the message is %+v", packed)
	}
	if createdAt, ok := packed["createdAt"].(string); !ok || createdAt == "" {
		t.Fatalf("the message names no moment: %+v", packed)
	}

	approvals, err := queries.ChatApprovalsOfPair(ctx, sqlc.ChatApprovalsOfPairParams{
		Me:    alice.ID,
		Other: bob.ID,
	})
	if err != nil {
		t.Fatalf("read the approvals: %v", err)
	}
	if len(approvals) != 1 || approvals[0].UserID != alice.ID || approvals[0].OtherId != bob.ID {
		t.Fatalf("the approvals are %+v", approvals)
	}

	if !service.HasUnreadMessages(bob.ID) {
		t.Fatal("bob holds no unread message")
	}
	if service.HasUnreadMessages(alice.ID) {
		t.Fatal("alice holds the message she wrote as unread")
	}
	if read := service.GetUserReadStateMap(bob.ID, []string{alice.ID}); read[alice.ID] {
		t.Fatal("the conversation of bob is read")
	}

	service.ReadUserMessage(bob.ID, alice.ID)
	if service.HasUnreadMessages(bob.ID) {
		t.Fatal("the unread message of bob is still there")
	}
	if read := service.GetUserReadStateMap(bob.ID, []string{alice.ID}); !read[alice.ID] {
		t.Fatal("the conversation of bob is unread after it was read")
	}

	reply, err := service.CreateMessageToUser(ctx, bob, alice, aText("   "), nil)
	if err != nil {
		t.Fatalf("answer the message: %v", err)
	}
	if text := packedText(t, reply["text"]); text != nil {
		t.Fatalf("the whitespace of the answer was kept: %+v", reply["text"])
	}
	if !service.HasUnreadMessages(alice.ID) {
		t.Fatal("alice holds no unread answer")
	}

	service.ReadAllMessages(alice.ID)
	if service.HasUnreadMessages(alice.ID) {
		t.Fatal("alice holds an unread conversation after reading all")
	}
	if read := service.GetUserReadStateMap(alice.ID, []string{bob.ID}); read[bob.ID] {
		t.Fatal("the marker of the conversation was cleared by reading all, unlike the upstream service")
	}

	service.ReadUserMessage(alice.ID, bob.ID)
	if read := service.GetUserReadStateMap(alice.ID, []string{bob.ID}); !read[bob.ID] {
		t.Fatal("the conversation of alice is unread after it was read")
	}

	messages, err := service.UserTimeline(ctx, alice.ID, bob.ID, 10, nil, nil)
	if err != nil {
		t.Fatalf("read the timeline: %v", err)
	}
	if len(messages) != 2 || messages[0].FromUserId != bob.ID || messages[1].FromUserId != alice.ID {
		t.Fatalf("the timeline is %+v", messages)
	}

	if err := service.DeleteMessage(ctx, &messages[0]); err != nil {
		t.Fatalf("delete the answer: %v", err)
	}
	if found, err := service.FindMessage(ctx, messages[0].ID); err != nil || found != nil {
		t.Fatalf("the deleted message answered %+v, %v", found, err)
	}
}

// TestTheChatScopeNamesWhoMayWrite checks the four scopes of an account.
func TestTheChatScopeNamesWhoMayWrite(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	cases := []struct {
		name  string
		scope string
		want  bool
	}{
		{name: "everyone", scope: "everyone", want: true},
		{name: "none", scope: "none", want: false},
		{name: "followers", scope: "followers", want: false},
		{name: "following", scope: "following", want: false},
		{name: "mutual", scope: "mutual", want: false},
	}
	for _, test := range cases {
		bob.ChatScope = test.scope
		got, err := service.acceptsFrom(ctx, bob, alice)
		if err != nil {
			t.Fatalf("%s: read the scope: %v", test.name, err)
		}
		if got != test.want {
			t.Fatalf("%s: the scope answered %v, want %v", test.name, got, test.want)
		}
	}

	follow(t, ctx, pool, alice, bob)
	bob.ChatScope = "followers"
	if got, err := service.acceptsFrom(ctx, bob, alice); err != nil || !got {
		t.Fatalf("a follower was refused: %v, %v", got, err)
	}

	follow(t, ctx, pool, bob, alice)
	bob.ChatScope = "following"
	if got, err := service.acceptsFrom(ctx, bob, alice); err != nil || !got {
		t.Fatalf("a followee was refused: %v, %v", got, err)
	}
	bob.ChatScope = "mutual"
	if got, err := service.acceptsFrom(ctx, bob, alice); err != nil || !got {
		t.Fatalf("a mutual follow was refused: %v, %v", got, err)
	}
}

// TestAnApprovalOpensAClosedScopeAndABlockClosesIt checks the exception and
// the refusal of a one-to-one message.
func TestAnApprovalOpensAClosedScopeAndABlockClosesIt(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	bob.ChatScope = "none"

	if _, err := service.CreateMessageToUser(ctx, alice, bob, aText("hello"), nil); !errors.Is(err, ErrCannotChat) {
		t.Fatalf("a closed scope answered %v", err)
	}

	approve(t, ctx, pool, bob.ID, alice.ID)
	if _, err := service.CreateMessageToUser(ctx, alice, bob, aText("hello"), nil); err != nil {
		t.Fatalf("an approved message was refused: %v", err)
	}

	block(t, ctx, pool, bob, alice)
	if _, err := service.CreateMessageToUser(ctx, alice, bob, aText("again"), nil); !errors.Is(err, ErrBlocked) {
		t.Fatalf("a blocked message answered %v", err)
	}
	if _, err := service.CreateMessageToUser(ctx, alice, alice, aText("self"), nil); !errors.Is(err, ErrYourself) {
		t.Fatalf("a message to the caller answered %v", err)
	}
}

// TestARoomInvitesJoinsMutesAndLeaves checks the shape of a room and the
// markers of its members.
func TestARoomInvitesJoinsMutesAndLeaves(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	queries := sqlc.New(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	room, err := service.CreateRoom(ctx, alice, "the room", "the description")
	if err != nil {
		t.Fatalf("create the room: %v", err)
	}
	if room.Name != "the room" || room.Description != "the description" || room.OwnerId != alice.ID {
		t.Fatalf("the room is %+v", room)
	}

	name := "the renamed room"
	room, err = service.UpdateRoom(ctx, room, &name, nil)
	if err != nil {
		t.Fatalf("rename the room: %v", err)
	}
	if room.Name != name || room.Description != "the description" {
		t.Fatalf("the room after the rename is %+v", room)
	}
	if member, err := service.IsRoomMember(ctx, room, alice.ID); err != nil || !member {
		t.Fatalf("the owner is not a member: %v, %v", member, err)
	}

	if _, err := service.CreateInvitation(ctx, bob, room, carol.ID); !errors.Is(err, ErrNoSuchRoom) {
		t.Fatalf("a non-owner invited an account: %v", err)
	}

	invitation, err := service.CreateInvitation(ctx, alice, room, bob.ID)
	if err != nil {
		t.Fatalf("invite bob: %v", err)
	}
	if _, err := service.CreateInvitation(ctx, alice, room, bob.ID); !errors.Is(err, ErrAlreadyInvited) {
		t.Fatalf("a repeated invitation answered %v", err)
	}
	if allowed, err := service.HasPermissionToViewRoomInfo(ctx, bob.ID, room); err != nil || !allowed {
		t.Fatalf("an invited account may not read the room: %v, %v", allowed, err)
	}
	if allowed, err := service.HasPermissionToViewRoomInfo(ctx, carol.ID, room); err != nil || allowed {
		t.Fatalf("an account with no relation to the room may read it: %v, %v", allowed, err)
	}

	notifications, err := notificationstore.NewStore(pool, 0).Page(ctx, bob.ID, nil, nil, 10)
	if err != nil {
		t.Fatalf("read the notifications of bob: %v", err)
	}
	if len(notifications) != 1 || notifications[0].Type != "chatRoomInvitationReceived" || notifications[0].InvitationID != invitation.ID {
		t.Fatalf("the notifications of bob are %+v", notifications)
	}

	if err := service.JoinRoom(ctx, bob.ID, room.ID); err != nil {
		t.Fatalf("join bob: %v", err)
	}
	if found, err := service.FindInvitation(ctx, invitation.ID); err != nil || found != nil {
		t.Fatalf("the invitation after the join answered %+v, %v", found, err)
	}
	if member, err := service.IsRoomMember(ctx, room, bob.ID); err != nil || !member {
		t.Fatalf("bob is not a member: %v, %v", member, err)
	}
	count, err := queries.ChatRoomMembershipCount(ctx, room.ID)
	if err != nil {
		t.Fatalf("count the memberships: %v", err)
	}
	if count != 1 {
		t.Fatalf("the room holds %d memberships, want one for bob and none for the owner", count)
	}

	carolInvitation, err := service.CreateInvitation(ctx, alice, room, carol.ID)
	if err != nil {
		t.Fatalf("invite carol: %v", err)
	}
	if err := service.IgnoreInvitation(ctx, carol.ID, room.ID); err != nil {
		t.Fatalf("ignore the invitation of carol: %v", err)
	}
	received, err := service.ReceivedInvitations(ctx, carol.ID, 10, nil, nil)
	if err != nil {
		t.Fatalf("read the invitations of carol: %v", err)
	}
	if len(received) != 0 {
		t.Fatalf("the ignored invitations of carol are %+v", received)
	}
	if found, err := service.FindInvitation(ctx, carolInvitation.ID); err != nil || found == nil || !found.Ignored {
		t.Fatalf("the ignored invitation answered %+v, %v", found, err)
	}

	if _, err := service.CreateMessageToRoom(ctx, carol, room, aText("not a member"), nil); !errors.Is(err, ErrNotMember) {
		t.Fatalf("a non-member wrote to the room: %v", err)
	}
	if err := service.MuteRoom(ctx, bob.ID, room.ID, true); err != nil {
		t.Fatalf("mute the room for bob: %v", err)
	}
	if _, err := service.CreateMessageToRoom(ctx, alice, room, aText("muted"), nil); err != nil {
		t.Fatalf("write a muted room message: %v", err)
	}
	if service.HasUnreadMessages(bob.ID) {
		t.Fatal("a muted member holds an unread room message")
	}

	if err := service.MuteRoom(ctx, bob.ID, room.ID, false); err != nil {
		t.Fatalf("unmute the room for bob: %v", err)
	}
	if _, err := service.CreateMessageToRoom(ctx, alice, room, aText("unmuted"), nil); err != nil {
		t.Fatalf("write an unmuted room message: %v", err)
	}
	if read := service.GetRoomReadStateMap(bob.ID, []string{room.ID}); read[room.ID] {
		t.Fatal("the room of bob is read")
	}
	service.ReadRoomMessage(bob.ID, room.ID)
	if read := service.GetRoomReadStateMap(bob.ID, []string{room.ID}); !read[room.ID] {
		t.Fatal("the room of bob is unread after it was read")
	}

	if err := service.LeaveRoom(ctx, bob.ID, room.ID); err != nil {
		t.Fatalf("leave the room: %v", err)
	}
	if err := service.LeaveRoom(ctx, bob.ID, room.ID); !errors.Is(err, ErrNotMember) {
		t.Fatalf("leaving twice answered %v", err)
	}
	if err := service.DeleteRoom(ctx, room, alice); err != nil {
		t.Fatalf("delete the room: %v", err)
	}
	if found, err := service.FindRoom(ctx, room.ID); err != nil || found != nil {
		t.Fatalf("the deleted room answered %+v, %v", found, err)
	}
}

// TestHistoryAndSearchReadTheConversationsOfTheCaller checks the newest
// message of every conversation, the mute filter and the escaped search.
func TestHistoryAndSearchReadTheConversationsOfTheCaller(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")
	dave := anAccount(t, ctx, pool, "dave")
	bob.ChatScope = "everyone"
	carol.ChatScope = "everyone"
	dave.ChatScope = "everyone"

	for _, message := range []struct {
		to   *sqlc.User
		text string
	}{
		{to: bob, text: "older"},
		{to: bob, text: "newer"},
		{to: carol, text: "carol only"},
		{to: dave, text: "100% done"},
		{to: dave, text: "100x done"},
	} {
		if _, err := service.CreateMessageToUser(ctx, alice, message.to, aText(message.text), nil); err != nil {
			t.Fatalf("write %q: %v", message.text, err)
		}
	}
	if _, err := service.CreateMessageToUser(ctx, bob, carol, aText("between bob and carol"), nil); err != nil {
		t.Fatalf("write the message of bob and carol: %v", err)
	}

	history, err := service.UserHistory(ctx, alice.ID, 10)
	if err != nil {
		t.Fatalf("read the history: %v", err)
	}
	latest := make(map[string]string, len(history))
	for _, message := range history {
		other := message.FromUserId
		if other == alice.ID {
			other = *message.ToUserId
		}
		if other == bob.ID || other == carol.ID || other == dave.ID {
			latest[other] = *message.Text
		}
	}
	if len(history) != 3 || latest[bob.ID] != "newer" || latest[carol.ID] != "carol only" || latest[dave.ID] != "100x done" {
		t.Fatalf("the history is %+v", latest)
	}

	mute(t, ctx, pool, alice, bob)
	history, err = service.UserHistory(ctx, alice.ID, 10)
	if err != nil {
		t.Fatalf("read the muted history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("the muted history holds %d conversations", len(history))
	}
	for _, message := range history {
		if message.FromUserId == bob.ID || (message.ToUserId != nil && *message.ToUserId == bob.ID) {
			t.Fatalf("the history still holds bob: %+v", message)
		}
	}

	found, err := service.SearchMessages(ctx, alice.ID, "%", 10, nil, nil)
	if err != nil {
		t.Fatalf("search the percent: %v", err)
	}
	if len(found) != 1 || found[0].Text == nil || *found[0].Text != "100% done" {
		t.Fatalf("the percent matched %+v", found)
	}

	found, err = service.SearchMessages(ctx, alice.ID, "newer", 10, &bob.ID, nil)
	if err != nil {
		t.Fatalf("search the conversation: %v", err)
	}
	if len(found) != 1 || found[0].Text == nil || *found[0].Text != "newer" {
		t.Fatalf("the conversation search matched %+v", found)
	}

	room, err := service.CreateRoom(ctx, alice, "history room", "")
	if err != nil {
		t.Fatalf("create the room: %v", err)
	}
	invitation, err := service.CreateInvitation(ctx, alice, room, carol.ID)
	if err != nil {
		t.Fatalf("invite carol: %v", err)
	}
	if err := service.JoinRoom(ctx, carol.ID, room.ID); err != nil {
		t.Fatalf("join carol: %v", err)
	}
	if _, err := service.CreateMessageToRoom(ctx, alice, room, aText("the room message"), nil); err != nil {
		t.Fatalf("write the room message: %v", err)
	}
	if _, err := service.CreateMessageToRoom(ctx, carol, room, aText("the latest room message"), nil); err != nil {
		t.Fatalf("write the latest room message: %v", err)
	}
	if invitation == nil {
		t.Fatal("the invitation is missing")
	}

	rooms, err := service.RoomHistory(ctx, alice.ID, 10)
	if err != nil {
		t.Fatalf("read the room history: %v", err)
	}
	if len(rooms) != 1 || rooms[0].Text == nil || *rooms[0].Text != "the latest room message" {
		t.Fatalf("the room history is %+v", rooms)
	}

	found, err = service.SearchMessages(ctx, carol.ID, "room message", 10, nil, &room.ID)
	if err != nil {
		t.Fatalf("search the room: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("the room search matched %+v", found)
	}
}

// TestReactionsFollowTheAccessOfTheMessage checks reactions of a one-to-one
// conversation and of a room.
func TestReactionsFollowTheAccessOfTheMessage(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")
	bob.ChatScope = "everyone"
	carol.ChatScope = "everyone"
	anEmoji(t, ctx, pool, "blob")

	message, err := service.CreateMessageToUser(ctx, alice, bob, aText("react to this"), nil)
	if err != nil {
		t.Fatalf("write the message: %v", err)
	}
	messageID := message["id"].(string)

	if err := service.React(ctx, messageID, alice.ID, "❤️"); !errors.Is(err, ErrMessageAccess) {
		t.Fatalf("the sender reacted to her own message: %v", err)
	}
	if err := service.React(ctx, messageID, carol.ID, "❤️"); !errors.Is(err, ErrMessageAccess) {
		t.Fatalf("an outsider reacted to the message: %v", err)
	}
	if err := service.React(ctx, messageID, bob.ID, "not an emoji"); !errors.Is(err, ErrInvalidEmoji) {
		t.Fatalf("an invalid reaction answered %v", err)
	}
	if err := service.React(ctx, messageID, bob.ID, ":missing:"); !errors.Is(err, ErrNoSuchEmoji) {
		t.Fatalf("an unknown custom emoji answered %v", err)
	}

	if err := service.React(ctx, messageID, bob.ID, "❤️"); err != nil {
		t.Fatalf("react with a unicode emoji: %v", err)
	}
	reacted, err := service.FindMessage(ctx, messageID)
	if err != nil {
		t.Fatalf("read the reacted message: %v", err)
	}
	if len(reacted.Reactions) != 1 || reacted.Reactions[0] != bob.ID+"/❤" {
		t.Fatalf("the reactions are %+v", reacted.Reactions)
	}
	if err := service.Unreact(ctx, messageID, bob.ID, "❤️"); err != nil {
		t.Fatalf("unreact the unicode emoji: %v", err)
	}

	if err := service.React(ctx, messageID, bob.ID, ":blob:"); err != nil {
		t.Fatalf("react with a custom emoji: %v", err)
	}
	reacted, err = service.FindMessage(ctx, messageID)
	if err != nil {
		t.Fatalf("read the custom reaction: %v", err)
	}
	if len(reacted.Reactions) != 1 || reacted.Reactions[0] != bob.ID+"/:blob:" {
		t.Fatalf("the custom reactions are %+v", reacted.Reactions)
	}
	if err := service.Unreact(ctx, messageID, bob.ID, ":blob:"); err != nil {
		t.Fatalf("unreact the custom emoji: %v", err)
	}
	reacted, err = service.FindMessage(ctx, messageID)
	if err != nil {
		t.Fatalf("read the message after the unreact: %v", err)
	}
	if len(reacted.Reactions) != 0 {
		t.Fatalf("the reactions after the unreact are %+v", reacted.Reactions)
	}

	room, err := service.CreateRoom(ctx, alice, "the reaction room", "")
	if err != nil {
		t.Fatalf("create the room: %v", err)
	}
	if _, err := service.CreateInvitation(ctx, alice, room, bob.ID); err != nil {
		t.Fatalf("invite bob: %v", err)
	}
	if err := service.JoinRoom(ctx, bob.ID, room.ID); err != nil {
		t.Fatalf("join bob: %v", err)
	}
	roomMessage, err := service.CreateMessageToRoom(ctx, alice, room, aText("a room reaction"), nil)
	if err != nil {
		t.Fatalf("write the room message: %v", err)
	}
	roomMessageID := roomMessage["id"].(string)
	if err := service.React(ctx, roomMessageID, carol.ID, "❤️"); !errors.Is(err, ErrMessageAccess) {
		t.Fatalf("a non-member reacted to the room: %v", err)
	}
	if err := service.React(ctx, roomMessageID, bob.ID, "❤️"); err != nil {
		t.Fatalf("a member reacted to the room: %v", err)
	}
	reacted, err = service.FindMessage(ctx, roomMessageID)
	if err != nil {
		t.Fatalf("read the room message: %v", err)
	}
	if len(reacted.Reactions) != 1 || reacted.Reactions[0] != bob.ID+"/❤" {
		t.Fatalf("the room reactions are %+v", reacted.Reactions)
	}
}
