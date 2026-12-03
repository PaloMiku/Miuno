/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import path from 'node:path';
import locales from 'i18n';
import type { Plugin } from 'vite';
import { version } from '../../../scripts/version.mjs';

const frontendLocalesDir = path.resolve(__dirname, '../../../built/_frontend_dist_/locales');

/**
 * 外部ファイルを監視し、必要に応じてwebSocketでメッセージを送るViteプラグイン
 */
export default function pluginWatchLocales(): Plugin {
	return {
		name: 'watch-locales',

		configureServer(server) {
			const localeJsonPaths = new Map(Object.keys(locales).map(locale => [
				path.resolve(frontendLocalesDir, `${locale}.${version}.json`),
				locale,
			]));

			// i18n build が翻訳JSONを書き終えてからブラウザーに再読み込みを通知する。
			server.watcher.add([...localeJsonPaths.keys()]);

			const notifyLocaleUpdate = (filePath: string) => {
				const locale = localeJsonPaths.get(path.resolve(filePath));
				if (locale == null) return;

				server.ws.send({
					type: 'custom',
					event: 'locale-update',
					data: locale,
				});
			};

			server.watcher.on('add', notifyLocaleUpdate);
			server.watcher.on('change', notifyLocaleUpdate);
		},
	};
}
