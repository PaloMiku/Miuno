/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ComposerSnapshot } from './session.js';

export const COMPOSER_DRAFT_VERSION = 1;

export type ComposerDraftPoll = {
	expiresAt: number | null;
	expiredAfter: number | null;
	choices: string[];
	multiple: boolean;
} | null;

export type ComposerDraftV1 = {
	version: typeof COMPOSER_DRAFT_VERSION;
	accountId: string;
	updatedAt: string;
	snapshot: ComposerSnapshot;
	poll: ComposerDraftPoll;
	visibleUserIds: string[];
	reactionAcceptance: 'likeOnly' | 'likeOnlyForRemote' | 'nonSensitiveOnly' | 'nonSensitiveOnlyForLocalLikeOnlyForRemote' | null;
	scheduledAt: number | null;
};

export type ComposerDraftContext = {
	accountId: string;
	channelId: string | null;
	renoteId: string | null;
	replyId: string | null;
};

export type ComposerDraftKeys = {
	key: string;
	legacyKey: string;
	legacyAccountScoped: boolean;
};

export type DraftLoadResult =
	| { status: 'missing' }
	| { status: 'loaded'; draft: ComposerDraftV1; migrated: boolean }
	| { status: 'legacy-unscoped'; draft: ComposerDraftV1; legacy: LegacyComposerDraft }
	| { status: 'incompatible' }
	| { status: 'storage-error' };

type LegacyComposerDraft = {
	updatedAt: string;
	data: Record<string, unknown>;
};

type DraftStorage = {
	read: () => string | null;
	write: (value: string) => void;
};

type DraftExtras = Pick<ComposerDraftV1, 'poll' | 'visibleUserIds' | 'reactionAcceptance' | 'scheduledAt'>;

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isVisibility(value: unknown): value is ComposerSnapshot['state']['visibility'] {
	return value === 'public' || value === 'home' || value === 'followers' || value === 'specified';
}

function isPoll(value: unknown): value is ComposerDraftPoll {
	return value === null || (isRecord(value)
		&& (value.expiresAt === null || typeof value.expiresAt === 'number')
		&& (value.expiredAfter === null || typeof value.expiredAfter === 'number')
		&& Array.isArray(value.choices)
		&& value.choices.every(choice => typeof choice === 'string')
		&& typeof value.multiple === 'boolean');
}

function isReactionAcceptance(value: unknown): value is ComposerDraftV1['reactionAcceptance'] {
	return value === null || value === 'likeOnly' || value === 'likeOnlyForRemote' || value === 'nonSensitiveOnly'
		|| value === 'nonSensitiveOnlyForLocalLikeOnlyForRemote';
}

function isSnapshot(value: unknown): value is ComposerSnapshot {
	if (!isRecord(value) || !isRecord(value.context) || !isRecord(value.state)) return false;
	return typeof value.context.accountId === 'string'
		&& (value.context.replyId === null || typeof value.context.replyId === 'string')
		&& (value.context.renoteId === null || typeof value.context.renoteId === 'string')
		&& (value.context.quoteId === null || typeof value.context.quoteId === 'string')
		&& (value.context.channelId === null || typeof value.context.channelId === 'string')
		&& (value.context.editNoteId === null || typeof value.context.editNoteId === 'string')
		&& typeof value.state.text === 'string'
		&& typeof value.state.useCw === 'boolean'
		&& (value.state.cw === null || typeof value.state.cw === 'string')
		&& isVisibility(value.state.visibility)
		&& typeof value.state.localOnly === 'boolean'
		&& Array.isArray(value.state.files);
}

function isComposerDraftV1(value: unknown): value is ComposerDraftV1 {
	return isRecord(value)
		&& value.version === COMPOSER_DRAFT_VERSION
		&& typeof value.accountId === 'string'
		&& typeof value.updatedAt === 'string'
		&& isSnapshot(value.snapshot)
		&& isPoll(value.poll)
		&& Array.isArray(value.visibleUserIds)
		&& value.visibleUserIds.every(id => typeof id === 'string')
		&& isReactionAcceptance(value.reactionAcceptance)
		&& (value.scheduledAt === null || typeof value.scheduledAt === 'number');
}

function isLegacyDraft(value: unknown): value is LegacyComposerDraft {
	return isRecord(value)
		&& value.version === undefined
		&& typeof value.updatedAt === 'string'
		&& isRecord(value.data)
		&& typeof value.data.text === 'string';
}

function upgradeLegacyDraft(legacy: LegacyComposerDraft, accountId: string, snapshot: ComposerSnapshot): ComposerDraftV1 {
	const data = legacy.data;
	const state = snapshot.state;
	const visibility = isVisibility(data.visibility) ? data.visibility : state.visibility;
	const files = Array.isArray(data.files) ? data.files : state.files;
	const legacyQuoteId = data.quoteId;

	return {
		version: COMPOSER_DRAFT_VERSION,
		accountId,
		updatedAt: legacy.updatedAt,
		snapshot: {
			context: {
				...snapshot.context,
				quoteId: legacyQuoteId === null || typeof legacyQuoteId === 'string' ? legacyQuoteId : snapshot.context.quoteId,
			},
			state: {
				text: data.text as string,
				useCw: typeof data.useCw === 'boolean' ? data.useCw : state.useCw,
				cw: data.cw === null || typeof data.cw === 'string' ? data.cw : state.cw,
				visibility,
				localOnly: typeof data.localOnly === 'boolean' ? data.localOnly : state.localOnly,
				files: files as ComposerSnapshot['state']['files'],
			},
		},
		poll: isRecord(data.poll) ? data.poll as ComposerDraftPoll : null,
		visibleUserIds: Array.isArray(data.visibleUserIds) ? data.visibleUserIds.filter((id): id is string => typeof id === 'string') : [],
		reactionAcceptance: typeof data.reactionAcceptance === 'string' ? data.reactionAcceptance as ComposerDraftV1['reactionAcceptance'] : null,
		scheduledAt: typeof data.scheduledAt === 'number' ? data.scheduledAt : null,
	};
}

export function getComposerDraftKeys(context: ComposerDraftContext): ComposerDraftKeys {
	let legacyKey = context.channelId == null ? '' : `channel:${context.channelId}`;
	let targetKey: string;
	if (context.renoteId != null) {
		legacyKey += `renote:${context.renoteId}`;
		targetKey = `quote:${encodeURIComponent(context.renoteId)}`;
	} else if (context.replyId != null) {
		legacyKey += `reply:${context.replyId}`;
		targetKey = `reply:${encodeURIComponent(context.replyId)}`;
	} else {
		legacyKey += `note:${context.accountId}`;
		targetKey = 'note';
	}

	const channelKey = context.channelId == null ? '' : `:channel:${encodeURIComponent(context.channelId)}`;
	return {
		key: `composer:v${COMPOSER_DRAFT_VERSION}:${encodeURIComponent(context.accountId)}:${targetKey}${channelKey}`,
		legacyKey,
		legacyAccountScoped: context.renoteId == null && context.replyId == null,
	};
}

export function createLocalComposerDraftRepository(storage: DraftStorage) {
	function readRecords(): Record<string, unknown> | null {
		const raw = storage.read();
		if (raw === null) return {};
		try {
			const records: unknown = JSON.parse(raw);
			return isRecord(records) ? records : null;
		} catch {
			return null;
		}
	}

	function persistRecords(records: Record<string, unknown>): boolean {
		try {
			storage.write(JSON.stringify(records));
			return true;
		} catch {
			return false;
		}
	}

	function putDraft(records: Record<string, unknown>, key: string, draft: ComposerDraftV1): boolean {
		const existing = records[key];
		if (existing !== undefined && (!isComposerDraftV1(existing) || existing.accountId !== draft.accountId)) return false;
		records[key] = draft;
		return true;
	}

	function load(options: {
		key: string;
		legacyKey: string;
		legacyAccountScoped: boolean;
		accountId: string;
		snapshot: ComposerSnapshot;
	}): DraftLoadResult {
		const records = readRecords();
		if (records == null) return { status: 'storage-error' };

		if (Object.hasOwn(records, options.key)) {
			const current = records[options.key];
			if (!isComposerDraftV1(current) || current.accountId !== options.accountId || current.snapshot.context.accountId !== options.accountId) {
				return { status: 'incompatible' };
			}
			return { status: 'loaded', draft: current, migrated: false };
		}

		if (!Object.hasOwn(records, options.legacyKey)) return { status: 'missing' };
		const legacy = records[options.legacyKey];
		if (!isLegacyDraft(legacy)) return { status: 'incompatible' };

		const draft = upgradeLegacyDraft(legacy, options.accountId, options.snapshot);
		if (!options.legacyAccountScoped) return { status: 'legacy-unscoped', draft, legacy };

		if (!putDraft(records, options.key, draft)) return { status: 'incompatible' };
		delete records[options.legacyKey];
		if (!persistRecords(records)) return { status: 'storage-error' };
		return { status: 'loaded', draft, migrated: true };
	}

	function adoptLegacy(options: {
		key: string;
		legacyKey: string;
		accountId: string;
		snapshot: ComposerSnapshot;
		legacy: LegacyComposerDraft;
	}): DraftLoadResult {
		const records = readRecords();
		if (records == null) return { status: 'storage-error' };
		const currentLegacy = records[options.legacyKey];
		if (!isLegacyDraft(currentLegacy) || JSON.stringify(currentLegacy) !== JSON.stringify(options.legacy)) return { status: 'incompatible' };

		const draft = upgradeLegacyDraft(currentLegacy, options.accountId, options.snapshot);
		if (!putDraft(records, options.key, draft)) return { status: 'incompatible' };
		delete records[options.legacyKey];
		if (!persistRecords(records)) return { status: 'storage-error' };
		return { status: 'loaded', draft, migrated: true };
	}

	function save(key: string, accountId: string, snapshot: ComposerSnapshot, extras: DraftExtras): boolean {
		const records = readRecords();
		if (records == null || snapshot.context.accountId !== accountId) return false;
		const draft: ComposerDraftV1 = {
			version: COMPOSER_DRAFT_VERSION,
			accountId,
			updatedAt: new Date().toISOString(),
			snapshot,
			poll: extras.poll == null ? null : { ...extras.poll, choices: [...extras.poll.choices] },
			visibleUserIds: [...extras.visibleUserIds],
			reactionAcceptance: extras.reactionAcceptance,
			scheduledAt: extras.scheduledAt,
		};
		if (!putDraft(records, key, draft)) return false;
		return persistRecords(records);
	}

	function remove(key: string): boolean {
		const records = readRecords();
		if (records == null) return false;
		if (Object.hasOwn(records, key)) {
			delete records[key];
			return persistRecords(records);
		}
		return true;
	}

	return { load, adoptLegacy, save, remove };
}
