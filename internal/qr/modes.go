/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package qr

import (
	"fmt"
	"math"
	"sort"
	"strconv"
)

// The modes in which the text of a code may be held.
//
// The rules are the ones of the specification of the QR codes.
type mode int

const (
	modeNumeric mode = iota
	modeAlphanumeric
	modeByte
)

// indicator returns the indicator of the mode.
//
// The rules are the ones of the specification of the QR codes.
func (m mode) indicator() int {
	switch m {
	case modeNumeric:
		return 0x1
	case modeAlphanumeric:
		return 0x2
	default:
		return 0x4
	}
}

// rank returns the rank of the mode.
//
// The rules are the ones of the specification of the QR codes: the numeric
// mode holds the fewest bits, and the byte mode the most.
func (m mode) rank() int {
	switch m {
	case modeNumeric:
		return 1
	case modeAlphanumeric:
		return 2
	default:
		return 4
	}
}

// charCountBits returns the number of the bits of the count of the characters
// of the mode, for a code of the given version.
//
// The rules are the ones of the specification of the QR codes.
func (m mode) charCountBits(version int) int {
	var table [3]int

	switch m {
	case modeNumeric:
		table = [3]int{10, 12, 14}
	case modeAlphanumeric:
		table = [3]int{9, 11, 13}
	default:
		table = [3]int{8, 16, 16}
	}

	switch {
	case version < 10:
		return table[0]
	case version < 27:
		return table[1]
	default:
		return table[2]
	}
}

// dataBits returns the number of the bits the data of the given length takes.
//
// The rules are the ones of the specification of the QR codes.
func (m mode) dataBits(length int) int {
	switch m {
	case modeNumeric:
		bits := 10 * (length / 3)
		if rest := length % 3; rest > 0 {
			bits += rest*3 + 1
		}
		return bits
	case modeAlphanumeric:
		return 11*(length/2) + 6*(length%2)
	default:
		return length * 8
	}
}

// capacity returns the number of the characters the code of the given version
// holds in the mode.
//
// The rules are the ones of the specification of the QR codes.
func (m mode) capacity(version int) int {
	usable := dataBits(version) - (4 + m.charCountBits(version))

	switch m {
	case modeNumeric:
		return int(math.Floor(float64(usable) / 10 * 3))
	case modeAlphanumeric:
		return int(math.Floor(float64(usable) / 11 * 2))
	default:
		return usable / 8
	}
}

// dataBits returns the number of the bits the data of the code of the given
// version may take.
//
// The rules are the ones of the specification of the QR codes.
func dataBits(version int) int {
	return (codewordsCount[version] - errorCodewordsCount[version]) * 8
}

// The characters of the alphanumeric mode.
//
// The rules are the ones of the specification of the QR codes.
const alphanumericValues = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// The symbols that the alphanumeric mode holds beside the letters.
//
// The rules are the ones of the specification of the QR codes: the digits are
// held by the numeric mode, so they do not belong to these symbols.
const alphanumericSymbols = " $%*+-./:"

// isNumericChar tells whether a character belongs to the numeric mode.
func isNumericChar(c rune) bool {
	return c >= '0' && c <= '9'
}

// isAlphanumericChar tells whether a character belongs to the alphanumeric
// mode beside the digits.
func isAlphanumericChar(c rune) bool {
	if c >= 'A' && c <= 'Z' {
		return true
	}

	for _, r := range alphanumericSymbols {
		if r == c {
			return true
		}
	}

	return false
}

// isAlphanumericModeChar tells whether a character belongs to the
// alphanumeric mode.
func isAlphanumericModeChar(c rune) bool {
	return isNumericChar(c) || isAlphanumericChar(c)
}

// isByteChar tells whether a character belongs to no other mode.
func isByteChar(c rune) bool {
	return !isNumericChar(c) && !isAlphanumericChar(c)
}

// alphanumericValue returns the number of a character of the alphanumeric
// mode.
//
// The rules are the ones of the specification of the QR codes.
func alphanumericValue(c byte) int {
	for i := 0; i < len(alphanumericValues); i++ {
		if alphanumericValues[i] == c {
			return i
		}
	}

	return 0
}

// segment is a piece of the text of a code.
type segment struct {
	// data is the text of the segment.
	data string
	// mode is the mode that holds the text.
	mode mode
	// length is the number of the characters of the text, or the number of
	// its bytes when the mode is the byte mode.
	length int
}

// run is a piece of a text that a mode holds.
type run struct {
	index int
	text  string
	mode  mode
}

// runsOf returns the pieces of a text that the given mode holds.
//
// The rules are the ones of the specification of the QR codes.
func runsOf(text string, m mode) []run {
	var out []run

	start := -1

	for i, c := range text {
		var held bool

		switch m {
		case modeNumeric:
			held = isNumericChar(c)
		case modeAlphanumeric:
			held = isAlphanumericChar(c)
		default:
			held = isByteChar(c)
		}

		if held {
			if start < 0 {
				start = i
			}
			continue
		}

		if start >= 0 {
			out = append(out, run{index: start, text: text[start:i]})
			start = -1
		}
	}

	if start >= 0 {
		out = append(out, run{index: start, text: text[start:]})
	}

	return out
}

// splitSegments splits a text into the pieces that the modes of the
// specification of the QR codes hold.
//
// The rules are the ones of the specification of the QR codes: the digits are
// held by the numeric mode, the capital letters and the few symbols are held
// by the alphanumeric mode, and the rest is held by the byte mode.
func splitSegments(text string) []segment {
	var runs []run

	for _, m := range []mode{modeNumeric, modeAlphanumeric, modeByte} {
		for _, r := range runsOf(text, m) {
			runs = append(runs, run{index: r.index, text: r.text, mode: m})
		}
	}

	sort.SliceStable(runs, func(i, j int) bool {
		return runs[i].index < runs[j].index
	})

	out := make([]segment, 0, len(runs))
	for _, r := range runs {
		out = append(out, segment{data: r.text, mode: r.mode, length: len(r.text)})
	}

	return out
}

// bestMode returns the mode that holds a text in the fewest bits.
//
// The rules are the ones of the specification of the QR codes.
func bestMode(text string) mode {
	numeric := true
	alphanumeric := true

	for _, c := range text {
		if !isNumericChar(c) {
			numeric = false
		}
		if !isAlphanumericModeChar(c) {
			alphanumeric = false
		}
	}

	switch {
	case numeric:
		return modeNumeric
	case alphanumeric:
		return modeAlphanumeric
	default:
		return modeByte
	}
}

// buildNodes returns the candidates for every piece of the text.
//
// The rules are the ones of the specification of the QR codes: a piece of
// digits may be held by the numeric, the alphanumeric or the byte mode, and a
// piece of the alphanumeric mode may be held by the alphanumeric or the byte
// mode.
func buildNodes(segs []segment) [][]segment {
	nodes := make([][]segment, 0, len(segs))

	for _, s := range segs {
		switch s.mode {
		case modeNumeric:
			nodes = append(nodes, []segment{
				s,
				{data: s.data, mode: modeAlphanumeric, length: s.length},
				{data: s.data, mode: modeByte, length: s.length},
			})
		case modeAlphanumeric:
			nodes = append(nodes, []segment{
				s,
				{data: s.data, mode: modeByte, length: s.length},
			})
		default:
			nodes = append(nodes, []segment{
				{data: s.data, mode: modeByte, length: s.length},
			})
		}
	}

	return nodes
}

// edge is a way out of a node of the graph.
type edge struct {
	to   string
	cost int
}

// graph is the graph of the choices of the modes.
//
// The ways out of every node keep the order they were added in.
type graph struct {
	edges map[string][]edge
}

// addEdge adds a way out of a node.
func (g *graph) addEdge(from, to string, cost int) {
	g.edges[from] = append(g.edges[from], edge{to: to, cost: cost})
}

// buildGraph builds the graph of the choices of the modes.
//
// The rules are the ones of the specification of the QR codes: the cost of a
// way is the number of the bits the piece of the text takes, and a piece that
// follows another one of the same mode costs only the bits of the text that
// is added to it.
func buildGraph(nodes [][]segment, version int) (*graph, map[string]segment) {
	g := &graph{edges: map[string][]edge{}}
	table := map[string]segment{}
	lastCount := map[string]int{}

	previous := []string{"start"}

	for i, group := range nodes {
		current := make([]string, 0, len(group))

		for j, node := range group {
			key := fmt.Sprintf("%d%d", i, j)

			current = append(current, key)
			table[key] = node
			g.edges[key] = nil

			for _, from := range previous {
				previous, ok := table[from]

				if ok && previous.mode == node.mode {
					cost := node.mode.dataBits(lastCount[from]+node.length) -
						node.mode.dataBits(lastCount[from])

					g.addEdge(from, key, cost)
					lastCount[from] += node.length
				} else {
					if ok {
						lastCount[from] = node.length
					}

					cost := node.mode.dataBits(node.length) + 4 + node.mode.charCountBits(version)

					g.addEdge(from, key, cost)
				}
			}
		}

		previous = current
	}

	for _, id := range previous {
		g.addEdge(id, "end", 0)
	}

	return g, table
}

// queueItem is an item of the queue of the shortest path.
type queueItem struct {
	value string
	cost  int
}

// priorityQueue is the queue of the shortest path.
//
// The items are ordered by their cost, and the items of the same cost keep the
// order they were pushed in.
type priorityQueue struct {
	items []queueItem
}

// push adds an item to the queue.
func (q *priorityQueue) push(value string, cost int) {
	at := len(q.items)
	for at > 0 && q.items[at-1].cost > cost {
		at--
	}

	q.items = append(q.items, queueItem{})
	copy(q.items[at+1:], q.items[at:])
	q.items[at] = queueItem{value: value, cost: cost}
}

// pop takes the item of the least cost out of the queue.
func (q *priorityQueue) pop() queueItem {
	item := q.items[0]
	q.items = q.items[1:]
	return item
}

// empty tells whether the queue holds nothing.
func (q *priorityQueue) empty() bool {
	return len(q.items) == 0
}

// findPath returns the way from the start to the end of the graph that costs
// the least.
func findPath(g *graph) []string {
	costs := map[string]int{"start": 0}
	predecessors := map[string]string{}

	open := &priorityQueue{}
	open.push("start", 0)

	for !open.empty() {
		closest := open.pop()

		for _, e := range g.edges[closest.value] {
			cost := closest.cost + e.cost

			known, ok := costs[e.to]
			if !ok || known > cost {
				costs[e.to] = cost
				open.push(e.to, cost)
				predecessors[e.to] = closest.value
			}
		}
	}

	var path []string

	current := "end"
	for {
		path = append(path, current)

		previous, ok := predecessors[current]
		if !ok {
			break
		}

		current = previous
	}

	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}

	return path
}

// mergeSegments joins the pieces of the text that follow one another and
// share their mode.
//
// The rules are the ones of the specification of the QR codes.
func mergeSegments(segs []segment) []segment {
	var out []segment

	for _, s := range segs {
		if len(out) > 0 && out[len(out)-1].mode == s.mode {
			out[len(out)-1].data += s.data
			continue
		}

		out = append(out, s)
	}

	for i := range out {
		out[i].length = len(out[i].data)
	}

	return out
}

// optimizeSegments returns the pieces of a text that take the fewest bits.
//
// The rules are the ones of the specification of the QR codes: the pieces that
// the modes hold are chosen so that the whole text takes as few bits as
// possible.
func optimizeSegments(text string, version int) ([]segment, error) {
	nodes := buildNodes(splitSegments(text))

	g, table := buildGraph(nodes, version)

	path := findPath(g)

	chosen := make([]segment, 0, len(path))
	for i := 1; i < len(path)-1; i++ {
		chosen = append(chosen, table[path[i]])
	}

	merged := mergeSegments(chosen)

	for _, s := range merged {
		if s.mode != modeByte && s.mode.rank() < bestMode(s.data).rank() {
			return nil, fmt.Errorf("qr: the mode cannot hold the text")
		}
	}

	return merged, nil
}

// bestVersion returns the smallest version of a code that holds the given
// pieces of a text.
//
// The rules are the ones of the specification of the QR codes.
func bestVersion(segs []segment) int {
	if len(segs) == 0 {
		return 1
	}

	if len(segs) > 1 {
		for version := 1; version <= 40; version++ {
			bits := 0

			for _, s := range segs {
				bits += 4 + s.mode.charCountBits(version) + s.mode.dataBits(s.length)
			}

			if bits <= dataBits(version) {
				return version
			}
		}

		return 0
	}

	s := segs[0]

	for version := 1; version <= 40; version++ {
		if s.length <= s.mode.capacity(version) {
			return version
		}
	}

	return 0
}

// write puts the bits of the data of a piece of a text to a buffer.
//
// The rules are the ones of the specification of the QR codes.
func (s segment) write(buffer *bitBuffer) {
	switch s.mode {
	case modeNumeric:
		for i := 0; i+3 <= len(s.data); i += 3 {
			value, err := strconv.Atoi(s.data[i : i+3])
			if err != nil {
				value = 0
			}

			buffer.put(value, 10)
		}

		if rest := len(s.data) % 3; rest > 0 {
			value, err := strconv.Atoi(s.data[len(s.data)-rest:])
			if err != nil {
				value = 0
			}

			buffer.put(value, rest*3+1)
		}
	case modeAlphanumeric:
		for i := 0; i+2 <= len(s.data); i += 2 {
			value := alphanumericValue(s.data[i])*45 + alphanumericValue(s.data[i+1])

			buffer.put(value, 11)
		}

		if len(s.data)%2 == 1 {
			buffer.put(alphanumericValue(s.data[len(s.data)-1]), 6)
		}
	default:
		for i := 0; i < len(s.data); i++ {
			buffer.put(int(s.data[i]), 8)
		}
	}
}
