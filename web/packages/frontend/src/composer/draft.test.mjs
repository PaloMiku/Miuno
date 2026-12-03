/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createLocalComposerDraftRepository, getComposerDraftKeys } from './draft.ts';
import { createComposerSession, snapshotComposerSession } from './session.ts';

function createSnapshot(accountId = 'account-a', context = {}) {
	return snapshotComposerSession(createComposerSession({
		accountId,
		reply: context.replyId ? { id: context.replyId } : null,
		renote: context.renoteId ? { id: context.renoteId } : null,
		quoteId: null,
		channel: context.channelId ? { id: context.channelId } : null,
		editNote: null,
	}, {
		text: 'draft text',
		useCw: false,
		cw: null,
		visibility: 'public',
		localOnly: false,
		files: [{ id: 'file-a', name: 'photo.png' }],
	}));
}

function createStorage(initial = null) {
	let value = initial;
	return {
		read: () => value,
		write: next => { value = next; },
		get value() { return value; },
	};
}

function legacyDraft(overrides = {}) {
	return {
		updatedAt: '2026-12-03T00:00:00.000Z',
		data: {
			text: 'old draft',
			useCw: true,
			cw: 'spoilers',
			visibility: 'followers',
			localOnly: true,
			files: [{ id: 'old-file' }],
			poll: { expiresAt: null, expiredAfter: null, choices: ['a', 'b'], multiple: false },
			visibleUserIds: ['user-a'],
			quoteId: 'quote-a',
			reactionAcceptance: 'likeOnly',
			scheduledAt: 123,
		},
		...overrides,
	};
}

test('draft keys scope every context to the account and preserve legacy lookup keys', () => {
	const first = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: 'reply-1' });
	const second = getComposerDraftKeys({ accountId: 'account-b', channelId: null, renoteId: null, replyId: 'reply-1' });
	const channel = getComposerDraftKeys({ accountId: 'account-a', channelId: 'channel-1', renoteId: null, replyId: null });

	assert.notEqual(first.key, second.key);
	assert.equal(first.legacyKey, 'reply:reply-1');
	assert.equal(first.legacyAccountScoped, false);
	assert.equal(channel.legacyKey, 'channel:channel-1note:account-a');
	assert.equal(channel.legacyAccountScoped, true);
});

test('migrates account-scoped legacy drafts into the versioned DTO', () => {
	const snapshot = createSnapshot('account-a');
	const keys = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: null });
	const storage = createStorage(JSON.stringify({ [keys.legacyKey]: legacyDraft(), untouched: { keep: true } }));
	const repository = createLocalComposerDraftRepository(storage);

	const result = repository.load({ ...keys, accountId: 'account-a', snapshot });

	assert.equal(result.status, 'loaded');
	assert.equal(result.migrated, true);
	assert.equal(result.draft.version, 1);
	assert.equal(result.draft.accountId, 'account-a');
	assert.equal(result.draft.snapshot.state.text, 'old draft');
	assert.equal(result.draft.snapshot.state.files[0].id, 'old-file');
	assert.equal(result.draft.poll.choices[1], 'b');
	assert.equal(result.draft.visibleUserIds[0], 'user-a');
	const stored = JSON.parse(storage.value);
	assert.equal(Object.hasOwn(stored, keys.legacyKey), false);
	assert.deepEqual(stored.untouched, { keep: true });
});

test('does not auto-restore an account-unscoped reply draft; explicit adoption migrates it', () => {
	const snapshot = createSnapshot('account-a', { replyId: 'reply-1' });
	const keys = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: 'reply-1' });
	const legacy = legacyDraft();
	const storage = createStorage(JSON.stringify({ [keys.legacyKey]: legacy }));
	const repository = createLocalComposerDraftRepository(storage);

	const pending = repository.load({ ...keys, accountId: 'account-a', snapshot });
	assert.equal(pending.status, 'legacy-unscoped');
	assert.equal(JSON.parse(storage.value)[keys.legacyKey].data.text, 'old draft');

	const adopted = repository.adoptLegacy({ key: keys.key, legacyKey: keys.legacyKey, accountId: 'account-a', snapshot, legacy: pending.legacy });
	assert.equal(adopted.status, 'loaded');
	assert.equal(adopted.migrated, true);
	assert.equal(adopted.draft.snapshot.context.replyId, 'reply-1');
	assert.equal(Object.hasOwn(JSON.parse(storage.value), keys.legacyKey), false);
});

test('saves a detached versioned snapshot and removes only the selected account draft', () => {
	const snapshot = createSnapshot();
	const keys = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: null });
	const storage = createStorage(JSON.stringify({ other: { version: 1 } }));
	const repository = createLocalComposerDraftRepository(storage);
	const extras = {
		poll: { expiresAt: null, expiredAfter: null, choices: ['one', 'two'], multiple: true },
		visibleUserIds: ['user-b'],
		reactionAcceptance: null,
		scheduledAt: null,
	};

	assert.equal(repository.save(keys.key, 'account-a', snapshot, extras), true);
	snapshot.state.files[0].name = 'changed after save';
	const saved = JSON.parse(storage.value)[keys.key];
	assert.equal(saved.version, 1);
	assert.equal(saved.snapshot.state.files[0].name, 'photo.png');
	assert.deepEqual(saved.poll.choices, ['one', 'two']);
	assert.equal(repository.remove(keys.key), true);
	assert.deepEqual(JSON.parse(storage.value), { other: { version: 1 } });
});

test('preserves corrupt storage and unsupported draft versions', () => {
	const keys = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: null });
	const snapshot = createSnapshot();
	const corrupt = createStorage('{broken');
	const corruptRepository = createLocalComposerDraftRepository(corrupt);
	assert.equal(corruptRepository.load({ ...keys, accountId: 'account-a', snapshot }).status, 'storage-error');
	assert.equal(corrupt.value, '{broken');

	const future = { version: 2, accountId: 'account-a' };
	const futureStorage = createStorage(JSON.stringify({ [keys.key]: future }));
	const futureRepository = createLocalComposerDraftRepository(futureStorage);
	assert.equal(futureRepository.load({ ...keys, accountId: 'account-a', snapshot }).status, 'incompatible');
	assert.equal(futureRepository.save(keys.key, 'account-a', snapshot, {
		poll: null,
		visibleUserIds: [],
		reactionAcceptance: null,
		scheduledAt: null,
	}), false);
	assert.deepEqual(JSON.parse(futureStorage.value)[keys.key], future);
});

test('refuses a draft whose account metadata does not match its storage key', () => {
	const snapshot = createSnapshot('account-a');
	const keys = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: null });
	const foreignDraft = {
		version: 1,
		accountId: 'account-b',
		updatedAt: '2026-12-03T00:00:00.000Z',
		snapshot,
		poll: null,
		visibleUserIds: [],
		reactionAcceptance: null,
		scheduledAt: null,
	};
	const storage = createStorage(JSON.stringify({ [keys.key]: foreignDraft }));
	const repository = createLocalComposerDraftRepository(storage);

	assert.equal(repository.load({ ...keys, accountId: 'account-a', snapshot }).status, 'incompatible');
	assert.equal(repository.remove(keys.key), true);
	assert.equal(Object.hasOwn(JSON.parse(storage.value), keys.key), false);
});

test('reports storage write failures without discarding the stored legacy draft', () => {
	const snapshot = createSnapshot();
	const keys = getComposerDraftKeys({ accountId: 'account-a', channelId: null, renoteId: null, replyId: null });
	const original = JSON.stringify({ [keys.legacyKey]: legacyDraft() });
	const storage = { read: () => original, write: () => { throw new Error('quota exceeded'); } };
	const repository = createLocalComposerDraftRepository(storage);

	assert.equal(repository.load({ ...keys, accountId: 'account-a', snapshot }).status, 'storage-error');
	assert.equal(repository.save(keys.key, 'account-a', snapshot, {
		poll: null,
		visibleUserIds: [],
		reactionAcceptance: null,
		scheduledAt: null,
	}), false);
	assert.equal(JSON.parse(storage.read())[keys.legacyKey].data.text, 'old draft');
});
