/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { $i } from '@/i.js';
import { mainRouter } from '@/router.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { createStore } from '../store.js';
import { createId } from '../../utils/id.js';
import { ApiError, isRetryableApiError } from '../providers/errors.js';
import { getProvider } from '../providers/index.js';
import { getActiveModel, useSettings } from '../settings.js';
import { getCredential } from '../credential.js';
import { loadMiunoDirectTools } from '../tools/mcp.js';
import { refreshBalance } from '../balance.js';
import { translate } from '../../i18n/index.js';
import { showToast } from '../../components/base/toastState.js';
import {
	createClientToolGroups,
	executeClientTool,
	selectClientTools,
} from '../tools/registry.js';
import { appendBranch, getVisibleMessages, normalizeSession, selectVersion } from './branches.js';
import {
	applyContextSummary,
	buildSystemPrompt,
	clearCompressionPrompted,
	requestTools,
} from './context.js';
import { compressQuestion, compressSystemPrompt, summarizeConversation } from './compress.js';
import * as db from './db.js';
import {
	clearAllDrafts,
	clearDraft,
	clearSentDraft,
	getDraft,
	prepareDraftMessage,
} from './drafts.js';
import { createLatestReminder } from './latestReminder.js';
import {
	applyEvent,
	canContinueReply,
	getContextRounds,
	limitSessionToolResults,
	limitToolResultContent,
	settleReply,
	toRequestMessages,
	toToolAssistantParam,
	toToolResultParam,
} from './reply.js';
import {
	toSessionSummary,
  
} from './types.js';
import type { AssistantMessage, Message, Session, SessionSummary, UserMessage } from './types.js';
import type {
	ChatModel,
	CreateMessageRequest,
	MessageParam,
	MessageStreamEvent,
} from '../providers/types.js';
import type { AIProvider } from '../providers/index.js';
import type { ClientToolResultPart, ClientToolUsePart } from './types.js';

/** 保留最近打开的详情；当前会话、生成中及尚未成功保存的会话不淘汰。 */
const SESSION_CACHE_LIMIT = 5;
/** 内容安全审核开关：high 开启基础风控，low 使用 API 默认检查 */
const safetyCheck = (enabled: boolean): CreateMessageRequest['safety_check'] => ({
	level: enabled ? 'high' : 'low',
});

/** 单次回复内允许的客户端工具往返轮数 */
const MAX_TOOL_ROUNDS = 24;

/** 普通客户端工具单次执行上限；ask_user 需要等待用户操作，不设超时。 */
const MAX_TOOL_TIMEOUT_MS = 30_000;

/** 首个流事件到达前的重试间隔。 */
const STREAM_RETRY_DELAY_MS = 600;

/** 允许自动补标题的请求；手动重命名后取消本轮标题写入，包含主动清空标题的情况。 */
const titleRequests = new Set<AbortController>();

type ChatState = {
	ready: boolean
	initError: boolean
	/** 历史导入或全部删除期间锁定交互，提交成功前仍展示原有记录。 */
	importingHistory: boolean
	/** 仅列表元数据，按 updatedAt 降序；流式消息更新不会改变此数组。 */
	sessions: SessionSummary[]
	sessionCache: Record<string, Session>
	sessionLoadErrors: Record<string, boolean>
	sessionSaveErrors: Record<string, boolean>
	/** null 表示新对话（欢迎页） */
	activeId: string | null
	/** 正在生成回复的会话 */
	streaming: Record<string, AbortController>
	/** 正在压缩上下文的会话 */
	compressing: Record<string, boolean>
};

export const useChatStore = createStore<ChatState>(() => ({
	ready: false,
	initError: false,
	importingHistory: false,
	sessions: [],
	sessionCache: {},
	sessionLoadErrors: {},
	sessionSaveErrors: {},
	activeId: null,
	streaming: {},
	compressing: {},
}));

const { getState: get, setState: set } = useChatStore;

const sortSessions = (sessions: SessionSummary[]) =>
	[...sessions].sort((a, b) => {
		const pinDiff = Number(b.pinned === true) - Number(a.pinned === true);
		return pinDiff !== 0 ? pinDiff : b.updatedAt - a.updatedAt;
	});

const getSession = (id: string) => {
	const cache = get().sessionCache;
	return Object.hasOwn(cache, id) ? cache[id] : undefined;
};

const getStreamController = (id: string) => {
	const streams = get().streaming;
	return Object.hasOwn(streams, id) ? streams[id] : undefined;
};

const isCompressing = (id: string | null): boolean =>
	id !== null && get().compressing[id] === true;

const sameSummary = (a: SessionSummary, b: SessionSummary) =>
	a.title === b.title &&
	a.createdAt === b.createdAt &&
	a.updatedAt === b.updatedAt &&
	(a.pinned === true) === (b.pinned === true);

const sessionAccess = new Map<string, number>();
const unsavedSessions = new Set<string>();
/** 保存失败时保留原件，重试成功后才释放。 */
const pendingFiles = new Map<string, db.StoredFile[]>();
const deletingSessions = new Set<string>();
const deletionTasks = new Set<Promise<boolean>>();
const streamFlushes = new Map<string, () => void>();
let accessSequence = 0;
let historyEpoch = 0;
let initTask: Promise<void> | undefined;
const sessionLoads = new Map<string, { promise: Promise<void> }>();

const touchSession = (id: string) => sessionAccess.set(id, ++accessSequence);

const trimSessionCache = () => {
	const state = get();
	const ids = Object.keys(state.sessionCache);
	if (ids.length <= SESSION_CACHE_LIMIT) {
		return;
	}
	const removable = ids
		.filter(
			(id) =>
				id !== state.activeId &&
        !Object.hasOwn(state.streaming, id) &&
        !unsavedSessions.has(id) &&
        !deletingSessions.has(id),
		)
		.sort((a, b) => (sessionAccess.get(a) ?? 0) - (sessionAccess.get(b) ?? 0));
	const evicted = new Set(removable.slice(0, ids.length - SESSION_CACHE_LIMIT));
	for (const id of evicted) {
		sessionAccess.delete(id);
	}
	if (evicted.size > 0) {
		set({
			sessionCache: Object.fromEntries(
				Object.entries(state.sessionCache).filter(([id]) => !evicted.has(id)),
			),
		});
	}
};

const updateSession = (id: string, update: (session: Session) => Session) =>
	set((state) => {
		const previous = Object.hasOwn(state.sessionCache, id) ? state.sessionCache[id] : undefined;
		if (!previous) {
			return state;
		}
		const session = update(previous);
		if (session === previous) {
			return state;
		}
		return {
			sessionCache: { ...state.sessionCache, [id]: session },
			sessions: sameSummary(previous, session)
				? state.sessions
				: sortSessions(
					state.sessions.map((summary) =>
						summary.id === id ? toSessionSummary(session) : summary,
					),
				),
		};
	});

const updateReply = (sessionId: string, reply: AssistantMessage) =>
	updateSession(sessionId, (session) => ({
		...session,
		messages: session.messages.map((message) =>
			message.id === reply.id
				? { ...reply, parentId: message.parentId, selectedChildId: message.selectedChildId }
				: message,
		),
	}));

const persist = (sessionId: string) => {
	const session = getSession(sessionId);
	// 临时聊天不落盘：刷新即消失，也不进入历史记录。
	if (session && !session.temporary) {
		unsavedSessions.add(sessionId);
		if (deletingSessions.has(sessionId)) {
			return;
		}
		const epoch = historyEpoch;
		const files = pendingFiles.get(sessionId);
		void db
			.saveSession(session, files)
			.then(() => {
				if (epoch !== historyEpoch || !getSession(sessionId)) {
					return;
				}
				if (pendingFiles.get(sessionId) === files) {
					pendingFiles.delete(sessionId);
				}
				if (getSession(sessionId) === session) {
					unsavedSessions.delete(sessionId);
					set((state) => ({
						sessionSaveErrors: Object.fromEntries(
							Object.entries(state.sessionSaveErrors).filter(([id]) => id !== sessionId),
						),
					}));
					trimSessionCache();
				}
			})
			.catch((error: unknown) => {
				db.reportStorageError('save session')(error);
				if (epoch === historyEpoch && getSession(sessionId)) {
					set((state) => ({
						sessionSaveErrors: { ...state.sessionSaveErrors, [sessionId]: true },
					}));
				}
			});
	}
};

export const retrySaveSessions = () => {
	if (!get().importingHistory) {
		unsavedSessions.forEach(persist);
	}
};

/** 离开前先合并尚未绘制的增量；隐藏期间浏览器可能暂停动画帧。 */
export const bindChatPersistence = () => {
	const save = () => {
		if (get().importingHistory) {
			return;
		}
		for (const [id, flush] of streamFlushes) {
			flush();
			persist(id);
		}
		for (const id of unsavedSessions) {
			if (!streamFlushes.has(id)) {
				persist(id);
			}
		}
	};
	const onVisibilityChange = () => {
		if (window.document.visibilityState === 'hidden') {
			save();
		}
	};
	window.document.addEventListener('visibilitychange', onVisibilityChange);
	window.addEventListener('pagehide', save);
	return () => {
		window.document.removeEventListener('visibilitychange', onVisibilityChange);
		window.removeEventListener('pagehide', save);
	};
};

const requireModel = (): string | null => {
	const model = getActiveModel();
	if (!model) {
		showToast({ key: 'chatNoModel', type: 'error' });
		return null;
	}
	return model;
};

/** 按当前设置创建回复：模型、推理强度、网页搜索与内容安全审核都取自设置。 */
const createReply = (): AssistantMessage => {
	const state = useSettings.getState();
	const { effort, webSearchEnabled, safetyCheck: safetyCheckEnabled } = state;
	return {
		id: createId(),
		role: 'assistant',
		createdAt: Date.now(),
		model: getActiveModel(state),
		thinking: effort !== 'none',
		effort,
		search: webSearchEnabled,
		safetyCheck: safetyCheckEnabled,
		prefix: true,
		status: 'pending',
		blocks: [],
	};
};

/** 仍在生成中的回复（页面关闭或导出时未结束）按「已停止」处理 */
const settleInterrupted = (session: Session): Session => {
	if (
		!session.messages.some(
			(m) => m.role === 'assistant' && (m.status === 'pending' || m.status === 'streaming'),
		)
	) {
		return session;
	}
	return {
		...session,
		messages: session.messages.map((m) =>
			m.role === 'assistant' && (m.status === 'pending' || m.status === 'streaming')
				? settleReply(m, 'stopped', session.updatedAt)
				: m,
		),
	};
};

export const initChat = (): Promise<void> => {
	if (get().ready) {
		return Promise.resolve();
	}
	if (initTask) {
		return initTask;
	}
	const epoch = historyEpoch;
	set({ initError: false });
	initTask = (async () => {
		try {
			const summaries = await db.loadSessionSummaries();
			if (epoch === historyEpoch) {
				set({ ready: true, sessions: sortSessions(summaries) });
			}
		} catch (error) {
			if (epoch === historyEpoch) {
				set({ initError: true });
				db.reportStorageError('read local sessions')(error);
			}
		} finally {
			if (epoch === historyEpoch) {
				initTask = undefined;
			}
		}
	})();
	return initTask;
};

/** 同一会话合并并发读取；切换只改变 activeId，旧请求不会把界面切回去。 */
const ensureSessionLoaded = (id: string): Promise<void> => {
	if (getSession(id)) {
		return Promise.resolve();
	}
	const pending = sessionLoads.get(id);
	if (pending) {
		return pending.promise;
	}
	const epoch = historyEpoch;
	set((state) => ({ sessionLoadErrors: { ...state.sessionLoadErrors, [id]: false } }));
	const load = { promise: Promise.resolve() };
	sessionLoads.set(id, load);
	load.promise = (async () => {
		try {
			const stored = await db.loadSession(id);
			if (epoch !== historyEpoch || sessionLoads.get(id) !== load) {
				return;
			}
			const summary = get().sessions.find((session) => session.id === id);
			if (!summary) {
				return;
			}
			if (!stored) {
				throw new Error(`Session ${id} is missing from local storage`);
			}
			const settled = settleInterrupted(limitSessionToolResults(normalizeSession(stored)));
			// 读取期间可能已在列表重命名，保留最新元数据，不能让旧读取覆盖它。
			const session = sameSummary(settled, summary) ? settled : { ...settled, ...summary };
			touchSession(id);
			set((state) => ({ sessionCache: { ...state.sessionCache, [id]: session } }));
			if (session !== stored) {
				persist(id);
			}
			trimSessionCache();
		} catch (error) {
			if (epoch === historyEpoch && sessionLoads.get(id) === load) {
				set((state) => ({ sessionLoadErrors: { ...state.sessionLoadErrors, [id]: true } }));
				db.reportStorageError('read session')(error);
			}
		} finally {
			if (sessionLoads.get(id) === load) {
				sessionLoads.delete(id);
			}
		}
	})();
	return load.promise;
};

/** 等所有回复的收尾（落盘）完成 */
const waitForIdle = (sessionId?: string) =>
	new Promise<void>((resolve) => {
		const isIdle = (state: ChatState) =>
			sessionId === undefined
				? Object.keys(state.streaming).length === 0
				: !Object.hasOwn(state.streaming, sessionId);
		if (isIdle(get())) {
			resolve();
			return;
		}
		const unsubscribe = useChatStore.subscribe((state) => {
			if (isIdle(state)) {
				unsubscribe();
				resolve();
			}
		});
	});

/**
 * 替换历史对话：先写入暂存，成功后原子替换旧记录；写入为空即删除全部会话与附件。
 * 期间停止生成并禁止修改会话；失败时清除暂存，保留原有记录。
 */
export const replaceHistory = async (write: () => Promise<void>): Promise<number> => {
	if (get().importingHistory) {
		throw new Error('History replacement is already in progress');
	}
	set({ importingHistory: true });
	try {
		for (const controller of Object.values(get().streaming)) {
			controller.abort();
		}
		// 已开始的单条删除先同步到内存，避免本次替换失败后列表残留已被删除的记录。
		await Promise.all(deletionTasks);
		historyEpoch += 1;
		initTask = undefined;
		sessionLoads.clear();
		await waitForIdle();
		await db.clearStaging();
		let summaries: SessionSummary[];
		try {
			await write();
			summaries = await db.commitStaging();
		} catch (error) {
			await db.clearStaging().catch(db.reportStorageError('clear unfinished history replacement'));
			throw error;
		}
		sessionAccess.clear();
		unsavedSessions.clear();
		pendingFiles.clear();
		clearAllDrafts();
		set({
			ready: true,
			initError: false,
			sessions: sortSessions(summaries),
			sessionCache: {},
			sessionLoadErrors: {},
			sessionSaveErrors: {},
			activeId: null,
		});
		return summaries.length;
	} finally {
		set({ importingHistory: false });
		retrySaveSessions();
		const { activeId, ready } = get();
		// 替换失败时恢复被取消的详情读取，原有记录继续可用。
		if (activeId !== null) {
			void ensureSessionLoaded(activeId);
		} else if (!ready) {
			void initChat();
		}
	}
};

/** 当前正在进行的临时聊天；离开它时整段丢弃，和 ChatGPT 的临时聊天一致。 */
const findTemporaryId = () => {
	const { sessionCache } = get();
	return Object.keys(sessionCache).find((id) => sessionCache[id]?.temporary);
};

const discardTemporary = () => {
	const id = findTemporaryId();
	if (id === undefined) {
		return;
	}
	getStreamController(id)?.abort();
	sessionAccess.delete(id);
	unsavedSessions.delete(id);
	pendingFiles.delete(id);
	clearDraft(id);
	set((state) => ({
		sessionCache: Object.fromEntries(
			Object.entries(state.sessionCache).filter(([key]) => key !== id),
		),
		sessionLoadErrors: Object.fromEntries(
			Object.entries(state.sessionLoadErrors).filter(([key]) => key !== id),
		),
		sessionSaveErrors: Object.fromEntries(
			Object.entries(state.sessionSaveErrors).filter(([key]) => key !== id),
		),
		activeId: state.activeId === id ? null : state.activeId,
	}));
};

export const newChat = () => {
	if (!get().importingHistory) {
		discardTemporary();
		set({ activeId: null });
		trimSessionCache();
	}
};

/** 开启一段不写入历史记录的临时聊天；再次点击会换一段全新的。 */
export const newTemporaryChat = () => {
	if (get().importingHistory) {
		return;
	}
	discardTemporary();
	const now = Date.now();
	const session: Session = {
		id: createId(),
		title: '',
		createdAt: now,
		updatedAt: now,
		messages: [],
		rootMessageId: null,
		temporary: true,
	};
	touchSession(session.id);
	set((state) => ({
		sessionCache: { ...state.sessionCache, [session.id]: session },
		activeId: session.id,
	}));
};

export const selectSession = (id: string) => {
	if (!get().importingHistory && get().sessions.some((session) => session.id === id)) {
		discardTemporary();
		touchSession(id);
		set({ activeId: id });
		void ensureSessionLoaded(id);
		trimSessionCache();
	}
};

export const renameSession = (id: string, title: string) => {
	if (get().importingHistory || deletingSessions.has(id)) {
		return;
	}
	const controller = getStreamController(id);
	if (controller) {
		titleRequests.delete(controller);
	}
	if (getSession(id)) {
		updateSession(id, (session) => ({ ...session, title }));
		persist(id);
	} else {
		set((state) => ({
			sessions: state.sessions.map((session) =>
				session.id === id ? { ...session, title } : session,
			),
		}));
		void db.renameSession(id, title).catch(db.reportStorageError('rename session'));
	}
};

export const setSessionPinned = (id: string, pinned: boolean) => {
	if (get().importingHistory || deletingSessions.has(id)) {
		return;
	}
	if (getSession(id)) {
		updateSession(id, (session) => ({ ...session, pinned }));
		persist(id);
	} else {
		set((state) => ({
			sessions: sortSessions(state.sessions.map((session) =>
				session.id === id ? { ...session, pinned } : session,
			)),
		}));
		void db.setSessionPinned(id, pinned).catch(db.reportStorageError('pin session'));
	}
};

/**
 * 删除会话；本地原件仅在没有其他会话引用时清理。远端文件不删：导入、编辑、重新生成都会复用同一个附件，
 * 同一服务端文件可能被多个会话引用，不维护引用计数。
 */
export const removeSession = (id: string): Promise<boolean> => {
	const task = removeSessionData(id).finally(() => deletionTasks.delete(task));
	deletionTasks.add(task);
	return task;
};

const removeSessionData = async (id: string): Promise<boolean> => {
	if (get().importingHistory || deletingSessions.has(id)) {
		return false;
	}
	const epoch = historyEpoch;
	deletingSessions.add(id);
	try {
		getStreamController(id)?.abort();
		// 等本会话的流收尾，避免删除之后又被收尾保存写回来。
		await waitForIdle(id);
		if (epoch !== historyEpoch) {
			return false;
		}
		await db.deleteSession(id);
		if (epoch !== historyEpoch) {
			return true;
		}
		sessionLoads.delete(id);
		sessionAccess.delete(id);
		unsavedSessions.delete(id);
		pendingFiles.delete(id);
		clearDraft(id);
		set((state) => ({
			sessions: state.sessions.filter((session) => session.id !== id),
			sessionCache: Object.fromEntries(
				Object.entries(state.sessionCache).filter(([key]) => key !== id),
			),
			sessionLoadErrors: Object.fromEntries(
				Object.entries(state.sessionLoadErrors).filter(([key]) => key !== id),
			),
			sessionSaveErrors: Object.fromEntries(
				Object.entries(state.sessionSaveErrors).filter(([key]) => key !== id),
			),
			activeId: state.activeId === id ? null : state.activeId,
		}));
		return true;
	} catch (error) {
		db.reportStorageError('delete session')(error);
		return false;
	} finally {
		deletingSessions.delete(id);
		// 删除失败时保留会话，并保存停止生成后的最新状态。
		if (getSession(id)) {
			if (get().importingHistory) {
				unsavedSessions.add(id);
			} else {
				persist(id);
			}
		}
	}
};

export const stopReply = (sessionId: string) => getStreamController(sessionId)?.abort();

/**
 * 提交指定会话的最新草稿；null 表示新建会话。
 * 同步接收成功才清空草稿，附件原件由会话接管；保存失败仍通过保存入口重试。
 */
export const sendMessage = (targetSessionId: string | null) => {
	if (get().importingHistory || !get().ready) {
		return false;
	}
	const prepared = prepareDraftMessage(getDraft(targetSessionId));
	if (!prepared) {
		return false;
	}
	if (!requireModel()) {
		return false;
	}
	const { text, files } = prepared;
	const now = Date.now();
	let sessionId = targetSessionId;
	if (
		sessionId !== null &&
    (deletingSessions.has(sessionId) ||
      getStreamController(sessionId) ||
      isCompressing(sessionId) ||
      !getSession(sessionId))
	) {
		return false;
	}
	if (sessionId === null) {
		const session: Session = {
			id: createId(),
			title: '',
			createdAt: now,
			updatedAt: now,
			messages: [],
			rootMessageId: null,
		};
		sessionId = session.id;
		touchSession(session.id);
		set((state) => ({
			sessions: [toSessionSummary(session), ...state.sessions],
			sessionCache: { ...state.sessionCache, [session.id]: session },
			activeId: session.id,
		}));
	}
	const current = getSession(sessionId);
	if (!current) {
		return false;
	}
	const history = getVisibleMessages(current);
	const question: UserMessage = {
		id: createId(),
		role: 'user',
		content: text,
		files: files.map(({ blob, ...file }) => file),
		createdAt: now,
	};
	const reply = createReply();
	updateSession(sessionId, (session) => ({
		...appendBranch(session, history.at(-1)?.id ?? null, [question, reply]),
		updatedAt: now,
	}));
	// OCR 文档没有原件需要留存，文本附件的原件仅存于本地
	const originals = files.flatMap((file) => (file.blob ? [{ id: file.id, blob: file.blob }] : []));
	if (originals.length > 0) {
		pendingFiles.set(sessionId, [...(pendingFiles.get(sessionId) ?? []), ...originals]);
	}
	persist(sessionId);
	clearSentDraft(targetSessionId);
	void streamReply(sessionId, reply, { history, question });
	return true;
};

/** 直接以给定文本追加提问并开始回复，不改动输入框草稿；供交互界面 @ToAssistant 跟进使用。 */
export const sendFollowUp = (sessionId: string, text: string): boolean => {
	if (get().importingHistory || !get().ready) {
		return false;
	}
	const content = text.trim();
	if (!content) {
		return false;
	}
	if (!requireModel()) {
		return false;
	}
	if (
		deletingSessions.has(sessionId) ||
		getStreamController(sessionId) ||
		isCompressing(sessionId)
	) {
		return false;
	}
	const current = getSession(sessionId);
	if (!current) {
		return false;
	}
	const now = Date.now();
	const history = getVisibleMessages(current);
	const question: UserMessage = {
		id: createId(),
		role: 'user',
		content,
		files: [],
		createdAt: now,
	};
	const reply = createReply();
	updateSession(sessionId, (session) => ({
		...appendBranch(session, history.at(-1)?.id ?? null, [question, reply]),
		updatedAt: now,
	}));
	persist(sessionId);
	void streamReply(sessionId, reply, { history, question });
	return true;
};

/** 重新生成当前路径上的回答：在原问题下新增版本，不覆盖旧回答和后续对话。 */
export const regenerateReply = (sessionId: string, messageId?: string) => {
	if (get().importingHistory || deletingSessions.has(sessionId)) {
		return;
	}
	const session = getSession(sessionId);
	if (!session || getStreamController(sessionId) || isCompressing(sessionId)) {
		return;
	}
	if (!requireModel()) {
		return;
	}
	const path = getVisibleMessages(session);
	const index =
		messageId === undefined ? path.length - 1 : path.findIndex((m) => m.id === messageId);
	const question = path[index - 1];
	if (question?.role !== 'user' || path[index]?.role !== 'assistant') {
		return;
	}
	const history = path.slice(0, index - 1);
	const reply = createReply();
	updateSession(sessionId, (s) => ({
		...appendBranch(s, question.id, [reply]),
		updatedAt: Date.now(),
	}));
	persist(sessionId);
	void streamReply(sessionId, reply, { history, question });
};

/** 编辑提问后新增同父版本，保留原文件；旧问题的所有回答与后续对话仍可切回。 */
export const editMessage = (sessionId: string, messageId: string, content: string): boolean => {
	if (get().importingHistory || deletingSessions.has(sessionId)) {
		return false;
	}
	const session = getSession(sessionId);
	if (!session || getStreamController(sessionId) || isCompressing(sessionId)) {
		return false;
	}
	const path = getVisibleMessages(session);
	const index = path.findIndex((message) => message.id === messageId);
	const previous = path[index];
	const text = content.trim();
	if (previous?.role !== 'user' || (!text && previous.files.length === 0)) {
		return false;
	}
	if (!requireModel()) {
		return false;
	}
	const question: UserMessage = {
		id: createId(),
		role: 'user',
		content: text,
		files: previous.files,
		createdAt: Date.now(),
	};
	const reply = createReply();
	updateSession(sessionId, (s) => ({
		...appendBranch(s, path[index - 1]?.id ?? null, [question, reply]),
		updatedAt: Date.now(),
	}));
	persist(sessionId);
	void streamReply(sessionId, reply, { history: path.slice(0, index), question });
	return true;
};

export const selectMessageVersion = (sessionId: string, messageId: string) => {
	if (get().importingHistory || deletingSessions.has(sessionId)) {
		return;
	}
	if (getStreamController(sessionId) || isCompressing(sessionId)) {
		return;
	}
	updateSession(sessionId, (session) => selectVersion(session, messageId));
	persist(sessionId);
};

/** 继续最后一条未完成的回答：保留原消息与开关，仅将新流的内容追加到原块之后。 */
export const continueReply = (sessionId: string, messageId: string) => {
	if (get().importingHistory || deletingSessions.has(sessionId)) {
		return;
	}
	const session = getSession(sessionId);
	if (!session || getStreamController(sessionId) || isCompressing(sessionId)) {
		return;
	}
	const path = getVisibleMessages(session);
	const question = path.at(-2);
	const previous = path.at(-1);
	if (
		question?.role !== 'user' ||
    previous?.role !== 'assistant' ||
    previous.id !== messageId ||
    !canContinueReply(previous)
	) {
		return;
	}
	const { effort, webSearchEnabled, safetyCheck: safetyCheckEnabled } = useSettings.getState();
	const model = previous.model ?? getActiveModel();
	if (!model) {
		showToast({ key: 'chatNoModel', type: 'error' });
		return;
	}
	const reply: AssistantMessage = {
		...previous,
		// 未记录请求配置的回复，续写时使用当前设置的模型。
		model,
		thinking: previous.thinking ?? effort !== 'none',
		effort: previous.effort ?? effort,
		search: previous.search ?? webSearchEnabled,
		safetyCheck: previous.safetyCheck ?? safetyCheckEnabled,
		status: 'pending',
		stopReason: undefined,
		stopDetails: undefined,
		error: undefined,
	};
	updateReply(sessionId, reply);
	updateSession(sessionId, (s) => ({ ...s, updatedAt: Date.now() }));
	persist(sessionId);
	void streamReply(sessionId, reply, { history: path.slice(0, -2), question, prefix: previous });
};

type Request = { history: Message[]; question: UserMessage; prefix?: AssistantMessage };

/** 回复完成时用户是否正在当前窗口查看该会话；离开 AI Chat、切到其他会话或标签页隐藏都算不在查看。 */
const isViewingSession = (sessionId: string) =>
	window.document.visibilityState === 'visible' &&
	window.document.hasFocus() &&
	mainRouter.getCurrentFullPath().startsWith('/ai-chat') &&
	get().activeId === sessionId;

/** 后台回复正常完成时给自己发一条 Misskey 应用通知；不向临时会话、错误或停止的回复发送。 */
const notifyReplyCompleted = (sessionId: string) => {
	const session = getSession(sessionId);
	if (
		$i == null ||
		!session ||
		session.temporary ||
		isViewingSession(sessionId)
	) {
		return;
	}
	void miunoApi('notifications/create', {
		header: session.title || translate('untitledChat'),
		body: translate('backgroundReplyCompleted'),
		icon: '/favicon.ico',
	}).catch((error: unknown) => {
		console.error('[ai-chat] failed to send reply completion notification', error);
	});
};

const waitForRetry = (milliseconds: number, signal: AbortSignal): Promise<void> => {
	if (signal.aborted) {
		return Promise.resolve();
	}
	return new Promise((resolve) => {
		const onAbort = () => {
			window.clearTimeout(timer);
			resolve();
		};
		const timer = window.setTimeout(() => {
			signal.removeEventListener('abort', onAbort);
			resolve();
		}, milliseconds);
		signal.addEventListener('abort', onAbort, { once: true });
	});
};

/** 隔离单个工具的异常与超时；外层中止时继续保持中止语义，让整条回复进入 stopped。 */
const runClientTool = async (
	selected: ReturnType<typeof selectClientTools>,
	tool: ClientToolUsePart,
	context: { sessionId: string; messageId: string; signal: AbortSignal },
): Promise<{ content: string; isError?: boolean }> => {
	const signal = context.signal;
	if (tool.name === 'ask_user') {
		try {
			return await executeClientTool(selected, tool.name, tool.input, {
				...context,
				toolUseId: tool.id,
			});
		} catch (error) {
			if (signal.aborted) {
				throw error;
			}
			console.error('[ai-chat] client tool failed', tool.name, error);
			return { content: translate('toolFailed', { name: tool.name }), isError: true };
		}
	}
	const toolController = new AbortController();
	const forwardAbort = () => toolController.abort(signal.reason);
	if (signal.aborted) {
		forwardAbort();
	} else {
		signal.addEventListener('abort', forwardAbort, { once: true });
	}
	let timer: number | undefined;
	try {
		const timeout = new Promise<'timeout'>((resolve) => {
			timer = window.setTimeout(() => {
				toolController.abort();
				resolve('timeout');
			}, MAX_TOOL_TIMEOUT_MS);
		});
		const result = await Promise.race([
			executeClientTool(selected, tool.name, tool.input, {
				...context,
				toolUseId: tool.id,
				signal: toolController.signal,
			}),
			timeout,
		]);
		return result === 'timeout'
			? { content: translate('toolTimeout', { name: tool.name }), isError: true }
			: result;
	} catch (error) {
		if (signal.aborted) {
			throw error;
		}
		console.error('[ai-chat] client tool failed', tool.name, error);
		return { content: translate('toolFailed', { name: tool.name }), isError: true };
	} finally {
		if (timer !== undefined) {
			window.clearTimeout(timer);
		}
		signal.removeEventListener('abort', forwardAbort);
	}
};

const streamReply = async (sessionId: string, initial: AssistantMessage, request: Request) => {
	const controller = new AbortController();
	// 临时聊天不需要生成标题，也不应把标题写回任何列表。
	if (!getSession(sessionId)?.title && !getSession(sessionId)?.temporary) {
		titleRequests.add(controller);
	}
	set((state) => ({ streaming: { ...state.streaming, [sessionId]: controller } }));
	let reply = initial;
	let frame = 0;
	const flush = () => {
		cancelAnimationFrame(frame);
		frame = 0;
		updateReply(sessionId, reply);
	};
	const scheduleFlush = () => {
		if (window.document.visibilityState === 'hidden') {
			flush();
		} else {
			frame ||= requestAnimationFrame(flush);
		}
	};
	streamFlushes.set(sessionId, flush);

	try {
		const latestReminder = request.prefix
			? request.prefix.latestReminder
			: createLatestReminder();
		reply = { ...reply, latestReminder };
		updateReply(sessionId, reply);
		persist(sessionId);
		const settings = useSettings.getState();
		const provider: AIProvider = getProvider(settings.aiProvider);
		const credential = getCredential() ?? { token: '' };
		const requestModel = initial.model ?? getActiveModel(settings);
		if (!requestModel) {
			throw new Error(translate('chatNoModel'));
		}
		const selected = selectClientTools(
			createClientToolGroups(settings, await loadMiunoDirectTools()),
		);
		const { history, summary } = applyContextSummary(getSession(sessionId), request.history);
		const messages: MessageParam[] = toRequestMessages(
			history,
			request.question,
			request.prefix,
			initial.thinking ?? false,
			latestReminder,
			true,
		);
		const tools = requestTools(settings, selected.tools, provider);
		const systemPrompt = buildSystemPrompt(summary?.text);

		for (let round = 0; ; round++) {
			controller.signal.throwIfAborted();
			// 新请求可能在首个事件前断流，不能沿用上一轮的结束原因。
			reply = { ...reply, stopReason: undefined, stopDetails: undefined };
			const roundStart = reply.blocks.length;
			const requestBody: CreateMessageRequest = {
				model: requestModel,
				system: systemPrompt,
				messages,
				thinking: { type: initial.thinking ? 'enabled' : 'disabled' },
				output_config: { effort: initial.effort ?? (initial.thinking ? 'high' : 'none') },
				safety_check: safetyCheck(initial.safetyCheck ?? false),
				tools,
				...(settings.aiProvider === 'openrouter' &&
				(initial.search ?? settings.webSearchEnabled) &&
				settings.webSearchProvider === 'deepseek'
					? { web_search: true }
					: {}),
				...(settings.aiProvider === 'openrouter' && settings.openrouterProvider
					? {
						provider: {
							only: [settings.openrouterProvider],
							allow_fallbacks: false,
						},
					}
					: {}),
				...(titleRequests.has(controller) ? { title: { enabled: true } } : {}),
			};
			// 首个事件到达前可以安全重试一次；已产生内容块后不再重试，避免重复输出。
			let iterator: AsyncIterator<MessageStreamEvent> | undefined;
			let first: IteratorResult<MessageStreamEvent> | undefined;
			for (let attempt = 0; ; attempt++) {
				try {
					const stream = provider.streamMessage(credential, requestBody, controller.signal);
					iterator = stream[Symbol.asyncIterator]();
					first = await iterator.next();
					break;
				} catch (error) {
					if (attempt === 0 && !controller.signal.aborted && isRetryableApiError(error)) {
						await waitForRetry(STREAM_RETRY_DELAY_MS, controller.signal);
						controller.signal.throwIfAborted();
						continue;
					}
					throw error;
				}
			}
			const blockIndexes = new Map<number, number>();
			const handleEvent = (event: MessageStreamEvent) => {
				controller.signal.throwIfAborted();
				if (
					event.type === 'message_delta' &&
					(event.delta.stop_reason === 'end_turn' || event.delta.stop_reason === 'max_tokens') &&
					event.delta.title?.trim() &&
					titleRequests.has(controller) &&
					!controller.signal.aborted &&
					!get().importingHistory
				) {
					const title = event.delta.title.trim();
					updateSession(sessionId, (session) => (session.title ? session : { ...session, title }));
					titleRequests.delete(controller);
				}
				reply = applyEvent(reply, event, Date.now(), blockIndexes);
				scheduleFlush();
			};
			try {
				if (first && !first.done) {
					handleEvent(first.value);
				}
				while (iterator) {
					const next = await iterator.next();
					if (next.done) {
						break;
					}
					handleEvent(next.value);
				}
			} finally {
				await iterator?.return?.().catch(() => undefined);
			}

			controller.signal.throwIfAborted();
			const roundBlocks = reply.blocks.slice(roundStart);
			const toolUses = roundBlocks.filter(
				(block): block is ClientToolUsePart => block.type === 'tool_use',
			);
			if (reply.stopReason !== 'tool_use' || toolUses.length === 0) {
				break;
			}
			if (round >= MAX_TOOL_ROUNDS) {
				throw new Error(translate('toolCallLimitExceeded'));
			}
			messages.push(toToolAssistantParam(roundBlocks, initial.thinking ?? false));
			persist(sessionId);
			const results: ClientToolResultPart[] = await Promise.all(
				toolUses.map(async (tool): Promise<ClientToolResultPart> => {
					const result = await runClientTool(selected, tool, {
						sessionId,
						messageId: reply.id,
						signal: controller.signal,
					});
					controller.signal.throwIfAborted();
					return {
						type: 'tool_result',
						tool_use_id: tool.id,
						content: limitToolResultContent(result.content),
						...(result.isError ? { is_error: true } : {}),
					};
				}),
			);
			reply = { ...reply, blocks: [...reply.blocks, ...results] };
			scheduleFlush();
			persist(sessionId);
			messages.push({
				role: 'user',
				content: results.map((result) =>
					toToolResultParam(result.tool_use_id, result.content, result.is_error ?? false),
				),
			});
		}
		reply = settleReply(reply, 'done', Date.now());
	} catch (error) {
		if (controller.signal.aborted) {
			reply = settleReply(reply, 'stopped', Date.now());
		} else if (
			error instanceof ApiError && error.kind === 'interrupted' &&
			reply.stopReason && reply.stopReason !== 'tool_use'
		) {
			// 已收到 message_delta 的结束原因，只是缺了结尾的 message_stop
			reply = settleReply(reply, 'done', Date.now());
		} else if (error instanceof ApiError) {
			reply = settleReply(reply, 'error', Date.now(), {
				kind: error.kind,
				message: error.message,
				status: error.status,
				localMessage: error.localMessage,
			});
		} else {
			reply = settleReply(reply, 'error', Date.now(), {
				kind: 'protocol',
				message: error instanceof Error ? error.message : String(error),
			});
		}
	} finally {
		titleRequests.delete(controller);
		streamFlushes.delete(sessionId);
		cancelAnimationFrame(frame);
		updateReply(sessionId, reply);
		set((state) => ({
			streaming: Object.fromEntries(
				Object.entries(state.streaming).filter(([id]) => id !== sessionId),
			),
		}));
		persist(sessionId);
		if (reply.status === 'done') {
			notifyReplyCompleted(sessionId);
		}
		// 一轮对话结束后余额会变化，稍等平台入账再刷新
		window.setTimeout(() => void refreshBalance(), 1500);
	}
};

/** 将当前分支的较早对话压缩为摘要，后续请求用摘要替代被覆盖的消息。 */
export const compressContext = async (sessionId: string): Promise<boolean> => {
	if (get().importingHistory || get().compressing[sessionId]) {
		return false;
	}
	const session = getSession(sessionId);
	if (!session || getStreamController(sessionId)) {
		return false;
	}
	const credential = getCredential();
	if (!credential) {
		showToast({ key: 'contextNoCredential', type: 'error' });
		return false;
	}
	const path = getVisibleMessages(session);
	const { history, summary } = applyContextSummary(session, path);
	const rounds = getContextRounds(history);
	const lastRound = rounds.at(-1);
	if (!lastRound) {
		showToast({ key: 'contextCompressEmpty', type: 'error' });
		return false;
	}
	const targetId = lastRound[1].id;
	const settings = useSettings.getState();
	const provider = getProvider(settings.aiProvider);
	let model: ChatModel | null = getActiveModel(settings);
	for (let index = path.length - 1; index >= 0; index--) {
		const message = path[index];
		if (
			message?.role === 'assistant' &&
			message.model &&
			(settings.aiProvider === 'openrouter'
				? message.model.includes('/')
				: !message.model.includes('/'))
		) {
			model = message.model;
			break;
		}
	}
	if (!model) {
		showToast({ key: 'chatNoModel', type: 'error' });
		return false;
	}
	const controller = new AbortController();
	set((state) => ({ compressing: { ...state.compressing, [sessionId]: true } }));
	try {
		const question: UserMessage = {
			id: 'context-compress',
			role: 'user',
			content: compressQuestion,
			files: [],
			createdAt: Date.now(),
		};
		const messages = toRequestMessages(
			history,
			question,
			undefined,
			false,
			createLatestReminder(),
			true,
		);
		const text = await summarizeConversation(
			credential,
			{
				model,
				system: compressSystemPrompt(summary?.text),
				messages,
				thinking: { type: 'disabled' },
				output_config: { effort: 'none' },
				tools: [],
				safety_check: safetyCheck(settings.safetyCheck),
			},
			controller.signal,
			provider,
		);
		const latest = getSession(sessionId);
		if (!latest || !getVisibleMessages(latest).some((message) => message.id === targetId)) {
			return false;
		}
		updateSession(sessionId, (current) => ({
			...current,
			contextSummary: {
				throughId: targetId,
				text,
				createdAt: Date.now(),
				model,
			},
			updatedAt: Date.now(),
		}));
		persist(sessionId);
		clearCompressionPrompted(sessionId);
		showToast({ key: 'contextCompressDone' });
		return true;
	} catch (error) {
		if (!controller.signal.aborted) {
			console.error('[ai-chat] failed to compress context', error);
			showToast({ key: 'contextCompressFailed', type: 'error' });
		}
		return false;
	} finally {
		set((state) => ({
			compressing: Object.fromEntries(
				Object.entries(state.compressing).filter(([id]) => id !== sessionId),
			),
		}));
	}
};
