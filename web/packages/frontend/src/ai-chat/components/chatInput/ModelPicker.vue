<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.picker">
	<div :class="styles.searchHeader">
		<div :class="styles.search">
			<input
				ref="searchInput"
				v-model="query"
				type="search"
				name="model-search"
				:class="styles.searchInput"
				:placeholder="t('modelSearchPlaceholder')"
				:aria-label="t('modelSearchPlaceholder')"
				role="combobox"
				aria-autocomplete="list"
				:aria-expanded="displayRows.length > 0"
				:aria-controls="modelListId"
				:aria-activedescendant="activeOptionId"
				:spellcheck="false"
				autocomplete="off"
				data-1p-ignore
				data-lpignore="true"
				data-bwignore="true"
				data-form-type="other"
				enterkeyhint="search"
				@keydown="onSearchKeydown"
			/>
			<button
				v-if="query"
				type="button"
				:class="styles.searchClear"
				:aria-label="t('modelSearchClear')"
				@mousedown.prevent
				@click="clearQuery"
			>
				<IconCloseOutline16/>
			</button>
		</div>
	</div>

	<div :class="styles.providerTabs" role="group" :aria-label="t('aiProvider')">
		<button
			v-for="item in providerFilters"
			:key="item.value"
			type="button"
			:class="[styles.providerTab, selectedProvider === item.value && styles.providerTabActive]"
			:aria-pressed="selectedProvider === item.value"
			@mousedown.prevent
			@click="selectedProvider = item.value"
		>
			{{ item.label }}
		</button>
	</div>

	<div :class="styles.scroll" @scroll="hideHover">
		<div v-if="loading" :class="styles.notice">
			<IconLoadingOutline16 :class="styles.spin" aria-hidden="true"/>
			<span>{{ t('modelInfoLoading') }}</span>
		</div>
		<template v-else>
			<div v-if="(provider === 'magpie' || selectedProvider === 'magpie') && magpieFailed" :class="[styles.notice, styles.noticeError]">
				<span>{{ t('magpieModelsLoadFailed') }}</span>
				<button type="button" :class="styles.retry" @click="retry">{{ t('modelInfoRetry') }}</button>
			</div>
			<div
				v-if="displayRows.length"
				:id="modelListId"
				role="listbox"
				:aria-label="t('billingModel')"
				:class="styles.list"
			>
				<template v-for="(row, index) in displayRows" :key="`${row.section.key}:${row.item.provider}:${row.item.value}`">
					<div
						v-if="index === 0 || displayRows[index - 1]?.section.key !== row.section.key"
						role="presentation"
						:class="styles.sectionTitle"
					>
						{{ row.section.title }}
					</div>
					<button
						:id="`${id}-model-${index}`"
						type="button"
						role="option"
						:aria-selected="isCurrent(row.item)"
						:class="[
							styles.modelRow,
							isCurrent(row.item) && styles.modelRowActive,
							keyboardActive && index === activeIndex && styles.modelRowKeyboard,
						]"
						@mouseenter="onRowEnter(row.item, $event)"
						@mouseleave="hideHover"
						@focus="onRowFocus(row.item, $event)"
						@blur="hideHover"
						@click="selectModel(row.item)"
					>
						<span :class="styles.modelIcon">
							<ModelLogo :provider="row.item.provider" :modelId="row.item.value"/>
						</span>
						<span :class="styles.modelLabel">
							<span :class="styles.modelName">{{ modelTitle(row.item) }}</span>
							<span v-if="rowMeta(row, index)" :class="styles.modelMeta">{{ rowMeta(row, index) }}</span>
							<span v-if="row.item.meta?.status === 'deprecated'" :class="styles.modelDeprecated">
								· {{ t('modelDeprecated') }}
							</span>
						</span>
					</button>
				</template>
			</div>
			<div v-else :class="styles.empty">{{ t('modelSearchEmpty') }}</div>
			<details v-if="provider === 'deepseek' && !query.trim()" :class="styles.billingDetails">
				<summary>{{ t('billingTitle') }}</summary>
				<BillingInfo :model="current?.value ?? ''" :period="period"/>
			</details>
		</template>
	</div>

	<div v-if="target === 'chat' || provider === 'openrouter'" :class="styles.footer">
		<div v-if="provider === 'openrouter'" :class="styles.upstream">
			<span :class="styles.upstreamLabel">{{ t('openrouterProviderTitle') }}</span>
			<select
				:class="styles.upstreamSelect"
				:value="openrouterProvider ?? ''"
				:aria-label="t('openrouterProviderTitle')"
				@change="onUpstreamChange"
			>
				<option value="">{{ t('openrouterProviderAuto') }}</option>
				<option v-if="showMissingSelected" :value="openrouterProvider">{{ openrouterProvider }}</option>
				<option v-for="endpoint in endpoints" :key="endpoint.tag" :value="endpoint.tag">
					{{ endpointOptionLabel(endpoint) }}
				</option>
			</select>
			<span v-if="endpointsLoading" :class="styles.providerStatus">
				<IconLoadingOutline16 :class="styles.spin" aria-hidden="true"/>
				{{ t('openrouterProviderLoading') }}
			</span>
			<span v-else-if="endpointsFailed" :class="styles.providerStatus">
				{{ t('openrouterProviderLoadFailed') }}
				<button type="button" :class="styles.retry" @click="retryEndpoints">{{ t('modelInfoRetry') }}</button>
			</span>
		</div>
		<div v-if="target === 'chat'" role="group" :aria-label="t('effortTitle')" :class="styles.effort">
			<div :class="styles.segments">
				<label v-for="value in EFFORTS" :key="value">
					<input
						type="radio"
						:name="id + '-effort'"
						:checked="value === effort"
						@change="setEffort(value)"
					/>
					{{ t(EFFORT_LABELS[value]) }}
				</label>
			</div>
		</div>
	</div>

	<Teleport v-if="hovered" :to="teleportTarget">
		<div
			ref="hoverCardRef"
			popover="manual"
			role="tooltip"
			:class="styles.infoCard"
			:style="hoverStyle"
		>
			<div :class="styles.infoHeader">
				<span :class="styles.infoIcon">
					<ModelLogo :provider="hovered.provider" :modelId="hovered.value"/>
				</span>
				<span :class="styles.infoTitle">{{ modelTitle(hovered) }}</span>
			</div>
			<div :class="styles.infoBody">
				<div :class="styles.infoRow">
					<span :class="styles.infoLabel">{{ t('modelInfoProvider') }}</span>
					<span :class="styles.infoValue">{{ providerText(hovered) }}</span>
				</div>
				<div :class="styles.infoRow">
					<span :class="styles.infoLabel">{{ t('modelInfoContext') }}</span>
					<span :class="styles.infoValue">{{ contextValue(hovered.meta) }}</span>
				</div>
				<div v-if="hovered.provider === 'magpie'" :class="styles.infoRow">
					<span :class="styles.infoLabel">{{ t('modelInfoId') }}</span>
					<span :class="styles.infoValue">{{ hovered.value }}</span>
				</div>
				<div :class="styles.infoSeparator"></div>
				<div v-for="capability in capabilities(hovered.meta)" :key="capability.labelKey" :class="styles.infoRow">
					<span :class="styles.infoCapability">
						<i :class="['ti', capability.icon]" aria-hidden="true"></i>
						<span>{{ t(capability.labelKey) }}</span>
					</span>
					<IconCheckOutline16 v-if="capability.enabled" :class="styles.infoCheck" aria-hidden="true"/>
					<span v-else :class="styles.infoDash" aria-hidden="true">—</span>
				</div>
			</div>
		</div>
	</Teleport>
</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { loadModelsDevCatalog } from '../../services/providers/modelsDev.js';
import { fetchMagpieModels } from '../../services/providers/magpie/models.js';
import type { MagpieModel } from '../../services/providers/magpie/models.js';
import { loadOpenRouterEndpoints } from '../../services/providers/openrouter/endpoints.js';
import { isOpenRouterChinaBillingRestrictedModel } from '../../services/providers/openrouter/models.js';
import {
	getModelsForProvider,
	getProviderModel,
	PROVIDER_IDS,
} from '../../services/providers/catalog.js';
import { useBillingPeriod } from '../../services/providers/deepseek/pricing.js';
import {
	recordRecentModel,
	setAIProvider,
	setEditorAiModel,
	setEffort,
	setModel,
	setNoteAssistantModel,
	setOpenRouterProvider,
	useSettings,
} from '../../services/settings.js';
import {
	IconCheckOutline16,
	IconCloseOutline16,
	IconLoadingOutline16,
} from '../base/icons.js';
import { usePortalTarget } from '../base/portal.js';
import ModelLogo from '../base/ModelLogo.vue';
import BillingInfo from './BillingInfo.vue';
import { EFFORT_LABELS, EFFORTS } from './effort.js';
import styles from './ModelSelector.module.css';
import type { CSSProperties } from 'vue';
import type { TranslationKey } from '../../i18n/index.js';
import type { ModelsDevCatalog, ModelsDevModel } from '../../services/providers/modelsDev.js';
import type { ProviderModel } from '../../services/providers/catalog.js';
import type { OpenRouterEndpoint } from '../../services/providers/openrouter/endpoints.js';
import type { ProviderId, ThinkingEffort } from '../../services/providers/types.js';

type PickerModel = ProviderModel & { provider: ProviderId; meta?: MagpieModel };
type PickerSection = { key: string; title: string; showProvider: boolean; items: PickerModel[] };
type DisplayRow = { section: PickerSection; item: PickerModel };

const PROVIDER_LABEL_KEYS: Record<ProviderId, TranslationKey> = {
	deepseek: 'aiProviderDeepSeek',
	openrouter: 'aiProviderOpenRouter',
	magpie: 'aiProviderMagpie',
};

const CAPABILITY_LABELS = {
	image: 'modelInfoImage',
	pdf: 'modelInfoPdf',
	audio: 'modelInfoAudio',
	video: 'modelInfoVideo',
	reasoning: 'modelFeatureReasoning',
	tools: 'modelInfoTools',
} as const satisfies Record<string, TranslationKey>;

const INFO_CARD_WIDTH = 288;
const INFO_CARD_GAP = 8;
const VIEWPORT_MARGIN = 8;

const props = withDefaults(
	defineProps<{
		current: ProviderModel | null
		effort: ThinkingEffort
		target?: 'chat' | 'editor' | 'note'
	}>(),
	{ target: 'chat' },
);
const emit = defineEmits<{ close: [] }>();
const id = useId();
const t = useTranslate();
const portal = usePortalTarget();
const teleportTarget = computed(() => portal.value ?? 'body');
const provider = useSettings((state) => state.aiProvider);
const recentModels = useSettings((state) => state.recentModels);
const openrouterProvider = useSettings((state) => state.openrouterProvider);
const openrouterChinaBillingRegion = useSettings((state) => state.openrouterChinaBillingRegion);
const magpieBaseUrl = useSettings((state) => state.magpieBaseUrl);
const magpieApiKey = useSettings((state) => state.magpieApiKey);
const period = useBillingPeriod();
const searchInput = ref<HTMLInputElement>();
const query = ref('');
const selectedProvider = ref<ProviderId | 'all'>('all');
const activeIndex = ref(-1);
const keyboardActive = ref(false);
const modelListId = `${id}-models`;
const catalog = ref<ModelsDevCatalog | null>(null);
const magpieModels = ref<Record<string, MagpieModel> | null>(null);
const loading = ref(true);
const failed = ref(false);
const magpieFailed = ref(false);
let requestId = 0;
const endpoints = ref<OpenRouterEndpoint[]>([]);
const endpointsLoading = ref(false);
const endpointsFailed = ref(false);
let endpointRequestId = 0;
const hovered = shallowRef<PickerModel | null>(null);
const hoverCardRef = ref<HTMLElement | null>(null);
const hoverStyle = ref<CSSProperties>({ top: '0px', left: '0px', visibility: 'hidden' });

const loadCatalog = async (force = false) => {
	const currentRequest = ++requestId;
	loading.value = true;
	failed.value = false;
	magpieFailed.value = false;
	const [modelsResult, magpieResult] = await Promise.allSettled([
		loadModelsDevCatalog(),
		fetchMagpieModels(magpieBaseUrl.value, magpieApiKey.value, force),
	]);
	if (currentRequest !== requestId) {
		return;
	}
	if (modelsResult.status === 'fulfilled') {
		catalog.value = modelsResult.value;
	} else {
		failed.value = true;
	}
	if (magpieResult.status === 'fulfilled') {
		magpieModels.value = Object.fromEntries(magpieResult.value.map((model) => [model.id, model]));
	} else {
		magpieFailed.value = true;
	}
	loading.value = false;
};

const retry = () => {
	void loadCatalog(true);
};

const loadEndpoints = async (model: string) => {
	const currentRequest = ++endpointRequestId;
	endpointsLoading.value = true;
	endpointsFailed.value = false;
	endpoints.value = [];
	try {
		const data = await loadOpenRouterEndpoints(model);
		if (currentRequest !== endpointRequestId) {
			return;
		}
		endpoints.value = data;
	} catch {
		if (currentRequest !== endpointRequestId) {
			return;
		}
		endpointsFailed.value = true;
	} finally {
		if (currentRequest === endpointRequestId) {
			endpointsLoading.value = false;
		}
	}
};

const retryEndpoints = () => {
	if (!props.current) return;
	void loadEndpoints(props.current.value);
};

const buildModelsForProvider = (providerId: ProviderId): PickerModel[] => {
	const localModels = getModelsForProvider(providerId);
	const providerCatalog = catalog.value?.[providerId] ?? {};
	const localById = new Map(localModels.map((item) => [item.value, item]));
	let entries: PickerModel[];
	if (providerId === 'deepseek') {
		entries = localModels.map((item) => ({
			...item,
			provider: providerId,
			meta: providerCatalog[item.value],
		}));
	} else if (providerId === 'magpie') {
		const magpieCatalog = magpieModels.value ?? {};
		const seen = new Set<string>();
		entries = Object.values(magpieCatalog).map((meta) => {
			seen.add(meta.id);
			const fallback = getProviderModel(providerId, meta.id);
			return {
				provider: providerId,
				value: meta.id,
				short: fallback.short,
				name: meta.name || fallback.name,
				version: '',
				meta,
			};
		});
		const addFallback = (value?: string | null) => {
			if (!value || seen.has(value)) {
				return;
			}
			seen.add(value);
			entries.push({ ...getProviderModel(providerId, value), provider: providerId });
		};
		if (provider.value === 'magpie') {
			addFallback(props.current?.value);
		}
		for (const recent of recentModels.value) {
			if (recent.provider === 'magpie') {
				addFallback(recent.model);
			}
		}
	} else {
		entries = Object.values(providerCatalog).map((meta) => {
			const local = localById.get(meta.id);
			const fallback = getProviderModel(providerId, meta.id);
			return {
				provider: providerId,
				value: meta.id,
				short: fallback.short,
				name: meta.name || fallback.name,
				version: local?.version ?? '',
				meta,
			};
		});
		for (const item of localModels) {
			if (!providerCatalog[item.value]) {
				entries.push({ ...item, provider: providerId });
			}
		}
	}
	return entries.sort((a, b) => {
		const aDeprecated = a.meta?.status === 'deprecated' ? 1 : 0;
		const bDeprecated = b.meta?.status === 'deprecated' ? 1 : 0;
		if (aDeprecated !== bDeprecated) {
			return aDeprecated - bDeprecated;
		}
		const aRelease = a.meta?.release_date ?? '';
		const bRelease = b.meta?.release_date ?? '';
		if (aRelease !== bRelease) {
			return bRelease.localeCompare(aRelease);
		}
		return a.name.localeCompare(b.name);
	});
};

const visibleModelsByProvider = computed<Record<ProviderId, PickerModel[]>>(() => {
	const result = {} as Record<ProviderId, PickerModel[]>;
	for (const providerId of PROVIDER_IDS) {
		let models = buildModelsForProvider(providerId);
		if (providerId === 'openrouter' && openrouterChinaBillingRegion.value) {
			models = models.filter((item) => !isOpenRouterChinaBillingRestrictedModel(item.value));
		}
		result[providerId] = models;
	}
	return result;
});

const providerFilters = computed<{ value: ProviderId | 'all'; label: string }[]>(() => [
	{ value: 'all', label: t('modelProviderAll') },
	...PROVIDER_IDS.map((providerId) => ({
		value: providerId,
		label: t(PROVIDER_LABEL_KEYS[providerId]),
	})),
]);

const recentItems = computed<PickerModel[]>(() => {
	const result: PickerModel[] = [];
	for (const recent of recentModels.value) {
		const found = visibleModelsByProvider.value[recent.provider]?.find((item) => item.value === recent.model);
		if (found) {
			result.push(found);
		}
	}
	return result;
});

const normalizeSearchText = (value: string) => value.toLowerCase();
const compactSearchText = (value: string) => value.replace(/[\s/_.:-]+/g, '');

const matchesQuery = (item: PickerModel, tokens: string[], compactTokens: string[]) => {
	const meta = item.meta;
	const haystack = normalizeSearchText([
		item.value,
		item.name,
		item.short,
		item.version,
		t(PROVIDER_LABEL_KEYS[item.provider]),
		meta?.description,
		meta?.family,
		meta?.magpie?.provider,
		meta?.magpie?.providerLabel,
	].filter((text): text is string => typeof text === 'string').join(' '));
	if (tokens.every((token) => haystack.includes(token))) {
		return true;
	}
	const compactHaystack = compactSearchText(haystack);
	return compactTokens.length > 0 && compactTokens.every((token) => compactHaystack.includes(token));
};

const sections = computed<PickerSection[]>(() => {
	const tokens = normalizeSearchText(query.value).trim().split(/\s+/).filter(Boolean);
	const compactTokens = tokens.map(compactSearchText).filter(Boolean);
	const providerIds = selectedProvider.value === 'all' ? PROVIDER_IDS : [selectedProvider.value];
	if (!tokens.length) {
		const result: PickerSection[] = [];
		if (selectedProvider.value === 'all' && recentItems.value.length) {
			result.push({
				key: 'recent',
				title: t('recentModels'),
				showProvider: true,
				items: recentItems.value,
			});
		}
		for (const providerId of providerIds) {
			const items = visibleModelsByProvider.value[providerId];
			if (items.length) {
				result.push({
					key: providerId,
					title: t(PROVIDER_LABEL_KEYS[providerId]),
					showProvider: false,
					items,
				});
			}
		}
		return result;
	}
	const result: PickerSection[] = [];
	for (const providerId of providerIds) {
		const items = visibleModelsByProvider.value[providerId].filter((item) =>
			matchesQuery(item, tokens, compactTokens),
		);
		if (items.length) {
			result.push({
				key: providerId,
				title: t(PROVIDER_LABEL_KEYS[providerId]),
				showProvider: false,
				items,
			});
		}
	}
	return result;
});

const displayRows = computed<DisplayRow[]>(() =>
	sections.value.flatMap((section) => section.items.map((item) => ({ section, item }))),
);

const activeOptionId = computed(() =>
	activeIndex.value >= 0 && displayRows.value[activeIndex.value]
		? `${id}-model-${activeIndex.value}`
		: undefined,
);

const clearQuery = () => {
	query.value = '';
	keyboardActive.value = false;
	searchInput.value?.focus();
};

const setActiveIndex = (index: number) => {
	const total = displayRows.value.length;
	if (!total) {
		activeIndex.value = -1;
		return;
	}
	const next = ((index % total) + total) % total;
	activeIndex.value = next;
	keyboardActive.value = true;
	void nextTick(() => {
		window.document.getElementById(`${id}-model-${next}`)?.scrollIntoView({ block: 'nearest' });
	});
};

const onSearchKeydown = (event: KeyboardEvent) => {
	if (event.isComposing) {
		return;
	}
	if (event.key === 'Escape' && query.value) {
		event.preventDefault();
		event.stopPropagation();
		clearQuery();
		return;
	}
	if (event.key === 'ArrowDown') {
		event.preventDefault();
		setActiveIndex(activeIndex.value < 0 ? 0 : activeIndex.value + 1);
		return;
	}
	if (event.key === 'ArrowUp') {
		event.preventDefault();
		setActiveIndex(activeIndex.value < 0 ? -1 : activeIndex.value - 1);
		return;
	}
	if (event.key === 'Enter' && activeIndex.value >= 0) {
		const row = displayRows.value[activeIndex.value];
		if (row) {
			event.preventDefault();
			selectModel(row.item);
		}
	}
};

const isCurrent = (item: PickerModel) =>
	item.provider === provider.value && item.value === props.current?.value;

watch(
	displayRows,
	(rows) => {
		const selectedIndex = rows.findIndex((row) => isCurrent(row.item));
		activeIndex.value = selectedIndex >= 0 ? selectedIndex : rows.length ? 0 : -1;
		keyboardActive.value = false;
	},
	{ immediate: true },
);

const modelTitle = (item: PickerModel) =>
	[item.name, item.version].filter(Boolean).join(' ');

const rowMeta = (row: DisplayRow, index: number) => {
	const parts: string[] = [];
	if (row.section.showProvider) {
		parts.push(t(PROVIDER_LABEL_KEYS[row.item.provider]));
	}
	if (row.item.provider === 'magpie') {
		const upstream = magpieProviderText(row.item);
		if (upstream) {
			parts.push(upstream);
		}
	}
	if (
		index >= 0 &&
		row.item.provider === 'openrouter' &&
		isCurrent(row.item) &&
		openrouterProvider.value
	) {
		parts.push(openrouterProvider.value);
	}
	return parts.length ? ` · ${parts.join(' · ')}` : '';
};

const magpieProviderText = (item: PickerModel) =>
	item.meta?.magpie?.providerLabel ?? item.meta?.magpie?.provider ?? '';

const providerText = (item: PickerModel) => {
	const label = t(PROVIDER_LABEL_KEYS[item.provider]);
	if (item.provider === 'magpie') {
		const upstream = magpieProviderText(item);
		return upstream ? `${label} · ${upstream}` : label;
	}
	if (
		item.provider === 'openrouter' &&
		isCurrent(item) &&
		openrouterProvider.value
	) {
		return `${label} · ${openrouterProvider.value}`;
	}
	return label;
};

const contextFormatter = new Intl.NumberFormat('en-US');
const contextValue = (meta?: ModelsDevModel) => {
	const value = meta?.limit?.context;
	return typeof value === 'number' ? contextFormatter.format(value) : '—';
};

const capabilities = (meta?: ModelsDevModel) => {
	const modalities = meta?.modalities?.input ?? [];
	return [
		{ key: 'image', labelKey: CAPABILITY_LABELS.image, icon: 'ti-photo', enabled: modalities.includes('image') },
		{ key: 'pdf', labelKey: CAPABILITY_LABELS.pdf, icon: 'ti-file-text', enabled: modalities.includes('pdf') },
		{ key: 'audio', labelKey: CAPABILITY_LABELS.audio, icon: 'ti-music', enabled: modalities.includes('audio') },
		{ key: 'video', labelKey: CAPABILITY_LABELS.video, icon: 'ti-player-play', enabled: modalities.includes('video') },
		{ key: 'reasoning', labelKey: CAPABILITY_LABELS.reasoning, icon: 'ti-bulb', enabled: meta?.reasoning === true },
		{ key: 'tools', labelKey: CAPABILITY_LABELS.tools, icon: 'ti-terminal-2', enabled: meta?.tool_call === true },
	];
};

const onRowEnter = (item: PickerModel, event: MouseEvent) => {
	showHover(item, event.currentTarget as HTMLElement | null);
};

const onRowFocus = (item: PickerModel, event: FocusEvent) => {
	showHover(item, event.currentTarget as HTMLElement | null);
};

const showHover = (item: PickerModel, row: HTMLElement | null) => {
	if (!row) {
		return;
	}
	const rect = row.getBoundingClientRect();
	hovered.value = item;
	hoverStyle.value = { top: hoverStyle.value.top, left: hoverStyle.value.left, visibility: 'hidden' };
	void nextTick(() => {
		if (hovered.value?.provider !== item.provider || hovered.value?.value !== item.value) {
			return;
		}
		const card = hoverCardRef.value;
		if (!card) {
			return;
		}
		if (typeof card.showPopover === 'function' && !card.matches(':popover-open')) {
			card.showPopover();
		}
		const width = card.offsetWidth || INFO_CARD_WIDTH;
		const height = card.offsetHeight || 300;
		let left = rect.right + INFO_CARD_GAP;
		if (left + width > window.innerWidth - VIEWPORT_MARGIN) {
			const leftSide = rect.left - INFO_CARD_GAP - width;
			left = leftSide >= VIEWPORT_MARGIN
				? leftSide
				: Math.max(VIEWPORT_MARGIN, Math.min(rect.left, window.innerWidth - width - VIEWPORT_MARGIN));
		}
		let top = rect.top - 8;
		if (top + height > window.innerHeight - VIEWPORT_MARGIN) {
			top = window.innerHeight - height - VIEWPORT_MARGIN;
		}
		top = Math.max(VIEWPORT_MARGIN, top);
		hoverStyle.value = {
			top: `${top}px`,
			left: `${left}px`,
			visibility: 'visible',
		};
	});
};

const hideHover = () => {
	hovered.value = null;
};

const selectModel = (item: PickerModel) => {
	const providerChanged = item.provider !== provider.value;
	const modelChanged = item.value !== props.current?.value;
	if (providerChanged) {
		setAIProvider(item.provider);
	}
	if (providerChanged || modelChanged) {
		if (props.target === 'editor') {
			setEditorAiModel(item.value);
		} else if (props.target === 'note') {
			setNoteAssistantModel(item.value);
		} else {
			setModel(item.value);
		}
	}
	recordRecentModel(item.provider, item.value);
	hideHover();
	emit('close');
};

const formatEndpointPrice = (pricing: NonNullable<OpenRouterEndpoint['pricing']>) => {
	const format = (value: number) => `$${Number(value.toFixed(2))}`;
	return `${format(pricing.input)} / ${format(pricing.output)} /M`;
};

const endpointOptionLabel = (endpoint: OpenRouterEndpoint) => (
	endpoint.pricing ? `${endpoint.name} · ${formatEndpointPrice(endpoint.pricing)}` : endpoint.name
);

const onUpstreamChange = (event: Event) => {
	const value = (event.target as HTMLSelectElement).value;
	setOpenRouterProvider(value || null);
};

const showMissingSelected = computed(() => {
	const selected = openrouterProvider.value;
	return !!selected && !endpoints.value.some((endpoint) => endpoint.tag === selected);
});

watch(
	() => [provider.value, props.current?.value] as const,
	([providerId, model]) => {
		if (providerId === 'openrouter' && model) {
			void loadEndpoints(model);
			return;
		}
		endpointRequestId++;
		endpoints.value = [];
		endpointsLoading.value = false;
		endpointsFailed.value = false;
	},
	{ immediate: true },
);

const onWindowResize = () => hideHover();

onMounted(() => {
	void nextTick(() => searchInput.value?.focus({ preventScroll: true }));
	void loadCatalog();
	window.addEventListener('resize', onWindowResize);
});

watch([magpieBaseUrl, magpieApiKey], () => {
	void loadCatalog(true);
});

onBeforeUnmount(() => {
	window.removeEventListener('resize', onWindowResize);
});
</script>
