/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type TranslationProvider = 'bing' | 'google';

export type TranslationResult = {
	sourceLang: string;
	text: string;
};

const BING_AUTH_URL = 'https://edge.microsoft.com/translate/auth';
const BING_TRANSLATE_URL = 'https://api-edge.cognitive.microsofttranslator.com/translate';
const GOOGLE_TRANSLATE_URL = 'https://translate.googleapis.com/translate_a/single';

let bingToken: { value: string; expiresAt: number } | null = null;
let bingTokenPromise: Promise<string> | null = null;

function baseLanguage(lang: string): string {
	return lang.replace(/_/g, '-').split('-')[0] || lang;
}

function bingLanguage(lang: string): string {
	const normalized = lang.replace(/_/g, '-').toLowerCase();
	if (normalized.startsWith('zh')) {
		return /(tw|hk|mo|hant)/.test(normalized) ? 'zh-Hant' : 'zh-Hans';
	}
	return baseLanguage(lang);
}

function tokenExpiry(token: string): number {
	const parts = token.split('.');
	if (parts.length >= 2) {
		try {
			const payload = JSON.parse(atob(parts[1].replace(/-/g, '+').replace(/_/g, '/')));
			if (typeof payload.exp === 'number' && payload.exp > 0) {
				return (payload.exp - 60) * 1000;
			}
		} catch {
			// The token does not carry a readable expiry; keep it for the fallback period.
		}
	}
	return Date.now() + 10 * 60 * 1000;
}

async function getBingToken(): Promise<string> {
	if (bingToken != null && Date.now() < bingToken.expiresAt) {
		return bingToken.value;
	}
	if (bingTokenPromise != null) {
		return bingTokenPromise;
	}

	bingTokenPromise = (async () => {
		const res = await window.fetch(BING_AUTH_URL, {
			headers: { Accept: '*/*' },
		});
		if (!res.ok) {
			throw new Error(`Bing translation auth failed with ${res.status}`);
		}
		const token = (await res.text()).trim();
		if (token === '') {
			throw new Error('Bing translation auth returned no token');
		}
		bingToken = { value: token, expiresAt: tokenExpiry(token) };
		return token;
	})();

	try {
		return await bingTokenPromise;
	} finally {
		bingTokenPromise = null;
	}
}

async function translateWithBing(text: string, targetLang: string): Promise<TranslationResult> {
	const token = await getBingToken();
	const query = new URLSearchParams({
		'api-version': '3.0',
		to: bingLanguage(targetLang),
	});
	const res = await window.fetch(`${BING_TRANSLATE_URL}?${query}`, {
		method: 'POST',
		headers: {
			Authorization: `Bearer ${token}`,
			'Content-Type': 'application/json',
			Accept: 'application/json',
		},
		body: JSON.stringify([{ Text: text }]),
	});
	if (!res.ok) {
		if (res.status === 401) {
			bingToken = null;
		}
		throw new Error(`Bing translation failed with ${res.status}`);
	}

	const answer = await res.json() as Array<{
		detectedLanguage?: { language?: string };
		translations?: Array<{ text?: string }>;
	}>;
	const translation = answer[0]?.translations?.[0]?.text;
	if (typeof translation !== 'string') {
		throw new Error('Bing translation returned no translation');
	}
	return {
		sourceLang: answer[0]?.detectedLanguage?.language ?? 'unknown',
		text: translation,
	};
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

export async function translateText(provider: TranslationProvider, text: string, targetLang: string): Promise<TranslationResult> {
	if (provider === 'google') {
		return translateWithGoogle(text, targetLang);
	}
	return translateWithBing(text, targetLang);
}
