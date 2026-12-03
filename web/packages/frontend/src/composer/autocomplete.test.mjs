/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createAutocompleteRequestGate, getAutocompleteTrigger } from './autocomplete.ts';

function deferred() {
	let resolve;
	const promise = new Promise(done => { resolve = done; });
	return { promise, resolve };
}

test('only the newest autocomplete request can update the suggestions', async () => {
	const gate = createAutocompleteRequestGate();
	const oldResponse = deferred();
	const newResponse = deferred();
	const shown = [];
	const oldRequest = gate.begin();
	const newRequest = gate.begin();
	assert.equal(oldRequest.signal.aborted, true);
	const apply = (request, response) => response.then(items => gate.apply(request.id, items, result => shown.push(...result)));

	const oldApply = apply(oldRequest, oldResponse.promise);
	const newApply = apply(newRequest, newResponse.promise);
	newResponse.resolve(['new-result']);
	await newApply;
	oldResponse.resolve(['stale-result']);
	await oldApply;

	assert.deepEqual(shown, ['new-result']);
});

test('closing autocomplete invalidates a pending request', async () => {
	const gate = createAutocompleteRequestGate();
	const response = deferred();
	const shown = [];
	const request = gate.begin();
	const apply = response.promise.then(items => gate.apply(request.id, items, result => shown.push(...result)));

	gate.invalidate();
	assert.equal(request.signal.aborted, true);
	response.resolve(['stale-result']);
	await apply;

	assert.deepEqual(shown, []);
});

const triggerCases = [
	{ name: 'user mention', text: '@alice', allowed: ['user'], want: { type: 'user', query: 'alice' } },
	{ name: 'empty user mention', text: '@', allowed: ['user'], want: { type: 'user', query: null } },
	{ name: 'hashtag', text: '#miuno', allowed: ['hashtag'], want: { type: 'hashtag', query: 'miuno' } },
	{ name: 'emoji', text: ':sparkles', allowed: ['emoji'], want: { type: 'emoji', query: 'sparkles' } },
	{ name: 'emoji completion', text: ':ok:', allowed: ['emoji'], want: { type: 'emojiComplete', query: 'ok' } },
	{ name: 'MFM tag', text: '$[shake', allowed: ['mfmTag'], want: { type: 'mfmTag', query: 'shake' } },
	{ name: 'MFM parameter', text: '$[scale.x', allowed: ['mfmParam'], want: { type: 'mfmParam', query: { tag: 'scale', params: ['x'] } } },
	{ name: 'disallowed source', text: '#miuno', allowed: ['user'], want: null },
];

for (const item of triggerCases) {
	test(`detects ${item.name} trigger`, () => {
		assert.deepEqual(getAutocompleteTrigger(item.text, item.allowed), item.want);
	});
}
