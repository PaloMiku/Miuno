import { createHash } from 'node:crypto';
import { lstat, readdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const fullCommitPattern = /^[0-9a-f]{40}$/i;
const versionPattern = /^[0-9A-Za-z.+-]+$/;
const safeFilenamePattern = /^[A-Za-z0-9._+-]+$/;

function describeArtifact(name) {
	const fullBundle = name.match(/-linux-(amd64|arm64)-full\.tar\.gz$/);
	if (fullBundle) {
		return { kind: 'full-bundle', platform: `linux/${fullBundle[1]}` };
	}

	const coreBinary = name.match(/-linux-(amd64|arm64)$/);
	if (coreBinary) {
		return { kind: 'core-binary', platform: `linux/${coreBinary[1]}` };
	}

	if (/-web-assets\.tar\.gz$/.test(name)) {
		return { kind: 'web-assets', platform: 'all' };
	}
	if (/\.spdx\.json$/.test(name)) {
		return { kind: 'sbom', platform: 'all' };
	}
	if (/\.example\.(yaml|yml)$/.test(name) || /\.service$/.test(name)) {
		return { kind: 'deployment-template', platform: 'all' };
	}
	return { kind: 'supporting-file', platform: 'all' };
}

function sha256(bytes) {
	return createHash('sha256').update(bytes).digest('hex');
}

export async function generateDistributionMetadata({ directory, version, commit, sourceDirty }) {
	if (typeof directory !== 'string' || directory.length === 0) {
		throw new TypeError('distribution directory is required');
	}
	if (typeof version !== 'string' || !versionPattern.test(version)) {
		throw new TypeError('version must be a non-empty SemVer-compatible string');
	}
	if (typeof commit !== 'string' || !fullCommitPattern.test(commit)) {
		throw new TypeError('commit must be a 40-character hexadecimal commit SHA');
	}
	if (typeof sourceDirty !== 'boolean') {
		throw new TypeError('sourceDirty must be a boolean');
	}

	const assets = [];
	for (const entry of await readdir(directory, { withFileTypes: true })) {
		if (!safeFilenamePattern.test(entry.name)) {
			throw new Error(`unsafe distribution filename: ${entry.name}`);
		}
		if (!entry.isFile()) {
			throw new Error(`distribution files must be regular files; rejected ${entry.name}`);
		}
		if (entry.name === 'manifest.json' || entry.name === 'SHA256SUMS') {
			continue;
		}

		const bytes = await readFile(path.join(directory, entry.name));
		assets.push({
			name: entry.name,
			...describeArtifact(entry.name),
			sizeBytes: bytes.byteLength,
			sha256: sha256(bytes),
		});
	}
	assets.sort((a, b) => a.name.localeCompare(b.name, 'en'));

	const platforms = [...new Set(assets
		.filter((asset) => asset.kind === 'core-binary' || asset.kind === 'full-bundle')
		.map((asset) => asset.platform))].sort();
	if (platforms.some((platform) => platform !== 'linux/amd64' && platform !== 'linux/arm64')) {
		throw new Error('only linux/amd64 and linux/arm64 are official distribution targets');
	}

	const manifest = {
		schemaVersion: 1,
		project: 'Miuno',
		version,
		commit: commit.toLowerCase(),
		sourceDirty,
		platforms,
		artifacts: assets,
	};
	const manifestPath = path.join(directory, 'manifest.json');
	const checksumsPath = path.join(directory, 'SHA256SUMS');
	for (const metadataPath of [manifestPath, checksumsPath]) {
		try {
			const info = await lstat(metadataPath);
			if (!info.isFile() || info.isSymbolicLink()) {
				throw new Error(`metadata path must be a regular file: ${metadataPath}`);
			}
		} catch (error) {
			if (error.code !== 'ENOENT') throw error;
		}
	}
	await writeFile(manifestPath, `${JSON.stringify(manifest, null, 2)}\n`);

	const checksumAssets = [...assets.map((asset) => asset.name), 'manifest.json'].sort();
	const checksumLines = [];
	for (const name of checksumAssets) {
		const bytes = await readFile(path.join(directory, name));
		checksumLines.push(`${sha256(bytes)}  ${name}`);
	}
	await writeFile(checksumsPath, `${checksumLines.join('\n')}\n`);
	return manifest;
}

function parseArguments(argv) {
	const options = {};
	for (let index = 0; index < argv.length; index++) {
		const argument = argv[index];
		if (!['--directory', '--version', '--commit', '--source-dirty'].includes(argument)) {
			throw new Error(`unknown argument: ${argument}`);
		}
		const value = argv[index + 1];
		if (!value) throw new Error(`${argument} needs a value`);
		options[argument.slice(2).replaceAll('-', '')] = value;
		index++;
	}
	if (options.sourcedirty !== 'true' && options.sourcedirty !== 'false') {
		throw new Error('--source-dirty must be true or false');
	}
	return {
		directory: options.directory,
		version: options.version,
		commit: options.commit,
		sourceDirty: options.sourcedirty === 'true',
	};
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
	try {
		const manifest = await generateDistributionMetadata(parseArguments(process.argv.slice(2)));
		process.stdout.write(`wrote manifest.json and SHA256SUMS for ${manifest.artifacts.length} files\n`);
	} catch (error) {
		process.stderr.write(`distribution metadata: ${error.message}\n`);
		process.exitCode = 1;
	}
}
