/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, ref, watch } from 'vue';
import { buildReplyView } from '../../services/chat/view.js';
import type { Source, ReplyView } from '../../services/chat/view.js';
import type { Ref } from 'vue';
import type { AssistantMessage } from '../../services/chat/types.js';

const sameSource = (a: Source, b: Source) =>
	a.url === b.url &&
  a.title === b.title &&
  a.siteName === b.siteName &&
  a.publishedAt === b.publishedAt &&
  a.snippet === b.snippet &&
  a.siteIcon === b.siteIcon &&
  a.index === b.index;

/**
 * 将助手消息转换为界面渲染所需的回复视图数据：步骤时间线、正文、引用来源和搜索结果。
 * 来源内容未变时复用 sources 数组，避免流式文本更新绕过 Markdown 的解析节流。
 */
export const useReplyView = (message: Ref<AssistantMessage>, streaming: Ref<boolean>) => {
	const view = computed(() => buildReplyView(message.value, streaming.value));
	const sources = ref(view.value.sources);
	watch(
		view,
		(next) => {
			const current = sources.value;
			if (
				current !== next.sources &&
        (current.length !== next.sources.length ||
          !current.every((source, index) => sameSource(source, next.sources[index])))
			) {
				sources.value = next.sources;
			}
		},
		{ immediate: true },
	);
	return computed<ReplyView>(() => ({ ...view.value, sources: sources.value }));
};
