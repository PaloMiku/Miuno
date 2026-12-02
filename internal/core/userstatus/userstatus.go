/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package userstatus keeps the status an account sets for itself: the emoji
// and the short name it shows beside its own, the moment the status ends at,
// and the presence it chose by hand.
//
// The upstream backend has no status of the kind, so the package belongs to
// the port alone and does not federate: a status is read on the instance it
// was written on and nowhere else.
package userstatus

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The limits of a status.
const (
	// EmojiLimit is the room an emoji takes. An emoji holds a few code points
	// at most, so thirty-two characters hold every emoji of the instance and
	// refuse a status name pasted into the field of the emoji.
	EmojiLimit = 32
	// TextLimit is the number of characters a status name may hold, the
	// emoji it starts with counted in.
	TextLimit = 40
)

// IsValidPresence answers whether the presence is one of the four the menu
// of the client offers.
func IsValidPresence(presence string) bool {
	switch presence {
	case sqlc.PresenceOnline, sqlc.PresenceBusy, sqlc.PresenceDND, sqlc.PresenceInvisibility:
		return true
	}
	return false
}

// Service reads and writes the statuses of the accounts.
type Service struct {
	queries *sqlc.Queries
}

// NewService returns a Service that reads from the given queries.
func NewService(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// Set writes the status of an account.
//
// The emoji and the name may each be empty on its own. An expiry in the past
// is refused rather than written, for a status that is over the moment it is
// set is a status the account never wanted.
func (s *Service) Set(ctx context.Context, userID, emoji, text, presence string, expiresAt *time.Time) (*sqlc.UserStatus, error) {
	if !IsValidPresence(presence) {
		return nil, errors.New("userstatus: the presence is not one of the four")
	}
	if len([]rune(emoji)) > EmojiLimit {
		return nil, errors.New("userstatus: the emoji is too long")
	}
	if len([]rune(text)) > TextLimit {
		return nil, errors.New("userstatus: the name of the status is too long")
	}
	if expiresAt != nil && expiresAt.Before(time.Now()) {
		return nil, errors.New("userstatus: the status ends before it starts")
	}

	status, err := s.queries.UserStatusUpsert(ctx, sqlc.UserStatusUpsertParams{
		UserID:    userID,
		Emoji:     emoji,
		Text:      text,
		ExpiresAt: momentAt(expiresAt),
		Presence:  presence,
	})
	if err != nil {
		return nil, fmt.Errorf("userstatus: write the status: %w", err)
	}
	return &status, nil
}

// Clear takes the status of an account away, emoji, name and expiry. The
// presence is left to the account: a presence is a state of being, not a
// decoration, so clearing the status of an account does not flip its
// presence back.
func (s *Service) Clear(ctx context.Context, userID string) error {
	err := s.queries.UserStatusClear(ctx, userID)
	if err != nil {
		return fmt.Errorf("userstatus: clear the status: %w", err)
	}
	return nil
}

// Of reads the status of an account.
//
// A status that ran out reads as no status: the emoji and the name are laid
// aside at the moment the account is read, and the row keeps only the
// presence, which outlives an expiry the way a state of being does. Nothing
// cleans the rows up, because a status nobody reads costs a row and nothing
// else.
func (s *Service) Of(ctx context.Context, userID string) (*sqlc.UserStatus, error) {
	status, err := s.read(ctx, userID)
	if err != nil || status == nil {
		return status, err
	}
	Expire(status)
	return status, nil
}

// Expire lays aside the emoji, the name and the expiry of a status that ran
// out. The presence is left to the account, because a presence is a state of
// being and outlives its expiry.
func Expire(status *sqlc.UserStatus) {
	if status == nil {
		return
	}
	if sqlc.HasMoment(status.ExpiresAt) && sqlc.Moment(status.ExpiresAt).Before(time.Now()) {
		status.Emoji = nil
		status.Text = nil
		status.ExpiresAt = pgtype.Timestamptz{}
	}
}

// read answers the row of the account, or nil when the account never set a
// status.
func (s *Service) read(ctx context.Context, userID string) (*sqlc.UserStatus, error) {
	status, err := s.queries.UserStatusOf(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("userstatus: read the status: %w", err)
	}
	return &status, nil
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
