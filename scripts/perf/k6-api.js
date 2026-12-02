/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import http from 'k6/http';
import { check } from 'k6';
import { Rate } from 'k6/metrics';

const endpoint = __ENV.ENDPOINT;
const baseURL = (__ENV.BASE_URL || '').replace(/\/$/, '');
const tokens = (__ENV.TOKENS || __ENV.TOKEN || '')
  .split(',')
  .map(token => token.trim())
  .filter(Boolean);
const rate = Number(__ENV.RATE || 1);
const duration = __ENV.DURATION || '30s';
const runOffset = Number(__ENV.RUN_OFFSET || 0);
const targetUserID = __ENV.TARGET_USER_ID || '';
const reactionNoteIDs = (__ENV.REACTION_NOTE_IDS || __ENV.TARGET_NOTE_IDS || __ENV.TARGET_NOTE_ID || '')
  .split(',')
  .filter(Boolean);
const expectedStatus = endpoint === 'notes/reactions/create' ? [200, 204] : [200];
const failed = new Rate('failed_requests');
const timedOut = new Rate('timeout_requests');

const endpoints = {
  'notes/timeline': () => ({
    method: 'POST',
    path: '/api/notes/timeline',
    body: JSON.stringify({ limit: 20 }),
  }),
  'notes/local-timeline': () => ({
    method: 'POST',
    path: '/api/notes/local-timeline',
    body: JSON.stringify({ limit: 20 }),
  }),
  'users/notes': () => ({
    method: 'POST',
    path: '/api/users/notes',
    body: JSON.stringify({ userId: targetUserID, limit: 20 }),
  }),
  'users/show': () => ({
    method: 'POST',
    path: '/api/users/show',
    body: JSON.stringify({ userId: targetUserID }),
  }),
  'notes/create': () => ({
    method: 'POST',
    path: '/api/notes/create',
    body: JSON.stringify({
      text: `k6 performance note ${__VU}/${__ITER} ${Date.now()}`,
      visibility: 'public',
    }),
  }),
  'notes/reactions/create': () => ({
    method: 'POST',
    path: '/api/notes/reactions/create',
    body: JSON.stringify({
      noteId: reactionNoteIDs[(__ITER + runOffset * 10) % Math.max(1, reactionNoteIDs.length)],
      reaction: '👍',
    }),
  }),
};

const scenario = endpoints[endpoint];
if (!scenario) {
  throw new Error(`unknown ENDPOINT: ${endpoint}`);
}
if (!baseURL || tokens.length === 0) {
  throw new Error('BASE_URL and TOKEN or TOKENS are required');
}
if ((endpoint === 'users/notes' || endpoint === 'users/show') && !targetUserID) {
  throw new Error('TARGET_USER_ID is required for this endpoint');
}
if (endpoint === 'notes/reactions/create' && reactionNoteIDs.length === 0) {
  throw new Error('REACTION_NOTE_IDS or TARGET_NOTE_IDS is required for this endpoint');
}

const preAllocatedVUs = Math.min(
  tokens.length,
  Number(__ENV.PREALLOCATED_VUS || Math.max(10, Math.ceil(rate * 4))),
);
const maxVUs = Math.min(
  tokens.length,
  Number(__ENV.MAX_VUS || Math.max(50, Math.ceil(rate * 20))),
);

export const options = {
  discardResponseBodies: false,
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'],
  scenarios: {
    steady: {
      executor: 'constant-arrival-rate',
      rate,
      timeUnit: '1s',
      duration,
      preAllocatedVUs,
      maxVUs,
      gracefulStop: '10s',
      tags: {
        service: __ENV.SERVICE || 'unknown',
        endpoint,
      },
    },
  },
  thresholds: {
    failed_requests: ['rate<0.5'],
    timeout_requests: ['rate<0.5'],
  },
};

export default function () {
  // A token identifies a user, and the writer pool is large enough that a
  // test has several independent rate-limit windows and reaction keys. VUs
  // stay within the pool because MAX_VUS is capped below its size in the
  // run script.
  const token = tokens[(Math.max(1, __VU) - 1) % tokens.length];
  const request = scenario();
  const response = http.request(request.method, `${baseURL}${request.path}`, request.body, {
    headers: {
      Authorization: `Bearer ${token}`,
      'Content-Type': 'application/json',
      'User-Agent': 'miuno-performance-baseline/1.0',
    },
    tags: { endpoint },
    timeout: '10s',
  });

  const statusOK = expectedStatus.includes(response.status);
  const isTimeout = response.error_code === 1050 || response.status === 0;
  timedOut.add(isTimeout, { endpoint });

  let bodyOK = true;
  if (statusOK && response.body) {
    if (endpoint === 'notes/timeline' || endpoint === 'notes/local-timeline' ||
        endpoint === 'users/notes') {
      const items = response.json();
      bodyOK = Array.isArray(items) && items.length > 0;
    } else if (endpoint === 'users/show') {
      bodyOK = response.json('id') === targetUserID;
    } else if (endpoint === 'notes/create') {
      bodyOK = typeof response.json('createdNote.id') === 'string';
    }
  }

  const ok = check(response, {
    [`${endpoint} status`]: () => statusOK,
    [`${endpoint} body`]: () => bodyOK,
  });
  failed.add(!ok, { endpoint });
}
