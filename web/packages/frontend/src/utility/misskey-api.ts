/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as Misskey from 'misskey-js';
import { ref } from 'vue';
import { url } from '@@/js/config.js';
import { MIUNO_API_BASE, MiunoApiError, MiunoClient, operations } from '../../../../../sdk/typescript/src/miuno.js';
import type { OperationInputs, OperationName, OperationOutputs } from '../../../../../sdk/typescript/src/miuno.js';
import { $i } from '@/i.js';

export const pendingApiRequestsCount = ref(0);

const unknownApiEndpoint = () => ({
	code: 'UNKNOWN_API_ENDPOINT',
	message: 'Unknown API endpoint.',
	id: '2ca3b769-540a-4f08-9dd5-b5a825b6d0f1',
});

const nativeFetch: typeof globalThis.fetch = (input, init) => window.fetch(input, {
	...init,
	credentials: 'omit',
	cache: init?.method === 'GET' ? 'default' : 'no-cache',
});

const miuno = new MiunoClient({
	origin: url,
	token: () => $i?.token,
	fetch: nativeFetch,
});

const anonymousMiuno = new MiunoClient({ origin: url, fetch: nativeFetch });

function withPending<T>(request: () => Promise<T>): Promise<T> {
	pendingApiRequestsCount.value++;
	try {
		return request().finally(() => {
			pendingApiRequestsCount.value--;
		});
	} catch (error) {
		pendingApiRequestsCount.value--;
		throw error;
	}
}

function isMiunoOperation(endpoint: string): endpoint is OperationName {
	return Object.hasOwn(operations, endpoint);
}

function requestMiuno<T>(endpoint: string, data: unknown, token?: string | null, signal?: AbortSignal): Promise<T> {
	let client = miuno;
	if (signal != null) {
		let requestToken: string | (() => string | undefined) | undefined;
		if (token === null) {
			requestToken = undefined;
		} else if (token !== undefined) {
			requestToken = token;
		} else if ($i == null && (data as { i?: string | null } | null)?.i !== undefined) {
			requestToken = (data as { i?: string | null }).i ?? undefined;
		} else {
			requestToken = () => $i?.token;
		}
		client = new MiunoClient({
			origin: url,
			token: requestToken,
			fetch: (input, init) => nativeFetch(input, { ...init, signal }),
		});
	} else if (token === null) {
		client = anonymousMiuno;
	} else if (token !== undefined && token !== $i?.token) {
		client = new MiunoClient({ origin: url, token, fetch: nativeFetch });
	} else if ($i == null && (data as { i?: string | null } | null)?.i !== undefined) {
		const credential = (data as { i?: string | null }).i;
		client = credential == null
			? anonymousMiuno
			: new MiunoClient({ origin: url, token: credential, fetch: nativeFetch });
	}

	return withPending(() => client.request(endpoint as OperationName, data as never) as Promise<T>)
		.catch((error: unknown) => {
			if (error instanceof MiunoApiError) {
				const apiError = (error.answer as { error?: unknown } | null)?.error;
				if (apiError !== undefined) throw apiError;
			}
			throw error;
		});
}

// Keeps the existing client call shape while dispatching only registered v1 operations.
export function misskeyApi<
	ResT = void,
	E extends keyof Misskey.Endpoints = keyof Misskey.Endpoints,
	P extends Misskey.Endpoints[E]['req'] = Misskey.Endpoints[E]['req'],
	_ResT = ResT extends void ? Misskey.api.SwitchCaseResponseType<E, P> : ResT,
>(
	endpoint: E,
	data: P & { i?: string | null; } = {} as any,
	token?: string | null,
	signal?: AbortSignal,
): Promise<_ResT> {
	if (endpoint.includes('://')) throw new Error('invalid endpoint');
	if (isMiunoOperation(endpoint)) return requestMiuno(endpoint, data, token, signal) as Promise<_ResT>;
	return Promise.reject(unknownApiEndpoint());
}

// Implements the legacy GET call shape using registered v1 operations.
export function misskeyApiGet<
	ResT = void,
	E extends keyof Misskey.Endpoints = keyof Misskey.Endpoints,
	P extends Misskey.Endpoints[E]['req'] = Misskey.Endpoints[E]['req'],
	_ResT = ResT extends void ? Misskey.api.SwitchCaseResponseType<E, P> : ResT,
>(
	endpoint: E,
	data: P = {} as any,
): Promise<_ResT> {
	if (isMiunoOperation(endpoint)) return requestMiuno(endpoint, data, null) as Promise<_ResT>;
	if (endpoint === 'clear-browser-cache') {
		return withPending(() => nativeFetch(new URL(`${MIUNO_API_BASE}/client/cache`, url), { method: 'DELETE' }).then((res) => {
			if (res.status === 204) return undefined as _ResT;
			throw new Error(`Miuno browser cache request failed with status ${res.status}`);
		}));
	}
	return Promise.reject(unknownApiEndpoint());
}

// Use the generated Miuno v1 contract for native operations that have no Misskey endpoint type.
export function miunoApi<E extends OperationName>(
	endpoint: E,
	data: OperationInputs[E],
	token?: string | null,
	signal?: AbortSignal,
): Promise<OperationOutputs[E]> {
	return requestMiuno(endpoint, data, token, signal) as Promise<OperationOutputs[E]>;
}
