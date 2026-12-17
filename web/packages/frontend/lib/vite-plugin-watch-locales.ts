/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import path from 'node:path';
import locales, { writeFrontendLocalesJson } from 'i18n';
import type { Plugin } from 'vite';
import { version } from '../../../scripts/version.mjs';

const frontendLocalesDir = path.resolve(__dirname, '../../../built/_frontend_dist_/locales');
const localesSourceDir = path.resolve(__dirname, '../../../locales');

/**
 * 翻訳 YAML を監視し、開発用の locale JSON を更新してブラウザーに再読み込みを通知する Vite プラグイン
 */
export default function pluginWatchLocales(): Plugin {
	return {
		name: 'watch-locales',

		configureServer(server) {
			const localeNames = Object.keys(locales);
			const sourcePaths = new Set(localeNames.map(locale => path.resolve(localesSourceDir, `${locale}.yml`)));
			let timer: ReturnType<typeof setTimeout> | null = null;
			let queue = Promise.resolve();

			const logError = (error: unknown) => {
				server.config.logger.error(`[watch-locales] ${error instanceof Error ? error.message : String(error)}`);
			};

			const refresh = async () => {
				await writeFrontendLocalesJson(frontendLocalesDir, version, localesSourceDir);
				for (const locale of localeNames) {
					server.ws.send({
						type: 'custom',
						event: 'locale-update',
						data: locale,
					});
				}
			};

			const schedule = () => {
				if (timer != null) clearTimeout(timer);
				timer = setTimeout(() => {
					timer = null;
					queue = queue.then(refresh).catch(logError);
				}, 100);
			};

			const onChange = (filePath: string) => {
				if (sourcePaths.has(path.resolve(filePath))) schedule();
			};

			server.watcher.add([...sourcePaths]);
			server.watcher.on('add', onChange);
			server.watcher.on('change', onChange);

			queue = queue.then(refresh).catch(logError);
		},
	};
}
