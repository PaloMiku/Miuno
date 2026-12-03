/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import {
	addVisibleUserToList,
	hasMissingSpecifiedMention,
	isVisibilityOptionDisabled,
	removeVisibleUserFromList,
	resolveInitialVisibility,
} from './visibility.ts';

test('visibility options retain silencing and restricted-reply rules', () => {
	assert.equal(isVisibilityOptionDisabled('public', true, false), true);
	assert.equal(isVisibilityOptionDisabled('public', false, true), true);
	assert.equal(isVisibilityOptionDisabled('home', false, true), true);
	assert.equal(isVisibilityOptionDisabled('followers', false, true), true);
	assert.equal(isVisibilityOptionDisabled('specified', false, true), false);
});

test('initial visibility respects silencing and channel defaults', () => {
	assert.equal(resolveInitialVisibility({ current: 'public', isSilenced: true, isChannel: false }), 'home');
	assert.equal(resolveInitialVisibility({ current: 'followers', isSilenced: true, isChannel: true }), 'public');
});

test('reply visibility keeps the existing restriction inheritance rules', () => {
	assert.equal(resolveInitialVisibility({ current: 'followers', isSilenced: false, isChannel: false, replyVisibility: 'home' }), 'followers');
	assert.equal(resolveInitialVisibility({ current: 'specified', isSilenced: false, isChannel: false, replyVisibility: 'followers' }), 'specified');
	assert.equal(resolveInitialVisibility({ current: 'public', isSilenced: false, isChannel: false, replyVisibility: 'followers' }), 'followers');
	assert.equal(resolveInitialVisibility({ current: 'specified', isSilenced: false, isChannel: false, replyVisibility: 'public' }), 'specified');
});

test('specified visibility recognizes local-host aliases and reports missing recipients', () => {
	const input = {
		mentions: [
			{ username: 'local', host: 'miuno.example' },
			{ username: 'remote', host: 'remote.example' },
		],
		visibleUsers: [
			{ username: 'local', host: null },
			{ username: 'remote', host: 'remote.example' },
		],
		localHost: 'miuno.example',
	};

	assert.equal(hasMissingSpecifiedMention(input), false);
	assert.equal(hasMissingSpecifiedMention({ ...input, visibleUsers: input.visibleUsers.slice(1) }), true);
});

test('visible recipient list deduplicates by account and removes by id', () => {
	const first = { id: 'user-a', username: 'alice', host: null };
	const duplicate = { id: 'other-id', username: 'alice', host: null };
	const otherHost = { id: 'user-b', username: 'alice', host: 'remote.example' };
	const users = [first];

	addVisibleUserToList(users, duplicate);
	addVisibleUserToList(users, otherHost);
	assert.deepEqual(users, [first, otherHost]);
	assert.deepEqual(removeVisibleUserFromList(users, 'user-a'), [otherHost]);
});
