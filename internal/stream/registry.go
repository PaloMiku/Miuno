/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

import (
	"fmt"
	"sort"
)

// Delivery names the way an event reaches the clients of the stream.
//
// The name of it is the type that the hub publishes and that the
// dispatcher reads, the one of the upstream backend: `notesStream` for the
// notes of the timelines, `mainStream` for the events of the account that is
// signed in, and so on.
type Delivery string

const (
	// DeliveryNotes carries the notes of the timelines.
	DeliveryNotes Delivery = "notesStream"
	// DeliveryNote carries the changes of a note.
	DeliveryNote Delivery = "noteStream"
	// DeliveryMain carries the events of the account that is signed in.
	DeliveryMain Delivery = "mainStream"
	// DeliveryDrive carries the events of the files of the account.
	DeliveryDrive Delivery = "driveStream"
	// DeliveryClip carries the changes of a clip.
	DeliveryClip Delivery = "clipStream"
	// DeliveryReversi carries the events of an account that plays reversi.
	DeliveryReversi Delivery = "reversiStream"
	// DeliveryReversiGame carries the events of one game of reversi.
	DeliveryReversiGame Delivery = "reversiGameStream"
	// DeliveryChatUser carries the events of a one-to-one conversation.
	DeliveryChatUser Delivery = "chatUserStream"
	// DeliveryChatRoom carries the events of a chat room.
	DeliveryChatRoom Delivery = "chatRoomStream"
	// DeliveryRoleTimeline carries the notes of the timelines of the roles.
	DeliveryRoleTimeline Delivery = "roleTimelineStream"
	// DeliveryStats carries the measures of the instance.
	DeliveryStats Delivery = "serverStats"
	// DeliveryQueueStats carries the measures of the queues.
	DeliveryQueueStats Delivery = "queueStats"
	// DeliveryBroadcast carries the events that every connection hears of.
	DeliveryBroadcast Delivery = "broadcastStream"
	// DeliveryAdmin carries the events of the administrators.
	DeliveryAdmin Delivery = "adminStream"
	// DeliveryInternal carries the events of the instance itself.
	DeliveryInternal Delivery = "internalEvent"
)

// deliveries lists every way an event may reach the clients of the stream.
//
// The list is the one the dispatcher reads, and a delivery that is not in
// it is a delivery that the dispatcher does not know: the event is refused
// with a notice in the log rather than dropped in silence, so that an event
// that nobody delivers is visible to the operator of the instance.
//
// The order of the list is the order of the switch of the dispatcher, and
// the test of the package holds the two of them to each other.
var deliveries = []Delivery{
	DeliveryNotes,
	DeliveryNote,
	DeliveryMain,
	DeliveryDrive,
	DeliveryClip,
	DeliveryReversi,
	DeliveryReversiGame,
	DeliveryChatUser,
	DeliveryChatRoom,
	DeliveryRoleTimeline,
	DeliveryStats,
	DeliveryQueueStats,
	DeliveryBroadcast,
	DeliveryAdmin,
	DeliveryInternal,
}

// KnownDelivery tells whether the dispatcher knows the delivery.
func KnownDelivery(name string) bool {
	for _, d := range deliveries {
		if string(d) == name {
			return true
		}
	}
	return false
}

// Deliveries returns the names of every delivery of the stream, sorted.
//
// The names are the ones the clients of the upstream backend read.
func Deliveries() []string {
	out := make([]string, 0, len(deliveries))
	for _, d := range deliveries {
		out = append(out, string(d))
	}
	sort.Strings(out)
	return out
}

// The event names of the groups of the stream, gathered into one list, so
// that a check may walk them all without reading the table of the groups.
//
// The list holds the names and not the events of each channel: the clip
// channel names its events the way the note stream names its own, and a name
// that two channels share is in the list once.
var allEvents = []string{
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

	EventChatMessage,
	EventChatReact,
	EventChatUnreact,

	EventFileCreated,
	EventFileUpdated,
	EventFileDeleted,
	EventFolderCreated,
	EventFolderUpdated,
	EventFolderDeleted,

	EventNote,

	EventNoteDeleted,
	EventNoteReacted,
	EventNoteUnreacted,
	EventNotePollVoted,
	EventNoteReplied,

	EventReversiInvited,
	EventReversiMatched,
	EventReversiChangeReadyStates,
	EventReversiUpdateSettings,
	EventReversiLog,
	EventReversiStarted,
	EventReversiEnded,
	EventReversiCanceled,

	EventNewAbuseUserReport,

	EventEmojiAdded,
	EventEmojiUpdated,
	EventEmojiDeleted,

	EventStats,
	EventStatsLog,
}

// AllEvents returns the names of every event of the stream, sorted.
//
// The list is the one the gate of the port walks: every event of it has to
// be carried by a group of the stream, so that an event that nobody delivers
// is a failure of the gate and not a silence of the instance.
func AllEvents() []string {
	out := make([]string, len(allEvents))
	copy(out, allEvents)
	sort.Strings(out)
	return out
}

// ErrEventWithoutGroup is the failure of an event that no group of the
// stream carries.
//
// The message names the event, so that the one who reads it knows which
// event has no way to a client.
type ErrEventWithoutGroup struct {
	Event string
}

func (e *ErrEventWithoutGroup) Error() string {
	return fmt.Sprintf("the event %s is carried by no group of the stream", e.Event)
}
