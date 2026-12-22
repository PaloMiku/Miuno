/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ClientToolDefinition } from '../providers/types.js';
import { useSettings } from '../settings.js';
import type { ClientToolContext, ClientToolResult } from './registry.js';
import type { WebSearchProvider } from '../settings.js';

const TOOL_NAME = 'web_search';
const DEFAULT_MAX_RESULTS = 5;
const MAX_RESULTS_LIMIT = 10;

export const WEB_SEARCH_TOOLS: ClientToolDefinition[] = [
	{
		name: TOOL_NAME,
		description:
			'搜索互联网获取网页信息。用户询问新闻、近期事件、实时数据或你不确定的事实信息时调用；可传入简洁的查询词，返回标题、链接与摘要。',
		input_schema: {
			type: 'object',
			properties: {
				query: {
					type: 'string',
					description: '搜索关键词或问题',
				},
				max_results: {
					type: 'integer',
					minimum: 1,
					maximum: MAX_RESULTS_LIMIT,
					description: `返回网页数量，默认 ${DEFAULT_MAX_RESULTS}，最多 ${MAX_RESULTS_LIMIT}`,
				},
			},
			required: ['query'],
			additionalProperties: false,
		},
	},
];

type ProviderId = Exclude<WebSearchProvider, 'deepseek'>;
type SearchItem = {
	title: string
	url: string
	snippet?: string
	publishedAt?: string
};

const PROVIDER_NAMES: Record<ProviderId, string> = {
	tavily: 'Tavily',
	brave: 'Brave Search',
	exa: 'Exa',
	bocha: '博查',
	searxng: 'SearXNG',
};

const isRecord = (value: unknown): value is Record<string, unknown> =>
	value !== null && typeof value === 'object' && !Array.isArray(value);

const firstString = (record: Record<string, unknown>, keys: string[]) => {
	for (const key of keys) {
		const value = record[key];
		if (typeof value === 'string' && value.trim()) {
			return value.trim();
		}
	}
	return undefined;
};

const searchItem = (item: Record<string, unknown>, options: {
	urlKeys: string[]
	titleKeys?: string[]
	snippetKeys?: string[]
	dateKeys?: string[]
}): SearchItem | null => {
	const url = firstString(item, options.urlKeys);
	if (!url) {
		return null;
	}
	const title = firstString(item, options.titleKeys ?? ['title', 'name']) ?? url;
	const snippet = firstString(item, options.snippetKeys ?? ['snippet', 'content', 'description']);
	const publishedAt = firstString(
		item,
		options.dateKeys ?? ['published_at', 'publishedAt', 'page_age', 'datePublished'],
	);
	return {
		title,
		url,
		...(snippet ? { snippet } : {}),
		...(publishedAt ? { publishedAt } : {}),
	};
};

const collectItems = (value: unknown, options?: Parameters<typeof searchItem>[1]): SearchItem[] => {
	if (!Array.isArray(value)) {
		return [];
	}
	return value.flatMap((entry) => {
		if (!isRecord(entry)) {
			return [];
		}
		const item = searchItem(entry, options ?? { urlKeys: ['url', 'link'] });
		return item ? [item] : [];
	});
};

const readMaxResults = (value: unknown) => {
	if (typeof value !== 'number' || !Number.isFinite(value)) {
		return DEFAULT_MAX_RESULTS;
	}
	return Math.min(MAX_RESULTS_LIMIT, Math.max(1, Math.round(value)));
};

const apiKeyError = (provider: ProviderId): ClientToolResult => ({
	content: `请先在设置中填写 ${PROVIDER_NAMES[provider]} API Key。`,
	isError: true,
});

const buildSearxngUrl = (endpoint: string, query: string): URL | ClientToolResult => {
	if (!endpoint) {
		return { content: '请先在设置中填写 SearXNG 地址。', isError: true };
	}
	let url: URL;
	try {
		url = new URL(endpoint);
	} catch {
		return { content: `SearXNG 地址无效：${endpoint}`, isError: true };
	}
	if (url.protocol !== 'http:' && url.protocol !== 'https:') {
		return { content: `SearXNG 地址仅支持 HTTP/HTTPS：${endpoint}`, isError: true };
	}
	const path = url.pathname.replace(/\/+$/, '');
	if (!path.endsWith('/search')) {
		url.pathname = `${path}/search`;
	}
	url.searchParams.set('q', query);
	url.searchParams.set('format', 'json');
	return url;
};

type ProviderRequest = {
	url: URL
	init: RequestInit
	extract: (payload: unknown) => SearchItem[]
};

const buildProviderRequest = (
	provider: ProviderId,
	query: string,
	maxResults: number,
	apiKey: string | undefined,
	endpoint: string,
): ProviderRequest | ClientToolResult => {
	if (provider === 'searxng') {
		const url = buildSearxngUrl(endpoint, query);
		if (!(url instanceof URL)) {
			return url;
		}
		return {
			url,
			init: {
				method: 'GET',
				headers: { Accept: 'application/json' },
			},
			extract: (payload) => collectItems(isRecord(payload) ? payload.results : undefined, {
				urlKeys: ['url'],
				titleKeys: ['title'],
				snippetKeys: ['content', 'snippet'],
				dateKeys: ['publishedDate', 'published_at'],
			}),
		};
	}

	const key = apiKey?.trim();
	if (!key) {
		return apiKeyError(provider);
	}

	if (provider === 'tavily') {
		return {
			url: new URL('https://api.tavily.com/search'),
			init: {
				method: 'POST',
				headers: {
					'Content-Type': 'application/json',
					Accept: 'application/json',
					Authorization: `Bearer ${key}`,
				},
				body: JSON.stringify({ query, max_results: maxResults }),
			},
			extract: (payload) => collectItems(isRecord(payload) ? payload.results : undefined, {
				urlKeys: ['url'],
				titleKeys: ['title'],
				snippetKeys: ['content', 'snippet'],
				dateKeys: ['published_date', 'publishedDate', 'published_at'],
			}),
		};
	}

	if (provider === 'brave') {
		const url = new URL('https://api.search.brave.com/res/v1/web/search');
		url.searchParams.set('q', query);
		url.searchParams.set('count', String(maxResults));
		return {
			url,
			init: {
				method: 'GET',
				headers: {
					Accept: 'application/json',
					'X-Subscription-Token': key,
				},
			},
			extract: (payload) => {
				const web = isRecord(payload) && isRecord(payload.web) ? payload.web : undefined;
				return collectItems(web?.results, {
					urlKeys: ['url'],
					titleKeys: ['title'],
					snippetKeys: ['description', 'snippet'],
					dateKeys: ['page_age', 'age'],
				});
			},
		};
	}

	if (provider === 'exa') {
		return {
			url: new URL('https://api.exa.ai/search'),
			init: {
				method: 'POST',
				headers: {
					'Content-Type': 'application/json',
					Accept: 'application/json',
					'x-api-key': key,
				},
				body: JSON.stringify({
					query,
					numResults: maxResults,
					contents: { text: { maxCharacters: 600 } },
				}),
			},
			extract: (payload) => collectItems(isRecord(payload) ? payload.results : undefined, {
				urlKeys: ['url'],
				titleKeys: ['title'],
				snippetKeys: ['text', 'summary', 'snippet'],
				dateKeys: ['publishedDate', 'published_date'],
			}),
		};
	}

	return {
		url: new URL('https://api.bochaai.com/v1/web-search'),
		init: {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json',
				Accept: 'application/json',
				Authorization: `Bearer ${key}`,
			},
			body: JSON.stringify({ query, count: maxResults, summary: true }),
		},
		extract: (payload) => {
			const data = isRecord(payload) && isRecord(payload.data) ? payload.data : undefined;
			const webPages = data && isRecord(data.webPages) ? data.webPages : undefined;
			return collectItems(webPages?.value, {
				urlKeys: ['url'],
				titleKeys: ['name', 'title'],
				snippetKeys: ['snippet', 'summary'],
				dateKeys: ['datePublished', 'dateLastCrawled'],
			});
		},
	};
};

/** 按所选第三方搜索服务调用对应接口，返回统一的标题、链接与摘要。 */
export const executeWebSearchTool = async (
	name: string,
	input: unknown,
	context: ClientToolContext,
): Promise<ClientToolResult> => {
	if (name !== TOOL_NAME) {
		return { content: `未知工具：${name}`, isError: true };
	}
	const args = isRecord(input) ? input : {};
	const query = typeof args.query === 'string' ? args.query.trim() : '';
	if (!query) {
		return { content: '搜索关键词不能为空。', isError: true };
	}

	const settings = useSettings.getState();
	const provider = settings.webSearchProvider;
	if (provider === 'deepseek') {
		return { content: 'DeepSeek 搜索由内置搜索工具提供。', isError: true };
	}

	const maxResults = readMaxResults(args.max_results);
	const request = buildProviderRequest(
		provider,
		query,
		maxResults,
		settings.webSearchApiKey ?? undefined,
		settings.webSearchEndpoint.trim(),
	);
	if (!('url' in request)) {
		return request;
	}

	let response: Response;
	try {
		response = await window.fetch(request.url, {
			...request.init,
			credentials: 'omit',
			redirect: 'error',
			signal: context.signal,
		});
	} catch (error) {
		if (context.signal.aborted) {
			throw error;
		}
		return {
			content: `网页搜索请求失败：${error instanceof Error ? error.message : String(error)}`,
			isError: true,
		};
	}

	if (!response.ok) {
		const detail = await response.text().catch(() => '');
		const body = detail.trim().slice(0, 300);
		return {
			content: `网页搜索失败：HTTP ${response.status}${body ? ` ${body}` : ''}`,
			isError: true,
		};
	}

	let payload: unknown;
	try {
		payload = await response.json();
	} catch {
		return { content: '网页搜索返回了无效的 JSON。', isError: true };
	}
	const results = request.extract(payload).slice(0, maxResults);
	const answer = isRecord(payload) ? firstString(payload, ['answer']) : undefined;
	return {
		content: JSON.stringify({
			query,
			results,
			...(answer ? { answer } : {}),
		}),
	};
};
