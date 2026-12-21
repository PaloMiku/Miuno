/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

/** Popover API 从 Safari 17 起可用；旧版保留现有定位回退。 */
export const supportsPopover = typeof HTMLElement !== 'undefined' && 'showPopover' in HTMLElement.prototype;

type PopoverElement = HTMLElement & {
	showPopover?: () => void;
	hidePopover?: () => void;
};

export function showPopover(el: HTMLElement | null | undefined): void {
	if (el == null || !supportsPopover || !el.hasAttribute('popover')) return;
	const popover = el as PopoverElement;
	if (popover.showPopover != null && !el.matches(':popover-open')) {
		popover.showPopover();
	}
}

export function hidePopover(el: HTMLElement | null | undefined): void {
	if (el == null || !supportsPopover) return;
	const popover = el as PopoverElement;
	if (popover.hidePopover != null && el.matches(':popover-open')) {
		popover.hidePopover();
	}
}
