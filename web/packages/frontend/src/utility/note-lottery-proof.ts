/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { fetchBeacon, quicknetClient } from 'drand-client';
import type { ChainClient } from 'drand-client';
import type { NoteLotteryProof } from '../../../../../sdk/typescript/src/miuno.js';

const PROTOCOL_VERSION = 'miuno-note-lottery-v1';
const QUICKNET_CHAIN_HASH = '52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971';
const QUICKNET_GENESIS = 1_692_803_367;
const QUICKNET_PERIOD = 3;
const BEACON_BUFFER_SECONDS = 60;
const encoder = new TextEncoder();

function concatBytes(...parts: Uint8Array[]): Uint8Array {
	const length = parts.reduce((sum, part) => sum + part.length, 0);
	const result = new Uint8Array(length);
	let offset = 0;
	for (const part of parts) {
		result.set(part, offset);
		offset += part.length;
	}
	return result;
}

function decodeHex(value: string): Uint8Array {
	if (!/^(?:[0-9a-f]{2})+$/i.test(value)) throw new Error('malformed hexadecimal value');
	return Uint8Array.from(value.match(/.{2}/g)!, byte => Number.parseInt(byte, 16));
}

function encodeHex(value: Uint8Array): string {
	return Array.from(value, byte => byte.toString(16).padStart(2, '0')).join('');
}

function u32be(value: number): Uint8Array {
	const bytes = new Uint8Array(4);
	new DataView(bytes.buffer).setUint32(0, value, false);
	return bytes;
}

function u64be(value: number): Uint8Array {
	const bytes = new Uint8Array(8);
	new DataView(bytes.buffer).setBigUint64(0, BigInt(value), false);
	return bytes;
}

function lengthPrefixed(value: Uint8Array): Uint8Array {
	if (value.length > 0xffff_ffff) throw new Error('value is too long');
	return concatBytes(u32be(value.length), value);
}

async function sha256(value: Uint8Array): Promise<Uint8Array> {
	const buffer = new Uint8Array(value).buffer as ArrayBuffer;
	return new Uint8Array(await globalThis.crypto.subtle.digest('SHA-256', buffer));
}

function timestamp(value: string): number {
	if (!/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(value)) {
		throw new Error('invalid RFC3339 timestamp');
	}
	const parsed = Date.parse(value);
	if (!Number.isFinite(parsed)) throw new Error('invalid RFC3339 timestamp');
	return parsed;
}

function validateShape(proof: NoteLotteryProof): void {
	if (proof.protocolVersion !== PROTOCOL_VERSION || proof.lotteryId === '' || proof.noteId === '') {
		throw new Error('unsupported lottery proof');
	}
	if (!Number.isSafeInteger(proof.round) || proof.round < 1 || !Number.isInteger(proof.winnerCount) || proof.winnerCount < 1 || proof.winnerCount > 1000) {
		throw new Error('invalid round or winner count');
	}
	if (proof.chainHash !== QUICKNET_CHAIN_HASH) throw new Error('unsupported drand chain');
	const endsAt = timestamp(proof.endsAt);
	if (timestamp(proof.frozenAt) < endsAt) throw new Error('participant list was frozen before the deadline');
	const deadlineSecond = Math.floor(endsAt / 1000) + BEACON_BUFFER_SECONDS;
	const expectedRound = deadlineSecond < QUICKNET_GENESIS
		? 1
		: Math.floor((deadlineSecond - QUICKNET_GENESIS) / QUICKNET_PERIOD) + 2;
	if (proof.round !== expectedRound) throw new Error('beacon round does not match the deadline');
	if (!Array.isArray(proof.participantIds) || !Array.isArray(proof.winners)) throw new Error('invalid participant or winner list');
	let previousID: string | null = null;
	for (const id of proof.participantIds) {
		if (!/^[A-Za-z0-9-]+$/.test(id) || (previousID !== null && id <= previousID)) {
			throw new Error('participant IDs are invalid, duplicated, or not in canonical order');
		}
		previousID = id;
	}
	for (const value of [proof.participantsHash, proof.seed, proof.seedCommit, proof.signature, proof.randomness]) decodeHex(value);
	if (decodeHex(proof.participantsHash).length !== 32 || decodeHex(proof.seed).length !== 32 ||
		decodeHex(proof.seedCommit).length !== 32 || decodeHex(proof.signature).length !== 48 ||
		decodeHex(proof.randomness).length !== 32) {
		throw new Error('proof contains a value with an invalid length');
	}
}

async function participantsDigest(ids: string[]): Promise<Uint8Array> {
	const encoded = ids.map(id => lengthPrefixed(encoder.encode(id)));
	return sha256(concatBytes(encoder.encode('miuno/note-lottery/participants/v1\0'), ...encoded));
}

async function drawWinners(proof: NoteLotteryProof, entropy: Uint8Array): Promise<string[]> {
	const scored = await Promise.all(proof.participantIds.map(async id => ({
		id,
		score: encodeHex(await sha256(concatBytes(
			encoder.encode('miuno/note-lottery/score/v1\0'),
			entropy,
			lengthPrefixed(encoder.encode(id)),
		))),
	})));
	scored.sort((left, right) => left.score < right.score ? -1 : left.score > right.score ? 1 : left.id < right.id ? -1 : left.id > right.id ? 1 : 0);
	return scored.slice(0, Math.min(proof.winnerCount, scored.length)).map(item => item.id);
}

/** Verify the pinned beacon signature and recompute every field that determines the draw. */
export async function verifyNoteLotteryProof(proof: NoteLotteryProof, client: ChainClient = quicknetClient()): Promise<void> {
	validateShape(proof);
	if (client.options.disableBeaconVerification) throw new Error('drand signature verification is disabled');

	const participantHash = await participantsDigest(proof.participantIds);
	if (encodeHex(participantHash) !== proof.participantsHash) throw new Error('participant hash does not match');

	const seed = decodeHex(proof.seed);
	const seedCommitment = await sha256(concatBytes(encoder.encode('miuno/note-lottery/seed/v1\0'), seed));
	if (encodeHex(seedCommitment) !== proof.seedCommit) throw new Error('seed commitment does not match');

	const beacon = await fetchBeacon(client, proof.round);
	if (beacon.round !== proof.round || beacon.signature.toLowerCase() !== proof.signature || beacon.randomness.toLowerCase() !== proof.randomness) {
		throw new Error('drand beacon does not match the published proof');
	}
	if (encodeHex(await sha256(decodeHex(beacon.signature))) !== proof.randomness) throw new Error('drand randomness does not match the signature');

	const entropy = await sha256(concatBytes(
		encoder.encode('miuno/note-lottery/entropy/v1\0'),
		lengthPrefixed(encoder.encode(proof.lotteryId)),
		u64be(proof.round),
		participantHash,
		seed,
		decodeHex(proof.randomness),
	));
	const winners = await drawWinners(proof, entropy);
	if (winners.length !== proof.winners.length || winners.some((winner, index) => winner !== proof.winners[index])) {
		throw new Error('winner list does not match the published proof');
	}
}
