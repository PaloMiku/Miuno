/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { SortOrder } from '@/components/MkSortOrderEditor.define.js';

export type RequestLogItem = {
	failed: boolean;
	url: string;
	name: string;
	error?: string;
	result?: 'success' | 'failed' | 'skipped';
};

export type RequestLogResult = 'success' | 'failed' | 'skipped';

/** The Go Core applies at most three sort keys; the UI must not show more. */
export const MAX_SORT_KEYS = 3;

export const gridSortOrderKeys = [
	'id',
	'name',
	'category',
	'aliases',
	'type',
	'license',
	'host',
	'uri',
	'publicUrl',
	'isSensitive',
	'localOnly',
	'roleIdsThatCanBeUsedThisEmojiAsReaction',
	'updatedAt',
] as const satisfies string[];

export type GridSortOrderKey = typeof gridSortOrderKeys[number];

export type TriStateFilter = 'true' | 'false' | null;

export type EmojiSearchQuery = {
	name: string | null;
	category: string | null;
	aliases: string | null;
	type: string | null;
	license: string | null;
	updatedAtFrom: string | null;
	updatedAtTo: string | null;
	sensitive: TriStateFilter;
	localOnly: TriStateFilter;
	roles: { id: string, name: string }[];
	limit: number;
};

export type GridItem = {
	checked: boolean;
	id: string;
	url: string;
	name: string;
	host: string;
	category: string;
	aliases: string;
	license: string;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: { id: string, name: string }[];
	fileId?: string;
	updatedAt: string | null;
	publicUrl?: string | null;
	originalUrl?: string | null;
	type: string | null;
};

/**
 * The canonical row shared by the table and, later, the card view. Views may
 * render it differently but must not grow their own Emoji shape.
 */
export type EmojiRow = GridItem;

export type EmojiViewMode = 'table' | 'card';

/**
 * The card view renders the same rows as the table without the fields that
 * only make sense for cell editing.
 */
export type EmojiCardItem = Pick<EmojiRow, 'id' | 'url' | 'name' | 'host' | 'category' | 'isSensitive' | 'localOnly' | 'checked'>;

export function toCardItem(row: EmojiRow): EmojiCardItem {
	return {
		id: row.id,
		url: row.url,
		name: row.name,
		host: row.host,
		category: row.category,
		isSensitive: row.isSensitive,
		localOnly: row.localOnly,
		checked: row.checked,
	};
}

/**
 * The fields the unified edit panel edits. It mirrors the editable columns of
 * the table so both entry points write the same payload.
 */
export type EmojiEditPatch = {
	name: string;
	category: string;
	aliases: string;
	license: string;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: { id: string, name: string }[];
	url: string;
	fileId?: string;
};

export function gridItemToEditPatch(row: EmojiRow): EmojiEditPatch {
	return {
		name: row.name,
		category: row.category,
		aliases: row.aliases,
		license: row.license,
		isSensitive: row.isSensitive,
		localOnly: row.localOnly,
		roleIdsThatCanBeUsedThisEmojiAsReaction: row.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => ({ ...it })),
		url: row.url,
		fileId: row.fileId,
	};
}

/** Applies a panel edit to a row, keeping the row's identity and selection. */
export function applyEditPatch(row: EmojiRow, patch: EmojiEditPatch): void {
	row.name = patch.name;
	row.category = patch.category;
	row.aliases = patch.aliases;
	row.license = patch.license;
	row.isSensitive = patch.isSensitive;
	row.localOnly = patch.localOnly;
	row.roleIdsThatCanBeUsedThisEmojiAsReaction = patch.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => ({ ...it }));
	row.url = patch.url;
	row.fileId = patch.fileId;
}

/**
 * The editable subset of an Emoji, as the update endpoint receives it.
 */
export type EmojiUpdatePayload = {
	id: string;
	name: string;
	category: string | null;
	aliases: string[];
	license: string | null;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: string[];
	fileId?: string;
	/**
	 * The moment the caller read the emoji, in milliseconds since the epoch.
	 *
	 * The server writes the row only when nobody changed it since then and
	 * answers VERSION_CONFLICT otherwise, so a draft of an older read cannot
	 * silently overwrite a newer edit of another administrator.
	 */
	expectedUpdatedAt?: number;
};

/**
 * Reads the moment of the server row as the guard of a write of a draft.
 *
 * The list writes the moment as an ISO text with milliseconds; the endpoint
 * reads it as milliseconds since the epoch. A row that names no moment is
 * written without the check, the way the upstream backend writes.
 */
export function expectedUpdatedAtOf(updatedAt: string | null | undefined): number | undefined {
	if (!updatedAt) return undefined;
	const moment = Date.parse(updatedAt);
	return Number.isFinite(moment) ? moment : undefined;
}

export function emptyStrToUndefined(value: string | null) {
	return value ? value : undefined;
}

export function emptyStrToNull(value: string) {
	return value === '' ? null : value;
}

export function emptyStrToEmptyArray(value: string) {
	return value === '' ? [] : value.split(' ').map(it => it.trim()).filter(it => it !== '');
}

export function roleIdsParser(text: string): { id: string, name: string }[] {
	// idとnameのペア配列をJSONで受け取る。それ以外の形式は許容しない
	try {
		const obj = JSON.parse(text);
		if (!Array.isArray(obj)) {
			return [];
		}
		if (!obj.every(it => typeof it === 'object' && 'id' in it && 'name' in it)) {
			return [];
		}

		return obj.map(it => ({ id: it.id, name: it.name }));
	} catch (ex) {
		console.warn(ex);
		return [];
	}
}

/**
 * Suggests the name of a custom emoji from the name of its file.
 *
 * The extension is dropped, and the characters an emoji name may not hold are
 * replaced with the underscore. The result is a suggestion: the grid still
 * validates and the caller may change it.
 */
export function emojiNameFromFileName(fileName: string): string {
	return fileName
		.replace(/(\.[a-zA-Z0-9]+)+$/, '')
		.replaceAll('-', '_')
		.replaceAll(' ', '_');
}

/**
 * Reads the category of a file of a dropped directory from its path.
 *
 * The name of the directory the file sits in is the category; a file dropped
 * without a directory has no category. `path` is the `DroppedFile.path` of the
 * file-drop utility, which starts with a slash for a directory.
 */
export function categoryFromDroppedPath(path: string): string | null {
	const parts = path.split('/').filter(it => it !== '');
	if (parts.length < 2) return null;
	return parts[parts.length - 2] ?? null;
}

/**
 * Converts the three-state UI value into a filter value.
 *
 * Only the literal strings 'true' and 'false' are filters. Anything else —
 * including the string 'null' or a missing value — means "do not filter".
 * Never pass these values through Boolean(): Boolean('false') is true.
 */
export function triStateToBooleanFilter(value: TriStateFilter): boolean | undefined {
	if (value === 'true') return true;
	if (value === 'false') return false;
	return undefined;
}

export function createEmptySearchQuery(limit = 100): EmojiSearchQuery {
	return {
		name: null,
		category: null,
		aliases: null,
		type: null,
		license: null,
		updatedAtFrom: null,
		updatedAtTo: null,
		sensitive: null,
		localOnly: null,
		roles: [],
		limit,
	};
}

export function cloneSearchQuery(query: EmojiSearchQuery): EmojiSearchQuery {
	return {
		...query,
		roles: query.roles.map(it => ({ id: it.id, name: it.name })),
	};
}

export function cloneSortOrders<T extends string>(orders: SortOrder<T>[]): SortOrder<T>[] {
	return orders.map(it => ({ key: it.key, direction: it.direction }));
}

export function sortOrdersToSortKeys(orders: SortOrder<GridSortOrderKey>[]): string[] {
	// The backend reads three keys. Slicing here keeps a stale state from
	// displaying keys that would never be applied.
	return orders.slice(0, MAX_SORT_KEYS).map(({ key, direction }) => `${direction}${key}`);
}

/**
 * Runs a request with a timeout while still honoring a caller's abort signal.
 * A caller abort keeps the AbortError name; a timeout aborts with a
 * TimeoutError so describeApiError can report an unknown write result.
 */
export async function runWithRequestTimeout<T>(
	outerSignal: AbortSignal | undefined,
	run: (signal: AbortSignal) => Promise<T>,
	timeoutMs = 30_000,
): Promise<T> {
	const controller = new AbortController();
	const onAbort = () => controller.abort(outerSignal?.reason);
	if (outerSignal != null) {
		if (outerSignal.aborted) controller.abort(outerSignal.reason);
		else outerSignal.addEventListener('abort', onAbort, { once: true });
	}
	const timer = window.setTimeout(() => {
		controller.abort(new DOMException('The request timed out.', 'TimeoutError'));
	}, timeoutMs);
	try {
		return await new Promise<T>((resolve, reject) => {
			// A request that ignores the signal must still not hang the UI.
			if (controller.signal.aborted) {
				reject(controller.signal.reason);
				return;
			}
			controller.signal.addEventListener('abort', () => reject(controller.signal.reason), { once: true });
			run(controller.signal).then(resolve, reject);
		});
	} finally {
		window.clearTimeout(timer);
		outerSignal?.removeEventListener('abort', onAbort);
	}
}

/**
 * Identifies the effective query. A different signature means a new dataset,
 * so the page must return to the first page. It deliberately includes limit
 * and sort order: changing either invalidates the current offset.
 */
export function buildListSignature(query: unknown, sortKeys: string[], limit: number): string {
	return JSON.stringify({ query, sortKeys, limit });
}

export function isAbortError(error: unknown): boolean {
	return error instanceof DOMException
		? error.name === 'AbortError'
		: typeof error === 'object' && error != null && 'name' in error && (error as { name?: unknown }).name === 'AbortError';
}

export type ApiErrorKind = 'aborted' | 'network' | 'timeout' | 'auth' | 'permission' | 'invalid' | 'notfound' | 'conflict' | 'ratelimited' | 'server' | 'unknown';

export type ApiErrorView = {
	kind: ApiErrorKind;
	message: string;
	code?: string;
	errorId?: string;
	retryable: boolean;
};

/**
 * Maps the error contract of misskeyApi (the body.error object of the API, a
 * fetch error, or an AbortError) onto the categories the list can display.
 * The API does not carry the HTTP status, so classification uses its codes.
 */
export function describeApiError(error: unknown): ApiErrorView {
	if (isAbortError(error)) {
		return { kind: 'aborted', message: 'The request was canceled.', retryable: false };
	}

	const candidate = (typeof error === 'object' && error != null ? error : {}) as {
		message?: unknown;
		code?: unknown;
		id?: unknown;
		name?: unknown;
	};

	const rawMessage = typeof candidate.message === 'string' ? candidate.message : '';
	const code = typeof candidate.code === 'string' ? candidate.code : undefined;

	if (candidate.name === 'TimeoutError') {
		return { kind: 'timeout', message: rawMessage || 'The request timed out.', code, retryable: true };
	}
	if (code == null) {
		return {
			kind: 'network',
			message: rawMessage || 'The server could not be reached. Check the network connection.',
			retryable: true,
		};
	}

	const kind: ApiErrorKind = (() => {
		switch (code) {
			case 'AUTHENTICATION_FAILED':
			case 'CREDENTIAL_REQUIRED':
				return 'auth';
			case 'ACCESS_DENIED':
			case 'PERMISSION_DENIED':
			case 'ROLE_PERMISSION_DENIED':
				return 'permission';
			case 'INVALID_PARAM':
			case 'FILE_REQUIRED':
				return 'invalid';
			case 'RATE_LIMIT_EXCEEDED':
				return 'ratelimited';
			case 'INTERNAL_ERROR':
			case 'UNAVAILABLE':
				return 'server';
			default:
				if (code.startsWith('NO_SUCH_')) return 'notfound';
				if (code.includes('ALREADY_EXISTS') || code.includes('DUPLICATE') || code.includes('CONFLICT') || code.endsWith('_EXISTS')) return 'conflict';
				return 'unknown';
		}
	})();

	const fallback: Record<ApiErrorKind, string> = {
		aborted: 'The request was canceled.',
		network: 'The server could not be reached. Check the network connection.',
		timeout: 'The request timed out.',
		auth: 'Your session is no longer valid. Sign in again.',
		permission: 'You do not have permission to perform this operation.',
		invalid: 'The request was rejected because its parameters are invalid.',
		notfound: 'The requested Emoji no longer exists.',
		conflict: 'The request conflicts with a change made by another administrator.',
		ratelimited: 'Too many requests. Wait a moment and try again.',
		server: 'The server failed to process the request.',
		unknown: 'The request failed.',
	};

	return {
		kind,
		message: rawMessage || fallback[kind],
		code,
		errorId: typeof candidate.id === 'string' ? candidate.id : undefined,
		retryable: kind !== 'auth' && kind !== 'permission' && kind !== 'invalid' && kind !== 'notfound',
	};
}

export function toGridItem(emoji: {
	id: string;
	name: string;
	host?: string | null;
	category?: string | null;
	aliases: string[];
	license?: string | null;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: { id: string, name: string }[];
	updatedAt: string | null;
	publicUrl: string | null;
	originalUrl: string | null;
	type: string | null;
}): GridItem {
	return {
		checked: false,
		id: emoji.id,
		fileId: undefined,
		url: emoji.publicUrl ?? '',
		name: emoji.name,
		host: emoji.host ?? '',
		category: emoji.category ?? '',
		aliases: emoji.aliases.join(' '),
		license: emoji.license ?? '',
		isSensitive: emoji.isSensitive,
		localOnly: emoji.localOnly,
		roleIdsThatCanBeUsedThisEmojiAsReaction: emoji.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => ({ id: it.id, name: it.name })),
		updatedAt: emoji.updatedAt,
		publicUrl: emoji.publicUrl,
		originalUrl: emoji.originalUrl,
		type: emoji.type,
	};
}

export function cloneGridItem(item: GridItem): GridItem {
	return {
		...item,
		roleIdsThatCanBeUsedThisEmojiAsReaction: item.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => ({ id: it.id, name: it.name })),
	};
}

function comparableFields(item: GridItem) {
	return {
		url: item.url,
		fileId: item.fileId ?? null,
		name: item.name,
		category: item.category,
		aliases: item.aliases,
		license: item.license,
		isSensitive: item.isSensitive,
		localOnly: item.localOnly,
		roleIds: item.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => it.id),
	};
}

/**
 * Whether the row differs from the saved server snapshot. The checkbox is
 * selection state, not data, so it is excluded.
 */
export function gridItemChanged(item: GridItem, origin: GridItem): boolean {
	return JSON.stringify(comparableFields(item)) !== JSON.stringify(comparableFields(origin));
}

export function gridItemToUpdatePayload(item: GridItem, expectedUpdatedAt?: number): EmojiUpdatePayload {
	return {
		id: item.id,
		name: item.name,
		category: emptyStrToNull(item.category),
		aliases: emptyStrToEmptyArray(item.aliases),
		license: emptyStrToNull(item.license),
		isSensitive: item.isSensitive,
		localOnly: item.localOnly,
		roleIdsThatCanBeUsedThisEmojiAsReaction: item.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => it.id),
		fileId: item.fileId,
		expectedUpdatedAt,
	};
}

/**
 * Compares the submitted draft with a freshly loaded server row. Used when a
 * request failed but the write may have been committed before the response
 * failed, so the UI can reconcile instead of blindly retrying.
 */
export function updatePayloadMatchesServer(payload: EmojiUpdatePayload, emoji: {
	name: string;
	category?: string | null;
	aliases: string[];
	license?: string | null;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: { id: string }[];
	publicUrl: string | null;
}, draftUrl?: string): boolean {
	// A file-only change is invisible to the other fields. When a file was
	// submitted, the server must also report the URL the draft picked.
	if (payload.fileId != null && draftUrl != null && emoji.publicUrl !== draftUrl) return false;
	return payload.name === emoji.name
		&& payload.category === (emoji.category ?? null)
		&& payload.aliases.join(' ') === emoji.aliases.join(' ')
		&& payload.license === (emoji.license ?? null)
		&& payload.isSensitive === emoji.isSensitive
		&& payload.localOnly === emoji.localOnly
		&& payload.roleIdsThatCanBeUsedThisEmojiAsReaction.join('\n') === emoji.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => it.id).join('\n');
}

/**
 * A draft is based on the server row that was loaded when the first edit was
 * made. If that row's updatedAt has changed since, another administrator may
 * have edited the same Emoji and the draft must not silently overwrite it.
 */
export function isDraftBasedOnOlderServerRow(serverUpdatedAt: string | null, draftBaseUpdatedAt: string | null): boolean {
	return serverUpdatedAt !== draftBaseUpdatedAt;
}

/**
 * Runs workers with a bounded number in flight. Results keep the input order.
 * shouldContinue is checked immediately before each item starts, which lets
 * an unmounted view stop queued work without touching in-flight requests.
 */
export async function runWithConcurrency<T, R>(
	items: readonly T[],
	limit: number,
	worker: (item: T, index: number) => Promise<R>,
	shouldContinue: () => boolean = () => true,
): Promise<(R | undefined)[]> {
	const results: (R | undefined)[] = new Array(items.length);
	const width = Math.max(1, Math.min(Math.floor(limit) || 1, items.length));
	let next = 0;

	async function runner() {
		for (;;) {
			const index = next++;
			if (index >= items.length) return;
			if (!shouldContinue()) return;
			results[index] = await worker(items[index], index);
		}
	}

	await Promise.all(Array.from({ length: width }, () => runner()));
	return results;
}
