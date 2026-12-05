/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import type { ChainClient, ChainInfo, RandomnessBeacon } from 'drand-client';
import type { NoteLotteryProof } from '../../../../../sdk/typescript/src/miuno.js';
import { verifyNoteLotteryProof } from './note-lottery-proof.js';

const fixture = JSON.parse(await readFile(new URL('../../../../../testdata/note-lottery/proof-v1.json', import.meta.url), 'utf8')) as NoteLotteryProof;
const chainInfo: ChainInfo = {
	public_key: '83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a',
	period: 3,
	genesis_time: 1692803367,
	hash: fixture.chainHash,
	groupHash: 'f477d5c89f21a17c863a7f937c6a6d15859414d2be09cd448d4279af331c5d3e',
	schemeID: 'bls-unchained-g1-rfc9380',
	metadata: { beaconID: 'quicknet' },
};

function localClient(proof: NoteLotteryProof = fixture, disableBeaconVerification = false): ChainClient {
	const beacon = {
		round: proof.round,
		signature: proof.signature,
		randomness: proof.randomness,
	} as RandomnessBeacon;
	return {
		options: {
			disableBeaconVerification,
			noCache: false,
			chainVerificationParams: { chainHash: fixture.chainHash, publicKey: chainInfo.public_key },
		},
		latest: async () => beacon,
		get: async round => ({ ...beacon, round }) as RandomnessBeacon,
		chain: () => ({ baseUrl: 'https://api.drand.sh', info: async () => chainInfo }),
	};
}

test('browser verifier accepts the shared proof after verifying its Quicknet signature', async () => {
	await verifyNoteLotteryProof(fixture, localClient());
});

test('browser verifier rejects altered commitments, results, rounds, and signatures', async () => {
	const changedParticipants = structuredClone(fixture);
	changedParticipants.participantIds.reverse();
	await assert.rejects(verifyNoteLotteryProof(changedParticipants, localClient()), /canonical order/);

	const changedCommitment = structuredClone(fixture);
	changedCommitment.seedCommit = '00'.repeat(32);
	await assert.rejects(verifyNoteLotteryProof(changedCommitment, localClient()), /seed commitment/);

	const changedWinner = structuredClone(fixture);
	changedWinner.winners[0] = 'user-b';
	await assert.rejects(verifyNoteLotteryProof(changedWinner, localClient()), /winner list/);

	const changedRound = structuredClone(fixture);
	changedRound.round++;
	await assert.rejects(verifyNoteLotteryProof(changedRound, localClient()), /does not match the deadline/);

	const changedSignature = structuredClone(fixture);
	changedSignature.signature = `${changedSignature.signature[0] === '0' ? '1' : '0'}${changedSignature.signature.slice(1)}`;
	changedSignature.randomness = Buffer.from(await crypto.subtle.digest('SHA-256', Buffer.from(changedSignature.signature, 'hex'))).toString('hex');
	await assert.rejects(verifyNoteLotteryProof(changedSignature, localClient(changedSignature)), /invalid point|not valid|randomness/);
});

test('browser verifier refuses a client configured to skip beacon signatures', async () => {
	await assert.rejects(verifyNoteLotteryProof(fixture, localClient(fixture, true)), /disabled/);
});
