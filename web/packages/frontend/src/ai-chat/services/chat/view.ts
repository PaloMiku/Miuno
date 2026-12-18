/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { translate } from '../../i18n/index.js';
import { isWebUrl } from '../../utils/url.js';
import { parseAskUserInput, parseAskUserResult } from '../tools/askUser.js';
import { parsePluginConfirmOutcome, pluginConfirmAction } from '../tools/pluginConfirm.js';
import type { AskUserAnswer, AskUserQuestion } from '../tools/askUser.js';
import type { PluginConfirmAction, PluginConfirmStatus } from '../tools/pluginConfirm.js';
import type {
	ServerToolKind,
	TextCitation,
	WebFetchToolResultBlock,
	WebSearchResult,
	WebSearchToolResultBlock,
} from '../api/types.js';
import type { AssistantMessage, ThinkingPart } from './types.js';

/**
 * 由回复的内容块推导界面需要的结构：思考与工具步骤的时间线、带引用角标的正文、可引用的来源列表。
 * 只做纯计算，不改动内容块（内容块要原样回传）。
 */

export type Source = {
	url: string
	title: string
	/** 优先使用服务端站点名，没有时使用域名（去掉 www.） */
	siteName: string
	/** 搜索结果为 RFC 3339，阅读链接为爬虫提取的原始日期 */
	publishedAt: string | null
	/** 明文摘要与站点图标；缺少元数据时为 null */
	snippet: string | null
	siteIcon: string | null
	/** 引用角标与搜索结果列表上的编号，从 1 开始 */
	index: number
};

export type ToolStatus = 'wip' | 'done' | 'failed';

export const isDeepSearchKind = (kind: ServerToolKind) =>
	kind === 'deep_search' || kind === 'deep_image_search';

export const isImageSearchKind = (kind: ServerToolKind) =>
	kind === 'image_search' || kind === 'deep_image_search';

export type SearchStep = {
	type: 'search'
	/** 该步骤首次调用的 ID，空查询的图搜也有稳定标识 */
	key: string
	kind: ServerToolKind
	queries: string[]
	results: Source[]
	status: ToolStatus
};

export type PageItem = {
	id: string
	url?: string
	title: string
	status: ToolStatus
};

export type OpenStep = { type: 'open'; pages: PageItem[] };

export type FindStep = {
	type: 'find'
	patterns: { id: string; pattern: string; status: ToolStatus }[]
};

export type ReadLinkStep = { type: 'read_link'; links: PageItem[] };

export type ThinkingStep = { type: 'thinking'; key: string; blocks: ThinkingPart[] };

/** 工具调用前输出的说明文字 */
export type PreambleStep = { type: 'text'; key: string; markdown: string };

export type MiunoToolItem = {
	id: string
	name: string
	detail: string
	status: ToolStatus
};

export type MiunoToolStep = { type: 'miuno'; key: string; items: MiunoToolItem[] };

export type QuestionStatus = 'pending' | 'answered' | 'skipped' | 'failed' | 'expired';

export type QuestionStep = {
	type: 'question'
	key: string
	callId: string
	questions: AskUserQuestion[]
	answers?: AskUserAnswer[]
	status: QuestionStatus
};

export type PluginConfirmStep = {
	type: 'confirm'
	key: string
	callId: string
	action: PluginConfirmAction
	status: PluginConfirmStatus
	pluginName?: string
	message?: string
};

export type Step =
  | SearchStep
  | OpenStep
  | FindStep
  | ReadLinkStep
  | ThinkingStep
  | PreambleStep
  | MiunoToolStep
  | QuestionStep
  | PluginConfirmStep;

export type ReplyView = {
	steps: Step[]
	/** 最后一个思考或工具块之后的正文；markdown 里在引用处插入了 [citation:N] */
	answer: { markdown: string; text: string } | null
	/** 正文引用可指向的全部来源，按编号排列 */
	sources: Source[]
	/** 搜索到的网页（去重），用于底部汇总与搜索结果列表 */
	searchResults: Source[]
};

export const getSiteName = (url: string) => {
	try {
		return new URL(url).hostname.replace(/^www\./, '');
	} catch {
		return '';
	}
};

const getStatus = (
	result: WebSearchToolResultBlock | WebFetchToolResultBlock | undefined,
	streaming: boolean,
): ToolStatus => {
	if (!result) {
		return streaming ? 'wip' : 'failed';
	}
	if (result.type === 'web_search_tool_result') {
		return result.content.some((item) => item.type === 'web_search_tool_result_error')
			? 'failed'
			: 'done';
	}
	return result.content.type === 'web_fetch_result' ? 'done' : 'failed';
};

const mergeStatus = (statuses: ToolStatus[]): ToolStatus =>
	statuses.includes('wip') ? 'wip' : statuses.every((s) => s === 'failed') ? 'failed' : 'done';

/** 来源登记：同一 URL 只编号一次，编号按首次出现的顺序 */
class SourceRegistry {
	readonly list: Source[] = [];
	private byUrl = new Map<string, Source>();

	add(
		url: string,
		title: string | null,
		publishedAt: string | null,
		metadata?: Pick<WebSearchResult, 'snippet' | 'site_icon' | 'site_name'>,
	): Source | null {
		if (!isWebUrl(url)) {
			return null;
		}
		const siteName = metadata?.site_name?.trim() || getSiteName(url);
		const snippet = metadata?.snippet?.trim() || null;
		const siteIcon = metadata?.site_icon?.trim() || null;
		const existing = this.byUrl.get(url);
		if (existing) {
			// 同一网页可能先被打开，或先返回不完整元数据；后续结果补齐，不覆盖已有正文信息。
			if (existing.title === url && title) {
				existing.title = title;
			}
			if (existing.siteName === getSiteName(url)) {
				existing.siteName = siteName;
			}
			existing.publishedAt ||= publishedAt;
			existing.snippet ||= snippet;
			existing.siteIcon ||= siteIcon;
			return existing;
		}
		const source: Source = {
			url,
			title: title || url,
			siteName,
			publishedAt,
			snippet,
			siteIcon,
			index: this.list.length + 1,
		};
		this.list.push(source);
		this.byUrl.set(url, source);
		return source;
	}
}

/**
 * 文本块拼成一份 markdown：服务端在挂过引用的块之后另起新块，引用位置即块尾。
 * 引用之后的空白（含换行）仍留在被引用的块里，所以 [citation:N] 插在块尾空白之前。
 */
const joinTextBlocks = (
	blocks: { text: string; citations?: TextCitation[] }[],
	registry: SourceRegistry,
) => {
	let markdown = '';
	let text = '';
	for (const block of blocks) {
		text += block.text;
		const indexes = new Set<number>();
		for (const citation of block.citations ?? []) {
			const source = registry.add(citation.url, citation.title, null);
			if (source) {
				indexes.add(source.index);
			}
		}
		const body = indexes.size > 0 ? block.text.trimEnd() : block.text;
		markdown += body;
		for (const index of indexes) {
			markdown += `[citation:${index}]`;
		}
		markdown += block.text.slice(body.length);
	}
	return { markdown, text };
};

const miunoToolDetail = (name: string, input: unknown) => {
	const args =
		input !== null && typeof input === 'object' && !Array.isArray(input)
			? (input as Record<string, unknown>)
			: {};
	if (name === 'miuno_get_timeline') {
		return typeof args.timeline === 'string' ? args.timeline : 'home';
	}
	if (name === 'miuno_get_note') {
		return typeof args.noteId === 'string' ? args.noteId : '';
	}
	if (name === 'miuno_get_notifications') {
		return Array.isArray(args.types)
			? args.types.filter((type): type is string => typeof type === 'string').join('、')
			: '';
	}
	if (name === 'miuno_get_emojis') {
		return typeof args.query === 'string' ? args.query : '';
	}
	if (name === 'miuno_get_setting' || name === 'miuno_set_setting') {
		return typeof args.key === 'string' ? args.key : '';
	}
	if (
		name === 'miuno_get_plugin' ||
		name === 'miuno_update_plugin' ||
		name === 'miuno_uninstall_plugin' ||
		name === 'miuno_set_plugin_active' ||
		name === 'miuno_reload_plugin' ||
		name === 'miuno_configure_plugin'
	) {
		return typeof args.plugin === 'string' ? args.plugin : '';
	}
	if (name === 'get_current_datetime') {
		return typeof args.timezone === 'string' ? args.timezone : '';
	}
	return '';
};

export const buildReplyView = (reply: AssistantMessage, streaming: boolean): ReplyView => {
	const results = new Map<string, WebSearchToolResultBlock | WebFetchToolResultBlock>();
	const clientResults = new Map<string, AssistantMessage['blocks'][number]>();
	for (const block of reply.blocks) {
		if (block.type === 'web_search_tool_result' || block.type === 'web_fetch_tool_result') {
			results.set(block.tool_use_id, block);
		} else if (block.type === 'tool_result') {
			clientResults.set(block.tool_use_id, block);
		}
	}

	const registry = new SourceRegistry();
	const searchResults: Source[] = [];
	const steps: Step[] = [];
	const mergedSearch = new Map<ServerToolKind, SearchStep>();
	let mergedThinking: ThinkingStep | null = null;
	let pendingText: { index: number; text: string; citations?: TextCitation[] }[] = [];

	// 来源编号按搜索结果、打开的网页在回复中出现的顺序，与正文引用无关
	for (const block of reply.blocks) {
		if (block.type !== 'server_tool_use') {
			continue;
		}
		const result = results.get(block.id);
		if (result?.type === 'web_search_tool_result') {
			for (const item of result.content) {
				if (item.type === 'web_search_result') {
					const source = registry.add(item.url, item.title, item.page_age, item);
					if (source && !searchResults.includes(source)) {
						searchResults.push(source);
					}
				}
			}
		} else if (
			result?.type === 'web_fetch_tool_result' &&
      result.content.type === 'web_fetch_result' &&
      block.kind === 'deep_search'
		) {
			registry.add(result.content.url, result.content.content.title, result.content.published_at);
		}
	}

	const flushPreamble = () => {
		if (pendingText.length === 0) {
			return;
		}
		const { markdown } = joinTextBlocks(pendingText, registry);
		if (markdown.trim()) {
			steps.push({ type: 'text', key: `text-${pendingText[0].index}`, markdown });
		}
		pendingText = [];
	};

	reply.blocks.forEach((block, index) => {
		// 模板统一由 describeReply 展示，不能混入模型正文或工具步骤前的说明文字。
		if (block.type === 'text' && block.isTemplate) {
			return;
		}
		if (block.type !== 'thinking') {
			mergedThinking = null;
		}
		if (block.type === 'text') {
			pendingText.push({ index, text: block.text, citations: block.citations });
			return;
		}
		if (block.type === 'thinking') {
			// 相邻思考块沿用同一个圆点和 Markdown；原始块与签名不变。
			if (mergedThinking) {
				mergedThinking.blocks.push(block);
			} else if (block.thinking) {
				flushPreamble();
				mergedThinking = { type: 'thinking', key: `thinking-${index}`, blocks: [block] };
				steps.push(mergedThinking);
			}
			return;
		}
		if (block.type === 'tool_result') {
			return;
		}
		if (block.type === 'tool_use') {
			flushPreamble();
			const result = clientResults.get(block.id);
			const confirmAction = pluginConfirmAction(block.name);
			if (confirmAction) {
				const isResult = result?.type === 'tool_result';
				let status: PluginConfirmStatus;
				let pluginName: string | undefined;
				let message: string | undefined;
				if (!isResult) {
					status = streaming ? 'pending' : 'expired';
				} else {
					const outcome = parsePluginConfirmOutcome(result.content, result.is_error === true);
					status = outcome.status;
					pluginName = outcome.pluginName;
					message = outcome.message;
				}
				steps.push({
					type: 'confirm',
					key: `confirm-${block.id}`,
					callId: block.id,
					action: confirmAction,
					status,
					...(pluginName ? { pluginName } : {}),
					...(message ? { message } : {}),
				});
				return;
			}
			if (block.name === 'ask_user') {
				const questions = parseAskUserInput(block.input) ?? [];
				let status: QuestionStatus;
				let answers: AskUserAnswer[] | undefined;
				if (questions.length === 0) {
					status = 'failed';
				} else if (!result || result.type !== 'tool_result') {
					status = streaming ? 'pending' : 'expired';
				} else if (result.is_error) {
					status = 'failed';
				} else {
					const parsed = parseAskUserResult(result.content);
					if (!parsed) {
						status = 'failed';
					} else if ('skipped' in parsed) {
						status = 'skipped';
					} else {
						status = 'answered';
						answers = parsed.answers;
					}
				}
				steps.push({
					type: 'question',
					key: `question-${block.id}`,
					callId: block.id,
					questions,
					answers,
					status,
				});
				return;
			}
			const last = steps.at(-1);
			const isResult = result?.type === 'tool_result';
			const item: MiunoToolItem = {
				id: block.id,
				name: block.name,
				detail: miunoToolDetail(block.name, block.input),
				status: !isResult ? (streaming ? 'wip' : 'failed') : result.is_error ? 'failed' : 'done',
			};
			if (last?.type === 'miuno') {
				last.items.push(item);
			} else {
				steps.push({ type: 'miuno', key: `miuno-${block.id}`, items: [item] });
			}
			return;
		}
		if (block.type !== 'server_tool_use') {
			return;
		}
		const result = results.get(block.id);
		// 只有签名、没有明文 URL 的网页仍用于请求，但没有可展示的链接。
		if (
			block.input.action === 'read_link' &&
      !block.input.url &&
      !(
      	result?.type === 'web_fetch_tool_result' &&
        result.content.type === 'web_fetch_result' &&
        result.content.url
      )
		) {
			return;
		}
		flushPreamble();
		const { kind, input } = block;
		const status = getStatus(result, streaming);
		const last = steps.at(-1);

		if (input.action === 'search') {
			const { queries } = input;
			const found =
				result?.type === 'web_search_tool_result'
					? result.content.flatMap((item) =>
						item.type === 'web_search_result'
							? (registry.add(item.url, item.title, item.page_age, item) ?? [])
							: [],
					)
					: [];
			// 普通搜索按种类聚合到首次出现的位置；边想边搜只合并相邻、同种类的调用。
			const target = isDeepSearchKind(kind)
				? last?.type === 'search' && last.kind === kind
					? last
					: null
				: mergedSearch.get(kind);
			if (target) {
				target.queries.push(...queries);
				target.results.push(...found.filter((source) => !target.results.includes(source)));
				target.status = mergeStatus([target.status, status]);
			} else {
				const step: SearchStep = {
					type: 'search',
					key: block.id,
					kind,
					queries: [...queries],
					results: found,
					status,
				};
				steps.push(step);
				if (!isDeepSearchKind(kind)) {
					mergedSearch.set(kind, step);
				}
			}
			return;
		}

		const fetched = result?.type === 'web_fetch_tool_result' ? result.content : null;
		const url = input.url || (fetched?.type === 'web_fetch_result' ? fetched.url : '');
		const page: PageItem = {
			id: block.id,
			url: isWebUrl(url) ? url : undefined,
			title: (fetched?.type === 'web_fetch_result' ? fetched.content.title : null) || input.url,
			status,
		};
		if (input.action === 'read_link') {
			// 阅读链接仅展示进行态；成功、失败或中止后隐藏，原始结果仍保留用于后续请求。
			if (status !== 'wip') {
				return;
			}
			if (last?.type === 'read_link') {
				last.links.push(page);
			} else {
				steps.push({ type: 'read_link', links: [page] });
			}
		} else if (input.action === 'open_page') {
			if (last?.type === 'open') {
				last.pages.push(page);
			} else {
				steps.push({ type: 'open', pages: [page] });
			}
		} else {
			const item = { id: block.id, pattern: input.pattern, status };
			if (last?.type === 'find') {
				last.patterns.push(item);
			} else {
				steps.push({ type: 'find', patterns: [item] });
			}
		}
	});

	const answer = pendingText.length > 0 ? joinTextBlocks(pendingText, registry) : null;
	return {
		steps,
		answer: answer && answer.text ? answer : null,
		sources: registry.list,
		searchResults,
	};
};

/** 思考总用时（秒）：各思考块用时之和，至少 1 秒；有块缺少用时时返回 null。 */
export const getTotalThinkingSeconds = (steps: Step[], now: number) => {
	let total = 0;
	for (const step of steps) {
		if (step.type === 'thinking') {
			for (const block of step.blocks) {
				if (block.elapsedSeconds !== undefined) {
					total += block.elapsedSeconds * 1000;
					continue;
				}
				if (block.startedAt === undefined) {
					return null;
				}
				total += (block.endedAt ?? now) - block.startedAt;
			}
		}
	}
	return Math.max(1, Math.round(total / 1000));
};

/** 折叠区标题 */
export const getAreaTitle = (
	view: ReplyView,
	streaming: boolean,
	now: number,
	hasResponse = view.answer !== null,
) => {
	if (hasResponse) {
		const count = getTotalThinkingSeconds(view.steps, now);
		if (count === null) {
			return translate('thinkingSwitch');
		}
		return translate(count === 1 ? 'messageThinkDuration' : 'messageThinkDurationPlural', { count });
	}
	if (!streaming) {
		return translate('messageThinkStopped');
	}
	const last = view.steps.at(-1);
	if (last?.type === 'search' && last.status === 'wip') {
		return translate(isImageSearchKind(last.kind) ? 'imageSearching' : 'deepSearchSearching');
	}
	if (
		(last?.type === 'open' && last.pages.some((page) => page.status === 'wip')) ||
    (last?.type === 'find' && last.patterns.some((item) => item.status === 'wip'))
	) {
		return translate('groupTitleToolOpen');
	}
	if (last?.type === 'read_link' && last.links.some((link) => link.status === 'wip')) {
		return translate('readingLink');
	}
	if (last?.type === 'miuno' && last.items.some((item) => item.status === 'wip')) {
		return translate('miunoToolReading');
	}
	if (last?.type === 'confirm' && last.status === 'pending') {
		return translate('pluginConfirmWaitingTitle');
	}
	return translate('messageThinking');
};
