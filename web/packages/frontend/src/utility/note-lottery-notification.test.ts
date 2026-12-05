/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import { parseNoteLotteryNotification } from './note-lottery-notification.js';

test('recognizes lottery result notifications and their internal destination', () => {
	assert.deepEqual(parseNoteLotteryNotification(
		'You won a note lottery',
		'[View lottery](/lotteries/aub4v46vb1)',
	), { kind: 'winner', lotteryId: 'aub4v46vb1' });

	assert.deepEqual(parseNoteLotteryNotification(
		'A note lottery was cancelled',
		'[View lottery](/lotteries/aub4v46vb2)',
	), { kind: 'cancelled', lotteryId: 'aub4v46vb2' });
});

test('does not reinterpret unrelated or malformed app notifications', () => {
	assert.equal(parseNoteLotteryNotification('A different app notice', '[View lottery](/lotteries/aub4v46vb1)'), null);
	assert.equal(parseNoteLotteryNotification('You won a note lottery', '[View lottery](https://example.test/lotteries/aub4v46vb1)'), null);
	assert.equal(parseNoteLotteryNotification('A note lottery was cancelled', '[View lottery](/lotteries/aub4v46vb1) extra'), null);
});
