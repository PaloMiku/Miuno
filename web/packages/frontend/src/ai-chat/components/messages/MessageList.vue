<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="outerRef" :class="styles.container">
	<div ref="innerRef" :class="styles.scroll">
		<div ref="contentRef" :class="styles.column">
			<template v-for="(message, index) in messages" :key="message.id">
				<UserMessage
					v-if="message.role === 'user'"
					:sessionId="session.id"
					:message="message"
					:isFirst="index === 0"
					:isLast="index === lastIndex || index === lastIndex - 1"
					:busy="streaming"
					:versions="versions.get(message.id) ?? EMPTY_VERSIONS"
					:onSelectVersion="selectVersion"
				/>
				<AssistantMessage
					v-else
					:sessionId="session.id"
					:message="message"
					:question="questionBefore(index)"
					:isLast="index === lastIndex"
					:streaming="streaming && index === lastIndex"
					:busy="streaming"
					:versions="versions.get(message.id) ?? EMPTY_VERSIONS"
					:onSelectVersion="selectVersion"
				/>
			</template>
		</div>
	</div>
	<slot name="footer" :phase="phase"></slot>
</div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, watch } from 'vue';
import { useIsMobile } from '../../app/viewport.js';
import {
	buildMessageVersions,
	getVisibleMessages,
  
} from '../../services/chat/branches.js';
import { selectMessageVersion } from '../../services/chat/store.js';
import { closeSearchPanel } from '../search/searchPanelState.js';
import AssistantMessage from './AssistantMessage.vue';
import { provideScrollToBottom } from './scrollContext.js';
import UserMessage from './UserMessage.vue';
import styles from './MessageList.module.css';
import type { MessageVersions } from '../../services/chat/branches.js';
import type { Session } from '../../services/chat/types.js';

/** 距底部小于该值时视为在底部，流式内容增长时跟随 */
const STICKY_THRESHOLD = 40;
const EMPTY_VERSIONS: MessageVersions = { ids: [], index: -1 };

const props = defineProps<{
	session: Session
	streaming: boolean
}>();

const isMobile = useIsMobile();
const outerRef = ref<HTMLDivElement | null>(null);
const innerRef = ref<HTMLDivElement | null>(null);
const contentRef = ref<HTMLDivElement | null>(null);
const scrollEl = () => (isMobile.value ? innerRef.value : outerRef.value);
let sticky = true;
let scrollTop = 0;
let restoreScroll: { messageId: string; top: number } | null = null;

const messages = computed(() => getVisibleMessages(props.session));
const questionBefore = (index: number): string | undefined => {
	const previous = messages.value[index - 1];
	return previous?.role === 'user' ? previous.content : undefined;
};
const phase = computed<'thinking' | 'replying' | null>(() => {
	if (!props.streaming) return null;
	const last = messages.value.at(-1);
	const block = last?.role === 'assistant' ? last.blocks.at(-1) : null;
	return block?.type === 'text' && block.text && !block.isTemplate ? 'replying' : 'thinking';
});
const previousVersions = ref<ReadonlyMap<string, MessageVersions>>(buildMessageVersions(props.session, new Map()));
const versions = computed(() => buildMessageVersions(props.session, previousVersions.value));
watch(versions, (next) => {
	if (next !== previousVersions.value) {
		previousVersions.value = next;
	}
});

const lastMessageId = computed(() => messages.value.at(-1)?.id);

const scrollToBottom = () => {
	const el = scrollEl();
	if (el && sticky) {
		el.scrollTop = el.scrollHeight;
		scrollTop = el.scrollTop;
	}
};

provideScrollToBottom(scrollToBottom);

const mounted = ref(false);
onMounted(() => {
	mounted.value = true;
});

// 内容、键盘和输入框高度变化时，继续遵循当前跟随状态。
watch(
	[mounted, isMobile, () => contentRef.value, () => scrollEl()],
	([ready], _previous, onCleanup) => {
		if (!ready) return;
		const content = contentRef.value;
		const scroll = scrollEl();
		if (!content || !scroll) {
			return;
		}
		const observer = new ResizeObserver(scrollToBottom);
		observer.observe(content);
		observer.observe(scroll);
		onCleanup(() => observer.disconnect());
	},
	{ flush: 'post' },
);

// 切换版本后将选择器留在原位置，避免回答长短变化导致操作区跳出视口。
watch(
	[mounted, () => props.session.id, lastMessageId],
	([ready], _previous, onCleanup) => {
		if (!ready) return;
		void onCleanup;
		const anchor = restoreScroll;
		const scroll = scrollEl();
		if (anchor && scroll) {
			const switcher = scroll.querySelector<HTMLElement>(
				`[data-message-version="${CSS.escape(anchor.messageId)}"]`,
			);
			if (switcher) {
				scroll.scrollTop += switcher.getBoundingClientRect().top - anchor.top;
			}
			restoreScroll = null;
			return;
		}
		sticky = true;
		scrollToBottom();
	},
	{ flush: 'post' },
);

watch(
	[() => props.session.id, lastMessageId],
	() => {
		closeSearchPanel();
	},
	{ immediate: true },
);

const selectVersion = (messageId: string, anchorTop: number) => {
	if (props.streaming) {
		return;
	}
	restoreScroll = { messageId, top: anchorTop };
	sticky = false;
	closeSearchPanel();
	selectMessageVersion(props.session.id, messageId);
};

// 跨移动端断点时切换滚动层，并保持输入框及当前阅读位置。
watch(
	[mounted, isMobile],
	([ready], _previous, onCleanup) => {
		if (!ready) return;
		const el = scrollEl();
		if (!el) {
			return;
		}
		if (sticky) {
			scrollToBottom();
		} else {
			el.scrollTop = scrollTop;
		}
		const onScroll = () => {
			const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < STICKY_THRESHOLD;
			// 仅在用户向上滚动时停止跟随底部，布局或内容增高时保持跟随状态。
			if (nearBottom) {
				sticky = true;
			} else if (el.scrollTop < scrollTop) {
				sticky = false;
			}
			scrollTop = el.scrollTop;
		};
		el.addEventListener('scroll', onScroll, { passive: true });
		onCleanup(() => el.removeEventListener('scroll', onScroll));
	},
	{ flush: 'post' },
);

const lastIndex = computed(() => messages.value.length - 1);
</script>
