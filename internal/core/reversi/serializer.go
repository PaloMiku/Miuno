/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package reversi

import (
	"encoding/json"
	"fmt"
)

// Log is one move of a game.
type Log struct {
	// Time is the moment of the move, in milliseconds.
	Time int64
	// Player is the color that moved.
	Player Color
	// Pos is the square of the move.
	Pos int
}

// The operation of a move in the serialized log. The upstream package keeps a
// number there for the operations it may add; 0 is the only one it writes.
const operationPut = 0

// SerializeLogs writes the moves of a game as the rows the column holds.
//
// The moment of a move is written as the distance from the moment of the move
// before it, and the first row holds the moment itself.
func SerializeLogs(logs []Log) [][]int64 {
	out := make([][]int64, 0, len(logs))
	var previous int64
	for i, log := range logs {
		delta := log.Time
		if i > 0 {
			delta = log.Time - previous
		}
		previous = log.Time
		player := int64(0)
		if log.Player == ColorBlack {
			player = 1
		}
		out = append(out, []int64{delta, player, operationPut, int64(log.Pos)})
	}
	return out
}

// DeserializeLogs reads the moves of a game out of the column.
//
// A row that is not a move of a shape this package writes is left out: the
// column is a value a client may have written through the update of the
// settings, and a row that is not a move is not a move.
func DeserializeLogs(rows [][]int64) []Log {
	logs := make([]Log, 0, len(rows))
	var moment int64
	for _, row := range rows {
		if len(row) < 4 || row[2] != operationPut {
			continue
		}
		moment += row[0]
		player := ColorWhite
		if row[1] == 1 {
			player = ColorBlack
		}
		logs = append(logs, Log{Time: moment, Player: player, Pos: int(row[3])})
	}
	return logs
}

// DecodeLogs reads the JSON of the column into the rows of the moves.
func DecodeLogs(raw []byte) ([][]int64, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var rows [][]int64
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("reversi: read the logs: %w", err)
	}
	return rows, nil
}

// EncodeLogs writes the moves of a game as the JSON of the column.
func EncodeLogs(logs []Log) ([]byte, error) {
	raw, err := json.Marshal(SerializeLogs(logs))
	if err != nil {
		return nil, fmt.Errorf("reversi: write the logs: %w", err)
	}
	return raw, nil
}

// Restore rebuilds the board of a game from its map, its rules and its moves.
func Restore(boardMap []string, options Options, logs []Log) *Game {
	game := NewGame(boardMap, options)
	for _, log := range logs {
		game.PutStone(log.Pos)
	}
	return game
}
