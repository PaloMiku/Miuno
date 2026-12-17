<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div
	:class="[
		styles.row,
		!isLast && styles.withLine,
		clickable && styles.clickable,
		entry === panelEntry && styles.active,
	]"
	@click="onClick"
>
	<span :class="[styles.rowIcon, !failed && styles.globe]">
		<IconSearchWarningOutline16 v-if="failed"/>
		<template v-else>
			<IconGlobeLanguageOutline14/>
			<svg :class="styles.ring" viewBox="0 0 20 20" aria-hidden="true">
				<circle :class="styles.ringTrack" cx="10" cy="10" r="9"/>
				<circle :class="[styles.ringBar, !wip && styles.ringDone]" cx="10" cy="10" r="9"/>
			</svg>
		</template>
	</span>
	<span :class="[styles.body, wip && styles.shimmer]">
		<template v-if="wip">
			<template v-if="step.queries.length > 0">
				<span :class="styles.prefix">{{ t('toolSearchIntro') }}</span>
				<span :key="tick" :class="styles.query">{{ step.queries[tick % step.queries.length] }}</span>
			</template>
			<span v-else>{{ t(isImageSearchKind(step.kind) ? 'imageSearching' : 'messageSearching') }}</span>
		</template>
		<span v-else-if="interrupted">{{ t('searchStopped') }}</span>
		<span v-else-if="failed">{{ t('toolSearchFail') }}</span>
		<span v-else-if="count === 0">
			{{ t(isDeepSearchKind(step.kind) ? 'toolSearchNoResult' : 'messageSearchNoResult') }}
		</span>
		<template v-else>
			<span :class="styles.summary">{{ summaryText }}</span>
			<SiteThumbnails :sources="step.results"/>
		</template>
	</span>
	<span v-if="clickable" :class="styles.rowChevron"><IconChevronRightOutline14/></span>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import {
	isDeepSearchKind,
	isImageSearchKind,
  
} from '../../services/chat/view.js';
import {
	IconChevronRightOutline14,
	IconGlobeLanguageOutline14,
	IconSearchWarningOutline16,
} from '../base/icons.js';
import SiteThumbnails from '../search/SiteThumbnails.vue';
import { toggleSearchPanel, useSearchPanel } from '../search/searchPanelState.js';
import styles from './ReplyArea.module.css';
import type { SearchStep } from '../../services/chat/view.js';
import type { AssistantMessage } from '../../services/chat/types.js';

const props = defineProps<{
	step: SearchStep
	message: AssistantMessage
	streaming: boolean
	isLast: boolean
}>();

const t = useTranslate();
const entry = useSearchPanel((state) => state.entry);
const wip = computed(() => props.step.status === 'wip');
const failed = computed(() => props.step.status === 'failed');
const count = computed(() => props.step.results.length);
const clickable = computed(() => !wip.value && count.value > 0);
const panelEntry = computed(() => `${props.message.id}-search-${props.step.key}`);
const interrupted = computed(() => failed.value && !props.streaming && props.message.status === 'stopped');

const tick = ref(0);
let timer: number | undefined;
watch(
	() => wip.value && props.step.queries.length > 1,
	(active, _previous, onCleanup) => {
		if (!active) return;
		timer = window.setInterval(() => {
			tick.value += 1;
		}, 2000);
		onCleanup(() => window.clearInterval(timer));
	},
	{ immediate: true },
);
onBeforeUnmount(() => window.clearInterval(timer));

const summaryText = computed(() =>
	t(
		isDeepSearchKind(props.step.kind)
			? count.value === 1
				? 'toolSearch1Result'
				: 'toolSearchResults'
			: count.value === 1
				? 'messageSearchResult'
				: 'messageSearchResults',
		{ count: count.value },
	),
);

const onClick = () => {
	if (clickable.value) {
		toggleSearchPanel(panelEntry.value, props.step.results);
	}
};
</script>
