/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/stream"
)

// CreateMessageToUser writes a one-to-one message.
//
// The rules are the ones of the upstream createMessageToUser: the recipient
// may refuse the message by the scope of its account, the policy of the
// recipient has to allow the message, and a block of the recipient refuses
// it. The sender approves the recipient, so that the answer may write back.
func (s *Service) CreateMessageToUser(ctx context.Context, from, to *sqlc.User, text *string, file *sqlc.DriveFile) (map[string]any, error) {
	if from.ID == to.ID {
		return nil, ErrYourself
	}

	approvals, err := s.queries.ChatApprovalsOfPair(ctx, sqlc.ChatApprovalsOfPairParams{
		Me:    from.ID,
		Other: to.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("chat: read the approvals: %w", err)
	}

	otherApprovedMe := false
	iApprovedOther := false
	for _, approval := range approvals {
		if approval.UserID == to.ID {
			otherApprovedMe = true
		}
		if approval.UserID == from.ID {
			iApprovedOther = true
		}
	}

	if !otherApprovedMe {
		allowed, err := s.acceptsFrom(ctx, to, from)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrCannotChat
		}
	}

	_, write, err := s.Availability(ctx, to.ID)
	if err != nil {
		return nil, err
	}
	if !write {
		return nil, ErrCannotChat
	}

	blocked, err := s.blockings.Exists(ctx, to.ID, from.ID)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrBlocked
	}

	message, err := s.queries.ChatMessageCreate(ctx, sqlc.ChatMessageCreateParams{
		ID:         s.newID(),
		FromUserID: from.ID,
		ToUserID:   &to.ID,
		Text:       cleanText(text),
		FileID:     fileID(file),
	})
	if err != nil {
		return nil, fmt.Errorf("chat: write the message: %w", err)
	}

	if !iApprovedOther {
		if err := s.queries.ChatApprovalCreate(ctx, sqlc.ChatApprovalCreateParams{
			ID:      s.newID(),
			UserID:  from.ID,
			OtherID: to.ID,
		}); err != nil {
			return nil, fmt.Errorf("chat: write the approval: %w", err)
		}
	}

	packed, err := s.PackMessageLiteFor1on1(ctx, &message)
	if err != nil {
		return nil, err
	}

	if to.IsLocal() {
		s.markUserUnread(to.ID, from.ID, message.ID)
	}
	if from.IsLocal() {
		s.publishUser(from.ID, to.ID, stream.EventChatMessage, packed)
	}
	if to.IsLocal() {
		s.publishUser(to.ID, from.ID, stream.EventChatMessage, packed)
	}

	if to.IsLocal() {
		s.after(3*time.Second, func() {
			s.deliverUserMessage(message, from.ID, to)
		})
	}

	return packed, nil
}

// CreateMessageToRoom writes a message to a room.
//
// The rules are the ones of the upstream createMessageToRoom: only a member
// may write, and every other member that did not mute the room is told of the
// message when it stays unread.
func (s *Service) CreateMessageToRoom(ctx context.Context, from *sqlc.User, room *sqlc.ChatRoom, text *string, file *sqlc.DriveFile) (map[string]any, error) {
	members, err := s.roomMembers(ctx, room)
	if err != nil {
		return nil, err
	}

	member := false
	others := make([]sqlc.ChatRoomMembership, 0, len(members))
	for _, membership := range members {
		if membership.UserID == from.ID {
			member = true
			continue
		}
		others = append(others, membership)
	}
	if !member {
		return nil, ErrNotMember
	}

	message, err := s.queries.ChatMessageCreate(ctx, sqlc.ChatMessageCreateParams{
		ID:         s.newID(),
		FromUserID: from.ID,
		ToRoomID:   &room.ID,
		Text:       cleanText(text),
		FileID:     fileID(file),
	})
	if err != nil {
		return nil, fmt.Errorf("chat: write the message: %w", err)
	}

	packed, err := s.PackMessageLiteForRoom(ctx, &message)
	if err != nil {
		return nil, err
	}

	s.publishRoom(room.ID, stream.EventChatMessage, packed)

	recipients := make([]string, 0, len(others))
	for _, membership := range others {
		if membership.IsMuted {
			continue
		}
		if !s.isLocalUser(ctx, membership.UserID) {
			continue
		}
		s.markRoomUnread(membership.UserID, room.ID, message.ID)
		recipients = append(recipients, membership.UserID)
	}

	if len(recipients) > 0 {
		s.after(3*time.Second, func() {
			s.deliverRoomMessage(message, room.ID, recipients)
		})
	}

	return packed, nil
}

// acceptsFrom reports whether the recipient accepts a message from the sender.
//
// The rules are the ones of the upstream createMessageToUser: an account that
// did not approve the sender accepts only the accounts its scope names.
func (s *Service) acceptsFrom(ctx context.Context, to, from *sqlc.User) (bool, error) {
	switch to.ChatScope {
	case "none":
		return false, nil
	case "followers":
		return s.followings.Exists(ctx, from.ID, to.ID)
	case "following":
		return s.followings.Exists(ctx, to.ID, from.ID)
	case "mutual":
		follows, err := s.followings.Exists(ctx, from.ID, to.ID)
		if err != nil || !follows {
			return false, err
		}
		return s.followings.Exists(ctx, to.ID, from.ID)
	}
	return true, nil
}

// deliverUserMessage tells the recipient of a one-to-one message that it is
// still unread.
func (s *Service) deliverUserMessage(message sqlc.ChatMessage, otherID string, to *sqlc.User) {
	if !s.hasUserUnread(to.ID, otherID) {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	packed, err := s.PackMessageDetailed(ctx, &message, to)
	if err != nil {
		return
	}

	s.publishMain(to.ID, stream.EventNewChatMessage, packed)
	if s.pushes != nil {
		_ = s.pushes.Push(ctx, to.ID, stream.EventNewChatMessage, packed)
	}
}

// deliverRoomMessage tells the members of a room that its message is still
// unread.
func (s *Service) deliverRoomMessage(message sqlc.ChatMessage, roomID string, recipients []string) {
	unread := make([]string, 0, len(recipients))
	for _, userID := range recipients {
		if s.hasRoomUnread(userID, roomID) {
			unread = append(unread, userID)
		}
	}
	if len(unread) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	packed, err := s.PackMessageDetailed(ctx, &message, nil)
	if err != nil {
		return
	}

	for _, userID := range unread {
		s.publishMain(userID, stream.EventNewChatMessage, packed)
		if s.pushes != nil {
			_ = s.pushes.Push(ctx, userID, stream.EventNewChatMessage, packed)
		}
	}
}

// FindMessage returns the message, or nil when it is not there.
func (s *Service) FindMessage(ctx context.Context, messageID string) (*sqlc.ChatMessage, error) {
	message, err := s.queries.ChatMessageOfID(ctx, messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("chat: read the message: %w", err)
	}
	return &message, nil
}

// FindMyMessage returns the message when the caller wrote it.
func (s *Service) FindMyMessage(ctx context.Context, userID, messageID string) (*sqlc.ChatMessage, error) {
	message, err := s.queries.ChatMessageOfIDAndSender(ctx, sqlc.ChatMessageOfIDAndSenderParams{
		ID:         messageID,
		FromUserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("chat: read the message: %w", err)
	}
	return &message, nil
}

// DeleteMessage takes a message away and tells the accounts that watched it.
func (s *Service) DeleteMessage(ctx context.Context, message *sqlc.ChatMessage) error {
	if err := s.queries.ChatMessageDelete(ctx, message.ID); err != nil {
		return fmt.Errorf("chat: delete the message: %w", err)
	}

	if message.ToUserID != nil {
		if s.isLocalUser(ctx, message.FromUserID) {
			s.publishUser(message.FromUserID, *message.ToUserID, stream.EventChatDeleted, message.ID)
		}
		if s.isLocalUser(ctx, *message.ToUserID) {
			s.publishUser(*message.ToUserID, message.FromUserID, stream.EventChatDeleted, message.ID)
		}
		return nil
	}
	if message.ToRoomID != nil {
		s.publishRoom(*message.ToRoomID, stream.EventChatDeleted, message.ID)
	}
	return nil
}

// UserTimeline answers a page of a one-to-one conversation.
func (s *Service) UserTimeline(ctx context.Context, meID, otherID string, limit int, sinceID, untilID *string) ([]sqlc.ChatMessage, error) {
	return s.queries.ChatUserTimeline(ctx, sqlc.ChatUserTimelineParams{
		Me:        meID,
		Other:     otherID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// RoomTimeline answers a page of a room.
func (s *Service) RoomTimeline(ctx context.Context, roomID string, limit int, sinceID, untilID *string) ([]sqlc.ChatMessage, error) {
	return s.queries.ChatRoomTimeline(ctx, sqlc.ChatRoomTimelineParams{
		RoomID:    roomID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// UserHistory answers the newest message of every one-to-one conversation.
func (s *Service) UserHistory(ctx context.Context, meID string, limit int) ([]sqlc.ChatMessage, error) {
	rows, err := s.queries.ChatUserHistory(ctx, sqlc.ChatUserHistoryParams{
		Me:    meID,
		Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("chat: read the history: %w", err)
	}

	out := make([]sqlc.ChatMessage, 0, len(rows))
	for _, row := range rows {
		out = append(out, sqlc.ChatMessage{
			ID:         row.ID,
			FromUserID: row.FromUserID,
			ToUserID:   row.ToUserID,
			ToRoomID:   row.ToRoomID,
			Text:       row.Text,
			URI:        row.URI,
			Reads:      row.Reads,
			FileID:     row.FileID,
			Reactions:  row.Reactions,
		})
	}
	return out, nil
}

// RoomHistory answers the newest message of every room of the account.
func (s *Service) RoomHistory(ctx context.Context, meID string, limit int) ([]sqlc.ChatMessage, error) {
	rows, err := s.queries.ChatRoomHistory(ctx, sqlc.ChatRoomHistoryParams{
		Me:    meID,
		Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("chat: read the history: %w", err)
	}

	out := make([]sqlc.ChatMessage, 0, len(rows))
	for _, row := range rows {
		out = append(out, sqlc.ChatMessage{
			ID:         row.ID,
			FromUserID: row.FromUserID,
			ToUserID:   row.ToUserID,
			ToRoomID:   row.ToRoomID,
			Text:       row.Text,
			URI:        row.URI,
			Reads:      row.Reads,
			FileID:     row.FileID,
			Reactions:  row.Reactions,
		})
	}
	return out, nil
}

// SearchMessages answers the messages that hold the words.
func (s *Service) SearchMessages(ctx context.Context, meID, query string, limit int, userID, roomID *string) ([]sqlc.ChatMessage, error) {
	return s.queries.ChatMessagesSearch(ctx, sqlc.ChatMessagesSearchParams{
		Me:     meID,
		UserID: userID,
		RoomID: roomID,
		Q:      escapeLike(query),
		Limit:  int32(limit),
	})
}

// MessagesOfFile answers the messages that carry a file.
func (s *Service) MessagesOfFile(ctx context.Context, fileID string, limit int, sinceID, untilID *string) ([]sqlc.ChatMessage, error) {
	return s.queries.ChatMessagesOfFile(ctx, sqlc.ChatMessagesOfFileParams{
		FileID:    fileID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// React adds a reaction to a message.
//
// The rules are the ones of the upstream ChatService.react: an account may
// react to a message of another account, the room needs the account to be a
// member, and the message keeps at most a hundred reactions.
func (s *Service) React(ctx context.Context, messageID, userID, raw string) error {
	reaction, err := s.normalizeReaction(ctx, raw, true)
	if err != nil {
		return err
	}

	message, err := s.FindMessage(ctx, messageID)
	if err != nil {
		return err
	}
	if message == nil {
		return ErrMessageAccess
	}
	if message.FromUserID == userID {
		return ErrMessageAccess
	}
	if message.ToRoomID == nil && (message.ToUserID == nil || *message.ToUserID != userID) {
		return ErrMessageAccess
	}

	room, err := s.roomOfMessage(ctx, message)
	if err != nil {
		return err
	}
	if room != nil {
		member, err := s.IsRoomMember(ctx, room, userID)
		if err != nil {
			return err
		}
		if !member {
			return ErrMessageAccess
		}
	}

	if len(message.Reactions) >= MaxReactionsPerMessage {
		return ErrTooManyReactions
	}

	if err := s.queries.ChatMessageAppendReaction(ctx, sqlc.ChatMessageAppendReactionParams{
		ID:   message.ID,
		Pair: userID + "/" + reaction,
	}); err != nil {
		return fmt.Errorf("chat: write the reaction: %w", err)
	}

	if room != nil {
		packedUser, err := s.packUser(ctx, userID, nil)
		if err != nil {
			return err
		}
		s.publishRoom(room.ID, stream.EventChatReact, map[string]any{
			"messageId": message.ID,
			"user":      packedUser,
			"reaction":  reaction,
		})
		return nil
	}

	body := map[string]any{"messageId": message.ID, "reaction": reaction}
	s.publishUser(message.FromUserID, *message.ToUserID, stream.EventChatReact, body)
	s.publishUser(*message.ToUserID, message.FromUserID, stream.EventChatReact, body)
	return nil
}

// Unreact takes a reaction away from a message.
//
// The rules are the ones of the upstream ChatService.unreact: a room needs
// the account to be a member, and a one-to-one conversation needs the
// account to be one of the two.
func (s *Service) Unreact(ctx context.Context, messageID, userID, raw string) error {
	reaction, err := s.normalizeReaction(ctx, raw, false)
	if err != nil {
		return err
	}

	message, err := s.FindMessage(ctx, messageID)
	if err != nil {
		return err
	}
	if message == nil {
		return ErrMessageAccess
	}

	room, err := s.roomOfMessage(ctx, message)
	if err != nil {
		return err
	}
	if room != nil {
		member, err := s.IsRoomMember(ctx, room, userID)
		if err != nil {
			return err
		}
		if !member {
			return ErrMessageAccess
		}
	} else if message.FromUserID != userID && (message.ToUserID == nil || *message.ToUserID != userID) {
		return ErrMessageAccess
	}

	if err := s.queries.ChatMessageRemoveReaction(ctx, sqlc.ChatMessageRemoveReactionParams{
		ID:   message.ID,
		Pair: userID + "/" + reaction,
	}); err != nil {
		return fmt.Errorf("chat: remove the reaction: %w", err)
	}

	if room != nil {
		packedUser, err := s.packUser(ctx, userID, nil)
		if err != nil {
			return err
		}
		s.publishRoom(room.ID, stream.EventChatUnreact, map[string]any{
			"messageId": message.ID,
			"user":      packedUser,
			"reaction":  reaction,
		})
		return nil
	}

	body := map[string]any{"messageId": message.ID, "reaction": reaction}
	s.publishUser(message.FromUserID, *message.ToUserID, stream.EventChatUnreact, body)
	s.publishUser(*message.ToUserID, message.FromUserID, stream.EventChatUnreact, body)
	return nil
}

// normalizeReaction renders a reaction the way the chat stores it.
func (s *Service) normalizeReaction(ctx context.Context, raw string, checkEmoji bool) (string, error) {
	if match := customEmojiPattern.FindStringSubmatch(raw); match != nil {
		name, err := emoji.CanonicalName(match[1])
		if err != nil {
			return "", ErrInvalidEmoji
		}
		if checkEmoji {
			found, err := s.emojis.FindByName(ctx, name)
			if err != nil {
				return "", err
			}
			if found == nil {
				return "", ErrNoSuchEmoji
			}
		}
		return ":" + name + ":", nil
	}

	reaction, ok := normalizeEmojiString(raw)
	if !ok {
		return "", ErrInvalidEmoji
	}
	return reaction, nil
}
