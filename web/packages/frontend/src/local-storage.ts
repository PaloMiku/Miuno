/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type Keys = (
	'v' |
	'lastVersion' |
	'instance' |
	'instanceCachedAt' |
	'account' |
	'neverShowLocalOnlyInfo' |
	'modifiedVersionMustProminentlyOfferInAgplV3Section13Read' |
	'lastUsed' |
	`lantern:${string}` |
	'lang' |
	'drafts' |
	'composerMode' |
	'hashtags' |
	'colorScheme' |
	'useSystemFont' |
	'fontSize' |
	'fontFamily' |
	'monospaceFont' |
	'ui' |
	'ui_temp' |
	'bootloaderLocales' |
	'theme' |
	'themeId' |
	'themeSplash' |
	`themeFrame:${string}` |
	'customCss' |
	'chatMessageDrafts' |
	'scratchpad' |
	'debug' |
	'preferences' |
	'latestPreferencesUpdate' |
	'hidePreferencesRestoreSuggestion' |
	'isSafeMode' |
	'shellPanelWidth' |
	'shellPanelExpanded' |
	'shellPanelPages' |
	'shellPanelActivePage' |
	`miux:${string}` |
	`ui:folder:${string}` |
	`themes:${string}` | // DEPRECATED
	`aiscript:${string}` |
	'lastEmojisFetchedAt' | // DEPRECATED, stored in indexeddb (13.9.0~)
	'emojis' | // DEPRECATED, stored in indexeddb (13.9.0~);
	`channelLastReadedAt:${string}` |
	`idbfallback::${string}`
);

// セッション毎に廃棄されるLocalStorage代替（セーフモードなどで使用できそう）
//const safeSessionStorage = new Map<Keys, string>();

export const miLocalStorage = {
	getItem: (key: Keys): string | null => {
		try {
			return window.localStorage.getItem(key);
		} catch (error) {
			console.error('[storage] failed to read key', key, error);
			return null;
		}
	},
	setItem: (key: Keys, value: string): boolean => {
		try {
			window.localStorage.setItem(key, value);
			return true;
		} catch (error) {
			console.error('[storage] failed to write key', key, error);
			return false;
		}
	},
	removeItem: (key: Keys): void => {
		try {
			window.localStorage.removeItem(key);
		} catch (error) {
			console.error('[storage] failed to remove key', key, error);
		}
	},
	getItemAsJson: (key: Keys): any | undefined => {
		const item = miLocalStorage.getItem(key);
		if (item === null) {
			return undefined;
		}
		try {
			return JSON.parse(item);
		} catch (error) {
			console.error('[storage] failed to parse key', key, error);
			return undefined;
		}
	},
	setItemAsJson: (key: Keys, value: any): boolean => {
		try {
			return miLocalStorage.setItem(key, JSON.stringify(value));
		} catch (error) {
			console.error('[storage] failed to serialize key', key, error);
			return false;
		}
	},
};
