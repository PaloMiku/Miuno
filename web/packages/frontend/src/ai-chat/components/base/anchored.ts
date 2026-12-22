/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { nextTick, onScopeDispose, ref, toValue, watch } from 'vue';
import type { MaybeRefOrGetter, Ref } from 'vue';

/** 浮层与视口边缘的最小间距 */
export const VIEWPORT_PADDING = 8;

export type Side = 'top' | 'bottom';
export type Align = 'start' | 'center' | 'end';

export type AnchoredPosition = {
	top: string
	left?: string
	right?: string
	maxHeight?: string
};

export type AnchoredOptions = {
	/** 优先出现的一侧，放不下时翻到另一侧 */
	side?: Side
	/** 相对触发元素的水平对齐方式 */
	align?: Align
	/** 水平方向的额外偏移，在按视口边缘收口之前叠加 */
	alignOffset?: number
	/** 与触发元素之间的间距 */
	offset?: number
	/**
   * 浮层高度上限。auto 优先容纳完整内容，空间不足时限制在较宽裕的一侧，
   * 未给出时按浮层自身高度整体摆放。
   */
	maxHeight?: number | 'auto'
	/** 判定「空间不足、需要翻面」的最小纵向空间 */
	minSpace?: number
	/**
   * 用触发元素的第一个子元素作为测量与对齐基准。触发元素自身不产生盒子时
   * （如 display: contents），它的 getBoundingClientRect 是空矩形。
   */
	measureFirstChild?: boolean
	/**
   * 浮层内容标识，变化时在绘制前同步重新测量。内容变化交给 ResizeObserver 会先按
   * 旧位置绘制一帧再回弹，所以需要这个同步入口。
   */
	measureKey?: MaybeRefOrGetter<unknown>
};

const px = (value: number) => `${value}px`;

/** Popover API 从 Safari 17 起可用；旧版保留 Teleport + fixed 定位回退。 */
export const supportsPopover = typeof HTMLElement !== 'undefined' && 'showPopover' in HTMLElement.prototype;

type PopoverElement = HTMLElement & { showPopover?: () => void };

/** 使用原生 Popover 的浮层进入顶层，避免被祖先 overflow / 层叠上下文裁切。 */
const showPopover = (element: HTMLElement) => {
	if (!element.hasAttribute('popover')) return;
	const popover = element as PopoverElement;
	if (popover.showPopover && !element.matches(':popover-open')) {
		popover.showPopover();
	}
};

type Bounds = {
	top: number
	right: number
	bottom: number
	left: number
	width: number
	height: number
};

type LocalAnchor = {
	left: number
	right: number
	width: number
};

/** position: fixed 的包含块。页面容器可能带有 transform 或 contain: paint，此时坐标相对它而不是视口。 */
export const getFixedContainingBlock = (element: HTMLElement | null): Bounds => {
	// Popover 处于顶层时以视口为包含块，祖先的 transform / filter 不再参与。
	if (element?.hasAttribute('popover')) {
		return {
			top: 0,
			left: 0,
			right: window.innerWidth,
			bottom: window.innerHeight,
			width: window.innerWidth,
			height: window.innerHeight,
		};
	}
	for (let ancestor = element?.parentElement ?? null; ancestor; ancestor = ancestor.parentElement) {
		const style = getComputedStyle(ancestor);
		const contained = /(?:^|\s)(?:paint|layout|content|strict)(?:\s|$)/.test(style.contain);
		const willChange = /(?:^|\s)(?:transform|perspective|filter)(?:\s|$)/.test(style.willChange);
		if (
			style.transform !== 'none' ||
			style.perspective !== 'none' ||
			style.filter !== 'none' ||
			style.getPropertyValue('backdrop-filter') !== 'none' ||
			contained ||
			willChange
		) {
			const rect = ancestor.getBoundingClientRect();
			const left = rect.left + ancestor.clientLeft;
			const top = rect.top + ancestor.clientTop;
			return {
				top,
				left,
				right: left + ancestor.clientWidth,
				bottom: top + ancestor.clientHeight,
				width: ancestor.clientWidth,
				height: ancestor.clientHeight,
			};
		}
	}
	return {
		top: 0,
		left: 0,
		right: window.innerWidth,
		bottom: window.innerHeight,
		width: window.innerWidth,
		height: window.innerHeight,
	};
};

const clampLeft = (left: number, width: number, containerWidth: number) =>
	Math.max(VIEWPORT_PADDING, Math.min(left, containerWidth - width - VIEWPORT_PADDING));

const alignLeft = (anchor: LocalAnchor, width: number, align: Align, alignOffset: number, containerWidth: number) => {
	if (align === 'center') {
		return clampLeft(anchor.left + anchor.width / 2 - width / 2 + alignOffset, width, containerWidth);
	}
	if (align === 'end') {
		return Math.max(VIEWPORT_PADDING, anchor.right - width + alignOffset);
	}
	return clampLeft(anchor.left + alignOffset, width, containerWidth);
};

/** 只有一侧放得下时用那一侧；两侧都放得下用优先侧；都放不下时退到空间更大的一侧 */
const resolveSide = (spaceAbove: number, spaceBelow: number, preferred: Side, needed: number) => {
	const fitsAbove = spaceAbove >= needed;
	const fitsBelow = spaceBelow >= needed;
	if (fitsAbove && !fitsBelow) {
		return 'top';
	}
	if (fitsBelow && !fitsAbove) {
		return 'bottom';
	}
	if (fitsAbove) {
		return preferred;
	}
	return spaceAbove > spaceBelow ? 'top' : 'bottom';
};

/**
 * 相对触发元素给浮层定位。浮层挂在 portal 目标上并用 position: fixed 摆放，
 * 坐标按最近的固定包含块换算；需要在挂载后测量自身尺寸：未测量到之前位置为 null。
 */
export const useAnchoredPosition = <T extends HTMLElement, F extends HTMLElement>(
	open: MaybeRefOrGetter<boolean>,
	{
		side = 'bottom',
		align = 'start',
		alignOffset = 0,
		offset = 4,
		maxHeight,
		minSpace = 160,
		measureFirstChild = false,
		measureKey,
	}: AnchoredOptions = {},
) => {
	const anchorRef = ref<T | null>(null);
	const floatingRef = ref<F | null>(null);
	const position = ref<AnchoredPosition | null>(null);

	/** 位置没有实际变化时不更新状态，避免重新测量引起多余渲染 */
	const applyPosition = (next: AnchoredPosition) => {
		const previous = position.value;
		if (
			previous &&
      previous.top === next.top &&
      previous.left === next.left &&
      previous.right === next.right &&
      previous.maxHeight === next.maxHeight
		) {
			return;
		}
		position.value = next;
	};

	/** 触发元素自身不产生盒子时（如 display: contents），用它第一个子元素测量 */
	const getAnchor = () =>
		measureFirstChild
			? (anchorRef.value?.firstElementChild as HTMLElement | null)
			: anchorRef.value;

	const update = () => {
		const anchor = getAnchor();
		const floating = floatingRef.value;
		if (!anchor || !floating) {
			return;
		}
		showPopover(floating);
		const rect = anchor.getBoundingClientRect();
		const container = getFixedContainingBlock(floating);
		const anchorTop = rect.top - container.top;
		const anchorBottom = rect.bottom - container.top;
		const localAnchor: LocalAnchor = {
			left: rect.left - container.left,
			right: rect.right - container.left,
			width: rect.width,
		};
		const spaceAbove = anchorTop - offset - VIEWPORT_PADDING;
		const spaceBelow = container.height - anchorBottom - offset - VIEWPORT_PADDING;

		if (typeof maxHeight !== 'number') {
			const box = floating.getBoundingClientRect();
			// 受限后仍按完整内容高度判断翻面，避免 ResizeObserver 反复切换方向。
			const naturalHeight = maxHeight === 'auto'
				? floating.scrollHeight + floating.offsetHeight - floating.clientHeight
				: box.height;
			const resolved = resolveSide(spaceAbove, spaceBelow, side, naturalHeight);
			const available = Math.max(0, resolved === 'top' ? spaceAbove : spaceBelow);
			const height = maxHeight === 'auto' ? Math.min(naturalHeight, available) : naturalHeight;
			applyPosition({
				top: px(resolved === 'top' ? anchorTop - offset - height : anchorBottom + offset),
				left: px(alignLeft(localAnchor, box.width, align, alignOffset, container.width)),
				maxHeight: maxHeight === 'auto' ? px(available) : undefined,
			});
			return;
		}

		const resolved = resolveSide(spaceAbove, spaceBelow, side, minSpace);
		const available = Math.max(0, resolved === 'top' ? spaceAbove : spaceBelow);
		// 内容比可用空间小时按内容收口，避免浮层留出多余空白
		const height = Math.max(40, Math.min(maxHeight, available, floating.scrollHeight + 2));
		applyPosition({
			top: px(
				resolved === 'top'
					? Math.max(VIEWPORT_PADDING, anchorTop - offset - height)
					: anchorBottom + offset,
			),
			right: px(Math.max(VIEWPORT_PADDING, container.width - localAnchor.right)),
			maxHeight: px(height),
		});
	};

	// 打开时与内容变化时同步测量，必须在绘制前完成
	watch(
		[() => toValue(open), () => toValue(measureKey), anchorRef, floatingRef],
		async ([isOpen]) => {
			if (!isOpen) {
				position.value = null;
				return;
			}
			await nextTick();
			update();
		},
		{ flush: 'post', immediate: true },
	);

	/*
   * 打开期间跟踪渲染时无法预知的位置来源：浮层或触发元素尺寸变化、窗口尺寸变化、
   * 任意滚动容器滚动。对应 @floating-ui 的 autoUpdate，避免浮层停在旧位置。
   */
	watch(
		[() => toValue(open), floatingRef, anchorRef],
		([isOpen, floating], _previous, onCleanup) => {
			if (!isOpen || !floating) {
				return;
			}
			const anchor = getAnchor() as HTMLElement | null;
			const observer = new ResizeObserver(() => update());
			observer.observe(floating as F);
			if (anchor) {
				observer.observe(anchor);
			}
			window.addEventListener('scroll', update, { capture: true, passive: true });
			window.addEventListener('resize', update, { passive: true });
			onCleanup(() => {
				observer.disconnect();
				window.removeEventListener('scroll', update, { capture: true });
				window.removeEventListener('resize', update);
			});
		},
		{ flush: 'post' },
	);

	return { anchorRef, floatingRef, position };
};

/** 点击浮层与触发元素之外、或按 Esc 时关闭 */
export const useDismiss = (
	open: MaybeRefOrGetter<boolean>,
	refs: Ref<HTMLElement | null>[],
	onDismiss: () => void,
	{ captureEscape = false }: { captureEscape?: boolean } = {},
) => {
	watch(
		() => toValue(open),
		(isOpen, _previous, onCleanup) => {
			if (!isOpen) {
				return;
			}
			const onPointerDown = (event: PointerEvent) => {
				const target = event.target as Node;
				const inside = refs.some((item) => item.value?.contains(target));
				if (!inside) {
					onDismiss();
				}
			};
			const onKeyDown = (event: KeyboardEvent) => {
				if (event.key !== 'Escape') {
					return;
				}
				if (captureEscape) {
					event.stopPropagation();
				}
				onDismiss();
			};
			window.document.addEventListener('pointerdown', onPointerDown);
			window.document.addEventListener('keydown', onKeyDown, captureEscape);
			onCleanup(() => {
				window.document.removeEventListener('pointerdown', onPointerDown);
				window.document.removeEventListener('keydown', onKeyDown, captureEscape);
			});
		},
		{ immediate: true },
	);
};

/** 悬停类浮层的进出延迟：同一时间只有一个待执行的切换 */
export const useDelayedOpen = () => {
	const open = ref(false);
	let timer = 0;
	const schedule = (next: boolean, delay: number) => {
		window.clearTimeout(timer);
		if (delay <= 0) {
			open.value = next;
			return;
		}
		timer = window.setTimeout(() => {
			open.value = next;
		}, delay);
	};
	const cancel = () => window.clearTimeout(timer);
	onScopeDispose(cancel);
	return { open, setOpen: (value: boolean) => (open.value = value), schedule, cancel };
};
