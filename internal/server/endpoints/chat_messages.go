/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/chat"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// chatHistory answers the newest message of every conversation.
func chatHistory(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	room, _ := boolParam(req.Params, "room")
	rooms := room != nil && *room

	var messages []sqlc.ChatMessage
	if rooms {
		messages, err = req.Deps.Chat.RoomHistory(ctx, me.ID, limit)
	} else {
		messages, err = req.Deps.Chat.UserHistory(ctx, me.ID, limit)
	}
	if err != nil {
		return nil, err
	}

	packed, err := req.Deps.Chat.PackMessagesDetailed(ctx, messages, me)
	if err != nil {
		return nil, err
	}

	if rooms {
		roomIDs := make([]string, 0, len(messages))
		for i := range messages {
			if messages[i].ToRoomId != nil {
				roomIDs = append(roomIDs, *messages[i].ToRoomId)
			}
		}
		read := req.Deps.Chat.GetRoomReadStateMap(me.ID, roomIDs)
		for i := range packed {
			if messages[i].ToRoomId != nil {
				packed[i]["isRead"] = read[*messages[i].ToRoomId]
			}
		}
		return packed, nil
	}

	otherIDs := make([]string, 0, len(messages))
	for i := range messages {
		if messages[i].FromUserId == me.ID {
			if messages[i].ToUserId != nil {
				otherIDs = append(otherIDs, *messages[i].ToUserId)
			}
		} else {
			otherIDs = append(otherIDs, messages[i].FromUserId)
		}
	}
	read := req.Deps.Chat.GetUserReadStateMap(me.ID, otherIDs)
	for i := range packed {
		otherID := messages[i].FromUserId
		if messages[i].FromUserId == me.ID && messages[i].ToUserId != nil {
			otherID = *messages[i].ToUserId
		}
		packed[i]["isRead"] = read[otherID]
	}
	return packed, nil
}

// chatCreateMessageToUser sends a message to an account.
func chatCreateMessageToUser(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	fileID, err := idParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}
	file, err := chatFileOf(ctx, req, me, fileID, errIDChatNoSuchFileCreateUser)
	if err != nil {
		return nil, err
	}

	text, err := chatOptionalText(req, "text")
	if err != nil {
		return nil, err
	}
	if text == nil && file == nil {
		return nil, chatContentRequired(errIDChatContentRequiredUser)
	}

	toUserID, err := requiredIDParam(req.Params, "toUserId")
	if err != nil {
		return nil, err
	}
	if toUserID == me.ID {
		return nil, chatClientError("You can not send a message to yourself.", "RECIPIENT_IS_YOURSELF", errIDChatYourselfCreateUser)
	}

	to, err := req.Deps.Users.FindByID(ctx, toUserID)
	if err != nil {
		return nil, err
	}
	if to == nil {
		return nil, chatNoSuchUser(errIDChatNoSuchUserCreateUser)
	}

	packed, err := req.Deps.Chat.CreateMessageToUser(ctx, me, to, text, file)
	if err != nil {
		switch {
		case errors.Is(err, chat.ErrAvailability):
			return nil, apierr.NewRequiredPrivilege()
		case errors.Is(err, chat.ErrBlocked):
			return nil, chatClientError("You cannot send a message because you have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDChatBlocked)
		case errors.Is(err, chat.ErrYourself):
			return nil, chatClientError("You can not send a message to yourself.", "RECIPIENT_IS_YOURSELF", errIDChatYourselfCreateUser)
		default:
			return nil, apierr.NewInternalError()
		}
	}
	return packed, nil
}

// chatCreateMessageToRoom sends a message to a room.
func chatCreateMessageToRoom(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	roomID, err := requiredIDParam(req.Params, "toRoomId")
	if err != nil {
		return nil, err
	}
	room, err := req.Deps.Chat.FindRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomCreateMessage)
	}

	fileID, err := idParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}
	file, err := chatFileOf(ctx, req, me, fileID, errIDChatNoSuchFileCreateMessage)
	if err != nil {
		return nil, err
	}

	text, err := chatOptionalText(req, "text")
	if err != nil {
		return nil, err
	}
	if text == nil && file == nil {
		return nil, chatContentRequired(errIDChatContentRequiredRoom)
	}

	packed, err := req.Deps.Chat.CreateMessageToRoom(ctx, me, room, text, file)
	if err != nil {
		switch {
		case errors.Is(err, chat.ErrAvailability):
			return nil, apierr.NewRequiredPrivilege()
		case errors.Is(err, chat.ErrNoSuchRoom), errors.Is(err, chat.ErrNotMember):
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomCreateMessage)
		default:
			return nil, apierr.NewInternalError()
		}
	}
	return packed, nil
}

// chatDeleteMessage deletes a message of the caller.
func chatDeleteMessage(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	messageID, err := requiredIDParam(req.Params, "messageId")
	if err != nil {
		return nil, err
	}
	message, err := req.Deps.Chat.FindMyMessage(ctx, me.ID, messageID)
	if err != nil {
		return nil, err
	}
	if message == nil {
		return nil, chatNoSuchMessage(errIDChatNoSuchMessageDelete)
	}
	if err := req.Deps.Chat.DeleteMessage(ctx, message); err != nil {
		return nil, err
	}
	return nil, nil
}

// chatReact reacts to a message.
func chatReact(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	messageID, err := requiredIDParam(req.Params, "messageId")
	if err != nil {
		return nil, err
	}
	reaction, err := requiredTextParam(req.Params, "reaction")
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Chat.React(ctx, messageID, me.ID, reaction); err != nil {
		if errors.Is(err, chat.ErrMessageAccess) || errors.Is(err, chat.ErrNoSuchMessage) {
			return nil, chatNoSuchMessage(errIDChatNoSuchMessageReact)
		}
		return nil, err
	}
	return nil, nil
}

// chatRoomTimeline lists the messages of a room.
func chatRoomTimeline(ctx context.Context, req *api.Request) (any, error) {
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
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomTimeline)
	}
	allowed, err := req.Deps.Chat.HasPermissionToViewRoomTimeline(ctx, me.ID, room)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, chatNoSuchRoom(errIDChatNoSuchRoomTimeline)
	}

	messages, err := req.Deps.Chat.RoomTimeline(ctx, room.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	req.Deps.Chat.ReadRoomMessage(me.ID, room.ID)
	return req.Deps.Chat.PackMessagesLiteForRoom(ctx, messages)
}

// chatSearchMessages searches the messages of the caller.
func chatSearchMessages(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	query, err := requiredTextParam(req.Params, "query")
	if err != nil {
		return nil, err
	}
	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}
	userID, err := idParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}
	roomID, err := idParam(req.Params, "roomId")
	if err != nil {
		return nil, err
	}

	if roomID != nil {
		room, err := req.Deps.Chat.FindRoom(ctx, *roomID)
		if err != nil {
			return nil, err
		}
		if room == nil {
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomSearch)
		}
		member, err := req.Deps.Chat.IsRoomMember(ctx, room, me.ID)
		if err != nil {
			return nil, err
		}
		if !member {
			return nil, chatNoSuchRoom(errIDChatNoSuchRoomSearch)
		}
	}

	messages, err := req.Deps.Chat.SearchMessages(ctx, me.ID, query, limit, userID, roomID)
	if err != nil {
		return nil, err
	}
	return req.Deps.Chat.PackMessagesDetailed(ctx, messages, me)
}

// chatShowMessage shows one message.
func chatShowMessage(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	messageID, err := requiredIDParam(req.Params, "messageId")
	if err != nil {
		return nil, err
	}
	message, err := req.Deps.Chat.FindMessage(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if message == nil {
		return nil, chatNoSuchMessage(errIDChatNoSuchMessageShow)
	}
	if message.FromUserId != me.ID && (message.ToUserId == nil || *message.ToUserId != me.ID) {
		moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if !moderator {
			return nil, chatNoSuchMessage(errIDChatNoSuchMessageShow)
		}
	}
	return req.Deps.Chat.PackMessageDetailed(ctx, message, me)
}

// chatUnreact takes a reaction away from a message.
func chatUnreact(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "write")); err != nil {
		return nil, err
	}

	messageID, err := requiredIDParam(req.Params, "messageId")
	if err != nil {
		return nil, err
	}
	reaction, err := requiredTextParam(req.Params, "reaction")
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Chat.Unreact(ctx, messageID, me.ID, reaction); err != nil {
		if errors.Is(err, chat.ErrMessageAccess) || errors.Is(err, chat.ErrNoSuchMessage) {
			return nil, chatNoSuchMessage(errIDChatNoSuchMessageUnreact)
		}
		return nil, err
	}
	return nil, nil
}

// chatUserTimeline lists the messages of a conversation.
func chatUserTimeline(ctx context.Context, req *api.Request) (any, error) {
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
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	other, err := req.Deps.Users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if other == nil {
		return nil, chatNoSuchUser(errIDChatNoSuchUserCreateUser)
	}

	messages, err := req.Deps.Chat.UserTimeline(ctx, me.ID, other.ID, limit, sinceID, untilID)
	if err != nil {
		return nil, err
	}
	req.Deps.Chat.ReadUserMessage(me.ID, other.ID)
	return req.Deps.Chat.PackMessagesLiteFor1on1(ctx, messages)
}

// chatReadAll marks every conversation as read.
func chatReadAll(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := chatAvailabilityError(req.Deps.Chat.CheckAvailability(ctx, me.ID, "read")); err != nil {
		return nil, err
	}

	req.Deps.Chat.ReadAllMessages(me.ID)
	return nil, nil
}
