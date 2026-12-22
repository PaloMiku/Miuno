/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { $i } from '@/i.js';
import { url } from '@@/js/config.js';
import type { ClientToolDefinition } from '../providers/types.js';

/**
 * 常用只读直连工具的白名单。服务端 /mcp 已把这些接口声明为直连工具，
 * 客户端从 tools/list 取回声明后直接提供给模型，省去搜索、描述两次往返。
 * 其余接口继续通过三个网关元工具按需访问，避免把全部声明注入每次请求。
 */
const MIUNO_DIRECT_TOOL_NAMES = new Set([
	'miuno_notes_timeline',
	'miuno_notes_local_timeline',
	'miuno_notes_global_timeline',
	'miuno_notes_hybrid_timeline',
	'miuno_notes_show',
	'miuno_notes_search',
	'miuno_i_notifications',
	'miuno_users_show',
	'miuno_emojis',
	'miuno_hashtags_trend',
	'miuno_announcements',
]);

/**
 * 内置 MCP 网关元工具：服务端声明的直连工具未覆盖的接口，
 * 通过 /mcp 按需搜索、读取 schema 后调用。
 */
export const MIUNO_MCP_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_search_endpoints',
		description:
			'搜索内置 MCP 允许的 Miuno API 接口，结果包含 input_schema，通常可直接用 miuno_call_endpoint 调用；只有说明不清时再用 miuno_describe_endpoint。可传多个空格分隔的关键词。query 为空时列出全部接口；用较小的 limit 节省上下文。',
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
			'调用允许通过 MCP 访问的 Miuno API 接口，使用当前账号的令牌、权限和限流。按搜索结果中的 input_schema 只传必需字段；schema 不清楚时先调用 miuno_describe_endpoint。发帖、删除、关注等写操作必须先得到用户明确同意。',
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

let directToolsPromise: Promise<ClientToolDefinition[]> | null = null;
let loadedDirectTools: ClientToolDefinition[] = [];

const fetchDirectTools = async (): Promise<ClientToolDefinition[]> => {
	const token = $i?.token;
	if (!token) {
		return [];
	}
	const response = await window.fetch(new URL('/mcp', url).toString(), {
		method: 'POST',
		headers: {
			'Content-Type': 'application/json',
			Accept: 'application/json, text/event-stream',
			Authorization: `Bearer ${token}`,
		},
		body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} }),
		credentials: 'omit',
	});
	if (!response.ok) {
		return [];
	}
	const rpc = (await response.json()) as {
		result?: { tools?: unknown }
	};
	const tools = rpc.result?.tools;
	if (!Array.isArray(tools)) {
		return [];
	}
	return tools.flatMap((tool): ClientToolDefinition[] => {
		if (
			!isRecord(tool) ||
			typeof tool.name !== 'string' ||
			!MIUNO_DIRECT_TOOL_NAMES.has(tool.name)
		) {
			return [];
		}
		return [{
			name: tool.name,
			description: typeof tool.description === 'string' ? tool.description : '',
			input_schema: isRecord(tool.inputSchema)
				? tool.inputSchema
				: { type: 'object', properties: {} },
		}];
	});
};

/** 读取并按白名单裁剪 MCP 直连工具声明；失败时回退到仅网关工具，下次请求再重试。 */
export const loadMiunoDirectTools = (): Promise<ClientToolDefinition[]> => {
	if (!directToolsPromise) {
		directToolsPromise = fetchDirectTools()
			.then((tools) => {
				loadedDirectTools = tools;
				return tools;
			})
			.catch(() => {
				directToolsPromise = null;
				return loadedDirectTools;
			});
	}
	return directToolsPromise;
};

/** 已加载的直连工具声明，供同步的上下文估算使用。 */
export const cachedMiunoDirectTools = () => loadedDirectTools;

export const executeMcpTool = async (
	name: string,
	input: unknown,
	signal: AbortSignal,
): Promise<{ content: string; isError?: boolean }> => {
	if (
		name !== 'miuno_search_endpoints' &&
		name !== 'miuno_describe_endpoint' &&
		name !== 'miuno_call_endpoint' &&
		!MIUNO_DIRECT_TOOL_NAMES.has(name)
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
