/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Vue renderers for the OpenUI Lang component subset adapted from dsh-intelligent-ui
 * (MIT, Copyright (c) 2026 Thesys Inc.). See NOTICE.
 */

import { h as hRaw } from 'vue';
import { resolveStateField } from '@openuidev/lang-core';
import { bg, cx, fg, hasCjk, onColor, radius, size, space, textFg, webUrl } from './style.js';
import MarkdownView from '../../components/markdown/Markdown.vue';
import MathFormula from '../../components/markdown/MathFormula.vue';
import ChartView from './ChartView.vue';
import type { ElementNode } from '@openuidev/lang-core';
import type { RendererView } from '@openuidev/lang-core/runtime';
import type { VNodeChild } from 'vue';

export type RenderContext = {
	view: RendererView;
	renderNode: (value: unknown) => VNodeChild;
};

type Props = Record<string, unknown>;
type Renderer = (props: Props, ctx: RenderContext, statementId: string | undefined) => VNodeChild;

const S = (value: unknown): string => (value == null ? '' : String(value));

const h = (...args: unknown[]): VNodeChild => (hRaw as (...input: unknown[]) => VNodeChild)(...args);
const isElement = (value: unknown): value is ElementNode =>
	!!value && typeof value === 'object' && (value as { type?: unknown }).type === 'element';

const FLEX: Record<string, string> = {
	start: 'flex-start',
	end: 'flex-end',
	center: 'center',
	stretch: 'stretch',
	between: 'space-between',
};

const flexStyle = (props: Props, column = false): Record<string, string | undefined> => ({
	gap: space(props.gap),
	alignItems: typeof props.align === 'string' ? FLEX[props.align] : undefined,
	justifyContent: typeof props.justify === 'string' ? FLEX[props.justify] : undefined,
	flexWrap: props.wrap ? 'wrap' : undefined,
	textAlign: column && (props.align === 'center' || props.align === 'end') ? props.align : undefined,
});

const fieldName = (label: unknown, statementId: string | undefined): string =>
	(typeof label === 'string' && label) || statementId || 'field';

const useField = (ctx: RenderContext, name: string, value: unknown, statementId: string | undefined) =>
	resolveStateField(name, value, ctx.view.store, ctx.view.evaluationContext, (key) => ctx.view.getFieldValue(undefined, key), (key, next) =>
		ctx.view.setFieldValue(undefined, undefined, key, next),
	);

const parseNumberInput = (text: string): number | null => {
	const trimmed = text.trim();
	if (trimmed === '') return null;
	const decimalComma = /^[-+]?\d*,\d{1,2}$/.test(trimmed);
	const parsed = Number(decimalComma ? trimmed.replace(',', '.') : trimmed.replace(/,/g, ''));
	return Number.isFinite(parsed) ? parsed : null;
};

const INLINE = /(`[^`\n]+`)|(\*\*[^*\n]+?\*\*|__[^_\n]+?__)|(~~[^~\n]+?~~)|(\*[^*\s][^*\n]*?\*|_[^_\s][^_\n]*?_)|(\[[^\]\n]+\]\((?:<[^>\n]+>|[^)\s]+)\))/;

const inline = (text: string): VNodeChild => {
	const out: VNodeChild[] = [];
	let rest = text;
	while (rest) {
		const m = INLINE.exec(rest);
		if (!m) {
			out.push(rest);
			break;
		}
		if (m.index) out.push(rest.slice(0, m.index));
		const token = m[0];
		if (m[1]) out.push(h('code', { class: 'iui-code' }, token.slice(1, -1)));
		else if (m[2]) out.push(h('strong', inline(token.slice(2, -2))));
		else if (m[3]) out.push(h('s', inline(token.slice(2, -2))));
		else if (m[4]) out.push(h('em', inline(token.slice(1, -1))));
		else {
			const close = token.indexOf('](');
			const label = token.slice(1, close);
			const raw = token.slice(close + 2, -1);
			const href = webUrl(raw.startsWith('<') && raw.endsWith('>') ? raw.slice(1, -1) : raw);
			out.push(href ? h('a', { class: 'iui-link', href, target: '_blank', rel: 'noopener noreferrer' }, inline(label)) : inline(label));
		}
		rest = rest.slice(m.index + token.length);
	}
	return out.length === 1 ? out[0] : out;
};

const runAction = (ctx: RenderContext, label: string, plan: unknown): void => {
	if (!plan) return;
	void ctx.view.triggerAction(label, undefined, plan as Parameters<RendererView['triggerAction']>[2]);
};

const renderListItem = (props: Props, ctx: RenderContext): VNodeChild => [
	h('div', { class: 'iui-list-body' }, [
		h('div', { class: 'iui-list-title' }, inline(S(props.title))),
		props.description ? h('div', { class: 'iui-list-description' }, inline(S(props.description))) : null,
		props.children ? h('div', { class: 'iui-list-children' }, ctx.renderNode(props.children)) : null,
	]),
];

const svgNumber = (value: unknown): number | undefined =>
	typeof value === 'number' && Number.isFinite(value) ? value : undefined;
const svgOpacity = (value: unknown): number | undefined => {
	const number = svgNumber(value);
	return number === undefined ? undefined : Math.min(1, Math.max(0, number));
};
const SVG_POINTS = /^[\d\s,.eE+-]*$/;
const SVG_PATH = /^[MmLlHhVvCcSsQqTtAaZz\d\s,.eE+-]*$/;
const SVG_VIEWBOX = /^\s*[-\d.]+(\s*[\s,]\s*[-\d.]+){3}\s*$/;
const SVG_TRANSFORM_ARGS: Record<string, number[]> = {
	translate: [1, 2],
	rotate: [1, 3],
	scale: [1, 2],
	skewX: [1],
	skewY: [1],
	matrix: [6],
};
const svgText = (value: unknown, pattern: RegExp): string | undefined =>
	typeof value === 'string' && value.length < 20000 && pattern.test(value) ? value : undefined;
const svgTransform = (value: unknown): string | undefined => {
	if (typeof value !== 'string' || value.length > 500) return undefined;
	const parts: Array<[string, string, string]> = [];
	for (const match of value.matchAll(/\s*([a-zA-Z]+)\(([^()]*)\)\s*/g)) {
		parts.push([match[0], match[1]!, match[2]!]);
	}
	if (!parts.length || parts.map(([whole]) => whole).join('') !== value) return undefined;
	const valid = parts.every(([, name, args]) => {
		const numbers = args.trim().split(/\s*,\s*|\s+/).filter(Boolean);
		return (
			(SVG_TRANSFORM_ARGS[name]?.includes(numbers.length) ?? false) &&
			numbers.every((item) => Number.isFinite(Number(item)))
		);
	});
	return valid ? value.trim() : undefined;
};
const svgPaintAttrs = (props: Props, filled: boolean) => ({
	fill:
		props.fill !== undefined
			? (fg(props.fill) ?? 'none')
			: filled && props.stroke === undefined
				? 'currentColor'
				: 'none',
	stroke: props.stroke !== undefined ? fg(props.stroke) : filled ? undefined : 'currentColor',
	'stroke-width': svgNumber(props.strokeWidth) ?? (filled ? undefined : 2),
	opacity: svgOpacity(props.opacity),
	'stroke-linecap': 'round',
	'stroke-linejoin': 'round',
});

const renderers: Record<string, Renderer> = {
	Box(props, ctx) {
		const row = props.direction === 'row';
		return h(
			'div',
			{
				class: cx('iui-box', row ? 'iui-row' : 'iui-col', !row && props.gap == null ? 'iui-flow' : undefined),
				style: {
					...flexStyle(props, !row),
					padding: space(props.padding),
					background: bg(props.background),
					...onColor(props.background),
					borderRadius: radius(props.radius),
					overflow: props.radius !== undefined ? 'clip' : undefined,
					border: props.border ? '1px solid var(--iui-border)' : undefined,
					width: size(props.width),
					height: size(props.height),
					flex: props.flex != null ? `${Math.max(0, Number(props.flex))} 1 0%` : props.width != null ? '0 0 auto' : undefined,
				},
			},
			ctx.renderNode(props.children),
		);
	},
	Row(props, ctx) {
		return h('div', { class: 'iui-row', style: flexStyle(props) }, ctx.renderNode(props.children));
	},
	Col(props, ctx) {
		return h('div', { class: cx('iui-col', props.gap == null ? 'iui-flow' : undefined), style: flexStyle(props, true) }, ctx.renderNode(props.children));
	},
	Grid(props, ctx) {
		const columns = Math.min(12, Math.max(1, Math.round(Number(props.columns ?? 2))));
		const gap = space(props.gap) ?? '12px';
		const min = props.minChildWidth
			? `max(${Math.max(0, Number(props.minChildWidth))}px, (100% - ${columns - 1} * ${gap}) / ${columns})`
			: null;
		return h(
			'div',
			{
				class: 'iui-grid',
				style: {
					gap,
					gridTemplateColumns: min ? `repeat(auto-fill, minmax(min(100%, ${min}), 1fr))` : `repeat(${columns}, minmax(0, 1fr))`,
				},
			},
			ctx.renderNode(props.children),
		);
	},
	Card(props, ctx) {
		return h(
			'section',
			{
				class: cx('iui-card', props.variant === 'soft' ? 'iui-card-soft' : undefined, props.gap == null ? 'iui-flow' : undefined),
				style: { padding: space(props.padding), gap: space(props.gap) },
			},
			ctx.renderNode(props.children),
		);
	},
	Divider(props) {
		const width = size(props.width);
		const thickness =
			typeof props.thickness === 'number' && Number.isFinite(props.thickness)
				? `${Math.min(12, Math.max(0.5, props.thickness))}px`
				: undefined;
		return h('hr', {
			class: 'iui-divider',
			style: {
				borderTopColor: fg(props.color),
				borderTopWidth: thickness,
				width,
				marginLeft: width === undefined ? undefined : 'auto',
				marginRight: width === undefined ? undefined : 'auto',
			},
		});
	},
	Spacer(props) {
		const width = size(props.width);
		const height = size(props.height);
		const fixed = width !== undefined || height !== undefined;
		return h('div', { class: 'iui-spacer', 'aria-hidden': 'true', style: { width, height, flex: fixed ? '0 0 auto' : undefined } });
	},
	Title(props) {
		const sizeName = S(props.size) || 'md';
		const text = S(props.text);
		const level = { '3xl': 1, '2xl': 2, xl: 2, lg: 2, md: 3, sm: 4 }[sizeName] ?? 3;
		return h(
			'div',
			{
				role: 'heading',
				'aria-level': level,
				class: cx('iui-title', `iui-title-${sizeName}`, hasCjk(text) && 'iui-title-cjk'),
				style: { color: textFg(props.color) },
			},
			inline(text),
		);
	},
	Text(props, ctx) {
		const lines = props.maxLines && Number(props.maxLines) > 0 ? Math.round(Number(props.maxLines)) : undefined;
		const content = Array.isArray(props.text)
			? (props.text as unknown[]).flat().map((part) => (isElement(part) ? h('span', { class: 'iui-inline' }, ctx.renderNode(part)) : inline(S(part))))
			: inline(S(props.text));
		return h(
			'p',
			{
				class: cx('iui-text', Boolean(props.size) && `iui-text-${String(props.size)}`, Boolean(props.weight) && `iui-weight-${String(props.weight)}`, lines ? 'iui-clamp' : undefined),
				style: {
					color: textFg(props.color),
					fontStyle: props.italic ? 'italic' : undefined,
					textDecoration: props.lineThrough ? 'line-through' : undefined,
					fontVariantNumeric: props.tabularNums ? 'tabular-nums' : undefined,
					WebkitLineClamp: lines,
				},
			},
			content,
		);
	},
	Caption(props) {
		return h('p', { class: 'iui-caption', style: { color: textFg(props.color) } }, inline(S(props.text)));
	},
	Label(props) {
		return h('span', { class: 'iui-label' }, S(props.text));
	},
	Badge(props) {
		return h('span', { class: `iui-badge iui-badge-${S(props.color) || 'neutral'}` }, S(props.text));
	},
	Link(props) {
		const href = webUrl(props.url);
		if (!href) return h('span', S(props.text));
		return h('a', { class: 'iui-link', href, target: '_blank', rel: 'noopener noreferrer' }, S(props.text) || new URL(href).hostname);
	},
	List(props, ctx) {
		const items = (Array.isArray(props.items) ? (props.items as unknown[]).flat() : []) as unknown[];
		const marker = S(props.marker) || 'bullet';
		const isItem = (v: unknown): v is ElementNode => isElement(v) && v.typeName === 'ListItem';
		const textMarkers = items.some((item) => isItem(item) && typeof item.props.marker === 'string' && item.props.marker.length > 2);
		return h(
			marker === 'number' ? 'ol' : 'ul',
			{ class: cx('iui-list', `iui-list-${marker}`, props.timeline ? 'iui-timeline' : undefined, textMarkers ? 'iui-list-wide' : undefined) },
			items.map((item, i) => {
				if (item == null) return null;
				const custom = isItem(item) && typeof item.props.marker === 'string' && item.props.marker ? item.props.marker : null;
				const step = !!custom && /^[0-9A-Za-z]{1,2}$/.test(custom);
				const rich = isItem(item) && (!!item.props.description || !!item.props.children);
				return h('li', { class: cx(rich ? 'iui-list-rich' : undefined) }, [
					h(
						'span',
						{ class: cx('iui-list-marker', custom ? (step ? 'iui-list-marker-chip' : 'iui-list-marker-text') : undefined) },
						step ? h('span', custom) : (custom ?? (marker === 'number' ? String(i + 1) : '')),
					),
					isItem(item) ? renderListItem(item.props, ctx) : h('div', { class: 'iui-list-body' }, inline(S(item))),
				]);
			}),
		);
	},
	ListItem(props, ctx) {
		return renderListItem(props, ctx);
	},
	Markdown(props) {
		return h('div', { class: 'iui-markdown' }, h(MarkdownView, { content: S(props.text), loading: false, cacheKey: `iui-${S(props.text).slice(0, 32)}`, disableLink: false }));
	},
	Button(props, ctx) {
		const label = S(props.label);
		return h(
			'button',
			{
				type: 'button',
				class: cx(
					'iui-button',
					`iui-button-${S(props.variant) || 'solid'}`,
					props.color && props.color !== 'primary' ? `iui-button-${String(props.color)}` : undefined,
					`iui-button-${S(props.size) || 'md'}`,
					props.block ? 'iui-block' : undefined,
				),
				disabled: !!props.disabled,
				onClick: () => runAction(ctx, label, props.action),
			},
			label,
		);
	},
	Checkbox(props, ctx, statementId) {
		const field = useField(ctx, fieldName(props.label, statementId), props.checked, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const checked = field.value === true;
		return h(
			'label',
			{ class: cx('iui-check', checked && props.lineThrough ? 'is-done' : undefined) },
			[
				h('input', {
					type: 'checkbox',
					checked,
					onChange: (event: Event) => field.setValue((event.target as HTMLInputElement).checked),
				}),
				h('span', S(props.label)),
			],
		);
	},
	Slider(props, ctx, statementId) {
		const field = useField(ctx, fieldName(props.label, statementId), props.value, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const min = Number.isFinite(Number(props.min)) ? Number(props.min) : 0;
		const max = Number.isFinite(Number(props.max)) && Number(props.max) > min ? Number(props.max) : min + 100;
		const step = Number(props.step) > 0 ? Number(props.step) : 1;
		const raw = typeof field.value === 'number' ? field.value : Number(field.value);
		const value = Number.isFinite(raw) ? Math.min(max, Math.max(min, raw)) : min;
		const unit = S(props.unit);
		const prefix = /^[$€£¥₹]/.test(unit);
		const readout = prefix ? `${unit}${value}` : `${value}${unit}`;
		const marks = (Array.isArray(props.marks) ? props.marks : []).filter(
			(m): m is { value: number; label: string } => !!m && Number.isFinite((m as { value: number }).value) && (m as { value: number }).value >= min && (m as { value: number }).value <= max,
		);
		return h('div', { class: 'iui-slider' }, [
			(props.label || props.unit) &&
				h('div', { class: 'iui-slider-head' }, [h('span', S(props.label)), h('output', readout)]),
			h('input', {
				class: 'iui-range',
				type: 'range',
				min,
				max,
				step,
				value,
				'aria-label': props.label ? undefined : 'Slider',
				'aria-valuetext': readout,
				onInput: (event: Event) => field.setValue(Number((event.target as HTMLInputElement).value)),
			}),
			marks.length > 0 &&
				h(
					'div',
					{ class: 'iui-slider-marks', 'aria-hidden': 'true' },
					marks.map((m) => {
						const at = (m.value - min) / (max - min);
						return h(
							'span',
							{
								class: cx(at <= 0.02 ? 'is-start' : undefined, at >= 0.98 ? 'is-end' : undefined),
								style: { left: `calc(9px + (100% - 18px) * ${at})` },
							},
							m.label,
						);
					}),
				),
		]);
	},
	Input(props, ctx, statementId) {
		const field = useField(ctx, fieldName(props.label, statementId), props.value, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const numeric = props.type === 'number';
		const shown = numeric ? (typeof field.value === 'number' ? String(field.value) : String(field.value ?? '')) : String(field.value ?? '');
		const input = h('input', {
			class: 'iui-input',
			type: 'text',
			inputMode: numeric ? 'decimal' : undefined,
			value: shown,
			placeholder: props.placeholder ? S(props.placeholder) : undefined,
			'aria-label': props.label ? undefined : S(props.placeholder) || 'Input',
			onInput: (event: Event) => {
				const text = (event.target as HTMLInputElement).value;
				if (!numeric) {
					field.setValue(text);
					return;
				}
				if (text.trim() === '') field.setValue(null);
				else {
					const parsed = parseNumberInput(text);
					if (parsed !== null) field.setValue(parsed);
				}
			},
		});
		return props.label ? h('label', { class: 'iui-field' }, [h('span', { class: 'iui-label' }, S(props.label)), input]) : input;
	},
	TextArea(props, ctx, statementId) {
		const field = useField(ctx, fieldName(props.label, statementId), props.value, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const textarea = h('textarea', {
			class: 'iui-input iui-textarea',
			rows: Math.min(20, Math.max(2, Math.round(Number(props.rows ?? 3)))),
			value: String(field.value ?? ''),
			placeholder: props.placeholder ? S(props.placeholder) : undefined,
			'aria-label': props.label ? undefined : S(props.placeholder) || 'Text area',
			onInput: (event: Event) => field.setValue((event.target as HTMLTextAreaElement).value),
		});
		return props.label ? h('label', { class: 'iui-field' }, [h('span', { class: 'iui-label' }, S(props.label)), textarea]) : textarea;
	},
	Select(props, ctx, statementId) {
		const field = useField(ctx, fieldName(props.label, statementId), props.value, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const choices = (Array.isArray(props.options) ? (props.options as unknown[]).flat() : [])
			.filter((o) => o != null)
			.map((o) => (typeof o === 'string' ? { value: o, label: o } : (o as { value: string; label: string })));
		const value = field.value == null ? '' : String(field.value);
		const select = h(
			'select',
			{
				class: 'iui-input iui-select',
				value,
				'aria-label': props.label ? undefined : S(props.placeholder) || 'Select',
				onChange: (event: Event) => field.setValue((event.target as HTMLSelectElement).value),
			},
			[
				...(props.placeholder || !choices.some((o) => o.value === value)
					? [h('option', { value: '', disabled: true }, S(props.placeholder) || 'Choose…')]
					: []),
				...choices.map((o) => h('option', { value: o.value }, o.label)),
			],
		);
		return props.label ? h('label', { class: 'iui-field' }, [h('span', { class: 'iui-label' }, S(props.label)), select]) : select;
	},
	SegmentedControl(props, ctx, statementId) {
		const field = useField(ctx, fieldName(undefined, statementId), props.value, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const choices = (Array.isArray(props.options) ? (props.options as unknown[]).flat() : [])
			.filter((o) => o != null)
			.map((o) => (typeof o === 'string' ? { value: o, label: o } : (o as { value: string; label: string })));
		const value = field.value == null ? '' : String(field.value);
		return h(
			'div',
			{ class: cx('iui-segmented', props.block ? 'iui-block' : undefined), role: 'radiogroup' },
			choices.map((o) =>
				h(
					'button',
					{
						type: 'button',
						role: 'radio',
						'aria-checked': o.value === value ? 'true' : 'false',
						class: cx(o.value === value ? 'is-selected' : undefined),
						onClick: () => field.setValue(o.value),
					},
					o.label,
				),
			),
		);
	},
	RadioGroup(props, ctx, statementId) {
		const field = useField(ctx, fieldName(props.label, statementId), props.value, statementId) as { value: unknown; setValue: (v: unknown) => void };
		const value = field.value == null ? '' : String(field.value);
		const variant = S(props.variant) || 'list';
		const name = `iui-radio-${statementId ?? Math.random().toString(36).slice(2)}`;
		const choices = (Array.isArray(props.options) ? (props.options as unknown[]).flat() : [])
			.filter((o) => o != null)
			.map((o) => (typeof o === 'string' ? { value: o, label: o } : (o as { value: string; label: string; description?: string })));
		return h(
			'fieldset',
			{ class: cx('iui-radio-group', `iui-radio-${variant}`) },
			[
				props.label ? h('legend', { class: 'iui-label' }, S(props.label)) : null,
				h(
					'div',
					choices.map((o) =>
						h(
							'label',
							{ class: cx(variant === 'list' ? 'iui-check' : 'iui-choice', o.value === value ? 'is-selected' : undefined) },
							[
								h('input', {
									type: 'radio',
									name,
									checked: o.value === value,
									onChange: () => field.setValue(o.value),
								}),
								h('span', { class: 'iui-choice-text' }, [
									h('span', o.label),
									o.description ? h('span', { class: 'iui-choice-description' }, o.description) : null,
								]),
							],
						),
					),
				),
			],
		);
	},
	Table(props, ctx) {
		const columns = Array.isArray(props.columns) ? props.columns.map((c) => S(c)) : [];
		const rows = (Array.isArray(props.rows) ? props.rows : []).filter(Array.isArray) as unknown[][];
		const NUMERIC = /^[-+−]?[$€£¥₹]?\s?\d[\d,]*(\.\d+)?\s?(%|[kKmMbB]|bn)?$/;
		const numeric = columns.map((_, c) => {
			const cells = rows.map((r) => r[c]).filter((v) => v != null && v !== '' && !(typeof v === 'string' && /^(n\/a|—|–|-)$/i.test(v.trim())));
			return cells.length > 0 && cells.every((v) => typeof v === 'number' || (typeof v === 'string' && NUMERIC.test(v.trim())));
		});
		const cell = (value: unknown): VNodeChild =>
			isElement(value) ? ctx.renderNode(value) : typeof value === 'number' ? String(value) : inline(S(value));
		return h('div', { class: 'iui-table-scroll' }, [
			h('table', { class: 'iui-table' }, [
				h('thead', [h('tr', columns.map((c, i) => h('th', { class: cx(numeric[i] ? 'is-numeric' : undefined) }, c)))]),
				h(
					'tbody',
					rows.map((row) => h('tr', columns.map((_, c) => h('td', { class: cx(numeric[c] ? 'is-numeric' : undefined) }, cell(row[c]))))),
				),
			]),
		]);
	},
	Math(props) {
		return h(MathFormula, { value: S(props.tex), inline: props.inline === true });
	},
	Chart(props) {
		return h(ChartView, {
			type: S(props.type),
			data: props.data,
			x: typeof props.x === 'string' ? props.x : undefined,
			series: Array.isArray(props.series) ? props.series : undefined,
			format: typeof props.format === 'string' ? props.format : undefined,
			currency: typeof props.currency === 'string' ? props.currency : undefined,
			stacked: props.stacked === true,
			height: svgNumber(props.height),
		});
	},
	Svg(props, ctx) {
		const viewBox = svgText(props.viewBox, SVG_VIEWBOX) ?? '0 0 100 100';
		const natural = Number(viewBox.trim().split(/[\s,]+/)[2]);
		const maxWidth =
			props.width == null && natural > 0 ? `${Math.max(280, natural * 1.5)}px` : undefined;
		return h(
			'svg',
			{
				class: 'iui-svg',
				viewBox,
				preserveAspectRatio: 'xMidYMid meet',
				role: 'img',
				style: {
					width: size(props.width) ?? '100%',
					maxWidth,
					height: size(props.height),
				},
			},
			ctx.renderNode(props.children),
		);
	},
	Circle(props) {
		return h('circle', {
			cx: svgNumber(props.cx),
			cy: svgNumber(props.cy),
			r: Math.max(0, svgNumber(props.r) ?? 0),
			...svgPaintAttrs(props, true),
		});
	},
	Ellipse(props) {
		return h('ellipse', {
			cx: svgNumber(props.cx),
			cy: svgNumber(props.cy),
			rx: Math.max(0, svgNumber(props.rx) ?? 0),
			ry: Math.max(0, svgNumber(props.ry) ?? 0),
			...svgPaintAttrs(props, true),
		});
	},
	Rect(props) {
		return h('rect', {
			x: svgNumber(props.x),
			y: svgNumber(props.y),
			width: Math.max(0, svgNumber(props.width) ?? 0),
			height: Math.max(0, svgNumber(props.height) ?? 0),
			rx: svgNumber(props.rx),
			...svgPaintAttrs(props, true),
		});
	},
	Line(props) {
		return h('line', {
			x1: svgNumber(props.x1),
			y1: svgNumber(props.y1),
			x2: svgNumber(props.x2),
			y2: svgNumber(props.y2),
			...svgPaintAttrs(props, false),
		});
	},
	Path(props) {
		return h('path', {
			d: svgText(props.d, SVG_PATH),
			...svgPaintAttrs(props, props.fill !== undefined),
		});
	},
	Polyline(props) {
		return h('polyline', {
			points: svgText(props.points, SVG_POINTS),
			...svgPaintAttrs(props, false),
		});
	},
	Polygon(props) {
		return h('polygon', {
			points: svgText(props.points, SVG_POINTS),
			...svgPaintAttrs(props, true),
		});
	},
	G(props, ctx) {
		return h(
			'g',
			{
				transform: svgTransform(props.transform),
				opacity: svgOpacity(props.opacity),
			},
			ctx.renderNode(props.children),
		);
	},
	SvgText(props) {
		const anchor =
			props.anchor === 'start' || props.anchor === 'middle' || props.anchor === 'end'
				? props.anchor
				: 'start';
		const weight =
			props.weight === 'semibold' ? 640 : props.weight === 'medium' ? 560 : 440;
		return h(
			'text',
			{
				x: svgNumber(props.x),
				y: svgNumber(props.y),
				'font-size': svgNumber(props.size) ?? 12,
				fill: fg(props.fill) ?? 'currentColor',
				'text-anchor': anchor,
				'font-weight': weight,
				'font-family': 'var(--iui-font)',
			},
			S(props.text),
		);
	},
};

export const renderValue = (value: unknown, ctx: RenderContext): VNodeChild => {
	if (value == null) return null;
	if (typeof value === 'string') return value;
	if (typeof value === 'number') return String(value);
	if (typeof value === 'boolean') return String(value);
	if (Array.isArray(value)) return value.map((item) => renderValue(item, ctx));
	if (isElement(value)) {
		const renderer = renderers[value.typeName];
		if (!renderer) {
			return h('div', { class: 'iui-unsupported' }, `Unsupported UI component: ${value.typeName}`);
		}
		return renderer(value.props as Props, ctx, value.statementId);
	}
	return null;
};
