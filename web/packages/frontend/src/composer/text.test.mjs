/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { applyAutocompleteCompletion, replaceTextRange, wrapTextRange } from './text.ts';

const cases = [
	{
		name: 'replaces a user trigger and preserves the suffix',
		text: 'hello @ali tail',
		caret: 10,
		type: 'user',
		value: 'alice@example.com',
		want: { text: 'hello @alice@example.com  tail', caret: 25 },
	},
	{
		name: 'replaces a hashtag trigger and preserves the suffix',
		text: 'hello #mis tail',
		caret: 10,
		type: 'hashtag',
		value: 'misskey',
		want: { text: 'hello #misskey  tail', caret: 15 },
	},
	{
		name: 'replaces an emoji trigger without adding a space',
		text: 'hello :ok tail',
		caret: 9,
		type: 'emoji',
		value: '✅',
		want: { text: 'hello ✅ tail', caret: 7 },
	},
	{
		name: 'replaces a completed emoji shortcode',
		text: 'hello :ok: tail',
		caret: 10,
		type: 'emojiComplete',
		value: '🆗',
		want: { text: 'hello 🆗 tail', caret: 8 },
	},
	{
		name: 'inserts an MFM tag with the existing trailing space',
		text: 'hello $[shak tail',
		caret: 12,
		type: 'mfmTag',
		value: 'shake',
		want: { text: 'hello $[shake ] tail', caret: 14 },
	},
	{
		name: 'replaces an MFM parameter trigger',
		text: 'hello $[scale.sc] tail',
		caret: 16,
		type: 'mfmParam',
		value: '2',
		want: { text: 'hello $[scale.2] tail', caret: 15 },
	},
];

for (const item of cases) {
	test(item.name, () => {
		assert.deepEqual(
			applyAutocompleteCompletion(item.text, item.caret, item.type, item.value),
			item.want,
		);
	});
}

test('replacing a selected range keeps the suffix and places the caret after inserted text', () => {
	assert.deepEqual(
		replaceTextRange('before selected after', { start: 7, end: 15 }, 'new'),
		{ text: 'before new after', caret: 10 },
	);
});

test('wrapping a selected range keeps the insertion caret inside the wrapper', () => {
	assert.deepEqual(
		wrapTextRange('a word z', { start: 2, end: 6 }, '$[shake ', ']'),
		{ text: 'a $[shake word] z', selection: { start: 10, end: 10 } },
	);
});
