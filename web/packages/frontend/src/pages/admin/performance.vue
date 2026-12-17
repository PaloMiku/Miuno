<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/performance" :label="i18n.ts.performance" :keywords="searchKeywords" icon="ti ti-bolt">
			<div class="_gaps">
				<div v-if="saveFeedback !== 'none'" role="status" aria-live="polite" :class="[$style.saveFeedback, saveFeedback === 'pending' ? $style.saveFeedbackPending : $style.saveFeedbackConfirmed]">
					<i :class="saveFeedback === 'pending' ? 'ti ti-clock' : 'ti ti-check'"></i>
					<span>{{ saveFeedback === 'pending' ? i18n.ts._performance.savedRuntimePending : i18n.ts._performance.savedRuntimeConfirmed }}</span>
					<MkButton v-if="saveFeedback === 'pending'" small @click="requestPerfNow">{{ i18n.ts._performance.refreshStatus }}</MkButton>
				</div>

				<template v-if="metaLoading">
					<section :class="$style.panel">
						<div :class="$style.stateLine"><i class="ti ti-loader"></i> {{ i18n.ts.loading }}</div>
					</section>
				</template>
				<template v-else-if="serverConfig == null">
					<section :class="$style.panel">
						<div :class="$style.stateLine">
							<i class="ti ti-alert-triangle"></i> {{ i18n.ts._performance.metaLoadFailed }}
						</div>
						<div :style="{ marginTop: '12px' }">
							<MkButton small @click="loadMeta"><i class="ti ti-refresh"></i> {{ i18n.ts._performance.reloadMeta }}</MkButton>
						</div>
					</section>
				</template>
				<template v-else>
					<MkInfo v-if="conflictFields.length > 0" warn>
						<div :class="$style.conflictBody">
							<strong>{{ i18n.ts._performance.conflictTitle }}</strong>
							<div>{{ i18n.tsx._performance.conflictDescription({ fields: conflictFieldLabels }) }}</div>
							<div :class="$style.conflictActions">
								<MkButton small @click="resolveConflict(false)"><i class="ti ti-refresh"></i> {{ i18n.ts._performance.conflictReload }}</MkButton>
								<MkButton small @click="resolveConflict(true)"><i class="ti ti-edit"></i> {{ i18n.ts._performance.conflictKeepDraft }}</MkButton>
							</div>
						</div>
					</MkInfo>

					<!-- 2. 时间线加速（FTT） -->
					<section v-if="fttForm" id="performance-ftt" :class="$style.section">
						<MkFolder :defaultOpen="true">
							<template #icon><SearchIcon><i class="ti ti-bolt"></i></SearchIcon></template>
							<template #label><SearchLabel>{{ i18n.ts._performance.fttTitle }}</SearchLabel></template>
							<template v-if="fttForm.savedState.enableFanoutTimeline" #suffix>{{ i18n.ts.enabled }}</template>
							<template v-else #suffix>{{ i18n.ts.disabled }}</template>
							<template v-if="fttForm.modified.value" #footer>
								<div :class="$style.footerStack">
									<MkInfo v-if="fttHiddenModifiedLabels.length > 0">{{ i18n.tsx._performance.hiddenModified({ fields: fttHiddenModifiedLabels.join(', ') }) }}</MkInfo>
									<MkFormFooter :form="fttForm" :canSaving="!fttForm.saving.value"/>
								</div>
							</template>

							<div class="_gaps">
								<div :class="$style.caption"><SearchText>{{ i18n.ts._performance.fttDescription }}</SearchText></div>

								<MkInfo v-if="fttForm.error.value" warn>
									{{ fttForm.error.value === 'unknown' ? i18n.ts._performance.saveUnknownFailed : i18n.ts._performance.saveFailedRetry }}
								</MkInfo>

								<SearchMarker :keywords="['enableFanoutTimeline']">
									<MkSwitch v-model="fttForm.state.enableFanoutTimeline" :disabled="fttForm.saving.value">
										<template #label><SearchLabel>{{ i18n.ts._performance.enableFanoutTimelineLabel }}</SearchLabel><span v-if="fttForm.modifiedStates.enableFanoutTimeline" class="_modified">{{ i18n.ts.modified }}</span></template>
										<template #caption><SearchText>{{ i18n.ts._performance.enableFanoutTimelineDescription }}</SearchText></template>
									</MkSwitch>
								</SearchMarker>

								<template v-if="fttForm.state.enableFanoutTimeline">
									<SearchMarker :keywords="['enableFanoutTimelineDbFallback']">
										<MkSwitch v-model="fttForm.state.enableFanoutTimelineDbFallback" :disabled="fttForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._serverSettings.fanoutTimelineDbFallback }}</SearchLabel><span v-if="fttForm.modifiedStates.enableFanoutTimelineDbFallback" class="_modified">{{ i18n.ts.modified }}</span></template>
											<template #caption><SearchText>{{ i18n.ts._performance.fttDbFallbackCurrent }}</SearchText></template>
										</MkSwitch>
									</SearchMarker>

									<div>
										<div :class="$style.subTitle">{{ i18n.ts._performance.capacityTitle }}</div>
										<div :class="$style.caption">{{ i18n.ts._performance.capacityCaption }}</div>
									</div>

									<SearchMarker :keywords="['perLocalUserUserTimelineCacheMax']">
										<MkInput :ref="fttRefSetters.perLocalUserUserTimelineCacheMax" v-model="fttForm.state.perLocalUserUserTimelineCacheMax" type="number" :disabled="fttForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._performance.capacityLocalUser }}</SearchLabel><span v-if="fttForm.modifiedStates.perLocalUserUserTimelineCacheMax" class="_modified">{{ i18n.ts.modified }}</span></template>
										</MkInput>
										<div v-if="fttForm.fieldErrors.perLocalUserUserTimelineCacheMax" :class="$style.fieldError" role="alert"><i class="ti ti-alert-circle"></i> {{ fttForm.fieldErrors.perLocalUserUserTimelineCacheMax }}</div>
									</SearchMarker>

									<SearchMarker :keywords="['perRemoteUserUserTimelineCacheMax']">
										<MkInput :ref="fttRefSetters.perRemoteUserUserTimelineCacheMax" v-model="fttForm.state.perRemoteUserUserTimelineCacheMax" type="number" :disabled="fttForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._performance.capacityRemoteUser }}</SearchLabel><span v-if="fttForm.modifiedStates.perRemoteUserUserTimelineCacheMax" class="_modified">{{ i18n.ts.modified }}</span></template>
										</MkInput>
										<div v-if="fttForm.fieldErrors.perRemoteUserUserTimelineCacheMax" :class="$style.fieldError" role="alert"><i class="ti ti-alert-circle"></i> {{ fttForm.fieldErrors.perRemoteUserUserTimelineCacheMax }}</div>
									</SearchMarker>

									<SearchMarker :keywords="['perUserHomeTimelineCacheMax']">
										<MkInput :ref="fttRefSetters.perUserHomeTimelineCacheMax" v-model="fttForm.state.perUserHomeTimelineCacheMax" type="number" :disabled="fttForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._performance.capacityHome }}</SearchLabel><span v-if="fttForm.modifiedStates.perUserHomeTimelineCacheMax" class="_modified">{{ i18n.ts.modified }}</span></template>
										</MkInput>
										<div v-if="fttForm.fieldErrors.perUserHomeTimelineCacheMax" :class="$style.fieldError" role="alert"><i class="ti ti-alert-circle"></i> {{ fttForm.fieldErrors.perUserHomeTimelineCacheMax }}</div>
									</SearchMarker>

									<SearchMarker :keywords="['perUserListTimelineCacheMax']">
										<MkInput :ref="fttRefSetters.perUserListTimelineCacheMax" v-model="fttForm.state.perUserListTimelineCacheMax" type="number" :disabled="fttForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._performance.capacityList }}</SearchLabel><span v-if="fttForm.modifiedStates.perUserListTimelineCacheMax" class="_modified">{{ i18n.ts.modified }}</span></template>
										</MkInput>
										<div v-if="fttForm.fieldErrors.perUserListTimelineCacheMax" :class="$style.fieldError" role="alert"><i class="ti ti-alert-circle"></i> {{ fttForm.fieldErrors.perUserListTimelineCacheMax }}</div>
									</SearchMarker>
								</template>
							</div>
						</MkFolder>
					</section>

					<!-- 3. 回应缓冲（RBT） -->
					<section v-if="rbtForm" id="performance-rbt" :class="$style.section">
						<MkFolder :defaultOpen="true">
							<template #icon><SearchIcon><i class="ti ti-bolt"></i></SearchIcon></template>
							<template #label><SearchLabel>{{ i18n.ts._performance.rbtTitle }}</SearchLabel></template>
							<template v-if="rbtForm.savedState.enableReactionsBuffering" #suffix>{{ i18n.ts.enabled }}</template>
							<template v-else #suffix>{{ i18n.ts.disabled }}</template>
							<template v-if="rbtForm.modified.value" #footer>
								<MkFormFooter :form="rbtForm" :canSaving="!rbtForm.saving.value"/>
							</template>

							<div class="_gaps">
								<div :class="$style.caption"><SearchText>{{ i18n.ts._performance.rbtDescription }}</SearchText></div>

								<MkInfo v-if="rbtForm.error.value" warn>
									{{ rbtForm.error.value === 'unknown' ? i18n.ts._performance.saveUnknownFailed : i18n.ts._performance.saveFailedRetry }}
								</MkInfo>

								<SearchMarker :keywords="['enableReactionsBuffering']">
									<MkSwitch v-model="rbtForm.state.enableReactionsBuffering" :disabled="rbtForm.saving.value">
										<template #label><SearchLabel>{{ i18n.ts._performance.rbtEnableLabel }}</SearchLabel><span v-if="rbtForm.modifiedStates.enableReactionsBuffering" class="_modified">{{ i18n.ts.modified }}</span></template>
										<template #caption><SearchText>{{ i18n.ts._performance.rbtDescription }}</SearchText></template>
									</MkSwitch>
								</SearchMarker>

								<MkInfo v-if="rbtDisableDraftWarning" warn>{{ rbtDisableDraftWarning }}</MkInfo>
							</div>
						</MkFolder>
					</section>

					<!-- 4. 其他性能设置 -->
					<section id="performance-other" :class="$style.section">
						<div :class="$style.panel">
							<h3 :class="$style.sectionTitle"><i class="ti ti-adjustments"></i> {{ i18n.ts._performance.otherSettings }}</h3>

							<template v-for="group in instantGroups" :key="group.title">
								<div :class="$style.groupTitle">{{ group.title }}</div>
								<div :class="$style.groupPanel">
									<div v-for="item in group.items" :key="item.key" :class="$style.instantRow">
										<SearchMarker :keywords="[item.key]">
											<MkSwitch
												:modelValue="instantValues[item.key]"
												:disabled="instantSaving[item.key]"
												@update:modelValue="(value) => onInstantChange(item.key, value)"
											>
												<template #label><SearchLabel>{{ item.label }}</SearchLabel></template>
												<template #caption>
													<SearchText>{{ item.caption }}</SearchText>
													<span> {{ i18n.ts._performance.instantSaveHint }}</span>
												</template>
											</MkSwitch>
										</SearchMarker>
										<div v-if="instantErrors[item.key]" :class="$style.inlineError" role="alert">
											<i class="ti ti-alert-triangle"></i>
											<span>{{ i18n.ts._performance.saveFailedRetry }}</span>
											<MkButton small @click="retryInstant(item.key)"><i class="ti ti-refresh"></i> {{ i18n.ts.retry }}</MkButton>
										</div>
									</div>
								</div>
							</template>
						</div>
					</section>

					<section v-if="cleaningForm" id="performance-cleaning" :class="$style.section">
						<MkFolder :defaultOpen="true">
							<template #icon><SearchIcon><i class="ti ti-recycle"></i></SearchIcon></template>
							<template #label><SearchLabel>{{ i18n.ts._serverSettings.remoteNotesCleaning }}</SearchLabel></template>
							<template v-if="cleaningForm.savedState.enableRemoteNotesCleaning" #suffix>{{ i18n.ts.enabled }}</template>
							<template v-else #suffix>{{ i18n.ts.disabled }}</template>
							<template v-if="cleaningForm.modified.value" #footer>
								<div :class="$style.footerStack">
									<MkInfo v-if="cleaningHiddenModifiedLabels.length > 0">{{ i18n.tsx._performance.hiddenModified({ fields: cleaningHiddenModifiedLabels.join(', ') }) }}</MkInfo>
									<MkFormFooter :form="cleaningForm" :canSaving="!cleaningForm.saving.value"/>
								</div>
							</template>

							<div class="_gaps">
								<MkInfo v-if="cleaningForm.error.value" warn>
									{{ cleaningForm.error.value === 'unknown' ? i18n.ts._performance.saveUnknownFailed : i18n.ts._performance.saveFailedRetry }}
								</MkInfo>

								<SearchMarker :keywords="['enableRemoteNotesCleaning']">
									<MkSwitch v-model="cleaningForm.state.enableRemoteNotesCleaning" :disabled="cleaningForm.saving.value">
										<template #label><SearchLabel>{{ i18n.ts._performance.remoteNotesCleaningEnableLabel }}</SearchLabel><span v-if="cleaningForm.modifiedStates.enableRemoteNotesCleaning" class="_modified">{{ i18n.ts.modified }}</span></template>
										<template #caption><SearchText>{{ i18n.ts._serverSettings.remoteNotesCleaning_description }}</SearchText></template>
									</MkSwitch>
								</SearchMarker>

								<div v-if="cleaningForm.state.enableRemoteNotesCleaning" :class="$style.cleaningFields">
									<SearchMarker :keywords="['remoteNotesCleaningExpiryDaysForEachNotes']">
										<MkInput :ref="cleaningRefSetters.remoteNotesCleaningExpiryDaysForEachNotes" v-model="cleaningForm.state.remoteNotesCleaningExpiryDaysForEachNotes" type="number" :disabled="cleaningForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._serverSettings.remoteNotesCleaningExpiryDaysForEachNotes }}</SearchLabel><span v-if="cleaningForm.modifiedStates.remoteNotesCleaningExpiryDaysForEachNotes" class="_modified">{{ i18n.ts.modified }}</span></template>
											<template #suffix>{{ i18n.ts.inDays }}</template>
										</MkInput>
										<div v-if="cleaningForm.fieldErrors.remoteNotesCleaningExpiryDaysForEachNotes" :class="$style.fieldError" role="alert"><i class="ti ti-alert-circle"></i> {{ cleaningForm.fieldErrors.remoteNotesCleaningExpiryDaysForEachNotes }}</div>
									</SearchMarker>

									<SearchMarker :keywords="['remoteNotesCleaningMaxProcessingDurationInMinutes']">
										<MkInput :ref="cleaningRefSetters.remoteNotesCleaningMaxProcessingDurationInMinutes" v-model="cleaningForm.state.remoteNotesCleaningMaxProcessingDurationInMinutes" type="number" :disabled="cleaningForm.saving.value">
											<template #label><SearchLabel>{{ i18n.ts._serverSettings.remoteNotesCleaningMaxProcessingDuration }}</SearchLabel><span v-if="cleaningForm.modifiedStates.remoteNotesCleaningMaxProcessingDurationInMinutes" class="_modified">{{ i18n.ts.modified }}</span></template>
											<template #suffix>{{ i18n.ts.inMinutes }}</template>
										</MkInput>
										<div v-if="cleaningForm.fieldErrors.remoteNotesCleaningMaxProcessingDurationInMinutes" :class="$style.fieldError" role="alert"><i class="ti ti-alert-circle"></i> {{ cleaningForm.fieldErrors.remoteNotesCleaningMaxProcessingDurationInMinutes }}</div>
									</SearchMarker>
								</div>
							</div>
						</MkFolder>
					</section>
				</template>

			</div>
		</SearchMarker>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, shallowRef, reactive, computed, onMounted, onBeforeUnmount, nextTick } from 'vue';
import type { ComputedRef, Reactive, Ref } from 'vue';
import * as os from '@/os.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { fetchInstance } from '@/instance.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import MkSwitch from '@/components/MkSwitch.vue';
import MkFolder from '@/components/MkFolder.vue';
import MkInput from '@/components/MkInput.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkButton from '@/components/MkButton.vue';
import MkFormFooter from '@/components/MkFormFooter.vue';
import { useForm } from '@/composables/use-form.js';
import { useRouter } from '@/router.js';

const fetchAdminMeta = () => miunoApi('admin/meta', {});
type AdminMeta = Awaited<ReturnType<typeof fetchAdminMeta>>;
const fetchPerformanceInfo = () => miunoApi('admin/performance', {});
type PerformanceInfo = Awaited<ReturnType<typeof fetchPerformanceInfo>>;

const trackedKeys = [
	'enableFanoutTimeline',
	'enableFanoutTimelineDbFallback',
	'perLocalUserUserTimelineCacheMax',
	'perRemoteUserUserTimelineCacheMax',
	'perUserHomeTimelineCacheMax',
	'perUserListTimelineCacheMax',
	'enableReactionsBuffering',
	'enableRemoteNotesCleaning',
	'remoteNotesCleaningExpiryDaysForEachNotes',
	'remoteNotesCleaningMaxProcessingDurationInMinutes',
	'enableServerMachineStats',
	'enableIdenticonGeneration',
	'enableChartsForRemoteUser',
	'enableChartsForFederatedInstances',
	'enableStatsForFederatedInstances',
	'showRoleBadgesOfRemoteUsers',
] as const;
type TrackedKey = typeof trackedKeys[number];
type TrackedConfig = { [K in TrackedKey]: AdminMeta[K] };

type FttKey = 'enableFanoutTimeline' | 'enableFanoutTimelineDbFallback' | 'perLocalUserUserTimelineCacheMax' | 'perRemoteUserUserTimelineCacheMax' | 'perUserHomeTimelineCacheMax' | 'perUserListTimelineCacheMax';
type FttState = Pick<TrackedConfig, FttKey>;
const fttKeys: FttKey[] = ['enableFanoutTimeline', 'enableFanoutTimelineDbFallback', 'perLocalUserUserTimelineCacheMax', 'perRemoteUserUserTimelineCacheMax', 'perUserHomeTimelineCacheMax', 'perUserListTimelineCacheMax'];
const fttNumericKeys: FttKey[] = ['perLocalUserUserTimelineCacheMax', 'perRemoteUserUserTimelineCacheMax', 'perUserHomeTimelineCacheMax', 'perUserListTimelineCacheMax'];

type RbtKey = 'enableReactionsBuffering';
type RbtState = Pick<TrackedConfig, RbtKey>;
const rbtKeys: RbtKey[] = ['enableReactionsBuffering'];

type CleaningKey = 'enableRemoteNotesCleaning' | 'remoteNotesCleaningExpiryDaysForEachNotes' | 'remoteNotesCleaningMaxProcessingDurationInMinutes';
type CleaningState = Pick<TrackedConfig, CleaningKey>;
const cleaningKeys: CleaningKey[] = ['enableRemoteNotesCleaning', 'remoteNotesCleaningExpiryDaysForEachNotes', 'remoteNotesCleaningMaxProcessingDurationInMinutes'];
const cleaningNumericKeys: CleaningKey[] = ['remoteNotesCleaningExpiryDaysForEachNotes', 'remoteNotesCleaningMaxProcessingDurationInMinutes'];

type InstantKey = 'enableServerMachineStats' | 'enableIdenticonGeneration' | 'enableChartsForRemoteUser' | 'enableChartsForFederatedInstances' | 'enableStatsForFederatedInstances' | 'showRoleBadgesOfRemoteUsers';
const instantKeys: InstantKey[] = [
	'enableServerMachineStats',
	'enableStatsForFederatedInstances',
	'enableChartsForRemoteUser',
	'enableChartsForFederatedInstances',
	'enableIdenticonGeneration',
	'showRoleBadgesOfRemoteUsers',
];

const searchKeywords = [
	'FTT',
	'RBT',
	...trackedKeys,
];

const INT32_MIN = -2147483648;
const INT32_MAX = 2147483647;

const POLL_INTERVAL_MS = 10000;
const PERF_STALE_MS = 45000;
const PERF_TIMEOUT_MS = 8000;
const MAX_BACKOFF_MS = 60000;
const OUTBOX_ALERT_AGE_SECONDS = 300;

function pickTracked(meta: AdminMeta): TrackedConfig {
	return Object.fromEntries(trackedKeys.map(key => [key, meta[key]])) as TrackedConfig;
}

function updateMeta(patch: Partial<TrackedConfig>) {
	return miunoApi('admin/update-meta', patch);
}

function isExplicitApiError(error: unknown): boolean {
	return typeof error === 'object' && error !== null && typeof (error as { code?: unknown }).code === 'string';
}

function validateIntField(value: unknown): 'integer' | 'range' | null {
	if (typeof value !== 'number' || !Number.isInteger(value)) return 'integer';
	if (value < INT32_MIN || value > INT32_MAX) return 'range';
	return null;
}

function validationMessage(kind: 'integer' | 'range'): string {
	return kind === 'integer'
		? i18n.ts._performance.fieldErrorInteger
		: i18n.tsx._performance.fieldErrorRange({ min: INT32_MIN, max: INT32_MAX });
}

function fieldLabel(key: TrackedKey): string {
	switch (key) {
		case 'enableFanoutTimeline': return i18n.ts._performance.enableFanoutTimelineLabel;
		case 'enableFanoutTimelineDbFallback': return i18n.ts._serverSettings.fanoutTimelineDbFallback;
		case 'perLocalUserUserTimelineCacheMax': return i18n.ts._performance.capacityLocalUser;
		case 'perRemoteUserUserTimelineCacheMax': return i18n.ts._performance.capacityRemoteUser;
		case 'perUserHomeTimelineCacheMax': return i18n.ts._performance.capacityHome;
		case 'perUserListTimelineCacheMax': return i18n.ts._performance.capacityList;
		case 'enableReactionsBuffering': return i18n.ts._performance.rbtEnableLabel;
		case 'enableRemoteNotesCleaning': return i18n.ts._performance.remoteNotesCleaningEnableLabel;
		case 'remoteNotesCleaningExpiryDaysForEachNotes': return i18n.ts._serverSettings.remoteNotesCleaningExpiryDaysForEachNotes;
		case 'remoteNotesCleaningMaxProcessingDurationInMinutes': return i18n.ts._serverSettings.remoteNotesCleaningMaxProcessingDuration;
		case 'enableServerMachineStats': return i18n.ts.enableServerMachineStats;
		case 'enableIdenticonGeneration': return i18n.ts.enableIdenticonGeneration;
		case 'enableChartsForRemoteUser': return i18n.ts.enableChartsForRemoteUser;
		case 'enableChartsForFederatedInstances': return i18n.ts.enableChartsForFederatedInstances;
		case 'enableStatsForFederatedInstances': return i18n.ts.enableStatsForFederatedInstances;
		case 'showRoleBadgesOfRemoteUsers': return i18n.ts.showRoleBadgesOfRemoteUsers;
	}
}

// ---------------------------------------------------------------------------
// Performance diagnostics and polling
// ---------------------------------------------------------------------------

const perf = ref<PerformanceInfo | null>(null);
const perfError = ref(false);
const perfLoading = ref(false);
const perfLastSuccessAt = ref<Date | null>(null);
const now = ref(Date.now());
const saveFeedback = ref<'none' | 'pending' | 'confirmed'>('none');

let perfTimer: number | null = null;
let perfController: AbortController | null = null;
let hiddenAbortController: AbortController | null = null;
let perfInFlight = false;
let pendingPerfRefresh = false;
let failureCount = 0;
let disposed = false;
let perfRequestSeq = 0;

const runtimeAvailable = computed(() => {
	if (perf.value == null || perfError.value || perfLastSuccessAt.value == null) return false;
	return now.value - perfLastSuccessAt.value.getTime() < PERF_STALE_MS;
});

function clearPerfTimer() {
	if (perfTimer != null) {
		window.clearTimeout(perfTimer);
		perfTimer = null;
	}
}

function schedulePerfPoll(delay: number) {
	clearPerfTimer();
	if (disposed || window.document.visibilityState !== 'visible') return;
	perfTimer = window.setTimeout(() => {
		perfTimer = null;
		void fetchPerformance();
	}, delay);
}

async function fetchPerformance(isManual = false) {
	if (disposed) return;
	if (perfInFlight) {
		if (isManual) pendingPerfRefresh = true;
		return;
	}
	const controller = new AbortController();
	perfController = controller;
	perfInFlight = true;
	perfLoading.value = true;
	const seq = ++perfRequestSeq;
	const timeoutId = window.setTimeout(() => controller.abort(), PERF_TIMEOUT_MS);
	try {
		const result = await miunoApi('admin/performance', {}, undefined, controller.signal);
		if (disposed || seq !== perfRequestSeq) return;
		perf.value = result;
		perfError.value = false;
		perfLastSuccessAt.value = new Date();
		now.value = Date.now();
		failureCount = 0;
		if (saveFeedback.value === 'pending') saveFeedback.value = 'confirmed';
	} catch {
		if (disposed || seq !== perfRequestSeq) return;
		const wasHiddenAbort = hiddenAbortController === controller;
		if (wasHiddenAbort) hiddenAbortController = null;
		if (!wasHiddenAbort) {
			perfError.value = true;
			now.value = Date.now();
			failureCount++;
		}
	} finally {
		window.clearTimeout(timeoutId);
		if (perfController === controller) perfController = null;
		if (hiddenAbortController === controller) hiddenAbortController = null;
		if (seq === perfRequestSeq) {
			perfInFlight = false;
		}
		if (!disposed && seq === perfRequestSeq) {
			if (pendingPerfRefresh && window.document.visibilityState === 'visible') {
				pendingPerfRefresh = false;
				failureCount = 0;
				void fetchPerformance(true);
			} else if (window.document.visibilityState === 'visible') {
				const delay = perfError.value
					? Math.min(POLL_INTERVAL_MS * (2 ** Math.min(Math.max(failureCount - 1, 0), 3)), MAX_BACKOFF_MS)
					: POLL_INTERVAL_MS;
				schedulePerfPoll(delay);
			}
		}
	}
}

function requestPerfNow() {
	if (disposed) return;
	failureCount = 0;
	now.value = Date.now();
	if (perfInFlight) {
		pendingPerfRefresh = true;
		return;
	}
	clearPerfTimer();
	void fetchPerformance(true);
}

function onVisibilityChange() {
	now.value = Date.now();
	if (disposed) return;
	if (window.document.visibilityState !== 'visible') {
		clearPerfTimer();
		pendingPerfRefresh = false;
		if (perfController) {
			hiddenAbortController = perfController;
			perfController.abort();
		}
		return;
	}
	if (perfInFlight) return;
	const fresh = perfLastSuccessAt.value != null && !perfError.value && (Date.now() - perfLastSuccessAt.value.getTime()) < PERF_STALE_MS;
	if (fresh) {
		schedulePerfPoll(POLL_INTERVAL_MS);
	} else {
		failureCount = 0;
		clearPerfTimer();
		void fetchPerformance();
	}
}

// ---------------------------------------------------------------------------
// Configuration state, forms, conflicts and instant switches
// ---------------------------------------------------------------------------

const serverConfig = ref<TrackedConfig | null>(null);
const metaLoading = ref(true);

const conflictFresh = ref<TrackedConfig | null>(null);
const conflictFields = ref<TrackedKey[]>([]);
const conflictFieldLabels = computed(() => conflictFields.value.map(fieldLabel).join(', '));

type Focusable = { focus: () => void };
type RefSetter = (el: unknown) => void;

function createRefSetters(fields: readonly string[], store: Record<string, Focusable | null>): Record<string, RefSetter> {
	const setters: Record<string, RefSetter> = {};
	for (const field of fields) {
		setters[field] = (el: unknown) => {
			store[field] = el as Focusable | null;
		};
	}
	return setters;
}

const fttInputRefs: Record<string, Focusable | null> = {};
const cleaningInputRefs: Record<string, Focusable | null> = {};
const fttRefSetters = createRefSetters(fttNumericKeys, fttInputRefs);
const cleaningRefSetters = createRefSetters(cleaningNumericKeys, cleaningInputRefs);

function focusFttField(field: string) {
	fttInputRefs[field]?.focus();
}

function focusCleaningField(field: string) {
	cleaningInputRefs[field]?.focus();
}

type GroupForm<T extends Record<string, any>> = {
	state: Reactive<T>;
	savedState: Reactive<T>;
	modifiedStates: Reactive<Record<keyof T, boolean>>;
	modified: ComputedRef<boolean>;
	modifiedCount: ComputedRef<number>;
	saving: Ref<boolean>;
	error: Ref<'failed' | 'unknown' | null>;
	fieldErrors: Record<string, string | null>;
	save: () => Promise<void>;
	discard: () => void;
};

const fttForm = shallowRef<GroupForm<FttState> | null>(null);
const rbtForm = shallowRef<GroupForm<RbtState> | null>(null);
const cleaningForm = shallowRef<GroupForm<CleaningState> | null>(null);

const anyFormModified = computed(() => Boolean(
	fttForm.value?.modified.value ||
	rbtForm.value?.modified.value ||
	cleaningForm.value?.modified.value,
));

const instantValues = reactive({} as Record<InstantKey, boolean>);
const instantConfirmed = reactive({} as Record<InstantKey, boolean>);
const instantSaving = reactive({} as Record<InstantKey, boolean>);
const instantErrors = reactive({} as Record<InstantKey, 'failed' | null>);
const instantRetryTarget = reactive({} as Record<InstantKey, boolean | null>);

function applyInstantValues(config: TrackedConfig) {
	for (const key of instantKeys) {
		instantValues[key] = config[key];
		instantConfirmed[key] = config[key];
		instantSaving[key] = false;
		instantErrors[key] = null;
		instantRetryTarget[key] = null;
	}
}

function detectConflictFromFresh(fresh: TrackedConfig): boolean {
	const base = serverConfig.value;
	if (!base) return false;
	const diffs = trackedKeys.filter(key => fresh[key] !== base[key]);
	if (diffs.length > 0) {
		conflictFresh.value = fresh;
		conflictFields.value = diffs;
		return true;
	}
	conflictFresh.value = null;
	conflictFields.value = [];
	return false;
}

async function checkServerConflict(): Promise<boolean> {
	const fresh = await fetchAdminMeta();
	return detectConflictFromFresh(pickTracked(fresh));
}

function onSavedSuccess() {
	saveFeedback.value = 'pending';
	fetchInstance(true);
	requestPerfNow();
}

function confirmRbtDisable(payload: Partial<TrackedConfig>): Promise<boolean> {
	if (payload.enableReactionsBuffering !== false) return Promise.resolve(true);
	const pending = runtimeAvailable.value && perf.value ? perf.value.outbox.pendingCount : null;
	const text = pending != null && pending > 0
		? i18n.tsx._performance.rbtDisableWarning({ count: pending })
		: i18n.ts._performance.rbtDisableWarningNoPending;
	return os.confirm({
		type: 'warning',
		title: i18n.ts._performance.rbtDisableWarningTitle,
		text,
	}).then(({ canceled }) => !canceled);
}

function makeGroupForm<T extends Record<string, any>>(
	initial: T,
	keys: (keyof T & TrackedKey)[],
	numericKeys: (keyof T & TrackedKey)[],
	focusField?: (field: string) => void,
	confirmSave?: (payload: Partial<TrackedConfig>) => Promise<boolean>,
): GroupForm<T> {
	const base = useForm(initial, async () => {});
	const saving = ref(false);
	const error = ref<'failed' | 'unknown' | null>(null);
	const fieldErrors = reactive<Record<string, string | null>>({});
	for (const key of numericKeys) fieldErrors[String(key)] = null;

	async function save() {
		if (saving.value) return;
		error.value = null;
		const snapshot = JSON.parse(JSON.stringify(base.state)) as T;

		let firstErrorKey: string | null = null;
		for (const key of numericKeys) {
			const kind = validateIntField(snapshot[key]);
			fieldErrors[String(key)] = kind ? validationMessage(kind) : null;
			if (kind && firstErrorKey === null) firstErrorKey = String(key);
		}
		if (firstErrorKey !== null) {
			await nextTick();
			focusField?.(firstErrorKey);
			return;
		}

		const payloadKeys: (keyof T & TrackedKey)[] = [];
		const payload: Partial<TrackedConfig> = {};
		for (const key of keys) {
			if (snapshot[key] !== base.savedState[key]) {
				payloadKeys.push(key);
				(payload as Record<string, unknown>)[String(key)] = snapshot[key];
			}
		}
		if (payloadKeys.length === 0) return;

		if (confirmSave) {
			const proceed = await confirmSave(payload);
			if (!proceed) return;
		}

		const applySavedKeys = (targetKeys: (keyof T & TrackedKey)[]) => {
			for (const key of targetKeys) {
				(base.savedState as Record<string, unknown>)[String(key)] = snapshot[key];
			}
		};

		saving.value = true;
		try {
			const conflict = await checkServerConflict();
			if (conflict) return;

			try {
				await updateMeta(payload);
				applySavedKeys(keys);
				onSavedSuccess();
			} catch (err) {
				if (isExplicitApiError(err)) {
					error.value = 'failed';
					return;
				}
				try {
					const fresh = await fetchAdminMeta();
					const freshTracked = pickTracked(fresh);
					const applied = payloadKeys.every(key => (freshTracked as Record<string, unknown>)[String(key)] === (snapshot as Record<string, unknown>)[String(key)]);
					if (applied) {
						applySavedKeys(payloadKeys);
						const config = serverConfig.value;
						if (config) {
							for (const key of payloadKeys) {
								(config as Record<string, unknown>)[String(key)] = (freshTracked as Record<string, unknown>)[String(key)];
							}
						}
						error.value = null;
						detectConflictFromFresh(freshTracked);
						onSavedSuccess();
					} else {
						detectConflictFromFresh(freshTracked);
						error.value = 'unknown';
					}
				} catch {
					error.value = 'unknown';
				}
			}
		} catch {
			error.value = 'failed';
		} finally {
			saving.value = false;
		}
	}

	function discard() {
		if (saving.value) return;
		base.discard();
		for (const key of numericKeys) fieldErrors[String(key)] = null;
		error.value = null;
	}

	return {
		state: base.state,
		savedState: base.savedState,
		modifiedStates: base.modifiedStates,
		modified: base.modified,
		modifiedCount: base.modifiedCount,
		saving,
		error,
		fieldErrors,
		save,
		discard,
	};
}

function applyInitialMeta(meta: AdminMeta) {
	const tracked = pickTracked(meta);
	serverConfig.value = tracked;
	fttForm.value = makeGroupForm<FttState>({
		enableFanoutTimeline: tracked.enableFanoutTimeline,
		enableFanoutTimelineDbFallback: tracked.enableFanoutTimelineDbFallback,
		perLocalUserUserTimelineCacheMax: tracked.perLocalUserUserTimelineCacheMax,
		perRemoteUserUserTimelineCacheMax: tracked.perRemoteUserUserTimelineCacheMax,
		perUserHomeTimelineCacheMax: tracked.perUserHomeTimelineCacheMax,
		perUserListTimelineCacheMax: tracked.perUserListTimelineCacheMax,
	}, fttKeys, fttNumericKeys, focusFttField);
	rbtForm.value = makeGroupForm<RbtState>({
		enableReactionsBuffering: tracked.enableReactionsBuffering,
	}, rbtKeys, [], undefined, confirmRbtDisable);
	cleaningForm.value = makeGroupForm<CleaningState>({
		enableRemoteNotesCleaning: tracked.enableRemoteNotesCleaning,
		remoteNotesCleaningExpiryDaysForEachNotes: tracked.remoteNotesCleaningExpiryDaysForEachNotes,
		remoteNotesCleaningMaxProcessingDurationInMinutes: tracked.remoteNotesCleaningMaxProcessingDurationInMinutes,
	}, cleaningKeys, cleaningNumericKeys, focusCleaningField);
	applyInstantValues(tracked);
	conflictFresh.value = null;
	conflictFields.value = [];
}

async function loadMeta() {
	metaLoading.value = true;
	try {
		const meta = await fetchAdminMeta();
		applyInitialMeta(meta);
	} catch {
		// The template keeps the failure visible and allows another attempt.
	} finally {
		metaLoading.value = false;
	}
}

function applyFreshToForm<T extends Record<string, any>>(form: GroupForm<T>, fresh: TrackedConfig, keepDraft: boolean) {
	const stateRecord = form.state as Record<string, unknown>;
	const savedRecord = form.savedState as Record<string, unknown>;
	for (const key of Object.keys(form.state)) {
		const trackedKey = key as TrackedKey;
		const freshValue = fresh[trackedKey];
		if (!keepDraft || stateRecord[key] === savedRecord[key]) {
			stateRecord[key] = freshValue;
		}
		savedRecord[key] = freshValue;
		form.fieldErrors[key] = null;
	}
	form.error.value = null;
}

function resolveConflict(keepDraft: boolean) {
	const fresh = conflictFresh.value;
	if (!fresh) return;
	serverConfig.value = { ...fresh };
	if (fttForm.value) applyFreshToForm(fttForm.value, fresh, keepDraft);
	if (rbtForm.value) applyFreshToForm(rbtForm.value, fresh, keepDraft);
	if (cleaningForm.value) applyFreshToForm(cleaningForm.value, fresh, keepDraft);
	for (const key of instantKeys) {
		instantValues[key] = fresh[key];
		instantConfirmed[key] = fresh[key];
		instantErrors[key] = null;
		instantRetryTarget[key] = null;
	}
	conflictFresh.value = null;
	conflictFields.value = [];
}

const fttHiddenModifiedLabels = computed(() => {
	const form = fttForm.value;
	if (!form || form.state.enableFanoutTimeline) return [];
	const hiddenKeys: (keyof FttState)[] = ['enableFanoutTimelineDbFallback', 'perLocalUserUserTimelineCacheMax', 'perRemoteUserUserTimelineCacheMax', 'perUserHomeTimelineCacheMax', 'perUserListTimelineCacheMax'];
	return hiddenKeys.filter(key => form.modifiedStates[key]).map(fieldLabel);
});

const cleaningHiddenModifiedLabels = computed(() => {
	const form = cleaningForm.value;
	if (!form || form.state.enableRemoteNotesCleaning) return [];
	const hiddenKeys: (keyof CleaningState)[] = ['remoteNotesCleaningExpiryDaysForEachNotes', 'remoteNotesCleaningMaxProcessingDurationInMinutes'];
	return hiddenKeys.filter(key => form.modifiedStates[key]).map(fieldLabel);
});

const instantGroups = computed(() => [
	{
		title: i18n.ts._performance.groupPublicStats,
		items: [
			{
				key: 'enableServerMachineStats' as InstantKey,
				label: i18n.ts.enableServerMachineStats,
				caption: i18n.ts._performance.enableServerMachineStatsCaption,
			},
			{
				key: 'enableStatsForFederatedInstances' as InstantKey,
				label: i18n.ts.enableStatsForFederatedInstances,
				caption: i18n.ts._performance.enableStatsForFederatedInstancesCaption,
			},
		],
	},
	{
		title: i18n.ts._performance.groupCharts,
		items: [
			{
				key: 'enableChartsForRemoteUser' as InstantKey,
				label: i18n.ts.enableChartsForRemoteUser,
				caption: i18n.ts._performance.enableChartsForRemoteUserCaption,
			},
			{
				key: 'enableChartsForFederatedInstances' as InstantKey,
				label: i18n.ts.enableChartsForFederatedInstances,
				caption: i18n.ts._performance.enableChartsForFederatedInstancesCaption,
			},
		],
	},
	{
		title: i18n.ts._performance.groupProfileDisplay,
		items: [
			{
				key: 'enableIdenticonGeneration' as InstantKey,
				label: i18n.ts.enableIdenticonGeneration,
				caption: i18n.ts._performance.enableIdenticonGenerationCaption,
			},
			{
				key: 'showRoleBadgesOfRemoteUsers' as InstantKey,
				label: i18n.ts.showRoleBadgesOfRemoteUsers,
				caption: i18n.ts._performance.showRoleBadgesOfRemoteUsersCaption,
			},
		],
	},
]);

async function onInstantChange(key: InstantKey, next: boolean) {
	if (instantSaving[key]) return;
	if (next === instantConfirmed[key]) {
		instantValues[key] = next;
		return;
	}
	instantSaving[key] = true;
	instantErrors[key] = null;
	instantRetryTarget[key] = null;
	instantValues[key] = next;

	const rollback = () => {
		instantValues[key] = instantConfirmed[key];
		instantErrors[key] = 'failed';
		instantRetryTarget[key] = next;
	};

	try {
		const conflict = await checkServerConflict();
		if (conflict) {
			instantValues[key] = instantConfirmed[key];
			return;
		}
		try {
			await updateMeta({ [key]: next } as Partial<TrackedConfig>);
			instantConfirmed[key] = next;
			instantValues[key] = next;
			if (serverConfig.value) serverConfig.value[key] = next;
			onSavedSuccess();
		} catch (err) {
			if (isExplicitApiError(err)) {
				rollback();
				return;
			}
			try {
				const fresh = await fetchAdminMeta();
				const freshTracked = pickTracked(fresh);
				if (freshTracked[key] === next) {
					instantConfirmed[key] = next;
					instantValues[key] = next;
					if (serverConfig.value) serverConfig.value[key] = next;
					detectConflictFromFresh(freshTracked);
					onSavedSuccess();
				} else {
					rollback();
					detectConflictFromFresh(freshTracked);
				}
			} catch {
				rollback();
			}
		}
	} catch {
		rollback();
	} finally {
		instantSaving[key] = false;
	}
}

function retryInstant(key: InstantKey) {
	const target = instantRetryTarget[key];
	if (target == null) return;
	void onInstantChange(key, target);
}

// ---------------------------------------------------------------------------
// Derived runtime views
// ---------------------------------------------------------------------------

const rbtDisableDraftWarning = computed(() => {
	const form = rbtForm.value;
	if (!form) return null;
	if (form.state.enableReactionsBuffering !== false || form.savedState.enableReactionsBuffering !== true) return null;
	const pending = runtimeAvailable.value && perf.value ? perf.value.outbox.pendingCount : null;
	return pending != null && pending > 0
		? i18n.tsx._performance.rbtDisableWarning({ count: pending })
		: i18n.ts._performance.rbtDisableWarningNoPending;
});

// ---------------------------------------------------------------------------
// Navigation and lifecycle
// ---------------------------------------------------------------------------

const router = useRouter();
let previousNavHook: typeof router.navHook = null;
let allowNextNavigation = false;
let navPromptOpen = false;

function onBeforeUnload(event: BeforeUnloadEvent) {
	if (!anyFormModified.value) return;
	event.preventDefault();
	event.returnValue = '';
}

function installNavHook() {
	previousNavHook = router.navHook;
	router.navHook = (fullPath, flag) => {
		if (!anyFormModified.value || allowNextNavigation) {
			return previousNavHook ? previousNavHook(fullPath, flag) : false;
		}
		if (!navPromptOpen) {
			navPromptOpen = true;
			void (async () => {
				try {
					const { canceled } = await os.confirm({
						type: 'warning',
						text: i18n.ts._performance.leaveConfirm,
					});
					if (canceled) return;
					allowNextNavigation = true;
					try {
						router.pushByPath(fullPath, flag);
					} finally {
						allowNextNavigation = false;
					}
				} finally {
					navPromptOpen = false;
				}
			})();
		}
		return true;
	};
}

onMounted(() => {
	void loadMeta();
	void fetchPerformance();
	window.document.addEventListener('visibilitychange', onVisibilityChange);
	window.addEventListener('beforeunload', onBeforeUnload);
	installNavHook();
});

onBeforeUnmount(() => {
	disposed = true;
	clearPerfTimer();
	pendingPerfRefresh = false;
	perfRequestSeq++;
	if (perfController) {
		perfController.abort();
		perfController = null;
	}
	hiddenAbortController = null;
	window.document.removeEventListener('visibilitychange', onVisibilityChange);
	window.removeEventListener('beforeunload', onBeforeUnload);
	router.navHook = previousNavHook;
});

const headerActions = computed(() => []);
const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.performance,
	icon: 'ti ti-bolt',
}));
</script>

<style lang="scss" module>
.section {
	min-width: 0;
	scroll-margin-top: 80px;
}

.panel {
	background: var(--MI_THEME-panel);
	border-radius: var(--MI-radius);
	padding: 16px;
	display: flex;
	flex-direction: column;
	gap: 8px;
	min-width: 0;
}

.sectionTitle {
	margin: 0;
	font-size: 1em;
	font-weight: 700;
	display: flex;
	align-items: center;
	gap: 8px;
}

.subTitle {
	font-weight: 600;
	margin-top: 8px;
}

.groupTitle {
	font-weight: 600;
	margin: 14px 0 6px;
}

.caption {
	font-size: 0.85em;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.75);
}

.stateLine {
	display: flex;
	align-items: flex-start;
	gap: 6px;
}

.saveFeedback {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 8px;
	padding: 8px 10px;
	border-radius: 6px;
}

.saveFeedbackPending {
	background: var(--MI_THEME-infoWarnBg);
	color: var(--MI-softWarnText);
}

.saveFeedbackConfirmed {
	background: var(--MI_THEME-infoBg);
	color: var(--MI-softInfoText);
}

.conflictBody {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.conflictActions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
}

.footerStack {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.groupPanel {
	display: flex;
	flex-direction: column;
	gap: 12px;
	background: var(--MI_THEME-bg);
	border: solid 0.5px var(--MI_THEME-divider);
	border-radius: 6px;
	padding: 16px;
}

.cleaningFields {
	display: flex;
	flex-direction: column;
	gap: 14px;
	background: var(--MI_THEME-bg);
	border: solid 0.5px var(--MI_THEME-divider);
	border-radius: 6px;
	padding: 16px;
}

.cleaningFields :deep(input) {
	border-color: var(--MI_THEME-divider);
	min-width: 0;
}

.instantRow {
	display: flex;
	flex-direction: column;
}

.fieldError {
	display: flex;
	align-items: center;
	gap: 6px;
	color: var(--MI_THEME-error);
	font-size: 0.85em;
	margin-top: 4px;
}

.inlineError {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 8px;
	color: var(--MI_THEME-error);
	font-size: 0.85em;
	margin-top: 8px;
}
</style>
