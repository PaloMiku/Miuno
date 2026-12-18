/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createStore } from '../store.js';
import type { ClientToolContext } from './registry.js';

export type PluginConfirmAction =
  | 'install'
  | 'update'
  | 'uninstall'
  | 'active'
  | 'reload'
  | 'configure';

const PLUGIN_CONFIRM_TOOL_ACTIONS: Record<string, PluginConfirmAction> = {
	miuno_install_plugin: 'install',
	miuno_update_plugin: 'update',
	miuno_uninstall_plugin: 'uninstall',
	miuno_set_plugin_active: 'active',
	miuno_reload_plugin: 'reload',
	miuno_configure_plugin: 'configure',
};

export const pluginConfirmAction = (toolName: string): PluginConfirmAction | null =>
	Object.hasOwn(PLUGIN_CONFIRM_TOOL_ACTIONS, toolName)
		? (PLUGIN_CONFIRM_TOOL_ACTIONS[toolName] ?? null)
		: null;

export type PluginConfirmRequest = {
	callId: string
	sessionId: string
	messageId: string
	action: PluginConfirmAction
	pluginName: string
	details: string[]
};

export const usePendingPluginConfirm = createStore<{
	pending: Record<string, PluginConfirmRequest>
}>(() => ({ pending: {} }));

type Resolver = (approved: boolean) => void;

const resolvers = new Map<string, Resolver>();

const removePending = (callId: string) => {
	usePendingPluginConfirm.setState((state) => {
		if (!Object.hasOwn(state.pending, callId)) return state;
		const pending = { ...state.pending };
		delete pending[callId];
		return { pending };
	});
};

export const confirmPluginActionInChat = (
	context: ClientToolContext,
	request: Omit<PluginConfirmRequest, 'callId' | 'sessionId' | 'messageId'>,
): Promise<boolean> => {
	if (context.signal?.aborted) {
		return Promise.resolve(false);
	}
	const callId = context.toolUseId;
	return new Promise<boolean>((resolve) => {
		let settled = false;
		const finish = (approved: boolean) => {
			if (settled) return;
			settled = true;
			resolvers.delete(callId);
			context.signal?.removeEventListener('abort', onAbort);
			removePending(callId);
			resolve(approved);
		};
		const onAbort = () => finish(false);
		resolvers.set(callId, finish);
		context.signal?.addEventListener('abort', onAbort, { once: true });
		usePendingPluginConfirm.setState((state) => ({
			pending: {
				...state.pending,
				[callId]: {
					...request,
					callId,
					sessionId: context.sessionId,
					messageId: context.messageId,
				},
			},
		}));
	});
};

export const answerPluginConfirm = (callId: string, approved: boolean): boolean => {
	const resolve = resolvers.get(callId);
	if (!resolve) return false;
	resolve(approved);
	return true;
};

export type PluginConfirmStatus = 'pending' | 'confirmed' | 'cancelled' | 'failed' | 'expired';

export type PluginConfirmOutcome = {
	status: Exclude<PluginConfirmStatus, 'pending' | 'expired'>
	pluginName?: string
	message?: string
};

const isRecord = (value: unknown): value is Record<string, unknown> =>
	value !== null && typeof value === 'object' && !Array.isArray(value);

const contentText = (content: unknown): string => {
	if (typeof content === 'string') return content;
	if (!Array.isArray(content)) return '';
	return content
		.filter(
			(part): part is { type: 'text'; text: string } =>
				isRecord(part) && part.type === 'text' && typeof part.text === 'string',
		)
		.map((part) => part.text)
		.join('');
};

export const parsePluginConfirmOutcome = (
	content: unknown,
	isError: boolean,
): PluginConfirmOutcome => {
	const text = contentText(content);
	let value: unknown = null;
	try {
		value = JSON.parse(text);
	} catch {
		value = null;
	}
	const record = isRecord(value) ? value : {};
	const pluginName =
		typeof record.pluginName === 'string'
			? record.pluginName
			: isRecord(record.plugin) && typeof record.plugin.name === 'string'
				? record.plugin.name
				: typeof record.name === 'string'
					? record.name
					: undefined;
	const message =
		typeof record.message === 'string'
			? record.message
			: typeof record.error === 'string'
				? record.error
				: isError && text.trim() && !isRecord(value)
					? text.trim()
					: undefined;
	if (record.cancelled === true) {
		return {
			status: 'cancelled',
			...(pluginName ? { pluginName } : {}),
			...(message ? { message } : {}),
		};
	}
	return {
		status: isError ? 'failed' : 'confirmed',
		...(pluginName ? { pluginName } : {}),
		...(message ? { message } : {}),
	};
};
