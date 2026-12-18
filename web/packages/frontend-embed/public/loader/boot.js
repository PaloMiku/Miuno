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

	async function addStyle(styleText) {
		let css = document.createElement('style');
		css.appendChild(document.createTextNode(styleText));
		document.head.appendChild(css);
	}

	async function renderError(code) {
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

		const title = messages?.title || 'Failed to initialize Misskey';
		const reload = messages?.reload || 'Reload';

		document.body.innerHTML = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="icon"><path stroke="none" d="M0 0h24v24H0z" fill="none"/><path d="M12 12m-9 0a9 9 0 1 0 18 0a9 9 0 1 0 -18 0" /><path d="M12 9v4" /><path d="M12 16v.01" /></svg>
		<div class="message">${title}</div>
		<div class="submessage">Error Code: ${code}</div>
		<button onclick="location.reload(!0)">
			<div>${reload}</div>
		</button>`;
		addStyle(`
		#misskey_app,
		#splash {
			display: none !important;
		}

		html,
		body {
			margin: 0;
		}

		body {
			position: relative;
			color: #dee7e4;
			font-family: Hiragino Maru Gothic Pro, BIZ UDGothic, Roboto, HelveticaNeue, Arial, sans-serif;
			line-height: 1.35;
			display: flex;
			flex-direction: column;
			align-items: center;
			justify-content: center;
			min-height: 100vh;
			margin: 0;
			padding: 24px;
			box-sizing: border-box;
			overflow: hidden;

			border-radius: var(--radius, 12px);
			border: 1px solid rgba(231, 255, 251, 0.14);
		}

		body::before {
			content: '';
			position: fixed;
			top: 0;
			left: 0;
			width: 100%;
			height: 100%;
			background: #192320;
			border-radius: var(--radius, 12px);
			z-index: -1;
		}

		html.embed.norounded body,
		html.embed.norounded body::before {
			border-radius: 0;
		}

		html.embed.noborder body {
			border: none;
		}

		.icon {
			max-width: 60px;
			width: 100%;
			height: auto;
			margin-bottom: 20px;
			color: #dec340;
		}

		.message {
			text-align: center;
			font-size: 20px;
			font-weight: 700;
			margin-bottom: 20px;
		}

		.submessage {
			text-align: center;
			font-size: 90%;
			margin-bottom: 7.5px;
		}

		.submessage:last-of-type {
			margin-bottom: 20px;
		}

		button {
			padding: 7px 14px;
			min-width: 100px;
			font-weight: 700;
			font-family: Hiragino Maru Gothic Pro, BIZ UDGothic, Roboto, HelveticaNeue, Arial, sans-serif;
			line-height: 1.35;
			border-radius: 99rem;
			background-color: #b4e900;
			color: #192320;
			border: none;
			cursor: pointer;
			-webkit-tap-highlight-color: transparent;
		}

		button:hover {
			background-color: #c6ff03;
		}`);
	}
})();
