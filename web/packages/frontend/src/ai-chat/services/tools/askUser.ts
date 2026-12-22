/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { z } from 'zod/v4';
import { createStore } from '../store.js';
import type { ClientToolDefinition } from '../providers/types.js';
import type { ClientToolContext, ClientToolResult } from './registry.js';

const optionSchema = z
	.object({
		label: z.string().trim().min(1).max(80),
		description: z.string().trim().min(1).max(160).optional(),
	})
	.strict();

const questionSchema = z
	.object({
		question: z.string().trim().min(1).max(300),
		header: z.string().trim().min(1).max(24).optional(),
		options: z.array(optionSchema).min(2).max(6),
		multiple: z.boolean().optional(),
		allowOther: z.boolean().optional(),
	})
	.strict();

const inputSchema = z
	.object({
		questions: z.array(questionSchema).min(1).max(4),
	})
	.strict();

export type AskUserOption = { label: string; description?: string };

export type AskUserQuestion = {
	question: string
	header?: string
	options: AskUserOption[]
	multiple: boolean
	allowOther: boolean
};

export type AskUserAnswer = {
	question: string
	selected: string[]
};

export type AskUserResult = { skipped: true } | { answers: AskUserAnswer[] };

export type PendingAskUser = {
	callId: string
	sessionId: string
	messageId: string
	questions: AskUserQuestion[]
};

export const usePendingAskUser = createStore<{ pending: Record<string, PendingAskUser> }>(() => ({
	pending: {},
}));

export const ASK_USER_TOOLS: ClientToolDefinition[] = [
	{
		name: 'ask_user',
		description:
			'暂停本轮回复，向用户提出 1–4 个简短问题并给出 2–6 个可选选项（支持单选或多选，用户也可自行输入其他答案），等待回答后继续。仅在答案会明显改变接下来的做法时使用：需求有多个合理方向、需要在方案间选择、缺少关键参数或需要用户明确授权。不要用于寒暄、确认显而易见的步骤、已有默认答案或你已经能自行查证的问题；不要连续多轮反复提问。调用前先说明你要确认什么。',
		input_schema: {
			type: 'object',
			properties: {
				questions: {
					type: 'array',
					minItems: 1,
					maxItems: 4,
					description: '要询问用户的问题列表；一次尽量聚焦关键问题。',
					items: {
						type: 'object',
						properties: {
							question: {
								type: 'string',
								description: '要询问用户的问题，简洁明确。',
							},
							header: {
								type: 'string',
								description: '可选短标题，概括问题主题，不超过 24 个字符。',
							},
							options: {
								type: 'array',
								minItems: 2,
								maxItems: 6,
								description: '可选答案列表。',
								items: {
									type: 'object',
									properties: {
										label: { type: 'string', description: '选项名称。' },
										description: { type: 'string', description: '可选补充说明。' },
									},
									required: ['label'],
									additionalProperties: false,
								},
							},
							multiple: {
								type: 'boolean',
								description: '是否允许多选，默认单选。',
							},
							allowOther: {
								type: 'boolean',
								description: '是否允许用户输入其他答案，默认允许。',
							},
						},
						required: ['question', 'options'],
						additionalProperties: false,
					},
				},
			},
			required: ['questions'],
			additionalProperties: false,
		},
	},
];

export const parseAskUserInput = (input: unknown): AskUserQuestion[] | null => {
	const parsed = inputSchema.safeParse(input);
	if (!parsed.success) return null;
	return parsed.data.questions.map((item) => ({
		question: item.question,
		...(item.header ? { header: item.header } : {}),
		options: item.options.map((option) => ({
			label: option.label,
			...(option.description ? { description: option.description } : {}),
		})),
		multiple: item.multiple === true,
		allowOther: item.allowOther !== false,
	}));
};

export const parseAskUserResult = (content: unknown): AskUserResult | null => {
	const text =
		typeof content === 'string'
			? content
			: Array.isArray(content)
				? content
					.filter((part): part is { type: 'text'; text: string } => {
						return (
							!!part &&
							typeof part === 'object' &&
							(part as { type?: unknown }).type === 'text' &&
							typeof (part as { text?: unknown }).text === 'string'
						);
					})
					.map((part) => part.text)
					.join('')
				: '';
	if (!text.trim()) return null;
	let value: unknown;
	try {
		value = JSON.parse(text);
	} catch {
		return null;
	}
	if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
	const record = value as Record<string, unknown>;
	if (record.skipped === true) return { skipped: true };
	if (!Array.isArray(record.answers)) return null;
	const answers: AskUserAnswer[] = [];
	for (const item of record.answers) {
		if (!item || typeof item !== 'object' || Array.isArray(item)) return null;
		const answer = item as { question?: unknown; selected?: unknown };
		if (typeof answer.question !== 'string' || !Array.isArray(answer.selected)) return null;
		answers.push({
			question: answer.question,
			selected: answer.selected.filter(
				(entry): entry is string => typeof entry === 'string' && entry.trim() !== '',
			),
		});
	}
	return { answers };
};

type Resolver = {
	questions: AskUserQuestion[]
	finish: (result: ClientToolResult) => void
};

const resolvers = new Map<string, Resolver>();

const removePending = (callId: string) => {
	usePendingAskUser.setState((state) => {
		if (!Object.hasOwn(state.pending, callId)) return state;
		const pending = { ...state.pending };
		delete pending[callId];
		return { pending };
	});
};

export const executeAskUserTool = (
	name: string,
	input: unknown,
	context: ClientToolContext,
): Promise<ClientToolResult> => {
	if (name !== 'ask_user') {
		return Promise.resolve({ content: '未知工具：ask_user', isError: true });
	}
	const questions = parseAskUserInput(input);
	if (!questions) {
		return Promise.resolve({
			content:
				'ask_user 参数无效：需要 1–4 个问题，每题包含 question 和 2–6 个带 label 的 options，字段不可多余。',
			isError: true,
		});
	}
	if (context.signal?.aborted) {
		return Promise.resolve({ content: '用户没有回答问题。', isError: true });
	}
	const callId = context.toolUseId;
	return new Promise<ClientToolResult>((resolve) => {
		let settled = false;
		const finish = (result: ClientToolResult) => {
			if (settled) return;
			settled = true;
			resolvers.delete(callId);
			context.signal?.removeEventListener('abort', onAbort);
			removePending(callId);
			resolve(result);
		};
		const onAbort = () => finish({ content: '用户没有回答问题。', isError: true });
		resolvers.set(callId, { questions, finish });
		context.signal?.addEventListener('abort', onAbort, { once: true });
		usePendingAskUser.setState((state) => ({
			pending: {
				...state.pending,
				[callId]: {
					callId,
					sessionId: context.sessionId,
					messageId: context.messageId,
					questions,
				},
			},
		}));
	});
};

export const answerAskUser = (callId: string, answers: AskUserAnswer[]): boolean => {
	const resolver = resolvers.get(callId);
	if (!resolver) return false;
	const normalized = resolver.questions.map((question, index) => {
		const selected = answers[index]?.selected ?? [];
		return {
			question: question.question,
			selected: [
				...new Set(
					selected
						.filter((item): item is string => typeof item === 'string')
						.map((item) => item.trim())
						.filter(Boolean),
				),
			],
		};
	});
	if (normalized.some((answer) => answer.selected.length === 0)) return false;
	resolver.finish({
		content: JSON.stringify({ answers: normalized }),
	});
	return true;
};

export const skipAskUser = (callId: string): boolean => {
	const resolver = resolvers.get(callId);
	if (!resolver) return false;
	resolver.finish({ content: JSON.stringify({ skipped: true }) });
	return true;
};
