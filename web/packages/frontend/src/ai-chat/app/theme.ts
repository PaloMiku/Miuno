/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, watch } from 'vue';
import { store } from '@/store.js';
import type { ComputedRef, Ref } from 'vue';

export type Theme = 'light' | 'dark';

/** 当前实际生效的深浅色，跟随 Miuno 主题 */
export const useTheme = (): ComputedRef<Theme> =>
	computed(() => (store.r.darkMode.value ? 'dark' : 'light'));

const syncPageBackground = (element: HTMLElement) => {
	const backgroundColor = getComputedStyle(element).backgroundColor;
	window.document.querySelector('meta[name="theme-color"]')?.setAttribute('content', backgroundColor);
};

/** 同步页面主题与支持 theme-color 的浏览器栏。 */
const applyTheme = (element: HTMLElement, theme: Theme) => {
	// 主题切换帧禁用过渡，使页面颜色同步更新
	element.classList.add('change-theme');
	element.classList.toggle('dark', theme === 'dark');
	element.classList.toggle('light', theme === 'light');
	element.style.colorScheme = theme;
	if (window.document.readyState === 'complete') {
		syncPageBackground(element);
	}
	window.setTimeout(() => {
		element.classList.remove('change-theme');
	}, 0);
};

/** 渲染前同步应用一次，之后随 Miuno 主题变化更新；返回清理函数。 */
export const setupTheme = (root: Ref<HTMLElement | null>): (() => void) => {
	const sync = () => {
		const element = root.value;
		if (!element) {
			return;
		}
		applyTheme(element, store.r.darkMode.value ? 'dark' : 'light');
	};
	const onLoad = () => {
		if (root.value) {
			syncPageBackground(root.value);
		}
	};
	sync();
	if (window.document.readyState !== 'complete') {
		window.addEventListener('load', onLoad, { once: true });
	}
	const stop = watch(() => store.r.darkMode.value, sync);
	return () => {
		stop();
		window.removeEventListener('load', onLoad);
	};
};
