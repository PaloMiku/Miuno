<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
	<div :class="$style.settingsBody">
		<section :class="$style.settingsSection">
			<h3><i class="ti ti-typography"></i>{{ t.readerFont }}</h3>
			<div :class="$style.preview" :style="previewStyle">
				<span>{{ t.readerFontSample }}</span>
				<span>Starlight 123</span>
			</div>
			<div :class="$style.fontPairs">
				<button
					v-for="pair in fontPairs"
					:key="pair.label"
					type="button"
					class="_button"
					:class="[$style.fontPair, { [$style.fontPairActive]: reader.defaultFont === pair.defaultFont && reader.cjkFont === pair.cjkFont }]"
					:aria-pressed="reader.defaultFont === pair.defaultFont && reader.cjkFont === pair.cjkFont"
					@click="applyFontPair(pair)"
				>
					{{ pair.label }}
				</button>
			</div>
			<div :class="$style.fontSelectors">
				<MkSelect v-model="reader.defaultFont" :items="defaultFontOptions" large>
					<template #label>{{ t.readerDefaultFont }}</template>
				</MkSelect>
				<MkSelect v-model="reader.cjkFont" :items="cjkFontOptions" large>
					<template #label>{{ t.readerCjkFont }}</template>
				</MkSelect>
			</div>
			<div :class="$style.fontSwitches">
				<MkSwitch v-for="option in fontSwitches" :key="option.key" v-model="reader[option.key]">
					<template #label>{{ option.label }}</template>
				</MkSwitch>
			</div>
		</section>
		<section :class="$style.settingsSection">
			<h3><i class="ti ti-layout"></i>{{ t.readerLayout }}</h3>
			<MkSelect v-model="layoutModel" :items="layoutOptions" large>
				<template #label>{{ t.readerLayoutMode }}</template>
			</MkSelect>
			<MkSelect v-model="reader.pageTurn" :items="pageTurnOptions" large>
				<template #label>{{ t.readerPageTurn }}</template>
			</MkSelect>
			<MkSwitch v-model="reader.infiniteChapters">
				<template #label>{{ t.readerInfiniteChapters }}</template>
				<template #caption>{{ t.readerInfiniteChaptersDescription }}</template>
			</MkSwitch>
			<MkSwitch v-model="reader.statusBar">
				<template #label>{{ t.readerStatusBar }}</template>
			</MkSwitch>
			<div :class="$style.steppers">
				<div v-for="item in ranges" :key="item.key" :class="$style.stepperRow">
					<span :class="$style.stepperLabel">{{ item.label }}</span>
					<div :class="$style.stepper">
						<button
							type="button"
							class="_button"
							:class="$style.stepperButton"
							:disabled="reader[item.key] <= item.min"
							:aria-label="`- ${item.label}`"
							@click="stepSetting(item.key, -item.step, item.min, item.max)"
						>
							<i class="ti ti-minus"></i>
						</button>
						<span :class="$style.stepperValue" aria-live="polite">{{ item.format(reader[item.key]) }}</span>
						<button
							type="button"
							class="_button"
							:class="$style.stepperButton"
							:disabled="reader[item.key] >= item.max"
							:aria-label="`+ ${item.label}`"
							@click="stepSetting(item.key, item.step, item.min, item.max)"
						>
							<i class="ti ti-plus"></i>
						</button>
					</div>
				</div>
			</div>
		</section>
		<section :class="$style.settingsSection">
			<h3><i class="ti ti-align-left"></i>{{ t.readerParagraph }}</h3>
			<MkRadios v-model="reader.textAlign" :options="alignOptions">
				<template #label>{{ t.textAlign }}</template>
			</MkRadios>
			<MkSwitch v-model="reader.paragraphIndent">
				<template #label>{{ t.paragraphIndent }}</template>
				<template #caption>{{ t.paragraphIndentDescription }}</template>
			</MkSwitch>
			<MkSelect v-if="comments" v-model="reader.badges" :items="badgeOptions" large>
				<template #label>{{ t.readerBadges }}</template>
			</MkSelect>
			<MkSelect v-model="reader.chineseConversion" :items="chineseConversionOptions" large>
				<template #label>{{ t.readerChineseConversion }}</template>
			</MkSelect>
		</section>
	</div>

	<footer :class="$style.settingsFooter">
		<MkButton full rounded @click="resetReaderSettings">
			<i class="ti ti-refresh"></i> {{ t.resetSettings }}
		</MkButton>
	</footer>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import { cjkFonts, defaultFonts, readerFontFamily } from './readerFonts.js';
import { DEFAULT_READER_PREFERENCES } from './reader.js';
import { localFontCssValue, localFontDisplayName, localFontOptionValue, queryLocalFonts } from './localFonts.js';
import type { LocalFontInfo } from './localFonts.js';
import type { ReaderCjkFont, ReaderDefaultFont, ReaderLayout, ReaderPageTurn, ReaderPreferences } from './reader.js';
import MkButton from '@/components/MkButton.vue';
import MkRadios from '@/components/MkRadios.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	reader: ReaderPreferences;
	comments: boolean;
}>();

const reader = props.reader;
const t = i18n.ts._novels;
const localFonts = ref<LocalFontInfo[]>([]);
let localFontsLoading = false;

const badgeOptions: { value: ReaderPreferences['badges']; label: string }[] = [
	{ value: 'always', label: t.readerAlways },
	{ value: 'interact', label: t.readerInteract },
	{ value: 'hidden', label: t.readerHidden },
];
const chineseConversionOptions: { value: ReaderPreferences['chineseConversion']; label: string }[] = [
	{ value: 'none', label: t.readerChineseConversionNone },
	{ value: 'simplified', label: t.readerChineseConversionSimplified },
	{ value: 'traditional', label: t.readerChineseConversionTraditional },
];

function appendLocalFontOptions<T extends string>(presets: readonly { value: T; label: string }[], current: T): { value: T; label: string }[] {
	const options = [...presets];
	for (const font of localFonts.value) {
		options.push({ value: localFontOptionValue(font) as T, label: font.label });
	}
	const cssValue = localFontCssValue(current);
	if (cssValue != null && !options.some(option => option.value === current)) {
		options.push({ value: current, label: localFontDisplayName(cssValue) });
	}
	return options;
}

const defaultFontOptions = computed(() => appendLocalFontOptions<ReaderDefaultFont>(defaultFonts, reader.defaultFont));
const cjkFontOptions = computed(() => appendLocalFontOptions<ReaderCjkFont>(cjkFonts, reader.cjkFont));
const fontPairs = [
	{ label: t.readerFontClassic, defaultFont: 'literata', cjkFont: 'hanSerif' },
	{ label: t.readerFontRelaxed, defaultFont: 'sourceSerif', cjkFont: 'wenKai' },
	{ label: t.readerFontModern, defaultFont: 'inter', cjkFont: 'hanSans' },
	{ label: t.readerFontLightNovel, defaultFont: 'nunito', cjkFont: 'hanRounded' },
	{ label: t.readerFontLiterary, defaultFont: 'literata', cjkFont: 'zhuque' },
] as const;

function applyFontPair(pair: typeof fontPairs[number]): void {
	reader.defaultFont = pair.defaultFont;
	reader.cjkFont = pair.cjkFont;
}

const alignOptions = [
	{ value: 'start', label: t.textAlignStart, icon: 'ti ti-align-left' },
	{ value: 'justify', label: t.textAlignJustify, icon: 'ti ti-align-justified' },
];

const pageTurnOptions: { value: ReaderPageTurn; label: string }[] = [
	{ value: 'horizontal-scroll', label: t.readerPageTurnHorizontalScroll },
	{ value: 'vertical-scroll', label: t.readerPageTurnVerticalScroll },
	{ value: 'horizontal-paged', label: t.readerPageTurnHorizontalPaged },
	{ value: 'vertical-paged', label: t.readerPageTurnVerticalPaged },
];

const layoutOptions = computed<{ value: ReaderLayout; label: string }[]>(() => [
	{ value: 'default', label: t.readerLayoutDefault },
	{ value: 'kookit', label: t.readerLayoutKookit },
	{ value: 'heti', label: t.readerLayoutHeti },
	{ value: 'han', label: t.readerLayoutHan },
	{ value: 'typo', label: t.readerLayoutTypo },
	{ value: 'tufte', label: t.readerLayoutTufte },
	{ value: 'typebase', label: t.readerLayoutTypebase },
]);

const layoutPresets: Record<ReaderLayout, Pick<ReaderPreferences, 'lineHeight' | 'letterSpacing' | 'paragraphSpacing' | 'textAlign' | 'paragraphIndent'>> = {
	default: { lineHeight: 1.9, letterSpacing: 0.01, paragraphSpacing: 0.8, textAlign: 'start', paragraphIndent: false },
	kookit: { lineHeight: 1.6, letterSpacing: 0, paragraphSpacing: 0, textAlign: 'justify', paragraphIndent: false },
	heti: { lineHeight: 1.5, letterSpacing: 0.02, paragraphSpacing: 0.9, textAlign: 'justify', paragraphIndent: false },
	han: { lineHeight: 1.7, letterSpacing: 0.02, paragraphSpacing: 0.6, textAlign: 'justify', paragraphIndent: false },
	typo: { lineHeight: 1.8, letterSpacing: 0.01, paragraphSpacing: 0.8, textAlign: 'justify', paragraphIndent: false },
	tufte: { lineHeight: 1.7, letterSpacing: 0, paragraphSpacing: 1, textAlign: 'start', paragraphIndent: false },
	typebase: { lineHeight: 1.5, letterSpacing: 0, paragraphSpacing: 0.8, textAlign: 'start', paragraphIndent: false },
};

const layoutModel = computed({
	get: () => reader.layout,
	set: (layout: ReaderLayout) => {
		reader.layout = layout;
		Object.assign(reader, layoutPresets[layout]);
	},
});

const fontSwitches = [
	{ key: 'bold', label: t.readerFontBold },
	{ key: 'italic', label: t.readerFontItalic },
	{ key: 'underline', label: t.readerFontUnderline },
	{ key: 'textShadow', label: t.readerFontShadow },
	{ key: 'textColoring', label: t.readerTextColoring },
] as const;

const previewStyle = computed(() => ({
	fontFamily: readerFontFamily(reader),
	fontSize: `${reader.fontSize}px`,
	lineHeight: reader.lineHeight,
	letterSpacing: `${reader.letterSpacing}em`,
	fontWeight: reader.bold ? 700 : 400,
	fontStyle: reader.italic ? 'italic' : 'normal',
	textDecoration: reader.underline ? 'underline' : 'none',
	textShadow: reader.textShadow ? '0 1px 2px rgb(0 0 0 / 35%)' : 'none',
}));

const ranges = [
	{ key: 'fontSize', label: t.fontSize, min: 14, max: 32, step: 1, format: (value: number) => `${Math.round(value)} px` },
	{ key: 'lineHeight', label: t.lineHeight, min: 1.4, max: 3, step: 0.1, format: (value: number) => value.toFixed(1) },
	{ key: 'letterSpacing', label: t.letterSpacing, min: 0, max: 0.15, step: 0.01, format: (value: number) => `${value.toFixed(2)} em` },
	{ key: 'width', label: t.readingWidth, min: 560, max: 1100, step: 60, format: (value: number) => `${Math.round(value)} px` },
	{ key: 'paragraphSpacing', label: t.paragraphSpacing, min: 0, max: 1.5, step: 0.1, format: (value: number) => `${value.toFixed(1)} em` },
] as const;
type NumericReaderSetting = typeof ranges[number]['key'];

function stepSetting(key: NumericReaderSetting, delta: number, min: number, max: number): void {
	const next = Math.round((reader[key] + delta) * 100) / 100;
	reader[key] = Math.min(max, Math.max(min, next));
}

async function loadLocalFonts(): Promise<void> {
	if (localFontsLoading || localFonts.value.length > 0) return;
	localFontsLoading = true;
	try {
		localFonts.value = await queryLocalFonts();
	} finally {
		localFontsLoading = false;
	}
}

function resetReaderSettings(): void {
	Object.assign(reader, DEFAULT_READER_PREFERENCES);
}

onMounted(() => {
	void loadLocalFonts();
});
</script>

<style lang="scss" module>
.settingsBody {
	flex: 1;
	min-height: 0;
	padding: 8px 12px 14px;
	overflow: auto;
	overscroll-behavior: contain;
}

.settingsSection {
	display: grid;
	gap: 12px;
	min-width: 0;
	padding: 8px 4px;

	& + & {
		margin-top: 8px;
		padding-top: 8px;
	}

	h3 {
		display: flex;
		align-items: center;
		gap: 6px;
		margin: 0;
		color: color-mix(in srgb, var(--MI_THEME-fg) 68%, transparent);
		font-size: 0.86em;
		font-weight: 600;
	}

	h3 i {
		font-size: 0.95em;
		opacity: 0.75;
	}
}

.preview {
	display: grid;
	place-content: center;
	min-height: 84px;
	padding: 12px;
	border-radius: var(--MI-radius);
	background: var(--MI_THEME-panel);
	text-align: center;
	overflow-wrap: anywhere;

	span + span {
		font-size: 0.85em;
		opacity: 0.75;
	}
}

.fontPairs {
	display: grid;
	grid-template-columns: repeat(6, minmax(0, 1fr));
	gap: 6px;
}

.fontPair {
	grid-column: span 2;
	min-width: 0;
	padding: 3px 6px;
	text-align: center;
	overflow-wrap: anywhere;
	border-radius: 6px;
	border: 0.5px solid transparent;
	color: color-mix(in srgb, var(--MI_THEME-fg) 70%, transparent);
	font-size: 0.8em;
	line-height: 1.4;

	&:nth-last-child(-n + 2) {
		grid-column: span 3;
	}

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.fontPairActive {
	border-color: var(--MI-softAccentBorder);
	background: var(--MI-softAccentBg);
	color: var(--MI_THEME-accent);
}

.fontSelectors {
	display: grid;
	gap: 12px;
	min-width: 0;

	> * {
		min-width: 0;
		overflow-wrap: anywhere;
	}
}

.fontSwitches {
	display: grid;
	gap: 10px;
	min-width: 0;
}

.steppers {
	display: grid;
	gap: 8px;
	min-width: 0;
}

.stepperRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	min-height: 36px;
}

.stepperLabel {
	font-size: 0.86em;
	color: color-mix(in srgb, var(--MI_THEME-fg) 78%, transparent);
}

.stepper {
	display: inline-flex;
	flex-shrink: 0;
	align-items: center;
	border: 0.5px solid var(--MI_THEME-divider);
	border-radius: 8px;
	background: var(--MI_THEME-panel);
}

.stepperButton {
	display: grid;
	place-items: center;
	width: 32px;
	height: 32px;
	border-radius: 7px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 68%, transparent);

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.28;
		cursor: default;
	}
}

.stepperValue {
	min-width: 64px;
	font-size: 0.82em;
	font-variant-numeric: tabular-nums;
	text-align: center;
	white-space: nowrap;
}

.settingsFooter {
	flex-shrink: 0;
	padding: 10px 12px calc(12px + env(safe-area-inset-bottom, 0px));
	border-top: 0.5px solid var(--MI_THEME-divider);
}
</style>
