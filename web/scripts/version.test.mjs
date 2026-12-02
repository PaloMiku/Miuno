/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Tests scripts/version.mjs against real git repositories in a temporary
// directory: a clean tag, the commits after it, a dirty tree, a pre-release
// tag, a checkout with no tag and the override of MIUNO_VERSION.
//
// The versions are also compared with the precedence rules of SemVer 2.0.0, so
// that a development build sorts above its tag and below its release, and a
// build after a release candidate sorts between the candidate and the next one.
//
//   node --test scripts/version.test.mjs

import { execFileSync } from 'node:child_process';
import { appendFileSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { computeVersion } from './version.mjs';

const work = mkdtempSync(join(tmpdir(), 'miuno-version-'));
after(() => rmSync(work, { recursive: true, force: true }));

function git(repo, args) {
	return execFileSync('git', args, {
		cwd: repo,
		encoding: 'utf8',
		stdio: ['ignore', 'pipe', 'pipe'],
	}).trim();
}

function newRepo() {
	const dir = mkdtempSync(join(work, 'repo-'));
	git(dir, ['init', '-q']);
	git(dir, ['config', 'user.email', 'version-test@example.com']);
	git(dir, ['config', 'user.name', 'Version Test']);
	git(dir, ['config', 'commit.gpgsign', 'false']);
	git(dir, ['config', 'tag.gpgsign', 'false']);
	git(dir, ['config', 'core.autocrlf', 'false']);
	return dir;
}

function initCommit(repo) {
	writeFileSync(join(repo, 'log.txt'), 'init\n');
	git(repo, ['add', 'log.txt']);
	git(repo, ['commit', '-q', '-m', 'chore: init the repository']);
}

function commit(repo, message, body) {
	appendFileSync(join(repo, 'log.txt'), `${message}\n`);
	git(repo, ['add', 'log.txt']);
	const args = ['commit', '-q', '-m', message];
	if (body) args.push('-m', body);
	git(repo, args);
}

const versionOf = (repo, env = {}) => computeVersion({ repo, env });
const headOf = (repo) => git(repo, ['rev-parse', '--short', 'HEAD']);

// compare answers -1, 0 or 1 for the precedence of two SemVer versions. The
// build metadata is ignored, as SemVer says.
function compare(a, b) {
	const split = (v) => {
		const core = v.split('+')[0];
		const index = core.indexOf('-');
		return index === -1
			? { numbers: core.split('.').map(Number), pre: null }
			: { numbers: core.slice(0, index).split('.').map(Number), pre: core.slice(index + 1).split('.') };
	};

	const left = split(a);
	const right = split(b);

	for (let i = 0; i < 3; i++) {
		if (left.numbers[i] < right.numbers[i]) return -1;
		if (left.numbers[i] > right.numbers[i]) return 1;
	}

	if (left.pre === null && right.pre === null) return 0;
	// A version with a pre-release sorts below the release itself.
	if (left.pre === null) return 1;
	if (right.pre === null) return -1;

	const length = Math.max(left.pre.length, right.pre.length);
	for (let i = 0; i < length; i++) {
		const x = left.pre[i];
		const y = right.pre[i];
		// A shorter set of identifiers sorts below a longer one with the same
		// prefix.
		if (x === undefined && y === undefined) return 0;
		if (x === undefined) return -1;
		if (y === undefined) return 1;

		const xNumeric = /^[0-9]+$/.test(x);
		const yNumeric = /^[0-9]+$/.test(y);
		if (xNumeric && yNumeric) {
			if (Number(x) < Number(y)) return -1;
			if (Number(x) > Number(y)) return 1;
		} else if (xNumeric) {
			// A numeric identifier sorts below an alphanumeric one.
			return -1;
		} else if (yNumeric) {
			return 1;
		} else {
			if (x < y) return -1;
			if (x > y) return 1;
		}
	}

	return 0;
}

test('a clean checkout at a tag names the release', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	assert.equal(versionOf(repo), '0.1.0');
});

test('one fix after the tag raises the patch', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'fix: correct something');

	const version = versionOf(repo);
	assert.equal(version, `0.1.1-dev.1.g${headOf(repo)}`);
	assert.equal(compare('0.1.0', version), -1);
	assert.equal(compare(version, '0.1.1'), -1);
});

test('the number of commits rises with every commit', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'fix: correct something');
	const first = versionOf(repo);
	commit(repo, 'fix: correct another thing');
	const second = versionOf(repo);

	assert.equal(second, `0.1.1-dev.2.g${headOf(repo)}`);
	assert.equal(compare(first, second), -1);
});

test('a dirty tree names the change', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'fix: correct something');
	const clean = versionOf(repo);

	appendFileSync(join(repo, 'log.txt'), 'change\n');
	const dirty = versionOf(repo);

	assert.equal(dirty, `0.1.1-dev.1.g${headOf(repo)}.dirty`);
	assert.equal(compare(clean, dirty), -1);
	assert.equal(compare(dirty, '0.1.1'), -1);
});

test('a feat stays on the patch line of 0.x', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'feat: add a thing');

	const version = versionOf(repo);
	assert.equal(version, `0.1.1-dev.1.g${headOf(repo)}`);
	assert.equal(compare('0.1.0', version), -1);
	assert.equal(compare(version, '0.1.1'), -1);
});

test('a scoped feat stays on the patch line as well', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'feat(api): add a route');
	assert.match(versionOf(repo), /^0\.1\.1-dev\.1\.g[0-9a-f]+$/);
});

test('a breaking change raises the minor version of 0.x', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'feat!: drop the old route');
	assert.match(versionOf(repo), /^0\.2\.0-dev\.1\.g[0-9a-f]+$/);
});

test('a BREAKING CHANGE trailer on 0.x raises the minor version', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'chore: drop the old route', 'BREAKING CHANGE: the old route is gone');
	assert.match(versionOf(repo), /^0\.2\.0-dev\.1\.g[0-9a-f]+$/);
});

test('from 1.0 a breaking change raises the major version', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v1.2.3']);
	commit(repo, 'fix(api)!: change the shape of the route');
	assert.match(versionOf(repo), /^2\.0\.0-dev\.1\.g[0-9a-f]+$/);
});

test('a feat on 1.x stays on the patch line', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v1.2.3']);
	commit(repo, 'feat: add a route');
	assert.match(versionOf(repo), /^1\.2\.4-dev\.1\.g[0-9a-f]+$/);
});

test('a fix on 1.x raises the patch version', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v1.2.3']);
	commit(repo, 'fix: correct a route');
	assert.match(versionOf(repo), /^1\.2\.4-dev\.1\.g[0-9a-f]+$/);
});

test('a pre-release tag names the candidate and the builds after it', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.2.0-rc.1']);
	assert.equal(versionOf(repo), '0.2.0-rc.1');

	commit(repo, 'fix: correct the candidate');
	const candidate = versionOf(repo);
	assert.equal(candidate, `0.2.0-rc.1.1.g${headOf(repo)}`);
	assert.equal(compare('0.2.0-rc.1', candidate), -1);
	assert.equal(compare(candidate, '0.2.0-rc.2'), -1);
	assert.equal(compare('0.2.0-rc.2', '0.2.0'), -1);
});

test('a dirty tree at the tag names zero commits', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);

	appendFileSync(join(repo, 'log.txt'), 'change\n');
	const version = versionOf(repo);
	assert.equal(version, `0.1.1-dev.0.g${headOf(repo)}.dirty`);
	assert.equal(compare('0.1.0', version), -1);
	assert.equal(compare(version, '0.1.1'), -1);
});

test('a checkout with no release tag names its commits', () => {
	const repo = newRepo();
	initCommit(repo);
	assert.equal(versionOf(repo), `0.0.1-dev.1.g${headOf(repo)}`);
	commit(repo, 'fix: the second commit');
	assert.equal(versionOf(repo), `0.0.1-dev.2.g${headOf(repo)}`);
});

test('a tag that is not a SemVer version is not a release', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1']);
	assert.equal(versionOf(repo), `0.0.1-dev.1.g${headOf(repo)}`);
});

test('a checkout without git names the development version', () => {
	const dir = mkdtempSync(join(work, 'plain-'));
	assert.equal(versionOf(dir), '0.0.1-dev.0.gunknown');
});

test('MIUNO_VERSION overrides the version of the checkout', () => {
	const repo = newRepo();
	initCommit(repo);
	git(repo, ['tag', 'v0.1.0']);
	commit(repo, 'fix: correct something');
	const computed = versionOf(repo);

	assert.equal(versionOf(repo, { MIUNO_VERSION: '1.2.3' }), '1.2.3');
	assert.equal(versionOf(repo, { MIUNO_VERSION: '1.2.3-rc.1' }), '1.2.3-rc.1');
	assert.equal(versionOf(repo, { MIUNO_VERSION: '1.2.3+build.5' }), '1.2.3+build.5');

	const reported = [];
	const original = console.error;
	console.error = (...args) => reported.push(args.join(' '));
	try {
		assert.equal(versionOf(repo, { MIUNO_VERSION: '1.2' }), computed);
	} finally {
		console.error = original;
	}
	assert.match(reported.join('\n'), /not a SemVer 2\.0\.0 version/);
});

test('the SemVer precedence of the strings above', () => {
	assert.equal(compare('0.2.0-rc.1', '0.2.0-rc.1.1'), -1);
	assert.equal(compare('0.2.0-rc.1.1', '0.2.0-rc.2'), -1);
	assert.equal(compare('0.2.0-rc.2', '0.2.0'), -1);
	assert.equal(compare('0.1.0', '0.2.0-rc.1'), -1);
	assert.equal(compare('0.2.0-1', '0.2.0-rc'), -1);
	assert.equal(compare('0.2.0-alpha', '0.2.0-alpha.1'), -1);
	assert.equal(compare('0.2.0+build.1', '0.2.0+build.2'), 0);
});
