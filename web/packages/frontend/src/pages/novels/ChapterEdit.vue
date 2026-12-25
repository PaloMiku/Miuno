<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 780px;">
		<MkA class="_link" :to="bookPath(props.bookId)">
			<i class="ti ti-chevron-left"></i> {{ t.catalog }}
		</MkA>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="failed" @retry="initialize"/>
		<MkResult v-else-if="denied" type="error" :text="t.ownerOnly"/>
		<template v-else-if="ready">
			<div v-if="book" :class="$style.heading">
				<small>{{ t.newChapter }}</small>
				<h1>{{ book.title }}</h1>
			</div>
			<MkInfo v-if="restoredLocalDraft">{{ t.localDraftRestored }}</MkInfo>
			<MkInfo v-if="localDraftUnavailable" warn>{{ t.localDraftUnavailable }}</MkInfo>
			<MkInput v-model="title" :disabled="busy" :max="150">
				<template #label>{{ t.chapterTitle }}</template>
			</MkInput>
			<MkTextarea v-model="body" :disabled="busy" tall>
				<template #label>{{ t.body }}</template>
				<template #caption>{{ bodyLength.toLocaleString() }} / 50,000 {{ t.characters }}</template>
			</MkTextarea>
			<div class="_buttons">
				<MkButton primary :disabled="invalid || !body.trim() || busy" :wait="busy" @click="publish">
					{{ t.publishChapter }}
				</MkButton>
				<MkButton :disabled="invalid || busy" :wait="busy" @click="saveDraft">
					{{ t.saveDraft }}
				</MkButton>
			</div>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue';
import { miunoApi } from '@/utility/misskey-api.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkResult from '@/components/global/MkResult.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import { bookPath, fetchBook } from './books.js';
import type { BookDetail } from './books.js';
import {
	readNewChapterLocalDraft,
	removeNewChapterLocalDraft,
	writeNewChapterLocalDraft,
} from './chapter-draft.js';

const props = defineProps<{ bookId: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const book = ref<BookDetail | null>(null);
const title = ref('');
const body = ref('');
const loading = ref(false);
const failed = ref(false);
const denied = ref(false);
const busy = ref(false);
const ready = ref(false);
const localDraftUnavailable = ref(false);
const restoredLocalDraft = ref(false);

let controller: AbortController | null = null;
let generation = 0;
let activeAccountId: string | null = null;
let activeBookId: string | null = null;
let draftSaveTimer: number | null = null;
let hasWrittenLocalDraft = false;
let userModified = false;
let lastObservedContent = '';

const titleLength = computed(() => Array.from(title.value).length);
const bodyLength = computed(() => Array.from(body.value).length);
const invalid = computed(() => !title.value.trim() || titleLength.value > 150 || bodyLength.value > 50000);

function contentSignature(): string {
	return JSON.stringify([title.value, body.value]);
}

function syncObservedContent(): void {
	lastObservedContent = contentSignature();
}

function cancelDraftSaveTimer(): void {
	if (draftSaveTimer != null) {
		window.clearTimeout(draftSaveTimer);
		draftSaveTimer = null;
	}
}

function persistLocalDraft(): boolean {
	if (!ready.value || activeAccountId == null || activeBookId == null) return false;
	if (title.value === '' && body.value === '') {
		if (hasWrittenLocalDraft) {
			removeNewChapterLocalDraft(activeAccountId, activeBookId);
			hasWrittenLocalDraft = false;
		}
		userModified = false;
		localDraftUnavailable.value = false;
		return true;
	}
	const saved = writeNewChapterLocalDraft(activeAccountId, activeBookId, title.value, body.value);
	if (saved) {
		hasWrittenLocalDraft = true;
		userModified = false;
	}
	localDraftUnavailable.value = !saved;
	return saved;
}

function flushLocalDraft(): void {
	cancelDraftSaveTimer();
	if (ready.value && userModified) persistLocalDraft();
}

async function initialize(): Promise<void> {
	flushLocalDraft();
	const run = ++generation;
	controller?.abort();
	controller = null;
	cancelDraftSaveTimer();
	ready.value = false;
	loading.value = true;
	failed.value = false;
	denied.value = false;
	localDraftUnavailable.value = false;
	restoredLocalDraft.value = false;
	book.value = null;
	title.value = '';
	body.value = '';
	activeAccountId = null;
	activeBookId = null;
	hasWrittenLocalDraft = false;
	userModified = false;
	syncObservedContent();

	const current = new AbortController();
	controller = current;
	try {
		const loaded = await fetchBook(props.bookId, current.signal);
		if (run !== generation || current.signal.aborted) return;
		if ($i?.id !== loaded.authorId) {
			denied.value = true;
			return;
		}
		book.value = loaded;
		activeAccountId = $i.id;
		activeBookId = loaded.id;

		const local = readNewChapterLocalDraft(activeAccountId, activeBookId);
		if (local != null && (local.title !== '' || local.body !== '')) {
			title.value = local.title;
			body.value = local.body;
			hasWrittenLocalDraft = true;
			restoredLocalDraft.value = true;
		}
		syncObservedContent();
		ready.value = true;
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

async function save(draft: boolean): Promise<void> {
	if (invalid.value || busy.value || activeAccountId == null || activeBookId == null) return;
	if (!draft && body.value.trim() === '') return;

	const accountId = activeAccountId;
	const bookId = activeBookId;
	const run = generation;
	busy.value = true;
	flushLocalDraft();
	try {
		const saved = await miunoApi('miuno/books/chapters/create', {
			bookId,
			title: title.value,
			body: body.value,
			draft,
		});
		if (run !== generation) return;
		cancelDraftSaveTimer();
		removeNewChapterLocalDraft(accountId, bookId);
		hasWrittenLocalDraft = false;
		userModified = false;
		ready.value = false;
		if (draft) {
			router.push('/novels/books/:bookId', { params: { bookId } });
		} else {
			router.push('/novels/:novelId', { params: { novelId: saved.id } });
		}
	} catch {
		if (run === generation) {
			os.alert({ type: 'error', text: t.saveError });
			persistLocalDraft();
		}
	} finally {
		if (run === generation) busy.value = false;
	}
}

function publish(): void {
	void save(false);
}

function saveDraft(): void {
	void save(true);
}

watch([title, body], () => {
	const signature = contentSignature();
	if (signature === lastObservedContent) return;
	lastObservedContent = signature;
	userModified = true;
	if (!ready.value || busy.value) return;
	cancelDraftSaveTimer();
	draftSaveTimer = window.setTimeout(() => {
		draftSaveTimer = null;
		persistLocalDraft();
	}, 300);
});

watch([() => props.bookId, () => $i?.id], () => {
	void initialize();
}, { immediate: true });

function onPageHide(): void {
	flushLocalDraft();
}

window.addEventListener('pagehide', onPageHide);

onDeactivated(() => {
	flushLocalDraft();
});

onBeforeUnmount(() => {
	window.removeEventListener('pagehide', onPageHide);
	flushLocalDraft();
	generation++;
	controller?.abort();
	cancelDraftSaveTimer();
});

definePage(() => ({
	title: t.newChapter,
	icon: 'ti ti-file-plus',
}));
</script>

<style lang="scss" module>
.heading {
	overflow-wrap: anywhere;

	small {
		color: var(--MI_THEME-accent);
		font-weight: bold;
	}

	h1 {
		margin: 4px 0 0;
		font-size: 1.35em;
		line-height: 1.4;
	}
}
</style>
