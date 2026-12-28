/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miLocalStorage } from '@/local-storage.js';

export type ReaderDefaultFont = 'builtin' | 'serif' | 'sans' | 'mono';
export type ReaderCjkFont = 'builtin' | 'serif' | 'sans' | 'kai' | 'rounded';
export type ReaderTextAlign = 'start' | 'justify';

export type ReaderPreferences = {
	fontSize: number;
	lineHeight: number;
	letterSpacing: number;
	paragraphSpacing: number;
	width: number;
	defaultFont: ReaderDefaultFont;
	cjkFont: ReaderCjkFont;
	textAlign: ReaderTextAlign;
	paragraphIndent: boolean;
	bold: boolean;
	italic: boolean;
	underline: boolean;
	textShadow: boolean;
	textColoring: boolean;
};

type ReaderPreferencesKey = `miux:novels:reader:v1`;
type GuestProgressKey = `miux:novels:chapter-progress:v1:${string}`;

const READER_PREFERENCES_KEY = 'miux:novels:reader:v1' as ReaderPreferencesKey;
const MIN_POSITION = 0;
const MAX_POSITION = 10000;

const READER_DEFAULT_FONTS: readonly ReaderDefaultFont[] = ['builtin', 'serif', 'sans', 'mono'];
const READER_CJK_FONTS: readonly ReaderCjkFont[] = ['builtin', 'serif', 'sans', 'kai', 'rounded'];
const READER_TEXT_ALIGNS: readonly ReaderTextAlign[] = ['start', 'justify'];

export const DEFAULT_READER_PREFERENCES: ReaderPreferences = {
	fontSize: 18,
	lineHeight: 1.9,
	letterSpacing: 0.01,
	paragraphSpacing: 0.8,
	width: 780,
	defaultFont: 'builtin',
	cjkFont: 'serif',
	textAlign: 'start',
	paragraphIndent: false,
	bold: false,
	italic: false,
	underline: false,
	textShadow: false,
	textColoring: false,
};

function clampNumber(value: unknown, fallback: number, min: number, max: number): number {
	if (typeof value !== 'number' || !Number.isFinite(value)) return fallback;
	return Math.min(max, Math.max(min, value));
}

function readBoolean(value: unknown, fallback: boolean): boolean {
	return typeof value === 'boolean' ? value : fallback;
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
			defaultFont: pickOption(value.defaultFont, READER_DEFAULT_FONTS, DEFAULT_READER_PREFERENCES.defaultFont),
			cjkFont: pickOption(value.cjkFont ?? value.fontFamily, READER_CJK_FONTS, DEFAULT_READER_PREFERENCES.cjkFont),
			textAlign: pickOption(value.textAlign, READER_TEXT_ALIGNS, DEFAULT_READER_PREFERENCES.textAlign),
			paragraphIndent: readBoolean(value.paragraphIndent, DEFAULT_READER_PREFERENCES.paragraphIndent),
			bold: readBoolean(value.bold, DEFAULT_READER_PREFERENCES.bold),
			italic: readBoolean(value.italic, DEFAULT_READER_PREFERENCES.italic),
			underline: readBoolean(value.underline, DEFAULT_READER_PREFERENCES.underline),
			textShadow: readBoolean(value.textShadow, DEFAULT_READER_PREFERENCES.textShadow),
			textColoring: readBoolean(value.textColoring, DEFAULT_READER_PREFERENCES.textColoring),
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
		defaultFont: preferences.defaultFont,
		cjkFont: preferences.cjkFont,
		textAlign: preferences.textAlign,
		paragraphIndent: preferences.paragraphIndent,
		bold: preferences.bold,
		italic: preferences.italic,
		underline: preferences.underline,
		textShadow: preferences.textShadow,
		textColoring: preferences.textColoring,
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
