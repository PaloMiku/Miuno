/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';

export type ComposerTarget = {
	id: string;
};

export type ComposerContext = {
	accountId: string;
	reply: ComposerTarget | null;
	renote: ComposerTarget | null;
	quoteId: string | null;
	channel: ComposerTarget | null;
	editNote: ComposerTarget | null;
};

export type ComposerState = {
	text: string;
	useCw: boolean;
	cw: string | null;
	visibility: 'public' | 'home' | 'followers' | 'specified';
	localOnly: boolean;
	files: Misskey.entities.DriveFile[];
};

export type ComposerSession<TContext extends ComposerContext = ComposerContext> = {
	context: TContext;
	state: ComposerState;
};

export type ComposerSnapshot = {
	context: {
		accountId: string;
		replyId: string | null;
		renoteId: string | null;
	quoteId: string | null;
		channelId: string | null;
		editNoteId: string | null;
	};
	state: ComposerState;
};

export function createComposerSession<TContext extends ComposerContext>(
	context: TContext,
	state: ComposerState,
): ComposerSession<TContext> {
	return {
		context: { ...context },
		state: { ...state, files: [...state.files] },
	};
}

export function snapshotComposerSession(session: ComposerSession): ComposerSnapshot {
	return {
		context: {
			accountId: session.context.accountId,
			replyId: session.context.reply?.id ?? null,
			renoteId: session.context.renote?.id ?? null,
			quoteId: session.context.quoteId,
			channelId: session.context.channel?.id ?? null,
			editNoteId: session.context.editNote?.id ?? null,
		},
		state: { ...session.state, files: session.state.files.map(file => structuredClone(file)) },
	};
}

export function clearComposerText(session: ComposerSession): void {
	session.state.text = '';
	session.state.cw = null;
	session.context.quoteId = null;
}
