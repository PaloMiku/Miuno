/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { inject, provide } from 'vue';

const SCROLL_TO_BOTTOM: unique symbol = Symbol('ai-chat-scroll-to-bottom');

/** 渲染更新后请求滚到底部；用户上滑离开底部时由列表忽略 */
export const provideScrollToBottom = (scrollToBottom: () => void) => {
	provide(SCROLL_TO_BOTTOM, scrollToBottom);
};

export const useScrollToBottom = (): (() => void) => {
	return inject(SCROLL_TO_BOTTOM, () => {});
};
