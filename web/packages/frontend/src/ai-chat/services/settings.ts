/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getStorageName } from './storage.js';
import { createLazyStore } from './store.js';
import {
	isModelForProvider,
	isProviderId,
} from './providers/catalog.js';
import type { ChatModel, ProviderId, ThinkingEffort, TtsVoice } from './providers/types.js';
import type { AISource } from './providers/deepseek/source.js';
import { DEFAULT_MAGPIE_BASE_URL, normalizeMagpieBaseUrl } from './providers/magpie/models.js';

/** 上下文窗口默认 400K，可在通用设置中自定义 */
export const DEFAULT_CONTEXT_WINDOW = 400_000;

/** 思考显示：简略默认折叠思考内容并显示用时，详细展开思考过程 */
export type ThinkingDisplay = 'brief' | 'detailed';

export type RecentModel = { provider: ProviderId; model: ChatModel };

const MAX_RECENT_MODELS = 6;

/** 网页搜索服务：DeepSeek 内置搜索或常见第三方搜索服务 */
export const WEB_SEARCH_PROVIDERS = ['deepseek', 'tavily', 'brave', 'exa', 'bocha', 'searxng'] as const;
export type WebSearchProvider = (typeof WEB_SEARCH_PROVIDERS)[number];
export const isWebSearchProvider = (value: unknown): value is WebSearchProvider =>
	typeof value === 'string' && (WEB_SEARCH_PROVIDERS as readonly string[]).includes(value);

/** 本机设置，存 localStorage：AI 提供商、API Key、模型、AI 源、朗读音色、吉祥物显示、上下文窗口、思考强度、网页搜索、内容安全审核、编辑器 AI、帖文列表助手 */
type Settings = {
	aiProvider: ProviderId
	apiKey: string | null
	/** 未选择模型时为 null，首次使用需用户自行选择 */
	model: ChatModel | null
	openrouterApiKey: string | null
	openrouterModel: ChatModel | null
	openrouterProvider: string | null
	openrouterChinaBillingRegion: boolean
	magpieBaseUrl: string
	magpieApiKey: string | null
	magpieModel: ChatModel | null
	aiSource: AISource
	miuPosition: number | null
	showMiu: boolean
	contextWindow: number
	thinkingDisplay: ThinkingDisplay
	ttsVoice: TtsVoice
	voiceInputEnabled: boolean
	effort: ThinkingEffort
	recentModels: RecentModel[]
	webSearchEnabled: boolean
	webSearchProvider: WebSearchProvider
	webSearchEndpoint: string
	webSearchApiKey: string | null
	editorAiEnabled: boolean
	editorAiModel: ChatModel | null
	openrouterEditorAiModel: ChatModel | null
	magpieEditorAiModel: ChatModel | null
	noteAssistantEnabled: boolean
	noteAssistantModel: ChatModel | null
	openrouterNoteAssistantModel: ChatModel | null
	magpieNoteAssistantModel: ChatModel | null
	safetyCheck: boolean
};

const KEYS = {
	aiProvider: 'ai-provider',
	apiKey: 'api-key',
	model: 'model',
	openrouterApiKey: 'openrouter-api-key',
	openrouterModel: 'openrouter-model',
	openrouterProvider: 'openrouter-provider',
	openrouterChinaBillingRegion: 'openrouter-china-billing-region',
	magpieBaseUrl: 'magpie-base-url',
	magpieApiKey: 'magpie-api-key',
	magpieModel: 'magpie-model',
	magpieEditorAiModel: 'magpie-editor-ai-model',
	magpieNoteAssistantModel: 'magpie-note-assistant-model',
	aiSource: 'ai-source',
	miuPosition: 'miu-position',
	showMiu: 'show-miu',
	contextWindow: 'context-window',
	thinkingDisplay: 'thinking-display',
	ttsVoice: 'tts-voice',
	voiceInputEnabled: 'voice-input-enabled',
	effort: 'effort',
	recentModels: 'recent-models',
	webSearchEnabled: 'web-search-enabled',
	webSearchProvider: 'web-search-provider',
	webSearchEndpoint: 'web-search-endpoint',
	editorAiEnabled: 'editor-ai-enabled',
	editorAiModel: 'editor-ai-model',
	openrouterEditorAiModel: 'openrouter-editor-ai-model',
	noteAssistantEnabled: 'note-assistant-enabled',
	noteAssistantModel: 'note-assistant-model',
	openrouterNoteAssistantModel: 'openrouter-note-assistant-model',
	safetyCheck: 'safety-check',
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

const initialProvider = (): ProviderId => {
	const saved = read(KEYS.aiProvider);
	return isProviderId(saved) ? saved : 'deepseek';
};

/** 未保存过时使用服务端默认音色 stella（海星） */
const initialTtsVoice = (): TtsVoice => (read(KEYS.ttsVoice) === 'tide' ? 'tide' : 'stella');

/** 未保存过时不指定默认模型，由用户自行选择 */
const initialModel = (): ChatModel | null => {
	const saved = read(KEYS.model) ?? '';
	return isModelForProvider('deepseek', saved) ? saved : null;
};

/** OpenRouter 支持自定义模型 ID，保存过的非空值优先保留；未保存过时不指定默认模型 */
const initialOpenRouterModel = (): ChatModel | null => {
	const saved = read(KEYS.openrouterModel)?.trim();
	return saved || null;
};

/** Magpie 模型 ID 来自本地网关，原样保存用户选择的非空值 */
const initialMagpieModel = (): ChatModel | null => {
	const saved = read(KEYS.magpieModel)?.trim();
	return saved || null;
};

const initialMagpieBaseUrl = (): string =>
	normalizeMagpieBaseUrl(read(KEYS.magpieBaseUrl) ?? DEFAULT_MAGPIE_BASE_URL);

/** OpenRouter 上游供应商路由；空值表示自动路由 */
const initialOpenRouterProvider = (): string | null =>
	read(KEYS.openrouterProvider)?.trim() || null;

/** 未保存过时沿用旧版开关（开→high、关→none），都没有则用服务端默认的 high */
const initialEffort = (): ThinkingEffort => {
	const saved = read(KEYS.effort);
	if (saved === 'none' || saved === 'low' || saved === 'high' || saved === 'max') {
		return saved;
	}
	return 'high';
};

/** 读取最近使用的模型列表，忽略格式无效的记录 */
const initialRecentModels = (): RecentModel[] => {
	const saved = read(KEYS.recentModels);
	if (!saved) {
		return [];
	}
	try {
		const parsed: unknown = JSON.parse(saved);
		if (!Array.isArray(parsed)) {
			return [];
		}
		const seen = new Set<string>();
		const result: RecentModel[] = [];
		for (const item of parsed) {
			if (typeof item !== 'object' || item === null) {
				continue;
			}
			const { provider, model } = item as { provider?: unknown; model?: unknown };
			if (!isProviderId(provider) || typeof model !== 'string' || !model.trim()) {
				continue;
			}
			const key = `${provider}:${model}`;
			if (seen.has(key)) {
				continue;
			}
			seen.add(key);
			result.push({ provider, model });
			if (result.length >= MAX_RECENT_MODELS) {
				break;
			}
		}
		return result;
	} catch {
		return [];
	}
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

export const useSettings = createLazyStore<Settings>(() => {
	const position = Number(read(KEYS.miuPosition) ?? NaN);
	const webSearchProvider = initialWebSearchProvider();
	const savedDeepseekEditorAiModel = read(KEYS.editorAiModel)?.trim() || '';
	const savedOpenrouterEditor =
		read(KEYS.openrouterEditorAiModel)?.trim() || null;
	const savedDeepseekNoteAssistantModel = read(KEYS.noteAssistantModel)?.trim() || '';
	const savedOpenrouterNoteAssistant =
		read(KEYS.openrouterNoteAssistantModel)?.trim() || null;
	const savedMagpieEditor = read(KEYS.magpieEditorAiModel)?.trim() || null;
	const savedMagpieNoteAssistant = read(KEYS.magpieNoteAssistantModel)?.trim() || null;
	return {
		aiProvider: initialProvider(),
		apiKey: read(KEYS.apiKey),
		model: initialModel(),
		openrouterApiKey: read(KEYS.openrouterApiKey),
		openrouterModel: initialOpenRouterModel(),
		openrouterProvider: initialOpenRouterProvider(),
		openrouterChinaBillingRegion: read(KEYS.openrouterChinaBillingRegion) === 'true',
		magpieBaseUrl: initialMagpieBaseUrl(),
		magpieApiKey: read(KEYS.magpieApiKey),
		magpieModel: initialMagpieModel(),
		magpieEditorAiModel: savedMagpieEditor,
		magpieNoteAssistantModel: savedMagpieNoteAssistant,
		aiSource: initialAISource(),
		miuPosition: position >= 0 && position <= 100 ? position : null,
		showMiu: read(KEYS.showMiu) !== 'false',
		contextWindow: initialContextWindow(),
		thinkingDisplay: initialThinkingDisplay(),
		ttsVoice: initialTtsVoice(),
		voiceInputEnabled: read(KEYS.voiceInputEnabled) !== 'false',
		effort: initialEffort(),
		recentModels: initialRecentModels(),
		webSearchEnabled: read(KEYS.webSearchEnabled) !== 'false',
		webSearchProvider: webSearchProvider,
		webSearchEndpoint: read(KEYS.webSearchEndpoint) ?? '',
		webSearchApiKey: readWebSearchApiKey(webSearchProvider),
		editorAiEnabled: read(KEYS.editorAiEnabled) === 'true',
		editorAiModel: isModelForProvider('deepseek', savedDeepseekEditorAiModel)
			? savedDeepseekEditorAiModel
			: null,
		openrouterEditorAiModel: savedOpenrouterEditor,
		noteAssistantEnabled: read(KEYS.noteAssistantEnabled) === 'true',
		noteAssistantModel: isModelForProvider('deepseek', savedDeepseekNoteAssistantModel)
			? savedDeepseekNoteAssistantModel
			: null,
		openrouterNoteAssistantModel: savedOpenrouterNoteAssistant,
		safetyCheck: read(KEYS.safetyCheck) === 'true',
	};
});

export const getActiveApiKey = (state: Settings = useSettings.getState()): string | null => {
	switch (state.aiProvider) {
		case 'openrouter':
			return state.openrouterApiKey;
		case 'magpie':
			return state.magpieApiKey;
		default:
			return state.apiKey;
	}
};

export const getActiveModel = (state: Settings = useSettings.getState()): ChatModel | null => {
	switch (state.aiProvider) {
		case 'openrouter':
			return state.openrouterModel;
		case 'magpie':
			return state.magpieModel;
		default:
			return state.model;
	}
};

export const getActiveEditorAiModel = (state: Settings = useSettings.getState()): ChatModel | null => {
	switch (state.aiProvider) {
		case 'openrouter':
			return state.openrouterEditorAiModel;
		case 'magpie':
			return state.magpieEditorAiModel;
		default:
			return state.editorAiModel;
	}
};

export const getActiveNoteAssistantModel = (state: Settings = useSettings.getState()): ChatModel | null => {
	switch (state.aiProvider) {
		case 'openrouter':
			return state.openrouterNoteAssistantModel;
		case 'magpie':
			return state.magpieNoteAssistantModel;
		default:
			return state.noteAssistantModel;
	}
};

export const setAIProvider = (aiProvider: ProviderId) => {
	write(KEYS.aiProvider, aiProvider);
	useSettings.setState({ aiProvider });
};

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

export const setVoiceInputEnabled = (voiceInputEnabled: boolean) => {
	write(KEYS.voiceInputEnabled, String(voiceInputEnabled));
	useSettings.setState({ voiceInputEnabled });
};

export const setThinkingDisplay = (thinkingDisplay: ThinkingDisplay) => {
	write(KEYS.thinkingDisplay, thinkingDisplay);
	useSettings.setState({ thinkingDisplay });
};

export const setApiKey = (apiKey: string | null) => {
	switch (useSettings.getState().aiProvider) {
		case 'openrouter':
			write(KEYS.openrouterApiKey, apiKey);
			useSettings.setState({ openrouterApiKey: apiKey });
			return;
		case 'magpie':
			write(KEYS.magpieApiKey, apiKey);
			useSettings.setState({ magpieApiKey: apiKey });
			return;
		default:
			write(KEYS.apiKey, apiKey);
			useSettings.setState({ apiKey });
	}
};

export const setModel = (model: ChatModel) => {
	switch (useSettings.getState().aiProvider) {
		case 'openrouter':
			write(KEYS.openrouterModel, model);
			write(KEYS.openrouterProvider, null);
			useSettings.setState({ openrouterModel: model, openrouterProvider: null });
			return;
		case 'magpie':
			write(KEYS.magpieModel, model);
			useSettings.setState({ magpieModel: model });
			return;
		default:
			write(KEYS.model, model);
			useSettings.setState({ model });
	}
};

export const setMagpieBaseUrl = (magpieBaseUrl: string) => {
	const value = normalizeMagpieBaseUrl(magpieBaseUrl);
	write(KEYS.magpieBaseUrl, value);
	useSettings.setState({ magpieBaseUrl: value });
};

export const setMagpieApiKey = (magpieApiKey: string | null) => {
	write(KEYS.magpieApiKey, magpieApiKey);
	useSettings.setState({ magpieApiKey });
};

export const setMagpieModel = (magpieModel: ChatModel) => {
	write(KEYS.magpieModel, magpieModel);
	useSettings.setState({ magpieModel });
};

export const setOpenRouterProvider = (openrouterProvider: string | null) => {
	const value = openrouterProvider?.trim() || null;
	write(KEYS.openrouterProvider, value);
	useSettings.setState({ openrouterProvider: value });
};

export const setOpenRouterChinaBillingRegion = (openrouterChinaBillingRegion: boolean) => {
	write(KEYS.openrouterChinaBillingRegion, String(openrouterChinaBillingRegion));
	useSettings.setState({ openrouterChinaBillingRegion });
};

export const setAISource = (aiSource: AISource) => {
	write(KEYS.aiSource, aiSource);
	useSettings.setState({ aiSource });
};

export const setEffort = (effort: ThinkingEffort) => {
	write(KEYS.effort, effort);
	useSettings.setState({ effort });
};

export const recordRecentModel = (provider: ProviderId, model: ChatModel) => {
	const current = useSettings.getState().recentModels;
	const next = [
		{ provider, model },
		...current.filter((item) => !(item.provider === provider && item.model === model)),
	].slice(0, MAX_RECENT_MODELS);
	write(KEYS.recentModels, JSON.stringify(next));
	useSettings.setState({ recentModels: next });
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
	switch (useSettings.getState().aiProvider) {
		case 'openrouter':
			write(KEYS.openrouterEditorAiModel, editorAiModel);
			useSettings.setState({ openrouterEditorAiModel: editorAiModel });
			return;
		case 'magpie':
			write(KEYS.magpieEditorAiModel, editorAiModel);
			useSettings.setState({ magpieEditorAiModel: editorAiModel });
			return;
		default:
			write(KEYS.editorAiModel, editorAiModel);
			useSettings.setState({ editorAiModel });
	}
};

export const setNoteAssistantEnabled = (noteAssistantEnabled: boolean) => {
	write(KEYS.noteAssistantEnabled, String(noteAssistantEnabled));
	useSettings.setState({ noteAssistantEnabled });
};

export const setNoteAssistantModel = (noteAssistantModel: ChatModel) => {
	switch (useSettings.getState().aiProvider) {
		case 'openrouter':
			write(KEYS.openrouterNoteAssistantModel, noteAssistantModel);
			useSettings.setState({ openrouterNoteAssistantModel: noteAssistantModel });
			return;
		case 'magpie':
			write(KEYS.magpieNoteAssistantModel, noteAssistantModel);
			useSettings.setState({ magpieNoteAssistantModel: noteAssistantModel });
			return;
		default:
			write(KEYS.noteAssistantModel, noteAssistantModel);
			useSettings.setState({ noteAssistantModel });
	}
};

export const setSafetyCheck = (safetyCheck: boolean) => {
	write(KEYS.safetyCheck, String(safetyCheck));
	useSettings.setState({ safetyCheck });
};
