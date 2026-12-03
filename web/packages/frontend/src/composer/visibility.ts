/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type ComposerVisibility = 'public' | 'home' | 'followers' | 'specified';

export function isVisibilityOptionDisabled(
	visibility: ComposerVisibility,
	isSilenced: boolean,
	isReplyVisibilitySpecified: boolean,
): boolean {
	return visibility === 'public'
		? isSilenced || isReplyVisibilitySpecified
		: (visibility === 'home' || visibility === 'followers') && isReplyVisibilitySpecified;
}

export function resolveInitialVisibility(input: {
	current: ComposerVisibility;
	isSilenced: boolean;
	isChannel: boolean;
	replyVisibility?: ComposerVisibility | null;
}): ComposerVisibility {
	let visibility = input.current;

	if (input.isSilenced && visibility === 'public') {
		visibility = 'home';
	}

	if (input.isChannel) {
		visibility = 'public';
	}

	if (input.replyVisibility != null && ['home', 'followers', 'specified'].includes(input.replyVisibility)) {
		if (input.replyVisibility === 'home' && visibility === 'followers') {
			visibility = 'followers';
		} else if (['home', 'followers'].includes(input.replyVisibility) && visibility === 'specified') {
			visibility = 'specified';
		} else {
			visibility = input.replyVisibility;
		}
	}

	return visibility;
}

export function addVisibleUserToList<T extends { username: string; host: string | null }>(users: T[], user: T): void {
	if (!users.some(existing => existing.username === user.username && existing.host === user.host)) {
		users.push(user);
	}
}

export function removeVisibleUserFromList<T extends { id: string }>(users: T[], id: string): T[] {
	return users.filter(user => user.id !== id);
}

export function hasMissingSpecifiedMention(input: {
	mentions: Array<{ username: string; host?: string | null }>;
	visibleUsers: Array<{ username: string; host: string | null }>;
	localHost: string;
}): boolean {
	return input.mentions.some(mention => !input.visibleUsers.some(user =>
		user.username === mention.username &&
		(user.host === mention.host || (mention.host === input.localHost && user.host == null))));
}
