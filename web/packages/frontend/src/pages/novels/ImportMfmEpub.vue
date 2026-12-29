<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div>
	<input ref="picker" type="file" hidden accept=".epub,application/epub+zip" @change="importBook">
	<MkButton rounded :disabled="busy" @click="picker?.click()">
		<i class="ti ti-file-import"></i> {{ t.importMfmEpub }}
	</MkButton>
	<div v-if="progress" role="status">{{ progress }}</div>
</div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onDeactivated, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { useRouter } from '@/router.js';
import { miunoApi } from '@/utility/misskey-api.js';

const t = i18n.ts._novels;
const router = useRouter();
const picker = ref<HTMLInputElement>();
const busy = ref(false);
const progress = ref('');
let controller: AbortController | null = null;

onBeforeUnmount(() => controller?.abort());
onDeactivated(() => controller?.abort());

async function importBook(): Promise<void> {
	const file = picker.value?.files?.[0];
	if (!file || !picker.value || busy.value) return;
	picker.value.value = '';
	busy.value = true;
	controller = new AbortController();
	const { signal } = controller;
	let bookId: string | undefined;
	try {
		const { readMfmEpub, EpubTooLarge, importChapters } = await import('./epub-import.js');
		const book = await readMfmEpub(file).catch(async (error: unknown) => {
			if (!signal.aborted) await os.alert({ type: 'error', text: error instanceof EpubTooLarge ? t.largeMfmEpub : t.invalidMfmEpub });
			return null;
		});
		if (!book || signal.aborted) return;
		const { title, description, chapters } = book;
		const { canceled } = await os.confirm({
			type: 'question',
			text: i18n.tsx._novels.confirmMfmEpub({ title: `<plain>${title.replaceAll('<', '＜')}</plain>`, n: chapters.length }),
		});
		signal.throwIfAborted();
		if (canceled) return;
		progress.value = `0 / ${chapters.length}`;
		// Create does not accept draft. Keep the empty book free of manuscript data until the draft update succeeds.
		const created = await miunoApi('miuno/books/create', { title: i18n.ts.draft, description: '' });
		await miunoApi('miuno/books/update', { bookId: created.id, title, description, draft: true });
		bookId = created.id;
		await importChapters(bookId, chapters, signal, (count, waiting) => {
			progress.value = `${count} / ${chapters.length}${waiting ? ' · ' + t.waitingMfmEpub : ''}`;
		});
	} catch {
		if (!signal.aborted) await os.alert({ type: 'error', text: bookId ? t.partialMfmEpub : t.saveError });
	} finally {
		progress.value = '';
		busy.value = false;
		controller = null;
	}
	if (bookId && !signal.aborted) router.push('/novels/books/:bookId', { params: { bookId } });
}
</script>
