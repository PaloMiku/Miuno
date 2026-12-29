/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { InjectionKey, Ref, ComputedRef } from 'vue';
import type { PageMetadata } from '@/page.js';
import type { Router } from '@/router.js';

export type ShellPanelPage =
	| { id: string; type: 'blank' }
	| { id: string; type: 'widgets' }
	| { id: string; type: 'agent' }
	| { id: string; type: 'browser'; url: string | null };

export type ShellPanelPageType = ShellPanelPage['type'];

export type ShellPanelController = {
	isDocked: Ref<boolean>;
	available: ComputedRef<boolean>;
	expanded: Ref<boolean>;
	pages: Ref<ShellPanelPage[]>;
	activePageId: Ref<string>;
	toggle: () => void;
	open: (type: ShellPanelPageType) => void;
	addPage: (type?: ShellPanelPageType) => void;
	setPageType: (id: string, type: ShellPanelPageType) => void;
	closePage: (id: string) => void;
	activatePage: (id: string) => void;
};

export const DI = {
	routerCurrentDepth: Symbol() as InjectionKey<number>,
	router: Symbol() as InjectionKey<Router>,
	mock: Symbol() as InjectionKey<boolean>,
	pageMenu: Symbol() as InjectionKey<ComputedRef<{ to: string; title: string } | null>>,
	pageSection: Symbol() as InjectionKey<ComputedRef<{ to: string; title: string } | null>>,
	pageMetadata: Symbol() as InjectionKey<Ref<PageMetadata | null>>,
	viewId: Symbol() as InjectionKey<string>,
	currentStickyTop: Symbol() as InjectionKey<Ref<number>>,
	currentStickyBottom: Symbol() as InjectionKey<Ref<number>>,
	shellPanel: Symbol() as InjectionKey<ShellPanelController>,
	mfmEmojiReactCallback: Symbol() as InjectionKey<(emoji: string) => void>,
	inModal: Symbol() as InjectionKey<boolean>,
	inAppSearchMarkerId: Symbol() as InjectionKey<Ref<string | null>>,
	inChannel: Symbol() as InjectionKey<ComputedRef<string | null> | null>, // 現在開いているチャンネルのID
	mkLightboxItemMediaEl: Symbol() as InjectionKey<Ref<HTMLVideoElement | HTMLAudioElement | null>>,
};
