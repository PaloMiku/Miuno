/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package bubblegame holds the records of the bubble game and the ranking
// they make.
//
// The upstream implementation lives in
// packages/backend/src/server/api/endpoints/bubble-game and in
// packages/backend/src/models/BubbleGameRecord.ts. The feature was retired
// and its table with it, so the table comes back with migrations/0060 and the
// package starts from it.
//
// The seed of a record is the moment the game started, written by the client
// as the number of milliseconds of a Date. A record whose seed is in the
// future or older than five hours is refused: a game that starts in the
// future cannot have been played, and one that started long ago is not a game
// of this session.
package bubblegame

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ErrInvalidSeed is returned when the seed of a record is not a moment a
// game of this session could have started at.
var ErrInvalidSeed = errors.New("bubble game: the seed is invalid")

// The age after which a seed is refused, and the length of the ranking.
const (
	// seedAge is the time a game may have started before the record of it
	// is written.
	seedAge = 5 * time.Hour
	// rankingAge is the time a record stays in the ranking.
	rankingAge = 7 * 24 * time.Hour
)

// Service keeps the records of the bubble game.
type Service struct {
	queries *sqlc.Queries
}

// NewService returns a Service that works on the given queries.
func NewService(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// Record is the set of properties of a record.
type Record struct {
	// Score is the score of the game.
	Score int32
	// Seed is the moment the game started, as the client wrote it.
	Seed string
	// Logs is the log of the moves, already written as JSON.
	Logs []byte
	// GameMode is the mode of the game.
	GameMode string
	// GameVersion is the version of the client that played it.
	GameVersion int32
}

// Register writes a record of the account.
//
// The moment of the record is the moment the game started, so that the
// ranking of a week and the meaning of the record agree with the upstream
// backend. A seed that names no moment, one that is in the future and one
// older than five hours are refused.
func (s *Service) Register(ctx context.Context, userID string, record Record, now time.Time) error {
	seededAt, err := SeedMoment(record.Seed, now)
	if err != nil {
		return err
	}

	err = s.queries.BubbleGameRecordInsert(ctx, sqlc.BubbleGameRecordInsertParams{
		ID:          mid.AID(now),
		UserID:      userID,
		SeededAt:    pgtype.Timestamptz{Time: seededAt, Valid: true},
		Seed:        record.Seed,
		GameVersion: record.GameVersion,
		GameMode:    record.GameMode,
		Score:       record.Score,
		Logs:        record.Logs,
	})
	if err != nil {
		return fmt.Errorf("bubble game: write the record: %w", err)
	}
	return nil
}

// Ranking returns the ten best records of a mode of the last seven days.
func (s *Service) Ranking(ctx context.Context, gameMode string, now time.Time) ([]sqlc.BubbleGameRecord, error) {
	records, err := s.queries.BubbleGameRanking(ctx, sqlc.BubbleGameRankingParams{
		GameMode: gameMode,
		Since:    pgtype.Timestamptz{Time: now.Add(-rankingAge), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("bubble game: read the ranking: %w", err)
	}
	return records, nil
}

// SeedMoment reads the moment of a seed.
//
// The upstream endpoint reads the seed with parseInt, which takes the digits
// at the beginning of the text and ignores the rest, so the port does the
// same: a seed that begins with no digits, one in the future and one older
// than five hours are invalid.
func SeedMoment(seed string, now time.Time) (time.Time, error) {
	millis, ok := leadingInteger(seed)
	if !ok {
		return time.Time{}, ErrInvalidSeed
	}

	moment := time.UnixMilli(millis)
	if moment.After(now) || moment.Before(now.Add(-seedAge)) {
		return time.Time{}, ErrInvalidSeed
	}
	return moment, nil
}

// leadingInteger reads the integer at the beginning of a text the way
// parseInt does: leading white space, an optional sign and the digits that
// follow it.
func leadingInteger(text string) (int64, bool) {
	text = strings.TrimLeftFunc(text, unicode.IsSpace)

	start := 0
	sign := int64(1)
	if start < len(text) && (text[start] == '+' || text[start] == '-') {
		if text[start] == '-' {
			sign = -1
		}
		start++
	}

	end := start
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == start {
		return 0, false
	}

	value, err := strconv.ParseInt(text[start:end], 10, 64)
	if err != nil {
		return 0, false
	}
	return sign * value, true
}
