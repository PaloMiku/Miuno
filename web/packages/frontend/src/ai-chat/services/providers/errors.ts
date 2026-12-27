/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { translate } from '../../i18n/index.js';
import type { TranslationMessage } from '../../i18n/index.js';

export type ApiErrorKind =
  /** 非 2xx 响应 */
  | 'http'
  /** 流中返回的错误帧（如等待生成超时），随后连接关闭 */
  | 'stream'
  /** 请求没有到达服务端（断网、跨域被拦截等） */
  | 'network'
  /** 流在 message_stop 之前结束 */
  | 'interrupted'
  /** 响应不符合协议（如非 SSE 响应） */
  | 'protocol';

export class ApiError extends Error {
	readonly localMessage?: TranslationMessage;

	constructor(
		readonly kind: ApiErrorKind,
		message: string | TranslationMessage,
		readonly status?: number,
	) {
		super(typeof message === 'string' ? message : translate(message.key, message.params));
		this.name = 'ApiError';
		this.localMessage = typeof message === 'string' ? undefined : message;
	}
}

/**
 * 接口失败的统一分类。各调用方按自己的场景给同一种情况配不同文案，
 * 例如余额不足在回答、上传、朗读里措辞不同，所以这里只归类，不生成文案。
 */
export type ApiErrorCondition =
  | 'unauthorized'
  | 'insufficientBalance'
  | 'tooLarge'
  | 'rateLimited'
  | 'serverBusy'
  | 'network'
  | 'other';

/** 按 HTTP 状态码归类；没有状态码（请求没到达服务端）时按网络问题处理 */
export const classifyStatus = (status: number | undefined): ApiErrorCondition => {
	if (status === 401) {
		return 'unauthorized';
	}
	if (status === 402) {
		return 'insufficientBalance';
	}
	if (status === 413) {
		return 'tooLarge';
	}
	if (status === 429) {
		return 'rateLimited';
	}
	if ((status ?? 0) >= 500) {
		return 'serverBusy';
	}
	return 'other';
};

export const classifyApiError = (error: unknown): ApiErrorCondition => {
	if (!(error instanceof ApiError)) {
		return 'other';
	}
	if (error.status === undefined) {
		return error.kind === 'network' ? 'network' : 'other';
	}
	return classifyStatus(error.status);
};

/** 重试可能成功的情况：网络、限流、服务端繁忙；参数或鉴权类错误重试无用 */
export const isRetryableApiError = (error: unknown): boolean => {
	if (!(error instanceof ApiError)) {
		return false;
	}
	const condition = classifyApiError(error);
	return (
		condition === 'network' ||
    condition === 'rateLimited' ||
    condition === 'serverBusy'
	);
};
