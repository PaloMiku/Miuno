/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getStorageName } from './storage.js';
import { createStore } from './store.js';
import type { ChatModel, ThinkingEffort } from './api/types.js';
import type { AISource } from './aiSource.js';
import type { TtsVoice } from './api/speech.js';

/** 上下文窗口默认锁定 500K，可在通用设置中调整 */
export const DEFAULT_CONTEXT_WINDOW = 500_000;
export const CONTEXT_WINDOW_OPTIONS = [128_000, 256_000, 500_000, 1_000_000] as const;

/** 思考显示：简略默认折叠思考内容并显示用时，详细展开思考过程 */
export type ThinkingDisplay = 'brief' | 'detailed';

/** 本机设置，存 localStorage：API Key、模型、AI 源、朗读音色、吉祥物显示、上下文窗口、思考强度、智能搜索开关、Miuno 额外能力及子功能、内容安全审核、侧边栏收起状态 */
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
	search: boolean
	miunoCapabilities: boolean
	miunoRead: boolean
	miunoNotifications: boolean
	miunoSettings: boolean
	miunoEmojis: boolean
	miunoPlugins: boolean
	safetyCheck: boolean
	intelligentUi: boolean
	embeddedHtml: boolean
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
	search: 'search',
	miunoCapabilities: 'miuno-capabilities',
	miunoRead: 'miuno-read',
	miunoNotifications: 'miuno-notifications',
	miunoSettings: 'miuno-settings',
	miunoEmojis: 'miuno-emojis',
	miunoPlugins: 'miuno-plugins',
	safetyCheck: 'safety-check',
	intelligentUi: 'intelligent-ui',
	embeddedHtml: 'embedded-html',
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

const initialMiunoRead = () => read(KEYS.miunoRead) === 'true';

const initialContextWindow = (): number => {
	const saved = Number(read(KEYS.contextWindow));
	return (CONTEXT_WINDOW_OPTIONS as readonly number[]).includes(saved)
		? saved
		: DEFAULT_CONTEXT_WINDOW;
};

const initialThinkingDisplay = (): ThinkingDisplay =>
	read(KEYS.thinkingDisplay) === 'detailed' ? 'detailed' : 'brief';

export const useSettings = createStore<Settings>(() => {
	const position = Number(read(KEYS.miuPosition) ?? NaN);
	const miunoRead = initialMiunoRead();
	const miunoCapabilities = read(KEYS.miunoCapabilities);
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
		search: read(KEYS.search) === 'true',
		miunoCapabilities: miunoCapabilities === null ? miunoRead : miunoCapabilities === 'true',
		miunoRead,
		miunoNotifications: read(KEYS.miunoNotifications) === 'true',
		miunoSettings: read(KEYS.miunoSettings) === 'true',
		miunoEmojis: read(KEYS.miunoEmojis) === 'true',
		miunoPlugins: read(KEYS.miunoPlugins) === 'true',
		safetyCheck: read(KEYS.safetyCheck) !== 'false',
		intelligentUi: read(KEYS.intelligentUi) === 'true',
		embeddedHtml: read(KEYS.embeddedHtml) === 'true',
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
	if (!(CONTEXT_WINDOW_OPTIONS as readonly number[]).includes(contextWindow)) {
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

export const setSearch = (search: boolean) => {
	write(KEYS.search, String(search));
	useSettings.setState({ search });
};

export const setMiunoCapabilities = (miunoCapabilities: boolean) => {
	write(KEYS.miunoCapabilities, String(miunoCapabilities));
	useSettings.setState({ miunoCapabilities });
};

export const setMiunoRead = (miunoRead: boolean) => {
	write(KEYS.miunoRead, String(miunoRead));
	useSettings.setState({ miunoRead });
};

export const setMiunoNotifications = (miunoNotifications: boolean) => {
	write(KEYS.miunoNotifications, String(miunoNotifications));
	useSettings.setState({ miunoNotifications });
};

export const setMiunoSettings = (miunoSettings: boolean) => {
	write(KEYS.miunoSettings, String(miunoSettings));
	useSettings.setState({ miunoSettings });
};

export const setMiunoEmojis = (miunoEmojis: boolean) => {
	write(KEYS.miunoEmojis, String(miunoEmojis));
	useSettings.setState({ miunoEmojis });
};

export const setMiunoPlugins = (miunoPlugins: boolean) => {
	write(KEYS.miunoPlugins, String(miunoPlugins));
	useSettings.setState({ miunoPlugins });
};

export const setSafetyCheck = (safetyCheck: boolean) => {
	write(KEYS.safetyCheck, String(safetyCheck));
	useSettings.setState({ safetyCheck });
};

export const setIntelligentUi = (intelligentUi: boolean) => {
	write(KEYS.intelligentUi, String(intelligentUi));
	useSettings.setState({ intelligentUi });
};

export const setEmbeddedHtml = (embeddedHtml: boolean) => {
	write(KEYS.embeddedHtml, String(embeddedHtml));
	useSettings.setState({ embeddedHtml });
};

export const setSiderCollapsed = (siderCollapsed: boolean) => {
	write(KEYS.siderCollapsed, String(siderCollapsed));
	useSettings.setState({ siderCollapsed });
};
