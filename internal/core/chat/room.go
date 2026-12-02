/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chat

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// CreateRoom makes a room of the account.
func (s *Service) CreateRoom(ctx context.Context, owner *sqlc.User, name, description string) (*sqlc.ChatRoom, error) {
	room, err := s.queries.ChatRoomCreate(ctx, sqlc.ChatRoomCreateParams{
		ID:          s.newID(),
		Name:        name,
		OwnerID:     owner.ID,
		Description: description,
	})
	if err != nil {
		return nil, fmt.Errorf("chat: write the room: %w", err)
	}
	return &room, nil
}

// UpdateRoom changes the name and the description of a room.
func (s *Service) UpdateRoom(ctx context.Context, room *sqlc.ChatRoom, name, description *string) (*sqlc.ChatRoom, error) {
	updated, err := s.queries.ChatRoomUpdate(ctx, sqlc.ChatRoomUpdateParams{
		ID:               room.ID,
		NameGiven:        name != nil,
		Name:             textOrEmpty(name),
		DescriptionGiven: description != nil,
		Description:      textOrEmpty(description),
	})
	if err != nil {
		return nil, fmt.Errorf("chat: update the room: %w", err)
	}
	return &updated, nil
}

// DeleteRoom takes a room away.
func (s *Service) DeleteRoom(ctx context.Context, room *sqlc.ChatRoom, deleter *sqlc.User) error {
	members, err := s.roomMembers(ctx, room)
	if err != nil {
		return err
	}

	s.mu.Lock()
	for _, membership := range members {
		delete(s.roomUnread[membership.UserID], room.ID)
		s.removeUnread(membership.UserID, "room:"+room.ID)
	}
	s.mu.Unlock()

	if err := s.queries.ChatRoomDelete(ctx, room.ID); err != nil {
		return fmt.Errorf("chat: delete the room: %w", err)
	}

	if deleter != nil {
		moderator, err := s.users.IsModerator(ctx, deleter.ID)
		if err != nil {
			return err
		}
		if moderator {
			if err := moderationlog.New(s.queries).Log(ctx, deleter.ID, "deleteChatRoom", map[string]any{
				"roomId": room.ID,
				"room":   room,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// FindRoom returns the room, or nil when it is not there.
func (s *Service) FindRoom(ctx context.Context, roomID string) (*sqlc.ChatRoom, error) {
	room, err := s.queries.ChatRoomOfID(ctx, roomID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("chat: read the room: %w", err)
	}
	return &room, nil
}

// FindMyRoom returns the room when the account owns it.
func (s *Service) FindMyRoom(ctx context.Context, ownerID, roomID string) (*sqlc.ChatRoom, error) {
	room, err := s.queries.ChatRoomOfIDAndOwner(ctx, sqlc.ChatRoomOfIDAndOwnerParams{
		ID:      roomID,
		OwnerID: ownerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("chat: read the room: %w", err)
	}
	return &room, nil
}

// OwnedRooms answers a page of the rooms the account owns.
func (s *Service) OwnedRooms(ctx context.Context, ownerID string, limit int, sinceID, untilID *string) ([]sqlc.ChatRoom, error) {
	return s.queries.ChatRoomsOfOwner(ctx, sqlc.ChatRoomsOfOwnerParams{
		OwnerID:   ownerID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// IsRoomMember reports whether the account is a member or the owner.
func (s *Service) IsRoomMember(ctx context.Context, room *sqlc.ChatRoom, userID string) (bool, error) {
	if room.OwnerId == userID {
		return true, nil
	}
	return s.hasMembership(ctx, room.ID, userID)
}

// hasMembership reports whether the account holds a membership row.
func (s *Service) hasMembership(ctx context.Context, roomID, userID string) (bool, error) {
	_, err := s.queries.ChatRoomMembershipOfUserRoom(ctx, sqlc.ChatRoomMembershipOfUserRoomParams{
		UserID: userID,
		RoomID: roomID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("chat: read the membership: %w", err)
	}
	return true, nil
}

// HasPermissionToViewRoomTimeline reports whether the account may read the
// timeline of the room.
func (s *Service) HasPermissionToViewRoomTimeline(ctx context.Context, userID string, room *sqlc.ChatRoom) (bool, error) {
	member, err := s.IsRoomMember(ctx, room, userID)
	if err != nil || member {
		return member, err
	}
	return s.users.IsModerator(ctx, userID)
}

// HasPermissionToViewRoomInfo reports whether the account may read the room.
func (s *Service) HasPermissionToViewRoomInfo(ctx context.Context, userID string, room *sqlc.ChatRoom) (bool, error) {
	if room.OwnerId == userID {
		return true, nil
	}
	member, err := s.hasMembership(ctx, room.ID, userID)
	if err != nil || member {
		return member, err
	}

	_, err = s.queries.ChatRoomInvitationOfRoomUser(ctx, sqlc.ChatRoomInvitationOfRoomUserParams{
		RoomID: room.ID,
		UserID: userID,
	})
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("chat: read the invitation: %w", err)
	}

	return s.users.IsModerator(ctx, userID)
}

// HasPermissionToDeleteRoom reports whether the account may delete the room.
func (s *Service) HasPermissionToDeleteRoom(ctx context.Context, userID string, room *sqlc.ChatRoom) (bool, error) {
	if room.OwnerId == userID {
		return true, nil
	}
	return s.users.IsModerator(ctx, userID)
}

// CreateInvitation invites an account to a room.
//
// The rules are the ones of the upstream createRoomInvitation: the invitation
// is the owner's, the account is not a member yet, the account holds no
// invitation yet, and the room has a place. The invitation makes a
// notification.
func (s *Service) CreateInvitation(ctx context.Context, inviter *sqlc.User, room *sqlc.ChatRoom, inviteeID string) (*sqlc.ChatRoomInvitation, error) {
	if inviter.ID == inviteeID {
		return nil, ErrYourself
	}
	if room.OwnerId != inviter.ID {
		return nil, ErrNoSuchRoom
	}

	member, err := s.IsRoomMember(ctx, room, inviteeID)
	if err != nil {
		return nil, err
	}
	if member {
		return nil, ErrAlreadyMember
	}

	_, err = s.queries.ChatRoomInvitationOfRoomUser(ctx, sqlc.ChatRoomInvitationOfRoomUserParams{
		RoomID: room.ID,
		UserID: inviteeID,
	})
	if err == nil {
		return nil, ErrAlreadyInvited
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("chat: read the invitation: %w", err)
	}

	count, err := s.queries.ChatRoomMembershipCount(ctx, room.ID)
	if err != nil {
		return nil, fmt.Errorf("chat: count the members: %w", err)
	}
	if count >= MaxRoomMembers {
		return nil, ErrRoomFull
	}

	invitation, err := s.queries.ChatRoomInvitationCreate(ctx, sqlc.ChatRoomInvitationCreateParams{
		ID:     s.newID(),
		UserID: inviteeID,
		RoomID: room.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("chat: write the invitation: %w", err)
	}

	if s.notifications != nil {
		if err := s.notifications.Create(ctx, inviteeID, sqlc.Notification{
			Type:         "chatRoomInvitationReceived",
			NotifierID:   inviter.ID,
			InvitationID: invitation.ID,
		}); err != nil {
			return nil, err
		}
	}

	return &invitation, nil
}

// SentInvitations answers a page of the invitations of a room.
func (s *Service) SentInvitations(ctx context.Context, roomID string, limit int, sinceID, untilID *string) ([]sqlc.ChatRoomInvitation, error) {
	return s.queries.ChatRoomInvitationsOfRoom(ctx, sqlc.ChatRoomInvitationsOfRoomParams{
		RoomID:    roomID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// ReceivedInvitations answers a page of the invitations of the account.
func (s *Service) ReceivedInvitations(ctx context.Context, userID string, limit int, sinceID, untilID *string) ([]sqlc.ChatRoomInvitation, error) {
	return s.queries.ChatRoomInvitationsOfUser(ctx, sqlc.ChatRoomInvitationsOfUserParams{
		UserID:    userID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// FindInvitation returns the invitation, or nil when it is not there.
func (s *Service) FindInvitation(ctx context.Context, invitationID string) (*sqlc.ChatRoomInvitation, error) {
	invitation, err := s.queries.ChatRoomInvitationOfID(ctx, invitationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("chat: read the invitation: %w", err)
	}
	return &invitation, nil
}

// JoinRoom lets the invited account join the room.
func (s *Service) JoinRoom(ctx context.Context, userID, roomID string) error {
	invitation, err := s.queries.ChatRoomInvitationOfRoomUser(ctx, sqlc.ChatRoomInvitationOfRoomUserParams{
		RoomID: roomID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoSuchInvitation
	}
	if err != nil {
		return fmt.Errorf("chat: read the invitation: %w", err)
	}

	count, err := s.queries.ChatRoomMembershipCount(ctx, roomID)
	if err != nil {
		return fmt.Errorf("chat: count the members: %w", err)
	}
	if count >= MaxRoomMembers {
		return ErrRoomFull
	}

	if _, err := s.queries.ChatRoomMembershipCreate(ctx, sqlc.ChatRoomMembershipCreateParams{
		ID:     s.newID(),
		UserID: userID,
		RoomID: roomID,
	}); err != nil {
		return fmt.Errorf("chat: write the membership: %w", err)
	}

	if err := s.queries.ChatRoomInvitationDelete(ctx, invitation.ID); err != nil {
		return fmt.Errorf("chat: delete the invitation: %w", err)
	}
	return nil
}

// IgnoreInvitation marks the invitation as ignored.
func (s *Service) IgnoreInvitation(ctx context.Context, userID, roomID string) error {
	invitation, err := s.queries.ChatRoomInvitationOfRoomUser(ctx, sqlc.ChatRoomInvitationOfRoomUserParams{
		RoomID: roomID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoSuchInvitation
	}
	if err != nil {
		return fmt.Errorf("chat: read the invitation: %w", err)
	}

	if err := s.queries.ChatRoomInvitationSetIgnored(ctx, sqlc.ChatRoomInvitationSetIgnoredParams{
		ID:      invitation.ID,
		Ignored: true,
	}); err != nil {
		return fmt.Errorf("chat: ignore the invitation: %w", err)
	}
	return nil
}

// LeaveRoom takes the membership of the account away.
func (s *Service) LeaveRoom(ctx context.Context, userID, roomID string) error {
	membership, err := s.queries.ChatRoomMembershipOfUserRoom(ctx, sqlc.ChatRoomMembershipOfUserRoomParams{
		UserID: userID,
		RoomID: roomID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotMember
	}
	if err != nil {
		return fmt.Errorf("chat: read the membership: %w", err)
	}

	if err := s.queries.ChatRoomMembershipDelete(ctx, membership.ID); err != nil {
		return fmt.Errorf("chat: delete the membership: %w", err)
	}

	s.mu.Lock()
	delete(s.roomUnread[userID], roomID)
	s.removeUnread(userID, "room:"+roomID)
	s.mu.Unlock()
	return nil
}

// MuteRoom changes whether the account mutes the room.
func (s *Service) MuteRoom(ctx context.Context, userID, roomID string, mute bool) error {
	membership, err := s.queries.ChatRoomMembershipOfUserRoom(ctx, sqlc.ChatRoomMembershipOfUserRoomParams{
		UserID: userID,
		RoomID: roomID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotMember
	}
	if err != nil {
		return fmt.Errorf("chat: read the membership: %w", err)
	}

	if err := s.queries.ChatRoomMembershipSetMuted(ctx, sqlc.ChatRoomMembershipSetMutedParams{
		ID:   membership.ID,
		Mute: mute,
	}); err != nil {
		return fmt.Errorf("chat: mute the room: %w", err)
	}
	return nil
}

// RoomMemberships answers a page of the memberships of a room.
func (s *Service) RoomMemberships(ctx context.Context, roomID string, limit int, sinceID, untilID *string) ([]sqlc.ChatRoomMembership, error) {
	return s.queries.ChatRoomMembershipsOfRoom(ctx, sqlc.ChatRoomMembershipsOfRoomParams{
		RoomID:    roomID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// MyMemberships answers a page of the memberships of the account.
func (s *Service) MyMemberships(ctx context.Context, userID string, limit int, sinceID, untilID *string) ([]sqlc.ChatRoomMembership, error) {
	return s.queries.ChatRoomMembershipsOfUser(ctx, sqlc.ChatRoomMembershipsOfUserParams{
		UserID:    userID,
		SinceID:   sinceID,
		UntilID:   untilID,
		Ascending: sinceID != nil && untilID == nil,
		Limit:     int32(limit),
	})
}

// roomMembers answers the memberships of a room, the owner included.
func (s *Service) roomMembers(ctx context.Context, room *sqlc.ChatRoom) ([]sqlc.ChatRoomMembership, error) {
	memberships, err := s.queries.ChatRoomMembershipsAllOfRoom(ctx, room.ID)
	if err != nil {
		return nil, fmt.Errorf("chat: read the memberships: %w", err)
	}

	owner := sqlc.ChatRoomMembership{UserID: room.OwnerId, RoomId: room.ID}
	return append(memberships, owner), nil
}

// roomOfMessage answers the room of a message, or nil when it is one-to-one.
func (s *Service) roomOfMessage(ctx context.Context, message *sqlc.ChatMessage) (*sqlc.ChatRoom, error) {
	if message.ToRoomId == nil {
		return nil, nil
	}
	room, err := s.queries.ChatRoomOfID(ctx, *message.ToRoomId)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchRoom
	}
	if err != nil {
		return nil, fmt.Errorf("chat: read the room: %w", err)
	}
	return &room, nil
}
