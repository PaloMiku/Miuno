/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed } from 'vue';
import type { Ref } from 'vue';
import type { ReaderPreferences } from './reader.js';
import { prefer } from '@/preferences.js';

export type Direction = 'previous' | 'next';

export function useReaderPagination(
	reader: ReaderPreferences,
	content: Ref<HTMLElement | null>,
	blocked: () => boolean,
	extend: (direction: Direction) => Promise<boolean | void>,
) {
	const isHorizontalPaged = computed(() => reader.pageTurn === 'horizontal-paged');
	const isVerticalPaged = computed(() => reader.pageTurn === 'vertical-paged');
	const isHorizontalScroll = computed(() => reader.pageTurn === 'horizontal-scroll');
	const isHorizontal = computed(() => isHorizontalPaged.value || isHorizontalScroll.value);
	const paged = computed(() => isHorizontalPaged.value || isVerticalPaged.value);
	let turning = false;
	let lastWheel = -Infinity;
	let start: Touch | null = null;

	function stride(el: HTMLElement): number {
		if (!isHorizontal.value) return Math.max(1, el.clientHeight);
		const gap = Number.parseFloat(window.getComputedStyle(el).columnGap) || 0;
		return Math.max(1, el.clientWidth + gap);
	}

	function align(el: HTMLElement, left: number): number {
		if (!isHorizontalPaged.value) return left;
		const step = stride(el);
		return Math.round(left / step) * step;
	}

	async function turn(delta: number): Promise<void> {
		const el = content.value;
		if (!el || blocked() || turning || !paged.value) return;
		const mode = reader.pageTurn;
		const horizontal = isHorizontal.value;
		turning = true;
		try {
			const offset = horizontal ? el.scrollLeft : el.scrollTop;
			const max = horizontal ? el.scrollWidth - el.clientWidth : el.scrollHeight - el.clientHeight;
			if (delta < 0 ? offset <= 2 : offset >= max - 2) {
				const navigated = await extend(delta < 0 ? 'previous' : 'next');
				if (navigated === true || el !== content.value || reader.pageTurn !== mode || blocked()) return;
			}
			// Prepending a chapter can shift the viewport by a fractional number of pages.
			const behavior = prefer.s.animation ? 'smooth' : 'auto';
			const step = stride(el);
			if (horizontal) {
				el.scrollTo({ left: (Math.round(el.scrollLeft / step) + delta) * step, behavior });
			} else {
				el.scrollTo({ top: el.scrollTop + delta * step, behavior });
			}
		} finally {
			turning = false;
		}
	}

	function onReaderWheel(event: WheelEvent): void {
		if (blocked() || event.ctrlKey || event.metaKey || event.altKey) return;
		const across = Math.abs(event.deltaX) >= Math.abs(event.deltaY);
		const delta = across ? event.deltaX : event.deltaY;
		if (isHorizontalScroll.value && content.value) {
			event.preventDefault();
			content.value.scrollLeft += delta;
			return;
		}
		if (!paged.value || (isVerticalPaged.value && across)) return;
		event.preventDefault();
		const now = performance.now();
		if (Math.abs(delta) < 8 || now - lastWheel < 180) return;
		lastWheel = now;
		void turn(Math.sign(delta));
	}

	function cancelTouch(): void {
		start = null;
	}

	function onReaderTouchStart(event: TouchEvent): void {
		start = !blocked() && paged.value && event.touches.length === 1 ? event.touches[0] : null;
	}

	function onReaderTouchEnd(event: TouchEvent): void {
		const first = start;
		cancelTouch();
		const last = event.changedTouches[0];
		if (!first || !last || event.touches.length || first.identifier !== last.identifier) return;
		const dx = first.clientX - last.clientX;
		const dy = first.clientY - last.clientY;
		const [along, across] = isHorizontal.value ? [dx, dy] : [dy, dx];
		if (Math.abs(along) >= 40 && Math.abs(along) > Math.abs(across)) void turn(Math.sign(along));
	}

	function onPagedContentClick(event: MouseEvent): void {
		const el = content.value;
		if (!paged.value || !el || blocked() || window.getSelection()?.isCollapsed === false) return;
		if (event.target instanceof Element && event.target.closest('a, button, input, textarea, select, [contenteditable="true"]')) return;
		const rect = el.getBoundingClientRect();
		const fraction = isHorizontal.value ? (event.clientX - rect.left) / rect.width : (event.clientY - rect.top) / rect.height;
		if (fraction < 0.25) void turn(-1);
		else if (fraction > 0.75) void turn(1);
	}

	function onPageKey(event: KeyboardEvent): boolean {
		const el = content.value;
		if (!el || blocked() || (!paged.value && !isHorizontalScroll.value)) return false;
		if (event.ctrlKey || event.metaKey || event.altKey) return false;
		if (event.target instanceof Element && event.target.closest('input, textarea, select, [contenteditable="true"]')) return false;
		const key = event.key;
		const previous = key === 'PageUp' || (key === ' ' && event.shiftKey)
			|| (isHorizontal.value && key === 'ArrowLeft') || (!isHorizontalPaged.value && key === 'ArrowUp');
		const next = key === 'PageDown' || key === ' '
			|| (isHorizontal.value && key === 'ArrowRight') || (!isHorizontalPaged.value && key === 'ArrowDown');
		if (!previous && !next) return false;
		event.preventDefault();
		const delta = previous ? -1 : 1;
		if (paged.value) void turn(delta);
		else el.scrollBy({ left: delta * el.clientWidth * 0.8, behavior: prefer.s.animation ? 'smooth' : 'auto' });
		return true;
	}

	return {
		isHorizontal, isHorizontalPaged, isHorizontalScroll, isVerticalPaged, stride, align,
		onReaderWheel, onReaderTouchStart, onReaderTouchEnd, cancelTouch, onPagedContentClick, onPageKey,
	};
}
