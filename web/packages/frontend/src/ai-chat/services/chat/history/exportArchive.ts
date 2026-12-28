/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as db from '../db.js';
import { EXPORT_FORMAT_VERSION } from './format.js';
import { INDEX_PATH, MANIFEST_PATH, imagePath, sessionPath } from './paths.js';
import { toIndexEntry, toSessionFile } from './toArchive.js';
import { writeArchive } from './zipWriter.js';
import type { ArchiveEntryInput } from './zipWriter.js';
import type { Manifest, SessionIndexEntry } from './format.js';
import type { Session } from '../types.js';

const json = (value: unknown) => new Blob([JSON.stringify(value)], { type: 'application/json' });

/**
 * 按导出格式生成 ZIP：manifest → 每个会话 JSON 及其图片 → index。没有账号信息，不写 user.json。
 * 只写出本地有原件的图片，每个会话目录各写一份；其他附件只有元数据。
 * 边遍历会话、边读取原件并交给流式写入器，不把全部会话和图片 Blob 同时留在内存。
 */
export const exportArchive = async (
	sessions: Iterable<Session> | AsyncIterable<Session>,
): Promise<Blob> => {
	const manifest: Manifest = { export_format_version: EXPORT_FORMAT_VERSION };
	const index: SessionIndexEntry[] = [];

	async function* archiveEntries(): AsyncGenerator<ArchiveEntryInput> {
		yield { name: MANIFEST_PATH, blob: json(manifest) };
		for await (const session of sessions) {
			const originals = new Map<string, Blob | null>();
			for (const message of session.messages) {
				if (message.role !== 'user') continue;
				for (const file of message.files) {
					if (!file.isImage || originals.has(file.id)) continue;
					originals.set(file.id, (await db.loadFile(file.id)) ?? null);
				}
			}
			const images = new Map<string, Blob>();
			const data = toSessionFile(session, ({ id, name, isImage }) => {
				const blob = originals.get(id);
				if (!blob || !isImage) {
					return null;
				}
				const path = imagePath(session.id, id, name);
				images.set(path, blob);
				return path;
			});
			yield { name: sessionPath(session.id), blob: json(data) };
			for (const [name, blob] of images) {
				yield { name, blob };
			}
			index.push(toIndexEntry(data));
		}
		yield { name: INDEX_PATH, blob: json(index) };
	}

	return writeArchive(archiveEntries());
};
