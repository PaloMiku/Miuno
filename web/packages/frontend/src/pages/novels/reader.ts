/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miLocalStorage } from '@/local-storage.js';

export type ReaderFont = 'serif' | 'sans' | 'kai' | 'rounded';
export type ReaderTextAlign = 'start' | 'justify';

export type ReaderPreferences = {
	fontSize: number;
	lineHeight: number;
	letterSpacing: number;
	paragraphSpacing: number;
	width: number;
	fontFamily: ReaderFont;
	textAlign: ReaderTextAlign;
	paragraphIndent: boolean;
};

type ReaderPreferencesKey = `miux:novels:reader:v1`;
type GuestProgressKey = `miux:novels:chapter-progress:v1:${string}`;

const READER_PREFERENCES_KEY = 'miux:novels:reader:v1' as ReaderPreferencesKey;
const MIN_POSITION = 0;
const MAX_POSITION = 10000;

const READER_FONTS: readonly ReaderFont[] = ['serif', 'sans', 'kai', 'rounded'];
const READER_TEXT_ALIGNS: readonly ReaderTextAlign[] = ['start', 'justify'];

export const DEFAULT_READER_PREFERENCES: ReaderPreferences = {
	fontSize: 18,
	lineHeight: 1.9,
	letterSpacing: 0.01,
	paragraphSpacing: 0.8,
	width: 780,
	fontFamily: 'serif',
	textAlign: 'start',
	paragraphIndent: false,
};

function clampNumber(value: unknown, fallback: number, min: number, max: number): number {
	if (typeof value !== 'number' || !Number.isFinite(value)) return fallback;
	return Math.min(max, Math.max(min, value));
}

function pickOption<T extends string>(value: unknown, options: readonly T[], fallback: T): T {
	return typeof value === 'string' && (options as readonly string[]).includes(value) ? value as T : fallback;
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
			fontSize: Math.round(clampNumber(value.fontSize, DEFAULT_READER_PREFERENCES.fontSize, 14, 32)),
			lineHeight: Math.round(clampNumber(value.lineHeight, DEFAULT_READER_PREFERENCES.lineHeight, 1.4, 3) * 10) / 10,
			letterSpacing: Math.round(clampNumber(value.letterSpacing, DEFAULT_READER_PREFERENCES.letterSpacing, 0, 0.15) * 100) / 100,
			paragraphSpacing: Math.round(clampNumber(value.paragraphSpacing, DEFAULT_READER_PREFERENCES.paragraphSpacing, 0, 1.5) * 10) / 10,
			width: Math.round(clampNumber(value.width, DEFAULT_READER_PREFERENCES.width, 560, 1100) / 20) * 20,
			fontFamily: pickOption(value.fontFamily, READER_FONTS, DEFAULT_READER_PREFERENCES.fontFamily),
			textAlign: pickOption(value.textAlign, READER_TEXT_ALIGNS, DEFAULT_READER_PREFERENCES.textAlign),
			paragraphIndent: typeof value.paragraphIndent === 'boolean' ? value.paragraphIndent : DEFAULT_READER_PREFERENCES.paragraphIndent,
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
		letterSpacing: preferences.letterSpacing,
		paragraphSpacing: preferences.paragraphSpacing,
		width: preferences.width,
		fontFamily: preferences.fontFamily,
		textAlign: preferences.textAlign,
		paragraphIndent: preferences.paragraphIndent,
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
