/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { selectFile } from '@/utility/drive.js';

export async function selectBookCover(ev: PointerEvent) {
	try {
		const file = await selectFile({ anchorElement: ev.currentTarget ?? ev.target, multiple: false });
		if (!file) return null;
		if (file.isSensitive || !file.type.startsWith('image/')) {
			os.alert({
				type: 'error',
				text: file.isSensitive ? i18n.ts.cannotUploadBecauseInappropriate : i18n.ts.cannotUploadBecauseUnallowedFileType,
			});
			return null;
		}
		return file;
	} catch {
		// The shared picker handles cancellation and upload errors.
		return null;
	}
}
