/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miLocalStorage } from '@/local-storage.js';

export type ReaderPreferences = {
	fontSize: number;
	lineHeight: number;
	width: number;
};

type ReaderPreferencesKey = `miux:novels:reader:v1`;
type GuestProgressKey = `miux:novels:chapter-progress:v1:${string}`;

const READER_PREFERENCES_KEY = 'miux:novels:reader:v1' as ReaderPreferencesKey;
const MIN_POSITION = 0;
const MAX_POSITION = 10000;

const DEFAULT_READER_PREFERENCES: ReaderPreferences = {
	fontSize: 18,
	lineHeight: 1.9,
	width: 780,
};

function clampNumber(value: unknown, fallback: number, min: number, max: number): number {
	if (typeof value !== 'number' || !Number.isFinite(value)) return fallback;
	return Math.min(max, Math.max(min, value));
}

export function readReaderPreferences(): ReaderPreferences {
	const raw = miLocalStorage.getItem(READER_PREFERENCES_KEY);
	if (raw == null) return { ...DEFAULT_READER_PREFERENCES };

	try {
		const parsed: unknown = JSON.parse(raw);
		if (typeof parsed !== 'object' || parsed == null || Array.isArray(parsed)) {
			return { ...DEFAULT_READER_PREFERENCES };
		}
		const value = parsed as Record<string, unknown>;
		return {
			fontSize: Math.round(clampNumber(value.fontSize, DEFAULT_READER_PREFERENCES.fontSize, 14, 28)),
			lineHeight: clampNumber(value.lineHeight, DEFAULT_READER_PREFERENCES.lineHeight, 1.4, 2.8),
			width: Math.round(clampNumber(value.width, DEFAULT_READER_PREFERENCES.width, 560, 1100) / 20) * 20,
		};
	} catch (error) {
		console.error('[novels] failed to parse reader preferences', error);
		return { ...DEFAULT_READER_PREFERENCES };
	}
}

export function writeReaderPreferences(preferences: ReaderPreferences): void {
	miLocalStorage.setItem(READER_PREFERENCES_KEY, JSON.stringify({
		fontSize: preferences.fontSize,
		lineHeight: preferences.lineHeight,
		width: preferences.width,
	}));
}

function guestProgressKey(chapterId: string): GuestProgressKey {
	return `miux:novels:chapter-progress:v1:${encodeURIComponent(chapterId)}` as GuestProgressKey;
}

export function readGuestChapterPosition(chapterId: string): number | null {
	const raw = miLocalStorage.getItem(guestProgressKey(chapterId));
	if (raw == null) return null;

	try {
		const parsed: unknown = JSON.parse(raw);
		if (typeof parsed !== 'object' || parsed == null || Array.isArray(parsed)) return null;
		const value = parsed as Record<string, unknown>;
		if (value.version !== 1 || value.chapterId !== chapterId) return null;
		const position = clampNumber(value.position, 0, MIN_POSITION, MAX_POSITION);
		return Number.isInteger(position) ? position : Math.round(position);
	} catch (error) {
		console.error('[novels] failed to parse guest reading position', error);
		return null;
	}
}

export function writeGuestChapterPosition(chapterId: string, position: number): void {
	miLocalStorage.setItem(guestProgressKey(chapterId), JSON.stringify({
		version: 1,
		chapterId,
		position: Math.round(clampNumber(position, 0, MIN_POSITION, MAX_POSITION)),
	}));
}
