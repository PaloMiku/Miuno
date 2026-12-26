<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 700px;">
		<MkA class="_link" :to="props.bookId ? bookPath(props.bookId) : '/novels'">
			<i class="ti ti-chevron-left"></i>
			{{ props.bookId ? t.catalog : t.name }}
		</MkA>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="failed" @retry="load"/>
		<MkResult v-else-if="denied" type="error" :text="t.ownerOnly"/>
		<template v-else-if="ready">
			<MkInput v-model="title" :disabled="busy" :max="150">
				<template #label>{{ t.bookTitle }}</template>
			</MkInput>
			<MkTextarea v-model="description" :disabled="busy" tall>
				<template #label>{{ t.description }}</template>
				<template #caption>{{ descriptionLength.toLocaleString() }} / 2,000 {{ t.characters }}</template>
			</MkTextarea>
			<div class="_buttons">
				<MkButton primary :disabled="invalid || busy" :wait="busy" @click="save">
					<i class="ti ti-device-floppy"></i> {{ props.bookId ? i18n.ts.save : t.createBook }}
				</MkButton>
			</div>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { miunoApi } from '@/utility/misskey-api.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInput from '@/components/MkInput.vue';
import MkResult from '@/components/global/MkResult.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import { bookPath, fetchBook } from './books.js';

const props = defineProps<{ bookId?: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const title = ref('');
const description = ref('');
const loading = ref(false);
const failed = ref(false);
const denied = ref(false);
const busy = ref(false);
const ready = ref(false);

let controller: AbortController | null = null;
let generation = 0;

const titleLength = computed(() => Array.from(title.value).length);
const descriptionLength = computed(() => Array.from(description.value).length);
const invalid = computed(() => !title.value.trim() || titleLength.value > 150 || descriptionLength.value > 2000);

async function load(): Promise<void> {
	const run = ++generation;
	controller?.abort();
	controller = null;
	loading.value = false;
	failed.value = false;
	denied.value = false;
	ready.value = false;
	title.value = '';
	description.value = '';

	if (props.bookId == null) {
		ready.value = true;
		return;
	}

	const current = new AbortController();
	controller = current;
	loading.value = true;
	try {
		const book = await fetchBook(props.bookId, current.signal);
		if (run !== generation || current.signal.aborted) return;
		if ($i?.id !== book.authorId) {
			denied.value = true;
			return;
		}
		title.value = book.title;
		description.value = book.description;
		ready.value = true;
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

async function save(): Promise<void> {
	if (invalid.value || busy.value || !ready.value) return;
	busy.value = true;
	try {
		const data = { title: title.value, description: description.value };
		const saved = props.bookId == null
			? await miunoApi('miuno/books/create', data)
			: await miunoApi('miuno/books/update', { ...data, bookId: props.bookId });
		router.push('/novels/books/:bookId', { params: { bookId: saved.id } });
	} catch {
		os.alert({ type: 'error', text: t.saveError });
	} finally {
		busy.value = false;
	}
}

watch([() => props.bookId, () => $i?.id], load, { immediate: true });

onBeforeUnmount(() => {
	generation++;
	controller?.abort();
});

definePage(() => ({
	title: props.bookId ? t.editBook : t.createBook,
	icon: 'ti ti-book',
}));
</script>
