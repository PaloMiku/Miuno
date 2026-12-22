/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { deepseekProvider } from './deepseek/index.js';
import type { Credential } from '../credential.js';
import type {
	Balance,
	CreateMessageRequest,
	MessageStreamEvent,
	OcrDocument,
	OcrPurpose,
	TtsVoice,
} from './types.js';

export type ProviderId = 'deepseek';

export type ProviderServerToolSettings = {
	webSearchEnabled: boolean
	webSearchProvider: string
};

export type ProviderSpeech = {
	/** 合成输出的 PCM 采样率 */
	sampleRate: number
	transcribe(credential: Credential, audio: Blob, signal?: AbortSignal): Promise<string>
	synthesize(
		credential: Credential,
		text: string,
		voice: TtsVoice,
		signal: AbortSignal,
	): Promise<ReadableStream<Uint8Array>>
};

export type ProviderOcr = {
	recognizeDocument(
		credential: Credential,
		file: File,
		signal: AbortSignal,
		purpose?: OcrPurpose,
	): Promise<OcrDocument>
};

/**
 * 助手模型提供商的统一边界。界面与会话层只依赖这里的能力，
 * 具体协议的请求、解析、语音、OCR、余额等细节由各提供商实现。
 */
export type AIProvider = {
	readonly id: ProviderId
	verifyApiKey(apiKey: string, signal?: AbortSignal): Promise<void>
	streamMessage(
		credential: Credential,
		body: CreateMessageRequest,
		signal: AbortSignal,
	): AsyncGenerator<MessageStreamEvent>
	fetchBalance?(token: string): Promise<Balance>
	readonly speech?: ProviderSpeech
	readonly ocr?: ProviderOcr
	/** 由提供商声明本轮可用的服务端工具（如 DeepSeek 的联网搜索与链接阅读）。 */
	buildServerTools(settings: ProviderServerToolSettings): CreateMessageRequest['tools']
};

/** 当前启用的提供商；目前固定为 DeepSeek，后续可按设置切换。 */
export const getProvider = (): AIProvider => deepseekProvider;
