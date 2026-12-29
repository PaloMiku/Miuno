<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps_m">
	<BalanceCard v-if="provider !== 'magpie'"/>
	<div class="_gaps_s">
		<MkFolder :defaultOpen="true">
			<template #icon><i class="ti ti-wallet"></i></template>
			<template #label>{{ t('settingDialogAsideAccountOptionLabel') }}</template>
			<AccountPanel/>
		</MkFolder>
		<MkFolder>
			<template #icon><i class="ti ti-search"></i></template>
			<template #label>{{ t('settingsWebSearch') }}</template>
			<div class="_gaps_m">
				<MkSwitch v-model="webSearchEnabledModel">
					<template #label>{{ t('settingsWebSearchEnable') }}</template>
					<template #caption>{{ t('settingsWebSearchEnableDescription') }}</template>
				</MkSwitch>
				<MkSelect v-model="webSearchProviderModel" :items="webSearchProviderOptions">
					<template #label>{{ t('settingsWebSearchProvider') }}</template>
					<template #caption>
						{{ provider === 'openrouter'
							? t('settingsWebSearchProviderDescriptionOpenRouter')
							: provider === 'magpie'
								? t('settingsWebSearchProviderDescriptionMagpie')
								: t('settingsWebSearchProviderDescription') }}
					</template>
				</MkSelect>
				<template v-if="webSearchProvider === 'searxng'">
					<MkInput
						v-model="webSearchEndpointModel"
						type="url"
						placeholder="https://"
						:spellcheck="false"
					>
						<template #label>{{ t('settingsWebSearchEndpoint') }}</template>
						<template #caption>{{ t('settingsWebSearchEndpointDescription') }}</template>
					</MkInput>
				</template>
				<MkInput
					v-else-if="webSearchProvider !== 'deepseek'"
					v-model="webSearchApiKeyModel"
					type="password"
					autocomplete="off"
					:spellcheck="false"
				>
					<template #label>{{ t('settingsWebSearchApiKey') }}</template>
				</MkInput>
			</div>
		</MkFolder>
		<MkFolder>
			<template #icon><i class="ti ti-adjustments"></i></template>
			<template #label>{{ t('settingDialogAsideGeneralOptionLabel') }}</template>
			<div class="_gaps_m">
				<MkSwitch v-model="showMiuModel">
					<template #label>{{ t('settingsShowMiu') }}</template>
				</MkSwitch>
				<MkRadios
					v-model="thinkingDisplayModel"
					:options="thinkingDisplayOptions"
					:aria-label="t('settingsThinkingDisplay')"
				>
					<template #label>{{ t('settingsThinkingDisplay') }}</template>
					<template #caption>{{ t('settingsThinkingDisplayDescription') }}</template>
				</MkRadios>
				<MkInput
					v-model="contextWindowModel"
					type="number"
					:min="1"
					step="1"
				>
					<template #label>{{ t('settingsContextWindow') }}</template>
					<template #suffix>K</template>
					<template #caption>{{ t('settingsContextWindowDescription') }}</template>
				</MkInput>
				<MkRadios
					v-model="ttsVoiceModel"
					:options="ttsVoiceOptions"
					:aria-label="t('settingsTtsVoice')"
				>
					<template #label>{{ t('settingsTtsVoice') }}</template>
				</MkRadios>
				<MkSwitch v-model="voiceInputEnabledModel" :disabled="provider !== 'deepseek'">
					<template #label>{{ t('settingsVoiceInput') }}</template>
					<template #caption>
						{{ provider === 'deepseek'
							? t('settingsVoiceInputDescription')
							: t('settingsVoiceInputDeepSeekOnly') }}
					</template>
				</MkSwitch>
				<MkSwitch v-model="safetyCheckModel">
					<template #label>{{ t('settingsSafetyCheck') }}</template>
					<template #caption>{{ t('settingsSafetyCheckDescription') }}</template>
				</MkSwitch>
			</div>
		</MkFolder>
		<MkFolder>
			<template #icon><i class="ti ti-flask"></i></template>
			<template #label>{{ t('settingDialogAsideLabOptionLabel') }}</template>
			<div class="_gaps_m">
				<MkSwitch v-model="editorAiEnabledModel">
					<template #label>{{ t('settingsEditorAi') }}</template>
					<template #caption>{{ t('settingsEditorAiDescription') }}</template>
				</MkSwitch>
				<div v-if="editorAiEnabled || pendingEditorAiEnable" class="_gaps_s">
					<div>{{ t('settingsEditorAiModel') }}</div>
					<ModelSelector
						ref="editorAiSelector"
						target="editor"
						variant="field"
						@close="pendingEditorAiEnable = false"
					/>
				</div>
				<MkSwitch v-model="noteAssistantEnabledModel">
					<template #label>{{ t('settingsNoteAssistant') }}</template>
					<template #caption>{{ t('settingsNoteAssistantDescription') }}</template>
				</MkSwitch>
				<div v-if="noteAssistantEnabled || pendingNoteAssistantEnable" class="_gaps_s">
					<div>{{ t('settingsNoteAssistantModel') }}</div>
					<ModelSelector
						ref="noteAssistantSelector"
						target="note"
						variant="field"
						@close="pendingNoteAssistantEnable = false"
					/>
				</div>
			</div>
		</MkFolder>
		<MkFolder @opened="ensureChatLoaded">
			<template #icon><i class="ti ti-database"></i></template>
			<template #label>{{ t('settingDialogAsideDataOptionLabel') }}</template>
			<div class="_gaps_m">
				<div :class="styles.row">
					<div :class="styles.rowText">
						<div :class="styles.rowTitle">{{ t('historyImport') }}</div>
						<div role="status" class="_caption" :class="status?.error && styles.error">
							{{
								status
									? t(status.key, status.reason ? { message: t(status.reason) } : status.params)
									: t('historyImportDescription')
							}}
						</div>
					</div>
					<div :class="styles.actions">
						<MkButton
							small
							:wait="historyImport.busy()"
							:disabled="historyBusy || exportBusy"
							@click="inputRef?.click()"
						>
							{{ t('upload') }}
						</MkButton>
						<input
							ref="inputRef"
							type="file"
							accept=".zip,application/zip,application/x-zip-compressed"
							hidden
							@change="onSelectImportFile"
						/>
						<div v-if="progress?.total !== undefined" class="_caption">
							{{ progress.processed }} / {{ progress.total }}
						</div>
					</div>
				</div>
				<div :class="styles.row">
					<div :class="styles.rowText">
						<div :class="styles.rowTitle">{{ t('exportAllLabel') }}</div>
						<div role="status" class="_caption" :class="exportStatus?.error && styles.error">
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
					<MkButton
						small
						:disabled="historyBusy || exportBusy || empty"
						@click="onExport"
					>
						{{ t('exportAllDownload') }}
					</MkButton>
				</div>
				<SessionStoragePanel :disabled="historyBusy || exportBusy"/>
				<div :class="[styles.row, styles.dangerRow]">
					<div :class="styles.rowText">
						<div :class="styles.rowTitle">{{ t('deleteAllSessions') }}</div>
					</div>
					<MkButton
						small
						danger
						:wait="deleteBusy"
						:disabled="historyBusy || exportBusy || empty"
						@click="onDeleteAll"
					>
						{{ t('delete') }}
					</MkButton>
				</div>
			</div>
		</MkFolder>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import * as os from '@/os.js';
import MkButton from '@/components/MkButton.vue';
import MkFolder from '@/components/MkFolder.vue';
import MkInput from '@/components/MkInput.vue';
import MkRadios from '@/components/MkRadios.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { refreshBalance } from '../../services/balance.js';
import {
	BackupError,
	clearHistory,
	exportHistory,
} from '../../services/chat/backup.js';
import { initChat, useChatStore } from '../../services/chat/store.js';
import {
	getActiveApiKey,
	getActiveEditorAiModel,
	getActiveNoteAssistantModel,
	setContextWindow,
	setEditorAiEnabled,
	setNoteAssistantEnabled,
	setSafetyCheck,
	setShowMiu,
	setThinkingDisplay,
	setTtsVoice,
	setVoiceInputEnabled,
	setWebSearchApiKey,
	setWebSearchEnabled,
	setWebSearchEndpoint,
	isWebSearchProvider,
	setWebSearchProvider,
	useSettings,
} from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';
import AccountPanel from './AccountPanel.vue';
import ModelSelector from '../chatInput/ModelSelector.vue';
import BalanceCard from './BalanceCard.vue';
import SessionStoragePanel from './SessionStoragePanel.vue';
import { useHistoryImport } from './useHistoryImport.js';
import styles from './Settings.module.css';
import type { TranslationKey } from '../../i18n/index.js';
import type { Status } from './useHistoryImport.js';
import type { TtsVoice } from '../../services/providers/types.js';

const t = useTranslate();
const historyImport = useHistoryImport();
const ensureChatLoaded = () => {
	void initChat();
};

const provider = useSettings((state) => state.aiProvider);
const apiKey = useSettings((state) => getActiveApiKey(state));
watch([apiKey, provider], () => { if (provider.value !== 'magpie') void refreshBalance(true); }, { immediate: true });

const showMiu = useSettings((state) => state.showMiu);
const showMiuModel = computed({
	get: () => showMiu.value,
	set: (value: boolean) => setShowMiu(value),
});
const webSearchEnabled = useSettings((state) => state.webSearchEnabled);
const webSearchEnabledModel = computed({
	get: () => webSearchEnabled.value,
	set: (value: boolean) => setWebSearchEnabled(value),
});
const webSearchProvider = useSettings((state) => state.webSearchProvider);
const webSearchProviderModel = computed({
	get: () => webSearchProvider.value,
	set: (value: string) => {
		if (isWebSearchProvider(value)) {
			setWebSearchProvider(value);
		}
	},
});
const webSearchProviderOptions = computed(() => [
	...(provider.value !== 'magpie' ? [{
		value: 'deepseek',
		label: provider.value === 'openrouter'
			? t('settingsWebSearchProviderOpenRouter')
			: t('settingsWebSearchProviderDeepSeek'),
	}] : []),
	{ value: 'tavily', label: t('settingsWebSearchProviderTavily') },
	{ value: 'brave', label: t('settingsWebSearchProviderBrave') },
	{ value: 'exa', label: t('settingsWebSearchProviderExa') },
	{ value: 'bocha', label: t('settingsWebSearchProviderBocha') },
	{ value: 'searxng', label: t('settingsWebSearchProviderSearxng') },
]);
watch(provider, (next) => {
	if (next === 'magpie' && webSearchProvider.value === 'deepseek') {
		setWebSearchProvider('tavily');
	}
});
const webSearchEndpoint = useSettings((state) => state.webSearchEndpoint);
const webSearchEndpointModel = computed({
	get: () => webSearchEndpoint.value,
	set: (value: string) => setWebSearchEndpoint(value),
});
const webSearchApiKey = useSettings((state) => state.webSearchApiKey);
const webSearchApiKeyModel = computed({
	get: () => webSearchApiKey.value ?? '',
	set: (value: string) => setWebSearchApiKey(value === '' ? null : value),
});
const editorAiEnabled = useSettings((state) => state.editorAiEnabled);
const activeEditorAiModel = useSettings((state) => getActiveEditorAiModel(state));
const editorAiSelector = useTemplateRef<InstanceType<typeof ModelSelector>>('editorAiSelector');
const pendingEditorAiEnable = ref(false);
const editorAiEnabledModel = computed({
	get: () => editorAiEnabled.value,
	set: (value: boolean) => {
		if (!value) {
			pendingEditorAiEnable.value = false;
			setEditorAiEnabled(false);
			return;
		}
		if (activeEditorAiModel.value != null) {
			setEditorAiEnabled(true);
			return;
		}
		pendingEditorAiEnable.value = true;
		void nextTick(() => editorAiSelector.value?.open());
	},
});
watch(activeEditorAiModel, (model) => {
	if (model != null && pendingEditorAiEnable.value) {
		pendingEditorAiEnable.value = false;
		setEditorAiEnabled(true);
	}
});
const noteAssistantEnabled = useSettings((state) => state.noteAssistantEnabled);
const activeNoteAssistantModel = useSettings((state) => getActiveNoteAssistantModel(state));
const noteAssistantSelector = useTemplateRef<InstanceType<typeof ModelSelector>>('noteAssistantSelector');
const pendingNoteAssistantEnable = ref(false);
const noteAssistantEnabledModel = computed({
	get: () => noteAssistantEnabled.value,
	set: (value: boolean) => {
		if (!value) {
			pendingNoteAssistantEnable.value = false;
			setNoteAssistantEnabled(false);
			return;
		}
		if (activeNoteAssistantModel.value != null) {
			setNoteAssistantEnabled(true);
			return;
		}
		pendingNoteAssistantEnable.value = true;
		void nextTick(() => noteAssistantSelector.value?.open());
	},
});
watch(activeNoteAssistantModel, (model) => {
	if (model != null && pendingNoteAssistantEnable.value) {
		pendingNoteAssistantEnable.value = false;
		setNoteAssistantEnabled(true);
	}
});
const safetyCheck = useSettings((state) => state.safetyCheck);
const safetyCheckModel = computed({
	get: () => safetyCheck.value,
	set: (value: boolean) => setSafetyCheck(value),
});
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
	get: () => Math.round(contextWindow.value / 1000),
	set: (value: number) => {
		if (Number.isFinite(value) && value > 0) {
			setContextWindow(Math.round(value * 1000));
		}
	},
});
const ttsVoice = useSettings((state) => state.ttsVoice);
const ttsVoiceModel = computed({
	get: () => ttsVoice.value,
	set: (value: TtsVoice) => setTtsVoice(value),
});
const ttsVoiceOptions = computed(() => [
	{ value: 'stella', label: t('settingsTtsVoiceStella') },
	{ value: 'tide', label: t('settingsTtsVoiceTide') },
]);
const voiceInputEnabled = useSettings((state) => state.voiceInputEnabled);
const voiceInputEnabledModel = computed({
	get: () => voiceInputEnabled.value,
	set: (value: boolean) => setVoiceInputEnabled(value),
});

const replacingHistory = useChatStore((state) => state.importingHistory);
const exportBusy = ref(false);
const exportStatus = ref<Status>(null);
const empty = useChatStore((state) => state.sessions.length === 0);
const inputRef = ref<HTMLInputElement | null>(null);
const deleteBusy = ref(false);

const historyBusy = computed(
	() => historyImport.busy() || deleteBusy.value || replacingHistory.value,
);

const onSelectImportFile = async (event: Event) => {
	const input = event.target as HTMLInputElement;
	const file = input.files?.[0];
	input.value = '';
	if (!file) return;
	historyImport.select(file);
	const { canceled } = await os.confirm({
		type: 'warning',
		title: t('historyImportConfirmTitle'),
		text: t('historyImportConfirmDescription'),
		okText: t('historyImportConfirm'),
		cancelText: t('cancel'),
	});
	if (canceled) {
		historyImport.cancel();
		return;
	}
	await historyImport.confirm();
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

const onDeleteAll = async () => {
	const { canceled } = await os.confirm({
		type: 'warning',
		title: t('deleteAllSessionsModalTitle'),
		text: t('deleteAllSessionsModalDescription'),
		okText: t('deleteAllSessions'),
		cancelText: t('cancel'),
	});
	if (canceled) return;
	deleteBusy.value = true;
	try {
		await clearHistory();
		os.toast(t('historyDeleted'));
	} catch {
		os.toast(t('historyDeleteFailed'));
	} finally {
		deleteBusy.value = false;
	}
};

const status = computed(() => historyImport.status.value);
const progress = computed(() => historyImport.progress.value);
</script>
