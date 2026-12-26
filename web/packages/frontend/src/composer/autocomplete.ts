/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';

export type CompleteInfo = {
	user: {
		payload: Misskey.entities.User;
		query: string | null;
	},
	hashtag: {
		payload: string;
		query: string;
	},
	// `:emo` -> `:emoji:` or some unicode emoji
	emoji: {
		payload: string;
		query: string;
	},
	// like emoji but for `:emoji:` -> unicode emoji
	emojiComplete: {
		payload: string;
		query: string;
	},
	mfmTag: {
		payload: string;
		query: string;
	},
	mfmParam: {
		payload: string;
		query: {
			tag: string;
			params: string[];
		};
	},
};

/** 末尾が `$[タグ名.引数` の形になっているかを判定する。1: タグ名, 2: 引数部分 */
export const MFM_PARAM_QUERY_REGEX = /\$\[([a-zA-Z0-9]+)\.([^\s\]]*)$/;

export type SuggestionType = 'user' | 'hashtag' | 'emoji' | 'mfmTag' | 'mfmParam';

export type AutocompleteTrigger =
	| { type: 'user'; query: string | null }
	| { type: 'hashtag' | 'emoji' | 'emojiComplete' | 'mfmTag'; query: string }
	| { type: 'mfmParam'; query: { tag: string; params: string[] } };

export function getAutocompleteTrigger(text: string, onlyType: readonly SuggestionType[]): AutocompleteTrigger | null {
	const mentionCandidate = text.split(/[^a-zA-Z0-9_@.\-]+/).pop()!;
	const mentionIndex = mentionCandidate.lastIndexOf('@');
	const hashtagIndex = text.lastIndexOf('#');
	const emojiIndex = text.lastIndexOf(':');
	const mfmTagIndex = text.lastIndexOf('$');
	const max = Math.max(mentionIndex, hashtagIndex, emojiIndex, mfmTagIndex);
	if (max === -1) return null;

	// キャレットが `$[タグ名.引数` の引数部分にある場合のみ引数補完の対象とする
	const mfmParamMatch = MFM_PARAM_QUERY_REGEX.exec(text);
	const maybeMention = mentionIndex !== -1;
	const isHashtag = hashtagIndex !== -1;
	const isMfmParam = mfmParamMatch != null;
	const isMfmTag = mfmTagIndex !== -1 && !isMfmParam;
	const isEmoji = emojiIndex !== -1 && text.split(/:[a-z0-9_+\-]+:/).pop()!.includes(':');
	const isEmojiCompleteToUnicode = !isEmoji && emojiIndex === text.length - 1;

	if (maybeMention && onlyType.includes('user')) {
		const mentionIndexAlt = mentionCandidate.lastIndexOf('@', mentionIndex - 1);
		const mentionIndexLeft = (mentionIndexAlt !== -1 && mentionIndexAlt !== mentionIndex - 1) ? mentionIndexAlt : mentionIndex;
		const isMention = mentionIndexLeft === 0 || '_@.-'.includes(mentionCandidate[mentionIndexLeft - 1]);

		if (isMention) {
			const username = mentionCandidate.substring(mentionIndexLeft + 1);
			if (username !== '' && username.match(/^[a-zA-Z0-9_@.\-]+$/)) return { type: 'user', query: username };
			if (username === '') return { type: 'user', query: null };
		}
	}

	if (isHashtag && onlyType.includes('hashtag')) {
		const hashtag = text.substring(hashtagIndex + 1);
		if (!hashtag.includes(' ')) return { type: 'hashtag', query: hashtag };
	}

	if (isEmoji && onlyType.includes('emoji')) {
		const emoji = text.substring(emojiIndex + 1);
		if (!emoji.includes(' ')) return { type: 'emoji', query: emoji };
	}

	if (isEmojiCompleteToUnicode && onlyType.includes('emoji')) {
		const emoji = text.substring(text.lastIndexOf(':', text.length - 2) + 1, text.length - 1);
		if (!emoji.includes(' ')) return { type: 'emojiComplete', query: emoji };
	}

	if (isMfmTag && onlyType.includes('mfmTag')) {
		const mfmTag = text.substring(mfmTagIndex + 1);
		if (!mfmTag.includes(' ')) return { type: 'mfmTag', query: mfmTag.startsWith('[') ? mfmTag.slice(1) : mfmTag };
	}

	if (mfmParamMatch != null && onlyType.includes('mfmParam')) {
		return {
			type: 'mfmParam',
			query: {
				tag: mfmParamMatch[1],
				params: mfmParamMatch[2].split(','),
			},
		};
	}

	return null;
}

export function createAutocompleteRequestGate() {
	let latestRequest = 0;
	let controller: AbortController | undefined;

	return {
		begin: () => {
			controller?.abort();
			controller = new AbortController();
			return { id: ++latestRequest, signal: controller.signal };
		},
		invalidate: () => {
			latestRequest++;
			controller?.abort();
			controller = undefined;
		},
		apply<T>(request: number, value: T, apply: (value: T) => void): boolean {
			if (request !== latestRequest) return false;
			apply(value);
			return true;
		},
	};
}
