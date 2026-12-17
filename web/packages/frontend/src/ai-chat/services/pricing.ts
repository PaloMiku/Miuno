/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { onScopeDispose, ref } from 'vue';
import type { Ref } from 'vue';
import type { ChatModel } from './api/types.js';

/** 计费时段：峰时全价，谷时五折 */
export type BillingPeriod = 'peak' | 'offpeak';

/** 高峰价（元 / 百万 tokens）；谷时按 OFF_PEAK_MULTIPLIER 折算 */
export type ModelPrice = {
	/** 输入（缓存未命中） */
	input: number
	output: number
};

/** 官方价目，见 api-docs.deepseek.com/zh-cn/quick_start/pricing */
export const MODEL_PRICES: Record<ChatModel, ModelPrice> = {
	'deepseek-flash': { input: 2, output: 8 },
	'deepseek-v4-pro': { input: 9, output: 27 },
};

/** 谷时价格是峰时的一半 */
export const OFF_PEAK_MULTIPLIER = 0.5;

/** 高峰时段：北京时间工作日 09:00–12:00、14:00–18:00，两端都按左闭右开 */
const PEAK_RANGES: [start: number, end: number][] = [
	[9 * 60, 12 * 60],
	[14 * 60, 18 * 60],
];

/**
 * 2026 年法定节假日（国办 2025-11-04 通知），这些日期全天按谷时计费。
 * 年度安排公布后需要补上下一年；没有清单时只能按周末判断。
 */
const HOLIDAYS = new Set([
	'2026-01-01',
	'2026-01-02',
	'2026-01-03',
	'2026-02-15',
	'2026-02-16',
	'2026-02-17',
	'2026-02-18',
	'2026-02-19',
	'2026-02-20',
	'2026-02-21',
	'2026-02-22',
	'2026-02-23',
	'2026-04-04',
	'2026-04-05',
	'2026-04-06',
	'2026-05-01',
	'2026-05-02',
	'2026-05-03',
	'2026-05-04',
	'2026-05-05',
	'2026-06-19',
	'2026-06-20',
	'2026-06-21',
	'2026-09-25',
	'2026-09-26',
	'2026-09-27',
	'2026-10-01',
	'2026-10-02',
	'2026-10-03',
	'2026-10-04',
	'2026-10-05',
	'2026-10-06',
	'2026-10-07',
]);

/** 北京时间固定 UTC+8，没有夏令时，直接平移时间戳即可 */
const BEIJING_OFFSET = 8 * 60 * 60 * 1000;

const beijingTime = (now: number) => new Date(now + BEIJING_OFFSET);

/** 按北京时间判断当前是峰时还是谷时 */
export const getBillingPeriod = (now = Date.now()): BillingPeriod => {
	const date = beijingTime(now);
	const day = date.getUTCDay();
	// 周末全天谷时；调休上班的周末同样按周末计费
	if (day === 0 || day === 6) {
		return 'offpeak';
	}
	if (HOLIDAYS.has(date.toISOString().slice(0, 10))) {
		return 'offpeak';
	}
	const minutes = date.getUTCHours() * 60 + date.getUTCMinutes();
	return PEAK_RANGES.some(([start, end]) => minutes >= start && minutes < end) ? 'peak' : 'offpeak';
};

/** 当前时段下的实际单价 */
export const priceFor = (model: ChatModel, period: BillingPeriod): ModelPrice => {
	const price = MODEL_PRICES[model];
	return period === 'peak'
		? price
		: {
			input: price.input * OFF_PEAK_MULTIPLIER,
			output: price.output * OFF_PEAK_MULTIPLIER,
		};
};

/** 价格保留必要的小数位：¥1、¥4.5、¥2.25 */
export const formatPrice = (value: number) => `¥${Number(value.toFixed(2))}`;

/** 时段只有整点切换，半分钟轮询一次足够 */
export const useBillingPeriod = (): Ref<BillingPeriod> => {
	const period = ref<BillingPeriod>(getBillingPeriod());
	const timer = window.setInterval(() => {
		const next = getBillingPeriod();
		if (next !== period.value) {
			period.value = next;
		}
	}, 30_000);
	onScopeDispose(() => window.clearInterval(timer));
	return period;
};
