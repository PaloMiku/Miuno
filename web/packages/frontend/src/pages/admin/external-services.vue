<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/external-services" :label="i18n.ts.externalServices" :keywords="['external', 'services', 'thirdparty']" icon="ti ti-link">
			<div class="_gaps_m">
				<SearchMarker v-slot="slotProps">
					<MkFolder :defaultOpen="slotProps.isParentOfTarget">
						<template #label><SearchLabel>{{ i18n.ts._adminPanel._externalServices.googleAnalytics }}</SearchLabel></template>

						<div class="_gaps_m">
							<SearchMarker>
								<MkInput v-model="googleAnalyticsMeasurementId">
									<template #prefix><i class="ti ti-key"></i></template>
									<template #label><SearchLabel>{{ i18n.ts._adminPanel._externalServices.measurementId }}</SearchLabel></template>
								</MkInput>
							</SearchMarker>

							<MkButton primary @click="save_googleAnalytics">{{ i18n.ts.save }}</MkButton>
						</div>
					</MkFolder>
				</SearchMarker>

				<SearchMarker v-slot="slotProps">
					<MkFolder :defaultOpen="slotProps.isParentOfTarget">
						<template #label><SearchLabel>{{ i18n.ts._adminPanel._externalServices.microsoftClarity }}</SearchLabel></template>

						<div class="_gaps_m">
							<SearchMarker>
								<MkInput v-model="microsoftClarityProjectId">
									<template #prefix><i class="ti ti-key"></i></template>
									<template #label><SearchLabel>{{ i18n.ts._adminPanel._externalServices.projectId }}</SearchLabel></template>
								</MkInput>
							</SearchMarker>

							<MkButton primary @click="save_microsoftClarity">{{ i18n.ts.save }}</MkButton>
						</div>
					</MkFolder>
				</SearchMarker>

				<SearchMarker v-slot="slotProps">
					<MkFolder :defaultOpen="slotProps.isParentOfTarget">
						<template #label><SearchLabel>{{ i18n.ts._adminPanel._externalServices.cloudflareAnalytics }}</SearchLabel></template>

						<div class="_gaps_m">
							<SearchMarker>
								<MkInput v-model="cloudflareAnalyticsToken">
									<template #prefix><i class="ti ti-key"></i></template>
									<template #label><SearchLabel>{{ i18n.ts._adminPanel._externalServices.token }}</SearchLabel></template>
								</MkInput>
							</SearchMarker>

							<MkButton primary @click="save_cloudflareAnalytics">{{ i18n.ts.save }}</MkButton>
						</div>
					</MkFolder>
				</SearchMarker>
			</div>
		</SearchMarker>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, computed } from 'vue';
import type * as Misskey from 'misskey-js';
import MkInput from '@/components/MkInput.vue';
import MkButton from '@/components/MkButton.vue';
import * as os from '@/os.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { fetchInstance } from '@/instance.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import MkFolder from '@/components/MkFolder.vue';

type ExternalServicesMeta = {
	googleAnalyticsMeasurementId: string | null;
	microsoftClarityProjectId?: string | null;
	cloudflareAnalyticsToken?: string | null;
};

const meta = await misskeyApi('admin/meta') as ExternalServicesMeta;

const googleAnalyticsMeasurementId = ref(meta.googleAnalyticsMeasurementId ?? '');
const microsoftClarityProjectId = ref(meta.microsoftClarityProjectId ?? '');
const cloudflareAnalyticsToken = ref(meta.cloudflareAnalyticsToken ?? '');

function save_googleAnalytics() {
	os.apiWithDialog('admin/update-meta', {
		googleAnalyticsMeasurementId: googleAnalyticsMeasurementId.value,
	} as unknown as Misskey.Endpoints['admin/update-meta']['req']).then(() => {
		fetchInstance(true);
	});
}

function save_microsoftClarity() {
	os.apiWithDialog('admin/update-meta', {
		microsoftClarityProjectId: microsoftClarityProjectId.value,
	} as unknown as Misskey.Endpoints['admin/update-meta']['req']).then(() => {
		fetchInstance(true);
	});
}

function save_cloudflareAnalytics() {
	os.apiWithDialog('admin/update-meta', {
		cloudflareAnalyticsToken: cloudflareAnalyticsToken.value,
	} as unknown as Misskey.Endpoints['admin/update-meta']['req']).then(() => {
		fetchInstance(true);
	});
}

const headerActions = computed(() => []);

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.externalServices,
	icon: 'ti ti-link',
}));
</script>
