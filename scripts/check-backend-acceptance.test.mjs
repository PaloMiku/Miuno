// SPDX-FileCopyrightText: misskey-go contributors
// SPDX-License-Identifier: AGPL-3.0-only

import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./check-backend-acceptance.mjs', import.meta.url));
const validEvidence = `## 后端验收

- **行为与兼容性** Native API 继续接收客户端的两种凭证格式。
- **风险与拒绝路径** 缺少凭证的请求无法访问需要登录的路由。
- **验证记录** 后端 HTTP 路由测试通过，含两种凭证和匿名拒绝用例。
- **剩余风险与回滚** 可回退本次路由修改，数据库无需迁移。
`;

function check(input) {
	const result = spawnSync(process.execPath, [script], { input, encoding: 'utf8' });
	assert.ifError(result.error);
	return result;
}

test('accepts complete evidence in a PR description', () => {
	const body = `## 背景\r\n\r\n<!-- 填写说明 -->\r\n${validEvidence.replaceAll('\n', '\r\n')}`;
	const result = check(body);
	assert.equal(result.status, 0, result.stderr);
});

test('requires the acceptance section', () => {
	const result = check('');
	assert.equal(result.status, 1);
	assert.match(result.stderr, /## 后端验收/);
});

test('rejects the unfilled PR template', () => {
	const template = readFileSync(new URL('../.github/pull_request_template.md', import.meta.url), 'utf8');
	const result = check(template);
	assert.equal(result.status, 1);
	assert.match(result.stderr, /验证记录/);
});

test('rejects a bare placeholder', () => {
	const result = check(validEvidence.replace(/(\*\*验证记录\*\*).*/, '$1 待补'));
	assert.equal(result.status, 1);
	assert.match(result.stderr, /验证记录/);
});

test('requires evidence to be inside the acceptance section', () => {
	const result = check(validEvidence.replace('- **验证记录**', '## 附注\n\n- **验证记录**'));
	assert.equal(result.status, 1);
	assert.match(result.stderr, /验证记录/);
});

test('rejects duplicated acceptance sections', () => {
	const result = check(validEvidence + validEvidence);
	assert.equal(result.status, 1);
	assert.match(result.stderr, /## 后端验收/);
});
