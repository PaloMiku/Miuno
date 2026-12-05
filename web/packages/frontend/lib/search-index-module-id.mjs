// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * @param {string} id
 * @param {string} prefix
 * @param {string} suffix
 * @param {(filePath: string) => boolean} isTargetFile
 */
export function parseSearchIndexFileId(id, prefix, suffix, isTargetFile) {
	const noQuery = id.split('?')[0];
	if (!noQuery.startsWith(prefix) || !noQuery.endsWith(suffix)) return null;

	const filePath = noQuery.slice(prefix.length, -suffix.length);
	return isTargetFile(filePath) ? filePath : null;
}
