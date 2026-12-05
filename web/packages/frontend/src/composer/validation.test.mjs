/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import test from 'node:test';
import { hasBlockingComposerIssues, validateComposer } from './validation.ts';

const validInput = {
	textLength: 5,
	maxTextLength: 100,
	hasFiles: false,
	hasPendingUploads: false,
	hasPoll: false,
	hasLottery: false,
	pollChoiceCount: null,
	hasRenote: false,
	hasQuote: false,
	useCw: false,
	cw: null,
	maxCwTextLength: 100,
	mediaReady: true,
};

test('composer validation reports blocking issues by domain and keeps mention warnings non-blocking', () => {
	const issues = validateComposer({
		...validInput,
		textLength: 101,
		maxTextLength: 100,
		useCw: true,
		cw: 'x'.repeat(101),
		hasPoll: true,
		pollChoiceCount: 1,
		mediaReady: false,
		hasMissingSpecifiedMention: true,
	});

	assert.deepEqual(issues.map(issue => `${issue.source}:${issue.code}`), [
		'text:too-long',
		'cw:too-long',
		'poll:too-few-choices',
		'media:not-ready',
		'visibility:mention-not-specified',
	]);
	assert.deepEqual(issues.map(issue => issue.display), [
		'text-counter',
		'cw-input',
		'poll-editor',
		'upload-queue',
		'specified-mention-warning',
	]);
	assert.equal(hasBlockingComposerIssues(issues), true);
	assert.equal(hasBlockingComposerIssues(issues.filter(issue => issue.source === 'visibility')), false);
});

test('empty posts and missing content warnings retain their separate meanings', () => {
	const issues = validateComposer({ ...validInput, textLength: 0, hasMissingSpecifiedMention: true });

	assert.deepEqual(issues.map(issue => issue.code), ['empty', 'mention-not-specified']);
	assert.equal(hasBlockingComposerIssues(issues), true);
});

test('CW validation reports both a missing value and an exceeded limit', () => {
	const issues = validateComposer({ ...validInput, useCw: true, cw: ' '.repeat(101), maxCwTextLength: 100 });

	assert.deepEqual(issues.map(issue => issue.code), ['required', 'too-long']);
});

test('polls, attachments, and renotes count as content', () => {
	for (const content of [
		{ hasFiles: true },
		{ hasPendingUploads: true },
		{ hasPoll: true, pollChoiceCount: 2 },
		{ hasRenote: true },
		{ hasQuote: true },
		{ hasLottery: true },
	]) {
		assert.equal(validateComposer({ ...validInput, ...content }).some(issue => issue.code === 'empty'), false);
	}
});
