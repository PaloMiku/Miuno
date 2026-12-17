/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ref } from 'vue';
import { importHistory } from '../../services/chat/backup.js';
import type { TranslationKey, TranslationMessage } from '../../i18n/index.js';

/** `reason` 为失败原因的文案 key，展示时按当前语言翻译后填入 `message` 参数。 */
export type Status = (TranslationMessage & { error?: boolean; reason?: TranslationKey }) | null;

/** 选文件后先提示覆盖；确认后才检查文件并执行导入，任何错误都提示导入失败。 */
export const useHistoryImport = () => {
	const file = ref<File | null>(null);
	const progress = ref<{ processed: number; total?: number } | null>(null);
	const status = ref<Status>(null);
	let importing = false;

	const confirm = async () => {
		if (!file.value || importing) {
			return;
		}
		importing = true;
		const selected = file.value;
		file.value = null;
		progress.value = { processed: 0 };
		status.value = null;
		try {
			const count = await importHistory(selected, (processed, total) => {
				progress.value = { processed, total };
			});
			status.value = { key: count === 1 ? 'historyImportedOne' : 'historyImported', params: { count } };
		} catch {
			status.value = { key: 'historyImportFailed', error: true };
		} finally {
			importing = false;
			progress.value = null;
		}
	};

	return {
		file,
		progress,
		status,
		busy: () => progress.value !== null,
		select: (value: File) => (file.value = value),
		cancel: () => (file.value = null),
		confirm,
	};
};
