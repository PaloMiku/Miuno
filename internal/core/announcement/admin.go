/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package announcement

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5/pgtype"
)

// announcementUpdatableColumns lists the columns that a change of an
// announcement may write.
//
// The list keeps the names of the columns away from the callers, so that a
// caller may not write a column of its own choosing.
var announcementUpdatableColumns = []string{
	"title",
	"text",
	"imageUrl",
	"icon",
	"display",
	"needConfirmationToRead",
	"forExistingUsers",
	"silence",
	"isActive",
	"autoArchiveAt",
}

// CreateOptions describes an announcement to make.
type CreateOptions struct {
	// Title is the title of the announcement.
	Title string
	// Text is the body of the announcement.
	Text string
	// ImageURL is the address of the picture of the announcement.
	ImageURL *string
	// Icon is the kind of the announcement.
	Icon string
	// Display tells where the announcement is shown.
	Display string
	// ForExistingUsers reports whether the announcement is only shown to the
	// accounts that were there when it was made.
	ForExistingUsers bool
	// Silence reports whether the announcement is shown without a sound.
	Silence bool
	// NeedConfirmationToRead reports whether the announcement has to be
	// confirmed before it counts as read.
	NeedConfirmationToRead bool
	// UserID is the identifier of the account the announcement belongs to.
	//
	// It is nil for an announcement of the instance.
	UserID *string
	// AutoArchiveAt is the moment the announcement is archived at.
	AutoArchiveAt *time.Time
}

// Create makes an announcement.
//
// The rules are the ones of the upstream AnnouncementService.create: an
// announcement that is archived at a moment that has passed is not shown.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.Announcement, error) {
	now := time.Now()
	id := mid.AID(now)

	isActive := opts.AutoArchiveAt == nil || opts.AutoArchiveAt.After(now)

	if err := s.queries.AnnouncementCreate(ctx, sqlc.AnnouncementCreateParams{
		ID:                     id,
		Text:                   opts.Text,
		Title:                  opts.Title,
		ImageURL:               opts.ImageURL,
		Icon:                   opts.Icon,
		Display:                opts.Display,
		NeedConfirmationToRead: opts.NeedConfirmationToRead,
		IsActive:               isActive,
		AutoArchiveAt:          momentAt(opts.AutoArchiveAt),
		ForExistingUsers:       opts.ForExistingUsers,
		Silence:                opts.Silence,
		UserID:                 opts.UserID,
	}); err != nil {
		return nil, fmt.Errorf("announcement: insert the announcement: %w", err)
	}

	created, err := s.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, nil
	}

	// The upstream backend tells the accounts about an announcement that is
	// shown.
	if created.IsActive {
		packed, err := s.Pack(ctx, created, PackOptions{})
		if err != nil {
			return nil, err
		}
		publishCreated(opts.UserID, packed)
	}

	return created, nil
}

// Update changes an announcement.
//
// The rules are the ones of the upstream AnnouncementService.update: only the
// properties that the caller names change, and the moment of the change is
// always written.
func (s *Service) Update(ctx context.Context, id string, sets map[string]any) (*sqlc.Announcement, error) {
	params := sqlc.AnnouncementUpdateParams{ID: id}

	// The value the caller names is written, and the value it does not name
	// stays as it is: the query names every column a change may write and
	// answers each one with the value the row holds when the caller gives
	// none.
	for _, column := range announcementUpdatableColumns {
		value, ok := sets[column]
		if !ok {
			continue
		}
		switch column {
		case "title":
			v := value.(string)
			params.Title = &v
		case "text":
			v := value.(string)
			params.Text = &v
		case "imageUrl":
			// The upstream backend writes the picture of the announcement
			// every time, and an empty picture is no picture: a caller that
			// takes the picture away names it as nothing.
			if text, isText := value.(string); isText {
				params.ImageURL = &text
			} else {
				params.ClearImageURL = true
			}
		case "icon":
			v := value.(string)
			params.Icon = &v
		case "display":
			v := value.(string)
			params.Display = &v
		case "needConfirmationToRead":
			v := value.(bool)
			params.NeedConfirmationToRead = &v
		case "forExistingUsers":
			v := value.(bool)
			params.ForExistingUsers = &v
		case "silence":
			v := value.(bool)
			params.Silence = &v
		case "isActive":
			v := value.(bool)
			params.IsActive = &v
		case "autoArchiveAt":
			moment := value.(pgtype.Timestamptz)
			if moment.Valid {
				params.AutoArchiveAt = moment
			} else {
				// The moment of the archive is nullable in the upstream
				// schema, and an announcement that never archives holds
				// no moment of the archive.
				params.ClearAutoArchiveAt = true
			}
		}
	}

	if err := s.queries.AnnouncementUpdate(ctx, params); err != nil {
		return nil, fmt.Errorf("announcement: update the announcement: %w", err)
	}

	return s.FindByID(ctx, id)
}

// Delete takes an announcement away.
//
// The rules are the ones of the upstream AnnouncementService.delete.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.queries.AnnouncementDelete(ctx, id); err != nil {
		return fmt.Errorf("announcement: delete the announcement: %w", err)
	}
	return nil
}

// AdminListOptions describes a request for a list of announcements for the
// administration.
type AdminListOptions struct {
	// UserID is the identifier of the account the announcements belong to.
	//
	// A nil value asks for the announcements of the instance.
	UserID *string
	// Status tells which announcements the list holds.
	//
	// It holds "all", "active" or "archived".
	Status string
	// SinceID is the identifier of the newest announcement of the list.
	SinceID *string
	// UntilID is the identifier of the oldest announcement of the list.
	UntilID *string
	// SinceDate is the moment of the newest announcement of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest announcement of the list.
	UntilDate *time.Time
	// Limit is the number of announcements the list holds.
	Limit int
}

// AdminList returns the announcements that match the given options.
//
// The rules are the ones of the upstream admin/announcements/list endpoint:
// the list holds the announcements of the instance, unless the caller names
// an account.
func (s *Service) AdminList(ctx context.Context, opts AdminListOptions) ([]sqlc.Announcement, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	limit := int32(opts.Limit)

	// The order of the list is the order of the pagination: a list that names
	// the newest announcement walks down, and one that names the oldest
	// announcement walks up.
	var (
		found []sqlc.Announcement
		err   error
	)
	if bounds.Ascending {
		found, err = s.queries.AnnouncementAdminListAsc(ctx, sqlc.AnnouncementAdminListAscParams{
			Status:  opts.Status,
			Now:     now,
			UserID:  opts.UserID,
			SinceID: bounds.SinceID,
			UntilID: bounds.UntilID,
			Limit:   limit,
		})
	} else {
		found, err = s.queries.AnnouncementAdminList(ctx, sqlc.AnnouncementAdminListParams{
			Status:  opts.Status,
			Now:     now,
			UserID:  opts.UserID,
			SinceID: bounds.SinceID,
			UntilID: bounds.UntilID,
			Limit:   limit,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("announcement: list the announcements: %w", err)
	}
	return found, nil
}

// ReadsOf returns the number of accounts that read each of the given
// announcements.
//
// The rules are the ones of the upstream admin/announcements/list endpoint,
// which counts the reads of every announcement of the list.
func (s *Service) ReadsOf(ctx context.Context, ids []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(ids) == 0 {
		return out, nil
	}

	rows, err := s.queries.AnnouncementReadCounts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("announcement: count the reads: %w", err)
	}

	for _, r := range rows {
		out[r.AnnouncementID] = r.Count
	}
	return out, nil
}
