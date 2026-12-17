/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { library } from './library.js';

const preamble = `你可以用 openui-lang 在 Markdown 正文中嵌入可在浏览器本地运行的交互界面。解释类回答保持正常 Markdown；只有图表之外的交互控件、计算器、可勾选清单、流程步骤或小型工具真正有帮助时，才在正文合适位置插入一个 info string 恰好为 \`openui\` 的代码围栏。`;

const rules = [
	'每个 openui 围栏只放一个完整程序，第一行必须是 root = Col(...)，不要包含 Markdown 或额外解释；围栏 info string 必须恰好是 openui（不要写 openui-lang 或其他词）。',
	'只在真正比纯文字更合适时使用；简单的比较表格或要点列表直接用普通 Markdown。',
	'组件清单固定为下方列出的组件；不要使用未列出的组件（没有 Map、Chart、Image、Icon、Svg、Form、Timer 等）。',
	'交互只在本地运行：用 $变量 保存状态，用 @Set 修改状态；Button 必须带 @Set 动作，@ToAssistant 不会把消息发回对话。',
	'保持内嵌块紧凑（约 3–18 条语句），不要把 root 再包一层 Card；保持主题明暗自适应，不要写死背景和文字颜色。',
];

/** 注入系统提示词的受限 OpenUI Lang 契约，仅包含已实现的轻量组件。 */
export const intelligentUiPrompt = library.prompt({
	preamble,
	additionalRules: rules,
	inlineMode: true,
	toolCalls: false,
	bindings: true,
	builtinFunctions: true,
});
