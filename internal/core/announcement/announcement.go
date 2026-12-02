/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package announcement reads and writes the announcements of the instance.
//
// An announcement is a notice that the instance shows to its accounts. The
// rules are the ones of the upstream AnnouncementService
// (packages/backend/src/core/AnnouncementService.ts) and of the
// AnnouncementEntityService.
package announcement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors of the domain of the announcements.
var (
	// ErrNoSuchAnnouncement is returned when there is no such announcement.
	ErrNoSuchAnnouncement = errors.New("announcement: no such announcement")
)

// Service reads and writes the announcements of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// FindByID returns the announcement with the given identifier.
//
// It returns nil when there is no such announcement.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.Announcement, error) {
	announcement, err := s.queries.AnnouncementOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("announcement: look up the announcement: %w", err)
	}
	return &announcement, nil
}

// ListOptions describes a request for a list of announcements.
type ListOptions struct {
	// UserID is the identifier of the account the list belongs to.
	//
	// The announcements of the instance are listed as well.
	UserID *string
	// IsActive keeps only the announcements that are shown, or only the ones
	// that are not.
	IsActive bool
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

// List returns the announcements that match the given options.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.Announcement, error) {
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
		found, err = s.queries.AnnouncementListAsc(ctx, sqlc.AnnouncementListAscParams{
			UserID:  opts.UserID,
			Active:  opts.IsActive,
			Now:     now,
			SinceID: bounds.SinceID,
			UntilID: bounds.UntilID,
			Limit:   limit,
		})
	} else {
		found, err = s.queries.AnnouncementList(ctx, sqlc.AnnouncementListParams{
			UserID:  opts.UserID,
			Active:  opts.IsActive,
			Now:     now,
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

// IsRead reports whether the account read the announcement.
func (s *Service) IsRead(ctx context.Context, announcementID, userID string) (bool, error) {
	count, err := s.queries.AnnouncementReadCount(ctx, sqlc.AnnouncementReadCountParams{
		AnnouncementID: announcementID,
		UserID:         userID,
	})
	if err != nil {
		return false, fmt.Errorf("announcement: count the reads: %w", err)
	}
	return count > 0, nil
}

// Read marks the announcement as read by the account.
//
// The rules are the ones of the upstream AnnouncementService.read: the read is
// written once, and the announcement of the account is taken back when it is
// read.
//
// A read that cannot be written is ignored, so that reading an announcement
// that is not there is not an error.
func (s *Service) Read(ctx context.Context, user *sqlc.User, announcementID string) error {
	err := s.queries.AnnouncementReadCreate(ctx, sqlc.AnnouncementReadCreateParams{
		ID:             mid.AID(time.Now()),
		UserID:         user.ID,
		AnnouncementID: announcementID,
	})
	if err != nil {
		// The upstream backend ignores a read that cannot be written.
		return nil
	}

	// The upstream implementation takes back an announcement of the account
	// once it is read.
	userID := user.ID
	if err := s.queries.AnnouncementTakeBack(ctx, sqlc.AnnouncementTakeBackParams{
		ID:     announcementID,
		UserID: &userID,
	}); err != nil {
		return fmt.Errorf("announcement: take back the announcement: %w", err)
	}

	// The upstream backend tells the account that it read every announcement
	// once none is left.
	unread, err := s.Unread(ctx, user.ID)
	if err != nil {
		return err
	}
	if len(unread) == 0 {
		publishReadAll(user.ID)
	}

	return nil
}

// PackOptions configures the packing of an announcement.
type PackOptions struct {
	// Me is the authenticated caller, or nil for an anonymous request.
	Me *sqlc.User
	// IsRead tells whether the caller read the announcement.
	//
	// It is only used when the caller is known.
	IsRead *bool
}

// Pack renders an announcement in the packed form that the API returns.
//
// The rules are the ones of the upstream AnnouncementEntityService.pack.
func (s *Service) Pack(ctx context.Context, a *sqlc.Announcement, opts PackOptions) (map[string]any, error) {
	createdAt, err := mid.ParseAID(a.ID)
	if err != nil {
		return nil, fmt.Errorf("announcement: read the creation time: %w", err)
	}

	out := map[string]any{
		"id":                     a.ID,
		"createdAt":              isoString(createdAt),
		"updatedAt":              nullableISOString(a.UpdatedAt),
		"text":                   a.Text,
		"title":                  a.Title,
		"imageUrl":               nullableString(a.ImageURL),
		"icon":                   a.Icon,
		"display":                a.Display,
		"needConfirmationToRead": a.NeedConfirmationToRead,
		"silence":                a.Silence,
		"forYou":                 opts.Me != nil && a.UserID != nil && *a.UserID == opts.Me.ID,
	}

	// The upstream implementation leaves the state of the read out when
	// nobody signed in.
	if opts.Me != nil {
		read := false
		if opts.IsRead != nil {
			read = *opts.IsRead
		} else {
			read, err = s.IsRead(ctx, a.ID, opts.Me.ID)
			if err != nil {
				return nil, err
			}
		}
		out["isRead"] = read
	}

	return out, nil
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// nullableISOString renders a time that may be missing.
func nullableISOString(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return isoString(t.Time)
}

// nullableString renders a string that may be missing.
func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
//
// The rows of the tree hold their moments in the type of the driver, and a
// column that holds no moment is a column that holds nothing.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}
