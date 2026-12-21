/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { extractHashtagsFromText, normalizeHashtag, parseHashtags } from './hashtags.js';
import type * as Misskey from 'misskey-js';

export type PublishPhase = 'idle' | 'validating' | 'publishing' | 'success' | 'failure';

export function createPublishLifecycle(onPhaseChange: (phase: PublishPhase) => void = () => {}) {
	let phase: PublishPhase = 'idle';

	function transition(next: PublishPhase): boolean {
		const allowed: Record<PublishPhase, PublishPhase[]> = {
			idle: ['validating'],
			validating: ['publishing', 'success', 'failure', 'idle'],
			publishing: ['success', 'failure', 'idle'],
			success: ['idle'],
			failure: ['idle'],
		};
		if (!allowed[phase].includes(next)) return false;
		phase = next;
		onPhaseChange(phase);
		return true;
	}

	return {
		get phase() {
			return phase;
		},
		begin: () => transition('validating'),
		transition,
		finish: (options: { keepSuccess?: boolean } = {}) => {
			if (phase === 'success' && options.keepSuccess) return;
			transition('idle');
		},
	};
}

export type BuildComposerPostInput = {
	text: string;
	fileIds: string[];
	replyId: string | null;
	renoteId: string | null;
	channelId: string | null;
	poll: Misskey.entities.NotesCreateRequest['poll'] | null;
	useCw: boolean;
	cw: string | null;
	localOnly: boolean;
	visibility: 'public' | 'home' | 'followers' | 'specified';
	visibleUserIds: string[];
	reactionAcceptance: Misskey.entities.NotesCreateRequest['reactionAcceptance'];
	withHashtags: boolean;
	hashtags: string;
};

export type ComposerEditPoll = {
	choices: string[];
	multiple: boolean;
	expiresAt: number | null;
};

export type ComposerEditRequest = {
	noteId: string;
	text: string | null;
	cw: string | null;
	fileIds: string[];
	poll: ComposerEditPoll | null;
};

export function buildComposerEditRequest(input: {
	noteId: string;
	text: string;
	fileIds: string[];
	poll: ComposerEditPoll | null;
	useCw: boolean;
	cw: string | null;
}): ComposerEditRequest {
	return {
		noteId: input.noteId,
		text: input.text === '' ? null : input.text,
		cw: input.useCw ? input.cw ?? '' : null,
		fileIds: input.fileIds,
		poll: input.poll,
	};
}

export function buildComposerPostRequest(input: BuildComposerPostInput): Misskey.entities.NotesCreateRequest {
	let text = input.text === '' ? null : input.text;

	if (input.withHashtags && input.hashtags.trim() !== '') {
		const existing = new Set(extractHashtagsFromText(text ?? '').map(tag => normalizeHashtag(tag).toLowerCase()));
		const tags = parseHashtags(input.hashtags).filter(tag => !existing.has(tag.toLowerCase()));
		if (tags.length > 0) {
			const hashtags = tags.map(tag => `#${tag}`).join(' ');
			if (!text) {
				text = hashtags;
			} else {
				const postTextLines = text.split('\n');
				const lastLine = postTextLines.length - 1;
				postTextLines[lastLine] += postTextLines[lastLine].trim() === '' ? hashtags : ` ${hashtags}`;
				text = postTextLines.join('\n');
			}
		}
	}

	return {
		text,
		fileIds: input.fileIds.length > 0 ? input.fileIds : undefined,
		replyId: input.replyId ?? undefined,
		renoteId: input.renoteId ?? undefined,
		channelId: input.channelId ?? undefined,
		poll: input.poll,
		cw: input.useCw ? input.cw ?? '' : null,
		localOnly: input.visibility === 'specified' ? false : input.localOnly,
		visibility: input.visibility,
		visibleUserIds: input.visibility === 'specified' ? input.visibleUserIds : undefined,
		reactionAcceptance: input.reactionAcceptance,
	};
}
