/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

const pad = (value: number, length = 2): string => String(value).padStart(length, '0');

const toDate = (value: string | number | Date): Date | null => {
	const date = value instanceof Date ? value : new Date(value);
	return Number.isNaN(date.getTime()) ? null : date;
};

export const formatDate = (
	value: string | number | Date,
	separator: '/' | '-' = '-',
): string | null => {
	const date = toDate(value);
	if (!date) {
		return null;
	}
	return [pad(date.getFullYear(), 4), pad(date.getMonth() + 1), pad(date.getDate())].join(separator);
};

export const monthKey = (value: string | number | Date): string | null => {
	const date = toDate(value);
	return date ? `${date.getFullYear()}-${pad(date.getMonth() + 1)}` : null;
};

/** Token 数量缩写：800、12.3k、1.5M */
export const formatTokenCount = (value: number): string => {
	if (!Number.isFinite(value) || value <= 0) {
		return '0';
	}
	if (value < 1000) {
		return String(Math.round(value));
	}
	if (value < 1_000_000) {
		return `${Number((value / 1000).toFixed(1))}k`;
	}
	return `${Number((value / 1_000_000).toFixed(2))}M`;
};
