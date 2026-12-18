<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only

Chart rendering adapted from dsh-intelligent-ui / Open Intelligent UI
(MIT, Copyright (c) 2026 Thesys Inc.). See NOTICE.
-->

<template>
<figure ref="rootRef" class="iui-chart">
	<template v-if="spec && width > 0">
		<div v-if="pieData" class="iui-pie">
			<svg :width="pieData.size" :height="pieData.size" role="img" :aria-label="ariaLabel">
				<template v-for="slice in pieData.slices" :key="slice.key">
					<circle
						v-if="slice.kind === 'full'"
						:cx="pieData.r"
						:cy="pieData.r"
						:r="slice.r"
						:fill="slice.fill"
						:stroke="slice.stroke"
						:stroke-width="slice.strokeWidth"
					/>
					<path
						v-else
						:d="slice.path"
						:fill="slice.fill"
						stroke="var(--iui-canvas)"
						stroke-width="2"
					>
						<title>{{ slice.title }}</title>
					</path>
				</template>
			</svg>
			<div class="iui-pie-legend">
				<div v-for="item in pieData.items" :key="item.key">
					<i :style="{ background: item.color }"></i>
					<span>{{ item.label }}</span>
					<b>{{ item.percent }}%</b>
				</div>
			</div>
		</div>
		<div v-else-if="scatterData" class="iui-chart-plot" :style="{ height: spec.height + 'px' }">
			<svg
				:width="width"
				:height="spec.height"
				role="img"
				:aria-label="ariaLabel"
				@pointerleave="hoverPoint = null"
			>
				<g v-for="tick in scatterData.yTicks" :key="`y${tick.value}`">
					<line
						:x1="scatterData.pad.left"
						:x2="scatterData.pad.left + scatterData.w"
						:y1="tick.y"
						:y2="tick.y"
						class="iui-chart-grid"
						stroke-dasharray="3 4"
					/>
					<text
						:x="scatterData.pad.left - 10"
						:y="tick.y + 4"
						text-anchor="end"
						class="iui-chart-tick"
					>{{ tick.label }}</text>
				</g>
				<text
					v-for="tick in scatterData.xTicks"
					:key="`x${tick.value}`"
					:x="tick.x"
					:y="spec.height - 6"
					text-anchor="middle"
					class="iui-chart-tick"
				>{{ tick.label }}</text>
				<circle
					v-for="point in scatterData.points"
					:key="point.key"
					:cx="point.cx"
					:cy="point.cy"
					:r="point.r"
					:fill="point.color"
					fill-opacity="0.78"
					stroke="var(--iui-canvas)"
					stroke-width="1.5"
					@pointerenter="hoverPoint = { i: point.i, si: point.si }"
				/>
			</svg>
			<div
				v-if="scatterTip"
				class="iui-chart-tooltip"
				:style="{ left: scatterTip.left + 'px', top: scatterTip.top + 'px' }"
			>
				<strong>{{ scatterTip.title }}</strong>
				<span>{{ spec.x }} <b>{{ scatterTip.x }}</b></span>
				<span>
					<i :style="{ background: scatterTip.color }"></i>{{ scatterTip.series }}
					<b>{{ scatterTip.value }}</b>
				</span>
			</div>
		</div>
		<div v-else-if="cartesian" class="iui-chart-plot" :style="{ height: spec.height + 'px' }">
			<svg
				:width="width"
				:height="spec.height"
				role="img"
				:aria-label="ariaLabel"
				@pointermove="onPlotMove"
				@pointerleave="hover = null"
			>
				<defs>
					<linearGradient
						v-for="area in cartesian.gradients"
						:id="area.id"
						:key="area.id"
						x1="0"
						x2="0"
						y1="0"
						y2="1"
					>
						<stop offset="0%" :stop-color="area.color" :stop-opacity="area.top" />
						<stop offset="100%" :stop-color="area.color" :stop-opacity="area.bottom" />
					</linearGradient>
				</defs>
				<g v-for="tick in cartesian.yTicks" :key="tick.value">
					<line
						:x1="cartesian.pad.left"
						:x2="cartesian.pad.left + cartesian.w"
						:y1="tick.y"
						:y2="tick.y"
						class="iui-chart-grid"
						:stroke-dasharray="tick.value === 0 ? undefined : '3 4'"
					/>
					<text
						:x="cartesian.pad.left - 10"
						:y="tick.y + 4"
						text-anchor="end"
						class="iui-chart-tick"
					>{{ tick.label }}</text>
				</g>
				<text
					v-for="category in cartesian.categories"
					:key="category.i"
					:x="category.x"
					:y="spec.height - 6"
					text-anchor="middle"
					class="iui-chart-category"
				>{{ category.label }}</text>
				<rect
					v-if="cartesian.hoverBand"
					:x="cartesian.hoverBand.x"
					:y="cartesian.pad.top"
					:width="cartesian.hoverBand.width"
					:height="cartesian.h"
					class="iui-chart-hover"
				/>
				<rect
					v-for="bar in cartesian.bars"
					:key="bar.key"
					:x="bar.x"
					:y="bar.y"
					:width="bar.width"
					:height="bar.height"
					:rx="bar.rx"
					:fill="bar.fill"
				/>
				<g v-for="line in cartesian.lines" :key="line.key">
					<path
						v-if="line.area"
						:d="line.area"
						:fill="`url(#${line.gradientId})`"
					/>
					<path
						:d="line.d"
						fill="none"
						:stroke="line.color"
						stroke-width="2.2"
						stroke-linejoin="round"
						stroke-linecap="round"
					/>
					<circle
						v-for="point in line.points"
						:key="point.key"
						:cx="point.cx"
						:cy="point.cy"
						:r="point.r"
						:fill="line.color"
						stroke="var(--iui-canvas)"
						stroke-width="1.5"
					/>
				</g>
				<line
					v-if="cartesian.hoverGuide"
					:x1="cartesian.hoverGuide.x"
					:x2="cartesian.hoverGuide.x"
					:y1="cartesian.pad.top"
					:y2="cartesian.pad.top + cartesian.h"
					class="iui-chart-guide"
				/>
			</svg>
			<div
				v-if="cartesianTip"
				class="iui-chart-tooltip"
				:style="{ left: cartesianTip.left + 'px', top: cartesianTip.top + 'px' }"
			>
				<strong>{{ cartesianTip.label }}</strong>
				<span v-for="item in cartesianTip.items" :key="item.name">
					<i :style="{ background: item.color }"></i>{{ item.name }}
					<b>{{ item.value }}</b>
				</span>
			</div>
		</div>
	</template>
	<div v-else :style="{ height: (spec?.height ?? 240) + 'px' }"></div>
	<div v-if="spec && !pieData && spec.series.length > 1" class="iui-chart-legend">
		<span v-for="(item, index) in spec.series" :key="item">
			<i :style="{ background: seriesColor(index) }"></i>{{ item }}
		</span>
	</div>
</figure>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue';

type ChartRow = Record<string, unknown>;
type ChartType = 'bar' | 'line' | 'area' | 'pie' | 'donut' | 'scatter';
type ChartFormat = (value: number, compact?: boolean) => string;
type Spec = {
	type: ChartType
	rows: ChartRow[]
	x: string
	series: string[]
	stacked: boolean
	height: number
	format: ChartFormat
};

const props = defineProps<{
	type: string
	data?: unknown
	x?: string
	series?: string[]
	format?: string
	currency?: string
	stacked?: boolean | number
	height?: number
}>();

const COLORS = 6;
const seriesColor = (index: number) => `var(--iui-chart-${(index % COLORS) + 1})`;
const isRow = (value: unknown): value is ChartRow =>
	!!value && typeof value === 'object' && !Array.isArray(value);
const num = (value: unknown) => {
	if (typeof value === 'number' && Number.isFinite(value)) return value;
	const parsed = Number(value);
	return Number.isFinite(parsed) ? parsed : 0;
};
const label = (row: ChartRow, key: string) => String(row[key] ?? '');

function makeFormat(kind: string | undefined, currency: string | undefined): ChartFormat {
	const code =
		typeof currency === 'string' && /^[A-Za-z]{3}$/.test(currency) ? currency.toUpperCase() : 'USD';
	return (value, compact) => {
		if (kind === 'percent') return `${Number(value.toFixed(compact ? 1 : 2))}%`;
		const big = Math.abs(value) >= (compact ? 1000 : 1e6);
		const options: Intl.NumberFormatOptions = {
			minimumFractionDigits: 0,
			maximumFractionDigits: compact && big ? 1 : 2,
			...(big ? { notation: 'compact' } : {}),
		};
		return value.toLocaleString(
			'en-US',
			kind === 'currency' ? { ...options, style: 'currency', currency: code } : options,
		);
	};
}

function niceStep(span: number) {
	if (span <= 0) return 1;
	const power = 10 ** Math.floor(Math.log10(span));
	const n = span / power;
	return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 2.5 ? 2.5 : n <= 5 ? 5 : 10) * power;
}

const axis = (values: number[], zero: boolean) => {
	const finite = values.length > 0 ? values : [0];
	const min = Math.min(...finite, ...(zero ? [0] : []));
	const max = Math.max(...finite, ...(zero ? [0] : []));
	const step = niceStep((max - min || Math.abs(max) || 1) / 5);
	const lo = Math.floor(min / step) * step;
	const hi = Math.max(lo + step, Math.ceil(max / step) * step);
	return {
		lo,
		hi,
		ticks: Array.from({ length: Math.round((hi - lo) / step) + 1 }, (_, k) => lo + k * step),
	};
};

const rootRef = ref<HTMLElement | null>(null);
const width = ref(0);
const hover = ref<number | null>(null);
const hoverPoint = ref<{ i: number; si: number } | null>(null);
const gradient = useId().replace(/:/g, '');
let observer: ResizeObserver | null = null;

onMounted(() => {
	const element = rootRef.value;
	if (!element) return;
	const measure = () => {
		width.value = element.clientWidth;
	};
	measure();
	observer = new ResizeObserver(measure);
	observer.observe(element);
});

onBeforeUnmount(() => {
	observer?.disconnect();
	observer = null;
});

const spec = computed<Spec | null>(() => {
	const rows = (Array.isArray(props.data) ? props.data : []).filter(isRow);
	const first = rows[0];
	if (!first) return null;
	const types: ChartType[] = ['bar', 'line', 'area', 'pie', 'donut', 'scatter'];
	const type = types.includes(props.type as ChartType) ? (props.type as ChartType) : 'bar';
	const keys = Object.keys(first);
	const x =
		(typeof props.x === 'string' && Object.hasOwn(first, props.x) ? props.x : null) ??
		keys.find((key) =>
			type === 'scatter' ? typeof first[key] === 'number' : typeof first[key] === 'string',
		) ??
		keys[0] ??
		'';
	const series = (
		Array.isArray(props.series) && props.series.length > 0
			? props.series.filter((item): item is string => typeof item === 'string')
			: keys.filter((key) => key !== x && typeof first[key] === 'number')
	).slice(0, 8);
	const legacyHeight =
		typeof props.stacked === 'number' && Number.isFinite(props.stacked) ? props.stacked : undefined;
	const rawHeight =
		typeof props.height === 'number' && Number.isFinite(props.height)
			? props.height
			: (legacyHeight ?? 240);
	return {
		type,
		rows,
		x,
		series,
		stacked: props.stacked === true,
		height: Math.min(480, Math.max(140, rawHeight)),
		format: makeFormat(props.format, props.currency),
	};
});

const isPie = computed(
	() => spec.value?.type === 'pie' || spec.value?.type === 'donut',
);

const ariaLabel = computed(() => {
	const value = spec.value;
	return value ? `${value.type} chart of ${value.series.join(', ')} by ${value.x}` : '';
});

const cartesian = computed(() => {
	const value = spec.value;
	const chartWidth = width.value;
	if (!value || chartWidth <= 0 || isPie.value || value.type === 'scatter') return null;
	const { rows, series, type, height, format, x } = value;
	const stacked = value.stacked && type !== 'line';
	const tops = rows.map((row) => {
		let total = 0;
		return series.map((name) => (total += Math.max(0, num(row[name]))));
	});
	const values = stacked
		? tops.map((row) => row[row.length - 1] ?? 0)
		: rows.flatMap((row) => series.map((name) => num(row[name])));
	const maxValue = Math.max(0, ...values);
	const minValue = Math.min(0, ...values);
	const step = niceStep((maxValue - minValue) / 5);
	const lo = Math.floor(minValue / step) * step;
	const hi = Math.max(lo + step, Math.ceil(maxValue / step) * step);
	const ticks = Array.from({ length: Math.round((hi - lo) / step) + 1 }, (_, k) => lo + k * step);
	const left = Math.max(...ticks.map((tick) => format(tick, true).length)) * 6.4 + 12;
	const pad = { top: 10, right: 4, bottom: 26, left };
	const w = Math.max(10, chartWidth - pad.left - pad.right);
	const h = Math.max(10, height - pad.top - pad.bottom);
	const band = w / Math.max(1, rows.length);
	const xAt = (index: number) => pad.left + band * index + band / 2;
	const y = (point: number) => pad.top + h - ((point - lo) / (hi - lo)) * h;
	const longest = Math.max(1, ...rows.map((row) => label(row, x).length));
	const every = Math.max(1, Math.ceil((longest * 6.6 + 10) / band));
	const categories = rows
		.map((row, index) =>
			index % every === 0 ? { i: index, x: xAt(index), label: label(row, x) } : null,
		)
		.filter((item): item is { i: number; x: number; label: string } => item !== null);
	const yTicks = ticks.map((tick) => ({ value: tick, y: y(tick), label: format(tick, true) }));
	const gradients = series.map((_, index) => ({
		id: `${gradient}-${index}`,
		color: seriesColor(index),
		top: stacked ? 0.5 : 0.24,
		bottom: stacked ? 0.3 : 0.02,
	}));
	const bars: Array<{
		key: string
		x: number
		y: number
		width: number
		height: number
		rx: number
		fill: string
	}> = [];
	if (type === 'bar') {
		rows.forEach((row, index) => {
			const inner = Math.min(band * 0.7, 72 * Math.max(1, stacked ? 1 : series.length));
			if (stacked) {
				series.forEach((name, seriesIndex) => {
					const top = y(tops[index]![seriesIndex]!);
					const base = y(tops[index]![seriesIndex - 1] ?? 0);
					bars.push({
						key: `${index}-${name}`,
						x: xAt(index) - inner / 2,
						y: top,
						width: inner,
						height: Math.max(0, base - top),
						rx: seriesIndex === series.length - 1 ? 4 : 0,
						fill: seriesColor(seriesIndex),
					});
				});
			} else {
				const each = inner / series.length;
				series.forEach((name, seriesIndex) => {
					const point = num(row[name]);
					bars.push({
						key: `${index}-${name}`,
						x: xAt(index) - inner / 2 + each * seriesIndex + 1,
						y: Math.min(y(point), y(0)),
						width: Math.max(1, each - 2),
						height: Math.abs(y(0) - y(point)),
						rx: 4,
						fill: seriesColor(seriesIndex),
					});
				});
			}
		});
	}
	const lines =
		type === 'line' || type === 'area'
			? series.map((name, seriesIndex) => {
				const top = (index: number) =>
					stacked ? (tops[index]![seriesIndex] ?? 0) : num(rows[index]![name]);
				const base = (index: number) =>
					stacked ? (tops[index]![seriesIndex - 1] ?? 0) : 0;
				const points = rows.map(
					(_, index) => `${xAt(index).toFixed(1)},${y(top(index)).toFixed(1)}`,
				);
				const under = rows
					.map((_, index) => `${xAt(index).toFixed(1)},${y(base(index)).toFixed(1)}`)
					.reverse();
				return {
					key: name,
					color: seriesColor(seriesIndex),
					gradientId: `${gradient}-${seriesIndex}`,
					d: `M${points.join('L')}`,
					area:
						type === 'area' && rows.length > 1
							? `M${points.join('L')}L${under.join('L')}Z`
							: undefined,
					points: rows
						.map((_, index) => ({
							key: String(index),
							cx: xAt(index),
							cy: y(top(index)),
							r: index === hover.value ? 4.5 : rows.length <= 16 ? 3 : null,
						}))
						.filter((point): point is { key: string; cx: number; cy: number; r: number } => point.r !== null),
				};
			})
			: [];
	const hoverIndex = hover.value;
	const validHover =
		hoverIndex !== null && hoverIndex >= 0 && hoverIndex < rows.length ? hoverIndex : null;
	const hoverBand =
		type === 'bar' && validHover !== null
			? { x: pad.left + band * validHover, width: band }
			: null;
	const hoverGuide =
		type !== 'bar' && validHover !== null ? { x: xAt(validHover) } : null;
	return {
		pad,
		w,
		h,
		band,
		xAt,
		categories,
		yTicks,
		gradients,
		bars,
		lines,
		hoverBand,
		hoverGuide,
	};
});

const cartesianTip = computed(() => {
	const value = spec.value;
	const layout = cartesian.value;
	const index = hover.value;
	if (!value || !layout || index === null || index < 0 || index >= value.rows.length) return null;
	const row = value.rows[index]!;
	return {
		left: Math.min(Math.max(layout.xAt(index), 70), width.value - 70),
		top: layout.pad.top,
		label: label(row, value.x),
		items: value.series.map((name, seriesIndex) => ({
			name: value.series.length > 1 ? `${name} ` : '',
			value: value.format(num(row[name])),
			color: seriesColor(seriesIndex),
		})),
	};
});

const scatterData = computed(() => {
	const value = spec.value;
	const chartWidth = width.value;
	if (!value || chartWidth <= 0 || value.type !== 'scatter') return null;
	const { rows, series, height, format, x } = value;
	const name = rows[0]
		? Object.keys(rows[0]).find((key) => key !== x && typeof rows[0]![key] === 'string')
		: undefined;
	const ya = axis(
		rows.flatMap((row) => series.map((item) => num(row[item]))),
		false,
	);
	const xa = axis(rows.map((row) => num(row[x])), false);
	const left = Math.max(...ya.ticks.map((tick) => format(tick, true).length)) * 6.4 + 12;
	const pad = { top: 10, right: 8, bottom: 26, left };
	const w = Math.max(10, chartWidth - pad.left - pad.right);
	const h = Math.max(10, height - pad.top - pad.bottom);
	const px = (point: number) => pad.left + ((point - xa.lo) / (xa.hi - xa.lo)) * w;
	const py = (point: number) => pad.top + h - ((point - ya.lo) / (ya.hi - ya.lo)) * h;
	const every = Math.max(1, Math.ceil((xa.ticks.length * 44) / w));
	const hovered = hoverPoint.value;
	const points: Array<{
		key: string
		i: number
		si: number
		cx: number
		cy: number
		r: number
		color: string
	}> = [];
	series.forEach((item, seriesIndex) => {
		rows.forEach((row, index) => {
			points.push({
				key: `${seriesIndex}-${index}`,
				i: index,
				si: seriesIndex,
				cx: px(num(row[x])),
				cy: py(num(row[item])),
				r: hovered && hovered.i === index && hovered.si === seriesIndex ? 6.5 : 5,
				color: seriesColor(seriesIndex),
			});
		});
	});
	return {
		name,
		pad,
		w,
		h,
		px,
		py,
		yTicks: ya.ticks.map((tick) => ({ value: tick, y: py(tick), label: format(tick, true) })),
		xTicks: xa.ticks
			.map((tick, index) =>
				index % every === 0
					? {
						value: tick,
						x: px(tick),
						label: Number(tick.toFixed(6)).toLocaleString('en-US', {
							notation: Math.abs(tick) >= 1e4 ? 'compact' : 'standard',
						}),
					}
					: null,
			)
			.filter((tick): tick is { value: number; x: number; label: string } => tick !== null),
		points,
	};
});

const scatterTip = computed(() => {
	const value = spec.value;
	const layout = scatterData.value;
	const hovered = hoverPoint.value;
	if (!value || !layout || !hovered) return null;
	const row = value.rows[hovered.i];
	const seriesName = value.series[hovered.si];
	if (!row || seriesName === undefined) return null;
	const xValue = num(row[value.x]);
	const yValue = num(row[seriesName]);
	return {
		left: Math.min(Math.max(layout.px(xValue), 70), width.value - 70),
		top: Math.max(0, layout.py(yValue) - 70),
		title: layout.name ? String(row[layout.name] ?? '') : seriesName,
		x: xValue.toLocaleString('en-US', { maximumFractionDigits: 2 }),
		series: seriesName,
		value: value.format(yValue),
		color: seriesColor(hovered.si),
	};
});

const pieData = computed(() => {
	const value = spec.value;
	const chartWidth = width.value;
	if (!value || chartWidth <= 0 || !isPie.value) return null;
	const key = value.series[0];
	const items = value.rows.map((row, index) => ({
		key: String(index),
		label: label(row, value.x),
		value: Math.max(0, num(key ? row[key] : 0)),
	}));
	const total = items.reduce((sum, item) => sum + item.value, 0) || 1;
	const size = Math.max(80, Math.min(200, chartWidth < 420 ? chartWidth * 0.62 : 200));
	const r = size / 2;
	const inner = value.type === 'donut' ? r * 0.62 : 0;
	let angle = -Math.PI / 2;
	const point = (radius: number, at: number) =>
		`${(r + radius * Math.cos(at)).toFixed(2)},${(r + radius * Math.sin(at)).toFixed(2)}`;
	const slices = items.map((item, index) => {
		const sweep = (item.value / total) * Math.PI * 2;
		const a0 = angle;
		const a1 = (angle += sweep);
		const large = sweep > Math.PI ? 1 : 0;
		const color = seriesColor(index);
		if (sweep >= Math.PI * 2 - 1e-6) {
			return {
				key: item.key,
				kind: 'full' as const,
				r: inner ? (r + inner) / 2 : r,
				fill: inner ? 'none' : color,
				stroke: inner ? color : undefined,
				strokeWidth: inner ? r - inner : undefined,
				path: undefined,
				title: undefined,
			};
		}
		const path = inner
			? `M${point(r, a0)}A${r},${r} 0 ${large} 1 ${point(r, a1)}L${point(inner, a1)}A${inner},${inner} 0 ${large} 0 ${point(inner, a0)}Z`
			: `M${r},${r}L${point(r, a0)}A${r},${r} 0 ${large} 1 ${point(r, a1)}Z`;
		return {
			key: item.key,
			kind: 'path' as const,
			r: undefined,
			fill: color,
			stroke: undefined,
			strokeWidth: undefined,
			path,
			title: `${item.label}: ${value.format(item.value)}`,
		};
	});
	return {
		size,
		r,
		slices,
		items: items.map((item, index) => ({
			key: item.key,
			label: item.label,
			color: seriesColor(index),
			percent: Math.round((item.value / total) * 1000) / 10,
		})),
	};
});

const onPlotMove = (event: PointerEvent) => {
	const layout = cartesian.value;
	const value = spec.value;
	if (!layout || !value) return;
	const box = (event.currentTarget as SVGSVGElement).getBoundingClientRect();
	const index = Math.floor((event.clientX - box.left - layout.pad.left) / layout.band);
	hover.value = index >= 0 && index < value.rows.length ? index : null;
};
</script>
