/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, inject, provide, shallowReactive } from 'vue';
import type { ComputedRef, InjectionKey, Ref } from 'vue';

const PORTAL_TARGET: InjectionKey<Ref<HTMLElement | null>> = Symbol('ai-chat-portal');

const topLayerTargets = shallowReactive<HTMLElement[]>([]);

export const providePortalTarget = (target: Ref<HTMLElement | null>) => {
	provide(PORTAL_TARGET, target);
};

export const usePortalTarget = (): Ref<HTMLElement | null> => {
	return inject(PORTAL_TARGET, { value: null } as Ref<HTMLElement | null>);
};

export const registerTopLayerTarget = (target: HTMLElement): (() => void) => {
	topLayerTargets.push(target);
	let registered = true;
	return () => {
		if (!registered) return;
		registered = false;
		const index = topLayerTargets.lastIndexOf(target);
		if (index >= 0) topLayerTargets.splice(index, 1);
	};
};

export const useTopLayerTarget = (): ComputedRef<HTMLElement | null> => {
	return computed(() => topLayerTargets.at(-1) ?? null);
};
