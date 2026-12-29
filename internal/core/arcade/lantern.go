// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

package arcade

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

const LanternFrame = "lantern2027"
const LanternFramePath = "/client-assets/lantern/frame.svg"

// A row is shared by both modes. Its private key lets concurrent tabs finish
// independently. Best holds the highest recorded score once a round is
// finished; legacy rows with best=1 only record ownership.
func HasLanternFrame(ctx context.Context, q *sqlc.Queries, userID string) (bool, error) {
	row, err := q.ArcadeLoad(ctx, sqlc.ArcadeLoadParams{UserID: userID, Game: LanternFrame})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return row.Best != 0, err
}

type LanternRound struct {
	Day    string   `json:"day"`
	Cells  [64]int  `json:"cells"`
	Seed   uint32   `json:"seed"`
	Shapes []string `json:"shapes"`
	Ticket string   `json:"ticket"`
	Owned  bool     `json:"owned"`
}

func lanternShapes() []string {
	var shapes []string
	add := func(weight int, patterns ...string) {
		for _, p := range patterns {
			for range weight {
				shapes = append(shapes, p)
			}
		}
	}
	add(4, "1")
	add(5, "11", "1/1", "111", "1/1/1", "11/11")
	add(3, "1111", "1/1/1/1", "11/1", "11/01", "1/11", "01/11")
	add(2, "111/111", "11/11/11", "111/01", "01/111", "1/11/1", "01/11/01")
	add(1, "11111", "1/1/1/1/1", "111/111/111", "111/1/1", "111/001/001", "1/1/111", "001/001/111")
	return shapes
}

// Match the unsigned 32-bit draw in game.ts. Only deals advance this state.
func draw(seed *uint32, n int) int {
	*seed = *seed*1664525 + 1013904223
	return int((uint64(*seed) * uint64(n)) >> 32)
}

func lanternRound(seed uint32, daily bool) LanternRound {
	r := LanternRound{Seed: seed, Shapes: lanternShapes()}
	if daily {
		// Keep the centre 5x5 clear for the first hand and the diagonal
		// clear so no line is already full. The layout has its own stream.
		state := seed ^ 0x20270101
		for i := range r.Cells {
			x, y := i%8, i/8
			if x != y && (x < 2 || y < 2 || x > 6 || y > 6) && draw(&state, 100) < 35 {
				r.Cells[i] = 1 + draw(&state, 3)
			}
		}
	}
	return r
}

func lanternMAC(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func (s *Service) StartLantern(ctx context.Context, userID, mode string, now time.Time) (LanternRound, error) {
	if mode != "normal" && mode != "daily" {
		return LanternRound{}, ErrInvalid
	}
	params := sqlc.ArcadeLoadParams{UserID: userID, Game: LanternFrame}
	row, err := s.queries.ArcadeLoad(ctx, params)
	if errors.Is(err, sql.ErrNoRows) {
		key := make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return LanternRound{}, err
		}
		data, err := json.Marshal(key)
		if err != nil {
			return LanternRound{}, err
		}
		_, err = s.queries.ArcadeStart(ctx, sqlc.ArcadeStartParams{UserID: userID, Game: LanternFrame, Board: data})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return LanternRound{}, err
		}
		row, err = s.queries.ArcadeLoad(ctx, params)
		if err != nil {
			return LanternRound{}, err
		}
	} else if err != nil {
		return LanternRound{}, err
	}
	day := now.In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly)
	var data [5]byte
	if mode == "daily" {
		data[0] = 1
		hash := sha256.Sum256([]byte("lantern-2027-v2-" + day))
		copy(data[1:], hash[:4])
	} else if _, err = rand.Read(data[1:]); err != nil {
		return LanternRound{}, err
	}
	r := lanternRound(binary.BigEndian.Uint32(data[1:]), data[0] == 1)
	r.Day = day
	r.Owned = row.Best != 0
	r.Ticket = hex.EncodeToString(data[:]) + hex.EncodeToString(lanternMAC(row.Board, data[:]))
	return r, nil
}

func (s *Service) FinishLantern(ctx context.Context, userID, ticket, moves string) error {
	row, err := s.queries.ArcadeLoad(ctx, sqlc.ArcadeLoadParams{UserID: userID, Game: LanternFrame})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	data, err := hex.DecodeString(ticket)
	if err != nil || len(data) != 37 || !hmac.Equal(data[5:], lanternMAC(row.Board, data[:5])) {
		return ErrInvalid
	}
	steps, err := hex.DecodeString(moves)
	if err != nil || len(steps) == 0 {
		return ErrInvalid
	}
	r := lanternRound(binary.BigEndian.Uint32(data[1:5]), data[0] == 1)
	score, ok := r.complete(steps)
	if !ok {
		return ErrInvalid
	}
	if _, err = s.queries.ArcadeBest(ctx, sqlc.ArcadeBestParams{UserID: userID, Game: LanternFrame, Result: int32(score)}); err != nil {
		return fmt.Errorf("save lantern score: %w", err)
	}
	return nil
}

// Each move is one byte: slot*64 + top-left cell. Rebuild every hand,
// remove full rows and columns together, then check all remaining placements.
// The score formula matches the browser game.
func (r *LanternRound) complete(steps []byte) (int, bool) {
	var hand [3]string
	deal := func() {
		for i := range hand {
			hand[i] = r.Shapes[draw(&r.Seed, len(r.Shapes))]
		}
	}
	deal()
	score, combo := 0, 0
	for n, b := range steps {
		slot := int(b) / 64
		if slot >= len(hand) || hand[slot] == "" || !r.fit(hand[slot], int(b)%64, true) {
			return 0, false
		}
		placed := strings.Count(hand[slot], "1")
		hand[slot] = ""
		var rows, cols [8]int
		for i, c := range r.Cells {
			if c != 0 {
				rows[i/8]++
				cols[i%8]++
			}
		}
		cleared, count := 0, 0
		for i := 0; i < 8; i++ {
			if rows[i] == 8 {
				count++
			}
			if cols[i] == 8 {
				count++
			}
		}
		for i, c := range r.Cells {
			if c != 0 && (rows[i/8] == 8 || cols[i%8] == 8) {
				r.Cells[i] = 0
				cleared++
			}
		}
		if count > 0 {
			combo++
		} else {
			combo = 0
		}
		score += placed*5 + cleared*10 + count*(count-1)*20 + min(200, max(0, combo-1)*20)
		if n%3 == 2 {
			deal()
		}
	}
	for _, pattern := range hand {
		if pattern == "" {
			continue
		}
		for i := range r.Cells {
			if r.fit(pattern, i, false) {
				return 0, false
			}
		}
	}
	return score, true
}

func (r *LanternRound) fit(pattern string, at int, place bool) bool {
	for y, row := range strings.Split(pattern, "/") {
		for x, v := range row {
			if v != '1' {
				continue
			}
			i := at + y*8 + x
			if at%8+x >= 8 || i >= 64 || r.Cells[i] != 0 {
				return false
			}
			if place {
				r.Cells[i] = 1
			}
		}
	}
	return true
}
