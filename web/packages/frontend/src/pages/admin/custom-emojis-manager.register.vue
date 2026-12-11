<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_spacer">
	<div class="_gaps">
		<MkFolder>
			<template #icon><i class="ti ti-settings"></i></template>
			<template #label>{{ i18n.ts._customEmojisManager._local._register.uploadSettingTitle }}</template>
			<template #caption>{{ i18n.ts._customEmojisManager._local._register.uploadSettingDescription }}</template>

			<div class="_gaps">
				<MkSelect v-model="selectedFolderId" :items="selectedFolderIdDef">
					<template #label>{{ i18n.ts.uploadFolder }}</template>
				</MkSelect>

				<MkSwitch v-model="directoryToCategory">
					<template #label>{{ i18n.ts._customEmojisManager._local._register.directoryToCategoryLabel }}</template>
					<template #caption>{{ i18n.ts._customEmojisManager._local._register.directoryToCategoryCaption }}</template>
				</MkSwitch>
			</div>
		</MkFolder>

		<MkFolder>
			<template #icon><i class="ti ti-file-zip"></i></template>
			<template #label>{{ i18n.ts._customEmojisManager._archive.title }}</template>
			<template #caption>{{ i18n.ts._customEmojisManager._archive.caption }}</template>
			<XArchive/>
		</MkFolder>

		<MkFolder>
			<template #icon><i class="ti ti-notes"></i></template>
			<template #label>{{ i18n.ts._customEmojisManager._gridCommon.registrationLogs }}</template>
			<template #caption>
				{{ i18n.ts._customEmojisManager._gridCommon.registrationLogsCaption }}
			</template>
			<XRegisterLogs :logs="requestLogs"/>
		</MkFolder>

		<div class="_buttonsCenter">
			<MkButton primary rounded @click="onFileSelectClicked">{{ i18n.ts.upload }}</MkButton>
			<MkButton primary rounded @click="onDriveSelectClicked">{{ i18n.ts.fromDrive }}</MkButton>
			<MkButton primary rounded @click="onUrlSelectClicked">{{ i18n.ts.fromUrl }}</MkButton>
		</div>

		<div
			:class="[$style.dropZone, { [$style.dropZoneActive]: isDragOver }]"
			data-testid="register-drop-zone"
			@dragenter.prevent="isDragOver = true"
			@dragover.prevent="isDragOver = true"
			@dragleave.prevent="isDragOver = false"
			@drop.prevent="onDrop"
		>
			<i class="ti ti-cloud-upload"></i>
			<span>{{ i18n.ts._customEmojisManager._local._register.dropFilesHere }}</span>
		</div>

		<div v-if="gridItems.length > 0" :class="$style.gridArea">
			<MkGrid
				:data="gridItems"
				:settings="setupGrid()"
				@event="onGridEvent"
			/>
		</div>

		<div v-if="gridItems.length > 0" :class="$style.footer">
			<MkButton :disabled="checkedCount === 0" @click="onSetCategoryClicked">
				{{ i18n.tsx._customEmojisManager._local._register.setCategoryForSelection({ count: checkedCount }) }}
			</MkButton>
			<div :class="$style.footerSpacer"></div>
			<MkButton primary :disabled="registerButtonDisabled || registering" @click="onRegistryClicked">
				{{ i18n.ts.registration }}
			</MkButton>
			<MkButton @click="onClearClicked">
				{{ i18n.ts.clear }}
			</MkButton>
		</div>
	</div>
</div>
</template>

<script setup lang="ts">
import * as Misskey from 'misskey-js';
import { computed, onMounted, ref, useCssModule } from 'vue';
import type { RequestLogItem } from '@/pages/admin/custom-emojis-manager.impl.js';
import type { GridCellValidationEvent, GridCellValueChangeEvent, GridEvent } from '@/components/grid/grid-event.js';
import type { DroppedFile } from '@/utility/file-drop.js';
import type { GridSetting } from '@/components/grid/grid.js';
import type { GridRow } from '@/components/grid/row.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { emojiOperations } from '@/pages/admin/custom-emojis-manager.operations.js';
import { runWithConcurrency } from '@/pages/admin/custom-emojis-manager.impl.js';
import {
	categoryFromDroppedPath,
	emojiNameFromFileName,
	emptyStrToEmptyArray,
	emptyStrToNull,
	roleIdsParser,
} from '@/pages/admin/custom-emojis-manager.impl.js';
import MkGrid from '@/components/grid/MkGrid.vue';
import { i18n } from '@/i18n.js';
import MkSelect from '@/components/MkSelect.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import MkFolder from '@/components/MkFolder.vue';
import MkButton from '@/components/MkButton.vue';
import * as os from '@/os.js';
import { validators } from '@/components/grid/cell-validators.js';
import { chooseDriveFile, chooseFileFromPcAndUpload, chooseFileFromUrl, uploadFile } from '@/utility/drive.js';
import { extractDroppedItems, flattenDroppedFiles } from '@/utility/file-drop.js';
import XRegisterLogs from '@/pages/admin/custom-emojis-manager.logs.vue';
import XArchive from '@/pages/admin/custom-emojis-manager.archive.vue';
import { copyGridDataToClipboard } from '@/components/grid/grid-utils.js';
import { useMkSelect } from '@/composables/use-mkselect.js';

import { prefer } from '@/preferences.js';

const MAXIMUM_EMOJI_REGISTER_COUNT = 100;
const REGISTER_CONCURRENCY = 4;

type RegistrationOutcome = {
	item: GridItem;
	success: boolean;
	err: unknown;
};

type FolderItem = {
	id?: string;
	name: string;
};

type GridItem = {
	checked: boolean;
	fileId: string;
	url: string;
	name: string;
	host: string;
	category: string;
	aliases: string;
	license: string;
	isSensitive: boolean;
	localOnly: boolean;
	roleIdsThatCanBeUsedThisEmojiAsReaction: { id: string, name: string }[];
	type: string | null;
};

function setupGrid(): GridSetting {
	const $style = useCssModule();

	const required = validators.required();
	const regex = validators.regex(/^[a-zA-Z0-9_]+$/);
	const unique = validators.unique();

	function removeRows(rows: GridRow[]) {
		const idxes = [...new Set(rows.map(it => it.index))];
		gridItems.value = gridItems.value.filter((_, i) => !idxes.includes(i));
	}

	return {
		row: {
			showNumber: true,
			selectable: true,
			minimumDefinitionCount: 100,
			styleRules: [
				{
					// 1つでもバリデーションエラーがあれば行全体をエラー表示する
					condition: ({ cells }) => cells.some(it => !it.violation.valid),
					applyStyle: { className: $style.violationRow },
				},
			],
			// 行のコンテキストメニュー設定
			contextMenuFactory: (row, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.copySelectionRows,
						icon: 'ti ti-copy',
						action: () => copyGridDataToClipboard(gridItems, context),
					},
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.deleteSelectionRows,
						icon: 'ti ti-trash',
						action: () => removeRows(context.rangedRows),
					},
				];
			},
			events: {
				delete(rows) {
					removeRows(rows);
				},
			},
		},
		cols: [
			{ bindTo: 'checked', type: 'boolean', editable: true, width: 34 },
			{ bindTo: 'url', icon: 'ti-icons', type: 'image', editable: false, width: 'auto', validators: [required] },
			{
				bindTo: 'name', title: i18n.ts.name, type: 'text', editable: true, width: 140,
				validators: [required, regex, unique],
			},
			{ bindTo: 'category', title: i18n.ts.category, type: 'text', editable: true, width: 140 },
			{ bindTo: 'aliases', title: i18n.ts._customEmojisManager._filter.aliases, type: 'text', editable: true, width: 140 },
			{ bindTo: 'license', title: i18n.ts.license, type: 'text', editable: true, width: 140 },
			{ bindTo: 'isSensitive', title: i18n.ts.sensitive, type: 'boolean', editable: true, width: 90 },
			{ bindTo: 'localOnly', title: i18n.ts.localOnly, type: 'boolean', editable: true, width: 90 },
			{
				bindTo: 'roleIdsThatCanBeUsedThisEmojiAsReaction', title: i18n.ts.role, type: 'text', editable: true, width: 140,
				valueTransformer: (row) => {
					// バックエンドからからはIDと名前のペア配列で受け取るが、表示にIDがあると煩雑なので名前だけにする
					return gridItems.value[row.index].roleIdsThatCanBeUsedThisEmojiAsReaction
						.map((it) => it.name)
						.join(',');
				},
				customValueEditor: async (row) => {
					// ID直記入は体験的に最悪なのでモーダルを使って入力する
					const current = gridItems.value[row.index].roleIdsThatCanBeUsedThisEmojiAsReaction;
					const result = await os.selectRole({
						initialRoleIds: current.map(it => it.id),
						title: i18n.ts.rolesThatCanBeUsedThisEmojiAsReaction,
						infoMessage: i18n.ts.rolesThatCanBeUsedThisEmojiAsReactionEmptyDescription,
						publicOnly: true,
					});
					if (result.canceled) {
						return current;
					}

					const transform = result.result.map(it => ({ id: it.id, name: it.name }));
					gridItems.value[row.index].roleIdsThatCanBeUsedThisEmojiAsReaction = transform;

					return transform;
				},
				events: {
					paste: roleIdsParser,
					delete(cell) {
						// デフォルトはundefinedになるが、このプロパティは空配列にしたい
						gridItems.value[cell.row.index].roleIdsThatCanBeUsedThisEmojiAsReaction = [];
					},
				},
			},
			{ bindTo: 'type', type: 'text', editable: false, width: 90 },
		],
		cells: {
			// セルのコンテキストメニュー設定
			contextMenuFactory: (col, row, value, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.copySelectionRanges,
						icon: 'ti ti-copy',
						action: () => copyGridDataToClipboard(gridItems, context),
					},
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.deleteSelectionRanges,
						icon: 'ti ti-trash',
						action: () => removeRows(context.rangedCells.map(it => it.row)),
					},
				];
			},
		},
	};
}

const uploadFolders = ref<FolderItem[]>([]);
const gridItems = ref<GridItem[]>([]);
const {
	model: selectedFolderId,
	def: selectedFolderIdDef,
} = useMkSelect({
	items: computed(() => uploadFolders.value.map(folder => ({ label: folder.name, value: folder.id || '' }))),
	initialValue: prefer.s.uploadFolder,
});
const directoryToCategory = ref<boolean>(false);
const registerButtonDisabled = ref<boolean>(false);
const registering = ref<boolean>(false);
const requestLogs = ref<RequestLogItem[]>([]);
const isDragOver = ref<boolean>(false);

const checkedCount = computed(() => gridItems.value.filter(it => it.checked).length);

function errorText(err: unknown): string {
	if (err instanceof Error) return err.message;
	return JSON.stringify(err);
}

function addRows(rows: GridItem[]) {
	const room = MAXIMUM_EMOJI_REGISTER_COUNT - gridItems.value.length;
	if (room <= 0) {
		os.alert({
			type: 'warning',
			text: i18n.tsx._customEmojisManager._local._register.registerLimitReached({ count: MAXIMUM_EMOJI_REGISTER_COUNT }),
		});
		return;
	}
	if (rows.length > room) {
		os.alert({
			type: 'warning',
			text: i18n.tsx._customEmojisManager._local._register.registerLimitTruncated({ count: rows.length - room }),
		});
	}
	gridItems.value.push(...rows.slice(0, room));
}

async function onRegistryClicked() {
	if (registering.value) return;

	const items = gridItems.value.slice(0, MAXIMUM_EMOJI_REGISTER_COUNT);
	if (items.length === 0) return;

	const dialogSelection = await os.confirm({
		type: 'info',
		text: i18n.tsx._customEmojisManager._local._register.confirmRegisterEmojisDescription({ count: items.length }),
	});

	if (dialogSelection.canceled) {
		return;
	}

	registering.value = true;
	let result: RegistrationOutcome[];
	try {
		result = await os.promiseDialog(runWithConcurrency(
			items,
			REGISTER_CONCURRENCY,
			async (item): Promise<RegistrationOutcome> => {
				try {
					await emojiOperations.add({
						name: item.name,
						category: emptyStrToNull(item.category),
						aliases: emptyStrToEmptyArray(item.aliases),
						license: emptyStrToNull(item.license),
						isSensitive: item.isSensitive,
						localOnly: item.localOnly,
						roleIdsThatCanBeUsedThisEmojiAsReaction: item.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => it.id),
						fileId: item.fileId,
					});
					return { item, success: true, err: undefined };
				} catch (err) {
					return { item, success: false, err };
				}
			},
		)) as RegistrationOutcome[];
	} finally {
		registering.value = false;
	}

	requestLogs.value = result.map(it => ({
		failed: !it.success,
		result: it.success ? 'success' : 'failed',
		url: it.item.url,
		name: it.item.name,
		error: it.err ? errorText(it.err) : undefined,
	}));

	const failedItems = result.filter(it => !it.success);
	if (failedItems.length > 0) {
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: `${i18n.tsx._customEmojisManager._local._register.registerResultSummary({
				success: result.length - failedItems.length,
				failed: failedItems.length,
			})}\n${i18n.ts._customEmojisManager._gridCommon.alertEmojisRegisterFailedDescription}`,
		});
	} else {
		os.toast(i18n.tsx._customEmojisManager._local._register.registerSucceeded({ count: result.length }));
	}

	// 登録に成功したものは一覧から除く
	const succeeded = new Set(result.filter(it => it.success).map(it => it.item));
	gridItems.value = gridItems.value.filter(it => !succeeded.has(it));
}

async function onSetCategoryClicked() {
	const targets = gridItems.value.filter(it => it.checked);
	if (targets.length === 0) return;

	const { canceled, result } = await os.inputText({
		title: i18n.ts.category,
		text: i18n.tsx._customEmojisManager._local._register.setCategoryDescription({ count: targets.length }),
		placeholder: i18n.ts.none,
		default: targets[0].category,
	});
	if (canceled) return;

	const category = result?.trim() ?? '';
	for (const item of targets) {
		item.category = category;
	}
}

async function onClearClicked() {
	const result = await os.confirm({
		type: 'warning',
		text: i18n.ts._customEmojisManager._local._register.confirmClearEmojisDescription,
	});

	if (!result.canceled) {
		gridItems.value = [];
	}
}

async function onFileSelectClicked() {
	const driveFiles = await chooseFileFromPcAndUpload({
		multiple: true,
		folderId: selectedFolderId.value,
	});

	addRows(driveFiles.map(it => fromDriveFile(it)));
}

async function onDriveSelectClicked() {
	const driveFiles = await chooseDriveFile({
		multiple: true,
	});
	addRows(driveFiles.map(it => fromDriveFile(it)));
}

async function onUrlSelectClicked() {
	// chooseFileFromUrl asks for the URL itself, so a promise dialog would put
	// its waiting spinner over the prompt.
	const driveFile = await chooseFileFromUrl();
	if (driveFile == null) return;
	addRows([fromDriveFile(driveFile)]);
}

async function onDrop(ev: DragEvent) {
	isDragOver.value = false;
	if (ev.dataTransfer == null) return;

	try {
		const items = await extractDroppedItems(ev);
		const files = flattenDroppedFiles(items);
		if (files.length === 0) return;

		await os.promiseDialog(uploadDroppedFiles(files));
	} catch (err) {
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: errorText(err),
		});
	}
}

async function uploadDroppedFiles(files: DroppedFile[]) {
	const added: GridItem[] = [];
	const failed: DroppedFile[] = [];

	await runWithConcurrency(files, REGISTER_CONCURRENCY, async (dropped) => {
		try {
			const fileName = dropped.path.split('/').pop() ?? dropped.file.name;
			const driveFile = await uploadFile(dropped.file, {
				name: fileName,
				folderId: selectedFolderId.value || null,
			}).filePromise;
			const category = directoryToCategory.value ? categoryFromDroppedPath(dropped.path) : null;
			added.push(fromDriveFile(driveFile, category));
		} catch {
			failed.push(dropped);
		}
		return true;
	});

	addRows(added);

	if (failed.length > 0) {
		await os.alert({
			type: 'error',
			title: i18n.ts.somethingHappened,
			text: i18n.tsx._customEmojisManager._local._register.dropUploadFailed({
				failed: failed.length,
				total: files.length,
			}),
		});
	}
}

function onGridEvent(event: GridEvent) {
	switch (event.type) {
		case 'cell-validation':
			onGridCellValidation(event);
			break;
		case 'cell-value-change':
			onGridCellValueChange(event);
			break;
	}
}

function onGridCellValidation(event: GridCellValidationEvent) {
	registerButtonDisabled.value = event.all.filter(it => !it.valid).length > 0;
}

function onGridCellValueChange(event: GridCellValueChangeEvent) {
	const { row, column, newValue } = event;
	if (gridItems.value.length > row.index && column.setting.bindTo in gridItems.value[row.index]) {
		(gridItems.value[row.index] as any)[column.setting.bindTo] = newValue;
	}
}

function fromDriveFile(it: Misskey.entities.DriveFile, category: string | null = null): GridItem {
	return {
		checked: false,
		fileId: it.id,
		url: it.url,
		name: emojiNameFromFileName(it.name),
		host: '',
		category: category ?? '',
		aliases: '',
		license: '',
		isSensitive: it.isSensitive,
		localOnly: false,
		roleIdsThatCanBeUsedThisEmojiAsReaction: [],
		type: it.type,
	};
}

async function refreshUploadFolders() {
	const result = await misskeyApi('drive/folders', {});
	uploadFolders.value = Array.of<FolderItem>({ name: '-' }, ...result);
}

onMounted(async () => {
	await refreshUploadFolders();
});
</script>

<style module lang="scss">
.violationRow {
	background-color: var(--MI_THEME-infoWarnBg);
}

.gridArea {
	padding-top: 8px;
	padding-bottom: 8px;
}

.footer {
	background-color: var(--MI_THEME-bg);

	position: sticky;
	left:0;
	bottom:0;
	z-index: 1;
	// stickyで追従させる都合上、フッター自身でpaddingを持つ必要があるため、親要素で画一的に指定している分をネガティブマージンで相殺している
	margin-top: calc(var(--MI-margin) * -1);
	margin-bottom: calc(var(--MI-margin) * -1);
	padding-top: var(--MI-margin);
	padding-bottom: var(--MI-margin);

	display: flex;
	gap: 8px;
	flex-wrap: wrap;
	justify-content: flex-end;
}

.footerSpacer {
	flex: 1;
}

.dropZone {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 8px;
	padding: 12px;
	border: 2px dashed var(--MI_THEME-divider);
	border-radius: 8px;
	color: var(--MI_THEME-fgTransparentWeak);
	text-align: center;
	transition: border-color 0.15s, background-color 0.15s;
}

.dropZoneActive {
	border-color: var(--MI_THEME-accent);
	background-color: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
}
</style>
