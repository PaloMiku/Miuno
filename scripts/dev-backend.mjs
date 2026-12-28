#!/usr/bin/env node
/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// @ts-check
/**
 * The backend of the instance, rebuilt and restarted when its sources change.
 *
 * The client is rebuilt module by module while the page is open, but the
 * port is a binary: a change to it is visible only after a build and a
 * restart. This script watches the sources of the port, builds the binary
 * into a file beside the running one, and restarts the process when the
 * build passes. A build that fails prints the errors of the compiler and
 * leaves the running backend alone, so a half-written function does not cost
 * the session. A backend that exits on its own is started again with backoff,
 * so a transient startup failure does not end the development loop.
 *
 * The script owns no dependency beyond Node, which the development loop
 * already needs for the proxy and Vite.
 *
 * The watch roots are the ones the binary is built from: cmd/, internal/,
 * migrations/, schema/ and sql/. The client of the instance lives under
 * web/, which the backend serves but does not compile, so it is not
 * watched; Vite owns it.
 *
 * Usage:
 *   node scripts/dev-backend.mjs --dir <backend> --bin <.local/dev/miuno> [--config <path>]
 *
 * The binary has to be built before the script starts (scripts/frontend-dev.sh
 * builds it, so that a broken build stops the loop before any process starts).
 *
 * Exit codes:
 *   0 = stopped by SIGINT or SIGTERM
 *   1 = the script cannot do its work (no binary, no directory, no watcher)
 */

import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, renameSync, unlinkSync, watch } from 'node:fs';
import { dirname, resolve } from 'node:path';

const WATCH_ROOTS = ['cmd', 'internal', 'migrations', 'schema', 'sql'];
const WATCH_SUFFIXES = ['.go', '.sql'];
const IGNORED = ['/frontend/', '/web/', '/deploy-artifacts/', '/scratch/', '/.local/', '/.git/', '/node_modules/', '/_frontend_dist_/', '/files/', '/data/'];
const DEBOUNCE_MS = 350;
const STOP_TIMEOUT_MS = 5000;
const RESTART_MIN_MS = 1000;
const RESTART_MAX_MS = 10000;

/** @param {string} message */
function fail(message) {
	process.stderr.write(`dev-backend: ${message}\n`);
	process.exit(1);
}

function usage() {
	return 'usage: node scripts/dev-backend.mjs --dir <backend> --bin <path> [--config <path>]';
}

/**
 * @param {string[]} argv
 * @returns {{ dir: string, bin: string, config: string }}
 */
function parseArgs(argv) {
	/** @type {Record<string, string>} */
	const values = {};
	for (let index = 0; index < argv.length; index += 1) {
		const name = argv[index];
		if (name === '--dir' || name === '--bin' || name === '--config') {
			const value = argv[index + 1];
			if (value === undefined) fail(`${name} needs a value\n${usage()}`);
			values[name.slice(2)] = value;
			index += 1;
			continue;
		}
		fail(`unknown argument ${name}\n${usage()}`);
	}

	if (values.dir === undefined || values.bin === undefined) fail(usage());

	return {
		dir: resolve(values.dir),
		bin: resolve(values.bin),
		config: values.config === undefined ? '' : resolve(values.config),
	};
}

/** @param {string} message */
function log(message) {
	const stamp = new Date().toTimeString().slice(0, 8);
	process.stdout.write(`watch ${stamp} ${message}\n`);
}

const options = parseArgs(process.argv.slice(2));

if (!existsSync(options.dir)) fail(`the backend directory is not there: ${options.dir}`);
if (!existsSync(options.bin)) {
	fail(`the backend is not built: ${options.bin}\n  build it with: OUT=${options.bin} bash scripts/build.sh`);
}

const nextBin = `${options.bin}.next`;
mkdirSync(dirname(options.bin), { recursive: true });

/** @type {import('node:child_process').ChildProcess | null} */
let backend = null;
/**
 * The children this script stops itself. Their exit is a restart or a
 * shutdown, not a backend that died on its own, so it is not reported as one.
 *
 * @type {WeakSet<import('node:child_process').ChildProcess>}
 */
const stoppedOnPurpose = new WeakSet();
/** @type {ReturnType<typeof setTimeout> | null} */
let pending = null;
let rebuilding = false;
let dirty = false;
let stopping = false;
/** @type {ReturnType<typeof setTimeout> | null} */
let restartTimer = null;
let restartDelay = RESTART_MIN_MS;
let startedAt = 0;

function childArgs() {
	return options.config === '' ? [] : ['-config', options.config];
}

function clearRestartTimer() {
	if (restartTimer !== null) {
		clearTimeout(restartTimer);
		restartTimer = null;
	}
}

function scheduleRestart() {
	if (stopping || restartTimer !== null) return;
	const delay = restartDelay;
	restartDelay = Math.min(restartDelay * 2, RESTART_MAX_MS);
	log(`the backend is not running; starting it again in ${delay}ms`);
	restartTimer = setTimeout(() => {
		restartTimer = null;
		if (stopping || backend !== null) return;
		startBackend();
	}, delay);
}

function startBackend() {
	clearRestartTimer();
	const child = spawn(options.bin, childArgs(), {
		cwd: options.dir,
		stdio: 'inherit',
	});
	backend = child;
	startedAt = Date.now();

	child.on('error', (error) => {
		log(`the backend cannot start: ${error.message}`);
	});
	child.on('exit', (code, signal) => {
		if (stoppedOnPurpose.has(child)) return;
		if (backend === child) backend = null;
		const how = signal === null ? `code ${code}` : `signal ${signal}`;
		log(`the backend stopped (${how})`);
		if (Date.now() - startedAt >= 5000) restartDelay = RESTART_MIN_MS;
		scheduleRestart();
	});
	log(`the backend is running (pid ${child.pid === undefined ? '?' : child.pid})`);
}

/**
 * @param {import('node:child_process').ChildProcess} child
 * @returns {Promise<void>}
 */
function waitForExit(child) {
	if (child.exitCode !== null || child.signalCode !== null) return Promise.resolve();
	return new Promise((done) => {
		const timer = setTimeout(() => {
			log('the backend does not stop; killing it');
			child.kill('SIGKILL');
		}, STOP_TIMEOUT_MS);
		child.once('exit', () => {
			clearTimeout(timer);
			done();
		});
	});
}

async function stopBackend() {
	clearRestartTimer();
	if (backend === null) return;
	const child = backend;
	backend = null;
	stoppedOnPurpose.add(child);
	child.kill('SIGTERM');
	await waitForExit(child);
}

/**
 * Builds the binary beside the running one, so that a failed build leaves the
 * running file untouched, and the swap is one rename.
 *
 * @returns {Promise<boolean>}
 */
function build() {
	return new Promise((done) => {
		const started = Date.now();
		const child = spawn('bash', [resolve(options.dir, 'scripts/build.sh')], {
			cwd: options.dir,
			env: { ...process.env, OUT: nextBin },
			stdio: ['ignore', 'inherit', 'inherit'],
		});
		child.on('error', (error) => {
			log(`the compiler cannot start: ${error.message}`);
			done(false);
		});
		child.on('exit', (code) => {
			const seconds = ((Date.now() - started) / 1000).toFixed(1);
			if (code !== 0) {
				log(`the build failed after ${seconds}s; the running backend is the last one that compiled`);
				done(false);
				return;
			}
			try {
				renameSync(nextBin, options.bin);
			} catch (error) {
				const reason = error instanceof Error ? error.message : String(error);
				log(`the new binary cannot replace the old one: ${reason}`);
				done(false);
				return;
			}
			log(`the build passed in ${seconds}s`);
			done(true);
		});
	});
}

async function rebuild() {
	if (rebuilding) {
		dirty = true;
		return;
	}
	rebuilding = true;
	try {
		do {
			dirty = false;
			const built = await build();
			if (built) {
				await stopBackend();
				if (stopping) return;
				startBackend();
			}
		} while (dirty);
	} finally {
		rebuilding = false;
		if (existsSync(nextBin)) unlinkSync(nextBin);
	}
}

function schedule() {
	if (pending !== null) clearTimeout(pending);
	pending = setTimeout(() => {
		pending = null;
		void rebuild();
	}, DEBOUNCE_MS);
}

/** @param {string | null} changed */
function isSource(changed) {
	if (changed === null) return false;
	const path = changed.replaceAll('\\', '/');
	if (IGNORED.some((part) => `/${path}`.includes(part))) return false;
	if (path === 'go.mod' || path === 'go.sum') return true;
	return WATCH_SUFFIXES.some((suffix) => path.endsWith(suffix));
}

/** @type {import('node:fs').FSWatcher[]} */
const watchers = [];

for (const root of WATCH_ROOTS) {
	const directory = resolve(options.dir, root);
	if (!existsSync(directory)) continue;
	try {
		watchers.push(watch(directory, { recursive: true }, (_event, changed) => {
			if (isSource(changed)) schedule();
		}));
	} catch (error) {
		const reason = error instanceof Error ? error.message : String(error);
		fail(`the sources under ${directory} cannot be watched: ${reason}`);
	}
}

watchers.push(watch(options.dir, { recursive: false }, (_event, changed) => {
	if (changed === 'go.mod' || changed === 'go.sum') schedule();
}));

if (watchers.length === 0) fail(`no source directory to watch under ${options.dir}`);

for (const signal of ['SIGINT', 'SIGTERM']) {
	process.on(signal, () => {
		if (stopping) return;
		stopping = true;
		clearRestartTimer();
		for (const watcher of watchers) watcher.close();
		if (pending !== null) clearTimeout(pending);
		void stopBackend().then(() => {
			if (existsSync(nextBin)) unlinkSync(nextBin);
			process.exit(0);
		});
	});
}

log(`watching ${WATCH_ROOTS.join(', ')} under ${options.dir}`);
startBackend();
