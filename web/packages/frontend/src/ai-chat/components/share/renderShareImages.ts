/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createApp, h, nextTick } from 'vue';
import { domToBlob } from 'modern-screenshot';
import ShareCard from './ShareCard.vue';
import type { Source } from '../../services/chat/view.js';
import type { App } from 'vue';

export type ShareCardOptions = {
	markdown: string
	question?: string
	includeQuestion: boolean
	theme: 'light' | 'dark'
	sources?: Source[]
};

const CARD_WIDTH = 720;
const PAGE_CONTENT_HEIGHT = 1560;
const RENDER_SCALE = 2;

const waitForImages = async (root: HTMLElement) => {
	const images = Array.from(root.querySelectorAll('img'));
	for (const image of images) {
		image.loading = 'eager';
	}
	await Promise.all(
		images.map(
			(image) =>
				new Promise<void>((resolve) => {
					if (image.complete) {
						resolve();
						return;
					}
					const timer = window.setTimeout(resolve, 3000);
					const done = () => {
						window.clearTimeout(timer);
						resolve();
					};
					image.addEventListener('load', done, { once: true });
					image.addEventListener('error', done, { once: true });
				}),
		),
	);
};

const paginate = (
	markdownRoot: HTMLElement,
	questionHeight: number,
): HTMLElement[][] => {
	const children = Array.from(markdownRoot.children).filter(
		(child): child is HTMLElement => child instanceof HTMLElement,
	);
	const base = markdownRoot.getBoundingClientRect().top;
	const groups: HTMLElement[][] = [];
	let current: HTMLElement[] = [];
	let pageTop = 0;
	for (const child of children) {
		const rect = child.getBoundingClientRect();
		const top = rect.top - base;
		const bottom = rect.bottom - base;
		const limit = groups.length === 0 ? PAGE_CONTENT_HEIGHT - questionHeight : PAGE_CONTENT_HEIGHT;
		if (current.length > 0 && bottom - pageTop > limit) {
			groups.push(current);
			current = [];
			pageTop = top;
		}
		if (current.length === 0) {
			pageTop = top;
		}
		current.push(child);
	}
	if (current.length > 0) {
		groups.push(current);
	}
	if (groups.length === 0) {
		groups.push([]);
	}
	return groups;
};

/** 把一条回答渲染成 PNG Blob，超出一页的内容按内容块分页成多张图片。 */
export const renderShareImages = async (options: ShareCardOptions): Promise<Blob[]> => {
	const host = window.document.createElement('div');
	host.style.cssText = `position:fixed;left:-100000px;top:0;width:${CARD_WIDTH}px;pointer-events:none;`;
	const mountEl = window.document.createElement('div');
	const stageEl = window.document.createElement('div');
	host.append(mountEl, stageEl);
	window.document.body.appendChild(host);

	let app: App | null = null;
	try {
		app = createApp(() =>
			h(ShareCard, {
				markdown: options.markdown,
				question: options.question,
				includeQuestion: options.includeQuestion,
				theme: options.theme,
				sources: options.sources,
				cacheKey: 'share-export',
			}),
		);
		app.mount(mountEl);
		await nextTick();
		await window.document.fonts.ready;

		const source = mountEl.querySelector<HTMLElement>('[data-share-card]');
		const markdownRoot = mountEl.querySelector<HTMLElement>('[data-share-markdown] .ds-markdown');
		if (!source || !markdownRoot) {
			throw new Error('Share card failed to render');
		}
		await waitForImages(source);

		const questionEl = source.querySelector<HTMLElement>('[data-share-question]');
		const questionHeight = questionEl ? questionEl.getBoundingClientRect().height + 24 : 0;
		const groups = paginate(markdownRoot, questionHeight);
		const blobs: Blob[] = [];

		for (let index = 0; index < groups.length; index++) {
			const page = source.cloneNode(true) as HTMLElement;
			if (index > 0) {
				page.querySelector('[data-share-question]')?.remove();
			}
			const pageMarkdown = page.querySelector<HTMLElement>('[data-share-markdown] .ds-markdown');
			if (pageMarkdown) {
				pageMarkdown.replaceChildren(...groups[index].map((node) => node.cloneNode(true)));
			}
			const pageLabel = page.querySelector<HTMLElement>('[data-share-page]');
			if (pageLabel && groups.length > 1) {
				pageLabel.textContent = `${index + 1} / ${groups.length}`;
				pageLabel.hidden = false;
			}
			stageEl.replaceChildren(page);
			await waitForImages(page);
			blobs.push(
				await domToBlob(page, {
					scale: RENDER_SCALE,
					backgroundColor: null,
					timeout: 8000,
					font: false,
				}),
			);
		}
		return blobs;
	} finally {
		app?.unmount();
		host.remove();
	}
};
