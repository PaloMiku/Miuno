<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.view">
	<div v-if="session.temporary" :class="styles.temporaryBar">
		<i class="ti ti-eye-off" aria-hidden="true"></i>
		<span>{{ t('temporaryChatNotice') }}</span>
		<button type="button" :class="styles.temporaryExit" @click="newChat">{{ t('exitTemporaryChat') }}</button>
	</div>
	<div v-if="session.temporary && session.messages.length === 0" :class="styles.temporaryIntro">
		<div :class="styles.temporaryIntroIcon">
			<i class="ti ti-eye-off" aria-hidden="true"></i>
		</div>
		<div :class="styles.temporaryIntroTitle">{{ t('temporaryChat') }}</div>
		<div :class="styles.temporaryIntroText">{{ t('temporaryChatDescription') }}</div>
	</div>
	<MessageList :session="session" :streaming="streaming">
		<template #footer="{ phase }">
			<div :class="styles.inputContainer">
				<ChatInput :sessionId="session.id" :phase="phase"/>
			</div>
		</template>
	</MessageList>
</div>
</template>

<script lang="ts" setup>
import { useTranslate } from '../../i18n/index.js';
import { newChat } from '../../services/chat/store.js';
import ChatInput from '../chatInput/ChatInput.vue';
import MessageList from '../messages/MessageList.vue';
import styles from './SessionView.module.css';
import type { Session } from '../../services/chat/types.js';

defineProps<{
	session: Session
	streaming: boolean
}>();

const t = useTranslate();
</script>
