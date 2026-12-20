/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

'use strict';

// ブロックの中に入れないと、定義した変数がブラウザのグローバルスコープに登録されてしまい邪魔なので
(async () => {
	const safeGet = (key) => {
		try {
			return localStorage.getItem(key);
		} catch {
			return null;
		}
	};
	const safeSet = (key, value) => {
		try {
			localStorage.setItem(key, value);
		} catch {
			// Ignore storage failures while booting.
		}
	};
	const safeParseJson = (raw) => {
		if (raw == null) return null;
		try {
			return JSON.parse(raw);
		} catch {
			return null;
		}
	};

	let renderedError = false;

	window.onerror = (e) => {
		console.error(e);
		renderError('SOMETHING_HAPPENED');
	};
	window.onunhandledrejection = (e) => {
		console.error(e);
		renderError('SOMETHING_HAPPENED_IN_PROMISE');
	};

	let forceError = safeGet('forceError');
	if (forceError != null) {
		renderError('FORCED_ERROR', 'This error is forced by having forceError in local storage.');
		return;
	}

	// パラメータに応じてsplashのスタイルを変更
	const params = new URLSearchParams(location.search);
	if (params.has('rounded') && params.get('rounded') === 'false') {
		document.documentElement.classList.add('norounded');
	}
	if (params.has('border') && params.get('border') === 'false') {
		document.documentElement.classList.add('noborder');
	}

	//#region Detect language & fetch translations
	const supportedLangs = LANGS;
	/** @type { string } */
	let lang = safeGet('lang');
	if (lang == null || !supportedLangs.includes(lang)) {
		if (supportedLangs.includes(navigator.language)) {
			lang = navigator.language;
		} else {
			lang = supportedLangs.find(x => x.split('-')[0] === navigator.language);

			// Fallback
			if (lang == null) lang = 'en-US';
		}
	}

	// for https://github.com/misskey-dev/misskey/issues/10202
	if (lang == null || lang.toString == null || lang.toString() === 'null') {
		console.error('invalid lang value detected!!!', typeof lang, lang);
		lang = 'en-US';
	}
	//#endregion

	//#region Splash progress
	const splashMessages = {
		'en-US': {
			start: 'Starting',
			resources: 'Loading interface resources',
			settings: 'Reading local settings',
			server: 'Connecting to server',
			session: 'Restoring account session',
			theme: 'Applying appearance settings',
			emojis: 'Loading custom emoji',
			interface: 'Preparing interface',
			mount: 'Finishing initialization',
			ready: 'Ready',
		},
		'ja-JP': {
			start: '起動中',
			resources: '画面リソースを読み込み中',
			settings: 'ローカル設定を読み込み中',
			server: 'サーバーに接続中',
			session: 'アカウントセッションを復元中',
			theme: '外観設定を適用中',
			emojis: 'カスタム絵文字を読み込み中',
			interface: '画面を準備中',
			mount: '初期化を完了中',
			ready: '完了',
		},
		'zh-CN': {
			start: '正在启动',
			resources: '正在加载界面资源',
			settings: '正在读取本地设置',
			server: '正在连接服务器',
			session: '正在恢复账号会话',
			theme: '正在应用外观设置',
			emojis: '正在加载自定义表情',
			interface: '正在准备界面',
			mount: '正在完成初始化',
			ready: '加载完成',
		},
		'zh-TW': {
			start: '正在啟動',
			resources: '正在載入介面資源',
			settings: '正在讀取本機設定',
			server: '正在連線伺服器',
			session: '正在恢復帳號工作階段',
			theme: '正在套用外觀設定',
			emojis: '正在載入自訂表情符號',
			interface: '正在準備介面',
			mount: '正在完成初始化',
			ready: '載入完成',
		},
	};
	const splashMessagesOfLang = splashMessages[lang] ?? splashMessages['en-US'];
	let splashProgress = 0;
	function updateSplashProgress(percent, stage) {
		const splash = document.getElementById('splash');
		if (!splash) return;
		const value = Math.max(splashProgress, Math.min(100, Math.round(percent)));
		splashProgress = value;
		const bar = document.getElementById('splashBar');
		const inner = document.getElementById('splashBarInner');
		if (bar) {
			bar.setAttribute('aria-valuenow', String(value));
		}
		if (inner) {
			inner.style.width = `${value}%`;
		}
		if (stage != null) {
			const text = splashMessagesOfLang[stage] ?? stage;
			const status = document.getElementById('splashStatus');
			if (status) {
				status.textContent = text;
			}
			if (bar) {
				bar.setAttribute('aria-valuetext', text);
			}
		}
	}
	window.__miunoSplashProgress = updateSplashProgress;
	const updateInitialSplash = () => updateSplashProgress(5, 'start');
	if (document.readyState === 'loading') {
		window.addEventListener('DOMContentLoaded', updateInitialSplash, { once: true });
	} else {
		updateInitialSplash();
	}
	//#endregion

	//#region Script
	async function importAppScript() {
		await import(CLIENT_ENTRY ? `/embed_vite/${CLIENT_ENTRY.replace('scripts', lang)}` : '/embed_vite/src/boot.ts')
			.catch(async e => {
				console.error(e);
				renderError('APP_IMPORT');
			});
	}

	// タイミングによっては、この時点でDOMの構築が済んでいる場合とそうでない場合とがある
	if (document.readyState !== 'loading') {
		importAppScript();
	} else {
		window.addEventListener('DOMContentLoaded', () => {
			importAppScript();
		});
	}

	safeSet('lang', lang);
	//#endregion

	async function renderError(code, detail) {
		if (renderedError) return;
		renderedError = true;

		// Cannot set property 'innerHTML' of null を回避
		if (document.readyState === 'loading') {
			await new Promise(resolve => window.addEventListener('DOMContentLoaded', resolve));
		}

		let messages = null;
		const bootloaderLocales = safeGet('bootloaderLocales');
		if (bootloaderLocales) {
			messages = safeParseJson(bootloaderLocales);
		}
		if (!messages) {
			// older version does not store bootloaderLocales, stores locale as a whole
			const legacyLocale = safeGet('locale');
			if (legacyLocale) {
				const parsed = safeParseJson(legacyLocale);
				if (parsed != null && typeof parsed === 'object') {
					messages = {
						...(parsed._bootErrors ?? {}),
						reload: parsed.reload,
					};
				}
			}
		}
		if (!messages) messages = {};

		const title = messages.title || 'Failed to initialize Miuno';
		const reload = messages.reload || 'Reload';
		const errorCodeLabel = messages.errorCode || 'Error Code';
		const copyLabel = messages.copyErrorInfo || 'Copy error details';
		const copiedLabel = messages.copied || 'Copied';
		const detailText = detail || '';
		const diagnosticText = [`Error Code: ${code}`, detailText ? `Details: ${detailText}` : null, `Location: ${location.href}`].filter(Boolean).join('\n');

		const query = new URLSearchParams(location.search);
		const colorMode = query.get('colorMode');
		const dark = colorMode === 'dark' || (colorMode !== 'light' && window.matchMedia('(prefers-color-scheme: dark)').matches);
		document.documentElement.dataset.miColorMode = dark ? 'dark' : 'light';

		document.body.innerHTML = `<main role="alert">
			<h1 id="miEmbedErrorTitle"></h1>
			<p id="miEmbedErrorDetail"></p>
			<p><span id="miEmbedErrorCodeLabel"></span> · <code id="miEmbedErrorCode"></code></p>
			<div class="actions">
				<button type="button" id="miEmbedReload"><span id="miEmbedReloadLabel"></span></button>
				<button type="button" id="miEmbedCopy"><span id="miEmbedCopyLabel"></span></button>
			</div>
		</main>`;

		document.getElementById('miEmbedErrorTitle').textContent = title;
		document.getElementById('miEmbedErrorDetail').textContent = detailText;
		document.getElementById('miEmbedErrorCodeLabel').textContent = errorCodeLabel;
		document.getElementById('miEmbedErrorCode').textContent = code;
		document.getElementById('miEmbedReloadLabel').textContent = reload;
		const copyButtonLabel = document.getElementById('miEmbedCopyLabel');
		copyButtonLabel.textContent = copyLabel;
		document.getElementById('miEmbedReload').addEventListener('click', () => location.reload());
		document.getElementById('miEmbedCopy').addEventListener('click', async () => {
			try {
				await navigator.clipboard.writeText(diagnosticText);
			} catch {
				const textarea = document.createElement('textarea');
				textarea.value = diagnosticText;
				textarea.style.position = 'fixed';
				textarea.style.opacity = '0';
				document.body.appendChild(textarea);
				textarea.select();
				try { document.execCommand('copy'); } catch {}
				textarea.remove();
			}
			copyButtonLabel.textContent = copiedLabel;
			setTimeout(() => { copyButtonLabel.textContent = copyLabel; }, 2000);
		});

		const style = document.createElement('style');
		style.textContent = `
			:root {
				--bg: #fafafa;
				--fg: #343438;
				--accent: #684bc4;
				--on-accent: white;
			}
			:root[data-mi-color-mode="dark"] {
				--bg: #1c1c20;
				--fg: #ededee;
				--accent: #b5a0ff;
				--on-accent: #211c30;
			}
			html, body {
				margin: 0;
				padding: 0;
			}
			body {
				background: var(--MI_THEME-bg, var(--bg));
				color: var(--MI_THEME-fg, var(--fg));
				font: 15px/1.65 system-ui, sans-serif;
			}
			main {
				box-sizing: border-box;
				width: min(100%, 32rem);
				min-height: 100vh;
				min-height: 100dvh;
				margin: auto;
				padding: 20px;
				display: flex;
				flex-direction: column;
				justify-content: center;
				align-items: flex-start;
				overflow-wrap: anywhere;
			}
			h1 {
				margin: 0;
				font-size: 1.2em;
				line-height: 1.4;
			}
			p {
				margin: 10px 0 0;
				opacity: 0.8;
			}
			button {
				border: 0;
				border-radius: 8px;
				padding: 8px 22px;
				font: inherit;
				font-weight: 600;
				background: var(--MI_THEME-accent, var(--accent));
				color: var(--MI_THEME-fgOnAccent, var(--on-accent));
				cursor: pointer;
			}
			button:hover { filter: brightness(1.1); }
			#misskey_app, #splash { display: none !important; }
			p:empty { display: none; }
			.actions {
				display: flex;
				flex-wrap: wrap;
				gap: 8px 16px;
				margin-top: 18px;
			}
			#miEmbedCopy {
				background: none;
				color: var(--accent);
				padding-inline: 0;
			}
		`;
		document.head.appendChild(style);
	}
})();
