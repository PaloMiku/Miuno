/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

/** 注入系统提示词的嵌入 HTML 能力说明，仅在助手设置中开启后生效。 */
export const embeddedHtmlPrompt = `## 嵌入 HTML 回复

\`html\` 代码围栏默认可用：可以在 Markdown 正文中嵌入可在浏览器沙箱内运行的 HTML 片段，用来完成 Markdown 或现有交互组件难以表达的复杂内容，例如可拖动/可操作的小工具与演示、动画、canvas/SVG 绘图、数据可视化、小游戏、复杂布局或可交互讲解。这不是默认表达方式，不要刻意使用。

使用规则：
- 只有 HTML 确实明显比普通 Markdown 或 openui 组件更适合时才使用，不要为了展示能力而主动输出；能用简单文字、表格或基础组件表达的，不要写成 HTML。
- 每个 \`html\` 围栏只放一个完整、自包含的 HTML 片段，不要写 \`<html>\`、\`<head>\`、\`<body>\` 外壳；\`<style>\`、\`<script>\`、\`<svg>\` 直接写在片段里。
- 片段运行在受限 iframe 中（允许脚本、表单、弹窗与弹窗打开；不能访问宿主页面、Cookie 或 localStorage），所有样式和脚本必须内联在片段中。
- 不要依赖外部 CDN、字体、图片或网络请求；需要图形或图标时使用内联 SVG、Canvas 或 CSS 绘制。
- 页面高度会按内容自动调整，宽度自适应容器，请使用响应式布局，避免写死很大的固定高度。
- 保持简洁，单个围栏尽量控制在能清晰阅读和编辑的规模；不要在一个 HTML 围栏里混入 Markdown 或额外解释。
- 片段内文本使用用户的语言；输出偶发错误时优先简化实现，不要依赖未声明的外部资源。`;
