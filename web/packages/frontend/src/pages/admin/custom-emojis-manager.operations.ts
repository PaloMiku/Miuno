/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';
import type {
	EmojiUpdatePayload,
} from '@/pages/admin/custom-emojis-manager.impl.js';
import { runWithRequestTimeout } from '@/pages/admin/custom-emojis-manager.impl.js';
import { misskeyApi } from '@/utility/misskey-api.js';

export type EmojiApiCaller = <T>(
	endpoint: string,
	params: Record<string, unknown>,
	signal?: AbortSignal,
) => Promise<T>;

export type EmojiListRequest = {
	query: Record<string, unknown> | null | undefined;
	limit: number;
	page: number;
	sortKeys: string[];
};

export type EmojiAddInput = {
	name: string;
	category: string | null;
	aliases: string[];
	license: string | null;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: string[];
	fileId: string;
};

export type EmojiImportFailure = {
	fileName: string;
	name: string;
	reason: string;
};

export type EmojiImportResult = {
	imported: number;
	replaced: number;
	skipped: number;
	failed: number;
	total: number;
	errors: EmojiImportFailure[];
	warnings: EmojiImportFailure[];
};

export type EmojiExportResult = {
	fileId: string;
	url: string;
	name: string;
	exported: number;
	missing: number;
	failures: EmojiImportFailure[];
};

const defaultEmojiApi: EmojiApiCaller = (endpoint, params, signal) => {
	return misskeyApi(endpoint as never, params as never, undefined, signal);
};

/**
 * The admin Emoji operations shared by the table, the card view and the
 * registration view. Keeping the endpoints and payload shapes here prevents
 * each view from growing its own copy of the API contract.
 *
 * Every call has a bounded lifetime. A timeout rejects with a `TimeoutError`,
 * so the caller can distinguish an unknown write result from a plain failure.
 */
export function createEmojiOperations(api: EmojiApiCaller = defaultEmojiApi) {
	const call = <T>(endpoint: string, params: Record<string, unknown>, signal?: AbortSignal): Promise<T> => {
		return runWithRequestTimeout(signal, (requestSignal) => api<T>(endpoint, params, requestSignal));
	};

	return {
		list(request: EmojiListRequest, signal?: AbortSignal) {
			return call<Misskey.entities.V2AdminEmojiListResponse>('v2/admin/emoji/list', {
				query: request.query,
				limit: request.limit,
				page: request.page,
				sortKeys: request.sortKeys,
			}, signal);
		},

		add(input: EmojiAddInput, signal?: AbortSignal) {
			return call<unknown>('admin/emoji/add', input, signal);
		},

		update(payload: EmojiUpdatePayload, signal?: AbortSignal) {
			return call<unknown>('admin/emoji/update', payload, signal);
		},

		deleteBulk(ids: string[], signal?: AbortSignal) {
			return call<void>('admin/emoji/delete-bulk', { ids }, signal);
		},

		setCategoryBulk(ids: string[], category: string | null, signal?: AbortSignal) {
			return call<unknown>('admin/emoji/set-category-bulk', { ids, category }, signal);
		},

		setLicenseBulk(ids: string[], license: string | null, signal?: AbortSignal) {
			return call<unknown>('admin/emoji/set-license-bulk', { ids, license }, signal);
		},

		setAliasesBulk(ids: string[], aliases: string[], signal?: AbortSignal) {
			return call<unknown>('admin/emoji/set-aliases-bulk', { ids, aliases }, signal);
		},

		addAliasesBulk(ids: string[], aliases: string[], signal?: AbortSignal) {
			return call<unknown>('admin/emoji/add-aliases-bulk', { ids, aliases }, signal);
		},

		removeAliasesBulk(ids: string[], aliases: string[], signal?: AbortSignal) {
			return call<unknown>('admin/emoji/remove-aliases-bulk', { ids, aliases }, signal);
		},

		copy(emojiId: string, signal?: AbortSignal) {
			return call<unknown>('admin/emoji/copy', { emojiId }, signal);
		},

		importZip(fileId: string, signal?: AbortSignal) {
			return call<unknown>('admin/emoji/import-zip', { fileId }, signal);
		},

		/**
		 * Imports an archive and answers what the import did. The compatible
		 * endpoint answers with no body, so it cannot name a failed entry.
		 */
		importZipDetailed(fileId: string, signal?: AbortSignal) {
			return call<EmojiImportResult>('miuno/emoji/import-zip', { fileId }, signal);
		},

		exportAll(signal?: AbortSignal) {
			return call<unknown>('export-custom-emojis', {}, signal);
		},

		/**
		 * Exports the emojis and answers the file the caller can download.
		 */
		exportDetailed(signal?: AbortSignal) {
			return call<EmojiExportResult>('miuno/emoji/export', {}, signal);
		},
	};
}

export const emojiOperations = createEmojiOperations();
