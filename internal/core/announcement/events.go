/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package announcement

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/stream"
)

// publishCreated tells the accounts about an announcement that is shown.
//
// The rules are the ones of the upstream AnnouncementService: an announcement
// of an account is told to that account on the main channel of the account,
// and an announcement of the instance is told to every account with a
// broadcast.
func publishCreated(userID *string, packed map[string]any) {
	body := map[string]any{"announcement": packed}

	if userID != nil {
		stream.Default.Publish(stream.Event{
			Type: "mainStream",
			Body: stream.MainStreamEvent{
				UserID: *userID,
				Type:   stream.EventAnnouncementCreated,
				Body:   body,
			},
		})
		return
	}

	stream.Default.Publish(stream.Event{
		Type: "broadcastStream",
		Body: stream.BroadcastStreamEvent{
			Type: stream.EventAnnouncementCreated,
			Body: body,
		},
	})
}

// publishReadAll tells the connections of an account that it read every
// announcement.
//
// The rules are the ones of the upstream AnnouncementService.
func publishReadAll(userID string) {
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   stream.EventReadAllAnnouncements,
			Body:   nil,
		},
	})
}

// Unread returns the announcements the account has not read.
//
// The rules are the ones of the upstream AnnouncementService.getUnreadAnnouncements:
// an announcement that is not shown, that is silent, that belongs to another
// account or that the account has read already is left out.
func (s *Service) Unread(ctx context.Context, userID string) ([]sqlc.Announcement, error) {
	found, err := s.queries.AnnouncementUnread(ctx, &userID)
	if err != nil {
		return nil, fmt.Errorf("announcement: read the announcements that are not read: %w", err)
	}
	return found, nil
}
