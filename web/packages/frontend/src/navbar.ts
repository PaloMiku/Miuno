/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, reactive, unref } from 'vue';
import { ui } from '@@/js/config.js';
import { clearCache } from './utility/clear-cache.js';
import type { ComputedRef } from 'vue';
import { $i } from '@/i.js';
import { miLocalStorage } from '@/local-storage.js';
import { openInstanceMenu, openToolsMenu } from '@/ui/_common_/common.js';
import * as os from '@/os.js';
import { i18n } from '@/i18n.js';
import { unisonReload } from '@/utility/unison-reload.js';

type NavbarItemDef = {
	title: string;
	icon: string;
	show?: ComputedRef<boolean>;
	indicated?: ComputedRef<boolean>;
	indicateValue?: ComputedRef<string>;
	to?: string;
	action?: (ev: PointerEvent) => void;
	hiddenFromMore?: boolean;
};

export const navbarItemDef = reactive<Record<string, NavbarItemDef>>({
	explore: {
		title: i18n.ts.explore,
		icon: 'ti ti-compass',
		to: '/explore',
	},
	notifications: {
		title: i18n.ts.notifications,
		icon: 'ti ti-bell',
		show: computed(() => $i != null),
		indicated: computed(() => $i != null && $i.hasUnreadNotification),
		indicateValue: computed(() => {
			if (!$i || $i.unreadNotificationsCount === 0) return '';

			if ($i.unreadNotificationsCount > 99) {
				return '99+';
			} else {
				return $i.unreadNotificationsCount.toString();
			}
		}),
		to: '/my/notifications',
	},
	chat: {
		title: i18n.ts.directMessage_short,
		icon: 'ti ti-messages',
		to: '/chat',
		show: computed(() => $i != null && $i.policies.chatAvailability !== 'unavailable'),
		indicated: computed(() => $i != null && $i.hasUnreadChatMessages),
	},
	aiChat: {
		title: i18n.ts.aiAssistant,
		icon: 'miuno-assistant-icon',
		to: '/ai-chat',
		show: computed(() => $i != null),
	},
	channels: {
		title: i18n.ts.channel,
		icon: 'ti ti-device-tv',
		to: '/channels',
	},
	favorites: {
		title: i18n.ts.favorites,
		icon: 'ti ti-star',
		show: computed(() => $i != null),
		to: '/my/favorites',
	},
	drive: {
		title: i18n.ts.drive,
		icon: 'ti ti-cloud',
		show: computed(() => $i != null),
		to: '/my/drive',
	},
	pages: {
		title: i18n.ts.pages,
		icon: 'ti ti-news',
		to: '/pages',
	},
	play: {
		title: 'Play',
		icon: 'ti ti-player-play',
		to: '/play',
	},
	novels: {
		title: i18n.ts._novels.name,
		icon: 'ti ti-book',
		to: '/novels',
	},
	gallery: {
		title: i18n.ts.gallery,
		icon: 'ti ti-icons',
		to: '/gallery',
	},
	games: {
		title: 'Miuno Games',
		icon: 'ti ti-device-gamepad',
		to: '/games',
	},
	instance: {
		title: i18n.ts.instance,
		icon: 'ti ti-info-circle',
		action: (ev) => {
			openInstanceMenu(ev);
		},
	},

	// Existing preferences may still pin these items, so keep them renderable.
	followRequests: {
		title: i18n.ts.followRequests,
		icon: 'ti ti-user-plus',
		show: computed(() => $i != null),
		indicated: computed(() => $i != null && $i.hasPendingReceivedFollowRequest),
		to: '/my/follow-requests',
		hiddenFromMore: true,
	},
	announcements: {
		title: i18n.ts.announcements,
		icon: 'ti ti-speakerphone',
		show: computed(() => $i != null),
		indicated: computed(() => $i != null && $i.hasUnreadAnnouncement),
		to: '/announcements',
		hiddenFromMore: true,
	},
	search: {
		title: i18n.ts.search,
		icon: 'ti ti-search',
		to: '/search',
		hiddenFromMore: true,
	},
	qr: {
		title: i18n.ts.qr,
		icon: 'ti ti-qrcode',
		show: computed(() => $i != null),
		to: '/qr',
		hiddenFromMore: true,
	},
	lists: {
		title: i18n.ts.lists,
		icon: 'ti ti-list',
		show: computed(() => $i != null),
		to: '/my/lists',
		hiddenFromMore: true,
	},
	antennas: {
		title: i18n.ts.antennas,
		icon: 'ti ti-antenna',
		show: computed(() => $i != null),
		to: '/my/antennas',
		hiddenFromMore: true,
	},
	clips: {
		title: i18n.ts.clip,
		icon: 'ti ti-folder',
		show: computed(() => $i != null),
		to: '/my/clips',
		hiddenFromMore: true,
	},
	achievements: {
		title: i18n.ts.achievements,
		icon: 'ti ti-medal',
		show: computed(() => $i != null),
		to: '/my/achievements',
		hiddenFromMore: true,
	},
	ui: {
		title: i18n.ts.switchUi,
		icon: 'ti ti-devices',
		hiddenFromMore: true,
		action: (ev) => {
			os.popupMenu([{
				text: i18n.ts.default,
				active: ui === 'default' || ui === null,
				action: () => {
					miLocalStorage.setItem('ui', 'default');
					unisonReload();
				},
			}, {
				text: i18n.ts.deck,
				active: ui === 'deck',
				action: () => {
					miLocalStorage.setItem('ui', 'deck');
					unisonReload();
				},
			}], ev.currentTarget ?? ev.target);
		},
	},
	about: {
		title: i18n.ts.about,
		icon: 'ti ti-info-circle',
		hiddenFromMore: true,
		action: (ev) => {
			openInstanceMenu(ev);
		},
	},
	tools: {
		title: i18n.ts.tools,
		icon: 'ti ti-tool',
		hiddenFromMore: true,
		action: (ev) => {
			openToolsMenu(ev);
		},
	},
	reload: {
		title: i18n.ts.reload,
		icon: 'ti ti-refresh',
		hiddenFromMore: true,
		action: () => {
			window.location.reload();
		},
	},
	profile: {
		title: i18n.ts.profile,
		icon: 'ti ti-user',
		show: computed(() => $i != null),
		to: `/@${$i?.username}`,
		hiddenFromMore: true,
	},
	cacheClear: {
		title: i18n.ts.clearCache,
		icon: 'ti ti-trash',
		hiddenFromMore: true,
		action: () => {
			clearCache();
		},
	},
});

export function isNavbarItemVisible(key: string): boolean {
	const item = navbarItemDef[key];
	return Boolean(item) && unref(item.show) !== false;
}

export function isMoreMenuItem(key: string): boolean {
	return isNavbarItemVisible(key) && !navbarItemDef[key].hiddenFromMore;
}
