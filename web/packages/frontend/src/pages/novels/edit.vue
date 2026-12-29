<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<template #leading>
		<MkA :class="$style.backLink" to="/novels" :aria-label="t.name" :title="t.name">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 820px; --MI_SPACER-min: 12px; --MI_SPACER-max: 20px;">
		<template v-if="loading || failed">
			<MkLoading v-if="loading"/>
			<div v-else class="_gaps_s">
				<div>{{ t.loadError }}</div>
				<MkButton @click="reload">{{ i18n.ts.retry }}</MkButton>
			</div>
		</template>
		<template v-else>
			<div v-if="conflict || localDraftUnavailable || otherNewDraftPreserved" class="_gaps_s">
				<MkInfo v-if="conflict" warn>
					<div class="_gaps_s">
						<div>{{ t.draftConflict }}</div>
						<div class="_buttons">
							<MkButton small @click="restoreConflictingDraft">{{ t.restoreDraft }}</MkButton>
							<MkButton small @click="useServerVersion">{{ t.useServer }}</MkButton>
						</div>
					</div>
				</MkInfo>
				<MkInfo v-if="localDraftUnavailable" warn>{{ t.localDraftUnavailable }}</MkInfo>
				<MkInfo v-if="otherNewDraftPreserved">{{ t.otherDraftPreserved }}</MkInfo>
			</div>

			<ManuscriptEditor
				:key="editorKey"
				v-model:title="title"
				v-model:series="series"
				v-model:body="body"
				v-model:afterword="afterword"
				:titleLabel="t.bookTitle"
				:seriesLabel="t.series"
				:bodyLabel="t.body"
				:editLabel="i18n.ts.edit"
				:previewLabel="i18n.ts.preview"
				:author="$i?.username"
				:titleLimit="150"
				:seriesLimit="100"
				:charactersLabel="t.characters"
				:disabled="formDisabled"
				:bodyInvalid="length > 50000"
			>
				<template v-if="volumeOptions.length > 1" #volume>
					<MkSelect v-model="selectedVolume" :items="volumeOptions"/>
				</template>
			</ManuscriptEditor>
		</template>
	</div>
	<template #footer>
		<ManuscriptFooter
			v-if="!loading && !failed"
			:count="length"
			:limit="50000"
			:charactersLabel="t.characters"
		>
			<MkButton primary :disabled="invalid || !body.trim()" @click="save(false)">
				<i class="ti ti-device-floppy"></i>
				{{ published ? i18n.ts.save : i18n.ts.publish }}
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
import { readNovelLocalDraft, removeNovelLocalDraft, writeNovelLocalDraft } from './local-draft.js';
import { fetchBookVolumes } from './books.js';
import ManuscriptFooter from './ManuscriptFooter.vue';
import ManuscriptEditor from './ManuscriptEditor.vue';
import type { NovelDraftBase } from './local-draft.js';
import type { BookVolume } from './books.js';
import type { MenuItem } from '@/types/menu.js';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkSelect from '@/components/MkSelect.vue';
import { $i } from '@/i.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';

const props = defineProps<{ novelId?: string; initialSeries?: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const title = ref('');
const series = ref('');
const body = ref('');
const afterword = ref('');
const titleLength = computed(() => Array.from(title.value).length);
const seriesLength = computed(() => Array.from(series.value).length);
const length = computed(() => Array.from(body.value).length);
const afterwordLength = computed(() => Array.from(afterword.value).length);
const published = ref(false);
const volumeId = ref<string | null>(null);
const volumes = ref<BookVolume[]>([]);
const loading = ref(false);
const failed = ref(false);
const busy = ref(false);
const ready = ref(false);
const localDraftUnavailable = ref(false);
const otherNewDraftPreserved = ref(false);
const conflict = ref<{ local: Pick<NovelDraftBase, 'title' | 'series' | 'body' | 'afterword' | 'volumeId'>; server: NovelDraftBase } | null>(null);
const serverBase = ref<NovelDraftBase | null>(null);
const formDisabled = computed(() => loading.value || failed.value || busy.value || conflict.value != null);
const invalid = computed(() => formDisabled.value || !title.value.trim() || titleLength.value > 150 || seriesLength.value > 100 || length.value > 50000 || afterwordLength.value > 5000);
const hasMoreActions = computed(() => !busy.value && (!invalid.value || (props.novelId != null && conflict.value == null)));
const editorKey = computed(() => `${$i?.id ?? ''}:${props.novelId ?? ''}:${props.initialSeries ?? ''}`);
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

let activeAccountId: string | null = null;
let activeNovelId: string | null | undefined = undefined;
let activeNewDraftScope: string | null = null;
let activeGeneration = 0;
let draftSaveTimer: number | null = null;
let confirming = false;
let hasWrittenLocalDraft = false;
let userModified = false;
let lastObservedContent = '';

function sameManuscript(a: Pick<NovelDraftBase, 'title' | 'series' | 'body' | 'afterword' | 'volumeId'>, b: Pick<NovelDraftBase, 'title' | 'series' | 'body' | 'afterword' | 'volumeId'>): boolean {
	return a.title === b.title && a.series === b.series && a.body === b.body && (a.afterword ?? '') === (b.afterword ?? '') && (a.volumeId ?? null) === (b.volumeId ?? null);
}

function sameServerBase(a: NovelDraftBase, b: NovelDraftBase): boolean {
	return sameManuscript(a, b) && a.published === b.published;
}

function isOperationBlocked(): boolean {
	return busy.value || loading.value || failed.value || conflict.value != null;
}

function contentSignature(): string {
	return JSON.stringify([title.value, series.value, body.value, afterword.value, volumeId.value]);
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
	if (!userModified || activeAccountId == null || activeNovelId === undefined || !ready.value || conflict.value != null || busy.value) return false;

	const content = { title: title.value, series: series.value, body: body.value, afterword: afterword.value, volumeId: volumeId.value };
	if (activeNovelId === null) {
		const barePrefilledSeries = activeNewDraftScope != null && content.series === activeNewDraftScope;
		if (content.title === '' && content.body === '' && content.afterword === '' && (content.series === '' || barePrefilledSeries)) {
			if (hasWrittenLocalDraft) {
				removeNovelLocalDraft(activeAccountId, null, activeNewDraftScope);
				hasWrittenLocalDraft = false;
			}
			userModified = false;
			localDraftUnavailable.value = false;
			return true;
		}
		const saved = writeNovelLocalDraft(activeAccountId, null, { ...content, base: null }, activeNewDraftScope);
		if (saved) {
			hasWrittenLocalDraft = true;
			userModified = false;
		}
		localDraftUnavailable.value = !saved;
		return saved;
	}
	if (serverBase.value != null && sameManuscript(content, serverBase.value)) {
		if (hasWrittenLocalDraft) {
			removeNovelLocalDraft(activeAccountId, activeNovelId, activeNewDraftScope);
			hasWrittenLocalDraft = false;
		}
		userModified = false;
		localDraftUnavailable.value = false;
		return true;
	}
	const saved = writeNovelLocalDraft(activeAccountId, activeNovelId, { ...content, base: serverBase.value }, activeNewDraftScope);
	if (saved) {
		hasWrittenLocalDraft = true;
		userModified = false;
	}
	localDraftUnavailable.value = !saved;
	return saved;
}

function flushLocalDraft(): void {
	cancelDraftSaveTimer();
	persistLocalDraft();
}

function applyServerContent(server: NovelDraftBase): void {
	title.value = server.title;
	series.value = server.series;
	body.value = server.body;
	afterword.value = server.afterword ?? '';
	volumeId.value = server.volumeId ?? null;
	published.value = server.published;
	serverBase.value = server;
	syncObservedContent();
}

function restoreConflictingDraft(): void {
	const current = conflict.value;
	if (current == null) return;
	title.value = current.local.title;
	series.value = current.local.series;
	body.value = current.local.body;
	afterword.value = current.local.afterword ?? '';
	volumeId.value = current.local.volumeId != null && volumes.value.some(volume => volume.id === current.local.volumeId) ? current.local.volumeId : null;
	published.value = current.server.published;
	serverBase.value = current.server;
	conflict.value = null;
	ready.value = true;
	userModified = true;
	syncObservedContent();
	persistLocalDraft();
}

function useServerVersion(): void {
	const current = conflict.value;
	if (current == null) return;
	if (activeAccountId != null && activeNovelId !== undefined) {
		removeNovelLocalDraft(activeAccountId, activeNovelId, activeNewDraftScope);
	}
	hasWrittenLocalDraft = false;
	conflict.value = null;
	applyServerContent(current.server);
	ready.value = true;
	userModified = false;
	localDraftUnavailable.value = false;
}

async function initialize(novelId: string | null, initialSeries: string | null): Promise<void> {
	flushLocalDraft();
	const newDraftScope = novelId == null && initialSeries != null && initialSeries.trim() !== '' ? initialSeries.trim() : null;
	activeGeneration++;
	const generation = activeGeneration;
	cancelDraftSaveTimer();
	ready.value = false;
	loading.value = novelId != null;
	failed.value = false;
	busy.value = false;
	conflict.value = null;
	serverBase.value = null;
	localDraftUnavailable.value = false;
	otherNewDraftPreserved.value = false;
	hasWrittenLocalDraft = false;
	userModified = false;
	title.value = '';
	series.value = '';
	body.value = '';
	afterword.value = '';
	volumeId.value = null;
	volumes.value = [];
	published.value = false;
	syncObservedContent();
	activeAccountId = $i?.id ?? null;
	activeNovelId = novelId;
	activeNewDraftScope = newDraftScope;

	if (activeAccountId == null) {
		loading.value = false;
		failed.value = true;
		return;
	}

	if (novelId == null) {
		const local = readNovelLocalDraft(activeAccountId, null, activeNewDraftScope);
		if (local != null) {
			title.value = local.title;
			series.value = local.series;
			body.value = local.body;
			afterword.value = local.afterword ?? '';
			hasWrittenLocalDraft = true;
		} else if (activeNewDraftScope != null) {
			series.value = activeNewDraftScope;
			otherNewDraftPreserved.value = readNovelLocalDraft(activeAccountId, null, null) != null;
		}
		syncObservedContent();
		loading.value = false;
		ready.value = true;
		return;
	}

	try {
		const work = await miunoApi('miuno/novels/show', { id: novelId });
		if (generation !== activeGeneration) return;
		if (work.authorId !== activeAccountId) {
			failed.value = true;
			return;
		}

		if (work.bookId) {
			volumes.value = await fetchBookVolumes(work.bookId).catch(() => []);
			if (generation !== activeGeneration) return;
		}
		const server: NovelDraftBase = {
			title: work.title,
			series: work.series,
			body: work.body,
			afterword: work.afterword ?? '',
			volumeId: work.volumeId != null && volumes.value.some(volume => volume.id === work.volumeId) ? work.volumeId : null,
			published: !work.draft,
		};
		applyServerContent(server);

		const local = readNovelLocalDraft(activeAccountId, novelId);
		if (local != null) {
			if (sameManuscript(local, server)) {
				removeNovelLocalDraft(activeAccountId, novelId);
			} else if (local.base != null && sameServerBase(local.base, server)) {
				title.value = local.title;
				series.value = local.series;
				body.value = local.body;
				afterword.value = local.afterword ?? '';
				volumeId.value = local.volumeId != null && volumes.value.some(volume => volume.id === local.volumeId) ? local.volumeId : null;
				hasWrittenLocalDraft = true;
				syncObservedContent();
			} else {
				conflict.value = {
					local: { title: local.title, series: local.series, body: local.body, afterword: local.afterword ?? '', volumeId: local.volumeId ?? null },
					server,
				};
				return;
			}
		}
		ready.value = true;
	} catch {
		if (generation !== activeGeneration) return;
		failed.value = true;
	} finally {
		if (generation === activeGeneration) loading.value = false;
	}
}

function reload(): void {
	void initialize(props.novelId ?? null, props.initialSeries ?? null);
}

async function save(draft: boolean) {
	if (invalid.value || confirming) return;
	const generation = activeGeneration;
	const accountId = activeAccountId;
	const novelId = activeNovelId;
	const draftScope = activeNewDraftScope;
	if (accountId == null || novelId === undefined) return;

	if (draft && published.value) {
		confirming = true;
		try {
			const { canceled } = await os.confirm({ type: 'warning', text: t.unpublishConfirm });
			if (canceled || generation !== activeGeneration || novelId !== (props.novelId ?? null)) return;
		} finally {
			confirming = false;
		}
	}

	flushLocalDraft();
	busy.value = true;
	try {
		const data = { title: title.value, body: body.value, series: series.value, afterword: afterword.value, volumeId: volumeId.value, draft };
		let work: { id: string };
		if (novelId != null) {
			const latest = await miunoApi('miuno/novels/show', { id: novelId });
			if (generation !== activeGeneration) return;
			const latestBase: NovelDraftBase = {
				title: latest.title,
				series: latest.series,
				body: latest.body,
				afterword: latest.afterword ?? '',
				volumeId: latest.volumeId ?? null,
				published: !latest.draft,
			};
			if (serverBase.value != null && !sameServerBase(latestBase, serverBase.value)) {
				conflict.value = {
					local: { title: title.value, series: series.value, body: body.value, afterword: afterword.value, volumeId: volumeId.value },
					server: latestBase,
				};
				ready.value = false;
				return;
			}
			work = await miunoApi('miuno/novels/update', { ...data, id: novelId });
		} else {
			work = await miunoApi('miuno/novels/create', data);
		}
		if (generation !== activeGeneration) return;
		removeNovelLocalDraft(accountId, novelId, draftScope);
		hasWrittenLocalDraft = false;
		userModified = false;
		ready.value = false;
		router.push('/novels/:novelId', { params: { novelId: work.id } });
	} catch {
		if (generation === activeGeneration) os.alert({ type: 'error', text: t.saveError });
	} finally {
		if (generation === activeGeneration) busy.value = false;
	}
}

async function remove() {
	if (activeNovelId == null || busy.value || confirming) return;
	const generation = activeGeneration;
	const accountId = activeAccountId;
	const novelId = activeNovelId;
	if (accountId == null) return;
	confirming = true;
	try {
		const { canceled } = await os.confirm({ type: 'warning', text: i18n.ts.deleteConfirm });
		if (canceled || generation !== activeGeneration || novelId !== props.novelId) return;
	} finally {
		confirming = false;
	}
	if (isOperationBlocked()) return;
	flushLocalDraft();
	busy.value = true;
	try {
		await miunoApi('miuno/novels/delete', { id: novelId });
		if (generation !== activeGeneration) return;
		removeNovelLocalDraft(accountId, novelId);
		hasWrittenLocalDraft = false;
		userModified = false;
		ready.value = false;
		router.push('/novels');
	} catch {
		if (generation === activeGeneration) os.alert({ type: 'error', text: i18n.ts.somethingHappened });
	} finally {
		if (generation === activeGeneration) busy.value = false;
	}
}

watch([title, series, body, afterword], () => {
	const signature = contentSignature();
	if (signature === lastObservedContent) return;
	lastObservedContent = signature;
	userModified = true;
	if (!ready.value || conflict.value != null) return;
	cancelDraftSaveTimer();
	draftSaveTimer = window.setTimeout(() => {
		draftSaveTimer = null;
		persistLocalDraft();
	}, 300);
});

function openMore(ev: PointerEvent): void {
	const menuItems: MenuItem[] = [];
	if (!invalid.value && !busy.value) {
		menuItems.push({
			text: published.value ? t.unpublish : t.saveDraft,
			icon: 'ti ti-file',
			action: () => { void save(true); },
		});
	}
	if (props.novelId != null && !busy.value && conflict.value == null) {
		if (menuItems.length > 0) menuItems.push({ type: 'divider' });
		menuItems.push({
			text: i18n.ts.delete,
			icon: 'ti ti-trash',
			danger: true,
			action: () => { void remove(); },
		});
	}
	if (menuItems.length > 0) os.popupMenu(menuItems, ev.currentTarget ?? ev.target);
}

watch([() => $i?.id, () => props.novelId, () => props.initialSeries], ([, novelId, initialSeries]) => {
	void initialize(novelId ?? null, initialSeries ?? null);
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
	activeGeneration++;
	cancelDraftSaveTimer();
});

definePage(() => ({ title: props.novelId ? i18n.ts.edit : t.write, icon: 'ti ti-pencil' }));
</script>

<style lang="scss" module>
.backLink {
	display: inline-flex;
	flex-shrink: 0;
	align-items: center;
	padding: 0 4px;
	color: inherit;
	font-weight: 600;
	white-space: nowrap;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}
</style>
