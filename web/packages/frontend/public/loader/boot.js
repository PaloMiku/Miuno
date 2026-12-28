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
	const renderedErrors = [];

	window.onerror = (e) => {
		console.error(e);
		renderError('SOMETHING_HAPPENED', e);
	};
	window.onunhandledrejection = (e) => {
		console.error(e);
		renderError('SOMETHING_HAPPENED_IN_PROMISE', e.reason || e);
	};

	let forceError = safeGet('forceError');
	if (forceError != null) {
		renderError('FORCED_ERROR', 'This error is forced by having forceError in local storage.');
		return;
	}

	//#region Detect language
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

	safeSet('lang', lang);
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
	const scriptUrl = file => `/vite/${file.replace(/^scripts\//, lang + '/')}`;

	// 言語が確定次第、DOMContentLoaded を待つ間に起動に必要なモジュールを取得しておく
	const files = [];

	if (CLIENT_ENTRY) {
		files.push(CLIENT_ENTRY);
	}

	// バージョン更新直後などにこの変数が定義されていない可能性があるため、
	// 存在チェックを入れる（CLIENT_MODULE_PRELOADS が無くても起動自体はできる）
	if (typeof CLIENT_MODULE_PRELOADS !== 'undefined' && Array.isArray(CLIENT_MODULE_PRELOADS)) {
		files.push(...CLIENT_MODULE_PRELOADS);
	}

	for (const file of files) {
		const link = document.createElement('link');
		link.rel = 'modulepreload';
		link.href = scriptUrl(file);
		document.head.appendChild(link);
	}

	const retryKey = 'miuno:appImportRetried';
	const entry = CLIENT_ENTRY ? scriptUrl(CLIENT_ENTRY) : '/vite/src/_boot_.ts';
	async function importAppScript() {
		try {
			await import(entry);
		} catch (e) {
			console.error(e);
			// Reload once with a fresh module map and the current entry after a deployment.
			if (CLIENT_ENTRY && e instanceof TypeError && navigator.onLine) {
				try {
					if (!sessionStorage.getItem(retryKey)) {
						sessionStorage.setItem(retryKey, '1');
						window.location.reload();
						return;
					}
				} catch {
					// Without a persistent retry guard, show the error immediately.
				}
			}
			renderError('APP_IMPORT', e);
			return;
		}
		try {
			sessionStorage.removeItem(retryKey);
		} catch {
			// Storage may be unavailable.
		}
	}

	// タイミングによっては、この時点でDOMの構築が済んでいる場合とそうでない場合とがある
	if (document.readyState !== 'loading') {
		importAppScript();
	} else {
		window.addEventListener('DOMContentLoaded', () => {
			importAppScript();
		});
	}
	//#endregion

	let isSafeMode = (safeGet('isSafeMode') === 'true');

	if (!isSafeMode) {
		const urlParams = new URLSearchParams(window.location.search);

		if (urlParams.has('safemode') && urlParams.get('safemode') === 'true') {
			safeSet('isSafeMode', 'true');
			isSafeMode = true;
		}
	}

	//#region Theme
	if (!isSafeMode) {
		const theme = safeParseJson(safeGet('theme'));
		if (theme != null && typeof theme === 'object') {
			document.documentElement.dataset.splash = safeGet('themeSplash') ?? 'plain';
			for (const [k, v] of Object.entries(theme)) {
				if (v == null) continue;
				document.documentElement.style.setProperty(`--MI_THEME-${k}`, v.toString());

				// HTMLの theme-color 適用
				if (k === 'htmlThemeColor') {
					for (const tag of document.head.children) {
						if (tag.tagName === 'META' && tag.getAttribute('name') === 'theme-color') {
							tag.setAttribute('content', v);
							break;
						}
					}
				}
			}
		}
	}

	const colorScheme = safeGet('colorScheme');
	if (colorScheme) {
		document.documentElement.style.setProperty('color-scheme', colorScheme);
	}
	//#endregion

	const fontSize = safeGet('fontSize');
	if (fontSize) {
		document.documentElement.classList.add('f-' + fontSize);
	}

	const useSystemFont = safeGet('useSystemFont');
	if (useSystemFont) {
		document.documentElement.classList.add('useSystemFont');
	}

	const fontFamily = safeGet('fontFamily');
	if (fontFamily) {
		document.documentElement.style.setProperty('--MI-font-family-user', fontFamily);
	}

	const monospaceFont = safeGet('monospaceFont');
	if (monospaceFont) {
		document.documentElement.style.setProperty('--MI-font-monospace-user', monospaceFont);
	}

	if (!isSafeMode) {
		const customCss = safeGet('customCss');
		if (customCss && customCss.length > 0) {
			const style = document.createElement('style');
			style.innerHTML = customCss;
			document.head.appendChild(style);
		}
	}

	function applyStoredThemeForError() {
		if (safeGet('isSafeMode') === 'true') return;

		const theme = safeParseJson(safeGet('theme'));
		if (theme != null && typeof theme === 'object') {
			for (const [k, v] of Object.entries(theme)) {
				if (v == null) continue;
				document.documentElement.style.setProperty(`--MI_THEME-${k}`, v.toString());

				if (k === 'htmlThemeColor') {
					for (const tag of document.head.children) {
						if (tag.tagName === 'META' && tag.getAttribute('name') === 'theme-color') {
							tag.setAttribute('content', v.toString());
							break;
						}
					}
				}
			}
		}

		const colorScheme = safeGet('colorScheme');
		if (colorScheme) {
			document.documentElement.style.setProperty('color-scheme', colorScheme);
		}
	}

	function stringifyErrorDetails(details) {
		if (details == null) return '';
		if (details instanceof Error) return details.stack || details.message || String(details);
		if (typeof details === 'string') return details;
		if (typeof details === 'object') {
			try {
				return JSON.stringify(details, null, 2);
			} catch {
				// Fall through to a best-effort conversion.
			}
		}
		try {
			return String(details);
		} catch {
			return '[unserializable error details]';
		}
	}

	function buildDiagnosticText(code, details) {
		const lines = [
			`Error code: ${code}`,
			`Time: ${new Date().toISOString()}`,
			`URL: ${window.location.href}`,
			`User agent: ${navigator.userAgent}`,
		];
		if (typeof VERSION !== 'undefined' && VERSION) lines.push(`Version: ${VERSION}`);
		if (code === 'APP_IMPORT') {
			lines.push(`Entry: ${entry}`, `Online: ${navigator.onLine}`);
		}
		const body = stringifyErrorDetails(details);
		if (body) lines.push('', body);
		return lines.join('\n');
	}

	async function copyTextToClipboard(text) {
		if (navigator.clipboard?.writeText) {
			try {
				await navigator.clipboard.writeText(text);
				return true;
			} catch {
				// Use the legacy fallback below.
			}
		}

		try {
			const textarea = document.createElement('textarea');
			textarea.value = text;
			textarea.setAttribute('readonly', '');
			textarea.style.position = 'fixed';
			textarea.style.opacity = '0';
			textarea.style.pointerEvents = 'none';
			document.body.appendChild(textarea);
			textarea.select();
			const ok = document.execCommand('copy');
			textarea.remove();
			return ok;
		} catch {
			return false;
		}
	}

	async function renderError(code, details) {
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
			// older version of misskey does not store bootloaderLocales, stores locale as a whole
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

		messages = Object.assign({
			title: 'Failed to load Miuno',
			serverError: 'If the problem persists after waiting a moment and reloading, please contact the server administrator with the error details below.',
			solution: 'The following may solve the problem.',
			solution1: 'Update your browser and OS to the latest version',
			solution2: 'Disable ad blocker',
			solution3: 'Clear the browser cache',
			solution4: 'Set the dom.webaudio.enabled to true for Tor Browser',
			otherOption: 'Other options',
			otherOption1: 'Delete client settings and cache',
			otherOption1Description: 'Reset local client settings and cached data on this device.',
			otherOption2: 'Start the simple client',
			otherOption2Description: 'Open the lightweight interface without the full client.',
			otherOption3: 'Launch the repair tool',
			otherOption3Description: 'Open the built-in diagnostics and repair tools.',
			otherOption4: 'Launch Miuno in safe mode',
			otherOption4Description: 'Start with local settings and customizations disabled.',
			errorCode: 'Error code',
			details: 'Error details',
			copyErrorInfo: 'Copy error details',
			copied: 'Copied',
			reload: 'Reload',
		}, messages);

		renderedErrors.push({ code, diagnostic: buildDiagnosticText(code, details) });

		let detailsPre = document.getElementById('miErrorDetailsText');
		if (!detailsPre) {
			applyStoredThemeForError();

			const safeModeUrl = new URL(window.location.href);
			safeModeUrl.searchParams.set('safemode', 'true');

			document.body.innerHTML = `
			<main role="alert">
				<h1 id="miErrorTitle"></h1>
				<p id="miErrorDescription"></p>
				<button type="button" id="miErrorReload"><span id="miErrorReloadLabel"></span></button>
				<details>
					<summary id="miErrorSolutionsTitle"></summary>
					<ul>
						<li id="miErrorSolution1"></li>
						<li id="miErrorSolution2"></li>
						<li id="miErrorSolution3"></li>
						<li id="miErrorSolution4"></li>
					</ul>
				</details>
				<details>
					<summary id="miErrorOtherLabel"></summary>
					<a id="miErrorSafeMode" href="#">
						<span id="miErrorOption4Title"></span>
						<small id="miErrorOption4Desc"></small>
					</a>
					<a href="/flush">
						<span id="miErrorOption1Title"></span>
						<small id="miErrorOption1Desc"></small>
					</a>
					<a href="/cli">
						<span id="miErrorOption2Title"></span>
						<small id="miErrorOption2Desc"></small>
					</a>
					<a href="/bios">
						<span id="miErrorOption3Title"></span>
						<small id="miErrorOption3Desc"></small>
					</a>
				</details>
				<details>
					<summary><span id="miErrorDetailsLabel"></span> · <code id="miErrorCode"></code></summary>
					<pre id="miErrorDetailsText"></pre>
					<button type="button" id="miErrorCopy"><span id="miErrorCopyLabel"></span></button>
				</details>
			</main>`;

			const setText = (id, value) => {
				const element = document.getElementById(id);
				if (element) element.textContent = value ?? '';
			};

			setText('miErrorTitle', messages.title);
			setText('miErrorDescription', messages.serverError);
			setText('miErrorReloadLabel', messages.reload);
			setText('miErrorSolutionsTitle', messages.solution);
			setText('miErrorSolution1', messages.solution1);
			setText('miErrorSolution2', messages.solution2);
			setText('miErrorSolution3', messages.solution3);
			setText('miErrorSolution4', messages.solution4);
			setText('miErrorOtherLabel', messages.otherOption);
			setText('miErrorOption1Title', messages.otherOption1);
			setText('miErrorOption1Desc', messages.otherOption1Description);
			setText('miErrorOption2Title', messages.otherOption2);
			setText('miErrorOption2Desc', messages.otherOption2Description);
			setText('miErrorOption3Title', messages.otherOption3);
			setText('miErrorOption3Desc', messages.otherOption3Description);
			setText('miErrorOption4Title', messages.otherOption4);
			setText('miErrorOption4Desc', messages.otherOption4Description);
			setText('miErrorDetailsLabel', messages.details);
			setText('miErrorCopyLabel', messages.copyErrorInfo);

			const safeModeLink = document.getElementById('miErrorSafeMode');
			if (safeModeLink) safeModeLink.setAttribute('href', safeModeUrl.toString());

			document.getElementById('miErrorReload')?.addEventListener('click', () => {
				window.location.reload();
			});

			const copyButton = document.getElementById('miErrorCopy');
			const copyLabel = document.getElementById('miErrorCopyLabel');
			let copyTimer = null;
			copyButton?.addEventListener('click', async () => {
				const copied = await copyTextToClipboard(renderedErrors.map(entry => entry.diagnostic).join('\n\n'));
				if (!copied || !copyLabel) return;
				copyLabel.textContent = messages.copied;
				if (copyTimer != null) window.clearTimeout(copyTimer);
				copyTimer = window.setTimeout(() => {
					copyLabel.textContent = messages.copyErrorInfo;
				}, 2000);
			});

			const style = document.createElement('style');
			style.appendChild(document.createTextNode(`
				:root {
					--bg: #fafafa;
					--fg: #343438;
					--accent: #684bc4;
					--on-accent: white;
				}
				@media (prefers-color-scheme: dark) {
					:root {
						--bg: #1c1c20;
						--fg: #ededee;
						--accent: #b5a0ff;
						--on-accent: #211c30;
					}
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
					padding: 32px 24px;
					display: flex;
					flex-direction: column;
					justify-content: center;
					align-items: flex-start;
					overflow-wrap: anywhere;
				}
				h1 {
					margin: 0;
					font-size: 1.45em;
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
				#miErrorReload { margin: 22px 0 28px; }
				details {
					width: 100%;
					border-top: 1px solid var(--MI_THEME-divider, color-mix(in srgb, var(--MI_THEME-fg, var(--fg)) 14%, transparent));
					font-size: 0.94em;
				}
				summary {
					padding: 12px 0;
					cursor: pointer;
				}
				ul { margin: 0 0 16px; padding-inline-start: 1.5em; }
				li + li { margin-top: 6px; }
				details a {
					display: block;
					margin-bottom: 14px;
					color: inherit;
					text-decoration: none;
				}
				details a span { color: var(--MI_THEME-link, var(--accent)); }
				details a:hover span { text-decoration: underline; }
				small { display: block; opacity: 0.75; font-size: 0.92em; }
				code { opacity: 0.65; }
				pre {
					margin: 0;
					max-height: 16em;
					overflow: auto;
					font-size: 0.9em;
					white-space: pre-wrap;
					user-select: text;
				}
				#miErrorCopy {
					padding: 10px 0;
					background: none;
					color: var(--MI_THEME-link, var(--accent));
				}
			`));
			document.head.appendChild(style);
		}

		detailsPre = document.getElementById('miErrorDetailsText');
		if (detailsPre) {
			detailsPre.textContent = renderedErrors.map(entry => entry.diagnostic).join('\n\n');
		}
		const codeElement = document.getElementById('miErrorCode');
		if (codeElement) {
			codeElement.textContent = renderedErrors.map(entry => entry.code).join(' · ');
		}
	}

})();
