/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Lightweight OpenUI Lang component subset adapted from dsh-intelligent-ui
 * (MIT, Copyright (c) 2026 Thesys Inc.). See NOTICE.
 */

import { action, createLibrary, defineComponent } from '@openuidev/lang-core';
import { reactive } from '@openuidev/lang-core/runtime';
import { z } from 'zod/v4';
import { functions } from './functions.js';
import { children, color, length, option, radiusSchema } from './style.js';

const align = z.enum(['start', 'center', 'end', 'stretch']);
const justify = z.enum(['start', 'center', 'end', 'between']);
const badgeColor = z.enum(['neutral', 'info', 'success', 'warning', 'danger', 'purple', 'pink']);
const choice = z.union([
	z.string(),
	z.object({ value: z.string(), label: z.string(), description: z.string().optional() }),
]);

export const Box = defineComponent({
	name: 'Box',
	props: z.object({
		children: children.optional(),
		direction: z.enum(['row', 'col']).optional(),
		gap: z.number().optional(),
		padding: z.number().optional(),
		background: color.optional(),
		radius: radiusSchema.optional(),
		border: z.boolean().optional(),
		width: length.optional(),
		height: length.optional(),
		flex: z.number().optional(),
		align: align.optional(),
		justify: justify.optional(),
		wrap: z.boolean().optional(),
	}),
	description: 'Flex container, a column by default. radius also clips the content.',
	component: 'Box',
});

export const Row = defineComponent({
	name: 'Row',
	props: z.object({
		children,
		gap: z.number().optional(),
		align: align.optional(),
		justify: justify.optional(),
		wrap: z.boolean().optional(),
	}),
	description: 'Horizontal layout; items are vertically centered.',
	component: 'Row',
});

export const Col = defineComponent({
	name: 'Col',
	props: z.object({ children, gap: z.number().optional(), align: align.optional() }),
	description: 'Vertical layout. Without gap it spaces blocks like an article.',
	component: 'Col',
});

export const Grid = defineComponent({
	name: 'Grid',
	props: z.object({
		children,
		columns: z.number().optional(),
		minChildWidth: z.number().optional(),
		gap: z.number().optional(),
	}),
	description: 'Equal columns (default 2). With minChildWidth (px), columns drop on narrow screens.',
	component: 'Grid',
});

export const Card = defineComponent({
	name: 'Card',
	props: z.object({
		children,
		variant: z.enum(['outline', 'soft']).optional(),
		padding: z.number().optional(),
		gap: z.number().optional(),
	}),
	description: 'Panel with a border; soft is a filled panel for summaries.',
	component: 'Card',
});

export const Divider = defineComponent({
	name: 'Divider',
	props: z.object({
		color: color.optional(),
		width: length.optional(),
		thickness: z.number().optional(),
	}),
	description: 'Horizontal rule; color, width and thickness are optional overrides.',
	component: 'Divider',
});

export const Spacer = defineComponent({
	name: 'Spacer',
	props: z.object({ width: length.optional(), height: length.optional() }),
	description: 'Fills the free space in a Row; width/height make it a fixed gap instead.',
	component: 'Spacer',
});

export const Title = defineComponent({
	name: 'Title',
	props: z.object({
		text: z.string(),
		size: z.enum(['sm', 'md', 'lg', 'xl', '2xl', '3xl']).optional(),
		color: color.optional(),
	}),
	description: 'Heading; md for a card title, lg for a section, 2xl for a big number.',
	component: 'Title',
});

const richText = z.union([z.string(), children]);

export const Text = defineComponent({
	name: 'Text',
	props: z.object({
		text: richText,
		size: z.enum(['xs', 'sm', 'md', 'lg']).optional(),
		color: color.optional(),
		weight: z.enum(['normal', 'medium', 'semibold']).optional(),
		italic: z.boolean().optional(),
		lineThrough: z.boolean().optional(),
		tabularNums: z.boolean().optional(),
		maxLines: z.number().optional(),
	}),
	description:
		'Paragraph; supports **bold**, *italic*, `code` and [links](https://…). text may be a list mixing strings and inline components.',
	component: 'Text',
});

export const Caption = defineComponent({
	name: 'Caption',
	props: z.object({ text: z.string(), color: color.optional() }),
	description: 'Small secondary text.',
	component: 'Caption',
});

export const Label = defineComponent({
	name: 'Label',
	props: z.object({ text: z.string() }),
	description: 'Field or group label.',
	component: 'Label',
});

export const Badge = defineComponent({
	name: 'Badge',
	props: z.object({
		text: z.string(),
		color: badgeColor.optional(),
		icon: z.string().optional(),
	}),
	description: 'Pill tag.',
	component: 'Badge',
});

export const Link = defineComponent({
	name: 'Link',
	props: z.object({ text: z.string(), url: z.string() }),
	description: 'Opens an http(s) URL in a new tab.',
	component: 'Link',
});

export const ListItem = defineComponent({
	name: 'ListItem',
	props: z.object({
		title: z.string(),
		description: z.string().optional(),
		marker: z.string().optional(),
		children: children.optional(),
	}),
	description: 'marker replaces the bullet or number, e.g. a time or an emoji.',
	component: 'ListItem',
});

export const List = defineComponent({
	name: 'List',
	props: z.object({
		items: z.array(z.union([z.string(), ListItem.ref])),
		marker: z.enum(['bullet', 'number', 'none']).optional(),
		timeline: z.boolean().optional(),
	}),
	description: 'timeline joins the markers with a line.',
	component: 'List',
});

export const Markdown = defineComponent({
	name: 'Markdown',
	props: z.object({ text: z.string() }),
	description: 'Prose with headings, lists, quotes, code, tables and inline images.',
	component: 'Markdown',
});

export const Button = defineComponent({
	name: 'Button',
	props: z.object({
		label: z.string(),
		action: action().optional(),
		variant: z.enum(['solid', 'outline', 'soft', 'ghost']).optional(),
		color: z.enum(['primary', 'danger', 'success']).optional(),
		size: z.enum(['sm', 'md', 'lg']).optional(),
		icon: z.string().optional(),
		disabled: z.boolean().optional(),
		block: z.boolean().optional(),
	}),
	description: 'Button; action may use @Set.',
	component: 'Button',
});

export const Checkbox = defineComponent({
	name: 'Checkbox',
	props: z.object({ checked: reactive(z.boolean()), label: z.string(), lineThrough: z.boolean().optional() }),
	description: 'lineThrough strikes the label when checked, for to-do lists.',
	component: 'Checkbox',
});

export const Slider = defineComponent({
	name: 'Slider',
	props: z.object({
		value: reactive(z.number()),
		min: z.number(),
		max: z.number(),
		step: z.number().optional(),
		label: z.string().optional(),
		unit: z.string().optional(),
		marks: z.array(z.object({ value: z.number(), label: z.string() })).optional(),
	}),
	description: 'Shows label and value; unit like "%" or "$" formats the value.',
	component: 'Slider',
});

export const Select = defineComponent({
	name: 'Select',
	props: z.object({
		value: reactive(z.string()),
		options: z.array(option),
		label: z.string().optional(),
		placeholder: z.string().optional(),
	}),
	description: 'Dropdown, for long option lists.',
	component: 'Select',
});

export const SegmentedControl = defineComponent({
	name: 'SegmentedControl',
	props: z.object({ value: reactive(z.string()), options: z.array(option), block: z.boolean().optional() }),
	description: '2 to 4 short choices in a row.',
	component: 'SegmentedControl',
});

export const Input = defineComponent({
	name: 'Input',
	props: z.object({
		value: reactive(z.union([z.string(), z.number()])),
		label: z.string().optional(),
		type: z.enum(['text', 'number']).optional(),
		placeholder: z.string().optional(),
	}),
	description: 'Text or number field; a number field stores numbers.',
	component: 'Input',
});

export const TextArea = defineComponent({
	name: 'TextArea',
	props: z.object({
		value: reactive(z.string()),
		label: z.string().optional(),
		placeholder: z.string().optional(),
		rows: z.number().optional(),
	}),
	description: '',
	component: 'TextArea',
});

export const RadioGroup = defineComponent({
	name: 'RadioGroup',
	props: z.object({
		value: reactive(z.string()),
		options: z.array(choice),
		label: z.string().optional(),
		variant: z.enum(['list', 'pills', 'cards']).optional(),
	}),
	description: 'pills for short choices; cards for choices that need a description line.',
	component: 'RadioGroup',
});

export const Table = defineComponent({
	name: 'Table',
	props: z.object({
		columns: z.array(z.string()),
		rows: z.array(z.array(z.any())),
	}),
	description: 'Each row lists its cells in column order; a cell may be a component. Number columns align right.',
	component: 'Table',
});

export const Math = defineComponent({
	name: 'Math',
	props: z.object({ tex: z.string(), inline: z.boolean().optional() }),
	description: 'LaTeX formula, e.g. Math("E = mc^2"); inline true to sit in a Text list.',
	component: 'Math',
});

const svgPaint = {
	fill: color.optional(),
	stroke: color.optional(),
	strokeWidth: z.number().optional(),
	opacity: z.number().optional(),
};

export const Chart = defineComponent({
	name: 'Chart',
	props: z.object({
		type: z.enum(['bar', 'line', 'area', 'pie', 'donut', 'scatter']),
		data: z.array(z.record(z.string(), z.union([z.string(), z.number()]))),
		x: z.string().optional(),
		series: z.array(z.string()).optional(),
		format: z.enum(['number', 'currency', 'percent']).optional(),
		currency: z.string().optional(),
		stacked: z.union([z.boolean(), z.number()]).optional(),
		height: z.number().optional(),
	}),
	description:
		'Rows of data; x is the category key (a number key for scatter), series the value keys (default: every number key); format is number, currency or percent; currency is a code like "EUR"; stacked is a boolean; height is a number. Use null placeholders when skipping optional middle arguments. A number placed in stacked is treated as height.',
	component: 'Chart',
});

export const Svg = defineComponent({
	name: 'Svg',
	props: z.object({
		children,
		viewBox: z.string(),
		width: length.optional(),
		height: length.optional(),
	}),
	description:
		'A drawing for steps, parts, mechanisms, diagrams and layouts. Scales to its width; its shapes take expressions, so state can move them.',
	component: 'Svg',
});

export const Circle = defineComponent({
	name: 'Circle',
	props: z.object({ cx: z.number(), cy: z.number(), r: z.number(), ...svgPaint }),
	description: '',
	component: 'Circle',
});

export const Ellipse = defineComponent({
	name: 'Ellipse',
	props: z.object({ cx: z.number(), cy: z.number(), rx: z.number(), ry: z.number(), ...svgPaint }),
	description: '',
	component: 'Ellipse',
});

export const Rect = defineComponent({
	name: 'Rect',
	props: z.object({
		x: z.number(),
		y: z.number(),
		width: z.number(),
		height: z.number(),
		...svgPaint,
		rx: z.number().optional(),
	}),
	description: '',
	component: 'Rect',
});

export const Line = defineComponent({
	name: 'Line',
	props: z.object({
		x1: z.number(),
		y1: z.number(),
		x2: z.number(),
		y2: z.number(),
		stroke: color.optional(),
		strokeWidth: z.number().optional(),
		opacity: z.number().optional(),
	}),
	description: '',
	component: 'Line',
});

export const Path = defineComponent({
	name: 'Path',
	props: z.object({ d: z.string(), ...svgPaint }),
	description: '',
	component: 'Path',
});

export const Polyline = defineComponent({
	name: 'Polyline',
	props: z.object({
		points: z.string(),
		stroke: color.optional(),
		strokeWidth: z.number().optional(),
		fill: color.optional(),
		opacity: z.number().optional(),
	}),
	description: 'points like "0,0 10,5 20,0".',
	component: 'Polyline',
});

export const Polygon = defineComponent({
	name: 'Polygon',
	props: z.object({ points: z.string(), ...svgPaint }),
	description: '',
	component: 'Polygon',
});

export const G = defineComponent({
	name: 'G',
	props: z.object({
		children,
		transform: z.string().optional(),
		opacity: z.number().optional(),
	}),
	description: 'Group; transform like "rotate(30 50 50)" or "translate(10 0)".',
	component: 'G',
});

export const SvgText = defineComponent({
	name: 'SvgText',
	props: z.object({
		text: z.string(),
		x: z.number(),
		y: z.number(),
		size: z.number().optional(),
		fill: color.optional(),
		anchor: z.enum(['start', 'middle', 'end']).optional(),
		weight: z.enum(['normal', 'medium', 'semibold']).optional(),
	}),
	description: '',
	component: 'SvgText',
});

const components = [
	Col,
	Row,
	Box,
	Grid,
	Card,
	Divider,
	Spacer,
	Title,
	Text,
	Caption,
	Label,
	Badge,
	Link,
	List,
	ListItem,
	Markdown,
	Button,
	Checkbox,
	Slider,
	Select,
	SegmentedControl,
	Input,
	TextArea,
	RadioGroup,
	Table,
	Math,
	Chart,
	Svg,
	G,
	Circle,
	Ellipse,
	Rect,
	Line,
	Path,
	Polyline,
	Polygon,
	SvgText,
];

const componentGroups = [
	{
		name: 'Layout',
		components: ['Col', 'Row', 'Box', 'Grid', 'Card', 'Divider', 'Spacer'],
		notes: [
			'- gap and padding count 4px steps. Length is px or a CSS length like "50%". Radius is "sm", "md", "lg", "xl", "full" or px.',
			'- Color is "ink", "muted", "faint", "surface", "info", "success", "warning", "danger", "purple", "pink", "chart1" to "chart6", or a CSS color.',
		],
	},
	{
		name: 'Text',
		components: ['Title', 'Text', 'Caption', 'Label', 'Badge', 'Link', 'List', 'ListItem', 'Markdown'],
	},
	{
		name: 'Inputs',
		components: ['Button', 'Input', 'TextArea', 'Select', 'SegmentedControl', 'Slider', 'Checkbox', 'RadioGroup'],
		notes: [
			'- An input\'s first argument is its value, usually a $variable that other statements read.',
			'- Only local interaction is available: use @Set actions and @functions; do not reference unimplemented components.',
		],
	},
	{
		name: 'Data and math',
		components: ['Table', 'Math', 'Chart'],
		notes: [
			'- Chart draws bar, line, area, pie, donut and scatter charts from rows; pass x as the category key and series as value keys.',
		],
	},
	{
		name: 'Drawing',
		components: ['Svg', 'G', 'Circle', 'Ellipse', 'Rect', 'Line', 'Path', 'Polyline', 'Polygon', 'SvgText'],
		notes: [
			'- Svg viewBox is "x y width height"; shapes take expressions, so state can move them.',
			'- Shape fill/stroke accept the same color tokens as other components; opacity is 0 to 1.',
		],
	},
];

export const library = createLibrary({
	root: 'Col',
	components,
	componentGroups,
	functions,
});
