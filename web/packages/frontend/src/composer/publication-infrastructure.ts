/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';
import type { OperationInputs } from '../../../../../sdk/typescript/src/miuno.js';
import { misskeyApi, miunoApi } from '@/utility/misskey-api.js';
import type { ComposerEditRequest } from './publication.js';

export function createNote(request: Misskey.entities.NotesCreateRequest & { lottery?: import('./publication.js').NoteLotteryOptions }, token?: string) {
	return misskeyApi('notes/create', request, token);
}

export function editNote(request: ComposerEditRequest) {
	return miunoApi('notes/edit', {
		noteId: request.noteId,
		text: request.text,
		cw: request.cw,
		fileIds: request.fileIds,
		poll: request.poll as OperationInputs['notes/edit']['poll'],
	});
}
