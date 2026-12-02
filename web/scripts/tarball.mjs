/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { promises as fsp } from 'node:fs';
import { mkdir } from 'node:fs/promises';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import walk from 'ignore-walk';
import { create as createTar } from 'tar';
import meta from '../package.json' with { type: 'json' };

const cwd = fileURLToPath(new URL('..', import.meta.url));
const ignore = [
	'**/.git/**/*',
	'**/*ignore',
	'**/.gitmodules',
	// Exclude files you don't want to include in the tarball here
];

export async function buildTarball(root = cwd) {
	const output = resolve(root, 'built', 'tarball', `misskey-${meta.version}.tar.gz`);
	const patterns = await walk({ path: root, ignoreFiles: ['.gitignore'] });
	const entries = [];

	for await (const entry of fsp.glob(patterns, { cwd: root, ignore, dot: true })) {
		entries.push(entry);
	}

	await mkdir(resolve(root, 'built', 'tarball'), { recursive: true });
	await createTar({ cwd: root, gzip: true, file: output }, entries);
}
