/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { markRaw } from 'vue';

type PreprocessItem = {
	aborted: boolean;
	preprocessedFile?: Blob | null;
};

export function finalizePreprocessedFile(
	item: PreprocessItem,
	createFile: () => Blob | File,
	updateObjectUrls: (file: Blob | File) => void,
): boolean {
	if (item.aborted) return false;

	const file = createFile();
	updateObjectUrls(file);
	item.preprocessedFile = markRaw(file);
	return true;
}
