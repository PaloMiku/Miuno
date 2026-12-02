/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

/*
 * Operations
 * 各種操作
 */
import type * as Misskey from 'misskey-js';
import { MiunoApiError, MiunoClient, operations } from '../../../../../sdk/typescript/src/miuno.js';
import type { OperationName } from '../../../../../sdk/typescript/src/miuno.js';
import type { SwMessage, SwMessageOrderType } from '@/types.js';
import { getAccountFromId } from '@/scripts/get-account-from-id.js';
import { getUrlWithLoginId } from '@/scripts/login-id.js';

const nativeFetch: typeof globalThis.fetch = (input, init) => globalThis.fetch(input, {
	...init,
	credentials: 'omit',
	cache: init?.method === 'GET' ? 'default' : 'no-cache',
});

const unknownApiEndpoint = () => ({
	code: 'UNKNOWN_API_ENDPOINT',
	message: 'Unknown API endpoint.',
	id: '2ca3b769-540a-4f08-9dd5-b5a825b6d0f1',
});

export async function api<
	E extends keyof Misskey.Endpoints,
	P extends Misskey.Endpoints[E]['req'],
>(endpoint: E, userId?: string, params?: P): Promise<Misskey.api.SwitchCaseResponseType<E, P> | undefined> {
	let account: Pick<Misskey.entities.SignupResponse, 'id' | 'token'> | undefined;

	if (userId) {
		account = await getAccountFromId(userId);
		if (!account) return;
	}

	if (!Object.hasOwn(operations, endpoint)) throw unknownApiEndpoint();

	const client = new MiunoClient({ origin, token: account?.token, fetch: nativeFetch });
	try {
		return await client.request(endpoint as OperationName, params as never) as Misskey.api.SwitchCaseResponseType<E, P>;
	} catch (error) {
		if (error instanceof MiunoApiError) {
			const apiError = (error.answer as { error?: unknown } | null)?.error;
			if (apiError !== undefined) throw apiError;
		}
		throw error;
	}
}

// mark-all-as-read送出を1秒間隔に制限する
const readBlockingStatus = new Map<string, boolean>();
export function sendMarkAllAsRead(userId: string): Promise<null | undefined | void> {
	if (readBlockingStatus.get(userId)) return Promise.resolve();
	readBlockingStatus.set(userId, true);
	return new Promise(resolve => {
		setTimeout(() => {
			readBlockingStatus.set(userId, false);
			(api('notifications/mark-all-as-read', userId) as Promise<void>).then(resolve, resolve);
		}, 1000);
	});
}

// rendered acctからユーザーを開く
export function openUser(acct: string, loginId?: string): ReturnType<typeof openClient> {
	return openClient('push', `/@${acct}`, loginId, { acct });
}

// noteIdからノートを開く
export function openNote(noteId: string, loginId?: string): ReturnType<typeof openClient> {
	return openClient('push', `/notes/${noteId}`, loginId, { noteId });
}

// noteIdからノートを開く
export function openAntenna(antennaId: string, loginId: string): ReturnType<typeof openClient> {
	return openClient('push', `/timeline/antenna/${antennaId}`, loginId, { antennaId });
}

export function openChat(body: any, loginId: string): ReturnType<typeof openClient> {
	if (body.toRoomId != null) {
		return openClient('push', `/chat/room/${body.toRoomId}`, loginId, { body });
	} else {
		return openClient('push', `/chat/user/${body.toUserId}`, loginId, { body });
	}
}

// post-formのオプションから投稿フォームを開く
export async function openPost(options: { initialText?: string; reply?: Misskey.entities.Note; renote?: Misskey.entities.Note }, loginId?: string): ReturnType<typeof openClient> {
	// クエリを作成しておく
	const url = '/share';
	const query = new URLSearchParams();
	if (options.initialText) query.set('text', options.initialText);
	if (options.reply) query.set('replyId', options.reply.id);
	if (options.renote) query.set('renoteId', options.renote.id);

	return openClient('post', `${url}?${query}`, loginId, { options });
}

export async function openClient(order: SwMessageOrderType, url: string, loginId?: string, query: Record<string, SwMessage[string]> = {}): Promise<WindowClient | null> {
	const client = await findClient();

	if (client) {
		client.postMessage({ type: 'order', ...query, order, loginId, url } satisfies SwMessage);
		return client;
	}

	return globalThis.clients.openWindow(loginId ? getUrlWithLoginId(url, loginId) : url);
}

export async function findClient(): Promise<WindowClient | null> {
	const clients = await globalThis.clients.matchAll({
		type: 'window',
	});
	return clients.find(c => !(new URL(c.url)).searchParams.has('zen')) ?? null;
}
