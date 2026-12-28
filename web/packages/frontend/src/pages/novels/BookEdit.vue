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
			<section :class="$style.coverEditor">
				<div :class="$style.coverPreview">
					<img v-if="coverUrl" :src="coverUrl" alt="" :class="$style.coverImage"/>
					<span v-else :class="$style.coverPlaceholder" aria-hidden="true">
						<i class="ti ti-photo"></i>
					</span>
				</div>
				<div :class="$style.coverActions">
					<div :class="$style.coverButtons">
						<MkButton small :disabled="busy" @click="chooseCover">
							<i class="ti ti-image"></i> {{ i18n.ts._pages.eyeCatchingImageSet }}
						</MkButton>
						<MkButton v-if="coverUrl" small :disabled="busy" @click="clearCover">
							<i class="ti ti-x"></i> {{ i18n.ts.clear }}
						</MkButton>
					</div>
				</div>
			</section>
			<MkTextarea v-model="description" :disabled="busy" tall>
				<template #label>{{ t.description }}</template>
				<template #caption>{{ descriptionLength.toLocaleString() }} / 2,000 {{ t.characters }}</template>
			</MkTextarea>
			<MkSwitch v-model="draft" :disabled="busy">{{ t.draft }}</MkSwitch>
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
import MkSwitch from '@/components/MkSwitch.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import { selectFile } from '@/utility/drive.js';
import { bookPath, fetchBook } from './books.js';

const props = defineProps<{ bookId?: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const title = ref('');
const description = ref('');
const draft = ref(false);
const loading = ref(false);
const failed = ref(false);
const denied = ref(false);
const busy = ref(false);
const ready = ref(false);
const coverUrl = ref<string | null>(null);
const coverFileId = ref<string | null>(null);
const coverDirty = ref(false);

let controller: AbortController | null = null;
let generation = 0;
let coverGeneration = 0;

const titleLength = computed(() => Array.from(title.value).length);
const descriptionLength = computed(() => Array.from(description.value).length);
const invalid = computed(() => !title.value.trim() || titleLength.value > 150 || descriptionLength.value > 2000);

function resetCover(url: string | null = null): void {
	coverGeneration++;
	coverUrl.value = url;
	coverFileId.value = null;
	coverDirty.value = false;
}

async function chooseCover(ev: PointerEvent): Promise<void> {
	if (busy.value || !ready.value) return;
	const run = ++coverGeneration;
	try {
		const file = await selectFile({
			anchorElement: ev.currentTarget ?? ev.target,
			multiple: false,
		});
		if (run !== coverGeneration || busy.value || !ready.value || file == null) return;
		if (file.isSensitive) {
			os.alert({ type: 'error', text: i18n.ts.cannotUploadBecauseInappropriate });
			return;
		}
		if (!file.type.startsWith('image/')) {
			os.alert({ type: 'error', text: i18n.ts.cannotUploadBecauseUnallowedFileType });
			return;
		}
		coverUrl.value = file.thumbnailUrl ?? file.url;
		coverFileId.value = file.id;
		coverDirty.value = true;
	} catch {
		// Selection and upload errors are presented by the shared picker.
	}
}

function clearCover(): void {
	coverGeneration++;
	coverUrl.value = null;
	coverFileId.value = null;
	coverDirty.value = true;
}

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
	draft.value = false;
	resetCover();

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
		draft.value = book.draft;
		coverUrl.value = book.coverUrl;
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
		const data: { title: string; description: string; draft: boolean; coverFileId?: string | null } = {
			title: title.value,
			description: description.value,
			draft: draft.value,
		};
		if (coverDirty.value) data.coverFileId = coverFileId.value;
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
	resetCover();
});

definePage(() => ({
	title: props.bookId ? t.editBook : t.createBook,
	icon: 'ti ti-book',
}));
</script>

<style lang="scss" module>
.coverEditor {
	display: flex;
	align-items: center;
	gap: 14px;
	padding: 10px 12px;
	border-radius: 10px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 3%, transparent);
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.coverPreview {
	display: flex;
	flex: none;
	align-items: center;
	justify-content: center;
	width: 104px;
	aspect-ratio: 2 / 3;
	overflow: hidden;
	border-radius: 5px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 6%, var(--MI_THEME-panel));
	box-shadow:
		0 0 0 1px var(--MI_THEME-divider),
		0 6px 12px -8px rgb(0 0 0 / 0.38);
}

.coverImage {
	display: block;
	width: 100%;
	height: 100%;
	object-fit: cover;
}

.coverPlaceholder {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.35);
	font-size: 1.8rem;
}

.coverActions {
	display: flex;
	flex-direction: column;
	gap: 8px;
	min-width: 0;
}

.coverButtons {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
}

@media (max-width: 480px) {
	.coverEditor {
		gap: 12px;
		padding: 10px;
	}

	.coverPreview {
		width: 88px;
	}
}
</style>
