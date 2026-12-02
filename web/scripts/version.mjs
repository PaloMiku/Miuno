/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// The version of the client.
//
// The version follows Semantic Versioning 2.0.0, and the release tag of the
// repository is the only place that names a release. Nothing in the tree names
// a version by hand, so a release is a tag and only a tag.
//
//     clean at v0.2.0                   0.2.0
//     one fix after v0.1.0              0.1.1-dev.1.g1350e78
//     one feat after v0.1.0             0.1.1-dev.1.g1350e78
//     working tree changes              ...dev.1.g1350e78.dirty
//
// The version of a build that is not the release itself names the version the
// release will carry, how many commits the checkout is past the last tag, and
// the commit:
//
//     X.Y.Z-dev.N.gSHA[.dirty]
//
// N is the number of commits since the tag and rises by one with every commit,
// so two builds of one commit answer the same string and a later build of the
// same line sorts above an earlier one. A release tag sorts above every build
// that follows it. The build metadata of SemVer is not used, because the
// version becomes the name of a locale file and a cache key.
//
// The version after a tag is computed from the commits since it:
//
//     a breaking change (! or BREAKING CHANGE)   1.x: MAJOR, 0.x: MINOR
//     anything else                              PATCH
//
// A feat raises nothing on its own: a MINOR bump names a release the
// maintainer decided on, and only the tag of that release carries it. The
// development builds stay on the patch line of the last release, so the
// version of a build never jumps a level that no one asked for.
//
// A tag that carries a pre-release (v0.2.0-rc.1) names the pre-release itself
// when the build is clean and on the tag, and a build after it appends the
// commits and the commit:
//
//     v0.2.0-rc.1, clean                      0.2.0-rc.1
//     one commit after v0.2.0-rc.1            0.2.0-rc.1.1.g1350e78
//
// The pre-release identifiers order the builds between the candidate and the
// next candidate or the release: rc.1 < rc.1.1 < rc.2 < 0.2.0.
//
// A checkout with no release tag is named 0.0.1-dev.<count>.g<sha>, and a
// checkout that is not in a git repository at all is named
// 0.0.1-dev.0.gunknown.
//
// MIUNO_VERSION names the version of a build that has no git history of its
// own, and it is how the build of an instance takes the version of the
// backend: the client and the backend of an instance are released together,
// so the pipeline passes the version of the backend as MIUNO_VERSION (see
// docs/versioning.md). The value must be a SemVer 2.0.0 version; a value
// that is not one is reported and the version of the checkout is used.
//
// scripts/version.sh and scripts/version.ps1 of the backend answer the same
// string from the same rules.

import { execFileSync } from 'node:child_process';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// The workspace is one repository: the release tag lives at its root, not in
// the directory of the client.
const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');

// The grammar of a SemVer 2.0.0 version, from https://semver.org/#is-there-a-suggested-regular-expression-regex-to-check-a-semver-string.
const semver =
	/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+([0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*))?$/;

function git(repo, args) {
	try {
		return execFileSync('git', args, {
			cwd: repo,
			encoding: 'utf8',
			stdio: ['ignore', 'pipe', 'ignore'],
		}).trim();
	} catch {
		return '';
	}
}

function commitHash(repo) {
	return git(repo, ['rev-parse', '--short', 'HEAD']) || 'unknown';
}

function dirty(repo) {
	try {
		execFileSync('git', ['diff', '--quiet'], { cwd: repo, stdio: 'ignore' });
		execFileSync('git', ['diff', '--cached', '--quiet'], { cwd: repo, stdio: 'ignore' });
		return '';
	} catch {
		return '.dirty';
	}
}

function commitCount(repo) {
	return git(repo, ['rev-list', '--count', 'HEAD']) || '0';
}

// nextVersion raises the version of the last release by the kind of the commits
// since it, and answers a version that sorts above that release.
//
// A feat raises nothing: a MINOR bump names a release the maintainer decided
// on, and only the tag of that release carries it. A major version of zero is
// the version whose API is not stable, so a breaking change still raises the
// minor version there. From 1.0 a breaking change raises the major version.
function nextVersion(base, breaking) {
	let [major, minor, patch] = base.split('.').map(Number);

	if (breaking) {
		if (major === 0) {
			minor += 1;
			patch = 0;
		} else {
			major += 1;
			minor = 0;
			patch = 0;
		}
	} else {
		patch += 1;
	}

	return `${major}.${minor}.${patch}`;
}

// commitKinds reports whether the commits since the tag hold a breaking change.
// A feat is not read here on purpose: a MINOR bump names a release the
// maintainer decided on, and only the tag of that release carries it.
function commitKinds(repo, tag) {
	let breaking = false;

	const subjects = git(repo, ['log', '--first-parent', '--format=%s', `${tag}..HEAD`]);
	if (subjects) {
		for (const subject of subjects.split(/\r?\n/)) {
			if (/^[A-Za-z]+(\([^\)]*\))?!/.test(subject)) {
				breaking = true;
			}
		}
	}

	const bodies = git(repo, ['log', '--first-parent', '--format=%b', `${tag}..HEAD`]);
	if (/BREAKING[ -]CHANGE/.test(bodies)) {
		breaking = true;
	}

	return { breaking };
}

export function computeVersion({ repo = root, env = process.env } = {}) {
	if (env.MIUNO_VERSION) {
		if (semver.test(env.MIUNO_VERSION)) return env.MIUNO_VERSION;
		console.error(
			`version: MIUNO_VERSION=${env.MIUNO_VERSION} is not a SemVer 2.0.0 version; the version of the checkout is used`,
		);
	}

	const head = git(repo, ['rev-parse', '--verify', 'HEAD']);
	if (!head) return '0.0.1-dev.0.gunknown';

	const hash = commitHash(repo);
	const suffix = dirty(repo);

	// The client carries the history of the upstream it was forked from, and
	// the commits of that history are not the commits of the client: the tag
	// of a release and the count after it are read along the first parent,
	// which is the line of the client. A `git describe` would count the
	// commits of the upstream as well, and the upstream subjects decide the
	// kind of a release.
	const tag = git(repo, ['describe', '--tags', '--match', 'v[0-9]*', '--abbrev=0']);
	if (!tag) return `0.0.1-dev.${firstParentCount(repo)}.g${hash}${suffix}`;

	const match = /^v(\d+\.\d+\.\d+)(-[0-9A-Za-z.-]+)?$/.exec(tag);
	if (!match) return `0.0.1-dev.${firstParentCount(repo)}.g${hash}${suffix}`;

	const [, base, pre = ''] = match;
	const count = firstParentCount(repo, `${tag}..HEAD`);

	// A clean build of the tag is the release itself.
	if (count === '0' && suffix === '') return `${base}${pre}`;

	// A build after a pre-release tag stays on the version of the candidate,
	// and names how far past the candidate it is:
	// rc.1 < rc.1.1 < rc.2 < the release.
	if (pre) return `${base}${pre}.${count}.g${hash}${suffix}`;

	const { breaking } = commitKinds(repo, tag);

	return `${nextVersion(base, breaking)}-dev.${count}.g${hash}${suffix}`;
}

// firstParentCount answers with the number of the commits of the line of the
// client, and with the number of all the commits when no range is named.
function firstParentCount(repo, range = 'HEAD') {
	return git(repo, ['rev-list', '--count', '--first-parent', range]) || '0';
}

export const version = computeVersion();
export default version;

// A person runs the script to read the version of the checkout, and the
// scripts of the release read the export.
if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
	console.log(version);
}
