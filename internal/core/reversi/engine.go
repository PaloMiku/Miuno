/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package reversi holds the games of reversi and the rules of the board.
//
// The rules are the ones of packages/misskey-reversi, the package the
// upstream backend and the client share: a map is a list of rows, `-` is a
// playable square, `b` and `w` are the stones a game starts with, and a space
// is a square that no stone may take. The engine here answers the same
// questions as the package - where a color may put a stone, which stones the
// move turns over, when the game ends and which checksum the board has - so
// that a game the client plays is the game the instance stores.
package reversi

import (
	"encoding/json"
	"hash/crc32"
)

// Color is the color of a stone or of a turn.
type Color int8

const (
	// ColorNone is the color of a game that ended, or of a square without a
	// stone.
	ColorNone Color = 0
	// ColorBlack is the color the first player plays.
	ColorBlack Color = 1
	// ColorWhite is the color of the other player.
	ColorWhite Color = 2
)

// Cell is what a square of the board holds.
type Cell int8

const (
	// CellEmpty is a playable square without a stone.
	CellEmpty Cell = iota
	// CellBlack is a square with a black stone.
	CellBlack
	// CellWhite is a square with a white stone.
	CellWhite
	// CellBlocked is a square no stone may take.
	CellBlocked
)

// Options are the rules of a game beyond the map.
type Options struct {
	// IsLlotheo gives the game to the player with fewer stones.
	IsLlotheo bool
	// CanPutEverywhere lets a stone be put on a playable square without
	// turning a stone over.
	CanPutEverywhere bool
	// LoopedBoard joins the edges of the board, so a line of stones runs
	// around it.
	LoopedBoard bool
}

// Game is one board and the turn of it.
type Game struct {
	board    []Cell
	width    int
	height   int
	turn     Color
	options  Options
	prevPos  int
	prevTurn Color
}

// NewGame reads a map into a board.
//
// The first color to play is black, unless black has nowhere to put a stone;
// then white plays, and a board where neither may put a stone is over before
// it begins.
func NewGame(boardMap []string, options Options) *Game {
	g := &Game{options: options, prevPos: -1}
	g.height = len(boardMap)
	if g.height > 0 {
		g.width = len(boardMap[0])
	}

	g.board = make([]Cell, g.width*g.height)
	for y, row := range boardMap {
		for x := 0; x < g.width && x < len(row); x++ {
			switch row[x] {
			case '-':
				g.board[g.xyToPos(x, y)] = CellEmpty
			case 'b':
				g.board[g.xyToPos(x, y)] = CellBlack
			case 'w':
				g.board[g.xyToPos(x, y)] = CellWhite
			default:
				g.board[g.xyToPos(x, y)] = CellBlocked
			}
		}
	}

	g.turn = ColorNone
	if g.canPutSomewhere(ColorBlack) {
		g.turn = ColorBlack
	} else if g.canPutSomewhere(ColorWhite) {
		g.turn = ColorWhite
	}
	return g
}

// Turn answers the color that plays, or ColorNone when the game is over.
func (g *Game) Turn() Color {
	return g.turn
}

// IsEnded tells whether the game is over.
func (g *Game) IsEnded() bool {
	return g.turn == ColorNone
}

// BlackCount and WhiteCount answer the stones of a color.
func (g *Game) BlackCount() int { return g.count(ColorBlack) }

// WhiteCount answers the white stones.
func (g *Game) WhiteCount() int { return g.count(ColorWhite) }

// Winner answers the color that won, or ColorNone for a draw.
//
// It is meaningful only when the game is over.
func (g *Game) Winner() Color {
	black := g.BlackCount()
	white := g.WhiteCount()
	if black == white {
		return ColorNone
	}
	blackWins := black > white
	if g.options.IsLlotheo == blackWins {
		return ColorWhite
	}
	return ColorBlack
}

// CanPut tells whether a color may put a stone on a square.
func (g *Game) CanPut(color Color, pos int) bool {
	if pos < 0 || pos >= len(g.board) {
		return false
	}
	if g.board[pos] != CellEmpty {
		// A square with a stone and a square no stone may take are both
		// squares a move cannot use.
		return false
	}
	if g.options.CanPutEverywhere {
		return true
	}
	return len(g.effects(color, pos)) != 0
}

// PutStone puts the stone of the color that plays and turns the stones over.
func (g *Game) PutStone(pos int) {
	color := g.turn
	if color == ColorNone || pos < 0 || pos >= len(g.board) {
		return
	}

	g.prevPos = pos
	g.prevTurn = color
	g.board[pos] = stoneOf(color)

	for _, turned := range g.effects(color, pos) {
		g.board[turned] = stoneOf(color)
	}

	g.calcTurn()
}

// calcTurn answers the color of the next turn.
//
// The other color plays when it has a move, and the color that just played
// plays again when the other one has none. A board where neither has a move
// is over.
func (g *Game) calcTurn() {
	if g.prevTurn == ColorNone {
		g.turn = ColorNone
		return
	}
	other := otherColor(g.prevTurn)
	if g.canPutSomewhere(other) {
		g.turn = other
		return
	}
	if g.canPutSomewhere(g.prevTurn) {
		g.turn = g.prevTurn
		return
	}
	g.turn = ColorNone
}

// effects answers the stones a move turns over.
func (g *Game) effects(color Color, initPos int) []int {
	if color == ColorNone {
		return nil
	}
	enemy := otherColor(color)

	directions := [][2]int{
		{0, -1}, {1, -1}, {1, 0}, {1, 1},
		{0, 1}, {-1, 1}, {-1, 0}, {-1, -1},
	}

	var out []int
	for _, direction := range directions {
		out = append(out, g.effectsInLine(color, enemy, initPos, direction[0], direction[1])...)
	}
	return out
}

// effectsInLine answers the stones one direction of a move turns over.
func (g *Game) effectsInLine(color, enemy Color, initPos, dx, dy int) []int {
	x, y := g.posToXy(initPos)

	var found []int
	for {
		x += dx
		y += dy

		if g.options.LoopedBoard {
			x = ((x % g.width) + g.width) % g.width
			y = ((y % g.height) + g.height) % g.height
			if g.xyToPos(x, y) == initPos {
				// The line came back to the square of the move, so the
				// stones it found are the stones it turns over.
				return found
			}
		} else if x == -1 || y == -1 || x == g.width || y == g.height {
			return nil
		}

		pos := g.xyToPos(x, y)
		if g.board[pos] == CellBlocked {
			return nil
		}
		stone := g.board[pos]
		if stone == CellEmpty {
			return nil
		}
		if stone == stoneOf(enemy) {
			found = append(found, pos)
		}
		if stone == stoneOf(color) {
			return found
		}
	}
}

// canPutSomewhere tells whether a color has a move.
func (g *Game) canPutSomewhere(color Color) bool {
	for pos := range g.board {
		if g.CanPut(color, pos) {
			return true
		}
	}
	return false
}

// count answers the stones of a color.
func (g *Game) count(color Color) int {
	stone := stoneOf(color)
	count := 0
	for _, cell := range g.board {
		if cell == stone {
			count++
		}
	}
	return count
}

// posToXy and xyToPos convert between a square and its coordinates.
func (g *Game) posToXy(pos int) (int, int) {
	if g.width == 0 {
		return 0, 0
	}
	return pos % g.width, pos / g.width
}

func (g *Game) xyToPos(x, y int) int {
	return x + y*g.width
}

// CRC32 answers the checksum of the board, the way the upstream package
// answers it: the checksum of the text of JSON that holds the board and the
// turn, as the signed 32 bit number the client computes.
func (g *Game) CRC32() int32 {
	board := make([]*bool, len(g.board))
	for i, cell := range g.board {
		switch cell {
		case CellBlack:
			value := true
			board[i] = &value
		case CellWhite:
			value := false
			board[i] = &value
		default:
			board[i] = nil
		}
	}

	var turn *bool
	switch g.turn {
	case ColorBlack:
		value := true
		turn = &value
	case ColorWhite:
		value := false
		turn = &value
	}

	// The text of the checksum is the text of JSON.stringify of the upstream
	// package: the board, the turn, and no white space.
	raw, err := json.Marshal(struct {
		Board []*bool `json:"board"`
		Turn  *bool   `json:"turn"`
	}{Board: board, Turn: turn})
	if err != nil {
		// The structure holds no value that JSON cannot write.
		panic("reversi: marshal the board: " + err.Error())
	}
	return int32(crc32.ChecksumIEEE(raw))
}

// stoneOf answers the stone of a color.
func stoneOf(color Color) Cell {
	if color == ColorBlack {
		return CellBlack
	}
	return CellWhite
}

// otherColor answers the color of the other player.
func otherColor(color Color) Color {
	if color == ColorBlack {
		return ColorWhite
	}
	return ColorBlack
}
