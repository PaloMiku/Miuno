/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import { buildComposerPostRequest, createPublishLifecycle } from './publication.ts';

const baseInput = {
	text: 'hello',
	fileIds: [],
	replyId: null,
	renoteId: null,
	channelId: null,
	poll: null,
	lottery: null,
	useCw: false,
	cw: null,
	localOnly: false,
	visibility: 'public',
	visibleUserIds: [],
	reactionAcceptance: ['like'],
	withHashtags: false,
	hashtags: '',
};

test('post request keeps the existing endpoint fields and visibility rules', () => {
	const request = buildComposerPostRequest({
		...baseInput,
		text: '',
		fileIds: ['file-a'],
		replyId: 'note-reply',
		renoteId: 'note-quote',
		channelId: 'channel-a',
		poll: { choices: ['a', 'b'], multiple: false, expiresAt: null, expiredAfter: null },
		useCw: true,
		cw: null,
		localOnly: true,
		visibility: 'specified',
		visibleUserIds: ['user-a'],
		reactionAcceptance: ['like', 'love'],
	});

	assert.deepEqual(request, {
		text: null,
		fileIds: ['file-a'],
		replyId: 'note-reply',
		renoteId: 'note-quote',
		channelId: 'channel-a',
		poll: { choices: ['a', 'b'], multiple: false, expiresAt: null, expiredAfter: null },
		cw: '',
		localOnly: false,
		visibility: 'specified',
		visibleUserIds: ['user-a'],
		reactionAcceptance: ['like', 'love'],
	});
});

test('request builder appends normalized hashtags to the final text line', () => {
	assert.equal(buildComposerPostRequest({
		...baseInput,
		text: 'first\n',
		withHashtags: true,
		hashtags: 'miuno #social',
	}).text, 'first\n#miuno #social');

	assert.equal(buildComposerPostRequest({
		...baseInput,
		text: '',
		withHashtags: true,
		hashtags: 'miuno',
	}).text, '#miuno');
});

test('publish lifecycle rejects duplicate starts and settles every attempt', () => {
	const phases = [];
	const lifecycle = createPublishLifecycle(phase => phases.push(phase));

	assert.equal(lifecycle.begin(), true);
	assert.equal(lifecycle.begin(), false);
	assert.equal(lifecycle.phase, 'validating');
	assert.equal(lifecycle.transition('publishing'), true);
	assert.equal(lifecycle.transition('success'), true);
	lifecycle.finish({ keepSuccess: true });
	assert.equal(lifecycle.phase, 'success');
	lifecycle.finish();
	assert.equal(lifecycle.phase, 'idle');

	assert.equal(lifecycle.begin(), true);
	assert.equal(lifecycle.transition('failure'), true);
	lifecycle.finish();
	assert.equal(lifecycle.phase, 'idle');
	assert.deepEqual(phases, ['validating', 'publishing', 'success', 'idle', 'validating', 'failure', 'idle']);
});
