/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type TranslationProvider = 'google' | 'yandex' | 'huoshan' | 'translatecom';

export type TranslationResult = {
	sourceLang: string;
	text: string;
};

const GOOGLE_TRANSLATE_URL = 'https://translate.googleapis.com/translate_a/single';
const YANDEX_DETECT_URL = 'https://translate.yandex.net/api/v1/tr.json/detect';
const YANDEX_TRANSLATE_URL = 'https://browser.translate.yandex.net/api/v1/tr.json/translate';
const HUOSHAN_TRANSLATE_URL = 'https://translate.volcengine.com/crx/translate/v1/';
const TRANSLATECOM_DETECT_URL = 'https://www.translate.com/translator/ajax_lang_auto_detect';
const TRANSLATECOM_TRANSLATE_URL = 'https://www.translate.com/translator/translate_mt';

function baseLanguage(lang: string): string {
	return lang.replace(/_/g, '-').split('-')[0] || lang;
}

function isTraditionalChinese(lang: string): boolean {
	return /(tw|hk|mo|hant)/.test(lang.replace(/_/g, '-').toLowerCase());
}

function chineseLanguage(lang: string, traditional: string, simplified = 'zh'): string {
	return isTraditionalChinese(lang) ? traditional : simplified;
}

function decodeHtml(text: string): string {
	const element = window.document.createElement('textarea');
	element.innerHTML = text;
	return element.value;
}

async function translateWithGoogle(text: string, targetLang: string): Promise<TranslationResult> {
	const query = new URLSearchParams({
		client: 'gtx',
		sl: 'auto',
		tl: baseLanguage(targetLang),
		dt: 't',
		q: text,
	});
	const res = await window.fetch(`${GOOGLE_TRANSLATE_URL}?${query}`, {
		headers: { Accept: 'application/json' },
	});
	if (!res.ok) {
		throw new Error(`Google translation failed with ${res.status}`);
	}

	const answer = await res.json() as unknown[];
	const segments = Array.isArray(answer[0]) ? answer[0] : [];
	let translated = '';
	for (const segment of segments) {
		if (Array.isArray(segment) && typeof segment[0] === 'string') {
			translated += segment[0];
		}
	}
	if (translated === '') {
		throw new Error('Google translation returned no translation');
	}
	return {
		sourceLang: typeof answer[2] === 'string' ? answer[2] : 'unknown',
		text: translated,
	};
}

async function translateWithYandex(text: string, targetLang: string): Promise<TranslationResult> {
	const detectQuery = new URLSearchParams({
		srv: 'browser_video_translation',
		text,
	});
	const detectRes = await window.fetch(`${YANDEX_DETECT_URL}?${detectQuery}`);
	if (!detectRes.ok) {
		throw new Error(`Yandex language detection failed with ${detectRes.status}`);
	}
	const detected = await detectRes.json() as { lang?: string };
	const sourceLang = detected.lang;
	if (typeof sourceLang !== 'string' || sourceLang === '') {
		throw new Error('Yandex language detection returned no language');
	}

	const target = baseLanguage(targetLang);
	const query = new URLSearchParams({
		srv: 'browser_video_translation',
		lang: `${sourceLang}-${target}`,
		text,
	});
	const res = await window.fetch(`${YANDEX_TRANSLATE_URL}?${query}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
		body: 'maxRetryCount=2&fetchAbortTimeout=500',
	});
	if (!res.ok) {
		throw new Error(`Yandex translation failed with ${res.status}`);
	}
	const answer = await res.json() as { code?: number; message?: string; text?: string[] };
	const translation = answer.text?.[0];
	if (answer.code !== 200 || typeof translation !== 'string') {
		throw new Error(`Yandex translation failed: ${answer.message ?? 'no translation'}`);
	}
	return {
		sourceLang,
		text: translation,
	};
}

async function translateWithHuoshan(text: string, targetLang: string): Promise<TranslationResult> {
	const normalized = targetLang.replace(/_/g, '-').toLowerCase();
	const target = normalized.startsWith('zh')
		? chineseLanguage(normalized, 'zh-Hant')
		: baseLanguage(targetLang);

	const res = await window.fetch(HUOSHAN_TRANSLATE_URL, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({
			text,
			target_language: target,
			enable_user_glossary: false,
			glossary_list: [],
			category: '',
		}),
	});
	if (!res.ok) {
		throw new Error(`Huoshan translation failed with ${res.status}`);
	}
	const answer = await res.json() as {
		translation?: string;
		detected_language?: string;
		base_resp?: { status_code?: number; status_message?: string };
	};
	if (answer.base_resp?.status_code !== 0 || typeof answer.translation !== 'string') {
		throw new Error(`Huoshan translation failed: ${answer.base_resp?.status_message ?? 'no translation'}`);
	}
	return {
		sourceLang: answer.detected_language ?? 'unknown',
		text: answer.translation,
	};
}

async function translateWithTranslateCom(text: string, targetLang: string): Promise<TranslationResult> {
	const detectBody = new URLSearchParams({ text_to_translate: text });
	const detectRes = await window.fetch(TRANSLATECOM_DETECT_URL, {
		method: 'POST',
		headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
		body: detectBody,
	});
	if (!detectRes.ok) {
		throw new Error(`Translate.com language detection failed with ${detectRes.status}`);
	}
	const detected = await detectRes.json() as { result?: string; language?: string };
	const sourceLang = detected.language;
	if (detected.result !== 'success' || typeof sourceLang !== 'string' || sourceLang === '') {
		throw new Error('Translate.com language detection returned no language');
	}

	const normalized = targetLang.replace(/_/g, '-').toLowerCase();
	const target = normalized.startsWith('zh')
		? chineseLanguage(normalized, 'zh-TW')
		: baseLanguage(targetLang);

	const body = new URLSearchParams({
		text_to_translate: text,
		source_lang: sourceLang,
		translated_lang: target,
		use_cache_only: 'false',
	});
	const res = await window.fetch(TRANSLATECOM_TRANSLATE_URL, {
		method: 'POST',
		headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
		body,
	});
	if (!res.ok) {
		throw new Error(`Translate.com translation failed with ${res.status}`);
	}
	const answer = await res.json() as { result?: string; translated_text?: string };
	if (answer.result !== 'success' || typeof answer.translated_text !== 'string') {
		throw new Error('Translate.com translation returned no translation');
	}
	return {
		sourceLang,
		text: decodeHtml(answer.translated_text),
	};
}

export async function translateText(provider: TranslationProvider, text: string, targetLang: string): Promise<TranslationResult> {
	switch (provider) {
		case 'yandex':
			return translateWithYandex(text, targetLang);
		case 'huoshan':
			return translateWithHuoshan(text, targetLang);
		case 'translatecom':
			return translateWithTranslateCom(text, targetLang);
		case 'google':
		default:
			return translateWithGoogle(text, targetLang);
	}
}
