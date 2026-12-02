/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, reactive, shallowReactive } from 'vue';
import { draftFields, draftValid, StudioError } from './api.js';
import type { Draft, Workspace, WriteCommand, WriteReceipt } from './api.js';

type Operation = WriteCommand['operation'];
type Status = 'clean' | 'dirty' | 'saving' | 'saved' | 'error' | 'conflict';
export type Recovery = {
	version: string;
	buffer: Draft;
	pending: WriteCommand | null;
	conflict: string | null;
};

const equal = (a: Draft, b: Draft) => a.title === b.title && a.summary === b.summary && a.body === b.body;

export function createEditor(
	workspace: Workspace,
	write: (command: WriteCommand) => Promise<WriteReceipt>,
	recovered?: Recovery,
	checkpoint: (recovery: Recovery | null) => void = () => {},
) {
	const buffer = reactive(draftFields(recovered?.buffer ?? workspace));
	const conflict = recovered?.conflict ?? (recovered && !recovered.pending && recovered.version !== workspace.version
		? 'VERSION_CONFLICT'
		: null);
	const state = shallowReactive({
		buffer,
		saved: draftFields(workspace),
		publishedRevisionId: workspace.publishedRevisionId,
		receipt: workspace as WriteReceipt,
		status: (conflict ? 'conflict' : recovered?.pending ? 'error' : 'clean') as Status,
		error: conflict ?? (recovered?.pending ? 'NETWORK' : null),
		pending: recovered?.pending ?? null,
		action: null as Operation | null,
		composing: false,
	});
	let timer: number | undefined;
	let active: Promise<boolean> | undefined;
	let disposed = false;

	const dirty = computed(() => !equal(buffer, state.saved));
	const unsettled = computed(() => dirty.value || state.pending != null || state.composing);
	const publicationState = computed(() => {
		if (state.pending?.operation === 'publish' || state.pending?.operation === 'withdraw') return 'unknown';
		if (state.receipt.activePublicationId == null) return 'private';
		if (state.publishedRevisionId == null) return 'unknown';
		return state.publishedRevisionId === state.receipt.draftRevisionId ? 'current' : 'behind';
	});

	function persist() {
		checkpoint(unsettled.value || state.status === 'conflict' ? {
			version: state.receipt.version,
			buffer: draftFields(buffer),
			pending: state.pending,
			conflict: state.status === 'conflict' ? state.error : null,
		} : null);
	}

	function schedule() {
		window.clearTimeout(timer);
		if (disposed || state.composing || state.action || active || state.pending || state.status === 'conflict') return;
		if (!dirty.value) {
			state.status = 'clean';
			state.error = null;
		} else if (draftValid(buffer)) {
			state.status = 'dirty';
			state.error = null;
			timer = window.setTimeout(() => { void save(); }, 1500);
		} else {
			state.status = 'error';
			state.error = 'LIMIT';
		}
	}

	function edit(field: keyof Draft, value: string) {
		if (disposed || state.action) return;
		buffer[field] = value;
		persist();
		schedule();
	}

	function compose(value: boolean) {
		state.composing = value;
		schedule();
	}

	function execute(command: WriteCommand): Promise<boolean> {
		window.clearTimeout(timer);
		state.pending = command;
		state.status = 'saving';
		state.error = null;
		persist();
		active = (async () => {
			try {
				const receipt = await write(command);
				if (disposed) return false;
				state.pending = null;
				// An idempotent replay can return a receipt older than the workspace
				// fetched on refresh. Keep the local text, and require reconciliation.
				if (BigInt(receipt.version) < BigInt(state.receipt.version)) {
					state.status = 'conflict';
					state.error = 'VERSION_CONFLICT';
					return false;
				}
				switch (command.operation) {
					case 'save':
						state.saved = draftFields(command.payload);
						if (receipt.activePublicationId !== state.receipt.activePublicationId) state.publishedRevisionId = undefined;
						break;
					case 'publish': state.publishedRevisionId = command.payload.draftRevisionId; break;
					case 'withdraw': state.publishedRevisionId = null; break;
				}
				state.receipt = receipt;
				state.status = dirty.value ? 'dirty' : 'saved';
				return true;
			} catch (error) {
				if (disposed) return false;
				state.status = error instanceof StudioError && error.status === 409 ? 'conflict' : 'error';
				state.error = error instanceof StudioError ? error.status === 401 ? 'AUTHENTICATION'
					: error.status === 403 ? 'PERMISSION' : error.status === 404 ? 'NOT_FOUND' : error.code
					: 'NETWORK';
				if (error instanceof StudioError && !error.retryable) state.pending = null;
				return false;
			} finally {
				active = undefined;
				if (!disposed) persist();
			}
		})();
		return active;
	}

	async function save() {
		if (disposed || state.composing || active || state.pending || state.status === 'conflict' || !dirty.value || !draftValid(buffer)) return;
		const ok = await execute({
			operation: 'save',
			payload: { ...draftFields(buffer), requestId: crypto.randomUUID(), expectedVersion: state.receipt.version },
		});
		if (ok && dirty.value) schedule();
	}

	async function act(operation: 'publish' | 'withdraw') {
		if (disposed || state.composing || state.action || state.status === 'conflict') return;
		if (!active && state.pending) return;
		state.action = operation;
		window.clearTimeout(timer);
		try {
			if (active && !await active) return;
			if (disposed) return;
			if (operation === 'publish') {
				await save();
				if (disposed || dirty.value || !state.saved.title.trim() || !state.saved.body.trim()) return;
			}
			const versioned = { requestId: crypto.randomUUID(), expectedVersion: state.receipt.version };
			const ok = await execute(operation === 'publish'
				? { operation, payload: { ...versioned, draftRevisionId: state.receipt.draftRevisionId } }
				: { operation, payload: versioned });
			if (ok && dirty.value) {
				state.action = null;
				schedule();
			}
		} finally {
			state.action = null;
		}
	}

	async function retry() {
		if (disposed || active || state.composing || state.action || state.status === 'conflict') return;
		if (state.pending) {
			state.action = state.pending.operation;
			try {
				if (!await execute(state.pending)) return;
			} finally {
				state.action = null;
			}
		}
		await save();
	}

	function dispose() {
		disposed = true;
		window.clearTimeout(timer);
	}

	if (recovered && !conflict && !recovered.pending) schedule();
	return { state, dirty, unsettled, publicationState, edit, compose, act, retry, dispose };
}
