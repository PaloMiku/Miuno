/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package reversi

import (
	"slices"
	"testing"
)

// TestTheOpeningBoard answers the stones, the moves and the checksum of the
// board every game starts from.
func TestTheOpeningBoard(t *testing.T) {
	game := NewGame(defaultMap, Options{})

	if game.Turn() != ColorBlack {
		t.Fatalf("the turn is %d, want black", game.Turn())
	}
	if game.BlackCount() != 2 || game.WhiteCount() != 2 {
		t.Fatalf("the board holds %d black and %d white stones", game.BlackCount(), game.WhiteCount())
	}

	var moves []int
	for pos := 0; pos < 64; pos++ {
		if game.CanPut(ColorBlack, pos) {
			moves = append(moves, pos)
		}
	}
	want := []int{19, 26, 37, 44}
	if !slices.Equal(moves, want) {
		t.Fatalf("the moves are %v, want %v", moves, want)
	}

	// The checksum is the one of the text of JSON that the upstream package
	// writes, with the signed 32 bit number the client computes.
	if got := game.CRC32(); got != 1090129541 {
		t.Fatalf("the checksum is %d, want 1090129541", got)
	}
}

// TestAMoveTurnsTheStonesOver checks one move of the opening board.
func TestAMoveTurnsTheStonesOver(t *testing.T) {
	game := NewGame(defaultMap, Options{})

	game.PutStone(19)

	if game.BlackCount() != 4 || game.WhiteCount() != 1 {
		t.Fatalf("the board holds %d black and %d white stones", game.BlackCount(), game.WhiteCount())
	}
	if game.Turn() != ColorWhite {
		t.Fatalf("the turn is %d, want white", game.Turn())
	}
}

// TestALoopedBoardFindsTheStoneAcrossTheEdge checks the rules of a map whose
// edges are joined.
func TestALoopedBoardFindsTheStoneAcrossTheEdge(t *testing.T) {
	board := []Cell{
		CellWhite, CellBlack, CellEmpty, CellEmpty,
		CellBlocked, CellBlocked, CellBlocked, CellBlocked,
	}

	looped := &Game{board: slices.Clone(board), width: 4, height: 2, turn: ColorBlack, options: Options{LoopedBoard: true}}
	if !looped.CanPut(ColorBlack, 3) {
		t.Fatal("the looped board refuses the stone at the edge")
	}
	if got := looped.effects(ColorBlack, 3); !slices.Equal(got, []int{0}) {
		t.Fatalf("the move turns %v over, want [0]", got)
	}

	flat := &Game{board: slices.Clone(board), width: 4, height: 2, turn: ColorBlack}
	if flat.CanPut(ColorBlack, 3) {
		t.Fatal("the flat board accepts the stone at the edge")
	}
}

// TestTheFewerStonesWinInLlotheo checks the rule that gives the game to the
// player with fewer stones.
func TestTheFewerStonesWinInLlotheo(t *testing.T) {
	game := &Game{
		board:   []Cell{CellBlack, CellBlack, CellBlack, CellWhite},
		width:   2,
		height:  2,
		turn:    ColorNone,
		options: Options{IsLlotheo: true},
	}
	if winner := game.Winner(); winner != ColorWhite {
		t.Fatalf("the winner is %d, want white", winner)
	}
	game.options.IsLlotheo = false
	if winner := game.Winner(); winner != ColorBlack {
		t.Fatalf("the winner is %d, want black", winner)
	}
}

// TestTheLogsKeepTheMomentsOfTheMoves checks the shape the column holds.
func TestTheLogsKeepTheMomentsOfTheMoves(t *testing.T) {
	logs := []Log{
		{Time: 1000, Player: ColorBlack, Pos: 19},
		{Time: 3000, Player: ColorWhite, Pos: 26},
	}
	rows := SerializeLogs(logs)
	want := [][]int64{{1000, 1, 0, 19}, {2000, 0, 0, 26}}
	for i := range want {
		if !slices.Equal(rows[i], want[i]) {
			t.Fatalf("the row %d is %v, want %v", i, rows[i], want[i])
		}
	}

	back := DeserializeLogs(rows)
	if !slices.Equal(back, logs) {
		t.Fatalf("the logs came back as %v", back)
	}

	encoded, err := EncodeLogs(logs)
	if err != nil {
		t.Fatalf("encode the logs: %v", err)
	}
	decoded, err := DecodeLogs(encoded)
	if err != nil {
		t.Fatalf("decode the logs: %v", err)
	}
	if !slices.Equal(DeserializeLogs(decoded), logs) {
		t.Fatalf("the encoded logs came back as %v", DeserializeLogs(decoded))
	}
}

// TestRestoreRebuildsTheBoard checks that the moves of a game are the game.
func TestRestoreRebuildsTheBoard(t *testing.T) {
	logs := []Log{{Time: 1000, Player: ColorBlack, Pos: 19}}
	game := Restore(defaultMap, Options{}, logs)

	if game.BlackCount() != 4 || game.WhiteCount() != 1 || game.Turn() != ColorWhite {
		t.Fatalf("the restored board holds %d black and %d white stones, turn %d", game.BlackCount(), game.WhiteCount(), game.Turn())
	}
}
