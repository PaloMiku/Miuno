/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

type Mermaid = typeof import('mermaid').default;

let mermaidPromise: Promise<Mermaid> | null = null;
let renderQueue = Promise.resolve();
let nextId = 0;

const ensureUrlCanParse = () => {
	if (typeof URL.canParse === 'function') return;
	Object.defineProperty(URL, 'canParse', {
		configurable: true,
		writable: true,
		value: (url: string | URL, base?: string | URL) => {
			try {
				new URL(url, base);
				return true;
			} catch {
				return false;
			}
		},
	});
};

const loadMermaid = () => {
	ensureUrlCanParse();
	mermaidPromise ??= import('mermaid')
		.then((module) => module.default)
		.catch((error: unknown) => {
			mermaidPromise = null;
			throw error;
		});
	return mermaidPromise;
};

/** 转义图片标签，对同一图中的全部标签生效。 */
const sanitizeMermaid = (code: string) => code.replace(/<((?:img|image)\s+)/gi, '&lt;$1');

/** 串行执行初始化和绘制，避免不同图表互相覆盖 Mermaid 的全局配置。 */
export const renderMermaid = (
	code: string,
	dark: boolean,
	isCancelled: () => boolean,
): Promise<string | null> => {
	const result = renderQueue.then(async () => {
		if (isCancelled() || !code.trim()) {
			return null;
		}

		const mermaid = await loadMermaid();
		if (isCancelled()) {
			return null;
		}

		mermaid.initialize({
			theme: dark ? 'dark' : 'default',
			securityLevel: 'strict',
			startOnLoad: false,
			suppressErrorRendering: true,
		});

		const { svg } = await mermaid.render(`standalone-mermaid-${nextId++}`, sanitizeMermaid(code));
		return isCancelled() ? null : svg;
	});

	// 某张图失败不阻塞后续图表；调用方仍收到原始任务的错误。
	renderQueue = result.then(
		() => {},
		() => {},
	);
	return result;
};
