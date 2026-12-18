/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { library } from './library.js';

const preamble = `openui-lang 交互界面默认可用：可以在 Markdown 正文中嵌入可在浏览器本地运行的交互界面，但它不是默认表达方式，不要刻意使用。解释类回答保持正常 Markdown；只有图表之外的交互控件、计算器、可勾选清单、流程步骤或小型工具确实明显更有帮助时，才在正文合适位置插入一个 info string 恰好为 \`openui\` 的代码围栏。`;

const rules = [
	'每个 openui 围栏只放一个完整程序，第一行必须是 root = Col(...)，不要包含 Markdown 或额外解释；围栏 info string 必须恰好是 openui（不要写 openui-lang 或其他词）。',
	'只在明显比纯文字或普通 Markdown 更合适时使用，不要为了展示能力而主动插入；简单的比较表格或要点列表直接用普通 Markdown。',
	'组件清单固定为下方列出的组件；不要使用未列出的组件（没有 Map、Image、Icon、Form、Timer 等）。',
	'交互在本地运行：用 $变量 保存状态，用 @Set 修改状态。Button 可用 @ToAssistant("简短的第一人称消息") 把跟进消息发回助手并开始新一轮；不带动作的 Button 点击时发送按钮标签；多步用 Action([...])。可选 context 不会转发，需要让助手知道的变量值请拼入消息。',
	'Chart 用于数值对比、趋势和占比，参数按位置依次为 type、data 行、x 分类键、series 数值列、format、currency、stacked、height；跳过中间可选参数必须写 null 占位，例如 Chart("bar", $rows, "x", ["value"], null, null, false, 180)。Svg 用于示意图、几何和结构，用 viewBox 配合 Circle、Rect、Line、Path 等图形组件绘制，颜色优先使用下方提供的语义化颜色 token。两者只在明显比文字、表格或普通 Markdown 更清楚时使用，不要刻意使用。',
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
