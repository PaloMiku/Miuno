<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.message">
	<ReplyArea
		v-if="!refused"
		:message="message"
		:view="view"
		:streaming="streaming"
		:hasResponse="Boolean(responseText)"
		:onToAssistant="onToAssistant"
	/>
	<Markdown
		v-if="answer"
		className="ds-assistant-message-main-content"
		:content="answer.markdown"
		:loading="streaming"
		:cacheKey="message.id"
		:disableLink="false"
		:sources="view.sources"
		:onToAssistant="onToAssistant"
	/>
	<MiunoToolResults
		v-if="!refused && view.miunoResults.length > 0"
		:cards="view.miunoResults"
	/>
	<div v-if="waiting" :class="styles.waiting">
		<span v-for="index in 3" :key="index" :class="styles.waitingDot"></span>
	</div>
	<Markdown
		v-if="notice?.presentation === 'response'"
		className="ds-assistant-message-main-content"
		:content="notice.text"
		:loading="false"
		:cacheKey="`${message.id}-template`"
		:disableLink="false"
	/>
	<div v-else-if="notice" :class="styles.notice">
		<IconWarningOutline16/>
		<span>
			{{ notice.text }}
			<template v-if="notice.action === 'apiKey'">
				{{ ' ' }}
				<button type="button" :class="styles.noticeAction" @click="openSettings()">
					{{ t('changeApiKey') }}
				</button>
			</template>
			<template v-if="notice.action === 'topUp'">
				{{ ' ' }}
				<a :class="styles.noticeAction" :href="topUpLink" target="_blank" rel="noreferrer">
					{{ t('topUp') }}
				</a>
			</template>
		</span>
	</div>
	<div
		v-if="!streaming && !refused && view.searchResults.length > 0"
		:class="[styles.summary, panelEntry === summaryEntry && styles.summaryActive]"
		@click="toggleSearchPanel(summaryEntry, view.searchResults)"
	>
		<SiteThumbnails :sources="view.searchResults"/>
		<span>
			{{
				t(view.searchResults.length === 1 ? 'messageSearchSummary' : 'messageSearchSummaries', {
					count: view.searchResults.length,
				})
			}}
		</span>
	</div>
	<div v-if="!streaming" :class="styles.bottom">
		<BranchSwitcher :versions="versions" :disabled="busy" :onSelect="onSelectVersion"/>
		<div :class="[styles.actions, isLast && styles.alwaysShow]">
			<CopyButton v-if="copyContent" :text="copyContent"/>
			<IconButton
				v-if="shareMarkdown"
				:icon="IconShareOutline16"
				:tooltip="t('shareAsImage')"
				tooltipPlacement="bottom"
				:disabled="busy"
				@click="shareOpened = true"
			/>
			<ReadAloudButton v-if="responseText && !refused" :messageId="message.id" :text="responseText"/>
			<IconButton
				:icon="IconRefreshOutline16"
				:tooltip="t('regenerate')"
				tooltipPlacement="bottom"
				:disabled="busy || refused"
				@click="regenerate"
			/>
		</div>
		<Button
			v-if="isLast && canContinueReply(message)"
			variant="outlined"
			size="s"
			:class="styles.continueButton"
			:disabled="busy"
			@click="continueGeneration"
		>
			{{ t('continueGenerating') }}
		</Button>
	</div>
	<ShareDialog
		v-if="shareOpened"
		:markdown="shareMarkdown"
		:question="question"
		:sources="view.sources"
		@close="shareOpened = false"
	/>
</div>
</template>

<script lang="ts" setup>
import { computed, ref, toRef } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconRefreshOutline16, IconShareOutline16, IconWarningOutline16 } from '../base/icons.js';
import { describeReply } from '../../services/chat/describe.js';
import { getTopUpUrl } from '../../services/providers/urls.js';
import { useSettings } from '../../services/settings.js';
import { canContinueReply } from '../../services/chat/reply.js';
import { continueReply, regenerateReply, sendFollowUp } from '../../services/chat/store.js';
import { showToast } from '../base/toastState.js';
import { stopReadAloud } from '../../services/speech/readAloud.js';
import { useAssistantSettings } from '../settings/useAssistantSettings.js';
import IconButton from '../base/IconButton.vue';
import Button from '../base/Button.vue';
import Markdown from '../markdown/Markdown.vue';
import SiteThumbnails from '../search/SiteThumbnails.vue';
import { toggleSearchPanel, useSearchPanel } from '../search/searchPanelState.js';
import ShareDialog from '../share/ShareDialog.vue';
import ReadAloudButton from './ReadAloudButton.vue';
import CopyButton from './CopyButton.vue';
import ReplyArea from './ReplyArea.vue';
import MiunoToolResults from './MiunoToolResults.vue';
import { useReplyView } from './useReplyView.js';
import BranchSwitcher from './BranchSwitcher.vue';
import styles from './AssistantMessage.module.css';
import type { SelectMessageVersion } from './types.js';
import type { MessageVersions } from '../../services/chat/branches.js';
import type { AssistantMessage as AssistantMessageType } from '../../services/chat/types.js';

const props = defineProps<{
	sessionId: string
	message: AssistantMessageType
	question?: string
	isLast: boolean
	streaming: boolean
	busy: boolean
	versions: MessageVersions
	onSelectVersion: SelectMessageVersion
}>();

const t = useTranslate();
const aiProvider = useSettings((state) => state.aiProvider);
const aiSource = useSettings((state) => state.aiSource);
const topUpLink = computed(() => getTopUpUrl(aiProvider.value, aiSource.value));
const { openSettings } = useAssistantSettings();
const onToAssistant = (text: string) => {
	if (!sendFollowUp(props.sessionId, text)) {
		showToast({ key: 'intelligentUiFollowUpFailed', type: 'error' });
	}
};
const messageRef = toRef(props, 'message');
const streamingRef = toRef(props, 'streaming');
const view = useReplyView(messageRef, streamingRef);
const panelEntry = useSearchPanel((state) => state.entry);
const notice = computed(() => (props.streaming ? null : describeReply(props.message)));
// 安全拒绝：已下发的思考与正文按协议丢弃，只显示模板答复。
const refused = computed(() => props.message.stopReason === 'refusal');
const answer = computed(() => (refused.value ? null : view.value.answer));
const responseText = computed(() =>
	[answer.value?.text, notice.value?.presentation === 'response' ? notice.value.text : null]
		.filter(Boolean)
		.join('\n\n'),
);
const copyContent = computed(() => responseText.value || notice.value?.text);
const shareOpened = ref(false);
const shareMarkdown = computed(
	() => answer.value?.markdown ? answer.value.markdown : notice.value?.presentation === 'response' ? notice.value.text : '',
);
const waiting = computed(
	() =>
		props.streaming &&
    view.value.steps.length === 0 &&
    !view.value.answer &&
    !props.message.thinking,
);
const summaryEntry = computed(() => `${props.message.id}-summary`);

const regenerate = () => {
	stopReadAloud();
	regenerateReply(props.sessionId, props.message.id);
};
const continueGeneration = () => {
	stopReadAloud();
	continueReply(props.sessionId, props.message.id);
};
</script>
