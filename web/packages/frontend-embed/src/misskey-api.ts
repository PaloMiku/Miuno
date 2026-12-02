/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as Misskey from 'misskey-js';
import { ref } from 'vue';
import { url } from '@@/js/config.js';
import { MiunoApiError, MiunoClient, operations } from '../../../../sdk/typescript/src/miuno.js';
import type { OperationName } from '../../../../sdk/typescript/src/miuno.js';

export const pendingApiRequestsCount = ref(0);

const unknownApiEndpoint = () => ({
	code: 'UNKNOWN_API_ENDPOINT',
	message: 'Unknown API endpoint.',
	id: '2ca3b769-540a-4f08-9dd5-b5a825b6d0f1',
});

const nativeRequest: typeof globalThis['fetch'] = (input, init) => window['fetch'](input, {
	...init,
	credentials: 'omit',
	cache: init?.method === 'GET' ? 'default' : 'no-cache',
});

const anonymousMiuno = new MiunoClient({ origin: url, ['fetch']: nativeRequest });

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

function requestMiuno<T>(endpoint: string, data: unknown, signal?: AbortSignal): Promise<T> {
	const token = (data as { i?: string | null } | null)?.i;
	const client = signal == null && token == null
		? anonymousMiuno
		: new MiunoClient({
			origin: url,
			token: token ?? undefined,
			['fetch']: signal == null ? nativeRequest : (input, init) => nativeRequest(input, { ...init, signal }),
		});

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
	>(endpoint: E, data: P = {} as any, signal?: AbortSignal): Promise<_ResT> {
	if (endpoint.includes('://')) throw new Error('invalid endpoint');
	if (isMiunoOperation(endpoint)) return requestMiuno(endpoint, data, signal) as Promise<_ResT>;
	return Promise.reject(unknownApiEndpoint());
}

// Implements the legacy GET call shape using registered v1 operations.
export function misskeyApiGet<
	ResT = void,
	E extends keyof Misskey.Endpoints = keyof Misskey.Endpoints,
	P extends Misskey.Endpoints[E]['req'] = Misskey.Endpoints[E]['req'],
	_ResT = ResT extends void ? Misskey.api.SwitchCaseResponseType<E, P> : ResT,
>(endpoint: E, data: P = {} as any): Promise<_ResT> {
	if (endpoint.includes('://')) throw new Error('invalid endpoint');
	if (isMiunoOperation(endpoint)) return requestMiuno(endpoint, data) as Promise<_ResT>;
	return Promise.reject(unknownApiEndpoint());
}
