<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.actions">
	<ContextControl/>
	<template v-if="provider !== 'magpie'">
		<template v-if="!apiKey">
		<Tooltip :content="t('addApiKey')" placement="bottom">
			<button type="button" :class="styles.action" :aria-label="t('addApiKey')" @click="openSettings()">
				<IconWalletOutline16/>
				<span :class="styles.label">{{ t('addApiKey') }}</span>
			</button>
		</Tooltip>
	</template>
	<template v-else-if="!balance">
		<Tooltip :content="balanceStatusLabel" placement="bottom">
			<button
				type="button"
				:class="styles.action"
				:aria-label="balanceStatusLabel"
				@click="onBalanceClick"
			>
				<span v-if="status === 'loading'" :class="styles.spinner"><IconLoadingOutline16/></span>
				<IconWalletOutline16 v-else/>
				<span :class="styles.label">{{ t('balance') }}</span>
				<span :class="styles.value">--</span>
			</button>
		</Tooltip>
	</template>
	<template v-else>
		<Tooltip :content="balanceTooltip" placement="bottom">
			<button type="button" :class="styles.action" :aria-label="t('accountBalanceTitle')" @click="openSettings">
				<IconWalletOutline16/>
				<span :class="styles.label">{{ t('balance') }}</span>
				<span :class="styles.value">{{ formatBalance(balance) }}</span>
			</button>
		</Tooltip>
	</template>
	</template>
	<Tooltip
		:content="temporary ? t('exitTemporaryChat') : t('temporaryChatDescription')"
		placement="bottom"
	>
		<button
			type="button"
			:class="[styles.action, temporary && styles.temporaryActive]"
			:aria-pressed="temporary"
			:aria-label="t(temporary ? 'exitTemporaryChat' : 'temporaryChatNew')"
			@click="toggleTemporary"
		>
			<i class="ti ti-eye-off" aria-hidden="true"></i>
			<span :class="styles.label">{{ t('temporaryChat') }}</span>
		</button>
	</Tooltip>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { formatBalance, formatBalanceMeta, refreshBalance, useBalance } from '../../services/balance.js';
import { newChat, newTemporaryChat, useChatStore } from '../../services/chat/store.js';
import { getActiveApiKey, useSettings } from '../../services/settings.js';
import {
	IconLoadingOutline16,
	IconWalletOutline16,
} from '../base/icons.js';
import Tooltip from '../base/Tooltip.vue';
import { useAssistantSettings } from '../settings/useAssistantSettings.js';
import ContextControl from './ContextControl.vue';
import styles from './TopActions.module.css';

const t = useTranslate();
const { openSettings } = useAssistantSettings();
const temporary = useChatStore(
	(state) => state.activeId !== null && state.sessionCache[state.activeId]?.temporary === true,
);
const provider = useSettings((state) => state.aiProvider);
const apiKey = useSettings((state) => getActiveApiKey(state));
const status = useBalance((state) => state.status);
const balance = useBalance((state) => state.balance);
const error = useBalance((state) => state.error);

const toggleTemporary = () => {
	if (temporary.value) {
		newChat();
	} else {
		newTemporaryChat();
	}
};
const onBalanceClick = () => {
	if (error.value === 'unauthorized') {
		openSettings();
	} else {
		void refreshBalance(true);
	}
};
const balanceStatusLabel = computed(() =>
	t(error.value === 'unauthorized' ? 'balanceUnauthorized' : status.value === 'error' ? 'balanceError' : 'balanceLoading'),
);
const balanceTooltip = computed(() => {
	if (error.value === 'unauthorized') return t('balanceUnauthorized');
	return formatBalanceMeta(balance.value!, t);
});
</script>
