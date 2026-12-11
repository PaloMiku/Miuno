<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkModal ref="modal" preferType="dialog" zPriority="high" @click="onBackdropClick" @esc="onEsc" @closed="emit('closed')">
	<div :class="$style.sheet" data-testid="emoji-edit-panel">
		<header :class="$style.header">
			<div :class="$style.title">:{{ draft.name }}:</div>
			<button class="_button" :class="$style.close" :title="i18n.ts.close" @click="requestClose">
				<i class="ti ti-x"></i>
			</button>
		</header>

		<div :class="$style.body">
			<div :class="$style.preview">
				<img v-if="draft.url" :src="previewUrl" :alt="draft.name">
				<div v-else :class="$style.noImage"><i class="ti ti-photo-off"></i></div>
				<MkButton small :disabled="saving" @click="replaceFile">{{ i18n.ts.update }}</MkButton>
			</div>

			<div v-if="error" :class="$style.error" data-testid="emoji-edit-panel-error">
				<i class="ti ti-alert-triangle"></i>
				<span>{{ error }}</span>
			</div>

			<MkInput v-model="draft.name" :class="$style.field">
				<template #label>{{ i18n.ts.name }}</template>
				<template #caption>{{ nameCaption }}</template>
			</MkInput>

			<MkInput v-model="draft.category" :class="$style.field" data-testid="emoji-edit-panel-category">
				<template #label>{{ i18n.ts.category }}</template>
			</MkInput>

			<MkInput v-model="draft.aliases" :class="$style.field">
				<template #label>{{ i18n.ts.tags }}</template>
			</MkInput>

			<MkInput v-model="draft.license" :class="$style.field">
				<template #label>{{ i18n.ts.license }}</template>
			</MkInput>

			<MkSwitch v-model="draft.isSensitive">{{ i18n.ts.sensitive }}</MkSwitch>
			<MkSwitch v-model="draft.localOnly">{{ i18n.ts.localOnly }}</MkSwitch>

			<div :class="$style.roles">
				<div :class="$style.rolesLabel">{{ i18n.ts.rolesThatCanBeUsedThisEmojiAsReaction }}</div>
				<div :class="$style.rolesValue">
					<span v-if="draft.roleIdsThatCanBeUsedThisEmojiAsReaction.length === 0" :class="$style.rolesEmpty">{{ i18n.ts.none }}</span>
					<span v-for="role in draft.roleIdsThatCanBeUsedThisEmojiAsReaction" :key="role.id" :class="$style.roleBadge">{{ role.name }}</span>
				</div>
				<MkButton small @click="selectRoles">{{ i18n.ts.edit }}</MkButton>
			</div>

			<div :class="$style.readonly">
				<div><span :class="$style.readonlyKey">ID</span> <span :class="$style.mono">{{ item.id }}</span></div>
				<div v-if="item.host"><span :class="$style.readonlyKey">{{ i18n.ts.host }}</span> <span :class="$style.mono">@{{ item.host }}</span></div>
				<div v-if="item.updatedAt"><span :class="$style.readonlyKey">{{ i18n.ts.modified }}</span> <span :class="$style.mono">{{ item.updatedAt }}</span></div>
			</div>
		</div>

		<footer :class="$style.footer">
			<MkButton v-if="canDelete" danger :disabled="saving || deleting" @click="emit('delete')">{{ i18n.ts.delete }}</MkButton>
			<div :class="$style.spacer"></div>
			<MkButton :disabled="saving" @click="requestClose">{{ i18n.ts.cancel }}</MkButton>
			<MkButton primary :disabled="!canSave || saving" :wait="saving" @click="onSave">{{ i18n.ts.save }}</MkButton>
		</footer>
	</div>
</MkModal>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import type { EmojiEditPatch, GridItem } from '@/pages/admin/custom-emojis-manager.impl.js';
import * as os from '@/os.js';
import { i18n } from '@/i18n.js';
import MkModal from '@/components/MkModal.vue';
import MkButton from '@/components/MkButton.vue';
import MkInput from '@/components/MkInput.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { getProxiedImageUrl } from '@/utility/media-proxy.js';
import { selectFile } from '@/utility/drive.js';

const props = withDefaults(defineProps<{
	item: GridItem;
	otherNames: string[];
	saving?: boolean;
	deleting?: boolean;
	error?: string | null;
	canDelete?: boolean;
}>(), {
	saving: false,
	deleting: false,
	error: null,
	canDelete: true,
});

const emit = defineEmits<{
	(ev: 'save', patch: EmojiEditPatch): void;
	(ev: 'delete'): void;
	(ev: 'closed'): void;
}>();

const modal = useTemplateRef('modal');
const draft = ref<EmojiEditPatch>(emptyPatch());
const nameTouched = ref(false);

watch(() => props.item, (item) => {
	draft.value = toPatch(item);
	nameTouched.value = false;
}, { immediate: true });

function emptyPatch(): EmojiEditPatch {
	return {
		name: '',
		category: '',
		aliases: '',
		license: '',
		isSensitive: false,
		localOnly: false,
		roleIdsThatCanBeUsedThisEmojiAsReaction: [],
		url: '',
	};
}

function toPatch(item: GridItem): EmojiEditPatch {
	return {
		name: item.name,
		category: item.category,
		aliases: item.aliases,
		license: item.license,
		isSensitive: item.isSensitive,
		localOnly: item.localOnly,
		roleIdsThatCanBeUsedThisEmojiAsReaction: item.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => ({ ...it })),
		url: item.url,
		fileId: item.fileId,
	};
}

const previewUrl = computed(() => draft.value.url === '' ? '' : getProxiedImageUrl(draft.value.url, 'emoji'));

const nameError = computed(() => {
	const name = draft.value.name.trim();
	if (name === '') return i18n.ts._gridComponent._error.requiredValue;
	if (!/^[a-zA-Z0-9_]+$/.test(name)) return i18n.tsx._gridComponent._error.patternNotMatch({ pattern: '^[a-zA-Z0-9_]+$' });
	if (props.otherNames.includes(name)) return i18n.ts._gridComponent._error.notUnique;
	return null;
});

const nameCaption = computed(() => (nameTouched.value && nameError.value ? nameError.value : undefined));

const canSave = computed(() => nameError.value == null);

const dirty = computed(() => {
	const base = toPatch(props.item);
	return JSON.stringify({ ...base, url: undefined, fileId: undefined }) !== JSON.stringify({ ...draft.value, url: undefined, fileId: undefined })
		|| draft.value.fileId !== base.fileId;
});

async function replaceFile() {
	const file = await selectFile({ anchorElement: null, multiple: false });
	draft.value.url = file.url;
	draft.value.fileId = file.id;
}

async function selectRoles() {
	const result = await os.selectRole({
		initialRoleIds: draft.value.roleIdsThatCanBeUsedThisEmojiAsReaction.map(it => it.id),
		title: i18n.ts.rolesThatCanBeUsedThisEmojiAsReaction,
		infoMessage: i18n.ts.rolesThatCanBeUsedThisEmojiAsReactionEmptyDescription,
		publicOnly: true,
	});
	if (result.canceled) return;
	draft.value.roleIdsThatCanBeUsedThisEmojiAsReaction = result.result.map(it => ({ id: it.id, name: it.name }));
}

function onSave() {
	nameTouched.value = true;
	if (!canSave.value) return;
	emit('save', { ...draft.value, name: draft.value.name.trim() });
}

/**
 * Closes the modal, which releases its focus trap and then emits `closed`; the
 * parent unmounts the panel on that event. Unmounting without going through
 * MkModal.close() would leave the rest of the app inert.
 */
function close(): void {
	modal.value?.close();
}

async function requestClose() {
	if (dirty.value) {
		const { canceled } = await os.confirm({
			type: 'warning',
			text: i18n.ts._customEmojisManager._local._list.confirmDiscardEdits,
		});
		if (canceled) return;
	}
	close();
}

function onBackdropClick() {
	requestClose();
}

function onEsc() {
	requestClose();
}

defineExpose({ close });
</script>

<style lang="scss" module>
.sheet {
	display: flex;
	flex-direction: column;
	width: min(480px, 100%);
	height: 100%;
	max-height: 100%;
	margin-inline-start: auto;
	background-color: var(--MI_THEME-bg);
	border-radius: var(--MI-radius);
	overflow: hidden;
	text-align: start;
}

.header {
	display: flex;
	align-items: center;
	gap: 8px;
	padding: 12px 16px;
	border-bottom: 1px solid var(--MI_THEME-divider);
	flex-shrink: 0;
}

.title {
	flex: 1;
	min-width: 0;
	font-weight: bold;
	font-family: var(--MI-font-monospace, monospace);
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.close {
	width: 36px;
	height: 36px;
	border-radius: 999px;
	font-size: 18px;
}

.body {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	overscroll-behavior: contain;
	padding: 16px;
	display: flex;
	flex-direction: column;
	gap: 14px;
}

.preview {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;

	> img {
		max-width: 100%;
		max-height: 160px;
		object-fit: contain;
		border-radius: var(--MI-radius);
	}
}

.noImage {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 100%;
	height: 120px;
	font-size: 28px;
	color: var(--MI_THEME-fgTransparentWeak);
	border: 1px dashed var(--MI_THEME-divider);
	border-radius: var(--MI-radius);
}

.field {
	width: 100%;
}

.error {
	display: flex;
	align-items: flex-start;
	gap: 8px;
	padding: 8px 12px;
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-infoWarnBg);
	overflow-wrap: anywhere;
}

.roles {
	display: flex;
	flex-direction: column;
	align-items: flex-start;
	gap: 6px;
}

.rolesLabel {
	font-size: 90%;
	font-weight: bold;
}

.rolesValue {
	display: flex;
	flex-wrap: wrap;
	gap: 4px;
}

.rolesEmpty {
	color: var(--MI_THEME-fgTransparentWeak);
}

.roleBadge {
	padding: 1px 8px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 999px;
	font-size: 80%;
}

.readonly {
	display: flex;
	flex-direction: column;
	gap: 4px;
	padding-top: 8px;
	border-top: 1px solid var(--MI_THEME-divider);
	font-size: 80%;
	color: var(--MI_THEME-fgTransparentWeak);
	overflow-wrap: anywhere;
}

.readonlyKey {
	font-weight: bold;
}

.mono {
	font-family: var(--MI-font-monospace, monospace);
}

.footer {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
	padding: 12px 16px;
	padding-bottom: max(12px, env(safe-area-inset-bottom));
	border-top: 1px solid var(--MI_THEME-divider);
	flex-shrink: 0;
}

.spacer {
	flex: 1;
}

@media (max-width: 600px) {
	// MkModal reserves a 16px gutter on small screens; cancel it so the panel
	// reads as a full-screen editor while keeping MkModal's focus trap.
	.sheet {
		width: calc(100% + 32px);
		height: calc(100% + 32px);
		margin: -16px;
		border-radius: 0;
	}

	.header {
		padding-top: max(12px, env(safe-area-inset-top));
	}
}
</style>
