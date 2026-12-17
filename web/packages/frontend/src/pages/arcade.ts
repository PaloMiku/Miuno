/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { i18n } from '@/i18n.js';

export const arcadeGames = ['2048', 'mines', 'memory'] as const;
export type Game = typeof arcadeGames[number];

export function gameTitle(game: Game): string {
	return game === '2048' ? i18n.ts._arcade.emoji2048 : game === 'mines' ? i18n.ts._arcade.mines : i18n.ts._arcade.memory;
}
