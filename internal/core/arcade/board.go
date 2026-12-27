/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package arcade

import (
	"math/rand/v2"
	"slices"
	"time"
)

const (
	Tiles     = "2048"
	Mines     = "mines"
	Tower     = "tower"
	Memory    = "memory"
	side      = 9
	mineCount = 10
	hidden    = -1
	flagged   = -2
	bomb      = -3
)

// Only Visible is sent to players. A mismatched pair stays visible until the next turn.
type board struct {
	Visible []int
	Secret  []int
	First   int
	Second  int
	Started int64
	Score   int
	Status  string
}

func newBoard(game string) *board {
	b := &board{Status: "playing", First: -1, Second: -1, Visible: make([]int, 16)}
	switch game {
	case Tiles:
		b.spawn()
		b.spawn()
		return b
	case Tower:
		b.Visible = []int{}
		return b
	case Mines:
		b.Visible = make([]int, side*side)
	case Memory:
		b.Secret = rand.Perm(16)
		for i := range b.Secret {
			b.Secret[i] /= 2
		}
	}
	for i := range b.Visible {
		b.Visible[i] = hidden
	}
	return b
}

func (b *board) move(game string, action int, now time.Time) bool {
	if b.Status != "playing" || action < 0 {
		return false
	}
	switch game {
	case Tiles:
		if action > 3 || !b.slide(action) {
			return false
		}
		b.spawn()
		if slices.Contains(b.Visible, 2048) {
			b.Status = "won"
		} else if !b.canMove() {
			b.Status = "lost"
		}
		return true
	case Tower:
		return b.drop(action)
	case Memory:
		return b.flip(action)
	case Mines:
		return b.reveal(action, now)
	}
	return false
}

func (b *board) flip(i int) bool {
	if i >= len(b.Visible) {
		return false
	}
	if b.Second >= 0 {
		b.Visible[b.First], b.Visible[b.Second] = hidden, hidden
		b.First, b.Second = -1, -1
	}
	if b.Visible[i] != hidden {
		return false
	}
	b.Visible[i] = b.Secret[i]
	if b.First < 0 {
		b.First = i
		return true
	}
	b.Score++
	if b.Visible[b.First] != b.Visible[i] {
		b.Second = i
		return true
	}
	b.First = -1
	if !slices.Contains(b.Visible, hidden) {
		b.Status = "won"
	}
	return true
}

func neighbors(i int) []int {
	cells := make([]int, 0, 8)
	for y := max(0, i/side-1); y <= min(side-1, i/side+1); y++ {
		for x := max(0, i%side-1); x <= min(side-1, i%side+1); x++ {
			if j := y*side + x; j != i {
				cells = append(cells, j)
			}
		}
	}
	return cells
}

func (b *board) plant(first int) {
	b.Secret = make([]int, len(b.Visible))
	safe := neighbors(first)
	left := mineCount
	for _, i := range rand.Perm(len(b.Secret)) {
		if i == first || slices.Contains(safe, i) {
			continue
		}
		b.Secret[i] = bomb
		for _, j := range neighbors(i) {
			if b.Secret[j] != bomb {
				b.Secret[j]++
			}
		}
		left--
		if left == 0 {
			break
		}
	}
}

func (b *board) reveal(i int, now time.Time) bool {
	n := len(b.Visible)
	if i >= 2*n {
		return false
	}
	if i >= n {
		i -= n
		switch b.Visible[i] {
		case hidden:
			b.Visible[i] = flagged
		case flagged:
			b.Visible[i] = hidden
		default:
			return false
		}
		return true
	}
	if b.Visible[i] != hidden {
		return false
	}
	if b.Started == 0 {
		b.plant(i)
		b.Started = now.UnixMilli()
	}
	if b.Secret[i] == bomb {
		b.Status = "lost"
		for j, v := range b.Secret {
			if v == bomb {
				b.Visible[j] = bomb
			}
		}
		return true
	}
	queue := []int{i}
	for len(queue) > 0 {
		j := queue[0]
		queue = queue[1:]
		if b.Visible[j] != hidden {
			continue
		}
		b.Visible[j] = b.Secret[j]
		if b.Visible[j] == 0 {
			queue = append(queue, neighbors(j)...)
		}
	}
	for j, v := range b.Visible {
		if v < 0 && b.Secret[j] != bomb {
			return true
		}
	}
	b.Status = "won"
	b.Score = int(max(1, now.UnixMilli()-b.Started))
	return true
}

func (b *board) spawn() {
	var empty []int
	for i, v := range b.Visible {
		if v == 0 {
			empty = append(empty, i)
		}
	}
	value := 2
	if rand.IntN(10) == 0 {
		value = 4
	}
	b.Visible[empty[rand.IntN(len(empty))]] = value
}

// Read each line from its leading edge: left, up, right, down.
func (b *board) slide(direction int) bool {
	changed := false
	for line := range 4 {
		var indices [4]int
		values := make([]int, 0, 4)
		for k := range 4 {
			p := k
			if direction >= 2 {
				p = 3 - k
			}
			i := 4*line + p
			if direction%2 == 1 {
				i = 4*p + line
			}
			indices[k] = i
			if v := b.Visible[i]; v != 0 {
				values = append(values, v)
			}
		}
		for _, i := range indices {
			v := 0
			if len(values) > 0 {
				v = values[0]
				values = values[1:]
				if len(values) > 0 && values[0] == v {
					v *= 2
					b.Score += v
					values = values[1:]
				}
			}
			changed = changed || b.Visible[i] != v
			b.Visible[i] = v
		}
	}
	return changed
}

func (b *board) canMove() bool {
	for i, v := range b.Visible {
		if v == 0 || i%4 != 3 && v == b.Visible[i+1] || i < 12 && v == b.Visible[i+4] {
			return true
		}
	}
	return false
}

// Each drop is a horizontal position. Only the last eight layers remain soft.
// Older layers have set, keeping both the saved state and move cost bounded.
func (b *board) drop(x int) bool {
	if x > 160 {
		return false
	}
	landing := x
	moment, mass := 0, 0
	for i := len(b.Visible); i >= 0; i-- {
		level := b.Score - len(b.Visible) + i
		weight := 1
		if level >= 5 && level%5 == 4 { // brown sugar
			weight = 2
		}
		moment += x * weight
		mass += weight
		center, radius := 80, 34 // plate
		if i > 0 {
			center, radius = b.Visible[i-1], 20
			if level >= 6 && (level-1)%5 == 0 { // sticky matcha support
				radius = 26
			}
		} else if level > 0 {
			break
		}
		// The center of mass above every joint must stay over its support.
		if moment < (center-radius)*mass || moment > (center+radius)*mass {
			b.Status = "lost"
			return true
		}
		x = center
	}
	b.Visible = append(b.Visible, landing)
	if len(b.Visible) > 8 {
		b.Visible = b.Visible[1:]
	}
	b.Score++
	return true
}
