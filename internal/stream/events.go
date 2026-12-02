/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

import "sort"

// The names of the events of the stream.
//
// The upstream backend names them the same way, so that a client of the
// upstream backend reacts the same way to this backend.
//
// The names of the events of a channel are the ones of the upstream channel
// of the same name, and the names of the events of the main channel are the
// ones of the upstream MainEventTypes.
const (
	// EventNotification tells that a notification is new.
	EventNotification = "notification"
	// EventUnreadNotification tells that a notification is not read yet.
	EventUnreadNotification = "unreadNotification"
	// EventReadAllNotifications tells that every notification is read.
	EventReadAllNotifications = "readAllNotifications"
	// EventNotificationFlushed tells that the notifications are gone.
	EventNotificationFlushed = "notificationFlushed"
	// EventMention tells that a note mentions the account.
	EventMention = "mention"
	// EventReply tells that a note replies to a note of the account.
	EventReply = "reply"
	// EventRenote tells that a note renotes a note of the account.
	EventRenote = "renote"
	// EventFollow tells that the account follows another account.
	EventFollow = "follow"
	// EventFollowed tells that another account follows the account.
	EventFollowed = "followed"
	// EventUnfollow tells that the account stops following another account.
	EventUnfollow = "unfollow"
	// EventReceiveFollowRequest tells that another account asks to follow
	// the account.
	EventReceiveFollowRequest = "receiveFollowRequest"
	// EventMeUpdated tells that the account changed.
	EventMeUpdated = "meUpdated"
	// EventURLUploadFinished tells that an upload of a URL is done.
	EventURLUploadFinished = "urlUploadFinished"
	// EventMyTokenRegenerated tells that the token of the account is new.
	EventMyTokenRegenerated = "myTokenRegenerated"
	// EventSignin tells that the account signed in.
	EventSignin = "signin"
	// EventRegistryUpdated tells that a value of the registry changed.
	EventRegistryUpdated = "registryUpdated"
	// EventDriveFileCreated tells that a file of the drive is new.
	EventDriveFileCreated = "driveFileCreated"
	// EventAnnouncementCreated tells that an announcement is new.
	EventAnnouncementCreated = "announcementCreated"
	// EventReadAllAnnouncements tells that every announcement is read.
	EventReadAllAnnouncements = "readAllAnnouncements"
	// EventEdited tells that a note that answers a note of the account was
	// changed.
	EventEdited = "edited"
	// EventNewChatMessage tells that a chat message is still unread.
	EventNewChatMessage = "newChatMessage"
	// EventPageEvent tells the author of a page of an event of the page.
	EventPageEvent = "pageEvent"

	// EventChatMessage tells that a chat message is new.
	EventChatMessage = "message"
	// EventChatDeleted tells that a chat message is gone.
	EventChatDeleted = "deleted"
	// EventChatReact tells that an account reacted to a chat message.
	EventChatReact = "react"
	// EventChatUnreact tells that an account took a reaction away.
	EventChatUnreact = "unreact"

	// EventFileCreated tells that a file of the drive is new.
	EventFileCreated = "fileCreated"
	// EventFileUpdated tells that a file of the drive changed.
	EventFileUpdated = "fileUpdated"
	// EventFileDeleted tells that a file of the drive is gone.
	EventFileDeleted = "fileDeleted"
	// EventFolderCreated tells that a folder of the drive is new.
	EventFolderCreated = "folderCreated"
	// EventFolderUpdated tells that a folder of the drive changed.
	EventFolderUpdated = "folderUpdated"
	// EventFolderDeleted tells that a folder of the drive is gone.
	EventFolderDeleted = "folderDeleted"

	// EventNoteUpdated tells that a note changed.
	//
	// The upstream backend declares the event, but it never publishes it.
	EventNoteUpdated = "updated"
	// EventNoteDeleted tells that a note is gone.
	EventNoteDeleted = "deleted"
	// EventNoteReacted tells that an account reacted to a note.
	EventNoteReacted = "reacted"
	// EventNoteUnreacted tells that an account took its reaction back.
	EventNoteUnreacted = "unreacted"
	// EventNotePollVoted tells that an account voted in the poll of a note.
	EventNotePollVoted = "pollVoted"
	// EventNoteReplied tells that a note answers a note.
	EventNoteReplied = "replied"

	// EventNote tells that a note is new.
	EventNote = "note"

	// EventClipUpdated tells that a clip changed.
	//
	// The name is the one of the upstream clip channel, and the note stream
	// uses the same name for a change of its own: the upstream backend names
	// an event per channel, so two channels may name their events alike.
	EventClipUpdated = "updated"
	// EventClipDeleted tells that a clip is gone.
	EventClipDeleted = "deleted"

	// EventReversiInvited tells that an account asked to play.
	EventReversiInvited = "invited"
	// EventReversiMatched tells that a game of two accounts was made.
	EventReversiMatched = "matched"
	// EventReversiChangeReadyStates tells that a player is ready or not.
	EventReversiChangeReadyStates = "changeReadyStates"
	// EventReversiUpdateSettings tells that a rule of a game changed.
	EventReversiUpdateSettings = "updateSettings"
	// EventReversiLog tells that a player put a stone.
	EventReversiLog = "log"
	// EventReversiStarted tells that a game started.
	EventReversiStarted = "started"
	// EventReversiEnded tells that a game ended.
	EventReversiEnded = "ended"
	// EventReversiCanceled tells that a game was taken away.
	EventReversiCanceled = "canceled"

	// EventNewAbuseUserReport tells that an account reported another one.
	EventNewAbuseUserReport = "newAbuseUserReport"

	// EventEmojiAdded tells that a custom emoji is new.
	EventEmojiAdded = "emojiAdded"
	// EventEmojiUpdated tells that a custom emoji changed.
	EventEmojiUpdated = "emojiUpdated"
	// EventEmojiDeleted tells that a custom emoji is gone.
	EventEmojiDeleted = "emojiDeleted"

	// EventNoteUpdatedMessage tells that a note changed.
	//
	// The upstream backend sends the changes of a note in a message of their
	// own, and the name of it is the one of the upstream BroadcastEvents.
	//
	// The message travels in the payload of the notes of the timelines
	// rather than in a group of the stream of its own: the upstream
	// Connection sends it to the client that watches the notes
	// (packages/backend/src/server/api/stream/Connection.ts), and a client
	// that watches no timeline waits for no change of a note.
	EventNoteUpdatedMessage = "noteUpdated"

	// EventStats tells the measures of the instance.
	EventStats = "stats"
	// EventStatsLog tells the log of the measures of the instance.
	EventStatsLog = "statsLog"
)

// groupEvents holds the events of every group of the stream.
//
// The groups are the ones of the upstream backend: the name of a channel of
// the stream, `broadcast` for the events every connection hears of, and
// `note` for the changes of a note.
var groupEvents = map[string][]string{
	"main": {
		EventNotification,
		EventUnreadNotification,
		EventReadAllNotifications,
		EventNotificationFlushed,
		EventMention,
		EventReply,
		EventRenote,
		EventFollow,
		EventFollowed,
		EventUnfollow,
		EventReceiveFollowRequest,
		EventMeUpdated,
		EventURLUploadFinished,
		EventMyTokenRegenerated,
		EventSignin,
		EventRegistryUpdated,
		EventDriveFileCreated,
		EventAnnouncementCreated,
		EventReadAllAnnouncements,
		EventEdited,
		EventNewChatMessage,
	},
	"chatUser": {
		EventChatMessage,
		EventChatDeleted,
		EventChatReact,
		EventChatUnreact,
	},
	"chatRoom": {
		EventChatMessage,
		EventChatDeleted,
		EventChatReact,
		EventChatUnreact,
	},
	"drive": {
		EventFileCreated,
		EventFileUpdated,
		EventFileDeleted,
		EventFolderCreated,
		EventFolderUpdated,
		EventFolderDeleted,
	},
	"clip": {
		EventClipUpdated,
		EventClipDeleted,
	},
	"reversi": {
		EventReversiInvited,
		EventReversiMatched,
	},
	"reversiGame": {
		EventReversiChangeReadyStates,
		EventReversiUpdateSettings,
		EventReversiLog,
		EventReversiStarted,
		EventReversiEnded,
		EventReversiCanceled,
	},
	"roleTimeline": {
		EventNote,
	},
	"note": {
		EventNoteDeleted,
		EventNoteReacted,
		EventNoteUnreacted,
		EventNotePollVoted,
		EventNoteReplied,
	},
	"hashtag": {
		EventNote,
	},
	"globalTimeline": {
		EventNote,
	},
	"localTimeline": {
		EventNote,
	},
	"homeTimeline": {
		EventNote,
	},
	"hybridTimeline": {
		EventNote,
	},
	"channel": {
		EventNote,
	},
	"admin": {
		EventNewAbuseUserReport,
	},
	"broadcast": {
		EventEmojiAdded,
		EventEmojiUpdated,
		EventEmojiDeleted,
		EventAnnouncementCreated,
	},
	"serverStats": {
		EventStats,
		EventStatsLog,
	},
	"queueStats": {
		EventStats,
		EventStatsLog,
	},
}

// Events returns the names of the events of a group of the stream.
//
// The names are the ones of the upstream backend, so that a client of the
// upstream backend reacts the same way to this backend.
func Events(group string) []string {
	events := groupEvents[group]

	out := make([]string, len(events))
	copy(out, events)

	return out
}

// Groups returns the names of the groups of the stream, sorted.
func Groups() []string {
	out := make([]string, 0, len(groupEvents))
	for name := range groupEvents {
		out = append(out, name)
	}
	sort.Strings(out)

	return out
}
