/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notificationstore

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// stored is the form a notification takes in the database.
//
// The upstream backend writes the notifications into its stream of Redis as
// plain objects, so the fields that do not belong to the kind of the
// notification stay out.
type stored struct {
	ID               string                      `json:"id"`
	CreatedAt        time.Time                   `json:"createdAt"`
	Type             string                      `json:"type"`
	NotifierID       string                      `json:"notifierId,omitempty"`
	NoteID           string                      `json:"noteId,omitempty"`
	TargetNoteID     string                      `json:"targetNoteId,omitempty"`
	Reaction         string                      `json:"reaction,omitempty"`
	Message          *string                     `json:"message,omitempty"`
	RoleID           string                      `json:"roleId,omitempty"`
	Achievement      string                      `json:"achievement,omitempty"`
	ExportedEntity   string                      `json:"exportedEntity,omitempty"`
	FileID           string                      `json:"fileId,omitempty"`
	AppAccessTokenID *string                     `json:"appAccessTokenId,omitempty"`
	CustomBody       string                      `json:"customBody,omitempty"`
	CustomHeader     *string                     `json:"customHeader,omitempty"`
	CustomIcon       *string                     `json:"customIcon,omitempty"`
	NoteDraftID      string                      `json:"noteDraftId,omitempty"`
	TicketID         string                      `json:"ticketId,omitempty"`
	InvitationID     string                      `json:"invitationId,omitempty"`
	Reactions        []sqlc.NotificationReaction `json:"reactions,omitempty"`
	UserIDs          []string                    `json:"userIds,omitempty"`
}

// encode renders a notification as it is written into the database.
func encode(n sqlc.Notification) ([]byte, error) {
	raw, err := json.Marshal(stored{
		ID:               n.ID,
		CreatedAt:        n.CreatedAt,
		Type:             n.Type,
		NotifierID:       n.NotifierID,
		NoteID:           n.NoteID,
		TargetNoteID:     n.TargetNoteID,
		Reaction:         n.Reaction,
		Message:          n.Message,
		RoleID:           n.RoleID,
		Achievement:      n.Achievement,
		ExportedEntity:   n.ExportedEntity,
		FileID:           n.FileID,
		AppAccessTokenID: n.AppAccessTokenID,
		CustomBody:       n.CustomBody,
		CustomHeader:     n.CustomHeader,
		CustomIcon:       n.CustomIcon,
		NoteDraftID:      n.NoteDraftID,
		TicketID:         n.TicketID,
		InvitationID:     n.InvitationID,
		Reactions:        n.Reactions,
		UserIDs:          n.UserIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("notificationstore: encode the notification: %w", err)
	}

	return raw, nil
}

// decode reads a notification out of the database.
func decode(raw []byte) (sqlc.Notification, error) {
	var in stored
	if err := json.Unmarshal(raw, &in); err != nil {
		return sqlc.Notification{}, fmt.Errorf("notificationstore: decode the notification: %w", err)
	}

	return sqlc.Notification{
		ID:               in.ID,
		CreatedAt:        in.CreatedAt,
		Type:             in.Type,
		NotifierID:       in.NotifierID,
		NoteID:           in.NoteID,
		TargetNoteID:     in.TargetNoteID,
		Reaction:         in.Reaction,
		Message:          in.Message,
		RoleID:           in.RoleID,
		Achievement:      in.Achievement,
		ExportedEntity:   in.ExportedEntity,
		FileID:           in.FileID,
		AppAccessTokenID: in.AppAccessTokenID,
		CustomBody:       in.CustomBody,
		CustomHeader:     in.CustomHeader,
		CustomIcon:       in.CustomIcon,
		NoteDraftID:      in.NoteDraftID,
		TicketID:         in.TicketID,
		InvitationID:     in.InvitationID,
		Reactions:        in.Reactions,
		UserIDs:          in.UserIDs,
	}, nil
}
