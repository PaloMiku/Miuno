/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { inject, provide } from 'vue';
import type { InjectionKey, Ref } from 'vue';

const PORTAL_TARGET: InjectionKey<Ref<HTMLElement | null>> = Symbol('ai-chat-portal');

export const providePortalTarget = (target: Ref<HTMLElement | null>) => {
	provide(PORTAL_TARGET, target);
};

export const usePortalTarget = (): Ref<HTMLElement | null> => {
	return inject(PORTAL_TARGET, { value: null } as Ref<HTMLElement | null>);
};
