/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { $i } from '@/i.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { MAX_POSITION } from './reader.js';
import type { ReaderAnchor } from './reader.js';

const scope = ['client', 'driveNovels'];
const folderKey = 'folder';
const progressKeyPrefix = 'progress:';
const folderStoragePrefix = 'miux:novels:drive-folder:';
const progressStoragePrefix = 'miux:novels:drive:progress:';
const PROGRESS_SAVE_DEBOUNCE_MS = 1500;

export type DriveFolderState = {
	folderId: string | null;
	updatedAt: number;
};

export type DriveProgressState = {
	chapterId: string;
	chapterTitle: string;
	index: number;
	position: number;
	anchor: ReaderAnchor | null;
	updatedAt: number;
};

export type DriveProgress = Omit<DriveProgressState, 'updatedAt'>;

export type DriveSyncResult = {
	ok: boolean;
	folder: DriveFolderState | null;
	progressChanged: boolean;
};

type PendingProgressWrite = {
	accountId: string;
	fileId: string;
	record: DriveProgressState;
	timer: number | null;
};

const pendingProgressWrites = new Map<string, PendingProgressWrite>();

function folderStorageKey(accountId: string): string {
	return folderStoragePrefix + accountId;
}

function progressStorageKey(fileId: string, accountId: string | null): string {
	return `${progressStoragePrefix}${accountId ?? 'guest'}:${fileId}`;
}

function progressCloudKey(fileId: string): string {
	return progressKeyPrefix + fileId;
}

function cloudToken(accountId: string): string | null {
	return $i?.id === accountId ? $i.token : null;
}

function nextUpdatedAt(previous: number): number {
	return Math.max(Date.now(), previous + 1);
}

function isNoSuchKey(error: unknown): boolean {
	return typeof error === 'object' && error != null && (error as { code?: unknown }).code === 'NO_SUCH_KEY';
}

function parseAnchor(value: unknown): ReaderAnchor | null {
	if (typeof value !== 'object' || value == null || Array.isArray(value)) return null;
	const anchor = value as Record<string, unknown>;
	if (typeof anchor.paragraph !== 'number' || !Number.isInteger(anchor.paragraph) || typeof anchor.offset !== 'number' || !Number.isFinite(anchor.offset)) return null;
	return { paragraph: anchor.paragraph, offset: anchor.offset };
}

function parseFolder(value: unknown): DriveFolderState | null {
	if (typeof value !== 'object' || value == null || Array.isArray(value)) return null;
	const record = value as Record<string, unknown>;
	if (typeof record.folderId !== 'string' && record.folderId !== null) return null;
	if (typeof record.updatedAt !== 'number' || !Number.isFinite(record.updatedAt) || record.updatedAt < 0) return null;
	return { folderId: record.folderId, updatedAt: record.updatedAt };
}

function parseProgress(value: unknown): DriveProgressState | null {
	if (typeof value !== 'object' || value == null || Array.isArray(value)) return null;
	const record = value as Record<string, unknown>;
	const chapterId = typeof record.chapterId === 'string' ? record.chapterId : '';
	const index = typeof record.index === 'number' && Number.isInteger(record.index) ? record.index : -1;
	if (chapterId === '' && index < 0) return null;
	const chapterTitle = typeof record.chapterTitle === 'string' ? record.chapterTitle : '';
	const position = typeof record.position === 'number' && Number.isInteger(record.position) && record.position >= 0 && record.position <= MAX_POSITION
		? record.position
		: 0;
	const updatedAt = typeof record.updatedAt === 'number' && Number.isFinite(record.updatedAt) && record.updatedAt >= 0
		? record.updatedAt
		: 0;
	return {
		chapterId,
		chapterTitle,
		index,
		position,
		anchor: parseAnchor(record.anchor),
		updatedAt,
	};
}

function writeLocalDriveFolder(accountId: string, record: DriveFolderState): void {
	try {
		localStorage.setItem(folderStorageKey(accountId), JSON.stringify(record));
	} catch {
		// Storage may be unavailable.
	}
}

export function readLocalDriveFolder(accountId: string): DriveFolderState | null {
	try {
		const raw = localStorage.getItem(folderStorageKey(accountId));
		if (raw == null || raw === '') return null;
		if (!raw.startsWith('{')) return { folderId: raw, updatedAt: 0 };
		return parseFolder(JSON.parse(raw));
	} catch {
		return null;
	}
}

export function removeLocalDriveFolder(accountId: string): void {
	try {
		localStorage.removeItem(folderStorageKey(accountId));
	} catch {
		// Storage may be unavailable.
	}
}

export function writeLocalDriveProgress(fileId: string, accountId: string | null, record: DriveProgressState): void {
	try {
		localStorage.setItem(progressStorageKey(fileId, accountId), JSON.stringify(record));
	} catch {
		// Storage may be unavailable.
	}
}

export function readLocalDriveProgress(fileId: string, accountId: string | null): DriveProgressState | null {
	try {
		const raw = localStorage.getItem(progressStorageKey(fileId, accountId));
		return raw == null ? null : parseProgress(JSON.parse(raw));
	} catch {
		return null;
	}
}

function localProgressFileIds(accountId: string): string[] {
	const prefix = `${progressStoragePrefix}${accountId}:`;
	const ids: string[] = [];
	try {
		for (let index = 0; index < localStorage.length; index++) {
			const key = localStorage.key(index);
			if (key?.startsWith(prefix)) ids.push(key.slice(prefix.length));
		}
	} catch {
		// Storage may be unavailable.
	}
	return ids;
}

async function getRegistryValue(accountId: string, key: string, signal?: AbortSignal): Promise<unknown> {
	const token = cloudToken(accountId);
	if (token == null) throw new Error('Account changed.');
	try {
		return await misskeyApi('i/registry/get', { scope, key }, token, signal);
	} catch (error) {
		if (isNoSuchKey(error)) return undefined;
		throw error;
	}
}

async function getAllRegistryValues(accountId: string, signal?: AbortSignal): Promise<Record<string, unknown>> {
	const token = cloudToken(accountId);
	if (token == null) throw new Error('Account changed.');
	return await misskeyApi('i/registry/get-all', { scope }, token, signal) as Record<string, unknown>;
}

async function setRegistryValue(accountId: string, key: string, value: DriveFolderState | DriveProgressState): Promise<void> {
	const token = cloudToken(accountId);
	if (token == null) return;
	await misskeyApi('i/registry/set', { scope, key, value }, token);
}

function writeCloudFolder(accountId: string, record: DriveFolderState): void {
	void setRegistryValue(accountId, folderKey, record).catch(() => undefined);
}

function mergeDriveFolder(accountId: string, local: DriveFolderState | null, cloud: DriveFolderState | null): DriveFolderState | null {
	if (cloud && (!local || cloud.updatedAt > local.updatedAt)) {
		writeLocalDriveFolder(accountId, cloud);
		return cloud;
	}
	if (local && (!cloud || local.updatedAt > cloud.updatedAt)) {
		const next = local.updatedAt > 0 ? local : { ...local, updatedAt: nextUpdatedAt(0) };
		if (next !== local) writeLocalDriveFolder(accountId, next);
		writeCloudFolder(accountId, next);
		return next;
	}
	return local ?? cloud;
}

export function saveDriveFolder(accountId: string, folderId: string | null): void {
	const local = readLocalDriveFolder(accountId);
	const record: DriveFolderState = { folderId, updatedAt: nextUpdatedAt(local?.updatedAt ?? 0) };
	writeLocalDriveFolder(accountId, record);
	writeCloudFolder(accountId, record);
}

export function clearDriveFolder(accountId: string): void {
	saveDriveFolder(accountId, null);
}

function writeCloudProgress(accountId: string, fileId: string, record: DriveProgressState): void {
	if ($i?.id !== accountId) return;
	void setRegistryValue(accountId, progressCloudKey(fileId), record).catch(() => undefined);
}

function mergeDriveProgress(fileId: string, accountId: string, local: DriveProgressState | null, cloud: DriveProgressState | null): DriveProgressState | null {
	if (cloud && (!local || cloud.updatedAt > local.updatedAt)) {
		writeLocalDriveProgress(fileId, accountId, cloud);
		return cloud;
	}
	if (local && (!cloud || local.updatedAt > cloud.updatedAt)) {
		const next = local.updatedAt > 0 ? local : { ...local, updatedAt: nextUpdatedAt(0) };
		if (next !== local) writeLocalDriveProgress(fileId, accountId, next);
		writeCloudProgress(accountId, fileId, next);
		return next;
	}
	return local ?? cloud;
}

function pendingProgressKey(accountId: string, fileId: string): string {
	return `${accountId}\u0000${fileId}`;
}

function flushPendingProgressWrite(key: string): void {
	const pending = pendingProgressWrites.get(key);
	if (!pending) return;
	pendingProgressWrites.delete(key);
	if (pending.timer != null) window.clearTimeout(pending.timer);
	writeCloudProgress(pending.accountId, pending.fileId, pending.record);
}

export function flushDriveProgressSync(): void {
	for (const key of [...pendingProgressWrites.keys()]) flushPendingProgressWrite(key);
}

function queueCloudProgressWrite(accountId: string, fileId: string, record: DriveProgressState, immediate: boolean): void {
	const key = pendingProgressKey(accountId, fileId);
	const existing = pendingProgressWrites.get(key);
	if (existing?.timer != null) window.clearTimeout(existing.timer);
	if (immediate) {
		pendingProgressWrites.delete(key);
		writeCloudProgress(accountId, fileId, record);
		return;
	}
	const timer = window.setTimeout(() => flushPendingProgressWrite(key), PROGRESS_SAVE_DEBOUNCE_MS);
	pendingProgressWrites.set(key, { accountId, fileId, record, timer });
}

export function saveDriveProgress(fileId: string, accountId: string | null, progress: DriveProgress, force = false): void {
	const local = readLocalDriveProgress(fileId, accountId);
	const record: DriveProgressState = { ...progress, updatedAt: nextUpdatedAt(local?.updatedAt ?? 0) };
	writeLocalDriveProgress(fileId, accountId, record);
	if (accountId != null) queueCloudProgressWrite(accountId, fileId, record, force);
}

export async function syncDriveProgress(fileId: string, accountId: string, signal?: AbortSignal): Promise<DriveProgressState | null> {
	const local = readLocalDriveProgress(fileId, accountId);
	let cloud: DriveProgressState | null = null;
	try {
		cloud = parseProgress(await getRegistryValue(accountId, progressCloudKey(fileId), signal));
	} catch {
		return local;
	}
	return mergeDriveProgress(fileId, accountId, local, cloud);
}

export async function syncAllDriveState(accountId: string, signal?: AbortSignal): Promise<DriveSyncResult> {
	let entries: Record<string, unknown>;
	try {
		entries = await getAllRegistryValues(accountId, signal);
	} catch {
		return { ok: false, folder: readLocalDriveFolder(accountId), progressChanged: false };
	}
	const localFolder = readLocalDriveFolder(accountId);
	const folder = mergeDriveFolder(accountId, localFolder, parseFolder(entries[folderKey]));
	let progressChanged = false;
	const cloudFileIds = new Set<string>();
	for (const [key, value] of Object.entries(entries)) {
		if (!key.startsWith(progressKeyPrefix)) continue;
		const fileId = key.slice(progressKeyPrefix.length);
		if (!fileId) continue;
		cloudFileIds.add(fileId);
		const cloud = parseProgress(value);
		if (!cloud) continue;
		const local = readLocalDriveProgress(fileId, accountId);
		const merged = mergeDriveProgress(fileId, accountId, local, cloud);
		if (merged && (!local || cloud.updatedAt > local.updatedAt)) progressChanged = true;
	}
	for (const fileId of localProgressFileIds(accountId)) {
		if (cloudFileIds.has(fileId)) continue;
		const local = readLocalDriveProgress(fileId, accountId);
		if (local) mergeDriveProgress(fileId, accountId, local, null);
	}
	return { ok: true, folder, progressChanged };
}
