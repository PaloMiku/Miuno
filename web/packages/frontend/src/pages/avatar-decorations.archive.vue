<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps">
	<div :class="$style.actions">
		<MkButton primary :wait="importing" @click="onImportClicked($event)">
			<i class="ti ti-file-zip"></i>
			{{ i18n.ts._avatarDecorationsArchive.import }}
		</MkButton>
		<MkButton :wait="exporting" @click="onExportClicked">
			<i class="ti ti-download"></i>
			{{ i18n.ts._avatarDecorationsArchive.export }}
		</MkButton>
	</div>

	<div v-if="importResult != null" :class="$style.result">
		<div :class="$style.counts">
			<span :class="[$style.count, $style.success]">{{ i18n.ts._avatarDecorationsArchive.imported }} {{ importResult.imported }}</span>
			<span v-if="importResult.replaced > 0" :class="$style.count">{{ i18n.ts._avatarDecorationsArchive.replaced }} {{ importResult.replaced }}</span>
			<span v-if="importResult.skipped > 0" :class="$style.count">{{ i18n.ts._avatarDecorationsArchive.skipped }} {{ importResult.skipped }}</span>
			<span v-if="importResult.failed > 0" :class="[$style.count, $style.failed]">{{ i18n.ts._avatarDecorationsArchive.failed }} {{ importResult.failed }}</span>
			<span :class="$style.count">{{ i18n.ts._avatarDecorationsArchive.total }} {{ importResult.total }}</span>
		</div>
		<ul v-if="importResult.warnings.length > 0" :class="$style.errors">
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
				{{ i18n.tsx._avatarDecorationsArchive.moreFailures({ count: importResult.errors.length - shownFailures.length }) }}
			</li>
		</ul>
	</div>

	<div v-if="exportResult != null" :class="$style.result">
		<div :class="$style.counts">
			<span :class="$style.count">{{ i18n.ts._avatarDecorationsArchive.exported }} {{ exportResult.exported }}</span>
			<span v-if="exportResult.missing > 0" :class="[$style.count, $style.failed]">{{ i18n.ts._avatarDecorationsArchive.missing }} {{ exportResult.missing }}</span>
		</div>
		<ul v-if="exportResult.failures.length > 0" :class="$style.errors">
			<li v-for="failure in exportResult.failures" :key="'failure-' + failure.fileName + failure.name">
				<code>{{ failure.fileName }}</code>
				<span>{{ failure.reason }}</span>
			</li>
		</ul>
		<a :class="$style.download" :href="exportResult.url" download>
			<i class="ti ti-download"></i>
			{{ i18n.ts._avatarDecorationsArchive.download }} ({{ exportResult.name }})
		</a>
	</div>
</div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import MkButton from '@/components/MkButton.vue';
import { miunoApi } from '@/utility/misskey-api.js';
import { selectFile } from '@/utility/drive.js';

type ArchiveFailure = {
	fileName: string;
	name: string;
	reason: string;
};

type ImportResult = {
	imported: number;
	replaced: number;
	skipped: number;
	failed: number;
	total: number;
	errors: ArchiveFailure[];
	warnings: ArchiveFailure[];
};

type ExportResult = {
	fileId: string;
	url: string;
	name: string;
	exported: number;
	missing: number;
	failures: ArchiveFailure[];
};

const emit = defineEmits<{
	(ev: 'imported'): void;
}>();

const MAXIMUM_SHOWN_FAILURES = 12;

const importing = ref(false);
const exporting = ref(false);
const importResult = ref<ImportResult | null>(null);
const exportResult = ref<ExportResult | null>(null);

const shownFailures = computed(() => importResult.value?.errors.slice(0, MAXIMUM_SHOWN_FAILURES) ?? []);

async function onImportClicked(event: MouseEvent) {
	const file = await selectFile({
		anchorElement: event.currentTarget as HTMLElement,
		multiple: false,
	});
	importing.value = true;
	try {
		importResult.value = await os.promiseDialog(miunoApi('miuno/avatar-decoration/import-zip', { fileId: file.id }));
		emit('imported');
	} catch (err) {
		importResult.value = null;
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: `${i18n.ts._avatarDecorationsArchive.importFailed}\n${errorText(err)}`,
		});
	} finally {
		importing.value = false;
	}
}

async function onExportClicked() {
	exporting.value = true;
	try {
		exportResult.value = await os.promiseDialog(miunoApi('miuno/avatar-decoration/export', {}));
	} catch (err) {
		exportResult.value = null;
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: `${i18n.ts._avatarDecorationsArchive.exportFailed}\n${errorText(err)}`,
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
