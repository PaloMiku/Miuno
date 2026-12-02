/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Flattens one or more summary.csv files written by summarize.sh into one
 * row per service, endpoint and arrival rate. The reported latency values
 * are the median of the measured repetitions; errors and timeouts are the
 * worst repetition, and dropped iterations are summed.
 */

import fs from 'node:fs';

const [outPath, ...inputPaths] = process.argv.slice(2);
if (!outPath || inputPaths.length === 0) {
  console.error('usage: aggregate-results.mjs OUT_CSV INPUT_CSV...');
  process.exit(2);
}

function parseCSV(text) {
  const rows = [];
  let row = [];
  let field = '';
  let quoted = false;

  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c === '"' && text[i + 1] === '"') {
        field += '"';
        i++;
      } else if (c === '"') {
        quoted = false;
      } else {
        field += c;
      }
    } else if (c === '"') {
      quoted = true;
    } else if (c === ',') {
      row.push(field);
      field = '';
    } else if (c === '\n') {
      row.push(field.replace(/\r$/, ''));
      if (row.some(value => value !== '')) rows.push(row);
      row = [];
      field = '';
    } else {
      field += c;
    }
  }

  if (field !== '' || row.length > 0) {
    row.push(field.replace(/\r$/, ''));
    if (row.some(value => value !== '')) rows.push(row);
  }
  return rows;
}

function median(values) {
  if (values.length === 0) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const middle = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 0
    ? (sorted[middle - 1] + sorted[middle]) / 2
    : sorted[middle];
}

function csv(value) {
  const text = String(value);
  return /[",\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

const required = [
  'service',
  'endpoint',
  'rate_rps',
  'requests',
  'avg_ms',
  'p50_ms',
  'p90_ms',
  'p95_ms',
  'p99_ms',
  'error_pct',
  'timeout_pct',
  'dropped_iterations',
];

const groups = new Map();
for (const path of inputPaths) {
  const [header, ...rows] = parseCSV(fs.readFileSync(path, 'utf8'));
  const index = Object.fromEntries(header.map((name, i) => [name, i]));
  for (const name of required) {
    if (index[name] === undefined) {
      throw new Error(`${path}: missing column ${name}`);
    }
  }

  for (const row of rows) {
    const service = row[index.service];
    const endpoint = row[index.endpoint];
    const rate = Number(row[index.rate_rps]);
    const key = `${service}\0${endpoint}\0${rate}`;
    let group = groups.get(key);
    if (!group) {
      group = {
        service,
        endpoint,
        rate,
        requests: 0,
        avg: [],
        p50: [],
        p90: [],
        p95: [],
        p99: [],
        error: 0,
        timeout: 0,
        dropped: 0,
        repetitions: 0,
      };
      groups.set(key, group);
    }
    group.repetitions++;
    group.requests += Number(row[index.requests]);
    group.avg.push(Number(row[index.avg_ms]));
    group.p50.push(Number(row[index.p50_ms]));
    group.p90.push(Number(row[index.p90_ms]));
    group.p95.push(Number(row[index.p95_ms]));
    group.p99.push(Number(row[index.p99_ms]));
    group.error = Math.max(group.error, Number(row[index.error_pct]));
    group.timeout = Math.max(group.timeout, Number(row[index.timeout_pct]));
    group.dropped += Number(row[index.dropped_iterations]);
  }
}

const header = [
  'service',
  'endpoint',
  'rate_rps',
  'repetitions',
  'requests',
  'avg_ms_median',
  'p50_ms_median',
  'p90_ms_median',
  'p95_ms_median',
  'p99_ms_median',
  'error_pct_max',
  'timeout_pct_max',
  'dropped_iterations_sum',
];

const rows = [...groups.values()]
  .sort((a, b) =>
    a.service.localeCompare(b.service) ||
    a.endpoint.localeCompare(b.endpoint) ||
    a.rate - b.rate)
  .map(group => [
    group.service,
    group.endpoint,
    group.rate,
    group.repetitions,
    group.requests,
    median(group.avg).toFixed(4),
    median(group.p50).toFixed(4),
    median(group.p90).toFixed(4),
    median(group.p95).toFixed(4),
    median(group.p99).toFixed(4),
    group.error.toFixed(4),
    group.timeout.toFixed(4),
    group.dropped,
  ]);

fs.writeFileSync(outPath, [header, ...rows].map(row => row.map(csv).join(',')).join('\n') + '\n');
console.log(`wrote ${rows.length} aggregated rows to ${outPath}`);
