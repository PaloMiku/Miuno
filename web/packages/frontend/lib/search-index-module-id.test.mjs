// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { parseSearchIndexFileId } from './search-index-module-id.mjs';

test('parses cache-busted search index modules used by Vite HMR', () => {
	const prefix = 'search-index-individual:';
	const suffix = '.ts';
	const targetPath = '/repo/src/pages/admin/object-storage.vue';
	const id = `${prefix}${targetPath}${suffix}`;
	const isTargetFile = filePath => filePath === targetPath;

	assert.equal(parseSearchIndexFileId(id, prefix, suffix, isTargetFile), targetPath);
	assert.equal(parseSearchIndexFileId(`${id}?t=1796271261285`, prefix, suffix, isTargetFile), targetPath);
	assert.equal(parseSearchIndexFileId(`${id}?t=1796271261285&import`, prefix, suffix, isTargetFile), targetPath);
	assert.equal(parseSearchIndexFileId(`${prefix}/repo/src/other.vue${suffix}`, prefix, suffix, isTargetFile), null);
});
