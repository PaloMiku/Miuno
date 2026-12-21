/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as mfm from 'mfm-js';
import { miLocalStorage } from '@/local-storage.js';

export const MAX_NOTE_HASHTAGS = 32;
export const MAX_HASHTAG_LENGTH = 128;

const RECENT_HASHTAG_LIMIT = 30;
const SEPARATORS = /[\s,，、;；]+/u;

export function normalizeHashtag(raw: string): string {
	return raw.trim().replace(/^[#＃]+/, '').normalize('NFKC').trim();
}

export function parseHashtags(input: string): string[] {
	const tags: string[] = [];
	const seen = new Set<string>();

	for (const part of input.split(SEPARATORS)) {
		const tag = normalizeHashtag(part);
		if (tag === '' || [...tag].length > MAX_HASHTAG_LENGTH) continue;
		const key = tag.toLowerCase();
		if (seen.has(key)) continue;
		seen.add(key);
		tags.push(tag);
		if (tags.length >= MAX_NOTE_HASHTAGS) break;
	}

	return tags;
}

export function extractHashtagsFromText(text: string): string[] {
	const tags: string[] = [];
	for (const node of mfm.parse(text)) {
		if (node.type === 'hashtag' && node.props.hashtag !== '') tags.push(node.props.hashtag);
	}
	return tags;
}

export function readRecentHashtags(): string[] {
	const stored = miLocalStorage.getItemAsJson('hashtags');
	return Array.isArray(stored) ? stored.filter((tag): tag is string => typeof tag === 'string') : [];
}

export function recordRecentHashtags(tags: string[]): void {
	const merged: string[] = [];
	const seen = new Set<string>();

	for (const raw of [...tags, ...readRecentHashtags()]) {
		const tag = normalizeHashtag(raw);
		if (tag === '') continue;
		const key = tag.toLowerCase();
		if (seen.has(key)) continue;
		seen.add(key);
		merged.push(tag);
		if (merged.length >= RECENT_HASHTAG_LIMIT) break;
	}

	miLocalStorage.setItem('hashtags', JSON.stringify(merged));
}
