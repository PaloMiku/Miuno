/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { $i } from '@/i.js';
import { url } from '@@/js/config.js';
import type { ClientToolDefinition } from '../providers/types.js';

/**
 * 内置 MCP 网关工具：只向模型声明发现、描述和调用三个元工具，
 * 通过 /mcp 按需读取接口 schema，避免把全部 MCP 工具的声明注入每次请求。
 */
export const MIUNO_MCP_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_search_endpoints',
		description:
			'搜索内置 MCP 允许的 Miuno API 接口。需要查看或操作 Miuno 站内数据时先调用它查找接口，再用 miuno_describe_endpoint 查看参数，最后用 miuno_call_endpoint 调用。query 为空时列出全部接口；用较小的 limit 节省上下文。',
		input_schema: {
			type: 'object',
			properties: {
				query: {
					type: 'string',
					description: '匹配接口名或说明的关键词；省略时列出全部接口',
				},
				read_only: {
					type: 'boolean',
					description: '为 true 时只返回只读接口',
				},
				limit: {
					type: 'integer',
					minimum: 1,
					maximum: 100,
					description: '返回接口数量，默认 20，最多 100',
				},
			},
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_describe_endpoint',
		description:
			'返回一个 Miuno API 接口的说明、HTTP 方法和参数 schema。调用 miuno_call_endpoint 前先用它确认参数。',
		input_schema: {
			type: 'object',
			properties: {
				endpoint: {
					type: 'string',
					description: '接口名，例如 notes/show',
				},
			},
			required: ['endpoint'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_call_endpoint',
		description:
			'调用允许通过 MCP 访问的 Miuno API 接口，使用当前账号的令牌、权限和限流。先调用 miuno_describe_endpoint 查看参数并只传必需字段；发帖、删除、关注等写操作必须先得到用户明确同意。',
		input_schema: {
			type: 'object',
			properties: {
				endpoint: {
					type: 'string',
					description: '接口名，例如 notes/show',
				},
				arguments: {
					type: 'object',
					description: '符合该接口输入 schema 的参数对象',
					additionalProperties: true,
				},
			},
			required: ['endpoint'],
			additionalProperties: false,
		},
	},
];

type McpTextContent = { type?: string; text?: string };

type McpToolResult = {
	content?: McpTextContent[]
	isError?: boolean
	structuredContent?: unknown
};

type McpRpcResponse = {
	result?: McpToolResult
	error?: { code?: number; message?: string }
};

const toolError = (message: string) => ({ content: message, isError: true });

const isRecord = (value: unknown): value is Record<string, unknown> =>
	value !== null && typeof value === 'object' && !Array.isArray(value);

const mcpResultText = (result: McpToolResult): string => {
	const texts = (result.content ?? [])
		.filter((item) => item?.type === 'text' && typeof item.text === 'string')
		.map((item) => item.text as string);
	if (texts.length > 0) {
		return texts.join('\n');
	}
	if (result.structuredContent !== undefined) {
		return JSON.stringify(result.structuredContent);
	}
	return '';
};

/** 网关不声明直接接口工具，搜索结果的 tool 字段只会诱导模型调用不存在的工具。 */
const stripToolNames = (text: string): string => {
	try {
		const parsed: unknown = JSON.parse(text);
		if (!isRecord(parsed) || !Array.isArray(parsed.endpoints)) {
			return text;
		}
		return JSON.stringify({
			...parsed,
			endpoints: parsed.endpoints.map((entry) => {
				if (!isRecord(entry)) {
					return entry;
				}
				const { tool: _tool, ...rest } = entry;
				return rest;
			}),
		});
	} catch {
		return text;
	}
};

const callMcpTool = async (
	name: string,
	args: Record<string, unknown>,
	signal: AbortSignal,
): Promise<{ content: string; isError?: boolean }> => {
	const token = $i?.token;
	if (!token) {
		return toolError('请先登录 Miuno 账号');
	}
	const response = await window.fetch(new URL('/mcp', url).toString(), {
		method: 'POST',
		headers: {
			'Content-Type': 'application/json',
			Accept: 'application/json, text/event-stream',
			Authorization: `Bearer ${token}`,
		},
		body: JSON.stringify({
			jsonrpc: '2.0',
			id: 1,
			method: 'tools/call',
			params: { name, arguments: args },
		}),
		credentials: 'omit',
		signal,
	});
	const body = await response.text();
	if (!response.ok) {
		const message = response.status === 401
			? '登录状态无效，请重新登录后再试'
			: body || response.statusText;
		return toolError(`Miuno MCP 请求失败（HTTP ${response.status}）：${message}`);
	}
	let rpc: McpRpcResponse;
	try {
		rpc = JSON.parse(body) as McpRpcResponse;
	} catch {
		return toolError('Miuno MCP 返回了无法识别的响应');
	}
	if (rpc.error) {
		return toolError(`Miuno MCP 错误：${rpc.error.message ?? '未知错误'}`);
	}
	if (!rpc.result) {
		return toolError('Miuno MCP 没有返回结果');
	}
	const text = mcpResultText(rpc.result);
	const content = name === 'miuno_search_endpoints' ? stripToolNames(text) : text;
	return rpc.result.isError ? { content: content || 'Miuno MCP 调用失败', isError: true } : { content };
};

export const executeMcpTool = async (
	name: string,
	input: unknown,
	signal: AbortSignal,
): Promise<{ content: string; isError?: boolean }> => {
	if (
		name !== 'miuno_search_endpoints' &&
		name !== 'miuno_describe_endpoint' &&
		name !== 'miuno_call_endpoint'
	) {
		return toolError(`未知工具：${name}`);
	}
	try {
		return await callMcpTool(name, isRecord(input) ? input : {}, signal);
	} catch (error) {
		signal.throwIfAborted();
		return toolError(`Miuno MCP 调用失败：${error instanceof Error ? error.message : String(error)}`);
	}
};
