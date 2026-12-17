/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import http from 'k6/http';
import { check } from 'k6';
import { Rate } from 'k6/metrics';

const endpoint = __ENV.ENDPOINT || '';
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
const deepCursorID = __ENV.DEEP_CURSOR_ID || '';
const deepCursorMs = Number(__ENV.DEEP_CURSOR_MS || 0);
const homeCursorID = __ENV.HOME_CURSOR_ID || deepCursorID;
const homeCursorMs = Number(__ENV.HOME_CURSOR_MS || deepCursorMs || 0);
const datasetCursorID = __ENV.DATASET_CURSOR_ID || __ENV.DEEP_CURSOR_ID || '';
const datasetCursorMs = Number(__ENV.DATASET_CURSOR_MS || deepCursorMs || 0);
const searchQuery = __ENV.SEARCH_QUERY || 'performance';
const allowEmpty = __ENV.ALLOW_EMPTY === '1';
const guest = endpoint.endsWith('-guest');
const failed = new Rate('failed_requests');
const timedOut = new Rate('timeout_requests');

function request(path, body, options = {}) {
  return {
    method: 'POST',
    path,
    body: JSON.stringify(body),
    expected: options.expected || [200],
    bodyKind: options.bodyKind || 'array',
  };
}

function writeRequest(path, body) {
  return request(path, body, { expected: [200, 204], bodyKind: 'none' });
}

function reactionNoteID() {
  const index = (__ITER + runOffset * 10) % Math.max(1, reactionNoteIDs.length);
  return reactionNoteIDs[index];
}

const scenarios = {
  'notes/timeline': () => [
    request('/api/notes/timeline', { limit: 20 }),
  ],
  'notes/timeline-deep': () => [
    request('/api/notes/timeline', { limit: 20, untilId: homeCursorID }),
  ],
  'notes/timeline-since': () => [
    request('/api/notes/timeline', { limit: 20, sinceId: homeCursorID }),
  ],
  'notes/timeline-date': () => [
    request('/api/notes/timeline', { limit: 20, untilDate: homeCursorMs }),
  ],
  'notes/timeline-files': () => [
    request('/api/notes/timeline', { limit: 20, withFiles: true }),
  ],
  'notes/local-timeline': () => [
    request('/api/notes/local-timeline', { limit: 20 }),
  ],
  'notes/local-timeline-deep': () => [
    request('/api/notes/local-timeline', { limit: 20, untilId: datasetCursorID }),
  ],
  'notes/local-timeline-files': () => [
    request('/api/notes/local-timeline', { limit: 20, withFiles: true }),
  ],
  'notes/local-timeline-guest': () => [
    request('/api/notes/local-timeline', { limit: 20 }),
  ],
  'notes/global-timeline': () => [
    request('/api/notes/global-timeline', { limit: 20 }),
  ],
  'notes/global-timeline-deep': () => [
    request('/api/notes/global-timeline', { limit: 20, untilId: datasetCursorID }),
  ],
  'notes/global-timeline-files': () => [
    request('/api/notes/global-timeline', { limit: 20, withFiles: true }),
  ],
  'notes/global-timeline-guest': () => [
    request('/api/notes/global-timeline', { limit: 20 }),
  ],
  'notes/hybrid-timeline': () => [
    request('/api/notes/hybrid-timeline', { limit: 20 }),
  ],
  'users/notes': () => [
    request('/api/users/notes', { userId: targetUserID, limit: 20 }),
  ],
  'users/notes-deep': () => [
    request('/api/users/notes', { userId: targetUserID, limit: 20, untilId: deepCursorID }),
  ],
  'users/notes-since': () => [
    request('/api/users/notes', { userId: targetUserID, limit: 20, sinceId: deepCursorID }),
  ],
  'users/notes-files': () => [
    request('/api/users/notes', { userId: targetUserID, limit: 20, withFiles: true }),
  ],
  'users/notes-guest': () => [
    request('/api/users/notes', { userId: targetUserID, limit: 20 }),
  ],
  'users/show': () => [
    request('/api/users/show', { userId: targetUserID }, { bodyKind: 'user' }),
  ],
  'notes/search': () => [
    request('/api/notes/search', { query: searchQuery, limit: 20 }),
  ],
  'notes/search-user': () => [
    request('/api/notes/search', { query: searchQuery, userId: targetUserID, limit: 20 }),
  ],
  'notes/search-until': () => [
    request('/api/notes/search', { query: searchQuery, untilId: datasetCursorID, limit: 20 }),
  ],
  'notes/search-guest': () => [
    request('/api/notes/search', { query: searchQuery, limit: 20 }),
  ],
  'notes/create': () => [
    request('/api/notes/create', {
      text: `k6 performance note ${__VU}/${__ITER} ${Date.now()}`,
      visibility: 'public',
    }, { bodyKind: 'createdNote' }),
  ],
  'notes/reactions/create': () => [
    writeRequest('/api/notes/reactions/create', {
      noteId: reactionNoteID(),
      reaction: '👍',
    }),
  ],
  'notes/reactions/replace': () => [
    writeRequest('/api/notes/reactions/create', {
      noteId: reactionNoteID(),
      reaction: '❤',
    }),
    writeRequest('/api/notes/reactions/create', {
      noteId: reactionNoteID(),
      reaction: '😆',
    }),
  ],
  'notes/reactions/delete': () => [
    writeRequest('/api/notes/reactions/create', {
      noteId: reactionNoteID(),
      reaction: '🎉',
    }),
    writeRequest('/api/notes/reactions/delete', {
      noteId: reactionNoteID(),
    }),
  ],
};

const scenario = scenarios[endpoint];
if (!scenario) {
  throw new Error(`unknown ENDPOINT: ${endpoint}`);
}
if (!baseURL) {
  throw new Error('BASE_URL is required');
}
if (!guest && tokens.length === 0) {
  throw new Error('TOKEN or TOKENS is required for authenticated endpoints');
}

const userEndpoints = new Set([
  'users/notes',
  'users/notes-deep',
  'users/notes-since',
  'users/notes-files',
  'users/notes-guest',
  'users/show',
  'notes/search-user',
]);
if (userEndpoints.has(endpoint) && !targetUserID) {
  throw new Error(`TARGET_USER_ID is required for ${endpoint}`);
}

const homeCursorEndpoints = new Set([
  'notes/timeline-deep',
  'notes/timeline-since',
  'notes/timeline-date',
]);
if (homeCursorEndpoints.has(endpoint) && !homeCursorID && endpoint !== 'notes/timeline-date') {
  throw new Error(`HOME_CURSOR_ID or DEEP_CURSOR_ID is required for ${endpoint}`);
}
if (endpoint === 'notes/timeline-date' && !(homeCursorMs > 0)) {
  throw new Error('HOME_CURSOR_MS or DEEP_CURSOR_MS is required for notes/timeline-date');
}

const deepCursorEndpoints = new Set([
  'users/notes-deep',
  'users/notes-since',
]);
if (deepCursorEndpoints.has(endpoint) && !deepCursorID) {
  throw new Error(`DEEP_CURSOR_ID is required for ${endpoint}`);
}

const datasetCursorEndpoints = new Set([
  'notes/search-until',
  'notes/local-timeline-deep',
  'notes/global-timeline-deep',
]);
if (datasetCursorEndpoints.has(endpoint) && !datasetCursorID) {
  throw new Error(`DATASET_CURSOR_ID or DEEP_CURSOR_ID is required for ${endpoint}`);
}
if (endpoint.startsWith('notes/reactions/') && reactionNoteIDs.length === 0) {
  throw new Error(`REACTION_NOTE_IDS or TARGET_NOTE_IDS is required for ${endpoint}`);
}

const defaultPreallocatedVUs = Math.max(10, Math.ceil(rate * 4));
const defaultMaxVUs = Math.max(50, Math.ceil(rate * 20));
let preAllocatedVUs = Number(__ENV.PREALLOCATED_VUS || defaultPreallocatedVUs);
let maxVUs = Number(__ENV.MAX_VUS || defaultMaxVUs);
if (tokens.length > 0) {
  preAllocatedVUs = Math.min(preAllocatedVUs, tokens.length);
  maxVUs = Math.min(maxVUs, tokens.length);
}
preAllocatedVUs = Math.max(1, preAllocatedVUs);
maxVUs = Math.max(preAllocatedVUs, maxVUs);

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

function bodyIsValid(kind, response) {
  if (kind === 'none') {
    return true;
  }
  if (!response.body) {
    return false;
  }
  if (kind === 'array') {
    const items = response.json();
    return Array.isArray(items) && (allowEmpty || items.length > 0);
  }
  if (kind === 'user') {
    return response.json('id') === targetUserID;
  }
  if (kind === 'createdNote') {
    return typeof response.json('createdNote.id') === 'string';
  }
  return false;
}

export default function () {
  // A token identifies a user, and the writer pool is large enough that a
  // test has several independent rate-limit windows and reaction keys. VUs
  // stay within the pool because MAX_VUS is capped below its size in the
  // run script. Guest scenarios send no Authorization header.
  const token = tokens.length > 0 ? tokens[(Math.max(1, __VU) - 1) % tokens.length] : '';
  const requests = scenario();
  const headers = {
    'Content-Type': 'application/json',
    'User-Agent': 'miuno-performance-baseline/1.0',
  };
  if (!guest && token) {
    headers.Authorization = `Bearer ${token}`;
  }

  let ok = true;
  let anyTimeout = false;
  for (let index = 0; index < requests.length; index++) {
    const current = requests[index];
    const response = http.request(current.method, `${baseURL}${current.path}`, current.body, {
      headers,
      tags: {
        endpoint,
        step: requests.length > 1 ? String(index + 1) : 'request',
      },
      timeout: '10s',
    });

    const statusOK = current.expected.includes(response.status);
    const isTimeout = response.error_code === 1050 || response.status === 0;
    if (isTimeout) {
      anyTimeout = true;
    }
    const bodyOK = statusOK ? bodyIsValid(current.bodyKind, response) : true;
    const stepOK = check(response, {
      [`${endpoint} status`]: () => statusOK,
      [`${endpoint} body`]: () => bodyOK,
    });
    if (!stepOK || !bodyOK) {
      ok = false;
    }
  }

  timedOut.add(anyTimeout ? 1 : 0, { endpoint });
  failed.add(ok ? 0 : 1, { endpoint });
}
