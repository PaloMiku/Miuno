/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type LocalFontInfo = {
	id: string;
	family: string;
	fullName: string;
	postscriptName: string;
	style: string;
	label: string;
	cssValue: string;
};

export type LocalFontPreference = `local:${string}`;

type QueryLocalFontsData = {
	family: string;
	fullName: string;
	postscriptName: string;
	style?: string;
};

type WindowWithLocalFonts = Window & {
	queryLocalFonts?: () => Promise<QueryLocalFontsData[]>;
};

const LOCAL_FONT_PREFIX = 'local:';

function quoteFontFamily(value: string): string {
	return `"${value.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;
}

export function localFontOptionValue(font: LocalFontInfo): LocalFontPreference {
	return `${LOCAL_FONT_PREFIX}${font.cssValue}`;
}

export function localFontCssValue(value: string): string | null {
	return value.startsWith(LOCAL_FONT_PREFIX) ? value.slice(LOCAL_FONT_PREFIX.length) : null;
}

export function localFontDisplayName(cssValue: string): string {
	const match = /^"((?:\\.|[^"\\])*)"/.exec(cssValue);
	if (match == null) return cssValue;
	return match[1].replace(/\\(["\\])/g, '$1');
}

export async function queryLocalFonts(): Promise<LocalFontInfo[]> {
	if (typeof window === 'undefined') return [];
	const query = (window as WindowWithLocalFonts).queryLocalFonts;
	if (typeof query !== 'function') return [];

	try {
		const entries = await query.call(window);
		const seen = new Set<string>();
		const fonts: LocalFontInfo[] = [];
		for (const entry of entries) {
			if (typeof entry.family !== 'string' || entry.family === '') continue;
			const family = entry.family;
			const fullName = typeof entry.fullName === 'string' && entry.fullName !== '' ? entry.fullName : family;
			const postscriptName = typeof entry.postscriptName === 'string' ? entry.postscriptName : '';
			const style = typeof entry.style === 'string' ? entry.style : '';
			const id = postscriptName !== '' ? postscriptName : `${family}:${fullName}:${style}`;
			if (seen.has(id)) continue;
			seen.add(id);
			const names = [fullName, postscriptName, family].filter((name, index, list) => name !== '' && list.indexOf(name) === index);
			fonts.push({
				id,
				family,
				fullName,
				postscriptName,
				style,
				label: fullName,
				cssValue: names.map(quoteFontFamily).join(', '),
			});
		}
		fonts.sort((a, b) => a.label.localeCompare(b.label, undefined, { sensitivity: 'base' }) || a.id.localeCompare(b.id));
		return fonts;
	} catch (error) {
		console.error('[novels] failed to read local fonts', error);
		return [];
	}
}
