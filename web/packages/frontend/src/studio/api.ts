/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { apiUrl } from '@@/js/config.js';
import { pendingApiRequestsCount } from '@/utility/misskey-api.js';

export type Draft = { title: string; summary: string; body: string };
export type WriteReceipt = {
	contentId: string;
	draftRevisionId: string;
	activePublicationId: string | null;
	version: string;
};
export type WorkspaceSummary = WriteReceipt & Omit<Draft, 'body'> & { kind: 'document'; updatedAt: string };
export type Workspace = WorkspaceSummary & {
	body: string;
	bodyFormat: 'plain_text';
	// Older servers omit the field, which leaves the association unknown.
	publishedRevisionId?: string | null;
};
export type Publication = Draft & {
	contentId: string;
	publicationId: string;
	kind: 'document';
	bodyFormat: 'plain_text';
	audience: 'public';
	publishedAt: string;
	author: { id: string; username: string };
};
type RequestKey = { requestId: string };
type Versioned = RequestKey & { expectedVersion: string };
export type WriteCommand =
	| { operation: 'save'; payload: Readonly<Versioned & Draft> }
	| { operation: 'publish'; payload: Readonly<Versioned & { draftRevisionId: string }> }
	| { operation: 'withdraw'; payload: Readonly<Versioned> };

export const emptyDraft: Draft = { title: '', summary: '', body: '' };

export class StudioError extends Error {
	constructor(public readonly status: number, public readonly code: string) {
		super(code);
	}

	get retryable() {
		return this.status === 0 || this.status === 429 || this.status >= 500;
	}
}

async function request<T>(method: string, path: string, token: string | undefined, signal?: AbortSignal, payload?: object): Promise<T> {
	const headers = new Headers();
	if (token) headers.set('Authorization', `Bearer ${token}`);
	if (payload) headers.set('Content-Type', 'application/json');

	pendingApiRequestsCount.value++;
	try {
		const timeout = AbortSignal.timeout(12_000);
		const response = await window.fetch(`${apiUrl}/miuno/v1/studio${path}`, {
			method,
			headers,
			body: payload ? JSON.stringify(payload) : undefined,
			credentials: 'omit',
			cache: 'no-store',
			signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
		});
		if (!response.ok) {
			const result: { error?: { code?: string } } | null = await response.json().catch(() => null);
			throw new StudioError(response.status, result?.error?.code ?? 'HTTP_ERROR');
		}
		return await response.json() as T;
	} catch (error) {
		if (error instanceof StudioError) throw error;
		throw new StudioError(0, signal?.aborted ? 'ABORTED' : 'NETWORK');
	} finally {
		pendingApiRequestsCount.value--;
	}
}

const documentPath = (id: string) => `/documents/${encodeURIComponent(id)}`;

export const studioApi = {
	createDraft: (token: string, payload: Readonly<RequestKey & Draft>, signal?: AbortSignal) =>
		request<WriteReceipt>('POST', '/documents', token, signal, payload),
	listOwned: (token: string, cursor: string | null, signal?: AbortSignal) =>
		request<{ items: WorkspaceSummary[]; nextCursor: string | null }>('GET', '/documents' + (cursor ? `?cursor=${encodeURIComponent(cursor)}` : ''), token, signal),
	getWorkspace: (token: string, id: string, signal?: AbortSignal) =>
		request<Workspace>('GET', documentPath(id), token, signal),
	saveDraft: (token: string, id: string, payload: Extract<WriteCommand, { operation: 'save' }>['payload'], signal?: AbortSignal) =>
		request<WriteReceipt>('PATCH', documentPath(id), token, signal, payload),
	publish: (token: string, id: string, payload: Extract<WriteCommand, { operation: 'publish' }>['payload'], signal?: AbortSignal) =>
		request<WriteReceipt>('POST', `${documentPath(id)}/publish`, token, signal, payload),
	withdraw: (token: string, id: string, payload: Extract<WriteCommand, { operation: 'withdraw' }>['payload'], signal?: AbortSignal) =>
		request<WriteReceipt>('POST', `${documentPath(id)}/withdraw`, token, signal, payload),
	getPublication: (id: string, token?: string, signal?: AbortSignal) =>
		request<Publication>('GET', `/publications/${encodeURIComponent(id)}`, token, signal),
};

export function draftFields(draft: Draft): Draft {
	return { title: draft.title, summary: draft.summary, body: draft.body };
}

export function draftValid(draft: Draft) {
	return [...draft.title].length <= 256 && [...draft.summary].length <= 1024 && new TextEncoder().encode(draft.body).length <= 65_536;
}
