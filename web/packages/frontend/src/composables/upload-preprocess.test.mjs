/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import { finalizePreprocessedFile } from './upload-preprocess.ts';

test('an aborted preprocess does not publish its file or create preview resources', () => {
	const file = new Blob(['processed image']);
	const item = { aborted: true, preprocessedFile: null };
	const operations = [];

	const finalized = finalizePreprocessedFile(item, () => {
		operations.push('create-file');
		return file;
	}, () => operations.push('create-preview'));

	assert.equal(finalized, false);
	assert.deepEqual(operations, []);
	assert.equal(item.preprocessedFile, null);
});

test('an active preprocess publishes its file after creating preview resources', () => {
	const file = new Blob(['processed video']);
	const item = { aborted: false, preprocessedFile: null };
	const operations = [];

	const finalized = finalizePreprocessedFile(item, () => {
		operations.push('create-file');
		return file;
	}, () => operations.push('create-preview'));

	assert.equal(finalized, true);
	assert.deepEqual(operations, ['create-file', 'create-preview']);
	assert.equal(item.preprocessedFile, file);
});
