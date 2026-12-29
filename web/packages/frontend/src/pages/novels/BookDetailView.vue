<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<template #leading>
		<MkA :class="$style.backLink" :to="back" :aria-label="backLabel" :title="backLabel">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<div class="_spacer _gaps" :class="$style.page" style="--MI_SPACER-w: 820px;">
		<MkLoading v-if="loading && book == null"/>
		<MkError v-else-if="failed && book == null" @retry="emit('retry')"/>
		<template v-else-if="book">
			<section class="_panel" :class="$style.overview">
				<div :class="$style.coverWrap">
					<NovelCover :book="book"/>
				</div>
				<div :class="$style.details">
					<div :class="$style.heading">
						<h1>{{ book.title }}</h1>
						<slot name="management"></slot>
					</div>
					<div :class="$style.meta">
						<slot name="meta"></slot>
					</div>
				</div>
				<div v-if="showActions" :class="$style.actions">
					<slot name="actions"></slot>
				</div>
				<p v-if="book.description" :class="$style.description">{{ book.description }}</p>
			</section>

			<slot name="afterOverview"></slot>

			<section class="_panel" :class="$style.catalog">
				<header :class="$style.catalogHeader">
					<div :class="$style.catalogTitle">
						<strong><i class="ti ti-list"></i> {{ t.catalog }}</strong>
						<small>{{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}</small>
					</div>
					<div v-if="book.chapterCount > 1 || $slots.tools" :class="$style.catalogTools">
						<MkButton v-if="book.chapterCount > 1" small rounded @click="order = order === 'newest' ? 'oldest' : 'newest'">
							<i class="ti ti-arrows-sort"></i> {{ orderLabel }}
						</MkButton>
						<slot name="tools"></slot>
					</div>
				</header>
				<div v-if="hasChapters" :class="$style.chapters">
					<section v-for="group in displayedGroups" :key="groupKey(group)" :class="[$style.volumeGroup, { [$style.grouped]: grouped }]">
						<button
							v-if="grouped"
							type="button"
							class="_button"
							:class="$style.volumeHeader"
							:aria-expanded="!isGroupCollapsed(groupKey(group))"
							@click="toggleGroup(groupKey(group))"
						>
							<span :class="$style.volumeHeaderTitle">
								<i
									class="ti ti-chevron-down"
									:class="[$style.volumeChevron, { [$style.collapsed]: isGroupCollapsed(groupKey(group)) }]"
								></i>
								<strong>{{ group.volume?.title ?? t.noVolume }}</strong>
							</span>
							<small v-if="moreChapters || loadingChapters || failedChapters">{{ i18n.tsx._novels.loadedChapters({ n: group.chapters.length }) }}</small>
							<small v-else>{{ i18n.tsx._novels.totalChapters({ n: group.chapters.length }) }}</small>
						</button>
						<template v-if="!isGroupCollapsed(groupKey(group))">
							<div v-for="chapter in group.chapters" :key="chapter.id" :class="$style.chapter">
								<MkA :to="chapterPath(chapter.id)" :class="$style.chapterMain">
									<span :class="$style.chapterText">
										<span :class="$style.chapterTitle">
											{{ chapter.title }}
											<small v-if="chapter.draft" :class="$style.badge">{{ i18n.ts.draft }}</small>
										</span>
										<small v-if="chapter.excerpt" :class="$style.excerpt">{{ chapter.excerpt }}</small>
									</span>
									<small :class="$style.chapterMeta">{{ chapter.length.toLocaleString() }} {{ t.characters }}</small>
								</MkA>
								<slot name="chapter" :chapter="chapter"></slot>
							</div>
							<div v-if="!group.chapters.length" :class="$style.groupEmpty">{{ t.catalogEmpty }}</div>
						</template>
					</section>
				</div>
				<MkLoading v-else-if="loadingChapters"/>
				<MkResult v-else-if="failedChapters" type="error" :text="t.loadError">
					<MkButton primary rounded @click="emit('more')">
						<i class="ti ti-refresh"></i> {{ i18n.ts.retry }}
					</MkButton>
				</MkResult>
				<MkResult v-else type="empty" :text="t.catalogEmpty"/>
			</section>

			<MkInfo v-if="failedChapters && hasChapters" warn>
				<div :class="$style.errorRow">
					<span>{{ t.loadError }}</span>
					<MkButton small @click="emit('more')">{{ i18n.ts.retry }}</MkButton>
				</div>
			</MkInfo>
			<MkLoading v-else-if="loadingChapters && hasChapters"/>
			<MkButton v-else-if="moreChapters && hasChapters" primary :class="$style.more" @click="emit('more')">
				<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
			</MkButton>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup generic="T extends Pick<BookChapter, 'id' | 'title' | 'excerpt' | 'length'> & { draft?: boolean }">
import { computed, ref } from 'vue';
import NovelCover from './NovelCover.vue';
import type { BookChapter, BookSummary } from './books.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkResult from '@/components/global/MkResult.vue';
import { i18n } from '@/i18n.js';

defineProps<{
	book: Pick<BookSummary, 'id' | 'title' | 'username' | 'coverUrl' | 'chapterCount' | 'description'> | null;
	back: string;
	backLabel: string;
	loading: boolean;
	failed: boolean;
	showActions: boolean;
	displayedGroups: { volumeId: string | null; volume: { title: string } | null; chapters: T[] }[];
	grouped: boolean;
	hasChapters: boolean;
	chapterPath: (id: string) => string;
	loadingChapters?: boolean;
	failedChapters?: boolean;
	moreChapters?: boolean;
}>();
const emit = defineEmits<{ retry: []; more: [] }>();
const order = defineModel<'newest' | 'oldest'>('order', { required: true });
const t = i18n.ts._novels;
const orderLabel = computed(() => order.value === 'newest' ? t.newestFirst : t.oldestFirst);
const collapsedGroups = ref(new Set<string>());

function groupKey(group: { volumeId: string | null }): string {
	return group.volumeId ?? 'ungrouped';
}

function isGroupCollapsed(key: string): boolean {
	return collapsedGroups.value.has(key);
}

function toggleGroup(key: string): void {
	const next = new Set(collapsedGroups.value);
	if (next.has(key)) {
		next.delete(key);
	} else {
		next.add(key);
	}
	collapsedGroups.value = next;
}
</script>

<style lang="scss" module>
@use './catalog';

.volumeGroup {
	--gutter: 20px;
	--indent: var(--gutter);

	&.grouped {
		--indent: calc(var(--gutter) + 24px);
	}

	& + & {
		border-top: 1px solid var(--MI_THEME-divider);
	}

	.chapter {
		align-items: center;

		&:hover, &:focus-within {
			background: var(--MI_THEME-panelHighlight);
		}
	}

	.chapterMain {
		align-items: center;
		gap: 12px;
		padding: 12px var(--gutter) 12px var(--indent);

		&:hover {
			background: transparent;
		}

		&:not(:only-child) {
			padding-right: 4px;
		}
	}

	.chapterMeta {
		flex: none;
		font-variant-numeric: tabular-nums;
	}

	.excerpt {
		-webkit-line-clamp: 1;
	}
}

.volumeHeader {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	width: 100%;
	padding: 12px var(--gutter);
	background: color-mix(in srgb, var(--MI_THEME-accent) 6%, transparent);
	text-align: start;

	&:hover, &:focus-visible {
		background: color-mix(in srgb, var(--MI_THEME-accent) 11%, transparent);
	}

	strong {
		overflow-wrap: anywhere;
	}

	small {
		flex-shrink: 0;
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	}
}

.volumeHeaderTitle {
	display: inline-flex;
	align-items: center;
	gap: 8px;
	min-width: 0;
}

.volumeChevron {
	flex: 0 0 16px;
	text-align: center;
	color: var(--MI_THEME-accent);
	transition: transform 0.15s ease;

	&.collapsed {
		transform: rotate(-90deg);
	}
}

.groupEmpty {
	padding: 14px var(--gutter) 14px var(--indent);
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	font-size: 0.86em;
}

@container (max-width: 520px) {
	.volumeGroup {
		--gutter: 16px;
	}
}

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

.page {
	container-type: inline-size;
}

.overview {
	display: grid;
	grid-template-columns: clamp(108px, 16cqi, 124px) minmax(0, 1fr);
	gap: 16px 24px;
	align-items: center;
	padding: 22px;

	h1 {
		margin: 0;
		font-size: clamp(1.4em, 4cqi, 1.85em);
		line-height: 1.3;
		overflow-wrap: anywhere;
	}
}

.coverWrap {
	grid-row: 1 / 3;
	align-self: start;
}

.details {
	display: grid;
	gap: 10px;
	min-width: 0;
}

.heading,
.meta,
.actions,
.catalogTools {
	display: flex;
	align-items: center;
	gap: 8px;
}

.heading {
	justify-content: space-between;
	align-items: flex-start;
}

.meta {
	overflow-wrap: anywhere;
	--novel-author-avatar: 1.6em;
	flex-wrap: wrap;
	color: color-mix(in srgb, var(--MI_THEME-fg) 75%, transparent);
	font-size: 0.92em;
}

.actions {
	flex-wrap: wrap;
}

.catalogTools {
	flex: 1;
	flex-wrap: wrap;
	justify-content: flex-end;
	gap: 6px;
	min-width: 0;
}

.actions > * {
	max-width: 100%;
}

.description {
	grid-column: 1 / -1;
	margin: 0;
	padding-top: 14px;
	border-top: 1px solid var(--MI_THEME-divider);
	color: color-mix(in srgb, var(--MI_THEME-fg) 84%, transparent);
	line-height: 1.75;
	overflow-wrap: anywhere;
	white-space: pre-wrap;
}

@container (max-width: 560px) {
	.overview {
		grid-template-columns: clamp(76px, 24cqi, 104px) minmax(0, 1fr);
		gap: 14px;
		padding: 16px;
	}

	.coverWrap {
		grid-row: 1;
	}

	.details {
		gap: 6px;
	}

	.actions {
		grid-column: 1 / -1;

		> * {
			flex: 1 1 auto;
			justify-content: center;
		}
	}
}
</style>
