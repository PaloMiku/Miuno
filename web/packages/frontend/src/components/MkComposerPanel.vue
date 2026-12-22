<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<dialog ref="dialog" :class="$style.panel" :aria-label="t[kind]" @cancel.prevent="emit('cancel')" @keydown.stop>
	<form @submit.prevent="apply">
		<header>{{ t[kind] }}<button type="button" class="_button" :aria-label="i18n.ts.cancel" @click="emit('cancel')"><i class="ti ti-x"></i></button></header>
		<div :class="$style.body">
		<template v-if="kind === 'effects'">
			<input v-model="query" type="search" :placeholder="i18n.ts.search" :aria-label="i18n.ts.search"/>
			<div :class="$style.row">
				<button v-for="(_, name) in groups" :key="name" type="button" class="_button" :aria-pressed="group === name && !query" @click="group = name; query = ''">{{ t[name] }}</button>
			</div>
			<div :class="$style.grid">
				<button v-for="name in tags" :key="name" type="button" class="_button" :aria-pressed="tag === name" @click="choose(name)">{{ label(name) }}<small v-if="label(name) !== name">{{ name }}</small></button>
			</div>
			<div :class="$style.preview"><Mfm :text="example"/></div>
			<label v-if="tag === 'font'">{{ t.font }}
				<select v-model="font"><option value="">—</option><option v-for="family in params" :key="family">{{ family }}</option></select>
			</label>
			<template v-else>
				<label v-for="param in params" :key="param">{{ paramLabel(param) }}
					<input v-if="!param.endsWith('=')" v-model="values[param]" type="checkbox"/>
					<template v-else-if="param === 'color='">
						<input type="color" :value="pickerColor" @input="values.color = ($event.target as HTMLInputElement).value.slice(1)"/>
						<input v-model="values.color" placeholder="ff6699" pattern="[0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}"/>
					</template>
					<select v-else-if="param === 'style='" v-model="values.style">
						<option value="">—</option>
						<option v-for="style in styles" :key="style">{{ style }}</option>
					</select>
					<template v-else>
						<input v-model="values[keyOf(param)]" type="range" v-bind="limits(param)"/>
						<input v-model="values[keyOf(param)]" type="number" step="any"/>
					</template>
				</label>
			</template>
			<label v-if="tag === 'ruby'">{{ t.reading }}<input v-model="reading" required/></label>
			<label v-if="tag === 'unixtime'">{{ t.time }}<input v-model="time" type="datetime-local" step="1" required/></label>
		</template>
		<label v-if="kind === 'link'">URL<input v-model="url" type="url" required pattern="https?://.+"/></label>
		<label v-if="kind === 'blockCode'">{{ i18n.ts.language }}
			<input v-model="language" list="composer-languages" pattern="[a-zA-Z0-9_+#.\-]*"/>
			<datalist id="composer-languages"><option v-for="lang in languages" :key="lang">{{ lang }}</option></datalist>
		</label>
		<label v-if="kind !== 'effects' || tag !== 'unixtime'">{{ i18n.ts.text }}<textarea v-model="content" required rows="2"></textarea></label>
		<code>{{ example }}</code>
		</div>
		<footer>
			<button v-if="part" type="button" class="_button" @click="emit('apply', '', '', props.content)">{{ i18n.ts.remove }}</button>
			<button type="button" class="_button" style="margin-inline-start: auto" @click="emit('cancel')">{{ i18n.ts.cancel }}</button>
			<button class="_button" type="submit" :disabled="!valid">{{ i18n.ts.apply }}</button>
		</footer>
	</form>
</dialog>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, useTemplateRef } from 'vue';
import { parse } from 'mfm-js';
import { MFM_TAGS, MFM_PARAMS } from '@@/js/const.js';
import type { Part } from '@/composer/mfm-source.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{ kind: 'effects' | 'link' | 'blockCode'; part?: Part; content: string }>();
const emit = defineEmits<{ cancel: []; apply: [open: string, close: string, value: string] }>();
const t = i18n.ts._composerEditor;
const dialog = useTemplateRef('dialog');
const query = ref('');
const groups = {
	animation: ['tada', 'jelly', 'twitch', 'shake', 'spin', 'jump', 'bounce', 'rainbow', 'sparkle'],
	transform: ['flip', 'x2', 'x3', 'x4', 'scale', 'position', 'rotate', 'crop'],
	appearance: ['fg', 'bg', 'border', 'font', 'blur'],
	special: ['ruby', 'unixtime'],
};
const styles = ['hidden', 'dotted', 'dashed', 'solid', 'double', 'groove', 'ridge', 'inset', 'outset'];
const languages = ['js', 'ts', 'vue', 'go', 'python', 'rust', 'json', 'html', 'css', 'sql', 'bash', 'yaml'];
const tag = ref(props.part?.tag ?? 'tada');
const group = ref((Object.keys(groups) as (keyof typeof groups)[]).find(k => groups[k].includes(tag.value)) ?? 'animation');
const label = (name: string) => t[name as keyof typeof t] ?? name;
const tags = computed(() => query.value ? MFM_TAGS.filter(name =>
	(name + ' ' + label(name)).toLowerCase().includes(query.value.toLowerCase())) : groups[group.value]);
const params = computed(() => MFM_PARAMS[tag.value]);
const keyOf = (name: string) => name.replace('=', '');
const paramLabel = (param: string) => {
	const name = keyOf(param);
	if (tag.value === 'crop') return t[`crop${name[0].toUpperCase()}${name.slice(1)}` as keyof typeof t] ?? name;
	return label(name);
};
const values = ref<Record<string, string | boolean | number>>({});
const font = ref('');
const url = ref(props.part?.close.slice(2, -1) ?? 'https://');
const language = ref(props.part?.open.slice(3).trim() ?? '');
const content = ref(props.content);
const reading = ref('');
const time = ref('');
const pickerColor = computed(() => {
	const color = String(values.value.color ?? 'ff0000');
	return '#' + (color.length === 3 ? color.split('').map(c => c + c).join('') : color);
});

function limits(name: string) {
	if (tag.value === 'crop') return { min: 0, max: 100, step: 1 };
	if (name === 'deg=') return { min: -360, max: 360, step: 1 };
	return { min: ['delay=', 'x=', 'y='].includes(name) ? -5 : 0, max: 10, step: 0.1 };
}

function choose(name: string) {
	tag.value = name;
	const original = name === props.part?.tag;
	const args = original ? props.part?.args ?? {} : {};
	values.value = Object.fromEntries(Object.entries(args).map(([key, value]) =>
		[key, typeof value === 'string' && ['speed', 'delay'].includes(key) ? value.replace(/s$/, '') : value]));
	font.value = Object.keys(args)[0] ?? '';
	if (name === 'ruby' && original) {
		const split = props.content.lastIndexOf(' ');
		if (split > 0) {
			content.value = props.content.slice(0, split);
			reading.value = props.content.slice(split + 1);
		}
	}
	if (name === 'unixtime') {
		const date = new Date(original ? Number(props.content) * 1000 : Date.now());
		if (!Number.isNaN(date.getTime())) time.value = new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19);
	}
}

if (props.kind === 'effects') choose(tag.value);

const prefix = computed(() => {
	if (props.kind === 'link') return props.part?.open ?? '[';
	if (props.kind === 'blockCode') return '```' + language.value + '\n';
	const args = tag.value === 'font' ? [font.value].filter(Boolean) : Object.entries(values.value)
		.filter(([, v]) => v !== false && v !== '')
		.map(([k, v]) => v === true ? k : k + '=' + v + (['speed', 'delay'].includes(k) ? 's' : ''));
	return '$[' + tag.value + (args.length ? '.' + args.join(',') : '') + ' ';
});
const suffix = computed(() => props.kind === 'link' ? '](' + url.value + ')' : props.kind === 'blockCode' ? '\n```' : ']');
const inner = computed(() => {
	if (props.kind === 'effects' && tag.value === 'unixtime') return String(Math.floor(new Date(time.value).getTime() / 1000));
	return (content.value || t.example) + (props.kind === 'effects' && tag.value === 'ruby' ? ' ' + reading.value : '');
});
const example = computed(() => prefix.value + inner.value + suffix.value);
const valid = computed(() => {
	const nodes = parse(example.value);
	return nodes.length === 1 && nodes[0].type === (props.kind === 'effects' ? 'fn' : props.kind);
});

function apply() {
	if (valid.value) emit('apply', prefix.value, suffix.value, inner.value);
}

onMounted(() => dialog.value?.showModal());
</script>

<style lang="scss" module>
.panel {
	box-sizing: border-box;
	width: min(440px, 96vw);
	max-height: 88dvh;
	margin: auto;
	padding: 0;
	border: none;
	border-radius: var(--MI-radius);
	background: var(--MI_THEME-bg);
	color: var(--MI_THEME-fg);
	overscroll-behavior: contain;

	&::backdrop { background: var(--MI_THEME-modalBg); }

	form { display: grid; grid-template-rows: auto minmax(0, 1fr) auto; max-height: 88dvh; }
	header, footer, label, .row { display: flex; align-items: center; gap: 8px; }

	header {
		justify-content: space-between;
		padding: 4px 8px 4px 20px;
		font-weight: bold;
		background: var(--MI_THEME-windowHeader);

		button {
			width: 40px;
			height: 40px;
			border-radius: 6px;

			&:hover { background: var(--MI-overlay05); }
		}
	}

	.body {
		display: grid;
		gap: 12px;
		grid-template-columns: minmax(0, 1fr);
		align-content: start;
		padding: 16px 20px;
		overflow-y: auto;
	}

	footer {
		padding: 12px 20px;
		border-top: solid 0.5px var(--MI_THEME-divider);
	}

	input, select, textarea {
		min-width: 0;
		flex: 1;
		box-sizing: border-box;
		padding: 0 12px;
		height: 36px;
		font: inherit;
		color: var(--MI_THEME-fg);
		background: var(--MI_THEME-panel);
		border: solid 1px var(--MI_THEME-panel);
		border-radius: 6px;
		outline: none;
		accent-color: var(--MI_THEME-accent);
		transition: border-color 0.1s ease-out;

		&:hover { border-color: var(--MI_THEME-inputBorderHover); }
		&:focus { border-color: var(--MI_THEME-accent); }
	}

	textarea {
		height: auto;
		padding: 8px 12px;
	}

	input[type=checkbox] { flex: none; width: auto; height: auto; }
	input[type=color] { flex: none; width: 36px; padding: 0; }
	input[type=range] { padding: 0; background: none; border-color: transparent; }
	label { font-size: .9em; }

	.row { flex-wrap: wrap; gap: 2px; }

	.row, .grid {
		button {
			padding: 6px 10px;
			border-radius: 6px;

			&:hover { background: var(--MI-overlay05); }

			&[aria-pressed=true] {
				color: var(--MI-softAccentText);
				background: var(--MI-softAccentBg);
				box-shadow: inset 0 0 0 0.5px var(--MI-softAccentBorder);
			}
		}
	}

	footer button {
		padding: 7px 14px;
		font-size: 95%;
		border-radius: 5px;
		background: var(--MI_THEME-buttonBg);
		transition: background 0.1s ease;

		&:not(:disabled):hover { background: var(--MI_THEME-buttonHoverBg); }

		&[type=submit] {
			font-weight: bold;
			color: var(--MI_THEME-fgOnAccent);
			background: var(--MI_THEME-accent);

			&:not(:disabled):hover { background: hsl(from var(--MI_THEME-accent) h s calc(l + 5)); }
		}

		&:disabled { opacity: .7; }
	}

	.grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 2px; max-height: 170px; overflow: auto; }
	small { display: block; font-size: 85%; opacity: .7; }

	@media (prefers-reduced-motion: reduce) {
		.preview * { animation: none !important; }
	}

	.preview {
		padding: 24px;
		text-align: center;
		overflow: clip;
		background: var(--MI_THEME-panel);
		border-radius: 8px;
	}

	code {
		font-family: var(--MI-font-monospace);
		font-size: .9em;
		opacity: .7;
	}

	code, .preview { overflow-wrap: anywhere; max-height: 110px; overflow-y: auto; white-space: pre-wrap; }

	@media (max-width: 550px) {
		margin: auto 0 0;
		width: 100%;
		max-width: 100%;
		border-radius: var(--MI-radius) var(--MI-radius) 0 0;

		footer { padding-bottom: max(12px, env(safe-area-inset-bottom)); }
	}
}
</style>
