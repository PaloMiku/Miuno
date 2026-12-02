/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerChat adds the endpoints of the chat.
//
// The names, the permissions and the answers are the ones of the upstream
// endpoints of packages/backend/src/server/api/endpoints/chat, and of
// drive/files/attached-chat-messages.
func registerChat(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "chat/history",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the newest message of every conversation.",
		Handler:           chatHistory,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/create-to-room",
		Tags:              []string{"chat"},
		RequireCredential: true,
		ProhibitMoved:     true,
		AppPermission:     "write:chat",
		Limit:             &api.Limit{Duration: time.Hour, Max: 500},
		Description:       "Send a message to a room.",
		Handler:           chatCreateMessageToRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/create-to-user",
		Tags:              []string{"chat"},
		RequireCredential: true,
		ProhibitMoved:     true,
		AppPermission:     "write:chat",
		Limit:             &api.Limit{Duration: time.Hour, Max: 500},
		Description:       "Send a message to an account.",
		Handler:           chatCreateMessageToUser,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/delete",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Delete a message of the caller.",
		Handler:           chatDeleteMessage,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/react",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "React to a chat message.",
		Handler:           chatReact,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/room-timeline",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the messages of a room.",
		Handler:           chatRoomTimeline,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/search",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "Search the messages of the caller.",
		Handler:           chatSearchMessages,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/show",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "Show one chat message.",
		Handler:           chatShowMessage,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/unreact",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Take a reaction away from a chat message.",
		Handler:           chatUnreact,
	})

	r.Register(api.Spec{
		Name:              "chat/messages/user-timeline",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the messages of a conversation.",
		Handler:           chatUserTimeline,
	})

	r.Register(api.Spec{
		Name:              "chat/read-all",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Mark every chat conversation as read.",
		Handler:           chatReadAll,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/create",
		Tags:              []string{"chat"},
		RequireCredential: true,
		ProhibitMoved:     true,
		AppPermission:     "write:chat",
		Limit:             &api.Limit{Duration: 24 * time.Hour, Max: 10},
		Description:       "Create a chat room.",
		Handler:           chatCreateRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/delete",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Delete a chat room.",
		Handler:           chatDeleteRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/invitations/create",
		Tags:              []string{"chat"},
		RequireCredential: true,
		ProhibitMoved:     true,
		AppPermission:     "write:chat",
		Limit:             &api.Limit{Duration: 24 * time.Hour, Max: 50},
		Description:       "Invite an account to a chat room.",
		Handler:           chatCreateInvitation,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/invitations/ignore",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Ignore an invitation to a chat room.",
		Handler:           chatIgnoreInvitation,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/invitations/inbox",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the invitations of the caller.",
		Handler:           chatInvitationInbox,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/invitations/outbox",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the invitations of a room.",
		Handler:           chatInvitationOutbox,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/join",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Join a chat room the caller was invited to.",
		Handler:           chatJoinRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/joining",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the rooms the caller joined.",
		Handler:           chatJoiningRooms,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/leave",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Leave a chat room.",
		Handler:           chatLeaveRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/members",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "List the members of a chat room.",
		Handler:           chatRoomMembers,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/mute",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Mute or unmute a chat room.",
		Handler:           chatMuteRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/owned",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "List the rooms the caller owns.",
		Handler:           chatOwnedRooms,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/show",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "read:chat",
		Description:       "Show a chat room.",
		Handler:           chatShowRoom,
	})

	r.Register(api.Spec{
		Name:              "chat/rooms/update",
		Tags:              []string{"chat"},
		RequireCredential: true,
		AppPermission:     "write:chat",
		Description:       "Change the name and the description of a room.",
		Handler:           chatUpdateRoom,
	})

	r.Register(api.Spec{
		Name:              "drive/files/attached-chat-messages",
		Tags:              []string{"drive", "chat"},
		RequireCredential: true,
		AppPermission:     "read:drive",
		Description:       "List the chat messages that carry a file.",
		Handler:           driveAttachedChatMessages,
	})
}
