/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/chat"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// chatCreateRoom makes a room.
func chatCreateRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	name, err := requiredTextParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	description, err := chatOptionalText(req, "description")
	if err != nil {
		return nil, err
	}
	text := ""
	if description != nil {
		text = *description
	}

	room, err := req.Deps.Chat.CreateRoom(ctx, me, name, text)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRoom(ctx, room, me)
}

// chatDeleteRoom deletes a room.
func chatDeleteRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	room, err := req.Deps.Chat.FindRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomDelete)
	}
	allowed, err := req.Deps.Chat.HasPermissionToDeleteRoom(ctx, me.ID, room)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomDelete)
	}

	if err := req.Deps.Chat.DeleteRoom(ctx, room, me); err != nil {
		return nil, err
	}
	return nil, nil
}

// chatCreateInvitation invites an account to a room.
func chatCreateInvitation(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	room, err := req.Deps.Chat.FindMyRoom(ctx, me.ID, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomCreateInvitation)
	}

	invitation, err := req.Deps.Chat.CreateInvitation(ctx, me, room, userID)
	if err != nil {
		switch {
		case errors.Is(err, chat.ErrNoSuchRoom):
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomCreateInvitation)
		case errors.Is(err, chat.ErrYourself),
			errors.Is(err, chat.ErrAlreadyMember),
			errors.Is(err, chat.ErrAlreadyInvited),
			errors.Is(err, chat.ErrRoomFull):
			return nil, apierr.NewInternalError()
		default:
			return nil, err
		}
	}
	return req.Deps.Chat.PackRoomInvitation(ctx, invitation, me)
}

// chatIgnoreInvitation ignores an invitation.
func chatIgnoreInvitation(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Chat.IgnoreInvitation(ctx, me.ID, roomID); err != nil {
		if errors.Is(err, chat.ErrNoSuchInvitation) {
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomIgnoreInvitation)
		}
		return nil, err
	}
	return nil, nil
}

// chatInvitationInbox lists the invitations of the caller.
func chatInvitationInbox(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	sinceID, untilID, err := chatPageIDs(req)
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	invitations, err := req.Deps.Chat.ReceivedInvitations(ctx, me.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRoomInvitations(ctx, invitations, me)
}

// chatInvitationOutbox lists the invitations of a room.
func chatInvitationOutbox(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	sinceID, untilID, err := chatPageIDs(req)
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	room, err := req.Deps.Chat.FindMyRoom(ctx, me.ID, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomOutbox)
	}

	invitations, err := req.Deps.Chat.SentInvitations(ctx, room.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRoomInvitations(ctx, invitations, me)
}

// chatJoinRoom joins a room.
func chatJoinRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Chat.JoinRoom(ctx, me.ID, roomID); err != nil {
		switch {
		case errors.Is(err, chat.ErrNoSuchInvitation):
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomJoin)
		case errors.Is(err, chat.ErrRoomFull):
			return nil, apierr.NewInternalError()
		default:
			return nil, err
		}
	}
	return nil, nil
}

// chatJoiningRooms lists the rooms the caller joined.
func chatJoiningRooms(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	sinceID, untilID, err := chatPageIDs(req)
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	memberships, err := req.Deps.Chat.MyMemberships(ctx, me.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRoomMemberships(ctx, memberships, me, false, true)
}

// chatLeaveRoom leaves a room.
func chatLeaveRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Chat.LeaveRoom(ctx, me.ID, roomID); err != nil {
		if errors.Is(err, chat.ErrNotMember) {
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomLeave)
		}
		return nil, err
	}
	return nil, nil
}

// chatRoomMembers lists the members of a room.
func chatRoomMembers(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	sinceID, untilID, err := chatPageIDs(req)
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	room, err := req.Deps.Chat.FindRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomMembers)
	}
	member, err := req.Deps.Chat.IsRoomMember(ctx, room, me.ID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomMembers)
	}

	memberships, err := req.Deps.Chat.RoomMemberships(ctx, room.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRoomMemberships(ctx, memberships, me, true, false)
}

// chatMuteRoom mutes or unmutes a room.
func chatMuteRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	mute, err := requiredBoolParam(req.Params, "mute")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Chat.MuteRoom(ctx, me.ID, roomID, mute); err != nil {
		if errors.Is(err, chat.ErrNotMember) {
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomMute)
		}
		return nil, err
	}
	return nil, nil
}

// chatOwnedRooms lists the rooms the caller owns.
func chatOwnedRooms(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	sinceID, untilID, err := chatPageIDs(req)
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	rooms, err := req.Deps.Chat.OwnedRooms(ctx, me.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRooms(ctx, rooms, me)
}

// chatShowRoom shows a room.
func chatShowRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	room, err := req.Deps.Chat.FindRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomShow)
	}
	allowed, err := req.Deps.Chat.HasPermissionToViewRoomInfo(ctx, me.ID, room)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomShow)
	}
	return req.Deps.Chat.PackRoom(ctx, room, me)
}

// chatUpdateRoom changes the name and description of a room.
func chatUpdateRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}
	name, err := chatOptionalText(req, "name")
	if err != nil {
		return nil, err
	}
	description, err := chatOptionalText(req, "description")
	if err != nil {
		return nil, err
	}

	room, err := req.Deps.Chat.FindMyRoom(ctx, me.ID, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomUpdate)
	}
	updated, err := req.Deps.Chat.UpdateRoom(ctx, room, name, description)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackRoom(ctx, updated, me)
}

// driveAttachedChatMessages lists the messages that carry a file.
func driveAttachedChatMessages(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !moderator {
		if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
			return nil, err
		}
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}
	file, err := req.Deps.Drives.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, chatNoSuchFile(errIDChatNoSuchFileAttachedMessages)
	}
	if !moderator && (file.UserID == nil || *file.UserID != me.ID) {
		return nil, chatNoSuchFile(errIDChatNoSuchFileAttachedMessages)
	}

	sinceID, untilID, err := chatPageIDs(req)
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}

	messages, err := req.Deps.Chat.MessagesOfFile(ctx, file.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackMessagesDetailed(ctx, messages, me)
}
