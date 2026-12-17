<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps">
	<div :class="$style.actions">
		<MkButton v-if="iAmAdmin" primary :wait="importing" @click="onImportClicked($event)">
			<i class="ti ti-file-zip"></i>
			{{ i18n.ts._customEmojisManager._archive.import }}
		</MkButton>
		<MkButton :wait="exporting" @click="onExportClicked">
			<i class="ti ti-download"></i>
			{{ i18n.ts._customEmojisManager._archive.export }}
		</MkButton>
	</div>

	<div v-if="importResult != null" :class="$style.result" data-testid="archive-import-result">
		<div :class="$style.counts">
			<span :class="[$style.count, $style.success]">{{ i18n.ts._customEmojisManager._archive.imported }} {{ importResult.imported }}</span>
			<span v-if="importResult.replaced > 0" :class="$style.count">{{ i18n.ts._customEmojisManager._archive.replaced }} {{ importResult.replaced }}</span>
			<span v-if="importResult.skipped > 0" :class="$style.count">{{ i18n.ts._customEmojisManager._archive.skipped }} {{ importResult.skipped }}</span>
			<span v-if="importResult.failed > 0" :class="[$style.count, $style.failed]" data-testid="archive-import-failed">{{ i18n.ts._customEmojisManager._archive.failed }} {{ importResult.failed }}</span>
			<span :class="$style.count">{{ i18n.ts._customEmojisManager._archive.total }} {{ importResult.total }}</span>
		</div>
		<ul v-if="importResult.warnings.length > 0" :class="$style.errors" data-testid="archive-import-warnings">
			<li v-for="warning in importResult.warnings" :key="'warning-' + warning.fileName + warning.name">
				<code>{{ warning.fileName }}</code>
				<span>{{ warning.reason }}</span>
			</li>
		</ul>
		<ul v-if="importResult.errors.length > 0" :class="$style.errors">
			<li v-for="failure in shownFailures" :key="failure.fileName + failure.name">
				<code>{{ failure.fileName }}</code>
				<span>{{ failure.reason }}</span>
			</li>
			<li v-if="importResult.errors.length > shownFailures.length" :class="$style.more">
				{{ i18n.tsx._customEmojisManager._archive.moreFailures({ count: importResult.errors.length - shownFailures.length }) }}
			</li>
		</ul>
		<div v-if="(importResult.failed > 0 || importResult.skipped > 0) && lastArchiveId != null" :class="$style.actions">
			<MkButton :wait="importing" @click="retryImport">{{ i18n.ts._customEmojisManager._archive.retryImport }}</MkButton>
		</div>
	</div>

	<div v-if="exportResult != null" :class="$style.result" data-testid="archive-export-result">
		<div :class="$style.counts">
			<span :class="$style.count">{{ i18n.ts._customEmojisManager._archive.exported }} {{ exportResult.exported }}</span>
			<span v-if="exportResult.missing > 0" :class="[$style.count, $style.failed]">{{ i18n.ts._customEmojisManager._archive.missing }} {{ exportResult.missing }}</span>
		</div>
		<ul v-if="exportResult.failures.length > 0" :class="$style.errors" data-testid="archive-export-failures">
			<li v-for="failure in exportResult.failures" :key="'failure-' + failure.fileName + failure.name">
				<code>{{ failure.fileName }}</code>
				<span>{{ failure.reason }}</span>
			</li>
		</ul>
		<a :class="$style.download" :href="exportResult.url" download data-testid="archive-export-download">
			<i class="ti ti-download"></i>
			{{ i18n.ts._customEmojisManager._archive.download }} ({{ exportResult.name }})
		</a>
	</div>
</div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { iAmAdmin } from '@/i.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import MkButton from '@/components/MkButton.vue';
import { selectFile } from '@/utility/drive.js';
import type { EmojiExportResult, EmojiImportResult } from '@/pages/admin/custom-emojis-manager.operations.js';
import { emojiOperations } from '@/pages/admin/custom-emojis-manager.operations.js';

const MAXIMUM_SHOWN_FAILURES = 12;

const importing = ref(false);
const exporting = ref(false);
const importResult = ref<EmojiImportResult | null>(null);
const exportResult = ref<EmojiExportResult | null>(null);
const lastArchiveId = ref<string | null>(null);

const shownFailures = computed(() => importResult.value?.errors.slice(0, MAXIMUM_SHOWN_FAILURES) ?? []);

async function importArchive(fileId: string) {
	importing.value = true;
	try {
		importResult.value = await os.promiseDialog(emojiOperations.importZipDetailed(fileId));
		lastArchiveId.value = fileId;
	} catch (err) {
		importResult.value = null;
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: `${i18n.ts._customEmojisManager._archive.importFailed}\n${errorText(err)}`,
		});
	} finally {
		importing.value = false;
	}
}

async function onImportClicked(event: MouseEvent) {
	const file = await selectFile({
		anchorElement: event.currentTarget as HTMLElement,
		multiple: false,
	});
	await importArchive(file.id);
}

function retryImport() {
	if (lastArchiveId.value == null) return;
	return importArchive(lastArchiveId.value);
}

async function onExportClicked() {
	exporting.value = true;
	try {
		exportResult.value = await os.promiseDialog(emojiOperations.exportDetailed());
	} catch (err) {
		exportResult.value = null;
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: `${i18n.ts._customEmojisManager._archive.exportFailed}\n${errorText(err)}`,
		});
	} finally {
		exporting.value = false;
	}
}

function errorText(err: unknown): string {
	if (err instanceof Error) return err.message;
	return JSON.stringify(err);
}
</script>

<style module lang="scss">
.actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
}

.result {
	display: flex;
	flex-direction: column;
	gap: 8px;
	padding: 10px 12px;
	border-radius: 8px;
	background-color: var(--MI_THEME-panel);
}

.counts {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
}

.count {
	padding: 2px 8px;
	border-radius: 999px;
	background-color: var(--MI_THEME-buttonBg);
	font-size: 0.9em;
	white-space: nowrap;
}

.success {
	background-color: var(--MI_THEME-infoBg);
}

.failed {
	background-color: var(--MI_THEME-infoWarnBg);
}

.errors {
	margin: 0;
	padding-inline-start: 18px;
	max-height: 180px;
	overflow-y: auto;
	font-size: 0.9em;
	display: flex;
	flex-direction: column;
	gap: 4px;

	code {
		font-family: var(--MI-font-monospace);
	}
}

.more {
	list-style: none;
	opacity: 0.8;
}

.download {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	width: fit-content;
	font-weight: bold;
}
</style>
