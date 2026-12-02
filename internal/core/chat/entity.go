/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// packUser renders an account in the light form of the chat.
func (s *Service) packUser(ctx context.Context, userID string, me *sqlc.User) (map[string]any, error) {
	account, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, nil
	}
	return s.users.Pack(ctx, account, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
}

// packFile renders a file of a message.
func (s *Service) packFile(file *sqlc.DriveFile) (map[string]any, error) {
	if file == nil {
		return nil, nil
	}
	opts := drive.PackOptions{}
	if s.cfg != nil {
		opts.InstanceURL = strings.TrimSuffix(s.cfg.URL, "/")
		opts.MediaProxy = s.cfg.MediaProxy
		opts.VideoThumbnailGenerator = s.cfg.VideoThumbnailGenerator
	}
	return drive.Pack(file, opts)
}

// createdAtOf answers the moment an identifier of the chat holds.
func createdAtOf(id string) (string, error) {
	moment, err := mid.ParseAID(id)
	if err != nil {
		return "", fmt.Errorf("chat: read the moment of %q: %w", id, err)
	}
	return moment.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"), nil
}

// PackMessageLiteFor1on1 renders a message of a one-to-one conversation.
func (s *Service) PackMessageLiteFor1on1(ctx context.Context, message *sqlc.ChatMessage) (map[string]any, error) {
	return s.packMessageLiteFor1on1(ctx, message, nil)
}

// packMessageLiteFor1on1 renders a message with a batch of files.
func (s *Service) packMessageLiteFor1on1(ctx context.Context, message *sqlc.ChatMessage, files map[string]map[string]any) (map[string]any, error) {
	createdAt, err := createdAtOf(message.ID)
	if err != nil {
		return nil, err
	}

	var file any
	if message.FileID != nil {
		file, err = s.fileFrom(ctx, *message.FileID, files)
		if err != nil {
			return nil, err
		}
	}

	reactions := make([]any, 0, len(message.Reactions))
	for _, record := range message.Reactions {
		parts := strings.SplitN(record, "/", 2)
		if len(parts) != 2 {
			continue
		}
		reactions = append(reactions, map[string]any{"reaction": parts[1]})
	}

	return map[string]any{
		"id":         message.ID,
		"createdAt":  createdAt,
		"text":       message.Text,
		"fromUserId": message.FromUserId,
		"toUserId":   textValue(message.ToUserId),
		"fileId":     message.FileID,
		"file":       file,
		"reactions":  reactions,
	}, nil
}

// PackMessagesLiteFor1on1 renders a page of one-to-one messages.
func (s *Service) PackMessagesLiteFor1on1(ctx context.Context, messages []sqlc.ChatMessage) ([]map[string]any, error) {
	files, err := s.packFilesOf(ctx, messages)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(messages))
	for i := range messages {
		packed, err := s.packMessageLiteFor1on1(ctx, &messages[i], files)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// PackMessageLiteForRoom renders a message of a room.
func (s *Service) PackMessageLiteForRoom(ctx context.Context, message *sqlc.ChatMessage) (map[string]any, error) {
	return s.packMessageLiteForRoom(ctx, message, nil, nil)
}

// packMessageLiteForRoom renders a message with a batch of accounts and
// files.
func (s *Service) packMessageLiteForRoom(ctx context.Context, message *sqlc.ChatMessage, users, files map[string]map[string]any) (map[string]any, error) {
	createdAt, err := createdAtOf(message.ID)
	if err != nil {
		return nil, err
	}

	fromUser, err := s.userFrom(ctx, message.FromUserId, users)
	if err != nil {
		return nil, err
	}

	var file any
	if message.FileID != nil {
		file, err = s.fileFrom(ctx, *message.FileID, files)
		if err != nil {
			return nil, err
		}
	}

	reactions := make([]any, 0, len(message.Reactions))
	for _, record := range message.Reactions {
		parts := strings.SplitN(record, "/", 2)
		if len(parts) != 2 {
			continue
		}
		reacted, err := s.userFrom(ctx, parts[0], users)
		if err != nil {
			return nil, err
		}
		if reacted == nil {
			continue
		}
		reactions = append(reactions, map[string]any{
			"user":     reacted,
			"reaction": parts[1],
		})
	}

	return map[string]any{
		"id":         message.ID,
		"createdAt":  createdAt,
		"text":       message.Text,
		"fromUserId": message.FromUserId,
		"fromUser":   fromUser,
		"toRoomId":   textValue(message.ToRoomId),
		"fileId":     message.FileID,
		"file":       file,
		"reactions":  reactions,
	}, nil
}

// PackMessagesLiteForRoom renders a page of room messages.
func (s *Service) PackMessagesLiteForRoom(ctx context.Context, messages []sqlc.ChatMessage) ([]map[string]any, error) {
	users, files, err := s.packUsersAndFilesOf(ctx, messages)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(messages))
	for i := range messages {
		packed, err := s.packMessageLiteForRoom(ctx, &messages[i], users, files)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// PackMessageDetailed renders a message in the detailed form.
func (s *Service) PackMessageDetailed(ctx context.Context, message *sqlc.ChatMessage, me *sqlc.User) (map[string]any, error) {
	return s.packMessageDetailed(ctx, message, me, nil)
}

// hints holds what the packing of a page shares.
type hints struct {
	users map[string]map[string]any
	files map[string]map[string]any
	rooms map[string]map[string]any
}

// packMessageDetailed renders a message with the hints of a page.
func (s *Service) packMessageDetailed(ctx context.Context, message *sqlc.ChatMessage, me *sqlc.User, hint *hints) (map[string]any, error) {
	createdAt, err := createdAtOf(message.ID)
	if err != nil {
		return nil, err
	}

	var pageUsers, pageFiles, pageRooms map[string]map[string]any
	if hint != nil {
		pageUsers = hint.users
		pageFiles = hint.files
		pageRooms = hint.rooms
	}

	fromUser, err := s.userFrom(ctx, message.FromUserId, pageUsers)
	if err != nil {
		return nil, err
	}
	if fromUser == nil {
		fromUser, err = s.packUser(ctx, message.FromUserId, me)
		if err != nil {
			return nil, err
		}
	}

	var toUser any
	if message.ToUserId != nil {
		packed, err := s.userFrom(ctx, *message.ToUserId, pageUsers)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			packed, err = s.packUser(ctx, *message.ToUserId, me)
			if err != nil {
				return nil, err
			}
		}
		toUser = packed
	}

	var toRoom any
	if message.ToRoomId != nil {
		if pageRooms != nil {
			toRoom = pageRooms[*message.ToRoomId]
		}
		if toRoom == nil {
			room, err := s.FindRoom(ctx, *message.ToRoomId)
			if err != nil {
				return nil, err
			}
			if room != nil {
				toRoom, err = s.PackRoom(ctx, room, me)
				if err != nil {
					return nil, err
				}
			}
		}
	}

	var file any
	if message.FileID != nil {
		file, err = s.fileFrom(ctx, *message.FileID, pageFiles)
		if err != nil {
			return nil, err
		}
	}

	reactions := make([]any, 0, len(message.Reactions))
	for _, record := range message.Reactions {
		parts := strings.SplitN(record, "/", 2)
		if len(parts) != 2 {
			continue
		}
		reacted, err := s.userFrom(ctx, parts[0], pageUsers)
		if err != nil {
			return nil, err
		}
		if reacted == nil {
			reacted, err = s.packUser(ctx, parts[0], nil)
			if err != nil {
				return nil, err
			}
		}
		if reacted == nil {
			continue
		}
		reactions = append(reactions, map[string]any{
			"user":     reacted,
			"reaction": parts[1],
		})
	}

	return map[string]any{
		"id":         message.ID,
		"createdAt":  createdAt,
		"text":       message.Text,
		"fromUserId": message.FromUserId,
		"fromUser":   fromUser,
		"toUserId":   message.ToUserId,
		"toUser":     toUser,
		"toRoomId":   message.ToRoomId,
		"toRoom":     toRoom,
		"fileId":     message.FileID,
		"file":       file,
		"reactions":  reactions,
	}, nil
}

// PackMessagesDetailed renders a page of messages in the detailed form.
func (s *Service) PackMessagesDetailed(ctx context.Context, messages []sqlc.ChatMessage, me *sqlc.User) ([]map[string]any, error) {
	if len(messages) == 0 {
		return []map[string]any{}, nil
	}

	userIDs := make([]string, 0, len(messages)*2)
	fileIDs := make([]string, 0, len(messages))
	roomIDs := make([]string, 0, len(messages))
	for i := range messages {
		userIDs = append(userIDs, messages[i].FromUserId)
		if messages[i].ToUserId != nil {
			userIDs = append(userIDs, *messages[i].ToUserId)
		}
		for _, record := range messages[i].Reactions {
			if parts := strings.SplitN(record, "/", 2); len(parts) == 2 {
				userIDs = append(userIDs, parts[0])
			}
		}
		if messages[i].FileID != nil {
			fileIDs = append(fileIDs, *messages[i].FileID)
		}
		if messages[i].ToRoomId != nil {
			roomIDs = append(roomIDs, *messages[i].ToRoomId)
		}
	}

	pageUsers, err := s.packUsersByID(ctx, uniqueStrings(userIDs), me)
	if err != nil {
		return nil, err
	}
	pageFiles, err := s.packFilesByID(ctx, uniqueStrings(fileIDs))
	if err != nil {
		return nil, err
	}
	pageRooms, err := s.packRoomsByID(ctx, uniqueStrings(roomIDs), me)
	if err != nil {
		return nil, err
	}

	page := &hints{users: pageUsers, files: pageFiles, rooms: pageRooms}
	out := make([]map[string]any, 0, len(messages))
	for i := range messages {
		packed, err := s.packMessageDetailed(ctx, &messages[i], me, page)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// PackRoom renders a room.
func (s *Service) PackRoom(ctx context.Context, room *sqlc.ChatRoom, me *sqlc.User) (map[string]any, error) {
	createdAt, err := createdAtOf(room.ID)
	if err != nil {
		return nil, err
	}

	owner, err := s.packUser(ctx, room.OwnerId, me)
	if err != nil {
		return nil, err
	}

	var membership *sqlc.ChatRoomMembership
	var invitation *sqlc.ChatRoomInvitation
	if me != nil && me.ID != room.OwnerId {
		row, err := s.queries.ChatRoomMembershipOfUserRoom(ctx, sqlc.ChatRoomMembershipOfUserRoomParams{
			UserID: me.ID,
			RoomID: room.ID,
		})
		if err == nil {
			membership = &row
		} else if !isNoRows(err) {
			return nil, fmt.Errorf("chat: read the membership: %w", err)
		}

		invited, err := s.queries.ChatRoomInvitationOfRoomUser(ctx, sqlc.ChatRoomInvitationOfRoomUserParams{
			RoomID: room.ID,
			UserID: me.ID,
		})
		if err == nil {
			invitation = &invited
		} else if !isNoRows(err) {
			return nil, fmt.Errorf("chat: read the invitation: %w", err)
		}
	}

	isMuted := membership != nil && membership.IsMuted
	return map[string]any{
		"id":               room.ID,
		"createdAt":        createdAt,
		"name":             room.Name,
		"description":      room.Description,
		"ownerId":          room.OwnerId,
		"owner":            owner,
		"isMuted":          isMuted,
		"invitationExists": invitation != nil,
	}, nil
}

// PackRooms renders a page of rooms.
func (s *Service) PackRooms(ctx context.Context, rooms []sqlc.ChatRoom, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(rooms))
	for i := range rooms {
		packed, err := s.PackRoom(ctx, &rooms[i], me)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// PackRoomInvitation renders an invitation.
func (s *Service) PackRoomInvitation(ctx context.Context, invitation *sqlc.ChatRoomInvitation, me *sqlc.User) (map[string]any, error) {
	createdAt, err := createdAtOf(invitation.ID)
	if err != nil {
		return nil, err
	}

	room, err := s.FindRoom(ctx, invitation.RoomId)
	if err != nil {
		return nil, err
	}
	if room == nil {
		return nil, nil
	}
	packedRoom, err := s.PackRoom(ctx, room, me)
	if err != nil {
		return nil, err
	}

	account, err := s.packUser(ctx, invitation.UserID, me)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id":        invitation.ID,
		"createdAt": createdAt,
		"roomId":    invitation.RoomId,
		"room":      packedRoom,
		"userId":    invitation.UserID,
		"user":      account,
	}, nil
}

// PackRoomInvitations renders a page of invitations.
func (s *Service) PackRoomInvitations(ctx context.Context, invitations []sqlc.ChatRoomInvitation, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(invitations))
	for i := range invitations {
		packed, err := s.PackRoomInvitation(ctx, &invitations[i], me)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			continue
		}
		out = append(out, packed)
	}
	return out, nil
}

// PackInvitation renders the invitation a notification points at.
//
// The notification package takes this method through an interface, so that
// the chat may write notifications without the notifications knowing the
// chat.
func (s *Service) PackInvitation(ctx context.Context, invitationID string, me *sqlc.User) (map[string]any, error) {
	invitation, err := s.FindInvitation(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	if invitation == nil {
		return nil, nil
	}
	return s.PackRoomInvitation(ctx, invitation, me)
}

// PackRoomMembership renders a membership.
func (s *Service) PackRoomMembership(ctx context.Context, membership *sqlc.ChatRoomMembership, me *sqlc.User, withUser, withRoom bool) (map[string]any, error) {
	createdAt, err := createdAtOf(membership.ID)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"id":        membership.ID,
		"createdAt": createdAt,
		"userId":    membership.UserID,
		"roomId":    membership.RoomId,
	}

	if withUser {
		packed, err := s.packUser(ctx, membership.UserID, me)
		if err != nil {
			return nil, err
		}
		out["user"] = packed
	}
	if withRoom {
		room, err := s.FindRoom(ctx, membership.RoomId)
		if err != nil {
			return nil, err
		}
		if room != nil {
			packed, err := s.PackRoom(ctx, room, me)
			if err != nil {
				return nil, err
			}
			out["room"] = packed
		}
	}
	return out, nil
}

// PackRoomMemberships renders a page of memberships.
func (s *Service) PackRoomMemberships(ctx context.Context, memberships []sqlc.ChatRoomMembership, me *sqlc.User, withUser, withRoom bool) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(memberships))
	for i := range memberships {
		packed, err := s.PackRoomMembership(ctx, &memberships[i], me, withUser, withRoom)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// packUsersAndFilesOf reads the accounts and files of a page of messages.
func (s *Service) packUsersAndFilesOf(ctx context.Context, messages []sqlc.ChatMessage) (map[string]map[string]any, map[string]map[string]any, error) {
	userIDs := make([]string, 0, len(messages))
	for i := range messages {
		userIDs = append(userIDs, messages[i].FromUserId)
		for _, record := range messages[i].Reactions {
			if parts := strings.SplitN(record, "/", 2); len(parts) == 2 {
				userIDs = append(userIDs, parts[0])
			}
		}
	}

	pageUsers, err := s.packUsersByID(ctx, uniqueStrings(userIDs), nil)
	if err != nil {
		return nil, nil, err
	}
	pageFiles, err := s.packFilesOf(ctx, messages)
	if err != nil {
		return nil, nil, err
	}
	return pageUsers, pageFiles, nil
}

// packFilesOf reads the files of a page of messages.
func (s *Service) packFilesOf(ctx context.Context, messages []sqlc.ChatMessage) (map[string]map[string]any, error) {
	ids := make([]string, 0, len(messages))
	for i := range messages {
		if messages[i].FileID != nil {
			ids = append(ids, *messages[i].FileID)
		}
	}
	return s.packFilesByID(ctx, uniqueStrings(ids))
}

// packFilesByID reads the files of the given identifiers.
func (s *Service) packFilesByID(ctx context.Context, ids []string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	files, err := s.drives.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		packed, err := s.packFile(file)
		if err != nil {
			return nil, err
		}
		out[file.ID] = packed
	}
	return out, nil
}

// packUsersByID reads the accounts of the given identifiers.
func (s *Service) packUsersByID(ctx context.Context, ids []string, me *sqlc.User) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	accounts, err := s.users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	packed, err := s.users.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	for i, account := range accounts {
		out[account.ID] = packed[i]
	}
	return out, nil
}

// packRoomsByID reads the rooms of the given identifiers.
func (s *Service) packRoomsByID(ctx context.Context, ids []string, me *sqlc.User) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	for _, id := range ids {
		room, err := s.FindRoom(ctx, id)
		if err != nil {
			return nil, err
		}
		if room == nil {
			continue
		}
		packed, err := s.PackRoom(ctx, room, me)
		if err != nil {
			return nil, err
		}
		out[id] = packed
	}
	return out, nil
}

// userFrom answers a packed account of a page, or nil.
func (s *Service) userFrom(_ context.Context, userID string, users map[string]map[string]any) (map[string]any, error) {
	if users == nil {
		return nil, nil
	}
	return users[userID], nil
}

// fileFrom answers a packed file of a page, or reads it.
func (s *Service) fileFrom(ctx context.Context, fileID string, files map[string]map[string]any) (any, error) {
	if files != nil {
		if packed, ok := files[fileID]; ok {
			return packed, nil
		}
	}
	file, err := s.drives.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, nil
	}
	return s.packFile(file)
}

// isNoRows reports whether the error is the absence of a row.
func isNoRows(err error) bool {
	return err != nil && (pgx.ErrNoRows == err)
}

// uniqueStrings answers the identifiers once, in order.
func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
