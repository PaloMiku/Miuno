/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type Mode = 'normal' | 'daily';

function shape(pattern: string) {
	const rows = pattern.split('/');
	const points = rows.flatMap((row, y) => Array.from(row, (v, x) => ({ x, y, v })).filter(p => p.v === '1'));
	return { points, width: Math.max(...rows.map(row => row.length)), height: rows.length };
}

export type Piece = ReturnType<typeof shape> & { color: number };

export function place(cells: number[], piece: Piece, x: number, y: number) {
	if (x < 0 || y < 0 || x + piece.width > 8 || y + piece.height > 8) return null;
	const indices = piece.points.map(p => (p.y + y) * 8 + p.x + x);
	return indices.some(i => cells[i]) ? null : indices;
}

const lines = Array.from({ length: 16 }, (_, i) => Array.from({ length: 8 }, (__, j) => i < 8 ? i * 8 + j : j * 8 + i - 8));

export function preview(cells: number[], piece: Piece, x: number, y: number) {
	const indices = place(cells, piece, x, y);
	if (!indices) return null;
	const full = lines.filter(line => line.every(i => cells[i] || indices.includes(i)));
	return { indices, count: full.length, cleared: [...new Set(full.flat())] };
}

export function round(mode: Mode, data: { day: string; shapes: string[]; cells: number[]; seed: number; ticket: string; owned: boolean }) {
	const shapes = data.shapes.map(shape);
	let seed = data.seed;
	// Match draw in internal/core/arcade/lantern.go.
	const deal = (): (Piece | null)[] => Array.from({ length: 3 }, (_, i) => {
		seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
		return { ...shapes[Math.floor(seed * shapes.length / 4294967296)], color: i + 1 };
	});
	return { ...data, moves: '', claiming: false, hand: deal(), deal, mode, score: 0, combo: 0, peak: 0, total: 0, finished: false };
}

export type Round = ReturnType<typeof round>;

export function move(game: Round, slot: number, x: number, y: number) {
	const piece = game.hand[slot];
	if (!piece || game.finished) return null;
	const result = preview(game.cells, piece, x, y);
	if (!result) return null;
	if (!game.owned) game.moves += (slot * 64 + y * 8 + x).toString(16).padStart(2, '0');
	const { indices, cleared, count } = result;
	for (const i of indices) game.cells[i] = piece.color;
	for (const i of cleared) game.cells[i] = 0;
	game.total += count;
	game.combo = count ? game.combo + 1 : 0;
	game.peak = Math.max(game.peak, game.combo);
	game.score += indices.length * 5 + cleared.length * 10 + count * (count - 1) * 20 + Math.min(200, Math.max(0, game.combo - 1) * 20);
	game.hand[slot] = null;
	if (!game.hand.some(Boolean)) game.hand = game.deal();
	game.finished = !game.hand.some(p => p && game.cells.some((_, i) => place(game.cells, p, i % 8, Math.floor(i / 8))));
	return result;
}
