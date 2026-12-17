/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, onScopeDispose, ref, watch } from 'vue';
import type { Ref } from 'vue';

/** 两次更新的最长间隔 */
const MAX_WAIT = 2000;
/** 上次渲染耗时的倍数，过了这段时间才允许下次更新 */
const TIME_CONSUMING_RATE = 2;

/**
 * 流式过程中按渲染耗时节流 Markdown 内容的更新：
 * 更新输出时记录开始时间，提交后按耗时 × TIME_CONSUMING_RATE（不超过 MAX_WAIT）
 * 算出下次允许更新的时间点；新内容在到期时更新，连续输入合并为最新内容。
 * 关闭节流时直接返回最新内容。
 */
export const useThrottleMarkdownRender = (content: Ref<string>, enable: Ref<boolean>): Ref<string> => {
	// 首次渲染从挂载时开始计时
	let start = performance.now();
	let updatableAt = 0;
	const output = ref(content.value);
	let timer: number | undefined;

	watch(
		output,
		() => {
			const now = performance.now();
			updatableAt = now + Math.min(MAX_WAIT, (now - start) * TIME_CONSUMING_RATE);
		},
		{ flush: 'post' },
	);

	watch(
		[content, enable],
		([value, throttled]) => {
			if (!throttled) {
				return;
			}
			const update = () => {
				start = performance.now();
				output.value = value;
			};
			const delay = updatableAt - performance.now();
			if (delay <= 0) {
				update();
				return;
			}
			timer = window.setTimeout(update, delay);
		},
		{ immediate: true },
	);

	onScopeDispose(() => window.clearTimeout(timer));

	return computed(() => (enable.value ? output.value : content.value));
};
