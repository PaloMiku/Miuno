/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// PIZZAX --- A lightweight store

// TODO: Misskeyのドメイン知識があるのでutilityなどに移動する

import { customRef, ref, watch, onScopeDispose } from 'vue';
import { BroadcastChannel } from 'broadcast-channel';
import type { Ref } from 'vue';
import { $i } from '@/i.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { get, set } from '@/utility/idb-proxy.js';
import { store } from '@/store.js';
import { deepClone } from '@/utility/clone.js';
import { deepMerge } from '@/utility/merge.js';

type StateDef = Record<string, {
	where: 'account' | 'device' | 'deviceAccount';
	default: any;
}>;

type State<T extends StateDef> = { [K in keyof T]: T[K]['default']; };
type ReactiveState<T extends StateDef> = { [K in keyof T]: Ref<T[K]['default']>; };

type ArrayElement<A> = A extends readonly (infer T)[] ? T : never;

type PizzaxChannelMessage<T extends StateDef> = {
	where: 'device' | 'deviceAccount';
	key: keyof T;
	value: T[keyof T]['default'];
	userId?: string;
};

export class Pizzax<T extends StateDef> {
	public readonly ready: Promise<void>;
	public readonly loaded: Promise<void>;

	public readonly key: string;
	public readonly deviceStateKeyName: `pizzax::${this['key']}`;
	public readonly deviceAccountStateKeyName: `pizzax::${this['key']}::${string}` | '';
	public readonly registryCacheKeyName: `pizzax::${this['key']}::cache::${string}` | '';

	public readonly def: T;

	// TODO: これが実装されたらreadonlyにしたい: https://github.com/microsoft/TypeScript/issues/37487
	/**
	 * static / state の略 (static が予約語のため)
	 */
	public readonly s: State<T>;

	/**
	 * reactive の略
	 */
	public readonly r: ReactiveState<T>;

	private pizzaxChannel: BroadcastChannel<PizzaxChannelMessage<T>>;

	// 簡易的にキューイングして占有ロックとする
	private currentIdbJob: Promise<unknown> = Promise.resolve();
	private addIdbSetJob<T>(job: () => Promise<T>): Promise<void> {
		const promise = this.currentIdbJob.then(async () => {
			try {
				await job();
			} catch (error) {
				console.error('Pizzax failed to save data to idb!', error);
				try {
					await job();
				} catch (retryError) {
					console.error('Pizzax failed to save data to idb after retry!', retryError);
				}
			}
		});
		this.currentIdbJob = promise;
		return promise;
	}

	constructor(key: string, def: T) {
		this.key = key;
		this.deviceStateKeyName = `pizzax::${key}`;
		this.deviceAccountStateKeyName = $i ? `pizzax::${key}::${$i.id}` : '';
		this.registryCacheKeyName = $i ? `pizzax::${key}::cache::${$i.id}` : '';
		this.def = def;

		this.pizzaxChannel = new BroadcastChannel(`pizzax::${key}`);

		this.s = {} as State<T>;
		this.r = {} as ReactiveState<T>;

		for (const [k, v] of Object.entries(def) as [keyof T, T[keyof T]['default']][]) {
			// 参照渡しになるのを防ぐためclone
			const defaultValue = deepClone(v.default);
			this.s[k] = defaultValue;
			this.r[k] = ref(defaultValue);
		}

		this.ready = this.init();
		this.loaded = this.ready.then(() => this.load());
	}

	private isPureObject(value: unknown): value is Record<string | number | symbol, unknown> {
		return typeof value === 'object' && value !== null && !Array.isArray(value);
	}

	private mergeState<X>(value: X, def: X): X {
		if (this.isPureObject(value) && this.isPureObject(def)) {
			const merged = deepMerge<Record<PropertyKey, unknown>>(value, def);

			if (_DEV_) console.log('Merging state. Incoming: ', value, ' Default: ', def, ' Result: ', merged);

			return merged as X;
		}
		return value;
	}

	private async readState(key: string): Promise<Record<string, any>> {
		try {
			const value = await get(key);
			return this.isPureObject(value) ? value as Record<string, any> : {};
		} catch (error) {
			console.error('Pizzax failed to read state from idb!', key, error);
			return {};
		}
	}

	private async withCrossTabLock<T>(key: string, task: () => Promise<T>): Promise<T> {
		const locks = typeof navigator !== 'undefined'
			? (navigator as Navigator & { locks?: { request<R>(name: string, callback: () => Promise<R>): Promise<R>; } }).locks
			: undefined;
		if (locks == null) return task();
		return locks.request(`miuno:pizzax:${key}`, task);
	}

	private async init(): Promise<void> {
		try {
			await this.migrate();
		} catch (error) {
			console.error('Pizzax failed to migrate legacy state!', error);
		}

		const deviceState = await this.readState(this.deviceStateKeyName) as State<T>;
		const deviceAccountState = $i ? await this.readState(this.deviceAccountStateKeyName) as State<T> : {} as State<T>;
		const registryCache = $i ? await this.readState(this.registryCacheKeyName) as State<T> : {} as State<T>;

		for (const [k, v] of Object.entries(this.def) as [keyof T, T[keyof T]['default']][]) {
			if (v.where === 'device' && Object.prototype.hasOwnProperty.call(deviceState, k)) {
				this.r[k].value = this.s[k] = this.mergeState<T[keyof T]['default']>(deviceState[k], v.default);
			} else if (v.where === 'account' && $i && Object.prototype.hasOwnProperty.call(registryCache, k)) {
				this.r[k].value = this.s[k] = this.mergeState<T[keyof T]['default']>(registryCache[k], v.default);
			} else if (v.where === 'deviceAccount' && Object.prototype.hasOwnProperty.call(deviceAccountState, k)) {
				this.r[k].value = this.s[k] = this.mergeState<T[keyof T]['default']>(deviceAccountState[k], v.default);
			} else {
				// 参照渡しになるのを防ぐためclone
				this.r[k].value = this.s[k] = deepClone(v.default);
			}
		}

		this.pizzaxChannel.addEventListener('message', ({ where, key, value, userId }) => {
			if (!Object.prototype.hasOwnProperty.call(this.def, key)) return;
			if (this.def[key].where !== where) return;
			if (where === 'deviceAccount' && !($i && userId === $i.id)) return;
			this.r[key].value = this.s[key] = value;
		});
	}

	private load(): Promise<void> {
		return new Promise((resolve) => {
			if ($i) {
				// api関数と循環参照なので一応setTimeoutしておく
				window.setTimeout(async () => {
					try {
						await store.ready;

						const kvs = await misskeyApi('i/registry/get-all', { scope: ['client', this.key] });
						const cache: Partial<T> = {};
						for (const [k, v] of Object.entries(this.def) as [keyof T, T[keyof T]['default']][]) {
							if (v.where === 'account') {
								if (Object.prototype.hasOwnProperty.call(kvs, k)) {
									this.r[k].value = this.s[k] = (kvs as Partial<T>)[k];
									cache[k] = (kvs as Partial<T>)[k];
								} else {
									// 参照渡しになるのを防ぐためclone
									this.r[k].value = this.s[k] = deepClone(v.default);
								}
							}
						}

						await set(this.registryCacheKeyName, cache);
					} catch (error) {
						console.error('Pizzax failed to load remote account state!', error);
					} finally {
						resolve();
					}
				}, 1);
			} else {
				resolve();
			}
		});
	}

	public set<K extends keyof T>(key: K, value: T[K]['default']): Promise<void> {
		// IndexedDBやBroadcastChannelで扱うために単純なオブジェクトにする
		// (JSON.parse(JSON.stringify(value))の代わり)
		const rawValue = deepClone(value);

		this.r[key].value = this.s[key] = rawValue;

		return this.addIdbSetJob(async () => {
			switch (this.def[key].where) {
				case 'device': {
					await this.withCrossTabLock(this.key, async () => {
						const deviceState = await get(this.deviceStateKeyName) || {};
						deviceState[key] = rawValue;
						await set(this.deviceStateKeyName, deviceState);
					});
					this.pizzaxChannel.postMessage({
						where: 'device',
						key,
						value: rawValue,
					});
					break;
				}
				case 'deviceAccount': {
					if ($i == null) break;
					const userId = $i.id;
					await this.withCrossTabLock(this.key, async () => {
						const deviceAccountState = await get(this.deviceAccountStateKeyName) || {};
						deviceAccountState[key] = rawValue;
						await set(this.deviceAccountStateKeyName, deviceAccountState);
					});
					this.pizzaxChannel.postMessage({
						where: 'deviceAccount',
						key,
						value: rawValue,
						userId,
					});
					break;
				}
				case 'account': {
					if ($i == null) break;
					await this.withCrossTabLock(this.key, async () => {
						const cache = await get(this.registryCacheKeyName) || {};
						cache[key] = rawValue;
						await set(this.registryCacheKeyName, cache);
					});
					await misskeyApi('i/registry/set', {
						scope: ['client', this.key],
						key: key.toString(),
						value: rawValue,
					});
					break;
				}
			}
		});
	}

	public push<K extends keyof T>(key: K, value: ArrayElement<T[K]['default']>): void {
		const currentState = this.s[key];
		this.set(key, [...currentState, value]);
	}

	public reset(key: keyof T) {
		// 参照渡しになるのを防ぐためclone
		const defaultValue = deepClone(this.def[key].default);
		this.set(key, defaultValue);
		return defaultValue;
	}

	/**
	 * 特定のキーの、簡易的なcomputed refを作ります
	 * 主にvue上で設定コントロールのmodelとして使う用
	 */
	public model<K extends keyof T, R = T[K]['default']>(
		key: K,
	): Ref<R>;
	public model<K extends keyof T, R extends Exclude<any, T[K]['default']>>(
		key: K,
		getter: (v: T[K]['default']) => R,
		setter: (v: R) => T[K]['default'],
	): Ref<R>;

	public model<K extends keyof T, R>(
		key: K,
		getter?: (v: T[K]['default']) => R,
		setter?: (v: R) => T[K]['default'],
	): Ref<R> {
		return customRef<R>((track, trigger) => {
			const watchStop = watch(this.r[key], () => {
				trigger();
			});

			onScopeDispose(() => {
				watchStop();
			}, true);

			return {
				get: () => {
					track();
					return (getter != null ? getter(this.s[key]) : this.s[key]) as R;
				},
				set: (value) => {
					const val = setter != null ? setter(value) : value;
					this.set(key, val as T[K]['default']);
				},
			};
		});
	}

	// localStorage => indexedDBのマイグレーション
	private async migrate() {
		const migrateEntry = async (key: string) => {
			let raw: string | null;
			try {
				raw = localStorage.getItem(key);
			} catch (error) {
				console.error('Pizzax failed to read legacy state!', key, error);
				return;
			}
			if (raw == null) return;

			let value: unknown;
			try {
				value = JSON.parse(raw);
			} catch (error) {
				console.error('Pizzax failed to parse legacy state!', key, error);
				return;
			}

			try {
				await set(key, value);
				try {
					localStorage.removeItem(key);
				} catch (error) {
					console.error('Pizzax failed to remove migrated legacy state!', key, error);
				}
			} catch (error) {
				console.error('Pizzax failed to migrate legacy state!', key, error);
			}
		};

		await migrateEntry(this.deviceStateKeyName);
		if ($i) {
			await migrateEntry(this.deviceAccountStateKeyName);
			await migrateEntry(this.registryCacheKeyName);
		}
	}
}
