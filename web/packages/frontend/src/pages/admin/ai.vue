<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/ai" :label="i18n.ts.aiSettings" :keywords="['ai', 'provider', 'feature', 'summary', 'translate']" icon="ti ti-robot">
			<div class="_gaps_m">
				<FormSection :first="true">
					<template #label><SearchLabel>{{ i18n.ts._adminPanel._ai.providers }}</SearchLabel></template>

					<div class="_gaps_m">
						<div v-for="provider in aiProviders" :key="provider.id" class="_panel" :style="{ padding: '16px' }">
							<div class="_gaps_s">
								<MkInput v-model="aiProviderEdits[provider.id].name">
									<template #label>{{ i18n.ts._adminPanel._ai.providerName }}</template>
								</MkInput>
								<MkInput v-model="aiProviderEdits[provider.id].baseUrl" type="url">
									<template #label>{{ i18n.ts._adminPanel._ai.baseUrl }}</template>
								</MkInput>
								<MkInput v-model="aiProviderEdits[provider.id].apiKey" type="password" autocomplete="new-password">
									<template #label>{{ i18n.ts._adminPanel._ai.apiKey }}</template>
									<template #caption>{{ provider.hasApiKey ? i18n.ts._adminPanel._ai.apiKeyKeep : '' }}</template>
								</MkInput>
							</div>
							<div :class="$style.actions">
								<MkButton :wait="testingProviderId === provider.id" @click="testAIProvider(provider)"><i class="ti ti-plug"></i> {{ i18n.ts._adminPanel._ai.testConnection }}</MkButton>
								<MkButton danger @click="deleteAIProvider(provider)"><i class="ti ti-trash"></i> {{ i18n.ts.delete }}</MkButton>
							</div>
						</div>

						<MkFolder>
							<template #label><SearchLabel><i class="ti ti-plus"></i> {{ i18n.ts._adminPanel._ai.addAiProvider }}</SearchLabel></template>
							<div class="_gaps_s">
								<MkInput v-model="newAIProvider.name">
									<template #label>{{ i18n.ts._adminPanel._ai.providerName }}</template>
								</MkInput>
								<MkInput v-model="newAIProvider.baseUrl" type="url" placeholder="https://api.openai.com/v1">
									<template #label>{{ i18n.ts._adminPanel._ai.baseUrl }}</template>
								</MkInput>
								<MkInput v-model="newAIProvider.apiKey" type="password" autocomplete="new-password">
									<template #label>{{ i18n.ts._adminPanel._ai.apiKey }}</template>
								</MkInput>
							</div>
							<div :class="$style.actions">
								<MkButton primary @click="createAIProvider"><i class="ti ti-plus"></i> {{ i18n.ts.add }}</MkButton>
							</div>
						</MkFolder>
					</div>
				</FormSection>

				<FormSection>
					<template #label><SearchLabel>{{ i18n.ts._adminPanel._ai.features }}</SearchLabel></template>

					<div class="_gaps_m">
						<div v-for="feature in featureDraftsList" :key="feature.feature" class="_panel" :style="{ padding: '16px' }">
							<div class="_gaps_s">
								<MkSwitch v-model="feature.enabled">
									<template #label>{{ featureName(feature.feature) }} · {{ i18n.ts._adminPanel._ai.featureEnabled }}</template>
								</MkSwitch>
								<MkInput v-model="feature.limitPerHour" type="number">
									<template #label>{{ i18n.ts._adminPanel._ai.limitPerHour }}</template>
								</MkInput>
								<MkInput v-model="feature.maxInputChars" type="number">
									<template #label>{{ i18n.ts._adminPanel._ai.maxInputChars }}</template>
								</MkInput>

								<div>
									<div style="margin-bottom: 4px;">{{ i18n.ts._adminPanel._ai.routes }}</div>
									<div v-for="(route, index) in feature.routes" :key="index" :class="$style.route">
										<MkSelect v-model="route.providerId" :items="aiProviderOptions" :class="$style.routeProvider">
											<template #label>{{ i18n.ts._adminPanel._ai.provider }}</template>
										</MkSelect>
										<MkInput v-model="route.model" :class="$style.routeModel">
											<template #label>{{ i18n.ts._adminPanel._ai.model }}</template>
										</MkInput>
										<div :class="$style.routeButtons">
											<MkButton small iconOnly :disabled="index === 0" :title="i18n.ts._adminPanel._ai.moveUp" @click="moveAIRoute(feature, index, -1)"><i class="ti ti-arrow-up"></i></MkButton>
											<MkButton small iconOnly :disabled="index === feature.routes.length - 1" :title="i18n.ts._adminPanel._ai.moveDown" @click="moveAIRoute(feature, index, 1)"><i class="ti ti-arrow-down"></i></MkButton>
											<MkButton small iconOnly danger :title="i18n.ts.delete" @click="removeAIRoute(feature, index)"><i class="ti ti-trash"></i></MkButton>
										</div>
									</div>
									<MkButton @click="addAIRoute(feature)"><i class="ti ti-plus"></i> {{ i18n.ts._adminPanel._ai.addRoute }}</MkButton>
								</div>
							</div>
						</div>
					</div>
				</FormSection>
			</div>
		</SearchMarker>
	</div>
	<template #footer>
		<div :class="$style.footer">
			<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 16px;">
				<div class="_buttons">
					<MkButton primary rounded :disabled="!hasChanges" :wait="saving" @click="saveAll"><i class="ti ti-check"></i> {{ i18n.ts.save }}</MkButton>
				</div>
			</div>
		</div>
	</template>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, computed } from 'vue';
import MkInput from '@/components/MkInput.vue';
import MkButton from '@/components/MkButton.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkFolder from '@/components/MkFolder.vue';
import FormSection from '@/components/form/section.vue';
import * as os from '@/os.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';

type AIProvider = {
	id: string;
	name: string;
	baseUrl: string;
	hasApiKey: boolean;
	createdAt: string;
	updatedAt: string;
};

type AIRoute = {
	providerId: string;
	model: string;
};

type AIFeature = {
	feature: 'summary' | 'translate';
	enabled: boolean;
	limitPerHour: number;
	maxInputChars: number;
	routes: AIRoute[];
};

type AIProviderEdit = {
	name: string;
	baseUrl: string;
	apiKey: string;
};

const aiProviders = ref<AIProvider[]>([]);
const aiProviderEdits = ref<Record<string, AIProviderEdit>>({});
const aiFeatureBaselines = ref<Record<string, AIFeature>>({});
const aiFeatureDrafts = ref<Record<string, AIFeature>>({});
const newAIProvider = ref<AIProviderEdit>({ name: '', baseUrl: '', apiKey: '' });
const testingProviderId = ref<string | null>(null);
const saving = ref(false);

const aiProviderOptions = computed(() => aiProviders.value.map(provider => ({
	value: provider.id,
	label: provider.name,
})));

const featureDraftsList = computed(() => Object.values(aiFeatureDrafts.value));

const hasChanges = computed(() => {
	return aiProviders.value.some(isProviderDirty)
		|| Object.values(aiFeatureBaselines.value).some(isFeatureDirty);
});

function errorText(error: unknown): string {
	if (error != null && typeof error === 'object' && 'message' in error) {
		const message = (error as { message?: unknown }).message;
		if (typeof message === 'string') return message;
	}
	return String(error);
}

function cloneFeature(feature: AIFeature): AIFeature {
	return {
		...feature,
		routes: feature.routes.map(route => ({ ...route })),
	};
}

function featureName(feature: AIFeature['feature']): string {
	switch (feature) {
		case 'summary':
			return i18n.ts._adminPanel._ai.featureSummary;
		case 'translate':
			return i18n.ts._adminPanel._ai.featureTranslate;
	}
}

function isProviderDirty(provider: AIProvider): boolean {
	const edit = aiProviderEdits.value[provider.id];
	return edit.name !== provider.name
		|| edit.baseUrl !== provider.baseUrl
		|| edit.apiKey !== '';
}

function routesEqual(a: AIRoute[], b: AIRoute[]): boolean {
	if (a.length !== b.length) return false;
	return a.every((route, index) => {
		const other = b[index];
		return route.providerId === other.providerId && route.model === other.model;
	});
}

function isFeatureDirty(baseline: AIFeature): boolean {
	const draft = aiFeatureDrafts.value[baseline.feature];
	return draft.enabled !== baseline.enabled
		|| draft.limitPerHour !== baseline.limitPerHour
		|| draft.maxInputChars !== baseline.maxInputChars
		|| !routesEqual(draft.routes, baseline.routes);
}

async function refreshAI(): Promise<void> {
	const [providers, features] = await Promise.all([
		miunoApi('admin/ai/providers', {}),
		miunoApi('admin/ai/features', {}),
	]) as [AIProvider[], AIFeature[]];
	aiProviders.value = providers;
	const edits: Record<string, AIProviderEdit> = {};
	for (const provider of providers) {
		edits[provider.id] = { name: provider.name, baseUrl: provider.baseUrl, apiKey: '' };
	}
	aiProviderEdits.value = edits;
	const baselines: Record<string, AIFeature> = {};
	const drafts: Record<string, AIFeature> = {};
	for (const feature of features) {
		baselines[feature.feature] = cloneFeature(feature);
		drafts[feature.feature] = cloneFeature(feature);
	}
	aiFeatureBaselines.value = baselines;
	aiFeatureDrafts.value = drafts;
}

async function updateProvider(provider: AIProvider): Promise<void> {
	const edit = aiProviderEdits.value[provider.id];
	const updated = await miunoApi('admin/ai/providers/update', {
		providerId: provider.id,
		name: edit.name,
		baseUrl: edit.baseUrl,
		...(edit.apiKey !== '' ? { apiKey: edit.apiKey } : {}),
	}) as AIProvider;
	const index = aiProviders.value.findIndex(item => item.id === provider.id);
	if (index !== -1) aiProviders.value[index] = updated;
	aiProviderEdits.value[provider.id] = { name: updated.name, baseUrl: updated.baseUrl, apiKey: '' };
}

async function updateFeature(baseline: AIFeature): Promise<void> {
	const draft = aiFeatureDrafts.value[baseline.feature];
	const updated = await miunoApi('admin/ai/features/update', {
		feature: draft.feature,
		enabled: draft.enabled,
		limitPerHour: draft.limitPerHour,
		maxInputChars: draft.maxInputChars,
		routes: draft.routes.map(route => ({ providerId: route.providerId, model: route.model })),
	}) as AIFeature;
	aiFeatureBaselines.value[baseline.feature] = cloneFeature(updated);
	aiFeatureDrafts.value[baseline.feature] = cloneFeature(updated);
}

async function saveAll(): Promise<void> {
	if (saving.value || !hasChanges.value) return;
	const dirtyProviders = aiProviders.value.filter(isProviderDirty);
	const dirtyFeatures = Object.values(aiFeatureBaselines.value).filter(isFeatureDirty);

	saving.value = true;
	const errors: string[] = [];
	try {
		await Promise.all([
			...dirtyProviders.map(provider => updateProvider(provider).catch(error => {
				errors.push(errorText(error));
			})),
			...dirtyFeatures.map(feature => updateFeature(feature).catch(error => {
				errors.push(errorText(error));
			})),
		]);
	} finally {
		saving.value = false;
	}

	if (errors.length > 0) {
		os.alert({ type: 'error', text: errors.join('\n') });
	}
}

async function createAIProvider(): Promise<void> {
	try {
		const created = await miunoApi('admin/ai/providers/create', {
			name: newAIProvider.value.name,
			baseUrl: newAIProvider.value.baseUrl,
			...(newAIProvider.value.apiKey !== '' ? { apiKey: newAIProvider.value.apiKey } : {}),
		}) as AIProvider;
		newAIProvider.value = { name: '', baseUrl: '', apiKey: '' };
		aiProviders.value.push(created);
		aiProviderEdits.value[created.id] = { name: created.name, baseUrl: created.baseUrl, apiKey: '' };
	} catch (error) {
		os.alert({ type: 'error', text: errorText(error) });
	}
}

async function testAIProvider(provider: AIProvider): Promise<void> {
	testingProviderId.value = provider.id;
	try {
		if (isProviderDirty(provider)) {
			await updateProvider(provider);
		}
		const result = await miunoApi('admin/ai/providers/test', { providerId: provider.id }) as { ok: boolean; error?: string };
		if (result.ok) {
			os.alert({ type: 'success', text: i18n.ts._adminPanel._ai.connectionOk });
		} else {
			os.alert({ type: 'error', text: result.error ?? i18n.ts.somethingHappened });
		}
	} catch (error) {
		os.alert({ type: 'error', text: errorText(error) });
	} finally {
		testingProviderId.value = null;
	}
}

async function deleteAIProvider(provider: AIProvider): Promise<void> {
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.ts.delete,
	});
	if (canceled) return;
	try {
		await miunoApi('admin/ai/providers/delete', { providerId: provider.id });
		await refreshAI();
	} catch (error) {
		os.alert({ type: 'error', text: errorText(error) });
	}
}

function addAIRoute(feature: AIFeature): void {
	feature.routes.push({ providerId: aiProviders.value[0]?.id ?? '', model: '' });
}

function removeAIRoute(feature: AIFeature, index: number): void {
	feature.routes.splice(index, 1);
}

function moveAIRoute(feature: AIFeature, index: number, direction: -1 | 1): void {
	const target = index + direction;
	if (target < 0 || target >= feature.routes.length) return;
	const [route] = feature.routes.splice(index, 1);
	feature.routes.splice(target, 0, route);
}

refreshAI().catch((error: unknown) => {
	os.alert({ type: 'error', text: errorText(error) });
});

const headerActions = computed(() => []);

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.aiSettings,
	icon: 'ti ti-robot',
}));
</script>

<style lang="scss" module>
.actions {
	display: flex;
	gap: 8px;
	margin-top: 12px;
	flex-wrap: wrap;
}

.route {
	display: flex;
	gap: 8px;
	align-items: flex-end;
	margin-bottom: 8px;
	flex-wrap: wrap;
}

.routeProvider {
	min-width: 180px;
}

.routeModel {
	flex: 1;
	min-width: 160px;
}

.routeButtons {
	display: flex;
	gap: 4px;
}

.footer {
	-webkit-backdrop-filter: var(--MI-blur, blur(15px));
	backdrop-filter: var(--MI-blur, blur(15px));
}
</style>
