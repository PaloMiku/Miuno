/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package notificationstore keeps the notifications of the accounts of the
// instance.
//
// The upstream backend keeps the notifications of an account in a stream of
// Redis and the moment it read them in a key of its own. Both outlive the
// process of the backend, so the notifications of an account survive a restart
// of it. This port keeps them in the database of the instance, in the table of
// the timeline and in the table of the read state, so that they survive a
// restart of it too.
//
// The package stands on its own, because the package of the notifications
// packs the accounts they point at, and the package of the accounts counts the
// notifications that an account has not read. The upstream backend reads the
// same keys of Redis for both.
package notificationstore

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The number of the notifications a user keeps when the configuration does not
// say otherwise.
//
// It is the default of the upstream configuration.
const defaultMaxCount = 500

// ErrDuplicate reports that a notification of that identifier is already
// there.
//
// The upstream backend mints another identifier when its stream refuses the
// one it has, so the port does the same.
var ErrDuplicate = errors.New("notificationstore: the notification is already there")

// Store keeps the timelines of the notifications.
//
// The upstream backend keeps the notifications of a user in a stream of Redis
// and the moment the user read them in a key of its own. This port keeps both
// in the database of the instance.
//
// It is safe for concurrent use.
type Store struct {
	// pool is the database of the instance.
	pool *db.Pool
	// mu guards maxCount.
	mu sync.RWMutex
	// maxCount is the number of notifications a user keeps.
	maxCount int
}

// NewStore returns a store that keeps the notifications in the given database.
//
// A maxCount that is not positive keeps the default number of them.
func NewStore(pool *db.Pool, maxCount int) *Store {
	if maxCount <= 0 {
		maxCount = defaultMaxCount
	}
	return &Store{pool: pool, maxCount: maxCount}
}

// SetMaxCount sets the number of notifications a user keeps.
//
// A number that is not positive keeps the default number of them.
func (s *Store) SetMaxCount(maxCount int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if maxCount <= 0 {
		maxCount = defaultMaxCount
	}
	s.maxCount = maxCount
}

// limit returns the number of notifications a user keeps.
func (s *Store) limit() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.maxCount
}

// Append adds a notification to the timeline of a user.
//
// The timeline keeps the notifications from the oldest to the newest, and the
// oldest ones fall out of it when it grows over the limit.
//
// A notification of an identifier that is already there is refused with
// ErrDuplicate.
func (s *Store) Append(ctx context.Context, userID string, n sqlc.Notification) error {
	if userID == "" {
		return errors.New("notificationstore: the account of the notification is required")
	}
	if n.ID == "" {
		return errors.New("notificationstore: the identifier of the notification is required")
	}

	data, err := encode(n)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("notificationstore: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)

	written, err := q.NotificationTimelineAppend(ctx, sqlc.NotificationTimelineAppendParams{
		ID:     n.ID,
		UserID: userID,
		Data:   data,
	})
	if err != nil {
		return fmt.Errorf("notificationstore: write the notification: %w", err)
	}
	if written == 0 {
		return ErrDuplicate
	}

	// The oldest notifications fall out of the timeline when it grows over the
	// limit.
	if err := q.NotificationTimelineTrim(ctx, sqlc.NotificationTimelineTrimParams{
		UserID: userID,
		Limit:  int32(s.limit()),
	}); err != nil {
		return fmt.Errorf("notificationstore: trim the timeline: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("notificationstore: commit: %w", err)
	}

	return nil
}

// Page returns a page of the timeline of a user.
//
// The page holds the notifications between sinceID and untilID, both of them
// left out. The notifications come from the oldest to the newest when only
// sinceID is given, and from the newest to the oldest otherwise, the way the
// upstream implementation reads its stream.
func (s *Store) Page(ctx context.Context, userID string, sinceID, untilID *string, limit int) ([]sqlc.Notification, error) {
	if limit <= 0 {
		return nil, nil
	}

	q := sqlc.New(s.pool)

	var rows []sqlc.NotificationTimeline
	var err error
	switch {
	case sinceID != nil && untilID == nil:
		// The oldest to the newest.
		rows, err = q.NotificationTimelinePageAsc(ctx, sqlc.NotificationTimelinePageAscParams{
			UserID:  userID,
			SinceID: *sinceID,
			Limit:   int32(limit),
		})
	case sinceID != nil:
		// The newest to the oldest, between the two ends.
		rows, err = q.NotificationTimelinePageBetween(ctx, sqlc.NotificationTimelinePageBetweenParams{
			UserID:  userID,
			UntilID: *untilID,
			SinceID: *sinceID,
			Limit:   int32(limit),
		})
	case untilID != nil:
		// The newest to the oldest.
		rows, err = q.NotificationTimelinePageBefore(ctx, sqlc.NotificationTimelinePageBeforeParams{
			UserID:  userID,
			UntilID: *untilID,
			Limit:   int32(limit),
		})
	default:
		// The newest to the oldest.
		rows, err = q.NotificationTimelinePageNewest(ctx, sqlc.NotificationTimelinePageNewestParams{
			UserID: userID,
			Limit:  int32(limit),
		})
	}
	if err != nil {
		return nil, fmt.Errorf("notificationstore: read the notifications: %w", err)
	}

	out := make([]sqlc.Notification, 0, len(rows))
	for i := range rows {
		n, err := decode(rows[i].Data)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}

	return out, nil
}

// Flush throws the timeline of a user away.
func (s *Store) Flush(ctx context.Context, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("notificationstore: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)

	if err := q.NotificationTimelineFlush(ctx, userID); err != nil {
		return fmt.Errorf("notificationstore: throw the timeline away: %w", err)
	}
	if err := q.NotificationReadStateFlush(ctx, userID); err != nil {
		return fmt.Errorf("notificationstore: throw the read state away: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("notificationstore: commit: %w", err)
	}

	return nil
}

// MarkRead remembers the notification a user read last.
func (s *Store) MarkRead(ctx context.Context, userID, id string) error {
	if err := sqlc.New(s.pool).NotificationReadStateSet(ctx, sqlc.NotificationReadStateSetParams{
		UserID:         userID,
		NotificationID: id,
	}); err != nil {
		return fmt.Errorf("notificationstore: write the read state: %w", err)
	}

	return nil
}

// LatestRead returns the notification a user read last.
//
// The second value tells whether the user read any notification at all.
func (s *Store) LatestRead(ctx context.Context, userID string) (string, bool, error) {
	id, err := sqlc.New(s.pool).NotificationReadStateOf(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("notificationstore: read the read state: %w", err)
	}

	return id, true, nil
}

// Latest returns the newest notification of a user.
//
// The second value tells whether the user has any notification at all.
func (s *Store) Latest(ctx context.Context, userID string) (sqlc.Notification, bool, error) {
	row, err := sqlc.New(s.pool).NotificationTimelineLatest(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Notification{}, false, nil
	}
	if err != nil {
		return sqlc.Notification{}, false, fmt.Errorf("notificationstore: read the notification: %w", err)
	}

	n, err := decode(row.Data)
	if err != nil {
		return sqlc.Notification{}, false, err
	}

	return n, true, nil
}

// Unread returns the number of the notifications a user has not read.
//
// The rules are the ones of the upstream UserEntityService.getNotificationsInfo:
// a user that read nothing has every notification of its timeline unread, and
// a user that read something has the notifications that came after the one it
// read last.
func (s *Store) Unread(ctx context.Context, userID string) (int, error) {
	latestRead, ok, err := s.LatestRead(ctx, userID)
	if err != nil {
		return 0, err
	}

	q := sqlc.New(s.pool)

	if !ok {
		count, err := q.NotificationTimelineCount(ctx, userID)
		if err != nil {
			return 0, fmt.Errorf("notificationstore: count the notifications: %w", err)
		}
		return int(count), nil
	}

	count, err := q.NotificationTimelineCountSince(ctx, sqlc.NotificationTimelineCountSinceParams{
		UserID:  userID,
		SinceID: latestRead,
	})
	if err != nil {
		return 0, fmt.Errorf("notificationstore: count the notifications: %w", err)
	}

	// The upstream backend reads the notifications of the timeline from the
	// newest to the one the user read last, and leaves the one it read last
	// out of the number it gets.
	if count == 0 {
		return 0, nil
	}

	return int(count - 1), nil
}
