/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';
import * as os from '@/os.js';
import { misskeyApi } from '@/utility/misskey-api.js';

export function updateDriveFile(fileId: string, changes: {
	name?: Misskey.entities.DriveFile['name'];
	isSensitive?: Misskey.entities.DriveFile['isSensitive'];
	comment?: Misskey.entities.DriveFile['comment'];
}) {
	return misskeyApi('drive/files/update', { fileId, ...changes });
}

export function deleteDriveFile(fileId: string) {
	return os.apiWithDialog('drive/files/delete', { fileId });
}
