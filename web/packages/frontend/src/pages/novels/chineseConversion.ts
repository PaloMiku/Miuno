/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ref } from 'vue';
import type { ReaderChineseConversion } from './reader.js';

type ActiveChineseConversion = Exclude<ReaderChineseConversion, 'none'>;
type ChineseConverter = (text: string) => string;

const converters = new Map<ActiveChineseConversion, ChineseConverter>();
const pending = new Map<ActiveChineseConversion, Promise<void>>();

// Templates call convertChineseText during render; bumping this ref after a
// lazy converter loads makes them re-render with converted text.
export const conversionRevision = ref(0);

async function loadConverter(mode: ActiveChineseConversion): Promise<ChineseConverter> {
	if (mode === 'simplified') {
		const OpenCC = (await import('opencc-js/t2cn')).default;
		return OpenCC.Converter({ from: 't', to: 'cn' });
	}
	const OpenCC = (await import('opencc-js/cn2t')).default;
	return OpenCC.Converter({ from: 'cn', to: 't' });
}

function ensureConverter(mode: ActiveChineseConversion): Promise<void> {
	const existing = converters.get(mode);
	if (existing != null) return Promise.resolve();
	const loading = pending.get(mode);
	if (loading != null) return loading;
	const next = loadConverter(mode).then(converter => {
		converters.set(mode, converter);
		conversionRevision.value++;
	}).catch((error: unknown) => {
		console.error('[novels] failed to load Chinese converter', error);
		pending.delete(mode);
	}).finally(() => {
		if (pending.get(mode) === next) pending.delete(mode);
	});
	pending.set(mode, next);
	return next;
}

export function convertChineseText(text: string, mode: ReaderChineseConversion): string {
	if (mode === 'none' || text === '') return text;
	void conversionRevision.value;
	const converter = converters.get(mode);
	if (converter == null) {
		void ensureConverter(mode);
		return text;
	}
	return converter(text);
}
