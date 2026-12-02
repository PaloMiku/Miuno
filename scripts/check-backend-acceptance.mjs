// SPDX-FileCopyrightText: misskey-go contributors
// SPDX-License-Identifier: AGPL-3.0-only

import { readFileSync } from 'node:fs';

const heading = '## 后端验收';
const fields = ['行为与兼容性', '风险与拒绝路径', '验证记录', '剩余风险与回滚'];
const placeholder = /^(?:无|不适用|待填|待补|待定|none|n\/?a|todo|tbd|[-—]+)$/iu;

const lines = readFileSync(0, 'utf8')
	.replace(/<!--[\s\S]*?(?:-->|$)/gu, '')
	.split(/\r?\n/u)
	.map(line => line.trimEnd());

const start = lines.indexOf(heading);
if (start < 0 || start !== lines.lastIndexOf(heading)) {
	console.error(`后端验收需要唯一的「${heading}」章节。`);
	process.exit(1);
}

const end = lines.findIndex((line, index) => index > start && /^#{1,2}\s/u.test(line));
const evidence = lines.slice(start + 1, end === -1 ? lines.length : end);
const invalidFields = fields.filter(field => {
	const label = `- **${field}**`;
	const matches = evidence.filter(line => line === label || line.startsWith(`${label} `));
	if (matches.length !== 1) return true;
	const value = matches[0].slice(label.length).trim();
	return value === '' || placeholder.test(value);
});

if (invalidFields.length > 0) {
	console.error(`请在「${heading}」中为每项填写一条具体证据。缺失、占位或重复的项目有 ${invalidFields.join('、')}。`);
	process.exit(1);
}

console.log('后端验收的四项证据已填写。');
