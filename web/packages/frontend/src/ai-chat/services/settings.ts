/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getStorageName } from './storage.js';
import { createStore } from './store.js';
import type { ChatModel, ThinkingEffort } from './providers/types.js';
import type { AISource } from './providers/deepseek/source.js';
import type { TtsVoice } from './providers/types.js';

/** 上下文窗口默认 400K，可在通用设置中自定义 */
export const DEFAULT_CONTEXT_WINDOW = 400_000;

/** 思考显示：简略默认折叠思考内容并显示用时，详细展开思考过程 */
export type ThinkingDisplay = 'brief' | 'detailed';

/** 网页搜索服务：DeepSeek 内置搜索或常见第三方搜索服务 */
export const WEB_SEARCH_PROVIDERS = ['deepseek', 'tavily', 'brave', 'exa', 'bocha', 'searxng'] as const;
export type WebSearchProvider = (typeof WEB_SEARCH_PROVIDERS)[number];
export const isWebSearchProvider = (value: unknown): value is WebSearchProvider =>
	typeof value === 'string' && (WEB_SEARCH_PROVIDERS as readonly string[]).includes(value);

/** 本机设置，存 localStorage：API Key、模型、AI 源、朗读音色、吉祥物显示、上下文窗口、思考强度、网页搜索、内容安全审核、编辑器 AI、侧边栏收起状态 */
type Settings = {
	apiKey: string | null
	model: ChatModel
	aiSource: AISource
	miuPosition: number | null
	showMiu: boolean
	contextWindow: number
	thinkingDisplay: ThinkingDisplay
	ttsVoice: TtsVoice
	effort: ThinkingEffort
	webSearchEnabled: boolean
	webSearchProvider: WebSearchProvider
	webSearchEndpoint: string
	webSearchApiKey: string | null
	editorAiEnabled: boolean
	editorAiModel: ChatModel
	safetyCheck: boolean
	siderCollapsed: boolean
};

const KEYS = {
	apiKey: 'api-key',
	model: 'model',
	aiSource: 'ai-source',
	miuPosition: 'miu-position',
	showMiu: 'show-miu',
	contextWindow: 'context-window',
	thinkingDisplay: 'thinking-display',
	ttsVoice: 'tts-voice',
	effort: 'effort',
	webSearchEnabled: 'web-search-enabled',
	webSearchProvider: 'web-search-provider',
	webSearchEndpoint: 'web-search-endpoint',
	editorAiEnabled: 'editor-ai-enabled',
	editorAiModel: 'editor-ai-model',
	safetyCheck: 'safety-check',
	siderCollapsed: 'sider-collapsed',
} as const;

const read = (key: string) => {
	const storageName = getStorageName();
	try {
		return localStorage.getItem(`${storageName}:${key}`);
	} catch (error) {
		console.error('[storage] failed to read AI chat setting', key, error);
		return null;
	}
};

const write = (key: string, value: string | null) => {
	const storageName = getStorageName();
	try {
		if (value === null) {
			localStorage.removeItem(`${storageName}:${key}`);
		} else {
			localStorage.setItem(`${storageName}:${key}`, value);
		}
	} catch (error) {
		// 存储不可用时只在内存中生效
		console.error('[storage] failed to write AI chat setting', key, error);
	}
};

const webSearchApiKeyKey = (provider: WebSearchProvider) => `web-search-api-key-${provider}`;

const initialWebSearchProvider = (): WebSearchProvider => {
	const saved = read(KEYS.webSearchProvider);
	return isWebSearchProvider(saved) ? saved : 'deepseek';
};

const readWebSearchApiKey = (provider: WebSearchProvider): string | null =>
	read(webSearchApiKeyKey(provider));

/** 未保存过时使用服务端默认音色 stella（海星） */
const initialTtsVoice = (): TtsVoice => (read(KEYS.ttsVoice) === 'tide' ? 'tide' : 'stella');

/** 未保存过时使用 deepseek-flash，同时支持深度思考与图片输入 */
const initialModel = (): ChatModel =>
	read(KEYS.model) === 'deepseek-v4-pro' ? 'deepseek-v4-pro' : 'deepseek-flash';

/** 未保存过时沿用旧版开关（开→high、关→none），都没有则用服务端默认的 high */
const initialEffort = (): ThinkingEffort => {
	const saved = read(KEYS.effort);
	if (saved === 'none' || saved === 'low' || saved === 'high' || saved === 'max') {
		return saved;
	}
	return 'high';
};

/** 未保存过时使用国内版 */
const initialAISource = (): AISource =>
	read(KEYS.aiSource) === 'intl' ? 'intl' : 'cn';

const initialContextWindow = (): number => {
	const saved = Number(read(KEYS.contextWindow));
	return Number.isFinite(saved) && saved > 0 ? saved : DEFAULT_CONTEXT_WINDOW;
};

const initialThinkingDisplay = (): ThinkingDisplay =>
	read(KEYS.thinkingDisplay) === 'detailed' ? 'detailed' : 'brief';

export const useSettings = createStore<Settings>(() => {
	const position = Number(read(KEYS.miuPosition) ?? NaN);
	const webSearchProvider = initialWebSearchProvider();
	return {
		apiKey: read(KEYS.apiKey),
		model: initialModel(),
		aiSource: initialAISource(),
		miuPosition: position >= 0 && position <= 100 ? position : null,
		showMiu: read(KEYS.showMiu) !== 'false',
		contextWindow: initialContextWindow(),
		thinkingDisplay: initialThinkingDisplay(),
		ttsVoice: initialTtsVoice(),
		effort: initialEffort(),
		webSearchEnabled: read(KEYS.webSearchEnabled) !== 'false',
		webSearchProvider: webSearchProvider,
		webSearchEndpoint: read(KEYS.webSearchEndpoint) ?? '',
		webSearchApiKey: readWebSearchApiKey(webSearchProvider),
		editorAiEnabled: read(KEYS.editorAiEnabled) === 'true',
		editorAiModel: read(KEYS.editorAiModel) === 'deepseek-v4-pro' ? 'deepseek-v4-pro' : 'deepseek-flash',
		safetyCheck: read(KEYS.safetyCheck) === 'true',
		siderCollapsed: read(KEYS.siderCollapsed) === 'true',
	};
});

export const setMiuPosition = (miuPosition: number) => {
	write(KEYS.miuPosition, String(miuPosition));
	useSettings.setState({ miuPosition });
};

export const setShowMiu = (showMiu: boolean) => {
	write(KEYS.showMiu, String(showMiu));
	useSettings.setState({ showMiu });
};

export const setContextWindow = (contextWindow: number) => {
	if (!Number.isFinite(contextWindow) || contextWindow <= 0) {
		return;
	}
	write(KEYS.contextWindow, String(contextWindow));
	useSettings.setState({ contextWindow });
};

export const setTtsVoice = (ttsVoice: TtsVoice) => {
	write(KEYS.ttsVoice, ttsVoice);
	useSettings.setState({ ttsVoice });
};

export const setThinkingDisplay = (thinkingDisplay: ThinkingDisplay) => {
	write(KEYS.thinkingDisplay, thinkingDisplay);
	useSettings.setState({ thinkingDisplay });
};

export const setApiKey = (apiKey: string | null) => {
	write(KEYS.apiKey, apiKey);
	useSettings.setState({ apiKey });
};

export const setModel = (model: ChatModel) => {
	write(KEYS.model, model);
	useSettings.setState({ model });
};

export const setAISource = (aiSource: AISource) => {
	write(KEYS.aiSource, aiSource);
	useSettings.setState({ aiSource });
};

export const setEffort = (effort: ThinkingEffort) => {
	write(KEYS.effort, effort);
	useSettings.setState({ effort });
};

export const setWebSearchEnabled = (webSearchEnabled: boolean) => {
	write(KEYS.webSearchEnabled, String(webSearchEnabled));
	useSettings.setState({ webSearchEnabled });
};

export const setWebSearchProvider = (webSearchProvider: WebSearchProvider) => {
	write(KEYS.webSearchProvider, webSearchProvider);
	useSettings.setState({
		webSearchProvider,
		webSearchApiKey: readWebSearchApiKey(webSearchProvider),
	});
};

export const setWebSearchEndpoint = (webSearchEndpoint: string) => {
	write(KEYS.webSearchEndpoint, webSearchEndpoint === '' ? null : webSearchEndpoint);
	useSettings.setState({ webSearchEndpoint });
};

export const setWebSearchApiKey = (webSearchApiKey: string | null) => {
	write(webSearchApiKeyKey(useSettings.getState().webSearchProvider), webSearchApiKey);
	useSettings.setState({ webSearchApiKey });
};

export const setEditorAiEnabled = (editorAiEnabled: boolean) => {
	write(KEYS.editorAiEnabled, String(editorAiEnabled));
	useSettings.setState({ editorAiEnabled });
};

export const setEditorAiModel = (editorAiModel: ChatModel) => {
	write(KEYS.editorAiModel, editorAiModel);
	useSettings.setState({ editorAiModel });
};

export const setSafetyCheck = (safetyCheck: boolean) => {
	write(KEYS.safetyCheck, String(safetyCheck));
	useSettings.setState({ safetyCheck });
};

export const setSiderCollapsed = (siderCollapsed: boolean) => {
	write(KEYS.siderCollapsed, String(siderCollapsed));
	useSettings.setState({ siderCollapsed });
};
