/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package arcade

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

type Service struct{ queries *sqlc.Queries }

func NewService(q *sqlc.Queries) *Service { return &Service{queries: q} }

type View struct {
	Cells    []int  `json:"cells"`
	Score    int    `json:"score"`
	Best     int    `json:"best"`
	Revision int32  `json:"revision"`
	Status   string `json:"status"`
	Mismatch []int  `json:"mismatch"`
	Elapsed  int64  `json:"elapsed"`
}

func magnitude(value int32) int {
	if value < 0 {
		return -int(value)
	}
	return int(value)
}

func (b *board) view(rev, best int32) View {
	v := View{Cells: b.Visible, Score: b.Score, Status: b.Status, Revision: rev, Best: magnitude(best), Mismatch: []int{}}
	if b.Second >= 0 {
		v.Mismatch = []int{b.First, b.Second}
	}
	if b.Started != 0 && b.Status == "playing" {
		v.Elapsed = max(1, time.Now().UnixMilli()-b.Started)
	}
	return v
}

var ErrInvalid = errors.New("invalid arcade action")

func (s *Service) Play(ctx context.Context, userID, game, command string, revision, action int) (View, error) {
	if command == "start" {
		return s.start(ctx, userID, game, int32(revision))
	}
	row, err := s.queries.ArcadeLoad(ctx, sqlc.ArcadeLoadParams{UserID: userID, Game: game})
	if errors.Is(err, sql.ErrNoRows) && command == "resume" {
		return s.start(ctx, userID, game, 0)
	}
	if err != nil {
		return View{}, err
	}
	var b board
	if err = json.Unmarshal(row.Board, &b); err != nil {
		return View{}, err
	}
	if command == "resume" || revision != int(row.Revision) || !b.move(game, action, time.Now()) {
		return b.view(row.Revision, row.Best), nil
	}
	data, err := json.Marshal(b)
	if err != nil {
		return View{}, err
	}

	// Lower times and fewer attempts rank higher. Zero means no result.
	var result int32
	if game == Tiles || game == Tower {
		result = int32(b.Score)
	} else if b.Status == "won" && b.Score <= 1<<31-1 {
		result = -int32(b.Score)
	}
	saved, err := s.queries.ArcadeMove(ctx, sqlc.ArcadeMoveParams{
		UserID: userID, Game: game, Board: data, Revision: row.Revision, Result: result,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return View{}, ErrInvalid
	}
	if err != nil {
		return View{}, err
	}
	return b.view(saved.Revision, saved.Best), nil
}

func (s *Service) start(ctx context.Context, userID, game string, expected int32) (View, error) {
	b := newBoard(game)
	data, err := json.Marshal(b)
	if err != nil {
		return View{}, err
	}
	saved, err := s.queries.ArcadeStart(ctx, sqlc.ArcadeStartParams{
		UserID: userID, Game: game, Board: data, Expected: expected,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return View{}, ErrInvalid
	}
	if err != nil {
		return View{}, err
	}
	return b.view(saved.Revision, saved.Best), nil
}

type Entry struct {
	UserID   string `json:"-"`
	Username string `json:"username"`
	Best     int    `json:"best"`
}

func (s *Service) LanternRanking(ctx context.Context) ([]Entry, error) {
	rows, err := s.queries.LanternRanking(ctx)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, Entry{UserID: row.UserID, Username: row.Username, Best: magnitude(row.Best)})
	}
	return entries, nil
}

func (s *Service) Ranking(ctx context.Context, game string) ([]Entry, error) {
	rows, err := s.queries.ArcadeRanking(ctx, game)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, Entry{UserID: row.UserID, Username: row.Username, Best: magnitude(row.Best)})
	}
	return entries, nil
}
