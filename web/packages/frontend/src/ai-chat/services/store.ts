/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { shallowReactive, computed } from 'vue';
import type { ComputedRef } from 'vue';

export type Store<T extends object> = {
	getState: () => T
	setState: (partial: Partial<T> | ((state: T) => Partial<T> | T)) => void
	subscribe: (listener: (state: T, previous: T) => void) => () => void
};

export type StoreHook<T extends object> = Store<T> & (<R>(selector: (state: T) => R) => ComputedRef<R>);

/**
 * Vue 原生的小型状态容器：状态用 shallowReactive 保存，更新时整体替换顶层字段，
 * 与原先的不可变更新方式一致；组件通过选择器得到 computed 自动订阅。
 */
export function createStore<T extends object>(initializer: () => T): StoreHook<T> {
	const state = shallowReactive(initializer()) as T;
	const listeners = new Set<(state: T, previous: T) => void>();

	const getState = () => state;

	const setState = (partial: Partial<T> | ((state: T) => Partial<T> | T)) => {
		const previous = { ...state } as T;
		const next = typeof partial === 'function' ? partial(state) : partial;
		if (next === state) {
			return;
		}
		Object.assign(state, next);
		for (const listener of [...listeners]) {
			listener(state, previous);
		}
	};

	const subscribe = (listener: (state: T, previous: T) => void) => {
		listeners.add(listener);
		return () => {
			listeners.delete(listener);
		};
	};

	const hook = (<R>(selector: (state: T) => R): ComputedRef<R> =>
		computed(() => selector(getState()))) as StoreHook<T>;

	hook.getState = getState;
	hook.setState = setState;
	hook.subscribe = subscribe;
	return hook;
}

/**
 * 与 createStore 相同，但首次访问时才执行初始化。
 * 用于初始化会读取依赖登录账号的本地存储的 store，避免在模块导入阶段提前读取。
 */
export function createLazyStore<T extends object>(initializer: () => T): StoreHook<T> {
	let store: StoreHook<T> | null = null;
	const getStore = () => (store ??= createStore(initializer));

	const hook = (<R>(selector: (state: T) => R): ComputedRef<R> =>
		getStore()(selector)) as StoreHook<T>;

	hook.getState = () => getStore().getState();
	hook.setState = (partial) => getStore().setState(partial);
	hook.subscribe = (listener) => getStore().subscribe(listener);
	return hook;
}
