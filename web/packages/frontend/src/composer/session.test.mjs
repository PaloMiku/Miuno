/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import { reactive } from 'vue';
import { clearComposerText, createComposerSession, snapshotComposerSession } from './session.ts';
import { useComposerSession } from './use-session.ts';

test('each composer session owns its context and core state', () => {
	const initialFiles = [{ id: 'shared-file' }];
	const first = useComposerSession({
		accountId: 'account-a',
		reply: { id: 'reply-a' },
		renote: null,
		quoteId: null,
		channel: null,
		editNote: null,
	}, {
		text: 'first draft',
		useCw: false,
		cw: null,
		visibility: 'public',
		localOnly: false,
		files: initialFiles,
	});
	const second = useComposerSession({
		accountId: 'account-b',
		reply: null,
		renote: null,
		quoteId: null,
		channel: null,
		editNote: null,
	}, {
		text: '',
		useCw: false,
		cw: null,
		visibility: 'home',
		localOnly: true,
		files: initialFiles,
	});

	first.context.reply = { id: 'reply-b' };
	first.state.text = 'changed';
	first.state.visibility = 'followers';
	first.state.files.push({ id: 'first-only-file' });

	assert.equal(second.context.accountId, 'account-b');
	assert.equal(second.context.reply, null);
	assert.equal(second.state.text, '');
	assert.equal(second.state.visibility, 'home');
	assert.deepEqual(second.state.files, [{ id: 'shared-file' }]);
	assert.deepEqual(initialFiles, [{ id: 'shared-file' }]);
});

test('a composer snapshot contains only serializable context IDs and detached core state', () => {
	const session = createComposerSession({
		accountId: 'account-a',
		reply: { id: 'reply-a', user: { username: 'sender' } },
		renote: { id: 'quote-a' },
		quoteId: 'pasted-quote-a',
		channel: { id: 'channel-a', name: 'channel' },
		editNote: { id: 'edit-a' },
	}, {
		text: 'hello',
		useCw: true,
		cw: 'content warning',
		visibility: 'specified',
		localOnly: false,
		files: [{ id: 'file-a', properties: { width: 640 } }],
	});

	const snapshot = snapshotComposerSession(session);

	assert.deepEqual(snapshot, {
		context: {
			accountId: 'account-a',
			replyId: 'reply-a',
			renoteId: 'quote-a',
			quoteId: 'pasted-quote-a',
			channelId: 'channel-a',
			editNoteId: 'edit-a',
		},
		state: {
			text: 'hello',
			useCw: true,
			cw: 'content warning',
			visibility: 'specified',
			localOnly: false,
			files: [{ id: 'file-a', properties: { width: 640 } }],
		},
	});

	session.context.reply = null;
	session.context.quoteId = 'pasted-quote-b';
	session.state.text = 'changed';
	session.state.files.push({ id: 'file-b' });
	assert.equal(snapshot.context.replyId, 'reply-a');
	assert.equal(snapshot.context.quoteId, 'pasted-quote-a');
	assert.equal(snapshot.state.text, 'hello');
	assert.deepEqual(snapshot.state.files, [{ id: 'file-a', properties: { width: 640 } }]);
	session.state.files[0].properties.width = 1280;
	assert.equal(snapshot.state.files[0].properties.width, 640);
});

test('the Vue session adapter snapshots its current reactive state as plain data', () => {
	const file = reactive({ id: 'file-reactive', properties: { width: 640 } });
	const session = useComposerSession({
		accountId: 'account-a',
		reply: { id: 'reply-a' },
		renote: null,
		quoteId: null,
		channel: { id: 'channel-a' },
		editNote: null,
	}, {
		text: 'before',
		useCw: false,
		cw: null,
		visibility: 'home',
		localOnly: true,
		files: [file],
	});

	session.state.text = 'after';
	session.context.reply = null;
	session.context.quoteId = 'pasted-quote-a';

	assert.deepEqual(JSON.parse(JSON.stringify(session.snapshot())), {
		context: {
			accountId: 'account-a',
			replyId: null,
			renoteId: null,
			quoteId: 'pasted-quote-a',
			channelId: 'channel-a',
			editNoteId: null,
		},
		state: {
			text: 'after',
			useCw: false,
			cw: null,
			visibility: 'home',
			localOnly: true,
			files: [{ id: 'file-reactive', properties: { width: 640 } }],
		},
	});
	assert.doesNotThrow(() => structuredClone(session.snapshot()));
});

test('clearing composer text preserves media, posting context and preferences', () => {
	const session = createComposerSession({
		accountId: 'account-a',
		reply: { id: 'reply-a' },
		renote: { id: 'renote-a' },
		quoteId: 'pasted-quote-a',
		channel: { id: 'channel-a' },
		editNote: { id: 'edit-a' },
	}, {
		text: 'draft',
		useCw: true,
		cw: 'warning',
		visibility: 'followers',
		localOnly: true,
		files: [{ id: 'file-a' }],
	});

	clearComposerText(session);

	assert.equal(session.state.text, '');
	assert.equal(session.state.cw, null);
	assert.deepEqual(session.state.files, [{ id: 'file-a' }]);
	assert.equal(session.state.useCw, true);
	assert.equal(session.state.visibility, 'followers');
	assert.equal(session.state.localOnly, true);
	assert.equal(session.context.reply?.id, 'reply-a');
	assert.equal(session.context.renote?.id, 'renote-a');
	assert.equal(session.context.quoteId, null);
	assert.equal(session.context.channel?.id, 'channel-a');
	assert.equal(session.context.editNote?.id, 'edit-a');
});
