/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * This script measures the raw RSA-SHA256 path used by the Node/OpenSSL
 * runtime. It is intentionally separate from the HTTP signature construction:
 * the Go BenchmarkSign includes that construction, while this script measures
 * the primitive that a fair raw comparison needs.
 */

import { generateKeyPairSync, sign, verify, constants } from 'node:crypto';
import { performance } from 'node:perf_hooks';

const payload = Buffer.from(
  '{"@context":"https://www.w3.org/ns/activitystreams","type":"Create","actor":"https://other.example/users/actor","object":{"type":"Note","content":"hello"}}',
);
const iterations = Number(process.env.ITERATIONS || 300);
const warmup = Number(process.env.WARMUP || 30);

const { privateKey, publicKey } = generateKeyPairSync('rsa', {
  modulusLength: 2048,
  publicExponent: 0x10001,
});

function timed(fn) {
  for (let i = 0; i < warmup; i++) fn();
  const samples = [];
  for (let i = 0; i < iterations; i++) {
    const start = performance.now();
    fn();
    samples.push((performance.now() - start) * 1000);
  }
  samples.sort((a, b) => a - b);
  const percentile = (p) => samples[Math.min(samples.length - 1, Math.floor(samples.length * p))];
  const total = samples.reduce((sum, value) => sum + value, 0);
  return {
    iterations,
    avg_us: total / samples.length,
    p50_us: percentile(0.5),
    p95_us: percentile(0.95),
    p99_us: percentile(0.99),
  };
}

const signResult = timed(() => sign('sha256', payload, {
  key: privateKey,
  padding: constants.RSA_PKCS1_PADDING,
}));
const signature = sign('sha256', payload, {
  key: privateKey,
  padding: constants.RSA_PKCS1_PADDING,
});
const verifyResult = timed(() => verify('sha256', payload, {
  key: publicKey,
  padding: constants.RSA_PKCS1_PADDING,
}, signature));

console.log(JSON.stringify({
  runtime: 'node',
  node: process.version,
  openssl: process.versions.openssl,
  key_bits: 2048,
  padding: 'RSA_PKCS1_PADDING',
  digest: 'sha256',
  sign: signResult,
  verify: verifyResult,
}, null, 2));
