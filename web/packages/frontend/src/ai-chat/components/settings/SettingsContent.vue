<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="miuno-ai-chat" :class="[styles.settings, theme]">
	<div role="tablist" :class="styles.navigation">
		<button
			v-for="item in sections"
			:key="item.value"
			type="button"
			role="tab"
			:aria-selected="section === item.value"
			:class="[styles.navItem, section === item.value && styles.navItemActive]"
			@click="section = item.value"
		>
			<component :is="item.icon"/>
			{{ t(item.label) }}
		</button>
	</div>
	<div role="tabpanel" :class="styles.content">
		<AccountPanel v-if="section === 'account'" :apiKeyEditor="apiKeyEditor"/>
		<template v-else-if="section === 'general'">
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('settingsShowMiu') }}</div>
				</div>
				<button
					type="button"
					role="switch"
					:aria-checked="showMiu"
					:aria-label="t('settingsShowMiu')"
					:class="[styles.switch, showMiu && styles.switchOn]"
					@click="setShowMiu(!showMiu)"
				>
					<span :class="styles.switchKnob"></span>
				</button>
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
					<button
						type="button"
						role="switch"
						:aria-checked="miunoCapabilities"
						:aria-label="t('capabilityMiunoExtra')"
						:class="[styles.switch, miunoCapabilities && styles.switchOn]"
						@click="setMiunoCapabilities(!miunoCapabilities)"
					>
						<span :class="styles.switchKnob"></span>
					</button>
				</div>
				<div :class="[styles.subList, !miunoCapabilities && styles.subListDisabled]">
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoRead') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoReadDescription') }}</div>
						</div>
						<button
							type="button"
							role="switch"
							:aria-checked="miunoRead"
							:aria-label="t('capabilityMiunoRead')"
							:disabled="!miunoCapabilities"
							:class="[styles.switch, miunoRead && miunoCapabilities && styles.switchOn]"
							@click="setMiunoRead(!miunoRead)"
						>
							<span :class="styles.switchKnob"></span>
						</button>
					</div>
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoNotifications') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoNotificationsDescription') }}</div>
						</div>
						<button
							type="button"
							role="switch"
							:aria-checked="miunoNotifications"
							:aria-label="t('capabilityMiunoNotifications')"
							:disabled="!miunoCapabilities"
							:class="[styles.switch, miunoNotifications && miunoCapabilities && styles.switchOn]"
							@click="setMiunoNotifications(!miunoNotifications)"
						>
							<span :class="styles.switchKnob"></span>
						</button>
					</div>
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoSettings') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoSettingsDescription') }}</div>
						</div>
						<button
							type="button"
							role="switch"
							:aria-checked="miunoSettings"
							:aria-label="t('capabilityMiunoSettings')"
							:disabled="!miunoCapabilities"
							:class="[styles.switch, miunoSettings && miunoCapabilities && styles.switchOn]"
							@click="setMiunoSettings(!miunoSettings)"
						>
							<span :class="styles.switchKnob"></span>
						</button>
					</div>

					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoEmojis') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoEmojisDescription') }}</div>
						</div>
						<button
							type="button"
							role="switch"
							:aria-checked="miunoEmojis"
							:aria-label="t('capabilityMiunoEmojis')"
							:disabled="!miunoCapabilities"
							:class="[styles.switch, miunoEmojis && miunoCapabilities && styles.switchOn]"
							@click="setMiunoEmojis(!miunoEmojis)"
						>
							<span :class="styles.switchKnob"></span>
						</button>
					</div>
					<div :class="[styles.subRow]">
						<div :class="styles.text">
							<div :class="styles.subLabel">{{ t('capabilityMiunoPlugins') }}</div>
							<div :class="styles.description">{{ t('capabilityMiunoPluginsDescription') }}</div>
						</div>
						<button
							type="button"
							role="switch"
							:aria-checked="miunoPlugins"
							:aria-label="t('capabilityMiunoPlugins')"
							:disabled="!miunoCapabilities"
							:class="[styles.switch, miunoPlugins && miunoCapabilities && styles.switchOn]"
							@click="setMiunoPlugins(!miunoPlugins)"
						>
							<span :class="styles.switchKnob"></span>
						</button>
					</div>
				</div>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('capabilitySafetyCheck') }}</div>
					<div :class="styles.description">{{ t('capabilitySafetyCheckDescription') }}</div>
				</div>
				<button
					type="button"
					role="switch"
					:aria-checked="safetyCheck"
					:aria-label="t('capabilitySafetyCheck')"
					:class="[styles.switch, safetyCheck && styles.switchOn]"
					@click="setSafetyCheck(!safetyCheck)"
				>
					<span :class="styles.switchKnob"></span>
				</button>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('capabilityIntelligentUi') }}</div>
					<div :class="styles.description">{{ t('capabilityIntelligentUiDescription') }}</div>
				</div>
				<button
					type="button"
					role="switch"
					:aria-checked="intelligentUi"
					:aria-label="t('capabilityIntelligentUi')"
					:class="[styles.switch, intelligentUi && styles.switchOn]"
					@click="setIntelligentUi(!intelligentUi)"
				>
					<span :class="styles.switchKnob"></span>
				</button>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('capabilityEmbeddedHtml') }}</div>
					<div :class="styles.description">{{ t('capabilityEmbeddedHtmlDescription') }}</div>
				</div>
				<button
					type="button"
					role="switch"
					:aria-checked="embeddedHtml"
					:aria-label="t('capabilityEmbeddedHtml')"
					:class="[styles.switch, embeddedHtml && styles.switchOn]"
					@click="setEmbeddedHtml(!embeddedHtml)"
				>
					<span :class="styles.switchKnob"></span>
				</button>
			</div>
		</template>
		<template v-else>
			<div :class="[styles.cell, styles.row, progress && styles.importing]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('historyImport') }}</div>
					<div :class="[styles.description, status?.error && styles.error]">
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
						:disabled="historyBusy"
						@click="inputRef?.click()"
					>
						<IconLoadingOutline16 v-if="progress"/>
						<template v-else>
							<IconUploadOutline14/>
							{{ t('upload') }}
						</template>
					</Button>
					<input
						ref="inputRef"
						type="file"
						accept=".zip,application/zip,application/x-zip-compressed"
						hidden
						@change="onSelectImportFile"
					/>
					<div v-if="progress?.total !== undefined" :class="styles.importProgress">
						<div
							:class="styles.importTrack"
							role="progressbar"
							:aria-label="t('historyImport')"
							aria-valuemin="0"
							:aria-valuemax="progress.total"
							:aria-valuenow="progress.processed"
						>
							<span
								:style="{
									width: `${progress.total ? (progress.processed / progress.total) * 100 : 0}%`,
								}"
							></span>
						</div>
						<span>{{ progress.processed }} / {{ progress.total }}</span>
					</div>
				</div>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('exportAllLabel') }}</div>
					<div :class="[styles.description, exportStatus?.error && styles.error]">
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
					<IconDownloadOutline16/>
					{{ t('exportAllDownload') }}
				</Button>
			</div>
			<div :class="[styles.cell, styles.row]">
				<div :class="styles.text">
					<div :class="styles.label">{{ t('deleteAllSessions') }}</div>
				</div>
				<Button
					variant="dangerOutlined"
					size="m"
					:class="styles.cellButton"
					:disabled="historyBusy"
					@click="deleteOpened = true"
				>
					{{ t('delete') }}
				</Button>
			</div>
			<SessionStoragePanel :disabled="historyBusy || exportBusy"/>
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
import { computed, ref, watch } from 'vue';
import '../../app/global.css';
import '../../app/theme.css';
import { useTheme } from '../../app/theme.js';
import { refreshBalance } from '../../services/balance.js';
import { providePortalTarget } from '../base/portal.js';
import Toast from '../base/Toast.vue';
import {
	IconBrowseOutline16,
	IconDataOutline16,
	IconDownloadOutline16,
	IconLoadingOutline16,
	IconSettingsOutline16,
	IconUploadOutline14,
	IconUserOutline16,
} from '../base/icons.js';
import {
	BackupError,
	clearHistory,
	exportHistory,
} from '../../services/chat/backup.js';
import { initChat, useChatStore } from '../../services/chat/store.js';
import {
	CONTEXT_WINDOW_OPTIONS,
	setContextWindow,
	setEmbeddedHtml,
	setIntelligentUi,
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
import type { Component } from 'vue';
import type { TtsVoice } from '../../services/api/speech.js';

type SettingsSection = 'account' | 'general' | 'capabilities' | 'data';

const portalTarget = ref<HTMLElement | null>(null);
providePortalTarget(portalTarget);
const theme = useTheme();
const historyImport = useHistoryImport();

const t = useTranslate();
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

const sections: { value: SettingsSection; label: TranslationKey; icon: Component }[] = [
	{ value: 'account', label: 'settingDialogAsideAccountOptionLabel', icon: IconUserOutline16 },
	{ value: 'general', label: 'settingDialogAsideGeneralOptionLabel', icon: IconSettingsOutline16 },
	{ value: 'capabilities', label: 'settingDialogAsideCapabilityOptionLabel', icon: IconBrowseOutline16 },
	{ value: 'data', label: 'settingDialogAsideDataOptionLabel', icon: IconDataOutline16 },
];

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
const intelligentUi = useSettings((state) => state.intelligentUi);
const embeddedHtml = useSettings((state) => state.embeddedHtml);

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
</script>
