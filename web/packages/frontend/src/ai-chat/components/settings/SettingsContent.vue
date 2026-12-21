<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="miuno-ai-chat" :class="[styles.settings, theme]">
	<div role="tablist" :aria-label="t('settings')" :class="styles.navigation">
		<button
			v-for="(item, index) in sections"
			:id="tabId + item.value"
			:key="item.value"
			type="button"
			role="tab"
			:aria-controls="tabId"
			:tabindex="section === item.value ? 0 : -1"
			:aria-selected="section === item.value"
			:class="[styles.navItem, section === item.value && styles.navItemActive]"
			@keydown="navigate($event, index)"
			@click="section = item.value"
		>
			{{ t(item.label) }}
		</button>
	</div>
	<div :id="tabId" role="tabpanel" :aria-labelledby="tabId + section" :class="styles.content">
		<AccountPanel v-if="section === 'account'" :apiKeyEditor="apiKeyEditor"/>
		<template v-else-if="section === 'general'">
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('settingsShowMiu') }}</div>
				</div>
				<label
					:class="[styles.switch, showMiu && styles.switchOn]"
				>
					<input
						type="checkbox"
						role="switch"
						:checked="showMiu"
						:aria-label="t('settingsShowMiu')"
						:class="styles.switchInput"
						@change="setShowMiu(!showMiu)"
					>
					<span :class="styles.switchKnob"></span>
				</label>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('settingsThinkingDisplay') }}</div>
					<div :class="styles.description">{{ t('settingsThinkingDisplayDescription') }}</div>
				</div>
				<MkRadios
					v-model="thinkingDisplayModel"
					:options="thinkingDisplayOptions"
					:aria-label="t('settingsThinkingDisplay')"
				/>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('settingsContextWindow') }}</div>
					<div :class="styles.description">{{ t('settingsContextWindowDescription') }}</div>
				</div>
				<MkRadios
					v-model="contextWindowModel"
					:options="contextWindowOptions"
					:aria-label="t('settingsContextWindow')"
				/>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('settingsTtsVoice') }}</div>
				</div>
				<MkRadios
					v-model="ttsVoiceModel"
					:options="ttsVoiceOptions"
					:aria-label="t('settingsTtsVoice')"
				/>
			</div>
		</template>
		<template v-else-if="section === 'capabilities'">
			<div :class="[styles.cell, styles.row, styles.group]">
				<div :class="[styles.row, styles.groupHeader]">
					<div :class="styles.text">
						<div :class="styles.label">{{ t('capabilityMiunoExtra') }}</div>
						<div :class="styles.description">{{ t('capabilityMiunoExtraDescription') }}</div>
					</div>
					<label
						:class="[styles.switch, miunoCapabilities && styles.switchOn]"
					>
						<input
							type="checkbox"
							role="switch"
							:checked="miunoCapabilities"
							:aria-label="t('capabilityMiunoExtra')"
							:class="styles.switchInput"
							@change="setMiunoCapabilities(!miunoCapabilities)"
						>
						<span :class="styles.switchKnob"></span>
					</label>
				</div>
				<div :class="[styles.subList, !miunoCapabilities && styles.subListDisabled]">
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoRead') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoReadDescription') }}</div>
						</div>
						<label
							:class="[styles.switch, miunoRead && miunoCapabilities && styles.switchOn]"
						>
							<input
								type="checkbox"
								role="switch"
								:checked="miunoRead"
								:aria-label="t('capabilityMiunoRead')"
								:disabled="!miunoCapabilities"
								:class="styles.switchInput"
								@change="setMiunoRead(!miunoRead)"
							>
							<span :class="styles.switchKnob"></span>
						</label>
					</div>
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoNotifications') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoNotificationsDescription') }}</div>
						</div>
						<label
							:class="[styles.switch, miunoNotifications && miunoCapabilities && styles.switchOn]"
						>
							<input
								type="checkbox"
								role="switch"
								:checked="miunoNotifications"
								:aria-label="t('capabilityMiunoNotifications')"
								:disabled="!miunoCapabilities"
								:class="styles.switchInput"
								@change="setMiunoNotifications(!miunoNotifications)"
							>
							<span :class="styles.switchKnob"></span>
						</label>
					</div>
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoSettings') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoSettingsDescription') }}</div>
						</div>
						<label
							:class="[styles.switch, miunoSettings && miunoCapabilities && styles.switchOn]"
						>
							<input
								type="checkbox"
								role="switch"
								:checked="miunoSettings"
								:aria-label="t('capabilityMiunoSettings')"
								:disabled="!miunoCapabilities"
								:class="styles.switchInput"
								@change="setMiunoSettings(!miunoSettings)"
							>
							<span :class="styles.switchKnob"></span>
						</label>
					</div>

					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoEmojis') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoEmojisDescription') }}</div>
						</div>
						<label
							:class="[styles.switch, miunoEmojis && miunoCapabilities && styles.switchOn]"
						>
							<input
								type="checkbox"
								role="switch"
								:checked="miunoEmojis"
								:aria-label="t('capabilityMiunoEmojis')"
								:disabled="!miunoCapabilities"
								:class="styles.switchInput"
								@change="setMiunoEmojis(!miunoEmojis)"
							>
							<span :class="styles.switchKnob"></span>
						</label>
					</div>
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoPlugins') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoPluginsDescription') }}</div>
						</div>
						<label
							:class="[styles.switch, miunoPlugins && miunoCapabilities && styles.switchOn]"
						>
							<input
								type="checkbox"
								role="switch"
								:checked="miunoPlugins"
								:aria-label="t('capabilityMiunoPlugins')"
								:disabled="!miunoCapabilities"
								:class="styles.switchInput"
								@change="setMiunoPlugins(!miunoPlugins)"
							>
							<span :class="styles.switchKnob"></span>
						</label>
					</div>
				</div>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('capabilitySafetyCheck') }}</div>
					<div :class="styles.description">{{ t('capabilitySafetyCheckDescription') }}</div>
				</div>
				<label
					:class="[styles.switch, safetyCheck && styles.switchOn]"
				>
					<input
						type="checkbox"
						role="switch"
						:checked="safetyCheck"
						:aria-label="t('capabilitySafetyCheck')"
						:class="styles.switchInput"
						@change="setSafetyCheck(!safetyCheck)"
					>
					<span :class="styles.switchKnob"></span>
				</label>
			</div>
		</template>
		<template v-else>
			<div :class="[styles.cell, styles.row, progress && styles.importing]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('historyImport') }}</div>
					<div role="status" :class="[styles.description, status?.error && styles.error]">
						{{
							status
								? t(status.key, status.reason ? { message: t(status.reason) } : status.params)
								: t('historyImportDescription')
						}}
					</div>
				</div>
				<div>
					<Button
						variant="outlined"
						size="m"
						:class="[styles.cellButton, styles.uploadButton]"
						:aria-busy="historyImport.busy()"
						:aria-label="historyImport.busy() ? t('historyImport') : undefined"
						:disabled="historyBusy || exportBusy"
						@click="inputRef?.click()"
					>
						<IconLoadingOutline16 v-if="progress"/>
						<template v-else>{{ t('upload') }}</template>
					</Button>
					<input
						ref="inputRef"
						type="file"
						accept=".zip,application/zip,application/x-zip-compressed"
						hidden
						@change="onSelectImportFile"
					/>
					<div v-if="progress?.total !== undefined" :class="styles.importProgress">
						<progress
							:class="styles.importTrack"
							:aria-label="t('historyImport')"
							:max="progressMax"
							:value="progress.processed"
						></progress>
						<span>{{ progress.processed }} / {{ progress.total }}</span>
					</div>
				</div>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('exportAllLabel') }}</div>
					<div role="status" :class="[styles.description, exportStatus?.error && styles.error]">
						{{
							exportStatus
								? t(
									exportStatus.key,
									exportStatus.reason ? { message: t(exportStatus.reason) } : exportStatus.params
								)
								: t('historyExportDescription')
						}}
					</div>
				</div>
				<Button
					variant="outlined"
					size="m"
					:class="styles.cellButton"
					:disabled="historyBusy || exportBusy || empty"
					@click="onExport"
				>
					{{ t('exportAllDownload') }}
				</Button>
			</div>
			<SessionStoragePanel :disabled="historyBusy || exportBusy"/>
			<div :class="[styles.cell, styles.row, styles.dangerRow]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('deleteAllSessions') }}</div>
				</div>
				<Button
					variant="dangerOutlined"
					size="m"
					:class="styles.cellButton"
					:disabled="historyBusy || exportBusy || empty"
					@click="deleteOpened = true"
				>
					{{ t('delete') }}
				</Button>
			</div>
		</template>
	</div>
	<Toast/>
	<div ref="portalTarget"></div>
</div>
<Modal
	v-if="historyImport.file.value"
	:title="t('historyImportConfirmTitle')"
	:className="styles.importConfirm"
	@close="historyImport.cancel"
>
	<template #footer>
		<Button variant="outlined" size="m" autofocus @click="historyImport.cancel">
			{{ t('cancel') }}
		</Button>
		<Button variant="dangerOutlined" size="m" @click="historyImport.confirm">
			{{ t('historyImportConfirm') }}
		</Button>
	</template>
	<div :class="styles.importConfirmText">{{ t('historyImportConfirmDescription') }}</div>
</Modal>
<Modal
	v-if="deleteOpened"
	:title="t('deleteAllSessionsModalTitle')"
	:className="styles.deleteConfirm"
	@close="deleteCancel"
>
	<template #footer>
		<div :class="styles.deleteActions" :aria-busy="deleteBusy">
			<Button variant="outlined" autofocus :disabled="deleteBusy" @click="deleteCancel">
				{{ t('cancel') }}
			</Button>
			<Button variant="danger" :disabled="deleteBusy" @click="deleteConfirm">
				{{ t(deleteBusy ? 'historyDeleting' : 'deleteAllSessions') }}
			</Button>
		</div>
	</template>
	{{ t('deleteAllSessionsModalDescription') }}
</Modal>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from 'vue';
import '../../app/global.css';
import '../../app/theme.css';
import { useTheme } from '../../app/theme.js';
import { refreshBalance } from '../../services/balance.js';
import { providePortalTarget } from '../base/portal.js';
import Toast from '../base/Toast.vue';
import { IconLoadingOutline16 } from '../base/icons.js';
import {
	BackupError,
	clearHistory,
	exportHistory,
} from '../../services/chat/backup.js';
import { initChat, useChatStore } from '../../services/chat/store.js';
import {
	CONTEXT_WINDOW_OPTIONS,
	setContextWindow,
	setMiunoCapabilities,
	setMiunoEmojis,
	setMiunoPlugins,
	setMiunoNotifications,
	setMiunoRead,
	setMiunoSettings,
	setSafetyCheck,
	setShowMiu,
	setThinkingDisplay,
	setTtsVoice,
	useSettings,
} from '../../services/settings.js';
import { formatTokenCount } from '../../utils/format.js';
import { useTranslate } from '../../i18n/index.js';
import Button from '../base/Button.vue';
import Modal from '../base/Modal.vue';
import { showToast } from '../base/toastState.js';
import MkRadios from '@/components/MkRadios.vue';
import { useApiKeyEditor } from './useApiKeyEditor.js';
import AccountPanel from './AccountPanel.vue';
import SessionStoragePanel from './SessionStoragePanel.vue';
import { useHistoryImport } from './useHistoryImport.js';
import styles from './Settings.module.css';
import type { TranslationKey } from '../../i18n/index.js';
import type { Status } from './useHistoryImport.js';
import type { TtsVoice } from '../../services/api/speech.js';

type SettingsSection = 'account' | 'general' | 'capabilities' | 'data';

const portalTarget = ref<HTMLElement | null>(null);
providePortalTarget(portalTarget);
const theme = useTheme();
const historyImport = useHistoryImport();

const t = useTranslate();
const tabId = useId();
const section = ref<SettingsSection>('account');
watch(section, (value) => {
	if (value === 'data') void initChat();
});
const apiKeyEditor = useApiKeyEditor();
watch(apiKeyEditor.apiKey, () => { void refreshBalance(true); }, { immediate: true });
const replacingHistory = useChatStore((state) => state.importingHistory);
const exportBusy = ref(false);
const exportStatus = ref<Status>(null);
const empty = useChatStore((state) => state.sessions.length === 0);
const inputRef = ref<HTMLInputElement | null>(null);

const historyBusy = computed(
	() => historyImport.busy() || deleteBusy.value || replacingHistory.value,
);

const deleteOpened = ref(false);
const deleteBusy = ref(false);
let deleting = false;
const deleteCancel = () => {
	if (!deleting) {
		deleteOpened.value = false;
	}
};
const deleteConfirm = async () => {
	if (deleting) {
		return;
	}
	deleting = true;
	deleteBusy.value = true;
	try {
		await clearHistory();
		deleteOpened.value = false;
		showToast({ key: 'historyDeleted' });
	} catch {
		showToast({ key: 'historyDeleteFailed', type: 'error' });
	} finally {
		deleting = false;
		deleteBusy.value = false;
	}
};

const sections: { value: SettingsSection; label: TranslationKey }[] = [
	{ value: 'account', label: 'settingDialogAsideAccountOptionLabel' },
	{ value: 'general', label: 'settingDialogAsideGeneralOptionLabel' },
	{ value: 'capabilities', label: 'settingDialogAsideCapabilityOptionLabel' },
	{ value: 'data', label: 'settingDialogAsideDataOptionLabel' },
];

function navigate(event: KeyboardEvent, index: number) {
	const count = sections.length;
	switch (event.key) {
		case 'ArrowLeft': index = (index + count - 1) % count; break;
		case 'ArrowRight': index = (index + 1) % count; break;
		case 'Home': index = 0; break;
		case 'End': index = count - 1; break;
		default: return;
	}
	event.preventDefault();
	section.value = sections[index]!.value;
	window.document.getElementById(tabId + section.value)?.focus();
}

const showMiu = useSettings((state) => state.showMiu);
const thinkingDisplay = useSettings((state) => state.thinkingDisplay);
const thinkingDisplayModel = computed({
	get: () => thinkingDisplay.value,
	set: (value: string) => setThinkingDisplay(value === 'detailed' ? 'detailed' : 'brief'),
});
const thinkingDisplayOptions = computed(() => [
	{ value: 'brief', label: t('thinkingDisplayBrief') },
	{ value: 'detailed', label: t('thinkingDisplayDetailed') },
]);
const contextWindow = useSettings((state) => state.contextWindow);
const contextWindowModel = computed({
	get: () => String(contextWindow.value),
	set: (value: string) => setContextWindow(Number(value)),
});
const contextWindowOptions = computed(() =>
	CONTEXT_WINDOW_OPTIONS.map((value) => ({
		value: String(value),
		label: formatTokenCount(value),
	})),
);
const ttsVoice = useSettings((state) => state.ttsVoice);
const ttsVoiceModel = computed({
	get: () => ttsVoice.value,
	set: (value: TtsVoice) => setTtsVoice(value),
});
const miunoCapabilities = useSettings((state) => state.miunoCapabilities);
const miunoRead = useSettings((state) => state.miunoRead);
const miunoNotifications = useSettings((state) => state.miunoNotifications);
const miunoSettings = useSettings((state) => state.miunoSettings);
const miunoEmojis = useSettings((state) => state.miunoEmojis);
const miunoPlugins = useSettings((state) => state.miunoPlugins);
const safetyCheck = useSettings((state) => state.safetyCheck);

const ttsVoiceOptions = computed(() => [
	{ value: 'stella', label: t('settingsTtsVoiceStella') },
	{ value: 'tide', label: t('settingsTtsVoiceTide') },
]);

const onSelectImportFile = (event: Event) => {
	const input = event.target as HTMLInputElement;
	const file = input.files?.[0];
	input.value = '';
	if (file) {
		historyImport.select(file);
	}
};

const errorStatus = (key: TranslationKey, error: unknown): Status => ({
	key,
	...(error instanceof BackupError
		? { reason: error.key }
		: { params: { message: error instanceof Error ? error.message : String(error) } }),
	error: true,
});

const onExport = async () => {
	exportBusy.value = true;
	exportStatus.value = null;
	try {
		const { name, blob } = await exportHistory();
		const url = URL.createObjectURL(blob);
		const link = window.document.createElement('a');
		link.href = url;
		link.download = name;
		link.click();
		window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
	} catch (error) {
		exportStatus.value = errorStatus('historyExportFailed', error);
	} finally {
		exportBusy.value = false;
	}
};

const status = computed(() => historyImport.status.value);
const progress = computed(() => historyImport.progress.value);
const progressMax = computed(() => Math.max(progress.value?.total ?? 0, 1));
</script>
