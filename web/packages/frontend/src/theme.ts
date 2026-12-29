/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ref, nextTick } from 'vue';
import { EventEmitter } from 'eventemitter3';
import { isSafeMode } from '@@/js/config.js';
import miunoLight from '@@/themes/l-miuno.json5';
import miunoDark from '@@/themes/d-miuno.json5';
import mikuLight from '@@/themes/l-miku.json5';
import mikuDark from '@@/themes/d-miku.json5';
import newYearLight from '@@/themes/l-chinese-new-year.json5';
import newYearDark from '@@/themes/d-chinese-new-year.json5';
import { applyThemeVariables, compile, getBuiltinThemes, parseThemeCode } from '@@/js/theme.js';
import type { Theme, CompiledTheme } from '@@/js/theme.js';
import { deepClone } from '@/utility/clone.js';
import { miLocalStorage } from '@/local-storage.js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { prefer } from '@/preferences.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { syncSwTheme } from '@/utility/initialize-sw.js';

export const illustratedThemes = [
	{ theme: miunoLight, art: 'miuno' },
	{ theme: miunoDark, art: 'miuno' },
	{ theme: mikuLight, art: 'miku' },
	{ theme: mikuDark, art: 'miku' },
	{ theme: newYearLight, art: 'new-year' },
	{ theme: newYearDark, art: 'new-year' },
];

export let themeFrameSync = Promise.resolve();

function unlockThemeFrame(themeId: string) {
	if (!$i || isSafeMode) return;
	const family = illustratedThemes.find(entry => entry.theme.id === themeId)?.art;
	if (family !== 'miuno' && family !== 'miku') return;
	const key = `themeFrame:${$i.id}:${family}` as const;
	if (miLocalStorage.getItem(key)) return;
	themeFrameSync = miunoApi('i/registry/set', {
		scope: ['client', 'themeFrames'], key: family, value: true,
	}).then(() => {
		miLocalStorage.setItem(key, '1');
	}).catch(error => {
		// Leave the cache empty so the next activation retries the write.
		console.warn('Could not sync the theme frame', error);
	});
}

type ThemeManagerEvents = {
	'themeChanging': () => void;
	'themeChanged': () => void;
	'previewStateChanged': (isPreview: boolean) => void;
};

type ThemeSnapshot = {
	theme: Theme;
	compiled: CompiledTheme;
};

class ThemeManager extends EventEmitter<ThemeManagerEvents> {
	private saved: ThemeSnapshot | null = null;
	private preview: ThemeSnapshot | null = null;

	get theme() { return this.saved?.theme ?? null; }
	get compiledTheme() { return this.saved?.compiled ?? null; }
	get currentTheme() { return (this.preview ?? this.saved)?.theme ?? null; }
	get currentThemeId() { return this.currentTheme?.id; }
	get currentCompiledTheme() { return (this.preview ?? this.saved)?.compiled ?? null; }
	get isPreviewMode() { return this.preview != null; }

	public updateTheme(theme: Theme) {
		unlockThemeFrame(theme.id);
		this.saved = { theme: deepClone(theme), compiled: compile(theme) };
		this.clearPreview();
		miLocalStorage.setItem('theme', JSON.stringify(this.saved.compiled));
		miLocalStorage.setItem('themeId', this.saved.theme.id);
		const splash = this.saved.theme.splash ?? 'plain';
		miLocalStorage.setItem('themeSplash', splash);
		if (!isSafeMode) window.document.documentElement.dataset.splash = splash;
		syncSwTheme(this.saved.compiled);
	}

	public previewTheme(theme: Theme) {
		const wasPreviewing = this.isPreviewMode;
		this.preview = { theme: deepClone(theme), compiled: compile(theme) };
		if (!wasPreviewing) this.emit('previewStateChanged', true);
		this.applyTheme();
	}

	public clearPreview() {
		if (this.preview) {
			this.preview = null;
			this.emit('previewStateChanged', false);
		}
		this.applyTheme();
	}

	private applyTheme() {
		if (this.currentTheme == null || this.currentCompiledTheme == null) return;

		const root = window.document.documentElement;
		if (window.document.startViewTransition != null && window.document.visibilityState === 'visible') {
			root.classList.add('_themeChanging_');
			try {
				const transition = window.document.startViewTransition(async () => {
					this.updateAttributes();
					await nextTick();
				});
				transition.finished.catch(console.error).finally(() => {
					root.classList.remove('_themeChanging_');
					this.emit('themeChanged');
				});
				return;
			} catch (err) {
				root.classList.remove('_themeChanging_');
				console.error(err);
			}
		}

		this.updateAttributes();
		this.emit('themeChanged');
	}

	private updateAttributes() {
		if (!this.currentTheme || !this.currentCompiledTheme) return;

		const scheme = applyThemeVariables(this.currentTheme, this.currentCompiledTheme);
		const root = window.document.documentElement;
		root.style.setProperty('color-scheme', scheme);
		const art = illustratedThemes.find(({ theme }) => theme.id === this.currentThemeId)?.art;
		if (art) {
			root.dataset.themeArt = art;
		} else {
			delete root.dataset.themeArt;
		}

		this.emit('themeChanging');
	}
}

export const themeManager = new ThemeManager();
export const isPreviewMode = ref(false);

themeManager.on('previewStateChanged', (preview) => {
	isPreviewMode.value = preview;
});

export async function addTheme(theme: Theme): Promise<void> {
	if ($i == null) return;
	const builtinThemes = await getBuiltinThemes();
	if (builtinThemes.some(t => t.id === theme.id)) {
		throw new Error('builtin theme');
	}
	const themes = prefer.s.themes;
	if (themes.some(t => t.id === theme.id)) {
		throw new Error('already exists');
	}
	prefer.commit('themes', [...themes, theme]);
}

export async function removeTheme(theme: Theme): Promise<void> {
	if ($i == null) return;
	const themes = prefer.s.themes.filter(t => t.id !== theme.id);
	prefer.commit('themes', themes);
}

export async function installTheme(code: string): Promise<void> {
	const theme = parseThemeCode(code);
	if (theme == null) return;
	await addTheme(theme);
}

export function clearAppliedThemeCache() {
	miLocalStorage.removeItem('theme');
	miLocalStorage.removeItem('themeId');
	miLocalStorage.removeItem('themeSplash');
}

export function handleThemeInstallError(err: unknown) {
	if (err instanceof Error) {
		let message = '';
		switch (err.message.toLowerCase()) {
			case 'this theme is already installed':
			case 'already exists':
			case 'builtin theme':
				message = i18n.ts._theme.alreadyInstalled;
				break;
			default:
				message = i18n.ts._theme.invalid;
				break;
		}

		os.alert({
			type: 'error',
			text: message,
		});
	}

	console.error(err);
}
