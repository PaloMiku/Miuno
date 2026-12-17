/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { lang } from '@@/js/config.js';
import { en } from './en.js';
import { ja } from './ja.js';
import { zh } from './zh.js';
import { zhTW } from './zh-TW.js';

export type TranslationKey = keyof typeof zh;
export type TranslationParams = Record<string, string | number>;
export type TranslationMessage = { key: TranslationKey; params?: TranslationParams };
/** 带文字链接的提示：link 跟在正文后，在新窗口打开；type 为 error 时前面带错误图标 */
export type LinkedMessage = TranslationMessage & {
	type?: 'error'
	link?: { key: TranslationKey; href: string }
};

export const isTranslationKey = (key: unknown): key is TranslationKey =>
	typeof key === 'string' && Object.hasOwn(zh, key);

const createTranslate =
	(messages: Record<TranslationKey, string>) =>
		(key: TranslationKey, params?: TranslationParams): string =>
			messages[key].replace(/\{(\w+)\}/g, (placeholder, name: string) => {
				const value = params?.[name];
				return typeof value === 'string' || typeof value === 'number' ? String(value) : placeholder;
			});

export type Locale = 'zh-CN' | 'zh-TW' | 'ja-JP' | 'en-US';

/** 跟随 Miuno 界面语言选择可用文案，未匹配的语言回退到英文 */
export const getLocale = (): Locale => {
	const normalized = lang.replace(/_/g, '-').toLowerCase();
	if (normalized.startsWith('zh')) {
		return /(^|-)tw|hk|mo|hant/.test(normalized) ? 'zh-TW' : 'zh-CN';
	}
	if (normalized.startsWith('ja')) return 'ja-JP';
	return 'en-US';
};

const translators = {
	'zh-CN': createTranslate(zh),
	'zh-TW': createTranslate(zhTW),
	'ja-JP': createTranslate(ja),
	'en-US': createTranslate(en),
};

const translator = () => translators[getLocale()];

export const useTranslate = () => {
	const t = translator();
	return (key: TranslationKey, params?: TranslationParams): string => t(key, params);
};

export const translate = (key: TranslationKey, params?: TranslationParams): string =>
	translator()(key, params);
