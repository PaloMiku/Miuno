import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtemp, readFile, rm, symlink, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { generateDistributionMetadata } from './distribution-manifest.mjs';

test('metadata describes both Linux targets and checksums the delivered files', async () => {
	const directory = await mkdtemp(path.join(os.tmpdir(), 'miuno-distribution-'));
	try {
		const assets = new Map([
			['miuno-1.2.3-rc.1-linux-amd64', 'hello'],
			['miuno-1.2.3-rc.1-linux-arm64', 'arm64'],
			['miuno-1.2.3-rc.1-linux-amd64-full.tar.gz', 'amd64 bundle'],
			['miuno-1.2.3-rc.1-linux-arm64-full.tar.gz', 'arm64 bundle'],
			['miuno-1.2.3-rc.1-web-assets.tar.gz', 'web'],
			['config.example.yaml', 'db:\n  pass: replace-me\n'],
		]);
		for (const [name, body] of assets) {
			await writeFile(path.join(directory, name), body);
		}

		const manifest = await generateDistributionMetadata({
			directory,
			version: '1.2.3-rc.1',
			commit: 'a'.repeat(40),
			sourceDirty: true,
		});

		assert.deepEqual(manifest.platforms, ['linux/amd64', 'linux/arm64']);
		assert.equal(manifest.commit, 'a'.repeat(40));
		assert.equal(manifest.sourceDirty, true);
		assert.equal(manifest.artifacts.length, assets.size);
		assert.deepEqual(manifest.artifacts[0], {
			name: 'config.example.yaml',
			kind: 'deployment-template',
			platform: 'all',
			sizeBytes: Buffer.byteLength(assets.get('config.example.yaml')),
			sha256: createHash('sha256').update(assets.get('config.example.yaml')).digest('hex'),
		});
		assert.equal(
			manifest.artifacts.find((artifact) => artifact.name === 'miuno-1.2.3-rc.1-linux-amd64').sha256,
			'2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824',
		);

		const checksums = await readFile(path.join(directory, 'SHA256SUMS'), 'utf8');
		for (const [name, body] of assets) {
			const digest = createHash('sha256').update(body).digest('hex');
			assert.ok(checksums.includes(`${digest}  ${name}\n`), `missing checksum for ${name}`);
		}
		const manifestDigest = createHash('sha256')
			.update(await readFile(path.join(directory, 'manifest.json')))
			.digest('hex');
		assert.ok(checksums.includes(`${manifestDigest}  manifest.json\n`));
	} finally {
		await rm(directory, { recursive: true, force: true });
	}
});

test('metadata refuses abbreviated commit IDs and symlinked release files', async () => {
	const directory = await mkdtemp(path.join(os.tmpdir(), 'miuno-distribution-'));
	const target = path.join(directory, 'payload');
	try {
		await writeFile(target, 'payload');
		await symlink(target, path.join(directory, 'miuno-1.2.3-linux-amd64'));
		await assert.rejects(
			generateDistributionMetadata({ directory, version: '1.2.3', commit: 'a'.repeat(7), sourceDirty: false }),
			/40-character hexadecimal commit SHA/,
		);
		await assert.rejects(
			generateDistributionMetadata({ directory, version: '1.2.3', commit: 'a'.repeat(40), sourceDirty: false }),
			/distribution files must be regular files/,
		);
	} finally {
		await rm(directory, { recursive: true, force: true });
	}
});
