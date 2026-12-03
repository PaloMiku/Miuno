/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type AutocompleteCompletionType = 'user' | 'hashtag' | 'emoji' | 'emojiComplete' | 'mfmTag' | 'mfmParam';

export type TextEdit = {
	text: string;
	caret: number;
};

export type TextRange = {
	start: number;
	end: number;
};

export function replaceTextRange(text: string, range: TextRange, replacement: string): TextEdit {
	const before = text.substring(0, range.start);
	return {
		text: `${before}${replacement}${text.substring(range.end)}`,
		caret: before.length + replacement.length,
	};
}

export function wrapTextRange(text: string, range: TextRange, before: string, after: string): { text: string; selection: TextRange } {
	const prefix = text.substring(0, range.start);
	const selected = text.substring(range.start, range.end);
	const selectionStart = prefix.length + before.length;

	return {
		text: `${prefix}${before}${selected}${after}${text.substring(range.end)}`,
		selection: { start: selectionStart, end: selectionStart },
	};
}

export function applyAutocompleteCompletion(
	text: string,
	caret: number,
	type: AutocompleteCompletionType,
	value: string,
): TextEdit {
	const before = text.substring(0, caret);
	let replacementStart: number;
	let replacement: string;
	let caretOffset: number;

	switch (type) {
		case 'user':
			replacementStart = before.lastIndexOf('@');
			replacement = `@${value} `;
			caretOffset = replacement.length;
			break;
		case 'hashtag':
			replacementStart = before.lastIndexOf('#');
			replacement = `#${value} `;
			caretOffset = replacement.length;
			break;
		case 'emoji':
			replacementStart = before.lastIndexOf(':');
			replacement = value;
			caretOffset = replacement.length;
			break;
		case 'emojiComplete':
			replacementStart = before.lastIndexOf(':', before.length - 2);
			replacement = value;
			caretOffset = replacement.length;
			break;
		case 'mfmTag':
			replacementStart = before.lastIndexOf('$');
			replacement = `$[${value} ]`;
			caretOffset = value.length + 3;
			break;
		case 'mfmParam':
			replacementStart = before.lastIndexOf('.');
			replacement = `.${value}`;
			caretOffset = replacement.length;
			break;
	}

	const edit = replaceTextRange(text, { start: replacementStart, end: caret }, replacement);
	return {
		...edit,
		caret: text.substring(0, replacementStart).length + caretOffset,
	};
}
