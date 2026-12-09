/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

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
