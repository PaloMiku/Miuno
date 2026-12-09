/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

// The names of the events of the stream.
//
// The upstream backend names them the same way, so that a client of the
// upstream backend reacts the same way to this backend.
//
// The names of the events of a channel are the ones of the upstream channel
// of the same name, and the names of the events of the main channel are the
// ones of the upstream MainEventTypes.
const (
	// EventMention tells that a note mentions the account.
	EventMention = "mention"
	// EventReply tells that a note replies to a note of the account.
	EventReply = "reply"
	// EventRenote tells that a note renotes a note of the account.
	EventRenote = "renote"
	// EventSignin tells that the account signed in.
	EventSignin = "signin"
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

	// EventNotePollVoted tells that an account voted in the poll of a note.
	EventNotePollVoted = "pollVoted"
	// EventNoteReplied tells that a note answers a note.
	EventNoteReplied = "replied"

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
)
