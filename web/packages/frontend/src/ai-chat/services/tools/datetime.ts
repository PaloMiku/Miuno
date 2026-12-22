/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ClientToolDefinition } from '../providers/types.js';
import { getLocale } from '../../i18n/index.js';

const TOOL_NAME = 'get_current_datetime';

export const DATETIME_TOOLS: ClientToolDefinition[] = [
	{
		name: TOOL_NAME,
		description:
			'获取当前的日期与时间，包括日期、时间、星期、时区和 UTC 时间戳。用户询问现在几点、今天日期、星期几，或需要按时间作判断时调用；传入 timezone 可查看指定时区的当地时间。',
		input_schema: {
			type: 'object',
			properties: {
				timezone: {
					type: 'string',
					description: 'IANA 时区名称，例如 Asia/Shanghai、America/New_York；省略时使用设备本地时区',
				},
			},
			additionalProperties: false,
		},
	},
];

const isRecord = (value: unknown): value is Record<string, unknown> =>
	value !== null && typeof value === 'object' && !Array.isArray(value);

const defaultTimeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

const resolveTimeZone = (raw: unknown): string | null => {
	const candidate = typeof raw === 'string' ? raw.trim() : '';
	const timeZone = candidate || defaultTimeZone();
	try {
		new Intl.DateTimeFormat('en-US', { timeZone });
		return timeZone;
	} catch {
		return null;
	}
};

const zonedParts = (date: Date, timeZone: string) => {
	const formatter = new Intl.DateTimeFormat('en-US', {
		timeZone,
		calendar: 'gregory',
		numberingSystem: 'latn',
		hourCycle: 'h23',
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit',
		timeZoneName: 'longOffset',
	});
	const parts: Record<string, string> = {};
	for (const part of formatter.formatToParts(date)) {
		if (part.type !== 'literal') {
			parts[part.type] = part.value;
		}
	}
	return {
		date: `${parts.year}-${parts.month}-${parts.day}`,
		time: `${parts.hour}:${parts.minute}:${parts.second}`,
		offset: (parts.timeZoneName ?? '').replace('GMT', '') || '+00:00',
	};
};

const formatLocalized = (date: Date, timeZone: string) =>
	new Intl.DateTimeFormat(getLocale(), {
		timeZone,
		dateStyle: 'full',
		timeStyle: 'long',
	}).format(date);

export const executeDatetimeTool = async (
	name: string,
	input: unknown,
): Promise<{ content: string; isError?: boolean }> => {
	if (name !== TOOL_NAME) {
		return { content: `未知工具：${name}`, isError: true };
	}
	const args = isRecord(input) ? input : {};
	const timeZone = resolveTimeZone(args.timezone);
	if (!timeZone) {
		return { content: `时区无效：${typeof args.timezone === 'string' ? args.timezone : ''}`, isError: true };
	}
	const now = new Date();
	const { date, time, offset } = zonedParts(now, timeZone);
	return {
		content: JSON.stringify({
			iso: now.toISOString(),
			date,
			time,
			weekday: new Intl.DateTimeFormat(getLocale(), { weekday: 'long', timeZone }).format(now),
			local: `${date} ${time}`,
			timezone: timeZone,
			utcOffset: offset,
			localized: formatLocalized(now, timeZone),
			unixSeconds: Math.floor(now.getTime() / 1000),
			unixMilliseconds: now.getTime(),
		}),
	};
};
