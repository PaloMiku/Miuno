<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions">
	<div class="_spacer _gaps" style="--MI_SPACER-w: 820px;">
		<MkLoading v-if="loading && items.length === 0"/>
		<MkError v-else-if="failed && items.length === 0" @retry="reset"/>
		<template v-else>
			<section class="_panel" :class="$style.hero">
				<div :class="$style.heroMain">
					<span :class="$style.icon"><i class="ti ti-books"></i></span>
					<div :class="$style.heroText">
						<h1>{{ seriesName }}</h1>
						<MkA v-if="username" class="_link" :to="'/@' + username">@{{ username }}</MkA>
					</div>
				</div>
				<div :class="$style.meta">
					<span v-if="complete">{{ i18n.tsx._novels.totalChapters({ n: items.length }) }}</span>
					<span v-else>{{ i18n.tsx._novels.loadedChapters({ n: items.length }) }}</span>
				</div>
				<MkInfo v-if="progressInvalid" warn>{{ t.progressInvalid }}</MkInfo>
				<div v-if="isOwner || progress || earliestPublished" class="_buttons">
					<MkButton v-if="progress" primary :wait="continuing" @click="continueReading">
						<i class="ti ti-player-play"></i> {{ t.continueReading }}
					</MkButton>
					<MkButton v-if="earliestPublished" type="routerLink" :to="'/novels/' + earliestPublished.id">
						<i class="ti ti-player-play"></i> {{ t.readFromStart }}
					</MkButton>
					<MkButton v-if="isOwner" type="routerLink" :to="addNovelChapterPath(seriesName)">
						<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
					</MkButton>
				</div>
			</section>

			<section class="_panel" :class="$style.catalog">
				<header :class="$style.catalogHeader">
					<strong>{{ t.catalog }}</strong>
					<MkRadios v-model="order" :options="orderOptions"/>
				</header>
				<div v-if="items.length" :class="$style.chapters">
					<div v-for="item in displayedItems" :key="item.id" :class="$style.chapter">
						<MkA :to="'/novels/' + item.id" :class="$style.chapterMain">
							<span :class="$style.chapterText">
								<span :class="$style.chapterTitle">
									{{ item.title }}
									<small v-if="item.draft" :class="$style.badge">{{ i18n.ts.draft }}</small>
									<small v-if="progress?.novelId === item.id" :class="$style.badge">{{ t.lastRead }}</small>
								</span>
								<small v-if="item.excerpt" :class="$style.excerpt">{{ item.excerpt }}</small>
								<small :class="$style.chapterMeta">@{{ item.username }} · {{ item.length.toLocaleString() }} {{ t.characters }}</small>
							</span>
						</MkA>
						<MkA v-if="isOwner" :to="'/novels/' + item.id + '/edit'" :class="$style.edit">
							<i class="ti ti-pencil"></i>
							<span>{{ i18n.ts.edit }}</span>
						</MkA>
					</div>
				</div>
				<div v-else-if="!loading" :class="$style.empty">
					<MkResult v-if="complete" type="empty" :text="t.empty"/>
					<div v-else>{{ i18n.tsx._novels.loadedChapters({ n: 0 }) }}</div>
				</div>
			</section>

			<MkLoading v-if="loading && items.length"/>
			<MkInfo v-else-if="failed" warn>
				<div :class="$style.errorRow">
					<span>{{ t.loadError }}</span>
					<MkButton small :wait="loading" @click="loadMore">{{ i18n.ts.retry }}</MkButton>
				</div>
			</MkInfo>
			<MkButton v-else-if="more" primary :class="$style.more" :wait="loading" @click="loadMore">
				<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
			</MkButton>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue';
import {
	addNovelChapterPath,
	NOVEL_PAGE_SIZE,
	novelBookKey,
	readNovelReadProgress,
	removeNovelReadProgress,
	workMatchesBook,
} from './series.js';
import type { NovelReadProgress, NovelSummary } from './series.js';
import type { PageHeaderItem } from '@/types/page-header.js';
import type { MkRadiosOption } from '@/components/MkRadios.vue';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkRadios from '@/components/MkRadios.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';

const props = defineProps<{ authorId: string; series?: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const seriesName = computed(() => (props.series ?? '').trim());
const isOwner = computed(() => $i?.id === props.authorId);
const items = ref<NovelSummary[]>([]);
const loading = ref(false);
const failed = ref(false);
const more = ref(true);
const complete = ref(false);
const progress = ref<NovelReadProgress | null>(null);
const progressInvalid = ref(false);
const continuing = ref(false);
const order = ref<'newest' | 'oldest'>('newest');

const orderOptions = computed<MkRadiosOption[]>(() => [
	{ value: 'newest', label: t.newestFirst },
	{ value: 'oldest', label: t.oldestFirst },
]);
const displayedItems = computed(() => order.value === 'oldest' ? [...items.value].reverse() : items.value);
const earliestPublished = computed(() => {
	if (!complete.value) return null;
	for (let i = items.value.length - 1; i >= 0; i--) {
		const item = items.value[i];
		if (!item.draft) return item;
	}
	return null;
});

let publicCursor: string | undefined;
let mineCursor: string | undefined;
let publicHasMore = true;
let mineHasMore = false;
let controller: AbortController | null = null;
let generation = 0;

const username = computed(() => items.value[0]?.username ?? (isOwner.value ? $i?.username : undefined));

function mergeBatch(batch: NovelSummary[]): void {
	if (batch.length === 0) return;
	const merged = new Map(items.value.map(item => [item.id, item]));
	for (const item of batch) merged.set(item.id, item);
	items.value = [...merged.values()].sort((a, b) => a.id < b.id ? 1 : a.id > b.id ? -1 : 0);
}

function refreshProgress(): void {
	const accountId = $i?.id;
	if (accountId == null || seriesName.value === '') {
		progress.value = null;
		return;
	}
	progress.value = readNovelReadProgress(accountId, novelBookKey(props.authorId, seriesName.value));
}

async function loadMore(): Promise<void> {
	if (loading.value || !more.value || seriesName.value === '') return;
	const run = generation;
	const owner = isOwner.value;
	const current = new AbortController();
	controller = current;
	loading.value = true;
	failed.value = false;

	const tasks: Promise<void>[] = [];
	if (publicHasMore) {
		const untilId = publicCursor;
		tasks.push(miunoApi('miuno/novels/list', {
			untilId,
			authorId: props.authorId,
			series: seriesName.value,
		}, undefined, current.signal).then(batch => {
			if (run !== generation || current.signal.aborted) return;
			mergeBatch(batch.filter(item => workMatchesBook(item, props.authorId, seriesName.value)));
			publicHasMore = batch.length === NOVEL_PAGE_SIZE;
			publicCursor = batch.at(-1)?.id ?? publicCursor;
		}));
	}
	if (owner && mineHasMore) {
		const untilId = mineCursor;
		tasks.push(miunoApi('miuno/novels/mine', { untilId }, undefined, current.signal).then(batch => {
			if (run !== generation || current.signal.aborted) return;
			mergeBatch(batch.filter(item => workMatchesBook(item, props.authorId, seriesName.value)));
			mineHasMore = batch.length === NOVEL_PAGE_SIZE;
			mineCursor = batch.at(-1)?.id ?? mineCursor;
		}));
	}

	try {
		const results = await Promise.allSettled(tasks);
		if (run !== generation || current.signal.aborted) return;
		failed.value = results.some(result => result.status === 'rejected');
		more.value = publicHasMore || (owner && mineHasMore);
		complete.value = !more.value && !failed.value;
	} finally {
		if (run === generation) loading.value = false;
	}
}

function reset(): void {
	generation++;
	controller?.abort();
	controller = null;
	items.value = [];
	publicCursor = undefined;
	mineCursor = undefined;
	publicHasMore = true;
	mineHasMore = isOwner.value;
	more.value = true;
	complete.value = false;
	loading.value = false;
	failed.value = false;
	progressInvalid.value = false;
	refreshProgress();
	if (seriesName.value === '') {
		router.replace('/novels');
		return;
	}
	void loadMore();
}

async function continueReading(): Promise<void> {
	const accountId = $i?.id;
	const saved = progress.value;
	if (accountId == null || saved == null || continuing.value) return;

	continuing.value = true;
	const bookKey = novelBookKey(props.authorId, seriesName.value);
	try {
		const work = await miunoApi('miuno/novels/show', { id: saved.novelId });
		if (!work.draft && workMatchesBook(work, props.authorId, seriesName.value)) {
			router.push('/novels/:novelId', { params: { novelId: saved.novelId } });
			return;
		}
		removeNovelReadProgress(accountId, bookKey);
		progress.value = null;
		progressInvalid.value = true;
	} catch (error) {
		if ((error as { code?: string } | null)?.code === 'NO_SUCH_NOVEL') {
			removeNovelReadProgress(accountId, bookKey);
			progress.value = null;
			progressInvalid.value = true;
		} else {
			os.alert({ type: 'error', text: t.loadError });
		}
	} finally {
		continuing.value = false;
	}
}

function addChapter(): void {
	router.push('/novels/new', { hash: seriesName.value });
}

const headerActions = computed<PageHeaderItem[]>(() => isOwner.value ? [{
	icon: 'ti ti-pencil-plus',
	text: t.addChapter,
	highlighted: true,
	handler: addChapter,
}] : []);

watch([() => props.authorId, () => props.series, () => $i?.id], reset, { immediate: true });

onActivated(() => {
	refreshProgress();
});

onBeforeUnmount(() => {
	generation++;
	controller?.abort();
});

definePage(() => ({
	title: seriesName.value || t.name,
	icon: 'ti ti-books',
}));
</script>

<style lang="scss" module>
.hero {
	display: flex;
	flex-direction: column;
	gap: 16px;
	padding: clamp(20px, 4cqi, 32px);
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.heroMain {
	display: flex;
	align-items: flex-start;
	gap: 14px;
	min-width: 0;
}

.icon {
	display: grid;
	place-items: center;
	flex-shrink: 0;
	width: 44px;
	height: 44px;
	border-radius: var(--MI-radius);
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 22px;
}

.heroText {
	min-width: 0;
	overflow-wrap: anywhere;

	h1 {
		margin: 0 0 4px;
		font-size: clamp(1.35em, 4cqi, 1.7em);
		line-height: 1.35;
	}
}

.meta {
	display: flex;
	flex-wrap: wrap;
	gap: 8px 16px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	font-size: 0.88em;

	span {
		display: inline-flex;
		align-items: center;
		gap: 5px;
	}
}

.catalog {
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.catalogHeader {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 12px;
	padding: 16px 20px;
	border-bottom: solid 0.5px var(--MI_THEME-divider);

	strong {
		font-size: 1.05em;
	}
}

.chapters {
	display: flex;
	flex-direction: column;
}

.chapter {
	display: flex;
	align-items: stretch;
	min-width: 0;

	& + & {
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}

.chapterMain {
	display: flex;
	flex: 1;
	align-items: flex-start;
	min-width: 0;
	padding: 16px 20px;
	color: inherit;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: none;
		background: var(--MI_THEME-panelHighlight);
	}
}

.chapterText {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 4px;
	min-width: 0;
}

.chapterTitle {
	display: flex;
	align-items: baseline;
	flex-wrap: wrap;
	gap: 6px;
	font-weight: bold;
	line-height: 1.5;
}

.badge {
	padding: 1px 7px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 0.72em;
	font-weight: normal;
}

.excerpt {
	display: -webkit-box;
	overflow: hidden;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.72);
	font-size: 0.86em;
	line-height: 1.65;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 2;
}

.chapterMeta {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	font-size: 0.78em;
}

.edit {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	gap: 4px;
	padding: 16px;
	color: var(--MI_THEME-accent);
	font-size: 0.86em;

	&:hover {
		text-decoration: none;
		background: var(--MI_THEME-panelHighlight);
	}
}

.empty {
	padding: 24px 16px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	text-align: center;
}

.errorRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	flex-wrap: wrap;
}

.more {
	margin: 0 auto;
}

@container (max-width: 520px) {
	.catalogHeader {
		padding: 14px 16px;
	}

	.chapterMain {
		padding: 14px 16px;
	}

	.edit {
		padding: 14px 12px;

		span {
			display: none;
		}
	}
}
</style>
