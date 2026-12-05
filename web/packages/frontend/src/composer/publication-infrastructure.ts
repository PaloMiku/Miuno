/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';
import { misskeyApi } from '@/utility/misskey-api.js';

export function createNote(request: Misskey.entities.NotesCreateRequest & { lottery?: import('./publication.js').NoteLotteryOptions }, token?: string) {
	return misskeyApi('notes/create', request, token);
}
