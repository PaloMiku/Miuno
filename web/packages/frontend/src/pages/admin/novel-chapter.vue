<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<template #leading>
		<MkA :class="$style.backLink" :to="chapter?.bookId ? bookAdminPath(chapter.bookId) : '/admin/novels'" :aria-label="t.adminTitle" :title="t.adminTitle">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 900px;">
		<MkA class="_link" :to="chapter?.bookId ? bookAdminPath(chapter.bookId) : '/admin/novels'">
			<i class="ti ti-chevron-left"></i> {{ chapter?.bookTitle ?? t.adminBackToList }}
		</MkA>
		<MkLoading v-if="loading && chapter == null"/>
		<MkError v-else-if="failed && chapter == null" @retry="load"/>
		<template v-else-if="chapter">
			<section :class="$style.overview">
				<div :class="$style.titleRow">
					<h1>{{ chapter.title }}</h1>
					<span v-if="chapter.draft" :class="$style.draftBadge">{{ i18n.ts.draft }}</span>
				</div>
				<div :class="$style.meta">
					<span><i class="ti ti-user"></i> <MkA class="_link" :to="'/admin/user/' + chapter.authorId">@{{ chapter.username }}</MkA></span>
					<span><i class="ti ti-book"></i> {{ chapter.bookTitle }}</span>
					<span v-if="chapter.authorSuspended" :class="$style.warnBadge">{{ t.adminSuspendedAuthor }}</span>
					<span v-if="chapter.authorDeleted" :class="$style.dangerBadge">{{ t.adminDeletedAuthor }}</span>
				</div>
				<div :class="$style.links">
					<MkA class="_link" :to="bookAdminPath(chapter.bookId)"><i class="ti ti-book-2"></i> {{ t.adminBookDetail }}</MkA>
					<span :class="$style.id">ID: {{ chapter.id }}</span>
				</div>
			</section>

			<section class="_panel" :class="$style.panel">
				<header :class="$style.panelHeader">
					<strong><i class="ti ti-edit"></i> {{ t.adminChapterInfo }}</strong>
				</header>
				<div class="_gaps">
					<MkInput v-model="title" :disabled="saving" :max="150">
						<template #label>{{ t.chapterTitle }}</template>
					</MkInput>
					<MkInput v-model="series" :disabled="saving" :max="100">
						<template #label>{{ t.series }}</template>
						<template #caption>{{ seriesLength.toLocaleString() }} / 100 {{ t.characters }}</template>
					</MkInput>
					<div v-if="volumeOptions.length > 1" :class="$style.volumeField">
						<MkSelect v-model="selectedVolume" :disabled="saving" :items="volumeOptions">
							<template #label>{{ t.selectVolume }}</template>
						</MkSelect>
					</div>
					<MkTextarea v-model="body" :disabled="saving" tall>
						<template #label>{{ t.body }}</template>
						<template #caption>{{ bodyLength.toLocaleString() }} / 50,000 {{ t.characters }}</template>
					</MkTextarea>
					<MkSwitch v-model="draft" :disabled="saving">{{ t.adminDraft }}</MkSwitch>
					<MkInfo v-if="saved">{{ t.adminSaved }}</MkInfo>
					<div class="_buttons">
						<MkButton primary :disabled="invalid || saving" :wait="saving" @click="save">
							<i class="ti ti-device-floppy"></i> {{ t.adminSaveChapter }}
						</MkButton>
						<MkButton danger :disabled="saving || deleting" :wait="deleting" @click="remove">
							<i class="ti ti-trash"></i> {{ t.adminDeleteChapter }}
						</MkButton>
					</div>
				</div>
			</section>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import type { OperationOutputs } from '../../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import { miunoApi } from '@/utility/misskey-api.js';

type AdminChapter = OperationOutputs['miuno/admin/novels/chapters/show'];
type AdminVolume = OperationOutputs['miuno/admin/novels/books/volumes'][number];

const props = defineProps<{ chapterId: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const chapter = ref<AdminChapter | null>(null);
const title = ref('');
const series = ref('');
const body = ref('');
const draft = ref(false);
const volumes = ref<AdminVolume[]>([]);
const selectedVolume = ref('');
const loading = ref(false);
const failed = ref(false);
const saving = ref(false);
const deleting = ref(false);
const saved = ref(false);

let controller: AbortController | null = null;
let generation = 0;

const titleLength = computed(() => Array.from(title.value).length);
const seriesLength = computed(() => Array.from(series.value).length);
const bodyLength = computed(() => Array.from(body.value).length);
const volumeOptions = computed(() => [
	{ label: t.noVolume, value: '' },
	...volumes.value.map(volume => ({ label: volume.title, value: volume.id })),
]);
const invalid = computed(() =>
	!title.value.trim()
	|| titleLength.value > 150
	|| seriesLength.value > 100
	|| bodyLength.value > 50000
	|| (!draft.value && !body.value.trim()),
);

function bookAdminPath(bookId: string): string {
	return `/admin/novels/books/${encodeURIComponent(bookId)}`;
}

async function load(): Promise<void> {
	const run = ++generation;
	controller?.abort();
	const current = new AbortController();
	controller = current;
	loading.value = true;
	failed.value = false;
	saved.value = false;
	chapter.value = null;
	try {
		const loaded = await miunoApi('miuno/admin/novels/chapters/show', { chapterId: props.chapterId }, undefined, current.signal);
		if (run !== generation || current.signal.aborted) return;
		chapter.value = loaded;
		title.value = loaded.title;
		series.value = loaded.series;
		body.value = loaded.body;
		draft.value = loaded.draft;
		let loadedVolumes: AdminVolume[] = [];
		try {
			loadedVolumes = await miunoApi('miuno/admin/novels/books/volumes', { bookId: loaded.bookId }, undefined, current.signal);
		} catch {
			loadedVolumes = [];
		}
		if (run !== generation || current.signal.aborted) return;
		volumes.value = loadedVolumes;
		selectedVolume.value = loaded.volumeId != null && loadedVolumes.some(volume => volume.id === loaded.volumeId) ? loaded.volumeId : '';
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

async function save(): Promise<void> {
	if (invalid.value || saving.value || chapter.value == null) return;
	saving.value = true;
	saved.value = false;
	try {
		await miunoApi('miuno/admin/novels/chapters/update', {
			chapterId: chapter.value.id,
			title: title.value,
			series: series.value,
			body: body.value,
			draft: draft.value,
			volumeId: selectedVolume.value || null,
		});
		chapter.value = { ...chapter.value, volumeId: selectedVolume.value || null };
		saved.value = true;
	} catch {
		os.alert({ type: 'error', text: t.adminSaveError });
	} finally {
		saving.value = false;
	}
}

async function remove(): Promise<void> {
	if (chapter.value == null || deleting.value) return;
	const bookId = chapter.value.bookId;
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.adminDeleteChapterConfirm({ title: chapter.value.title }),
	});
	if (canceled) return;
	deleting.value = true;
	try {
		await miunoApi('miuno/admin/novels/chapters/delete', { chapterId: chapter.value.id });
		router.push('/admin/novels/books/:bookId', { params: { bookId } });
	} catch {
		os.alert({ type: 'error', text: t.adminDeleteError });
	} finally {
		deleting.value = false;
	}
}

watch(() => props.chapterId, load, { immediate: true });

onBeforeUnmount(() => {
	generation++;
	controller?.abort();
});

definePage(() => ({
	title: chapter.value?.title ?? t.adminChapterDetail,
	icon: 'ti ti-file-text',
}));
</script>

<style lang="scss" module>
.backLink {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 32px;
	height: 32px;
	color: inherit;
	font-size: 1.1em;
}

.overview {
	display: flex;
	flex-direction: column;
	gap: 8px;
	padding: 14px;
	border-radius: 12px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 3%, transparent);
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.titleRow {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px;
}

.titleRow h1 {
	margin: 0;
	font-size: 1.35em;
}

.meta,
.links {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px 14px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.72);
	font-size: 0.9em;
}

.id {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
	font-family: monospace;
	font-size: 0.85em;
	overflow-wrap: anywhere;
}

.panel {
	padding: 14px;
}

.volumeField {
	max-width: 320px;
}

.panelHeader {
	margin-bottom: 12px;
}

.draftBadge,
.warnBadge,
.dangerBadge {
	padding: 1px 6px;
	border-radius: 4px;
	font-size: 0.8em;
	font-weight: 500;
}

.draftBadge {
	background: color-mix(in srgb, var(--MI_THEME-fg) 10%, transparent);
}

.warnBadge {
	background: color-mix(in srgb, var(--MI_THEME-warn) 18%, transparent);
	color: var(--MI_THEME-warn);
}

.dangerBadge {
	background: color-mix(in srgb, var(--MI_THEME-error) 18%, transparent);
	color: var(--MI_THEME-error);
}
</style>
