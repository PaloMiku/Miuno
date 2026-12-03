/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import {
	addMediaFiles,
	completeMediaUpload,
	detachMediaFile,
	getMediaFileIds,
	isWithinMediaFileLimit,
	replaceMediaFiles,
	setMediaFileComment,
	setMediaFileName,
	setMediaFileSensitive,
} from './media.ts';

test('media operations preserve attachment order and own the supplied array', () => {
	const first = { id: 'file-a' };
	const second = { id: 'file-b' };
	const third = { id: 'file-c' };
	const state = { files: [first, second] };
	const ordered = [second, first];

	replaceMediaFiles(state, ordered);
	ordered.reverse();
	addMediaFiles(state, [third]);

	assert.deepEqual(getMediaFileIds(state), ['file-b', 'file-a', 'file-c']);
});

test('detaching an attachment removes only its reference', () => {
	const state = { files: [{ id: 'file-a' }, { id: 'file-b' }] };

	detachMediaFile(state, 'file-a');

	assert.deepEqual(getMediaFileIds(state), ['file-b']);
});

test('media metadata updates target an attached file and ignore stale IDs', () => {
	const file = { id: 'file-a', name: 'before.png', comment: null, isSensitive: false };
	const state = { files: [file] };

	assert.equal(setMediaFileSensitive(state, 'file-a', true), true);
	assert.equal(setMediaFileName(state, 'file-a', 'after.png'), true);
	assert.equal(setMediaFileComment(state, 'file-a', 'description'), true);
	assert.deepEqual(file, { id: 'file-a', name: 'after.png', comment: 'description', isSensitive: true });

	assert.equal(setMediaFileSensitive(state, 'removed-file', true), false);
	assert.equal(setMediaFileName(state, 'removed-file', 'ignored.png'), false);
	assert.equal(setMediaFileComment(state, 'removed-file', null), false);
	assert.deepEqual(state.files, [file]);
});

test('media attachment validation allows sixteen files and blocks the seventeenth', () => {
	assert.equal(isWithinMediaFileLimit({ files: Array.from({ length: 16 }, (_, index) => ({ id: `file-${index}` })) }), true);
	assert.equal(isWithinMediaFileLimit({ files: Array.from({ length: 17 }, (_, index) => ({ id: `file-${index}` })) }), false);
});

test('completed uploads become attachments and leave the pending queue', () => {
	const uploadedFile = { id: 'uploaded-file' };
	const state = { files: [{ id: 'existing-file' }] };
	let removedFromQueue = 0;

	completeMediaUpload(state, uploadedFile, () => removedFromQueue++);

	assert.deepEqual(getMediaFileIds(state), ['existing-file', 'uploaded-file']);
	assert.equal(removedFromQueue, 1);

	completeMediaUpload(state, null, () => removedFromQueue++);
	assert.deepEqual(getMediaFileIds(state), ['existing-file', 'uploaded-file']);
	assert.equal(removedFromQueue, 1);
});
