<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span ref="anchorRef" :class="styles.anchor">
	<Tooltip :content="open ? null : contextTooltip" placement="bottom">
		<button
			type="button"
			:class="[styles.trigger, open && styles.triggerOpen]"
			:aria-expanded="open"
			:aria-label="t('contextWindow')"
			@click="open = !open"
		>
			<i class="ti ti-gauge" aria-hidden="true"></i>
			<span :class="styles.label">{{ t('contextWindow') }}</span>
			<span :class="styles.value">{{ formatTokenCount(usage.used) }} / {{ formatTokenCount(usage.total) }}</span>
		</button>
	</Tooltip>
</span>
<Teleport v-if="open && portal" :to="portal">
	<div
		ref="floatingRef"
		:class="styles.panel"
		:style="position ?? undefined"
		role="dialog"
		:aria-label="t('contextWindow')"
	>
		<div :class="styles.panelHeader">
			<span>{{ t('contextWindow') }}</span>
			<button type="button" :class="styles.close" :aria-label="t('close')" @click="open = false">
				<IconChevronDownOutline14/>
			</button>
		</div>
		<div :class="styles.usedRow">
			<span :class="styles.percent">{{ t('contextWindowUsedPercent', { percent: usage.percent }) }}</span>
			<span :class="styles.count">{{ formatTokenCount(usage.used) }} / {{ formatTokenCount(usage.total) }}</span>
		</div>
		<div :class="styles.bar" aria-hidden="true">
			<span
				v-for="item in visibleCategories"
				:key="item.id"
				:class="[styles.segment, styles[item.id]]"
				:style="{ width: `${barWidth(item.tokens)}%` }"
			></span>
		</div>
		<div :class="styles.list">
			<div v-for="item in usage.categories" :key="item.id" :class="styles.item">
				<span :class="[styles.dot, styles[item.id]]"></span>
				<span :class="styles.itemLabel">{{ t(CATEGORY_KEYS[item.id]) }}</span>
				<span :class="styles.itemTokens">~{{ formatTokenCount(item.tokens) }}</span>
				<span :class="styles.itemPercent">{{ formatPercent(item.tokens) }}</span>
			</div>
		</div>
		<div :class="styles.actions">
			<Button size="s" :disabled="!canCompress" @click="onCompress">
				{{ t(compressing ? 'contextCompressing' : 'contextCompress') }}
			</Button>
			<Button variant="outlined" size="s" @click="openDetails">
				{{ t('contextViewDetails') }}
			</Button>
		</div>
	</div>
</Teleport>
<Modal
	v-if="promptOpened"
	:title="t('contextPromptTitle', { percent: 50 })"
	@close="promptOpened = false"
>
	<template #footer>
		<Button variant="outlined" size="m" autofocus @click="promptOpened = false">
			{{ t('contextPromptLater') }}
		</Button>
		<Button size="m" :disabled="compressing" @click="promptCompress">
			{{ t(compressing ? 'contextCompressing' : 'contextCompress') }}
		</Button>
	</template>
	<div :class="styles.modalText">
		{{
			t('contextPromptDescription', {
				used: formatTokenCount(usage.used),
				total: formatTokenCount(usage.total),
				percent: usage.percent,
			})
		}}
	</div>
</Modal>
<Modal
	v-if="detailsOpened"
	:title="t('contextDetailsTitle')"
	@close="detailsOpened = false"
>
	<template #footer>
		<Button variant="outlined" size="m" autofocus @click="detailsOpened = false">
			{{ t('close') }}
		</Button>
	</template>
	<div :class="styles.detailsSummary">
		{{ t('contextWindowUsage', {
			used: formatTokenCount(usage.used),
			total: formatTokenCount(usage.total),
			percent: usage.percent,
		}) }}
	</div>
	<div v-if="usage.hasActualUsage" :class="styles.detailsBreakdown">
		{{ t('contextWindowBreakdown', {
			input: formatTokenCount(usage.input),
			cacheWrite: formatTokenCount(usage.cacheWrite),
			cacheRead: formatTokenCount(usage.cacheRead),
			output: formatTokenCount(usage.output),
		}) }}
	</div>
	<div :class="styles.detailsList">
		<div v-for="item in usage.categories" :key="item.id" :class="styles.item">
			<span :class="[styles.dot, styles[item.id]]"></span>
			<span :class="styles.itemLabel">{{ t(CATEGORY_KEYS[item.id]) }}</span>
			<span :class="styles.itemTokens">~{{ formatTokenCount(item.tokens) }}</span>
			<span :class="styles.itemPercent">{{ formatPercent(item.tokens) }}</span>
		</div>
	</div>
	<div :class="styles.detailsNote">{{ t('contextEstimateNote') }}</div>
</Modal>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import Button from '../base/Button.vue';
import Modal from '../base/Modal.vue';
import Tooltip from '../base/Tooltip.vue';
import { useAnchoredPosition, useDismiss } from '../base/anchored.js';
import { IconChevronDownOutline14 } from '../base/icons.js';
import { usePortalTarget } from '../base/portal.js';
import { useTranslate } from '../../i18n/index.js';
import {
	computeContextUsage,
	markCompressionPrompted,
	shouldPromptCompression,
} from '../../services/chat/context.js';
import { compressContext, useChatStore } from '../../services/chat/store.js';
import { useSettings } from '../../services/settings.js';
import { formatTokenCount } from '../../utils/format.js';
import styles from './ContextControl.module.css';
import type { TranslationKey } from '../../i18n/index.js';
import type { ContextCategoryId } from '../../services/chat/context.js';

const CATEGORY_KEYS: Record<ContextCategoryId, TranslationKey> = {
	system: 'contextCategorySystem',
	tools: 'contextCategoryTools',
	user: 'contextCategoryUser',
	reminder: 'contextCategoryReminder',
	assistant: 'contextCategoryAssistant',
	tool: 'contextCategoryTool',
};

const t = useTranslate();
const portal = usePortalTarget();
const open = ref(false);
const detailsOpened = ref(false);
const promptOpened = ref(false);
const { anchorRef, floatingRef, position } = useAnchoredPosition<HTMLSpanElement, HTMLDivElement>(
	open,
	{ side: 'bottom', align: 'end', offset: 6 },
);
useDismiss(open, [anchorRef, floatingRef], () => {
	open.value = false;
});

const session = useChatStore((state) =>
	state.activeId !== null && Object.hasOwn(state.sessionCache, state.activeId)
		? state.sessionCache[state.activeId]
		: undefined,
);
const streaming = useChatStore(
	(state) => state.activeId !== null && Object.hasOwn(state.streaming, state.activeId),
);
const compressing = useChatStore(
	(state) => state.activeId !== null && state.compressing[state.activeId] === true,
);
const settingsKey = useSettings((state) =>
	[
		state.contextWindow,
		state.search,
		state.miunoCapabilities,
		state.miunoRead,
		state.miunoNotifications,
		state.miunoSettings,
		state.miunoEmojis,
		state.miunoPlugins,
		state.intelligentUi,
		state.embeddedHtml,
	].join('|'),
);
const usage = computed(() => {
	void settingsKey.value;
	return computeContextUsage(session.value);
});
const contextTooltip = computed(() => {
	const value = usage.value;
	if (!value.hasActualUsage) {
		return `${t('contextWindow')} · ${t('contextWindowEmpty')}`;
	}
	const usageText = t('contextWindowUsage', {
		used: formatTokenCount(value.used),
		total: formatTokenCount(value.total),
		percent: value.percent,
	});
	const breakdown = t('contextWindowBreakdown', {
		input: formatTokenCount(value.input),
		cacheWrite: formatTokenCount(value.cacheWrite),
		cacheRead: formatTokenCount(value.cacheRead),
		output: formatTokenCount(value.output),
	});
	return `${usageText} · ${breakdown}`;
});
const visibleCategories = computed(() =>
	usage.value.categories.filter((item) => item.tokens > 0),
);
const canCompress = computed(
	() => Boolean(session.value) && !streaming.value && !compressing.value,
);

const barWidth = (tokens: number) =>
	usage.value.total > 0 ? Math.min(100, (tokens / usage.value.total) * 100) : 0;

const formatPercent = (tokens: number) => {
	if (usage.value.total <= 0) {
		return '0%';
	}
	const percent = (tokens / usage.value.total) * 100;
	if (percent > 0 && percent < 0.1) {
		return '<0.1%';
	}
	return `${percent.toFixed(1)}%`;
};

const onCompress = async () => {
	if (!session.value || !canCompress.value) {
		return;
	}
	const ok = await compressContext(session.value.id);
	if (ok) {
		open.value = false;
	}
};

const openDetails = () => {
	open.value = false;
	detailsOpened.value = true;
};

const promptCompress = async () => {
	const id = usage.value.sessionId;
	if (!id) {
		promptOpened.value = false;
		return;
	}
	await compressContext(id);
	promptOpened.value = false;
};

watch(
	() =>
		[
			usage.value.sessionId,
			usage.value.total,
			usage.value.used,
			usage.value.hasActualUsage,
			streaming.value,
			compressing.value,
		] as const,
	([sessionId, total, used, hasActualUsage, isStreaming, isCompressing]) => {
		if (
			!sessionId ||
			isStreaming ||
			isCompressing ||
			promptOpened.value ||
			total <= 0 ||
			used <= 0 ||
			!hasActualUsage ||
			used * 2 < total ||
			!shouldPromptCompression(sessionId)
		) {
			return;
		}
		markCompressionPrompted(sessionId);
		promptOpened.value = true;
	},
	{ immediate: true },
);
</script>
