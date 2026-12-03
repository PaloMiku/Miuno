/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import insertTextAtCursor from 'insert-text-at-cursor';
import { replaceTextRange, wrapTextRange } from './text.js';
import type { TextRange } from './text.js';

export function createTextareaAdapter(
	getTextarea: () => HTMLInputElement | HTMLTextAreaElement | null,
	readModel: () => string,
	setModel: (text: string) => void,
) {
	function getText(): string {
		return getTextarea()?.value ?? readModel();
	}

	function getSelection(): TextRange {
		const textarea = getTextarea();
		const end = getText().length;
		return {
			start: textarea?.selectionStart ?? end,
			end: textarea?.selectionEnd ?? end,
		};
	}

	function replaceRange(range: TextRange, replacement: string) {
		const result = replaceTextRange(getText(), range, replacement);
		setModel(result.text);
		return result;
	}

	function wrapRange(range: TextRange, before: string, after: string) {
		const result = wrapTextRange(getText(), range, before, after);
		setModel(result.text);
		return result;
	}

	return {
		getText,
		getSelection,
		setText: setModel,
		setSelection: (range: TextRange) => getTextarea()?.setSelectionRange(range.start, range.end),
		focus: () => getTextarea()?.focus(),
		insertText: (text: string) => {
			const textarea = getTextarea();
			if (textarea == null) {
				replaceRange(getSelection(), text);
			} else {
				insertTextAtCursor(textarea, text);
			}
		},
		replaceRange,
		wrapRange,
	};
}
