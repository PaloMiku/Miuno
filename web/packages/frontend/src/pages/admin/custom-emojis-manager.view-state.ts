/*
 * SPDX-FileCopyrightText: syuilo and other misskey contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ref } from 'vue';
import type { EmojiViewMode } from '@/pages/admin/custom-emojis-manager.impl.js';

const STORAGE_KEY = 'emojiManagerViewMode';

function readStoredViewMode(): EmojiViewMode {
	try {
		const stored = window.localStorage.getItem(STORAGE_KEY);
		if (stored === 'card' || stored === 'table') return stored;
	} catch {
		// localStorage may be unavailable (privacy mode); fall back to the table.
	}
	return 'table';
}

/**
 * The preferred list layout, shared by the local and remote tabs so switching
 * tabs does not change how the manager looks. This is a display preference
 * only; both views read the same rows and the same drafts.
 */
export const emojiViewMode = ref<EmojiViewMode>(readStoredViewMode());

export function setEmojiViewMode(mode: EmojiViewMode): void {
	emojiViewMode.value = mode;
	try {
		window.localStorage.setItem(STORAGE_KEY, mode);
	} catch {
		// Ignore: the preference then only lasts for this page view.
	}
}

export function toggleEmojiViewMode(): void {
	setEmojiViewMode(emojiViewMode.value === 'table' ? 'card' : 'table');
}
