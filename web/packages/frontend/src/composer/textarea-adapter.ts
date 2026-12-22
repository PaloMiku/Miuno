/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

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

	return {
		getText,
		getSelection,
		setText: setModel,
		setSelection: (range: TextRange) => getTextarea()?.setSelectionRange(range.start, range.end),
		focus: () => getTextarea()?.focus(),
	};
}
