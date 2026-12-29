/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { localFontCssValue } from './localFonts.js';
import type { ReaderPreferences } from './reader.js';
import { i18n } from '@/i18n.js';

const t = i18n.ts._novels;

type FontStylesheet = {
	href: string;
	integrity?: string;
	alternate?: string;
};

// Both CDNs serve the same pinned CSS. Relative WOFF2 URLs follow the selected CDN.
function npmStylesheet(path: string, integrity: string): FontStylesheet {
	return {
		href: `https://cdn.jsdmirror.com/npm/${path}`,
		alternate: `https://cdn.jsdelivr.net/npm/${path}`,
		integrity,
	};
}

export function retryFontStylesheet(event: Event, sheet: FontStylesheet): void {
	const link = event.currentTarget;
	if (link instanceof HTMLLinkElement && sheet.alternate && link.href === sheet.href) {
		link.href = sheet.alternate;
	}
}

export const defaultFonts = [
	{ value: 'literata', label: 'Literata', family: '"Literata Variable"', sheet: npmStylesheet('@fontsource-variable/literata@5.3.1/index.css', 'sha384-O4kpo19PDoVNx0Kht9/A717p+G1rP0FhuoU1ltVBruHCYKA525MOb2SkcvGBZhuy') },
	{ value: 'sourceSerif', label: 'Source Serif 4', family: '"Source Serif 4 Variable"', sheet: npmStylesheet('@fontsource-variable/source-serif-4@5.3.2/index.css', 'sha384-8IPTJv+VT+8XV+kPOatY/z6G1PqTp+O8AqX/7dNBYrJ3zzX9hDC+sa7HNaXYN0Rf') },
	{ value: 'inter', label: 'Inter', family: '"Inter Variable"', sheet: npmStylesheet('@fontsource-variable/inter@5.3.2/index.css', 'sha384-AMjKEmLEpoiyFRvxgBe0Eq7O4c4bIaSYmJfi1fuOLkI9O7RLezRnMGflQUqYYqlr') },
	{ value: 'nunito', label: 'Nunito', family: '"Nunito Variable"', sheet: npmStylesheet('@fontsource-variable/nunito@5.3.1/index.css', 'sha384-FDR7j6lZyUZH3b9V+42MUpI0gtW/yEJL0sCL6vjhnGMPvEN3BAyS1cF45S7Z2t0c') },
	{ value: 'jetbrains', label: 'JetBrains Mono', family: '"JetBrains Mono Variable"', sheet: npmStylesheet('@fontsource-variable/jetbrains-mono@5.3.1/index.css', 'sha384-bNykZ+bGB4FclZiYvLmgUfE8clWCvZlLOJ3v63czgIEgamTe0EhkaLXIbptJkvmW') },
	{ value: 'builtin', label: t.readerFontBuiltin, family: '"Segoe UI", "Helvetica Neue", Arial' },
	{ value: 'serif', label: t.readerDefaultFontSerif, family: 'Georgia, "Times New Roman", "Noto Serif"' },
	{ value: 'sans', label: t.readerDefaultFontSans, family: '"Helvetica Neue", Helvetica, Arial' },
	{ value: 'mono', label: t.readerDefaultFontMono, family: 'SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace' },
] as const;

const song = '"Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", "STSong", "SimSun", "Noto Serif CJK JP", "Hiragino Mincho ProN", "Yu Mincho", "Noto Serif CJK KR", serif';
const hei = '"Noto Sans CJK SC", "Source Han Sans SC", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK JP", sans-serif';
const kai = '"Kaiti SC", "STKaiti", "KaiTi", "Noto Serif CJK SC", "Songti SC", serif';
const rounded = '"Hiragino Maru Gothic ProN", "YouYuan", "幼圆", "PingFang SC", "Noto Sans CJK SC", sans-serif';

export const cjkFonts = [
	{ value: 'hanSerif', label: t.readerFontHanSerif, family: `"Source Han Serif CN VF", ${song}`, sheet: npmStylesheet('@chinese-fonts/syst@3.0.0/dist/SourceHanSerifCN/result.css', 'sha384-9cytBQl+hr6IHsdz6GhWWCpQJu/PuYLE2Qw/aUybA8QyvEVCH1snjKzELqVrUewG') },
	{ value: 'hanSans', label: t.readerFontHanSans, family: `"Source Han Sans SC VF", ${hei}`, sheet: npmStylesheet('cn-fontsource-source-han-sans-sc-vf@1.0.10/font.css', 'sha384-uJohUS9pOE+J8r8Of1sgiAjANz1+t0oWTdwz84RgnjMIJGxazQrXSq/Xz/0ow3zA') },
	{ value: 'wenKai', label: t.readerFontWenKai, family: `"LXGW WenKai", ${kai}`, sheet: npmStylesheet('@chinese-fonts/lxgwwenkai@3.0.0/dist/LXGWWenKai-Regular/result.css', 'sha384-KBoJ3mw/30u4DDppUsR0wMvA3Xh6egaS2FW+FLIKinEyuzrqHHBxvBy0WSX6/4bV') },
	{ value: 'zhuque', label: t.readerFontZhuque, family: `"Zhuque Fangsong (technical preview)", "FangSong", ${song}`, sheet: npmStylesheet('@chinese-fonts/zqfs@3.0.0/dist/ZhuqueFangsong-Regular/result.css', 'sha384-+UYrRHirGEBEHc7ltppHKZVqzFK5QjQQjKvwZfCeJeud7pFoZksq7s3W1uAtqzNK') },
	{ value: 'xiHei', label: t.readerFontXiHei, family: `"LXGW Neo XiHei", ${hei}`, sheet: npmStylesheet('cn-fontsource-lxgw-neo-xi-hei-regular@1.0.1/font.css', 'sha384-v5JuQLAF5O5v3x+TtLwoiWfjx8dq8OAhE681azBw6+7DOy36647agj8/fUNufIkw') },
	{ value: 'hanRounded', label: t.readerFontHanRounded, family: `"Resource Han Rounded SC", ${rounded}`, sheet: { href: 'https://fontsapi.zeoseven.com/989/main/result.css' } },
	{ value: 'builtin', label: t.readerFontBuiltin, family: 'system-ui, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif' },
	{ value: 'serif', label: t.readerFontSerif, family: song },
	{ value: 'sans', label: t.readerFontSans, family: hei },
	{ value: 'kai', label: t.readerFontKai, family: kai },
	{ value: 'rounded', label: t.readerFontRounded, family: rounded },
] as const;

export function readerFontFamily(reader: ReaderPreferences): string {
	const latin = localFontCssValue(reader.defaultFont) ?? defaultFonts.find(font => font.value === reader.defaultFont)?.family;
	const cjk = localFontCssValue(reader.cjkFont) ?? cjkFonts.find(font => font.value === reader.cjkFont)?.family;
	return [latin, cjk].filter(Boolean).join(', ');
}

export function readerFontStylesheets(reader: ReaderPreferences): FontStylesheet[] {
	const latin = defaultFonts.find(font => font.value === reader.defaultFont);
	const cjk = cjkFonts.find(font => font.value === reader.cjkFont);
	return [latin, cjk].flatMap(font => font && 'sheet' in font ? [font.sheet] : []);
}
