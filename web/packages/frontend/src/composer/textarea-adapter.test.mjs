/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createTextareaAdapter } from './textarea-adapter.ts';

function createTextarea(value, selectionStart = value.length, selectionEnd = selectionStart) {
	return {
		value,
		selectionStart,
		selectionEnd,
		focused: false,
		focus() { this.focused = true; },
		setSelectionRange(start, end) {
			this.selectionStart = start;
			this.selectionEnd = end;
		},
	};
}

test('reads the live textarea value and selection during composition', () => {
	const textarea = createTextarea('composing text', 4, 9);
	const adapter = createTextareaAdapter(() => textarea, () => 'stale v-model', () => {});

	assert.equal(adapter.getText(), 'composing text');
	assert.deepEqual(adapter.getSelection(), { start: 4, end: 9 });
});

test('replaces the selected range in the model and restores focus and selection', () => {
	const textarea = createTextarea('before selected after', 7, 15);
	let model = textarea.value;
	const adapter = createTextareaAdapter(() => textarea, () => model, value => { model = value; });

	const edit = adapter.replaceRange(adapter.getSelection(), 'new');
	adapter.focus();
	adapter.setSelection({ start: edit.caret, end: edit.caret });

	assert.equal(model, 'before new after');
	assert.equal(textarea.focused, true);
	assert.deepEqual(adapter.getSelection(), { start: 10, end: 10 });
});

test('wrapping the selected range returns the collapsed insertion selection', () => {
	const textarea = createTextarea('a word z', 2, 6);
	let model = textarea.value;
	const adapter = createTextareaAdapter(() => textarea, () => model, value => { model = value; });

	const edit = adapter.wrapRange(adapter.getSelection(), '$[shake ', ']');
	adapter.setSelection(edit.selection);

	assert.equal(model, 'a $[shake word] z');
	assert.deepEqual(adapter.getSelection(), { start: 10, end: 10 });
});

test('falls back to the model when the textarea is detached', () => {
	const adapter = createTextareaAdapter(() => null, () => 'model text', () => {});

	assert.equal(adapter.getText(), 'model text');
	assert.deepEqual(adapter.getSelection(), { start: 10, end: 10 });
});
