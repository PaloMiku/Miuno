/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { applyThemeVariables, compile } from '@@/js/theme.js';
import type { Theme } from '@@/js/theme.js';

let timeout: number | null = null;

export function assertIsTheme(theme: Record<string, unknown>): theme is Theme {
	return typeof theme === 'object' && theme !== null && 'id' in theme && 'name' in theme && 'author' in theme && 'props' in theme;
}

export function applyTheme(theme: Theme) {
	if (timeout) window.clearTimeout(timeout);

	window.document.documentElement.classList.add('_themeChanging_');

	timeout = window.setTimeout(() => {
		window.document.documentElement.classList.remove('_themeChanging_');
	}, 1000);

	// The transparent iframe keeps color-scheme: light dark from style.scss.
	applyThemeVariables(theme, compile(theme));
}
