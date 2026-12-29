<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 820px; --MI_SPACER-min: 12px; --MI_SPACER-max: 20px;">
		<template v-if="loading || failed || denied">
			<MkA class="_link" :class="$style.back" :to="bookPath(props.bookId)">
				<i class="ti ti-chevron-left"></i>
				<span>{{ book?.title ?? t.catalog }}</span>
			</MkA>
			<MkLoading v-if="loading"/>
			<MkError v-else-if="failed" @retry="initialize"/>
			<MkResult v-else type="error" :text="t.ownerOnly"/>
		</template>
		<template v-else-if="ready">
			<div v-if="restoredLocalDraft || localDraftUnavailable" class="_gaps_s">
				<MkInfo v-if="restoredLocalDraft">{{ t.localDraftRestored }}</MkInfo>
				<MkInfo v-if="localDraftUnavailable" warn>{{ t.localDraftUnavailable }}</MkInfo>
			</div>

			<ManuscriptEditor
				:key="editorKey"
				v-model:title="title"
				v-model:body="body"
				v-model:afterword="afterword"
				:titleLabel="t.chapterTitle"
				:bodyLabel="t.body"
				:editLabel="i18n.ts.edit"
				:previewLabel="i18n.ts.preview"
				:author="book?.username"
				:titleLimit="150"
				:charactersLabel="t.characters"
				:disabled="busy"
				:bodyInvalid="bodyLength > 50000"
			>
				<template v-if="volumeOptions.length > 1" #volume>
					<MkSelect v-model="selectedVolume" :items="volumeOptions"/>
				</template>
				<template #back>
					<MkA class="_link" :class="$style.back" :to="bookPath(props.bookId)">
						<i class="ti ti-chevron-left"></i>
						<span>{{ book?.title ?? t.catalog }}</span>
					</MkA>
				</template>
			</ManuscriptEditor>
		</template>
	</div>
	<template #footer>
		<ManuscriptFooter
			v-if="ready"
			:count="bodyLength"
			:limit="50000"
			:charactersLabel="t.characters"
		>
			<MkButton
				primary
				:disabled="invalid || !body.trim() || busy"
				:wait="busy"
				@click="publish"
			>
				<i class="ti ti-device-floppy"></i>
				{{ t.publishChapter }}
			</MkButton>
			<MkButton
				iconOnly
				:disabled="!hasMoreActions"
				:title="i18n.ts.more"
				:aria-label="i18n.ts.more"
				@click="openMore"
			>
				<i class="ti ti-dots"></i>
			</MkButton>
		</ManuscriptFooter>
	</template>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue';
import ManuscriptFooter from './ManuscriptFooter.vue';
import ManuscriptEditor from './ManuscriptEditor.vue';
import { bookPath, fetchBook, fetchBookVolumes } from './books.js';
import {
	readNewChapterLocalDraft,
	removeNewChapterLocalDraft,
	writeNewChapterLocalDraft,
} from './chapter-draft.js';
import type { MenuItem } from '@/types/menu.js';
import type { BookDetail, BookVolume } from './books.js';
import { miunoApi } from '@/utility/misskey-api.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkResult from '@/components/global/MkResult.vue';
import MkSelect from '@/components/MkSelect.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';

const props = defineProps<{ bookId: string; volumeId?: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const book = ref<BookDetail | null>(null);
const title = ref('');
const body = ref('');
const afterword = ref('');
const volumeId = ref<string | null>(null);
const volumes = ref<BookVolume[]>([]);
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
const afterwordLength = computed(() => Array.from(afterword.value).length);
const invalid = computed(() => !title.value.trim() || titleLength.value > 150 || bodyLength.value > 50000 || afterwordLength.value > 5000);
const hasMoreActions = computed(() => !invalid.value && !busy.value);
const editorKey = computed(() => `${$i?.id ?? ''}:${props.bookId}`);
const volumeOptions = computed(() => [
	{ label: t.noVolume, value: '' },
	...volumes.value.map(volume => ({ label: volume.title, value: volume.id })),
]);
const selectedVolume = computed({
	get: () => volumeId.value ?? '',
	set: (value: string) => {
		volumeId.value = value === '' ? null : value;
	},
});

function contentSignature(): string {
	return JSON.stringify([title.value, body.value, afterword.value, volumeId.value]);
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
	if (title.value === '' && body.value === '' && afterword.value === '') {
		if (hasWrittenLocalDraft) {
			removeNewChapterLocalDraft(activeAccountId, activeBookId);
			hasWrittenLocalDraft = false;
		}
		userModified = false;
		localDraftUnavailable.value = false;
		return true;
	}
	const saved = writeNewChapterLocalDraft(activeAccountId, activeBookId, title.value, body.value, afterword.value, volumeId.value);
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
	afterword.value = '';
	volumeId.value = null;
	volumes.value = [];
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
		volumes.value = await fetchBookVolumes(loaded.id, current.signal).catch(() => []);
		if (run !== generation || current.signal.aborted) return;

		const local = readNewChapterLocalDraft(activeAccountId, activeBookId);
		if (local != null && (local.title !== '' || local.body !== '' || (local.afterword ?? '') !== '')) {
			title.value = local.title;
			body.value = local.body;
			afterword.value = local.afterword ?? '';
			volumeId.value = local.volumeId != null && volumes.value.some(volume => volume.id === local.volumeId) ? local.volumeId : null;
			hasWrittenLocalDraft = true;
			restoredLocalDraft.value = true;
		} else if (props.volumeId != null && volumes.value.some(volume => volume.id === props.volumeId)) {
			volumeId.value = props.volumeId;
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
			afterword: afterword.value,
			volumeId: volumeId.value,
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

function openMore(ev: PointerEvent): void {
	if (!hasMoreActions.value) return;
	const menuItems: MenuItem[] = [{
		text: t.saveDraft,
		icon: 'ti ti-file',
		action: () => { void save(true); },
	}];
	os.popupMenu(menuItems, ev.currentTarget ?? ev.target);
}

watch([title, body, afterword, volumeId], () => {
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
.back {
	display: inline-flex;
	align-items: flex-start;
	gap: 4px;
	max-width: 100%;
	min-width: 0;
	overflow-wrap: anywhere;

	> i {
		flex-shrink: 0;
		margin-top: 0.2em;
	}

	> span {
		min-width: 0;
	}
}
</style>
