/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import { mkdtemp, mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { list } from 'tar';
import { buildTarball } from './tarball.mjs';

const version = JSON.parse(await readFile(new URL('../package.json', import.meta.url), 'utf8')).version;

test('buildTarball writes a readable gzip archive with repository ignore rules', async () => {
	const root = await mkdtemp(join(tmpdir(), 'miuno-tarball-'));
	try {
		await mkdir(join(root, 'nested'), { recursive: true });
		await writeFile(join(root, 'package.json'), JSON.stringify({ version }));
		await writeFile(join(root, '.gitignore'), 'ignored.txt\nnested/skip.txt\n');
		await writeFile(join(root, 'visible.txt'), 'visible content\n');
		await writeFile(join(root, '.hidden'), 'hidden content\n');
		await writeFile(join(root, 'ignored.txt'), 'ignored content\n');
		await writeFile(join(root, 'nested', 'keep.txt'), 'nested content\n');
		await writeFile(join(root, 'nested', 'skip.txt'), 'ignored nested content\n');

		await buildTarball(root);

		const archive = join(root, 'built', 'tarball', `misskey-${version}.tar.gz`);
		const bytes = await readFile(archive);
		assert.deepEqual(bytes.subarray(0, 2), Buffer.from([0x1f, 0x8b]));

		const entries = [];
		await list({ file: archive, onentry: entry => entries.push(entry.path) });
		assert.ok(entries.includes('visible.txt'));
		assert.ok(entries.includes('.hidden'));
		assert.ok(entries.includes('nested/keep.txt'));
		assert.ok(!entries.includes('ignored.txt'));
		assert.ok(!entries.includes('nested/skip.txt'));
	} finally {
		await rm(root, { recursive: true, force: true });
	}
});
