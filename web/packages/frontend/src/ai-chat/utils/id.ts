/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

const randomFallbackId = () => {
	const bytes = crypto.getRandomValues(new Uint8Array(16));
	return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
};

export const createId = () =>
	typeof crypto.randomUUID === 'function'
		? crypto.randomUUID()
		: randomFallbackId();
