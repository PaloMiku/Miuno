<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<aside :class="$style.panel" role="dialog" aria-modal="false" :aria-label="t.commentSidebar">
	<header :class="$style.header">
		<div :class="$style.titleRow">
			<h2 :class="$style.title">{{ t.commentSidebar }}</h2>
			<button type="button" class="_button" :class="$style.closeButton" :aria-label="t.commentClose" :title="t.commentClose" @click="emit('close')">
				<i class="ti ti-x"></i>
			</button>
		</div>
		<nav :class="$style.tabs" role="tablist">
			<button
				type="button"
				role="tab"
				class="_button"
				:class="[$style.tab, tab === 'chapter' && $style.tabActive]"
				:aria-selected="tab === 'chapter'"
				@click="selectTab('chapter')"
			>
				<i class="ti ti-star"></i>
				<span>{{ t.commentChapterTab }}</span>
			</button>
			<button
				type="button"
				role="tab"
				class="_button"
				:class="[$style.tab, tab === 'paragraph' && $style.tabActive]"
				:aria-selected="tab === 'paragraph'"
				@click="selectTab('paragraph')"
			>
				<i class="ti ti-message"></i>
				<span>{{ t.commentParagraphTab }}</span>
			</button>
			<button
				type="button"
				role="tab"
				class="_button"
				:class="[$style.tab, tab === 'book' && $style.tabActive]"
				:aria-selected="tab === 'book'"
				@click="selectTab('book')"
			>
				<i class="ti ti-book"></i>
				<span>{{ t.commentBookTab }}</span>
			</button>
		</nav>
	</header>

	<div :class="$style.body">
		<!-- Chapter reviews -->
		<section v-if="tab === 'chapter'" :class="$style.section">
			<form v-if="$i" :class="$style.composer" @submit.prevent="submitReview">
				<div :class="$style.composerHead">
					<label :class="$style.fieldLabel">{{ t.commentRating }}</label>
					<div :class="$style.ratingPicker" role="radiogroup" :aria-label="t.commentRating">
						<button
							v-for="value in [1, 2, 3, 4, 5]"
							:key="value"
							type="button"
							role="radio"
							class="_button"
							:class="[$style.starButton, value <= reviewRating && $style.starActive]"
							:aria-checked="reviewRating === value"
							:aria-label="t.commentRatingValue.replace('{n}', String(value))"
							@click="reviewRating = value"
						>
							<i :class="value <= reviewRating ? 'ti ti-star-filled' : 'ti ti-star'"></i>
						</button>
					</div>
				</div>
				<textarea
					v-model="reviewBody"
					:class="$style.textarea"
					rows="3"
					maxlength="2000"
					:placeholder="t.commentReviewBodyPlaceholder"
				></textarea>
				<div :class="$style.composerFoot">
					<span v-if="reviewError !== ''" :class="$style.error">{{ reviewError }}</span>
					<MkButton type="submit" primary small :disabled="reviewSaving" :wait="reviewSaving">
						{{ reviewHasExisting ? t.commentUpdateReview : t.commentSubmitReview }}
					</MkButton>
				</div>
			</form>
			<div v-else :class="$style.loginHint">
				<span>{{ t.commentLoginRequired }}</span>
				<MkA to="/signin" :class="$style.loginLink">{{ i18n.ts.login }}</MkA>
			</div>

			<div :class="$style.summary">
				<span v-if="reviewSummary.reviewCount > 0">
					{{ t.commentSummary.replace('{count}', String(reviewSummary.reviewCount)).replace('{average}', reviewSummary.ratingAverage.toFixed(1)) }}
				</span>
				<span v-else>{{ t.commentNoReviews }}</span>
			</div>

			<div v-if="reviewsError !== ''" :class="$style.stateBox">
				<span :class="$style.error">{{ reviewsError }}</span>
				<MkButton small @click="loadReviews(true)">{{ t.commentRetry }}</MkButton>
			</div>
			<div v-else-if="reviewsLoading && reviews.length === 0" :class="$style.stateBox">
				<MkLoading mini/>
				<span>{{ t.commentLoading }}</span>
			</div>
			<div v-else-if="reviewsLoaded && reviews.length === 0" :class="$style.stateBox">
				<span>{{ t.commentNoReviews }}</span>
			</div>
			<div v-else :class="$style.list">
				<NovelCommentItem
					v-for="comment in reviews"
					:key="comment.id"
					:comment="comment"
					@deleted="onReviewDeleted"
				/>
				<div v-if="reviewsLoadingMore" :class="$style.stateBox">
					<MkLoading mini/>
				</div>
				<MkButton v-else-if="reviewsHasMore" small :class="$style.moreButton" @click="loadReviewsMore">
					{{ t.commentLoadMore }}
				</MkButton>
			</div>
		</section>

		<!-- Paragraph comments -->
		<section v-else-if="tab === 'paragraph'" :class="$style.section">
			<div v-if="selectedParagraph == null" :class="$style.stateBox">
				<i class="ti ti-message"></i>
				<span>{{ t.commentSelectParagraph }}</span>
			</div>
			<template v-else>
				<div :class="$style.paragraphLabel">{{ t.commentParagraph.replace('{n}', String(selectedParagraph + 1)) }}</div>
				<form v-if="$i" :class="$style.composer" @submit.prevent="submitParagraphComment">
					<textarea
						v-model="paragraphDraft"
						:class="$style.textarea"
						rows="3"
						maxlength="2000"
						:placeholder="t.commentPlaceholder"
					></textarea>
					<div :class="$style.composerFoot">
						<span v-if="paragraphError !== ''" :class="$style.error">{{ paragraphError }}</span>
						<MkButton type="submit" primary small :disabled="paragraphSaving || paragraphDraft.trim() === ''" :wait="paragraphSaving">
							{{ t.commentSubmit }}
						</MkButton>
					</div>
				</form>
				<div v-else :class="$style.loginHint">
					<span>{{ t.commentLoginRequired }}</span>
					<MkA to="/signin" :class="$style.loginLink">{{ i18n.ts.login }}</MkA>
				</div>

				<div v-if="paragraphErrorList !== ''" :class="$style.stateBox">
					<span :class="$style.error">{{ paragraphErrorList }}</span>
					<MkButton small @click="loadParagraphComments(true)">{{ t.commentRetry }}</MkButton>
				</div>
				<div v-else-if="paragraphLoading && paragraphComments.length === 0" :class="$style.stateBox">
					<MkLoading mini/>
					<span>{{ t.commentLoading }}</span>
				</div>
				<div v-else-if="paragraphLoaded && paragraphComments.length === 0" :class="$style.stateBox">
					<span>{{ t.commentEmpty }}</span>
				</div>
				<div v-else :class="$style.list">
					<NovelCommentItem
						v-for="comment in paragraphComments"
						:key="comment.id"
						:comment="comment"
						@deleted="onParagraphDeleted"
					/>
					<div v-if="paragraphLoadingMore" :class="$style.stateBox">
						<MkLoading mini/>
					</div>
					<MkButton v-else-if="paragraphHasMore" small :class="$style.moreButton" @click="loadParagraphCommentsMore">
						{{ t.commentLoadMore }}
					</MkButton>
				</div>
			</template>
		</section>

		<!-- Book comments -->
		<section v-else :class="$style.section">
			<form v-if="$i" :class="$style.composer" @submit.prevent="submitBookComment">
				<textarea
					v-model="bookDraft"
					:class="$style.textarea"
					rows="3"
					maxlength="2000"
					:placeholder="t.commentPlaceholder"
				></textarea>
				<div :class="$style.composerFoot">
					<span v-if="bookError !== ''" :class="$style.error">{{ bookError }}</span>
					<MkButton type="submit" primary small :disabled="bookSaving || bookDraft.trim() === ''" :wait="bookSaving">
						{{ t.commentSubmit }}
					</MkButton>
				</div>
			</form>
			<div v-else :class="$style.loginHint">
				<span>{{ t.commentLoginRequired }}</span>
				<MkA to="/signin" :class="$style.loginLink">{{ i18n.ts.login }}</MkA>
			</div>

			<div v-if="bookErrorList !== ''" :class="$style.stateBox">
				<span :class="$style.error">{{ bookErrorList }}</span>
				<MkButton small @click="loadBookComments(true)">{{ t.commentRetry }}</MkButton>
			</div>
			<div v-else-if="bookLoading && bookComments.length === 0" :class="$style.stateBox">
				<MkLoading mini/>
				<span>{{ t.commentLoading }}</span>
			</div>
			<div v-else-if="bookLoaded && bookComments.length === 0" :class="$style.stateBox">
				<span>{{ t.commentEmpty }}</span>
			</div>
			<div v-else :class="$style.list">
				<NovelCommentItem
					v-for="comment in bookComments"
					:key="comment.id"
					:comment="comment"
					@deleted="onBookDeleted"
				/>
				<div v-if="bookLoadingMore" :class="$style.stateBox">
					<MkLoading mini/>
				</div>
				<MkButton v-else-if="bookHasMore" small :class="$style.moreButton" @click="loadBookCommentsMore">
					{{ t.commentLoadMore }}
				</MkButton>
			</div>
		</section>
	</div>
</aside>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import NovelCommentItem from './NovelCommentItem.vue';
import {
	createBookComment,
	createParagraphComment,
	fetchBookComments,
	fetchChapterReviews,
	fetchParagraphComments,
	saveChapterReview,
} from './books.js';
import type { ChapterReviews, NovelComment } from './books.js';
import MkA from '@/components/global/MkA.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';

export type CommentTab = 'chapter' | 'paragraph' | 'book';

const PAGE_SIZE = 30;

const props = defineProps<{
	bookId: string;
	chapterId: string;
}>();

const emit = defineEmits<{
	(ev: 'close'): void;
	(ev: 'refreshCounts'): void;
}>();

const tab = defineModel<CommentTab>('tab', { required: true });
const selectedParagraph = defineModel<number | null>('selectedParagraph', { required: true });

const t = i18n.ts._novels;

function selectTab(next: CommentTab): void {
	tab.value = next;
}

// Chapter reviews
const reviews = ref<NovelComment[]>([]);
const reviewSummary = ref<ChapterReviews['summary']>({ reviewCount: 0, ratingAverage: 0 });
const reviewsLoaded = ref(false);
const reviewsLoading = ref(false);
const reviewsLoadingMore = ref(false);
const reviewsHasMore = ref(false);
const reviewsError = ref('');
const reviewRating = ref(5);
const reviewBody = ref('');
const reviewHasExisting = ref(false);
const reviewSaving = ref(false);
const reviewError = ref('');
let reviewInitialized = false;
let reviewGeneration = 0;

async function loadReviews(reset: boolean): Promise<void> {
	if (reset) {
		reviewGeneration++;
		reviewsLoading.value = true;
		reviewsLoadingMore.value = false;
		reviewsError.value = '';
	} else {
		if (reviewsLoadingMore.value || !reviewsHasMore.value || reviews.value.length === 0) return;
		reviewsLoadingMore.value = true;
	}
	const generation = reviewGeneration;
	try {
		const untilId = reset ? undefined : reviews.value[reviews.value.length - 1]?.id;
		const data = await fetchChapterReviews(props.chapterId, untilId);
		if (generation !== reviewGeneration) return;
		if (reset) {
			reviews.value = data.reviews;
			reviewSummary.value = data.summary;
		} else {
			const known = new Set(reviews.value.map(comment => comment.id));
			reviews.value = [...reviews.value, ...data.reviews.filter(comment => !known.has(comment.id))];
		}
		reviewsLoaded.value = true;
		reviewsHasMore.value = data.reviews.length >= PAGE_SIZE;
		if (!reviewInitialized) {
			reviewInitialized = true;
			const mine = reviews.value.find(comment => comment.userId === $i?.id);
			if (mine) {
				reviewHasExisting.value = true;
				reviewRating.value = mine.rating ?? 5;
				reviewBody.value = mine.body;
			}
		}
	} catch {
		if (generation !== reviewGeneration) return;
		if (reset) reviewsError.value = t.commentReviewFailed;
	} finally {
		if (generation === reviewGeneration) {
			reviewsLoading.value = false;
			reviewsLoadingMore.value = false;
		}
	}
}

function loadReviewsMore(): void {
	void loadReviews(false);
}

async function submitReview(): Promise<void> {
	if (reviewSaving.value) return;
	reviewError.value = '';
	if (reviewRating.value < 1 || reviewRating.value > 5) {
		reviewError.value = t.commentRatingRequired;
		return;
	}
	reviewSaving.value = true;
	try {
		await saveChapterReview(props.chapterId, reviewRating.value, reviewBody.value);
		reviewHasExisting.value = true;
		await loadReviews(true);
	} catch {
		reviewError.value = t.commentReviewFailed;
	} finally {
		reviewSaving.value = false;
	}
}

function onReviewDeleted(id: string): void {
	reviews.value = reviews.value.filter(comment => comment.id !== id);
	emit('refreshCounts');
	void loadReviews(true);
}

// Paragraph comments
const paragraphComments = ref<NovelComment[]>([]);
const paragraphLoaded = ref(false);
const paragraphLoading = ref(false);
const paragraphLoadingMore = ref(false);
const paragraphHasMore = ref(false);
const paragraphErrorList = ref('');
const paragraphDraft = ref('');
const paragraphError = ref('');
const paragraphSaving = ref(false);
let paragraphGeneration = 0;

async function loadParagraphComments(reset: boolean): Promise<void> {
	const index = selectedParagraph.value;
	if (index == null) {
		paragraphComments.value = [];
		paragraphLoaded.value = false;
		paragraphHasMore.value = false;
		paragraphErrorList.value = '';
		return;
	}
	if (reset) {
		paragraphGeneration++;
		paragraphLoading.value = true;
		paragraphLoadingMore.value = false;
		paragraphErrorList.value = '';
	} else {
		if (paragraphLoadingMore.value || !paragraphHasMore.value || paragraphComments.value.length === 0) return;
		paragraphLoadingMore.value = true;
	}
	const generation = paragraphGeneration;
	try {
		const untilId = reset ? undefined : paragraphComments.value[paragraphComments.value.length - 1]?.id;
		const data = await fetchParagraphComments(props.chapterId, index, untilId);
		if (generation !== paragraphGeneration || selectedParagraph.value !== index) return;
		if (reset) {
			paragraphComments.value = data;
		} else {
			const known = new Set(paragraphComments.value.map(comment => comment.id));
			paragraphComments.value = [...paragraphComments.value, ...data.filter(comment => !known.has(comment.id))];
		}
		paragraphLoaded.value = true;
		paragraphHasMore.value = data.length >= PAGE_SIZE;
	} catch {
		if (generation === paragraphGeneration) {
			if (reset) paragraphErrorList.value = t.commentFailed;
		}
	} finally {
		if (generation === paragraphGeneration) {
			paragraphLoading.value = false;
			paragraphLoadingMore.value = false;
		}
	}
}

function loadParagraphCommentsMore(): void {
	void loadParagraphComments(false);
}

async function submitParagraphComment(): Promise<void> {
	const index = selectedParagraph.value;
	if (index == null || paragraphSaving.value) return;
	const body = paragraphDraft.value.trim();
	if (body === '') return;
	paragraphError.value = '';
	paragraphSaving.value = true;
	try {
		await createParagraphComment(props.chapterId, index, body);
		paragraphDraft.value = '';
		await loadParagraphComments(true);
		emit('refreshCounts');
	} catch {
		paragraphError.value = t.commentFailed;
	} finally {
		paragraphSaving.value = false;
	}
}

function onParagraphDeleted(id: string): void {
	paragraphComments.value = paragraphComments.value.filter(comment => comment.id !== id);
	emit('refreshCounts');
	void loadParagraphComments(true);
}

// Book comments
const bookComments = ref<NovelComment[]>([]);
const bookLoaded = ref(false);
const bookLoading = ref(false);
const bookLoadingMore = ref(false);
const bookHasMore = ref(false);
const bookErrorList = ref('');
const bookDraft = ref('');
const bookError = ref('');
const bookSaving = ref(false);
let bookGeneration = 0;

async function loadBookComments(reset: boolean): Promise<void> {
	if (reset) {
		bookGeneration++;
		bookLoading.value = true;
		bookLoadingMore.value = false;
		bookErrorList.value = '';
	} else {
		if (bookLoadingMore.value || !bookHasMore.value || bookComments.value.length === 0) return;
		bookLoadingMore.value = true;
	}
	const generation = bookGeneration;
	try {
		const untilId = reset ? undefined : bookComments.value[bookComments.value.length - 1]?.id;
		const data = await fetchBookComments(props.bookId, untilId);
		if (generation !== bookGeneration) return;
		if (reset) {
			bookComments.value = data;
		} else {
			const known = new Set(bookComments.value.map(comment => comment.id));
			bookComments.value = [...bookComments.value, ...data.filter(comment => !known.has(comment.id))];
		}
		bookLoaded.value = true;
		bookHasMore.value = data.length >= PAGE_SIZE;
	} catch {
		if (generation === bookGeneration) {
			if (reset) bookErrorList.value = t.commentFailed;
		}
	} finally {
		if (generation === bookGeneration) {
			bookLoading.value = false;
			bookLoadingMore.value = false;
		}
	}
}

function loadBookCommentsMore(): void {
	void loadBookComments(false);
}

async function submitBookComment(): Promise<void> {
	if (bookSaving.value) return;
	const body = bookDraft.value.trim();
	if (body === '') return;
	bookError.value = '';
	bookSaving.value = true;
	try {
		await createBookComment(props.bookId, body);
		bookDraft.value = '';
		await loadBookComments(true);
		emit('refreshCounts');
	} catch {
		bookError.value = t.commentFailed;
	} finally {
		bookSaving.value = false;
	}
}

function onBookDeleted(id: string): void {
	bookComments.value = bookComments.value.filter(comment => comment.id !== id);
	emit('refreshCounts');
	void loadBookComments(true);
}

function ensureLoaded(): void {
	if (tab.value === 'chapter' && !reviewsLoaded.value && !reviewsLoading.value) {
		void loadReviews(true);
	} else if (tab.value === 'paragraph' && selectedParagraph.value != null && !paragraphLoaded.value && !paragraphLoading.value) {
		void loadParagraphComments(true);
	} else if (tab.value === 'book' && !bookLoaded.value && !bookLoading.value) {
		void loadBookComments(true);
	}
}

watch(tab, (next, previous) => {
	if (next === 'paragraph' && previous !== 'paragraph') {
		void loadParagraphComments(true);
	} else if (next === 'chapter' && previous !== 'chapter') {
		void loadReviews(true);
	} else if (next === 'book' && previous !== 'book') {
		void loadBookComments(true);
	}
}, { immediate: true });

watch(selectedParagraph, (next, previous) => {
	if (tab.value !== 'paragraph' || next === previous) return;
	paragraphDraft.value = '';
	paragraphError.value = '';
	void loadParagraphComments(true);
});

watch(() => props.chapterId, () => {
	reviews.value = [];
	reviewSummary.value = { reviewCount: 0, ratingAverage: 0 };
	reviewsLoaded.value = false;
	reviewsError.value = '';
	reviewInitialized = false;
	reviewHasExisting.value = false;
	reviewRating.value = 5;
	reviewBody.value = '';
	paragraphComments.value = [];
	paragraphLoaded.value = false;
	paragraphErrorList.value = '';
	paragraphDraft.value = '';
	ensureLoaded();
});
</script>

<style lang="scss" module>
.panel {
	display: flex;
	flex-direction: column;
	min-width: 0;
	min-height: 0;
	height: 100%;
	border: solid 0.5px color-mix(in srgb, var(--MI_THEME-fg) 10%, transparent);
	border-radius: 14px;
	background: color-mix(in srgb, var(--MI_THEME-panel, var(--MI_THEME-bg)) 72%, var(--MI_THEME-bg));
	overflow: hidden;
}

.header {
	flex-shrink: 0;
	padding: 12px 12px 0;
	border-bottom: solid 0.5px color-mix(in srgb, var(--MI_THEME-fg) 9%, transparent);
}

.titleRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
}

.title {
	margin: 0;
	font-size: 1em;
	font-weight: 700;
}

.closeButton {
	display: grid;
	place-items: center;
	width: 28px;
	height: 28px;
	border-radius: 8px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 56%, transparent);

	&:hover {
		background: color-mix(in srgb, var(--MI_THEME-fg) 8%, transparent);
		color: var(--MI_THEME-fg);
	}
}

.tabs {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 2px;
	margin-top: 8px;
}

.tab {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 5px;
	min-width: 0;
	padding: 8px 4px;
	border-bottom: solid 2px transparent;
	color: color-mix(in srgb, var(--MI_THEME-fg) 56%, transparent);
	font-size: 0.76em;
	white-space: nowrap;
	transition: color 0.15s, border-color 0.15s;

	&:hover {
		color: var(--MI_THEME-fg);
	}

	span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
}

.tabActive {
	border-bottom-color: var(--MI_THEME-accent);
	color: var(--MI_THEME-accent);
	font-weight: 600;
}

.body {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	overscroll-behavior: contain;
}

.section {
	display: flex;
	flex-direction: column;
	gap: 10px;
	padding: 12px;
}

.composer {
	display: flex;
	flex-direction: column;
	gap: 8px;
	padding: 10px;
	border: solid 0.5px color-mix(in srgb, var(--MI_THEME-fg) 12%, transparent);
	border-radius: 10px;
	background: color-mix(in srgb, var(--MI_THEME-panel, var(--MI_THEME-bg)) 55%, var(--MI_THEME-bg));
}

.composerHead {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
}

.fieldLabel {
	color: color-mix(in srgb, var(--MI_THEME-fg) 72%, transparent);
	font-size: 0.78em;
	font-weight: 600;
}

.ratingPicker {
	display: flex;
	align-items: center;
	gap: 2px;
}

.starButton {
	display: grid;
	place-items: center;
	width: 26px;
	height: 26px;
	border-radius: 6px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 36%, transparent);
	font-size: 0.95em;

	&:hover {
		background: color-mix(in srgb, #f59e0b 10%, transparent);
	}
}

.starActive {
	color: #f59e0b;
}

.textarea {
	box-sizing: border-box;
	width: 100%;
	min-height: 70px;
	padding: 8px 10px;
	resize: vertical;
	border: solid 0.5px color-mix(in srgb, var(--MI_THEME-fg) 16%, transparent);
	border-radius: 8px;
	outline: none;
	background: var(--MI_THEME-bg);
	color: var(--MI_THEME-fg);
	font: inherit;
	font-size: 0.84em;
	line-height: 1.55;

	&:focus {
		border-color: var(--MI_THEME-accent);
	}
}

.composerFoot {
	display: flex;
	align-items: center;
	justify-content: flex-end;
	gap: 8px;
}

.error {
	margin-right: auto;
	color: var(--MI_THEME-error, #e5484d);
	font-size: 0.74em;
	line-height: 1.4;
}

.loginHint {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px 10px;
	padding: 9px 10px;
	border: dashed 0.5px color-mix(in srgb, var(--MI_THEME-fg) 16%, transparent);
	border-radius: 10px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 58%, transparent);
	font-size: 0.78em;
}

.loginLink {
	color: var(--MI_THEME-accent);
	font-weight: 600;
}

.summary,
.paragraphLabel {
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.76em;
	font-weight: 600;
}

.stateBox {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;
	padding: 20px 12px;
	border-radius: 10px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 3%, transparent);
	color: color-mix(in srgb, var(--MI_THEME-fg) 52%, transparent);
	font-size: 0.78em;
	line-height: 1.5;
	text-align: center;

	i {
		font-size: 1.5em;
		opacity: 0.6;
	}
}

.list {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.moreButton {
	align-self: center;
	margin-top: 2px;
}
</style>
