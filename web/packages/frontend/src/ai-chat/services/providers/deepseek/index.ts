/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { streamMessage, verifyApiKey } from './client.js';
import { fetchBalance } from './balance.js';
import { recognizeDocument } from './ocr.js';
import { synthesize, transcribe, TTS_SAMPLE_RATE } from './speech.js';
import type { AIProvider } from '../index.js';

const buildServerTools: AIProvider['buildServerTools'] = (settings) => {
	const tools: ReturnType<AIProvider['buildServerTools']> = [
		{ type: 'deepseek_read_url', name: 'deepseek_read_url' },
	];
	if (settings.webSearchEnabled && settings.webSearchProvider === 'deepseek') {
		tools.push({ type: 'deepseek_web_search', name: 'deepseek_web_search' });
	}
	return tools;
};

export const deepseekProvider: AIProvider = {
	id: 'deepseek',
	verifyApiKey,
	streamMessage,
	fetchBalance,
	speech: {
		sampleRate: TTS_SAMPLE_RATE,
		transcribe,
		synthesize,
	},
	ocr: {
		recognizeDocument,
	},
	buildServerTools,
};
