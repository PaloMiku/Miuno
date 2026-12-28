<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/updater" :label="t.title" :keywords="['updater', 'update', 'release', 'version']" icon="ti ti-cloud-download">
			<div class="_gaps_m" style="overflow-wrap: anywhere;">
				<MkLoading v-if="loading"/>
				<template v-else-if="status == null">
					<MkInfo warn>{{ t.loadFailed }}</MkInfo>
					<MkButton @click="load"><i class="ti ti-refresh"></i> {{ i18n.ts.reload }}</MkButton>
				</template>
				<template v-else>
					<div class="_gaps_s">
						<MkKeyValue oneline>
							<template #key>{{ t.currentVersion }}</template>
							<template #value>{{ status.currentVersion }}</template>
						</MkKeyValue>
						<MkKeyValue oneline>
							<template #key>{{ t.serviceStatus }}</template>
							<template #value>{{ statusLabel }}</template>
						</MkKeyValue>
						<MkSelect v-if="ready" v-model="channel" :items="channels" :disabled="busy">
							<template #label>{{ t.channel }}</template>
							<template #caption>{{ t.checkNotice }}</template>
						</MkSelect>
						<MkInfo v-if="statusHint" :warn="status.status !== 'not_configured'">{{ statusHint }}</MkInfo>
					</div>

					<FormSection v-if="ready">
						<template #label>{{ t.releases }}</template>
						<div class="_gaps">
							<MkButton v-if="status.updater?.releaseSource" primary :disabled="busy" @click="checkForUpdates">
								<i class="ti ti-cloud-download"></i> {{ checking ? t.checking : t.checkUpdates }}
							</MkButton>
							<MkLoading v-if="checking"/>
							<MkInfo v-if="checkError" warn>{{ checkError }}</MkInfo>
							<MkInfo v-if="!checking && releases?.status !== 'ready'" warn>{{ t.sourceLocal }} · {{ t.loadFailed }}</MkInfo>
							<MkInfo v-else-if="!checking && !checkError && releaseList.length === 0">
								{{ status.updater?.releaseSource && !checkResult ? t.checkRequired : t.noReleases }}
							</MkInfo>
							<MkFolder v-for="release in releaseList" :key="release.channel + '/' + release.version">
								<template #icon><i class="ti ti-package"></i></template>
								<template #label>{{ release.version }}</template>
								<template #caption>{{ release.online ? t.sourceOnline : t.sourceLocal }}</template>
								<template #suffix>{{ bytes(release.size, 1) }}</template>
								<div class="_gaps">
									<div class="_selectable" style="white-space: pre-wrap;">{{ release.releaseNotes || t.noReleaseNotes }}</div>
									<MkInfo :warn="!release.migrationRollbackCompatible">
										{{ release.migrationRollbackCompatible ? t.rollbackCompatible : t.rollbackIncompatible }}
									</MkInfo>
									<MkButton v-if="release.online && canUpgrade(release)" primary :disabled="busy" @click="submitTask({ kind: 'upgrade', source: 'online', version: release.version })">
										<i class="ti ti-arrow-up"></i> {{ t.kindUpgrade }} · {{ release.version }}
									</MkButton>
									<MkButton v-else-if="release.online && canRollback(release)" :disabled="busy" @click="submitTask({ kind: 'rollback', source: 'online', version: release.version })">
										<i class="ti ti-history"></i> {{ t.kindRollback }} · {{ release.version }}
									</MkButton>
									<MkButton v-else-if="!release.online" :disabled="busy" @click="installLocal(release.version)">{{ t.useThisVersion }}</MkButton>
								</div>
							</MkFolder>
						</div>
					</FormSection>

					<MkFolder v-if="ready">
						<template #icon><i class="ti ti-adjustments"></i></template>
						<template #label>{{ i18n.ts.advanced }}</template>
						<div class="_gaps_s">
							<FormLink :disabled="busy" @click="installLocal()">
								<template #icon><i class="ti ti-file-zip"></i></template>
								{{ t.sourceLocal }}
							</FormLink>
							<FormLink :disabled="busy" @click="rollback">
								<template #icon><i class="ti ti-history"></i></template>
								{{ t.kindRollback }}
							</FormLink>
						</div>
					</MkFolder>
					<MkInfo v-if="submitting">{{ t.submitting }}</MkInfo>
					<MkInfo v-else-if="submitError" warn>{{ submitError }}</MkInfo>
					<MkInfo v-else-if="submitted">{{ t.taskSubmitted }}</MkInfo>

					<FormSection v-if="taskList.length">
						<template #label>{{ t.taskHistory }}</template>
						<div class="_gaps_s">
							<MkFolder v-for="task in taskList" :key="task.id" @opened="selectTask(task.id)">
								<template #icon><i :class="task.kind === 'rollback' ? 'ti ti-history' : 'ti ti-arrow-up'"></i></template>
								<template #label>{{ task.fromVersion }} → {{ task.toVersion }}</template>
								<template #caption>{{ task.channel }} · <MkTime :time="task.createdAt"/></template>
								<template #suffix>{{ task.state }}</template>
								<div class="_gaps">
									<MkInfo v-if="task.errorCode" warn>{{ task.errorCode }}</MkInfo>
									<MkInfo v-if="task.recoveryInstructions" warn>{{ task.recoveryInstructions }}</MkInfo>
									<MkKeyValue :copy="task.id">
										<template #key>{{ t.taskId }}</template>
										<template #value>{{ task.id }}</template>
									</MkKeyValue>
									<MkInfo v-if="detailErrors[task.id]" warn>{{ detailErrors[task.id] }}</MkInfo>
									<MkLoading v-else-if="!details[task.id]"/>
									<template v-else>
										<MkKeyValue v-if="details[task.id].task.backupPath" :copy="details[task.id].task.backupPath">
											<template #key>{{ t.backupPath }}</template>
											<template #value>{{ details[task.id].task.backupPath }}</template>
										</MkKeyValue>
										<MkKeyValue>
											<template #key>{{ t.auditLog }}</template>
											<template #value>
												<div v-for="entry in details[task.id].audit" :key="entry.id">
													<MkTime :time="entry.createdAt" mode="detail"/> · {{ entry.action }} {{ entry.toState }} {{ entry.errorCode }}
													<div v-if="entry.actorUserId">{{ t.operator }} · {{ entry.actorUserId }}</div>
													<code v-if="entry.detail">{{ JSON.stringify(entry.detail) }}</code>
												</div>
											</template>
										</MkKeyValue>
									</template>
								</div>
							</MkFolder>
						</div>
					</FormSection>
				</template>
			</div>
		</SearchMarker>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, watch } from 'vue';
import { compareVersions, validate } from 'compare-versions';
import type { OperationOutputs, UpdaterRelease, UpdaterService } from '../../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import MkFolder from '@/components/MkFolder.vue';
import MkSelect from '@/components/MkSelect.vue';
import { useMkSelect } from '@/composables/use-mkselect.js';
import MkInfo from '@/components/MkInfo.vue';
import MkKeyValue from '@/components/MkKeyValue.vue';
import FormSection from '@/components/form/section.vue';
import FormLink from '@/components/form/link.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import * as os from '@/os.js';
import { definePage } from '@/page.js';
import { i18n } from '@/i18n.js';
import { miunoApi } from '@/utility/misskey-api.js';
import bytes from '@/filters/bytes.js';

defineOptions({ name: 'AdminUpdater' });

type UpdaterStatus = OperationOutputs['admin/updater/status'] & { updater: UpdaterService | null };
type UpdaterCheckResult = OperationOutputs['admin/updater/check'];
type UpdaterReleases = OperationOutputs['admin/updater/releases'];
type UpdaterTaskDetail = OperationOutputs['admin/updater/task'];

const { model: channel, def: channels } = useMkSelect({
	items: [
		{ label: 'Stable', value: 'stable' },
		{ label: 'Beta', value: 'beta' },
		{ label: 'RC', value: 'rc' },
	],
	initialValue: 'stable',
});
const channelKey = 'miunoUpdaterChannel';
const status = ref<UpdaterStatus | null>(null);
const releases = ref<UpdaterReleases | null>(null);
const loading = ref(true);
const t = i18n.ts._adminPanel._updater;
const checkResult = ref<UpdaterCheckResult | null>(null);
const checking = ref(false);
const checkError = ref('');
const submitting = ref(false);
const submitted = ref(false);
const submitError = ref('');
const details = ref<Record<string, UpdaterTaskDetail>>({});
const detailErrors = ref<Record<string, string>>({});
const taskList = computed(() => status.value?.recentTasks ?? []);
const busy = computed(() => checking.value || submitting.value || loading.value ||
	taskList.value.some(task => !['succeeded', 'failed', 'rolled_back'].includes(task.state)));
const ready = computed(() => status.value?.status === 'ready');

function canUpgrade(release: UpdaterRelease) {
	const current = status.value;
	return current != null && release.channel === channel.value &&
		validate(current.currentVersion) && validate(release.version) && validate(release.minSupportedVersion) &&
		compareVersions(release.version, current.currentVersion) > 0 &&
		compareVersions(current.currentVersion, release.minSupportedVersion) >= 0;
}

function canRollback(release: UpdaterRelease) {
	const current = status.value;
	return current != null && release.channel === channel.value &&
		validate(current.currentVersion) && validate(release.version) &&
		compareVersions(release.version, current.currentVersion) < 0;
}

const releaseList = computed(() => {
	const versions = new Map<string, UpdaterRelease & { online: boolean }>();
	if (releases.value?.status === 'ready' && releases.value.channel === channel.value) {
		for (const release of releases.value.releases) {
			if (canUpgrade(release)) versions.set(release.version, { ...release, online: false });
		}
	}
	if (checkResult.value?.channel === channel.value) {
		for (const release of checkResult.value.releases) {
			if (canUpgrade(release) || canRollback(release)) versions.set(release.version, { ...release, online: true });
		}
	}
	return [...versions.values()].sort((a, b) => compareVersions(b.version, a.version));
});

const statusLabel = computed(() => {
	switch (status.value?.status) {
		case 'ready': return t.statusReady;
		case 'not_installed': return t.statusNotInstalled;
		case 'incompatible': return t.statusIncompatible;
		case 'not_configured':
		default: return t.statusNotConfigured;
	}
});

const statusHint = computed(() => {
	switch (status.value?.status) {
		case 'not_configured': return t.hintNotConfigured;
		case 'not_installed': return t.hintNotInstalled;
		case 'incompatible': return t.hintIncompatible;
		default: return '';
	}
});

function errorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

async function load() {
	if (checking.value) return;
	loading.value = true;
	checkResult.value = null;
	checkError.value = '';
	details.value = {};
	detailErrors.value = {};
	try {
		status.value = await miunoApi('admin/updater/status', {}) as UpdaterStatus;
		if (!ready.value) return;
		let selected = status.value.channel;
		try {
			selected = window.localStorage.getItem(channelKey) ?? selected;
		} catch {
			// Storage may be unavailable in private browsing.
		}
		channel.value = selected === 'beta' || selected === 'rc' ? selected : 'stable';
		releases.value = await miunoApi('admin/updater/releases', { channel: channel.value }).catch(() => null);
	} catch {
		status.value = null;
	} finally {
		loading.value = false;
	}
}

watch(channel, selected => {
	if (loading.value) return;
	try {
		window.localStorage.setItem(channelKey, selected);
	} catch {
		// The selection still applies to this page.
	}
	void checkForUpdates();
}, { flush: 'sync' });

async function checkForUpdates() {
	if (!ready.value || busy.value) return;
	const selected = channel.value;
	checking.value = true;
	checkError.value = '';
	checkResult.value = null;
	releases.value = null;
	const local = miunoApi('admin/updater/releases', { channel: selected }).catch(() => null);
	try {
		if (!status.value?.updater?.releaseSource) return;
		const result = await miunoApi('admin/updater/check', { channel: selected });
		if (result.status !== 'ready' || !result.signatureValid || result.channel !== selected ||
			result.currentVersion !== status.value.currentVersion) {
			checkError.value = [t.checkFailed, result.errorCode, result.errorMessage].filter(Boolean).join(' · ');
			return;
		}
		checkResult.value = result;
	} catch (err) {
		checkError.value = t.checkFailed + ' · ' + errorMessage(err);
	} finally {
		releases.value = await local;
		checking.value = false;
	}
}

async function installLocal(version = '') {
	const { canceled, result } = await os.form(t.sourceLocal, {
		version: { type: 'string', label: t.targetVersion, default: version, required: true },
		manifestPath: { type: 'string', label: t.manifestPath, default: '', required: true },
		packagePath: { type: 'string', label: t.packagePath, description: t.pathHint, default: '', required: true },
	});
	if (canceled) return;
	await submitTask({
		kind: 'upgrade', source: 'local', version: result.version.trim(),
		manifestPath: result.manifestPath.trim(), packagePath: result.packagePath.trim(),
	});
}

async function rollback(version = '') {
	if (!ready.value || busy.value) return;
	if (checkResult.value?.channel !== channel.value) {
		await checkForUpdates();
	}
	if (checkResult.value?.channel !== channel.value) return;
	const candidates = checkResult.value.releases.filter(canRollback);
	if (candidates.length === 0) {
		await os.alert({ type: 'warning', title: t.kindRollback, text: t.noRollbackReleases });
		return;
	}
	if (!version) {
		const { canceled, result } = await os.select({
			title: t.kindRollback,
			items: candidates.map(release => ({ label: release.version, value: release.version })),
		});
		if (canceled || result == null) return;
		version = result;
	}
	if (!candidates.some(release => release.version === version)) return;
	await submitTask({ kind: 'rollback', source: 'online', version });
}

type TaskInput =
	| { kind: 'rollback'; source: 'online'; version: string }
	| { kind: 'upgrade'; source: 'online'; version: string }
	| { kind: 'upgrade'; source: 'local'; version: string; manifestPath: string; packagePath: string };

async function submitTask(input: TaskInput) {
	if (!input.version) return;
	const selected = channel.value;
	if (input.kind === 'upgrade' && input.source === 'local' && (!input.manifestPath || !input.packagePath)) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		title: (input.kind === 'rollback' ? t.kindRollback : t.kindUpgrade + ' · ' + selected) + ' · ' + input.version,
		text: t.confirmTask,
	});
	if (canceled || busy.value || !ready.value || selected !== channel.value) return;
	if (input.kind === 'rollback' || input.source === 'online') {
		if (!releaseList.value.some(release => release.online && release.version === input.version)) return;
	}
	submitting.value = true;
	submitted.value = false;
	submitError.value = '';
	try {
		await miunoApi('admin/updater/create-task', { ...input, channel: selected });
		submitted.value = true;
		await load();
	} catch (err) {
		submitError.value = t.submitFailed + ' · ' + errorMessage(err);
	} finally {
		submitting.value = false;
	}
}

async function selectTask(taskId: string) {
	detailErrors.value[taskId] = '';
	try {
		details.value[taskId] = await miunoApi('admin/updater/task', { taskId });
	} catch (err) {
		detailErrors.value[taskId] = t.detailFailed + ' · ' + errorMessage(err);
	}
}

const headerActions = computed(() => loading.value || checking.value || submitting.value ? [] : [{
	text: i18n.ts.reload,
	icon: 'ti ti-refresh',
	handler: load,
}]);

const headerTabs = computed(() => []);

onMounted(load);

definePage(() => ({
	title: t.title,
	icon: 'ti ti-cloud-download',
}));
</script>
