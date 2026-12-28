/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { Zip, ZipPassThrough } from 'fflate';

// ZIP32 字段中的哨兵值表示需要 ZIP64；当前格式不支持 ZIP64。
const ZIP64_SIZE = 0xffffffff;
const ZIP64_COUNT = 0xffff;

export type ArchiveEntryInput = { name: string; blob: Blob };

export class ArchiveLimitError extends Error {
	constructor() {
		super('History archive requires unsupported ZIP64 fields');
		this.name = 'ArchiveLimitError';
	}
}

const invalid = (): never => {
	throw new Error('Invalid history archive entry');
};

/** 与读取端保持相同路径规则，成品必须能再次导入。 */
const entryName = (name: string) => {
	const normalized = name.normalize('NFC');
	if (
		!normalized ||
    normalized.includes('\\') ||
    normalized.includes('\0') ||
    /^[A-Za-z]:/.test(normalized) ||
    normalized.split('/').some((part) => !part || part === '.' || part === '..')
	) {
		invalid();
	}
	const bytes = new TextEncoder().encode(normalized);
	if (bytes.length > 0xffff) {
		throw new ArchiveLimitError();
	}
	// 拒绝孤立代理项，避免编码时替换成 U+FFFD 后改变附件的关联路径。
	if (new TextDecoder().decode(bytes) !== normalized) {
		invalid();
	}
	return normalized;
};

/** STORE 流式写入；成品必须能再次导入。条目边生成边写入，不要求调用方先收集全部 Blob。 */
export const writeArchive = async (
	entries: Iterable<ArchiveEntryInput> | AsyncIterable<ArchiveEntryInput>,
): Promise<Blob> => {
	const names = new Set<string>();
	const chunks: Blob[] = [];
	let entryCount = 0;
	let size = 0;
	let completed = false;
	const zip = new Zip((error, chunk, final) => {
		if (error) {
			throw error;
		}
		size += chunk.byteLength;
		if (size >= ZIP64_SIZE) {
			throw new ArchiveLimitError();
		}
		chunks.push(new Blob([chunk]));
		completed = final;
	});
	try {
		for await (const { name, blob } of entries) {
			if (entryCount >= ZIP64_COUNT - 1) {
				throw new ArchiveLimitError();
			}
			const normalizedName = entryName(name);
			if (names.has(normalizedName)) {
				invalid();
			}
			names.add(normalizedName);
			if (blob.size >= ZIP64_SIZE) {
				throw new ArchiveLimitError();
			}
			entryCount++;
			const entry = new ZipPassThrough(normalizedName);
			entry.mtime = new Date(1980, 0, 1);
			zip.add(entry);
			const reader = blob.stream().getReader();
			let written = 0;
			try {
				while (true) {
					const { done, value } = await reader.read();
					if (done) {
						break;
					}
					written += value.byteLength;
					if (written > blob.size) {
						invalid();
					}
					entry.push(value);
				}
				if (written !== blob.size) {
					invalid();
				}
				entry.push(new Uint8Array(), true);
			} finally {
				await reader.cancel().catch(() => {});
				reader.releaseLock();
			}
		}
		zip.end();
		if (!completed) {
			invalid();
		}
		return new Blob(chunks, { type: 'application/zip' });
	} finally {
		zip.terminate();
	}
};
