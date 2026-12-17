/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { Component } from 'vue';

export type TooltipPlacement = 'top' | 'bottom';

export type SelectOption<T extends string = string> = { value: T; label: string; lang?: string };

export type MenuOption = {
	key: string
	label?: string
	icon?: Component
	checked?: boolean
	role?: 'menuitem' | 'menuitemradio' | 'menuitemcheckbox'
	separated?: boolean
	danger?: boolean
	onSelect?: () => void
	render?: Component
	renderProps?: Record<string, unknown>
};
