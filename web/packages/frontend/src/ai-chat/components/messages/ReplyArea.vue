<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div v-if="show" :class="styles.area">
	<div v-if="title" :class="styles.title" @click="open = !open">
		<span :class="[styles.titleIcon, stopped && styles.stoppedIcon]">
			<IconThinkOutline16/>
		</span>
		<span :class="[styles.titleText, titleActive && styles.shimmer]">{{ title }}</span>
		<IconChevronDownOutline14 v-if="open"/>
		<IconChevronRightOutline14 v-else/>
	</div>
	<div v-if="showSteps" :class="styles.steps">
		<template v-for="(step, index) in view.steps" :key="stepKey(step, index)">
			<div
				v-if="(step.type === 'thinking' && showThinkingContent) || step.type === 'text'"
				:class="[styles.content, 'ds-think-content', index === view.steps.length - 1 && styles.lastItem]"
			>
				<span :class="styles.dot">
					<span
						:class="[
							styles.dotInner,
							!(step.type === 'thinking' && isStepActive(step)) && styles.inactive,
						]"
					></span>
				</span>
				<Markdown
					v-if="step.type === 'thinking'"
					:content="step.blocks.map((block) => block.thinking).join('')"
					:loading="isStepActive(step)"
					:cacheKey="`${message.id}-${step.key}`"
					disableLink
					:onToAssistant="onToAssistant"
				/>
				<Markdown
					v-else
					:content="step.markdown"
					:loading="streaming && index === view.steps.length - 1"
					:cacheKey="`${message.id}-${step.key}`"
					:disableLink="false"
					:sources="view.sources"
					:onToAssistant="onToAssistant"
				/>
			</div>
			<QuestionStep v-else-if="step.type === 'question'" :step="step"/>
			<SearchRow
				v-else-if="step.type === 'search'"
				:step="step"
				:message="message"
				:streaming="streaming"
				:isLast="index === view.steps.length - 1"
			/>
			<div
				v-else-if="step.type === 'open'"
				:class="[styles.tool, index !== view.steps.length - 1 && styles.withLine]"
			>
				<span :class="[styles.rowIcon, styles.toolIcon]">
					<IconBrowseWarningOutline16 v-if="allPagesFailed(step)"/>
					<IconBrowseOutline16 v-else/>
				</span>
				<div :class="styles.toolBody">
					<template v-if="allPagesFailed(step)">{{ t('toolOpenFail') }}</template>
					<template v-else>
						<span :class="styles.intro">{{ openIntro(step) }}</span>
						<span
							v-for="page in step.pages.slice(0, 5)"
							:key="page.id"
							:class="[
								styles.page,
								page.status === 'failed' || !page.url ? styles.pageFailed : styles.pageDone,
							]"
						>
							<Tooltip v-if="page.status === 'failed'" :content="t('toolOpenFailTooltip')">
								<span :class="styles.pageText">{{ page.title }}</span>
							</Tooltip>
							<a v-else :class="styles.pageText" :href="page.url" target="_blank" rel="noreferrer">
								{{ page.title }}
							</a>
							<span :class="styles.pageIcon"><IconRightUpOutline14/></span>
						</span>
						<span
							v-if="step.pages.length > 5"
							:class="styles.chip"
							@click="toggleSearchPanel(`open-${step.pages[0]?.id}`, openSources(step))"
						>
							{{ t('toolOpenViewAll') }}
						</span>
					</template>
				</div>
			</div>
			<div
				v-else-if="step.type === 'find'"
				:class="[styles.tool, index !== view.steps.length - 1 && styles.withLine]"
			>
				<span :class="[styles.rowIcon, styles.toolIcon]">
					<IconBrowseWarningOutline16 v-if="allPatternsFailed(step)"/>
					<IconBrowseOutline16 v-else/>
				</span>
				<div :class="styles.toolBody">
					<template v-if="allPatternsFailed(step)">{{ t('toolFindFail') }}</template>
					<template v-else>
						<span :class="styles.intro">{{ t('toolFindIntro') }}</span>
						<Tooltip
							v-for="item in step.patterns"
							:key="item.id"
							:content="item.status === 'failed' ? t('toolFindFailTooltip') : null"
						>
							<span :class="[styles.chip, item.status === 'failed' && styles.chipFailed]">
								<span v-if="item.status !== 'wip'" :class="styles.chipIcon">
									<IconCloseFill14 v-if="item.status === 'failed'"/>
									<IconCheckedOutline14 v-else/>
								</span>
								<span :class="styles.chipText">{{ item.pattern }}</span>
							</span>
						</Tooltip>
					</template>
				</div>
			</div>
			<div
				v-else-if="step.type === 'miuno'"
				:class="[styles.tool, index !== view.steps.length - 1 && styles.withLine]"
			>
				<span :class="[styles.rowIcon, styles.toolIcon]">
					<IconBrowseWarningOutline16 v-if="allMiunoFailed(step)"/>
					<IconSearchOutline16 v-else/>
				</span>
				<div :class="styles.toolBody">
					<template v-if="allMiunoFailed(step)">{{ stepFailed(step) }}</template>
					<template v-else>
						<span :class="styles.intro">{{ stepIntro(step) }}</span>
						<span
							v-for="item in step.items"
							:key="item.id"
							:class="[styles.chip, item.status === 'failed' && styles.chipFailed]"
						>
							<span :class="styles.chipText">{{ miunoToolLabel(item) }}</span>
						</span>
					</template>
				</div>
			</div>
			<div
				v-else-if="step.type === 'read_link'"
				:class="[styles.tool, index !== view.steps.length - 1 && styles.withLine]"
			>
				<span :class="[styles.rowIcon, styles.toolIcon]"><IconLinkOutline16/></span>
				<div :class="styles.toolBody">
					<span :class="[styles.intro, styles.shimmer]">{{ t('readingLink') }}</span>
					<span
						v-for="link in step.links"
						:key="link.id"
						:class="[
							styles.page,
							link.status === 'failed' || !link.url ? styles.pageFailed : styles.pageDone,
						]"
					>
						<a
							v-if="link.status !== 'failed'"
							:class="styles.pageText"
							:href="link.url"
							target="_blank"
							rel="noreferrer"
						>
							{{ link.title }}
						</a>
						<span v-else :class="styles.pageText">{{ link.title }}</span>
						<span :class="styles.pageIcon"><IconRightUpOutline14/></span>
					</span>
				</div>
			</div>
		</template>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import {
	getAreaTitle,
	getTotalThinkingSeconds,
} from '../../services/chat/view.js';
import { useSettings } from '../../services/settings.js';
import {
	IconBrowseOutline16,
	IconBrowseWarningOutline16,
	IconChevronDownOutline14,
	IconChevronRightOutline14,
	IconCheckedOutline14,
	IconCloseFill14,
	IconLinkOutline16,
	IconRightUpOutline14,
	IconSearchOutline16,
	IconThinkOutline16,
} from '../base/icons.js';
import Tooltip from '../base/Tooltip.vue';
import Markdown from '../markdown/Markdown.vue';
import { toggleSearchPanel } from '../search/searchPanelState.js';
import QuestionStep from './QuestionStep.vue';
import SearchRow from './SearchRow.vue';
import styles from './ReplyArea.module.css';
import type {
	OpenStep,
	ReplyView,
	Source,
	Step,
	FindStep,
	MiunoToolItem,
	MiunoToolStep,
} from '../../services/chat/view.js';
import type { AssistantMessage } from '../../services/chat/types.js';
import './thinking.markdown.css';

/** 进行中时每秒刷新，用于思考用时与搜索词轮播 */
const props = defineProps<{
	message: AssistantMessage
	view: ReplyView
	streaming: boolean
	hasResponse: boolean
	onToAssistant?: (message: string) => void
}>();

const t = useTranslate();
const thinkingDisplay = useSettings((state) => state.thinkingDisplay);
const open = ref(thinkingDisplay.value === 'detailed');
const showThinkingContent = computed(
	() => thinkingDisplay.value === 'detailed' || open.value,
);
watch(thinkingDisplay, (mode) => {
	open.value = mode === 'detailed';
});
const titleActive = computed(() => props.streaming && !props.hasResponse);
const now = ref(Date.now());
let timer: number | undefined;
watch(
	titleActive,
	(active, _previous, onCleanup) => {
		if (!active) return;
		timer = window.setInterval(() => {
			now.value = Date.now();
		}, 1000);
		onCleanup(() => window.clearInterval(timer));
	},
	{ immediate: true },
);
onBeforeUnmount(() => window.clearInterval(timer));

const show = computed(
	() => props.view.steps.length > 0 || Boolean(props.message.thinking && props.streaming),
);
const thinking = computed(
	() => props.message.thinking ?? props.view.steps.some((step) => step.type === 'thinking'),
);
const title = computed(() => {
	if (!thinking.value) return null;
	void now.value;
	if (thinkingDisplay.value === 'brief') {
		const count = getTotalThinkingSeconds(props.view.steps, Date.now());
		if (count === null) return t('messageThinking');
		return t(count === 1 ? 'messageDeepThinkDuration' : 'messageDeepThinkDurationPlural', {
			count,
		});
	}
	return getAreaTitle(props.view, props.streaming, Date.now(), props.hasResponse);
});
const stopped = computed(() => !props.streaming && !props.hasResponse);
const hasPendingQuestion = computed(() =>
	props.view.steps.some(
		(step) => step.type === 'question' && step.status === 'pending',
	),
);
const showSteps = computed(
	() =>
		open.value ||
		!title.value ||
		hasPendingQuestion.value ||
		(thinkingDisplay.value === 'brief' &&
			props.view.steps.some((step) => step.type !== 'thinking')),
);

const stepKey = (step: Step, index: number) =>
	step.type === 'thinking' ||
	step.type === 'text' ||
	step.type === 'search' ||
	step.type === 'miuno'
		? step.key
		: `${step.type}-${index}`;

const isStepActive = (step: Step) => {
	if (step.type !== 'thinking') return false;
	const lastBlock = step.blocks.at(-1);
	return (
		props.streaming &&
    lastBlock?.startedAt !== undefined &&
    lastBlock.endedAt === undefined
	);
};

const allPagesFailed = (step: OpenStep) => step.pages.every((page) => page.status === 'failed');
const openIntro = (step: OpenStep) =>
	t(step.pages.length === 1 ? 'toolOpenOneIntro' : 'toolOpensIntro', { count: step.pages.length });
const openSources = (step: OpenStep): Source[] =>
	props.view.sources.filter((source) => step.pages.some((page) => page.url === source.url));

const allPatternsFailed = (step: FindStep) =>
	step.patterns.every((item) => item.status === 'failed');

const allMiunoFailed = (step: MiunoToolStep) =>
	step.items.every((item) => item.status === 'failed');

const stepIntro = (step: MiunoToolStep) =>
	step.items.every((item) => item.name === 'get_current_datetime')
		? t('toolDatetimeIntro')
		: step.items.every((item) => item.name === 'web_search')
			? t('toolWebSearchIntro')
			: t('miunoToolIntro');
const stepFailed = (step: MiunoToolStep) =>
	step.items.every((item) => item.name === 'web_search')
		? t('toolWebSearchFailed')
		: t('miunoToolFailed');

const miunoToolLabel = (item: MiunoToolItem) => {
	let name: string;
	switch (item.name) {
		case 'miuno_search_endpoints':
			name = t('miunoToolMcpSearch');
			break;
		case 'miuno_describe_endpoint':
			name = t('miunoToolMcpDescribe');
			break;
		case 'miuno_call_endpoint':
			name = t('miunoToolMcpCall');
			break;
		case 'miuno_get_timeline':
			name = t('miunoToolTimeline');
			break;
		case 'miuno_notes_timeline':
			name = t('miunoToolTimeline');
			break;
		case 'miuno_notes_local_timeline':
			name = t('miunoToolLocalTimeline');
			break;
		case 'miuno_notes_global_timeline':
			name = t('miunoToolGlobalTimeline');
			break;
		case 'miuno_notes_hybrid_timeline':
			name = t('miunoToolHybridTimeline');
			break;
		case 'miuno_notes_show':
			name = t('miunoToolNote');
			break;
		case 'miuno_notes_search':
			name = t('miunoToolNoteSearch');
			break;
		case 'miuno_i_notifications':
			name = t('miunoToolNotifications');
			break;
		case 'miuno_users_show':
			name = t('miunoToolUser');
			break;
		case 'miuno_emojis':
			name = t('miunoToolEmojis');
			break;
		case 'miuno_announcements':
			name = t('miunoToolAnnouncements');
			break;
		case 'miuno_hashtags_trend':
			name = t('miunoToolTrends');
			break;
		case 'miuno_get_note':
			name = t('miunoToolNote');
			break;
		case 'miuno_get_notifications':
			name = t('miunoToolNotifications');
			break;
		case 'miuno_get_setting':
		case 'miuno_set_setting':
			name = t('miunoToolSetting');
			break;
		case 'miuno_get_emojis':
			name = t('miunoToolEmojis');
			break;
		case 'get_current_datetime':
			name = t('toolDatetime');
			break;
		case 'web_search':
			name = t('toolWebSearch');
			break;
		default:
			name = item.name;
	}
	return item.detail ? `${name} · ${item.detail}` : name;
};
</script>
