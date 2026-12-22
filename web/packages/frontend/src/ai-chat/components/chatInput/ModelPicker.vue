<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.picker">
	<div :class="styles.header">
		<div role="tablist" :aria-label="t('aiProvider')" :class="styles.tabs">
			<button
				v-for="item in PROVIDER_IDS"
				:key="item"
				type="button"
				role="tab"
				:aria-selected="item === provider"
				:class="[styles.tab, item === provider && styles.tabActive]"
				@click="selectProvider(item)"
			>
				<span :class="styles.providerIcon" aria-hidden="true"><ModelLogo :provider="item"/></span>

				{{ t(PROVIDER_LABEL_KEYS[item]) }}
			</button>
		</div>
	</div>

	<div :class="styles.body">
		<aside v-if="provider === 'openrouter'" :class="styles.providersPane">
			<div :class="styles.paneHeader">
				<span :class="styles.paneTitle">{{ t('openrouterProviderTitle') }}</span>
				<span v-if="endpointsLoading" :class="styles.providerStatus">
					<IconLoadingOutline16 :class="styles.spin" aria-hidden="true"/>
					{{ t('openrouterProviderLoading') }}
				</span>
			</div>
			<div :class="styles.providerScroll">
				<div role="listbox" :aria-label="t('openrouterProviderTitle')" :class="styles.providerList">
					<button
						type="button"
						role="option"
						:aria-selected="openrouterProvider === null"
						:class="[styles.providerRow, openrouterProvider === null && styles.providerRowActive]"
						@click="selectUpstreamProvider(null)"
					>
						<span :class="styles.providerBody">
							<span :class="styles.providerName">{{ t('openrouterProviderAuto') }}</span>
						</span>
						<IconCheckOutline16
							v-if="openrouterProvider === null"
							:class="styles.check"
							aria-hidden="true"
						/>
					</button>
					<button
						v-if="showMissingSelected"
						type="button"
						role="option"
						:aria-selected="true"
						:class="[styles.providerRow, styles.providerRowActive]"
						@click="selectUpstreamProvider(openrouterProvider)"
					>
						<span :class="styles.providerBody">
							<span :class="styles.providerName">{{ openrouterProvider }}</span>
						</span>
						<IconCheckOutline16 :class="styles.check" aria-hidden="true"/>
					</button>
					<button
						v-for="endpoint in endpoints"
						:key="endpoint.tag"
						type="button"
						role="option"
						:aria-selected="openrouterProvider === endpoint.tag"
						:class="[styles.providerRow, openrouterProvider === endpoint.tag && styles.providerRowActive]"
						@click="selectUpstreamProvider(endpoint.tag)"
					>
						<span :class="styles.providerBody">
							<span :class="styles.providerName">{{ endpoint.name }}</span>
							<span :class="styles.providerMeta">
								<span>{{ endpoint.tag }}</span>
								<span v-if="endpointPricingText(endpoint)">· {{ endpointPricingText(endpoint) }}</span>
							</span>
						</span>
						<IconCheckOutline16
							v-if="openrouterProvider === endpoint.tag"
							:class="styles.check"
							aria-hidden="true"
						/>
					</button>
				</div>
				<div v-if="endpointsFailed" :class="[styles.notice, styles.noticeError]">
					<span>{{ t('openrouterProviderLoadFailed') }}</span>
					<button type="button" :class="styles.retry" @click="retryEndpoints">{{ t('modelInfoRetry') }}</button>
				</div>
			</div>
		</aside>

		<section :class="styles.modelsPane">
			<div :class="styles.paneHeader">
				<span :class="styles.paneTitle">{{ t('billingModel') }}</span>
				<span
					v-if="query.trim() && !loading && !failed"
					:class="styles.searchCount"
					aria-live="polite"
					aria-atomic="true"
				>
					{{ t('modelSearchCount', { count: filteredModels.length }) }}
				</span>
			</div>
			<div :class="styles.search">
				<IconSearchOutline16 :class="styles.searchIcon" aria-hidden="true"/>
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
					:aria-expanded="filteredModels.length > 0"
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
			<div :class="styles.scroll">
				<div v-if="loading" :class="styles.notice">
					<IconLoadingOutline16 :class="styles.spin" aria-hidden="true"/>
					<span>{{ t('modelInfoLoading') }}</span>
				</div>
				<div v-else-if="failed" :class="[styles.notice, styles.noticeError]">
					<span>{{ t('modelInfoLoadFailed') }}</span>
					<button type="button" :class="styles.retry" @click="retry">{{ t('modelInfoRetry') }}</button>
				</div>

				<div
					v-if="filteredModels.length"
					:id="modelListId"
					role="listbox"
					:aria-label="t('billingModel')"
					:class="styles.list"
				>
					<button
						v-for="(item, index) in filteredModels"
						:id="`${id}-model-${index}`"
						:key="item.value"
						type="button"
						role="option"
						:aria-selected="item.value === current?.value"
						:class="[styles.modelRow, item.value === current?.value && styles.modelRowActive, index === activeIndex && styles.modelRowKeyboard]"
						@mouseenter="activeIndex = index"
						@click="selectModel(item.value)"
					>
						<span :class="styles.modelIcon">
							<ModelLogo :provider="provider" :modelId="item.value"/>

						</span>
						<span :class="styles.modelBody">
							<span :class="styles.modelHeader">
								<span :class="styles.modelName">{{ item.name }}</span>
								<span v-if="item.version" :class="styles.version">{{ item.version }}</span>
								<span v-if="item.meta?.status === 'deprecated'" :class="[styles.badge, styles.badgeWarn]">
									{{ t('modelDeprecated') }}
								</span>
								<IconCheckOutline16
									v-if="item.value === current?.value"
									:class="styles.check"
									aria-hidden="true"
								/>
							</span>
							<span :class="styles.modelId">{{ item.value }}</span>
							<span v-if="item.meta?.description" :class="styles.description">
								{{ item.meta.description }}
							</span>
							<span v-if="item.meta" :class="styles.metaLine">
								<span v-if="item.meta.reasoning" :class="styles.badge">{{ t('modelFeatureReasoning') }}</span>
								<span v-if="item.meta.tool_call" :class="styles.badge">{{ t('modelFeatureTools') }}</span>
								<span v-if="hasVision(item.meta)" :class="styles.badge">{{ t('modelFeatureVision') }}</span>
								<span v-if="item.meta.attachment" :class="styles.badge">{{ t('modelFeatureAttachment') }}</span>
								<span v-if="item.meta.open_weights" :class="styles.badge">{{ t('modelFeatureOpenWeights') }}</span>
								<span v-if="contextText(item.meta)" :class="styles.spec">{{ contextText(item.meta) }}</span>
								<span v-if="outputText(item.meta)" :class="styles.spec">{{ outputText(item.meta) }}</span>
								<span v-if="pricingText(item.meta)" :class="styles.spec">{{ pricingText(item.meta) }}</span>
							</span>
						</span>
					</button>
				</div>
				<div v-else :class="styles.empty">{{ t('modelSearchEmpty') }}</div>

				<div v-if="provider === 'deepseek'" :class="styles.billingSection">
					<BillingInfo :model="current?.value ?? ''" :period="period"/>
				</div>
			</div>
		</section>
	</div>

	<div v-if="target === 'chat'" :class="styles.footer">
		<div role="group" :aria-label="t('effortTitle')" :class="styles.effort">
			<span>{{ t('effortTitle') }}</span>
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
</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { loadModelsDevCatalog } from '../../services/providers/modelsDev.js';
import { loadOpenRouterEndpoints } from '../../services/providers/openrouter/endpoints.js';
import { isOpenRouterChinaBillingRestrictedModel } from '../../services/providers/openrouter/models.js';
import {
	getModelsForProvider,
	getProviderModel,
	PROVIDER_IDS,
} from '../../services/providers/catalog.js';
import { useBillingPeriod } from '../../services/providers/deepseek/pricing.js';
import {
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
	IconSearchOutline16,
} from '../base/icons.js';
import ModelLogo from '../base/ModelLogo.vue';
import BillingInfo from './BillingInfo.vue';
import { EFFORT_LABELS, EFFORTS } from './effort.js';
import styles from './ModelSelector.module.css';
import type { TranslationKey } from '../../i18n/index.js';
import type { ModelsDevCatalog, ModelsDevModel } from '../../services/providers/modelsDev.js';
import type { ProviderModel } from '../../services/providers/catalog.js';
import type { OpenRouterEndpoint } from '../../services/providers/openrouter/endpoints.js';
import type { ProviderId, ThinkingEffort } from '../../services/providers/types.js';

type PickerModel = ProviderModel & { meta?: ModelsDevModel };

const PROVIDER_LABEL_KEYS: Record<ProviderId, TranslationKey> = {
	deepseek: 'aiProviderDeepSeek',
	openrouter: 'aiProviderOpenRouter',
};

const props = withDefaults(
	defineProps<{
		current: ProviderModel | null
		effort: ThinkingEffort
		target?: 'chat' | 'editor' | 'note'
	}>(),
	{ target: 'chat' },
);
const id = useId();
const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const openrouterProvider = useSettings((state) => state.openrouterProvider);
const openrouterChinaBillingRegion = useSettings((state) => state.openrouterChinaBillingRegion);
const period = useBillingPeriod();
const searchInput = ref<HTMLInputElement>();
const query = ref('');
const activeIndex = ref(-1);
const modelListId = `${id}-models`;
const catalog = ref<ModelsDevCatalog | null>(null);
const loading = ref(true);
const failed = ref(false);
let requestId = 0;
const endpoints = ref<OpenRouterEndpoint[]>([]);
const endpointsLoading = ref(false);
const endpointsFailed = ref(false);
let endpointRequestId = 0;

const loadCatalog = async () => {
	const currentRequest = ++requestId;
	loading.value = true;
	failed.value = false;
	try {
		const data = await loadModelsDevCatalog();
		if (currentRequest !== requestId) {
			return;
		}
		catalog.value = data;
	} catch {
		if (currentRequest !== requestId) {
			return;
		}
		failed.value = true;
	} finally {
		if (currentRequest === requestId) {
			loading.value = false;
		}
	}
};

const retry = () => {
	void loadCatalog();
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

const localModels = computed(() => getModelsForProvider(provider.value));
const providerCatalog = computed(() => catalog.value?.[provider.value] ?? {});

const allModels = computed<PickerModel[]>(() => {
	const localById = new Map(localModels.value.map((item) => [item.value, item]));
	if (provider.value === 'deepseek') {
		return localModels.value.map((item) => ({
			...item,
			meta: providerCatalog.value[item.value],
		}));
	}
	const entries: PickerModel[] = Object.values(providerCatalog.value).map((meta) => {
		const local = localById.get(meta.id);
		const fallback = getProviderModel(provider.value, meta.id);
		return {
			value: meta.id,
			short: fallback.short,
			name: meta.name || fallback.name,
			version: local?.version ?? '',
			meta,
		};
	});
	for (const item of localModels.value) {
		if (!providerCatalog.value[item.value]) {
			entries.push({ ...item });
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
});

const visibleModels = computed(() => {
	if (provider.value !== 'openrouter' || !openrouterChinaBillingRegion.value) {
		return allModels.value;
	}
	return allModels.value.filter((item) => !isOpenRouterChinaBillingRestrictedModel(item.value));
});

const normalizeSearchText = (value: string) => value.toLowerCase();
const compactSearchText = (value: string) => value.replace(/[\s/_.:-]+/g, '');

const filteredModels = computed(() => {
	const tokens = normalizeSearchText(query.value).trim().split(/\s+/).filter(Boolean);
	if (!tokens.length) {
		return visibleModels.value;
	}
	const compactTokens = tokens.map(compactSearchText).filter(Boolean);
	return visibleModels.value.filter((item) => {
		const meta = item.meta;
		const haystack = normalizeSearchText([
			item.value,
			item.name,
			item.short,
			item.version,
			meta?.description,
			meta?.family,
		].filter((text): text is string => typeof text === 'string').join(' '));
		if (tokens.every((token) => haystack.includes(token))) {
			return true;
		}
		const compactHaystack = compactSearchText(haystack);
		return compactTokens.length > 0 && compactTokens.every((token) => compactHaystack.includes(token));
	});
});

const activeOptionId = computed(() =>
	activeIndex.value >= 0 && filteredModels.value[activeIndex.value]
		? `${id}-model-${activeIndex.value}`
		: undefined,
);

const clearQuery = () => {
	query.value = '';
	searchInput.value?.focus();
};

const setActiveIndex = (index: number) => {
	const total = filteredModels.value.length;
	if (!total) {
		activeIndex.value = -1;
		return;
	}
	const next = ((index % total) + total) % total;
	activeIndex.value = next;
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
		const item = filteredModels.value[activeIndex.value];
		if (item) {
			event.preventDefault();
			selectModel(item.value);
		}
	}
};

watch(
	filteredModels,
	(items) => {
		const selectedIndex = items.findIndex((item) => item.value === props.current?.value);
		activeIndex.value = selectedIndex >= 0 ? selectedIndex : items.length ? 0 : -1;
	},
	{ immediate: true },
);

const selectProvider = (next: ProviderId) => {
	if (provider.value === next) {
		return;
	}
	setAIProvider(next);
	query.value = '';
};

const selectUpstreamProvider = (tag: string | null) => {
	setOpenRouterProvider(tag);
};

const selectModel = (value: string) => {
	if (value === props.current?.value) {
		return;
	}
	if (props.target === 'editor') {
		setEditorAiModel(value);
	} else if (props.target === 'note') {
		setNoteAssistantModel(value);
	} else {
		setModel(value);
	}
};

const compactNumber = new Intl.NumberFormat('en-US', {
	notation: 'compact',
	maximumFractionDigits: 1,
});
const costFormatters = new Map<number, Intl.NumberFormat>();

const formatTokens = (value: number) => compactNumber.format(value);
const formatCost = (value: number) => {
	const digits = value > 0 && value < 0.01 ? 4 : value > 0 && value < 1 ? 3 : 2;
	let formatter = costFormatters.get(digits);
	if (!formatter) {
		formatter = new Intl.NumberFormat('en-US', {
			style: 'currency',
			currency: 'USD',
			minimumFractionDigits: 2,
			maximumFractionDigits: digits,
		});
		costFormatters.set(digits, formatter);
	}
	return formatter.format(value);
};

const hasVision = (meta?: ModelsDevModel) => meta?.modalities?.input?.includes('image') === true;

const contextText = (meta?: ModelsDevModel) => {
	const value = meta?.limit?.context;
	return typeof value === 'number' ? t('modelContextLimit', { value: formatTokens(value) }) : '';
};

const outputText = (meta?: ModelsDevModel) => {
	const value = meta?.limit?.output;
	return typeof value === 'number' ? t('modelOutputLimit', { value: formatTokens(value) }) : '';
};

const pricingText = (meta?: ModelsDevModel) => {
	const input = meta?.cost?.input;
	const output = meta?.cost?.output;
	if (typeof input !== 'number' && typeof output !== 'number') {
		return '';
	}
	return t('modelPricing', {
		input: formatCost(input ?? 0),
		output: formatCost(output ?? 0),
	});
};

const endpointPricingText = (endpoint: OpenRouterEndpoint) => {
	if (!endpoint.pricing) {
		return '';
	}
	return t('modelPricing', {
		input: formatCost(endpoint.pricing.input),
		output: formatCost(endpoint.pricing.output),
	});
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

onMounted(() => {
	void nextTick(() => searchInput.value?.focus({ preventScroll: true }));
	void loadCatalog();
});
</script>
