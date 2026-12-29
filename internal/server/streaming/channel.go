/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"context"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mfm"
)

// channelSpec describes a channel of the stream.
//
// The fields are the ones of the upstream channels.
type channelSpec struct {
	// RequireCredential marks the channels that need a signed in user.
	RequireCredential bool
	// RequireModerator marks the channels that need a moderator or an
	// administrator.
	RequireModerator bool
	// Kind names the permission an application needs to call the channel.
	Kind string
	// Policy names the policy that decides whether the channel is open.
	//
	// The upstream channels that are turned off by a policy stay connected
	// but receive no note, because the policy is only read when the channel
	// opens.
	Policy string
	// Accept decides whether a note belongs to the channel.
	//
	// It is nil for the channels that carry no note.
	Accept func(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool
}

// channelSpecs lists the channels of the stream.
//
// The names are the ones of the upstream backend.
//
// The upstream backend keeps a channel that every connection of an account
// shares, and it ignores a request for such a channel when the connection
// already holds it. The upstream code that does this is commented out, so
// every request opens a channel of its own, and a client that opens the same
// channel twice hears of every event twice.
var channelSpecs = map[string]channelSpec{
	"main": {
		RequireCredential: true,
		Kind:              "read:account",
	},
	"drive": {
		RequireCredential: true,
		Kind:              "read:account",
	},
	"homeTimeline": {
		RequireCredential: true,
		Kind:              "read:account",
		Accept:            acceptHome,
	},
	"localTimeline": {
		Policy: "ltlAvailable",
		Accept: acceptLocal,
	},
	"globalTimeline": {
		Policy: "gtlAvailable",
		Accept: acceptGlobal,
	},
	"bubbleTimeline": {
		Policy: "btlAvailable",
		Accept: acceptBubble,
	},
	"hybridTimeline": {
		RequireCredential: true,
		Kind:              "read:account",
		Policy:            "ltlAvailable",
		Accept:            acceptHybrid,
	},
	"channel": {
		// The upstream channel of a channel needs no credential, and every
		// connection watches the channel it wants.
		Accept: acceptChannel,
	},
	"clip": {
		// The upstream channel of a clip needs no credential, and every
		// connection watches the clip it wants. A clip that is not public
		// is watched by its owner alone, which the subscription checks.
	},
	"reversi": {
		// The upstream channel of reversi belongs to the account that
		// plays, and every connection of the account hears the same
		// invitations and matches.
		RequireCredential: true,
		Kind:              "read:account",
	},
	"reversiGame": {
		// The upstream channel of a game needs no credential to watch it,
		// and the moves and the readiness of it need one.
	},
	"chatUser": {
		// The upstream channel of a conversation belongs to the account
		// that chats with another one.
		RequireCredential: true,
		Kind:              "read:chat",
	},
	"chatRoom": {
		// The upstream channel of a room belongs to a member of the room.
		RequireCredential: true,
		Kind:              "read:chat",
	},
	"antenna": {
		// The upstream channel of an antenna belongs to the owner of the
		// antenna, which the subscription checks.
		RequireCredential: true,
		Kind:              "read:account",
		Accept:            acceptAntenna,
	},
	"userList": {
		// The upstream channel of a list belongs to the owner of the list,
		// which the subscription checks.
		RequireCredential: true,
		Kind:              "read:account",
		Accept:            acceptUserList,
	},
	"roleTimeline": {
		// The upstream channel of the timeline of a role needs no
		// credential, and every connection watches the role it wants.
	},
	"serverStats": {
		// The upstream channel of the measures of the instance belongs to
		// the moderators and the administrators, and every connection of an
		// account reads the same measures.
		RequireCredential: true,
		RequireModerator:  true,
		Kind:              "read:admin:server-info",
	},
	"queueStats": {
		// The upstream channel of the measures of the queues belongs to the
		// moderators and the administrators, and every connection of an
		// account reads the same measures.
		RequireCredential: true,
		RequireModerator:  true,
		Kind:              "read:admin:queue",
	},
	"hashtag": {
		// The upstream channel of a hashtag needs no credential, and every
		// connection watches the hashtags it wants.
		Accept: acceptHashtag,
	},
	"admin": {
		// The upstream channel of the administrators belongs to the
		// moderators and the administrators, and every connection of an
		// account hears of the same reports.
		RequireCredential: true,
		RequireModerator:  true,
		Kind:              "read:admin:stream",
	},
}

// acceptHome decides whether a note belongs to the timeline of the caller.
//
// The rules are the ones of the upstream HomeTimelineChannel.
func acceptHome(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	meID := c.meID()
	authorID := noteString(note, "userId")
	isMe := meID != "" && authorID == meID

	if ch.params.WithFiles && len(noteStrings(note, "fileIds")) == 0 {
		return false
	}

	if channelID := noteString(note, "channelId"); channelID != "" {
		// The caller does not follow the channel of the note.
		if !c.followsChannel(channelID) {
			return false
		}
	} else {
		// The caller does not follow the author of the note.
		if !isMe && !c.follows(authorID) {
			return false
		}
	}

	if !c.isNoteVisibleForMe(note) {
		return false
	}

	if reply := noteMap(note, "reply"); reply != nil {
		if c.followsWithReplies(authorID) {
			// A reply to a note that is only for the followers of its
			// author is not sent when the caller does not follow that
			// author.
			if noteString(reply, "visibility") == "followers" &&
				!c.follows(noteString(reply, "userId")) &&
				noteString(reply, "userId") != meID {
				return false
			}
		} else {
			// The reply is neither to the caller, nor by the author of
			// the note, nor to the author of the note.
			if noteString(reply, "userId") != meID && !isMe &&
				noteString(reply, "userId") != authorID {
				return false
			}
		}
	}

	if isRenotePacked(note) && !isQuotePacked(note) {
		renote := noteMap(note, "renote")
		if renote != nil {
			if !ch.params.WithRenotes {
				return false
			}
			if reply := noteMap(renote, "reply"); reply != nil {
				if noteString(reply, "visibility") == "followers" &&
					!c.follows(noteString(reply, "userId")) &&
					noteString(reply, "userId") != meID {
					return false
				}
			}
		}
	}

	return !c.isNoteMutedOrBlocked(note)
}

// acceptLocal decides whether a note belongs to the local timeline.
//
// The rules are the ones of the upstream LocalTimelineChannel.
func acceptLocal(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	if ch.params.WithFiles && len(noteStrings(note, "fileIds")) == 0 {
		return false
	}

	// The upstream channel also takes the notes of the other instances, but
	// the port has no other instance.
	if noteString(note, "visibility") != "public" {
		return false
	}
	if noteString(note, "channelId") != "" {
		return false
	}
	if c.requireSignin(note) {
		return false
	}

	if reply := noteMap(note, "reply"); reply != nil && c.meID() != "" {
		if !c.followsWithReplies(noteString(note, "userId")) && !ch.params.WithReplies {
			// The reply is neither to the caller, nor by the caller, nor
			// to the author of the note.
			if noteString(reply, "userId") != c.meID() &&
				noteString(note, "userId") != c.meID() &&
				noteString(reply, "userId") != noteString(note, "userId") {
				return false
			}
		}
	}

	if isRenotePacked(note) && !isQuotePacked(note) && !ch.params.WithRenotes {
		return false
	}

	return !c.isNoteMutedOrBlocked(note)
}

// acceptAntenna decides whether a note belongs to the antenna the caller
// watches.
//
// The rules are the ones of the upstream AntennaChannel, which asks whether the
// caller may see the note and whether the note is one of the notes the caller
// muted or is blocked by, and the ones of the antenna itself. The upstream
// backend matches those when the note is written and keeps the answer in the
// timeline of the antenna; the port has no such timeline, so the match runs
// here, over the note that the stream publishes.
func acceptAntenna(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	rules := ch.params.Antenna
	if rules == nil {
		return false
	}

	if !c.isNoteVisibleForMe(note) {
		return false
	}

	if c.isNoteMutedOrBlocked(note) {
		return false
	}

	return rules.Match(note)
}

// acceptUserList decides whether a note belongs to the list the caller
// watches.
//
// The rules are the ones of the upstream UserListChannel.
func acceptUserList(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	members := ch.userListRules()

	// A channel whose memberships were not read accepts nothing.
	if members == nil {
		return false
	}

	// The notes of a channel are not notes of a list timeline.
	if noteString(note, "channelId") != "" {
		return false
	}

	if ch.params.WithFiles && len(noteStrings(note, "fileIds")) == 0 {
		return false
	}

	authorID := noteString(note, "userId")
	withReplies, member := members[authorID]
	if !member {
		return false
	}

	if !c.isNoteVisibleForMe(note) {
		return false
	}

	isMe := c.meID() != "" && c.meID() == authorID
	if reply := noteMap(note, "reply"); reply != nil {
		if withReplies {
			// A reply to a note that only the followers of its author may
			// see is not sent when the caller does not follow that author.
			if noteString(reply, "visibility") == "followers" &&
				!c.follows(noteString(reply, "userId")) {
				return false
			}
		} else {
			// The reply is neither to the caller, nor by the caller, nor
			// to the author of the note.
			if noteString(reply, "userId") != c.meID() &&
				!isMe &&
				noteString(reply, "userId") != authorID {
				return false
			}
		}
	}

	if isRenotePacked(note) && !isQuotePacked(note) && !ch.params.WithRenotes {
		return false
	}

	return !c.isNoteMutedOrBlocked(note)
}

// acceptHashtag decides whether a note belongs to the channel of a hashtag.
//
// The rules are the ones of the upstream HashtagChannel: a note belongs to the
// channel when it holds every tag of one of the groups the client named.
func acceptHashtag(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	if !matchesHashtags(ch.params.Tags, noteStrings(note, "tags")) {
		return false
	}

	if c.requireSignin(note) {
		return false
	}

	if !c.isNoteVisibleForMe(note) {
		return false
	}

	return !c.isNoteMutedOrBlocked(note)
}

// matchesHashtags reports whether a note holds every tag of one of the groups
// the client named.
//
// The rules are the ones of the upstream HashtagChannel: the tags of the note
// are lower cased and the tags of the query are normalised the way the
// upstream backend normalises a tag before it looks it up.
func matchesHashtags(groups [][]string, tags []string) bool {
	lowered := make([]string, 0, len(tags))
	for _, tag := range tags {
		lowered = append(lowered, strings.ToLower(tag))
	}

	for _, group := range groups {
		matched := true
		for _, tag := range group {
			if !containsString(lowered, mfm.NormalizeTag(tag)) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}

	return false
}

// acceptGlobal decides whether a note belongs to the global timeline.
//
// The rules are the ones of the upstream GlobalTimelineChannel.
func acceptGlobal(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	if ch.params.WithFiles && len(noteStrings(note, "fileIds")) == 0 {
		return false
	}

	if noteString(note, "visibility") != "public" {
		return false
	}
	if noteString(note, "channelId") != "" {
		return false
	}
	if c.requireSignin(note) {
		return false
	}

	if isRenotePacked(note) && !isQuotePacked(note) && !ch.params.WithRenotes {
		return false
	}

	return !c.isNoteMutedOrBlocked(note)
}

// acceptBubble decides whether a note belongs to the bubble timeline.
func acceptBubble(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	if ch.params.WithFiles && len(noteStrings(note, "fileIds")) == 0 {
		return false
	}

	if noteString(note, "visibility") != "public" {
		return false
	}
	if noteString(note, "channelId") != "" {
		return false
	}
	if c.requireSignin(note) {
		return false
	}

	author := noteMap(note, "user")
	if author == nil {
		return false
	}
	if !ch.params.WithBots {
		if bot, _ := author["isBot"].(bool); bot {
			return false
		}
	}
	host, _ := author["host"].(string)
	if host == "" {
		return false
	}
	settings, err := meta.Load(ctx, c.server.pool)
	if err != nil || !settings.IsBubbledHost(host) {
		return false
	}

	if isRenotePacked(note) && !isQuotePacked(note) && !ch.params.WithRenotes {
		return false
	}

	return !c.isNoteMutedOrBlocked(note)
}

// acceptHybrid decides whether a note belongs to the social timeline.
//
// The rules are the ones of the upstream HybridTimelineChannel.
func acceptHybrid(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	meID := c.meID()
	authorID := noteString(note, "userId")
	isMe := meID != "" && authorID == meID

	if ch.params.WithFiles && len(noteStrings(note, "fileIds")) == 0 {
		return false
	}

	if channelID := noteString(note, "channelId"); channelID == "" {
		// Only the own notes, the notes of the users the caller follows and
		// the public notes of this instance are sent.
		if !isMe && !c.follows(authorID) && noteString(note, "visibility") != "public" {
			return false
		}
	} else {
		// The caller does not follow the channel of the note.
		if !c.followsChannel(channelID) {
			return false
		}
	}

	if !c.isNoteVisibleForMe(note) {
		return false
	}
	if c.isNoteMutedOrBlocked(note) {
		return false
	}

	if reply := noteMap(note, "reply"); reply != nil {
		if c.followsWithReplies(authorID) || ch.params.WithReplies {
			if noteString(reply, "visibility") == "followers" &&
				!c.follows(noteString(reply, "userId")) &&
				noteString(reply, "userId") != meID {
				return false
			}
		} else {
			if noteString(reply, "userId") != meID && !isMe &&
				noteString(reply, "userId") != authorID {
				return false
			}
		}
	}

	if isRenotePacked(note) && !isQuotePacked(note) {
		renote := noteMap(note, "renote")
		if renote != nil {
			if !ch.params.WithRenotes {
				return false
			}
			if reply := noteMap(renote, "reply"); reply != nil {
				if noteString(reply, "visibility") == "followers" &&
					!c.follows(noteString(reply, "userId")) &&
					noteString(reply, "userId") != meID {
					return false
				}
			}
		}
	}

	return true
}

// acceptChannel decides whether a note belongs to the channel the caller
// watches.
//
// The rules are the ones of the upstream ChannelChannel.
func acceptChannel(ctx context.Context, c *connection, ch *clientChannel, note map[string]any) bool {
	// The channel the caller watches is not there.
	//
	// The upstream backend keeps the channel open when the client names no
	// channel, so it receives no note at all.
	if ch.params.ChannelID == "" {
		return false
	}

	// The note belongs to another channel.
	if noteString(note, "channelId") != ch.params.ChannelID {
		return false
	}

	// The author of the note, of the note it renotes or of the note it
	// replies to needs the caller to sign in.
	if c.requireSignin(note) {
		return false
	}

	if !c.isNoteVisibleForMe(note) {
		return false
	}

	// The note renotes a note of a channel the caller muted.
	//
	// The channel the caller watches is never muted, because the caller
	// watches it directly.
	renote := noteMap(note, "renote")
	if renote != nil {
		renoteChannelID := noteString(renote, "channelId")
		if renoteChannelID != "" && renoteChannelID != ch.params.ChannelID &&
			c.mutedChannels()[renoteChannelID] {
			return false
		}
	}

	return !c.isUserMutedOrBlocked(note)
}

// isNoteVisibleForMe reports whether the caller may see the note.
//
// The rules are the ones of the upstream Channel.isNoteVisibleForMe, which the
// notequery package keeps for every caller of the port, so the stream reads
// the packed note into the fields the rule is written over.
//
// The followings come from the state the stream holds for the connection
// rather than from the database, the way the upstream channel reads
// this.following rather than the repository.
func (c *connection) isNoteVisibleForMe(note map[string]any) bool {
	n := &sqlc.Note{
		UserID:         noteString(note, "userId"),
		Visibility:     sqlc.NoteVisibilityEnum(noteString(note, "visibility")),
		VisibleUserIDs: noteStrings(note, "visibleUserIds"),
		Mentions:       noteStrings(note, "mentions"),
	}
	// A packed note carries the note it replies to as an object, and the rule
	// looks at the author of that note.
	if reply := noteMap(note, "reply"); reply != nil {
		if userID := noteString(reply, "userId"); userID != "" {
			n.ReplyUserID = &userID
		}
	}

	visible, err := notequery.VisibleForMeWithFollowings(n, c.meID(), func(string) (bool, error) {
		return c.follows(n.UserID), nil
	})
	// A rule that could not be read is a note that is not shown.
	return err == nil && visible
}

// isNoteMutedOrBlocked reports whether the note is one of the notes that the
// caller muted or that blocked the caller.
//
// The rules are the ones of the upstream Channel.isNoteMutedOrBlocked.
func (c *connection) isNoteMutedOrBlocked(note map[string]any) bool {
	if c.isUserMutedOrBlocked(note) {
		return true
	}

	// The note belongs to a channel that the caller muted, or renotes a note
	// of such a channel.
	if isChannelRelated(note, c.mutedChannels()) {
		return true
	}

	return false
}

// isUserMutedOrBlocked reports whether the note is one of the notes of a user
// that the caller muted or that blocked the caller.
//
// The rules are the ones of the upstream Channel.isNoteMutedOrBlocked, without
// the channels, which the channel of a channel judges on its own.
func (c *connection) isUserMutedOrBlocked(note map[string]any) bool {
	if isUserRelated(note, c.mutedUsers()) {
		return true
	}
	if isUserRelated(note, c.blockedUsers()) {
		return true
	}

	// The note renotes without content of its own, and the caller muted the
	// renotes of its author.
	if isRenotePacked(note) && !isQuotePacked(note) {
		if c.renoteMuting()[noteString(note, "userId")] {
			return true
		}
	}

	return false
}

// requireSignin reports whether the caller has to sign in to see the note.
//
// The rules are the ones of the upstream channels that look at the author of
// the note, of the note it renotes and of the note it replies to.
func (c *connection) requireSignin(note map[string]any) bool {
	if c.meID() != "" {
		return false
	}

	// The author of the note itself.
	if author, ok := note["user"].(map[string]any); ok && author != nil {
		if require, _ := author["requireSigninToViewContents"].(bool); require {
			return true
		}
	}

	// The authors of the note it renotes and of the note it replies to.
	for _, key := range []string{"renote", "reply"} {
		target := noteMap(note, key)
		if target == nil {
			continue
		}
		author, ok := target["user"].(map[string]any)
		if !ok || author == nil {
			continue
		}
		if require, _ := author["requireSigninToViewContents"].(bool); require {
			return true
		}
	}

	return false
}

// isUserRelated reports whether the note belongs to one of the users.
//
// The rules are the ones of the upstream isUserRelated.
func isUserRelated(note map[string]any, users map[string]bool) bool {
	if note == nil {
		return false
	}

	authorID := noteString(note, "userId")
	if users[authorID] {
		return true
	}

	if reply := noteMap(note, "reply"); reply != nil {
		replyUserID := noteString(reply, "userId")
		if replyUserID != "" && replyUserID != authorID && users[replyUserID] {
			return true
		}
	}

	if renote := noteMap(note, "renote"); renote != nil {
		renoteUserID := noteString(renote, "userId")
		if renoteUserID != "" && renoteUserID != authorID && users[renoteUserID] {
			return true
		}
	}

	return false
}

// isChannelRelated reports whether the note belongs to one of the channels.
//
// The rules are the ones of the upstream isChannelRelated.
func isChannelRelated(note map[string]any, channels map[string]bool) bool {
	channelID := noteString(note, "channelId")
	if channelID != "" && channels[channelID] {
		return true
	}

	if renote := noteMap(note, "renote"); renote != nil {
		renoteChannelID := noteString(renote, "channelId")
		if renoteChannelID != "" && renoteChannelID != channelID && channels[renoteChannelID] {
			return true
		}
	}

	return false
}

// noteString reads a text field of a packed note.
//
// The packed note keeps the fields that are not there as null, so a field
// that holds no value reads as an empty text.
func noteString(note map[string]any, name string) string {
	switch value := note[name].(type) {
	case string:
		return value
	case *string:
		if value == nil {
			return ""
		}
		return *value
	default:
		return ""
	}
}

// noteStrings reads a list of texts of a packed note.
func noteStrings(note map[string]any, name string) []string {
	switch value := note[name].(type) {
	case []string:
		return value
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	default:
		return nil
	}
}

// noteMap reads a nested object of a packed note.
func noteMap(note map[string]any, name string) map[string]any {
	value, ok := note[name].(map[string]any)
	if !ok {
		return nil
	}
	return value
}

// containsString reports whether the list holds the text.
func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// isRenotePacked reports whether the note renotes another note.
//
// The rule is the one of the upstream isRenotePacked.
func isRenotePacked(note map[string]any) bool {
	return noteString(note, "renoteId") != ""
}

// isQuotePacked reports whether the note holds content of its own.
//
// The rule is the one of the upstream isQuotePacked.
func isQuotePacked(note map[string]any) bool {
	if noteHasText(note, "text") {
		return true
	}
	if noteHasText(note, "cw") {
		return true
	}
	if noteString(note, "replyId") != "" {
		return true
	}
	if value, ok := note["poll"]; ok && value != nil {
		return true
	}
	return len(noteStrings(note, "fileIds")) > 0
}

// noteHasText reports whether the field of a packed note holds a text.
func noteHasText(note map[string]any, name string) bool {
	switch value := note[name].(type) {
	case nil:
		return false
	case *string:
		return value != nil
	case string:
		return value != ""
	default:
		return true
	}
}
