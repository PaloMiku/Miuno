/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as fs from 'node:fs';
import { version } from './version.mjs';

const __dirname = import.meta.dirname;

const packageJsonPath = __dirname + '/../package.json';

function build() {
	try {
		fs.mkdirSync(__dirname + '/../built', { recursive: true });
		fs.writeFileSync(__dirname + '/../built/meta.json', JSON.stringify({ version }), 'utf-8');
	} catch (e) {
		console.error(e);
	}
}

build();

if (process.argv.includes('--watch')) {
	fs.watch(packageJsonPath, (event, filename) => {
		console.log(`update ${filename} ...`);
		build();
	});
}
