/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { onMounted, onScopeDispose, ref, watch } from 'vue';
import type { Ref } from 'vue';

/** 窄于 768px 按移动端布局 */
const query = window.matchMedia('not all and (min-width: 768px)');

export const useIsMobile = (): Ref<boolean> => {
	const isMobile = ref(query.matches);
	const onChange = (event: MediaQueryListEvent) => {
		isMobile.value = event.matches;
	};
	query.addEventListener('change', onChange);
	onScopeDispose(() => query.removeEventListener('change', onChange));
	return isMobile;
};

const preventPageScroll = (event: TouchEvent) => {
	if (event.touches.length !== 1) {
		return;
	}
	for (
		let element = event.target instanceof Element ? event.target : null;
		element && element !== window.document.body;
		element = element.parentElement
	) {
		const style = getComputedStyle(element);
		const scrollsY =
			/auto|scroll/.test(style.overflowY) && element.scrollHeight > element.clientHeight;
		const scrollsX =
			/auto|scroll/.test(style.overflowX) && element.scrollWidth > element.clientWidth;
		if (scrollsY || scrollsX) {
			return;
		}
	}
	event.preventDefault();
};

/** 阻止移动端整页滚动，保留内部可滚动区域的滚动和双指缩放。 */
export const usePreventPageScroll = (enabled: Ref<boolean>) => {
	watch(
		enabled,
		(active, _previous, onCleanup) => {
			if (!active) {
				return;
			}
			window.document.addEventListener('touchmove', preventPageScroll, { passive: false });
			onCleanup(() => window.document.removeEventListener('touchmove', preventPageScroll));
		},
		{ immediate: true },
	);
};

/** 移动端页面跟随视觉视口，键盘弹出后顶栏和输入框仍留在可见区域。 */
export const useMobileViewport = (enabled: Ref<boolean>) => {
	const frame = ref<HTMLDivElement | null>(null);

	onMounted(() => {
		watch(
			[enabled, frame],
			([active, element], _previous, onCleanup) => {
				if (!active || !element) {
					return;
				}
				const viewport = window.visualViewport;
				const inputSelector = 'textarea, input:not([type="file"])';
				let animationFrame = 0;
				const reset = () => {
					element.style.removeProperty('--app-viewport-height');
				};
				const update = () => {
					// 双指缩放由浏览器处理，保持当前布局尺寸。
					if (viewport && viewport.scale !== 1) {
						return;
					}
					// 失焦后直接恢复 CSS 的全高布局，不等 Safari 收键盘后的 resize。
					if (!window.document.activeElement?.matches(inputSelector)) {
						reset();
						return;
					}
					const height = viewport?.height ?? window.innerHeight;
					const available = element.parentElement?.clientHeight ?? window.innerHeight;
					// 只在键盘缩小可视视口时跟随，避免普通聚焦把容器撑高。
					if (height >= available) {
						reset();
						return;
					}
					element.style.setProperty('--app-viewport-height', `${height}px`);
				};
				const scheduleFrame = () => {
					cancelAnimationFrame(animationFrame);
					animationFrame = requestAnimationFrame(update);
				};
				const schedule = () => {
					// 先同步跟上键盘动画，下一帧再校准 Safari 延迟更新的视口读数。
					update();
					scheduleFrame();
				};
				const onFocusIn = () => {
					if (window.document.activeElement?.matches(inputSelector)) {
						schedule();
					}
				};

				update();
				viewport?.addEventListener('resize', schedule);
				viewport?.addEventListener('scroll', schedule);
				window.addEventListener('resize', schedule);
				window.document.addEventListener('focusin', onFocusIn);
				// 等点击和焦点切换完成，避免按钮移动、或切换输入框时短暂恢复全高。
				window.document.addEventListener('focusout', scheduleFrame);
				onCleanup(() => {
					cancelAnimationFrame(animationFrame);
					viewport?.removeEventListener('resize', schedule);
					viewport?.removeEventListener('scroll', schedule);
					window.removeEventListener('resize', schedule);
					window.document.removeEventListener('focusin', onFocusIn);
					window.document.removeEventListener('focusout', scheduleFrame);
					reset();
				});
			},
			{ immediate: true },
		);
	});

	return frame;
};
