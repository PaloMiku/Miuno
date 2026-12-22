<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 900px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/updater" :label="i18n.ts._adminPanel._updater.title" :keywords="['updater', 'update', 'release', 'version']" icon="ti ti-cloud-download">
			<div class="_gaps_m">
				<MkInfo>{{ i18n.ts._adminPanel._updater.actionNotice }}</MkInfo>

				<MkLoading v-if="loading && status == null && releases == null"/>

				<MkInfo v-else-if="loadFailed" warn>
					<div :class="$style.failed">
						<span>{{ i18n.ts._adminPanel._updater.loadFailed }}</span>
						<MkButton small @click="load"><i class="ti ti-refresh"></i> {{ i18n.ts.reload }}</MkButton>
					</div>
				</MkInfo>

				<template v-else>
					<section :class="[$style.card, '_panel']">
						<div :class="$style.cardTitle"><i class="ti ti-info-circle"></i> {{ i18n.ts._adminPanel._updater.serviceStatus }}</div>
						<div :class="$style.fields">
							<div :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.currentVersion }}</div>
								<div :class="[$style.value, '_selectable']">{{ status?.currentVersion }}</div>
							</div>
							<div :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.serviceStatus }}</div>
								<div :class="$style.value">
									<span :class="[$style.badge, statusBadge === 'ok' ? $style.badgeOk : statusBadge === 'warn' ? $style.badgeWarn : $style.badgeMuted]">{{ statusLabel }}</span>
								</div>
							</div>
							<div :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.channel }}</div>
								<div :class="[$style.value, '_selectable']">{{ status?.channel || i18n.ts._adminPanel._updater.none }}</div>
							</div>
							<div :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.releaseSource }}</div>
								<div :class="[$style.value, '_selectable']">{{ status?.releaseSource || i18n.ts._adminPanel._updater.none }}</div>
							</div>
							<div :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.publicKeyCount }}</div>
								<div :class="$style.value">{{ status?.publicKeyCount ?? 0 }}</div>
							</div>
							<div v-if="service != null" :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.updaterVersion }}</div>
								<div :class="[$style.value, '_selectable']">{{ service.version }}</div>
							</div>
							<div v-if="service != null" :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.protocol }}</div>
								<div :class="[$style.value, '_selectable']">{{ service.protocol }}</div>
							</div>
							<div v-if="service != null" :class="$style.field">
								<div :class="$style.label">{{ i18n.ts._adminPanel._updater.capabilities }}</div>
								<div :class="$style.pills">
									<span v-for="capability in service.capabilities" :key="capability" :class="$style.pill">{{ capability }}</span>
									<span v-if="service.capabilities.length === 0" :class="$style.muted">{{ i18n.ts._adminPanel._updater.none }}</span>
								</div>
							</div>
						</div>

						<MkInfo v-if="statusHint !== ''" :warn="status?.status !== 'not_configured'">{{ statusHint }}</MkInfo>

						<div v-if="service != null" :class="$style.subsection">
							<div :class="$style.subTitle">{{ i18n.ts._adminPanel._updater.publicKeys }}</div>
							<div v-if="service.publicKeys.length === 0" :class="$style.muted">{{ i18n.ts._adminPanel._updater.none }}</div>
							<div v-else :class="$style.pills">
								<span v-for="key in service.publicKeys" :key="key.id" :class="[$style.pill, '_selectable']">{{ key.id }} · {{ key.algorithm }}</span>
							</div>
						</div>
					</section>

					<section :class="[$style.card, '_panel']">
						<div :class="$style.cardTitle"><i class="ti ti-cloud-search"></i> {{ i18n.ts._adminPanel._updater.onlineCheck }}</div>
						<MkInfo>{{ i18n.ts._adminPanel._updater.checkNotice }}</MkInfo>
						<div :class="$style.actions">
							<MkButton :disabled="status?.status !== 'ready' || checking" @click="checkForUpdates">
								<i class="ti ti-cloud-download"></i> {{ checking ? i18n.ts._adminPanel._updater.checking : i18n.ts._adminPanel._updater.checkUpdates }}
							</MkButton>
						</div>
						<MkInfo v-if="status?.status !== 'ready'" warn>{{ i18n.ts._adminPanel._updater.checkUnavailable }}</MkInfo>
						<MkInfo v-if="checkError !== ''" warn>{{ checkError }}</MkInfo>
						<MkInfo v-else-if="checkResult != null && checkResult.status === 'check_failed'" warn>
							{{ i18n.ts._adminPanel._updater.checkFailedDetail }}<template v-if="checkResult.errorCode"> ({{ checkResult.errorCode }})</template><template v-if="checkResult.errorMessage">: {{ checkResult.errorMessage }}</template>
						</MkInfo>
						<template v-else-if="checkResult != null && checkResult.status === 'ready'">
							<div :class="$style.fields">
								<div :class="$style.field">
									<div :class="$style.label">{{ i18n.ts._adminPanel._updater.checkedAt }}</div>
									<div :class="[$style.value, '_selectable']">{{ checkResult.checkedAt || i18n.ts._adminPanel._updater.none }}</div>
								</div>
								<div :class="$style.field">
									<div :class="$style.label">{{ i18n.ts._adminPanel._updater.checkSignature }}</div>
									<div :class="$style.value">
										<span :class="[$style.badge, checkResult.signatureValid ? $style.badgeOk : $style.badgeWarn]">
											{{ checkResult.signatureValid ? i18n.ts._adminPanel._updater.signatureValid : i18n.ts._adminPanel._updater.statusIncompatible }}
										</span>
									</div>
								</div>
								<div :class="$style.field">
									<div :class="$style.label">{{ i18n.ts._adminPanel._updater.targetVersion }}</div>
									<div :class="$style.value">
										<span :class="[$style.badge, checkResult.updateAvailable ? $style.badgeWarn : $style.badgeOk]">
											{{ checkResult.updateAvailable ? i18n.ts._adminPanel._updater.updateAvailable : i18n.ts._adminPanel._updater.upToDate }}
										</span>
									</div>
								</div>
							</div>
							<article v-if="checkResult.release != null" :class="$style.release">
								<div :class="$style.releaseHeader">
									<strong class="_selectable">{{ checkResult.release.version }}</strong>
									<span :class="$style.pill">{{ checkResult.release.channel }}</span>
								</div>
								<div :class="$style.releaseFields">
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.size }}</div>
										<div :class="$style.value">{{ bytes(checkResult.release.size, 1) }}</div>
									</div>
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.minSupportedVersion }}</div>
										<div :class="[$style.value, '_selectable']">{{ checkResult.release.minSupportedVersion }}</div>
									</div>
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.migrationRollback }}</div>
										<div :class="$style.value">
											<span :class="[$style.badge, checkResult.release.migrationRollbackCompatible ? $style.badgeOk : $style.badgeWarn]">
												{{ checkResult.release.migrationRollbackCompatible ? i18n.ts._adminPanel._updater.rollbackCompatible : i18n.ts._adminPanel._updater.rollbackIncompatible }}
											</span>
										</div>
									</div>
								</div>
								<div :class="$style.subsection">
									<div :class="$style.subTitle">{{ i18n.ts._adminPanel._updater.releaseNotes }}</div>
									<div v-if="checkResult.release.releaseNotes" :class="[$style.notes, '_selectable']">{{ checkResult.release.releaseNotes }}</div>
									<div v-else :class="$style.muted">{{ i18n.ts._adminPanel._updater.noReleaseNotes }}</div>
								</div>
								<div v-if="checkResult.updateAvailable" :class="$style.actions">
									<MkButton small @click="useCheckedVersion"><i class="ti ti-arrow-up"></i> {{ i18n.ts._adminPanel._updater.useThisVersion }}</MkButton>
								</div>
							</article>
						</template>
					</section>

					<section :class="[$style.card, '_panel']">
						<div :class="$style.cardTitle"><i class="ti ti-rocket"></i> {{ i18n.ts._adminPanel._updater.createTask }}</div>
						<MkInfo v-if="status?.status !== 'ready'" warn>{{ i18n.ts._adminPanel._updater.actionUnavailable }}</MkInfo>
						<div :class="$style.formGrid">
							<MkSelect v-model="taskKind" :items="taskKindDef">
								<template #label>{{ i18n.ts._adminPanel._updater.taskKind }}</template>
							</MkSelect>
							<MkSelect v-if="taskKind === 'upgrade'" v-model="taskSource" :items="taskSourceDef">
								<template #label>{{ i18n.ts._adminPanel._updater.taskSource }}</template>
							</MkSelect>
							<MkInput v-model="targetVersion" type="text" placeholder="1.2.3" :disabled="taskKind === 'upgrade' && taskSource === 'online'">
								<template #label>{{ i18n.ts._adminPanel._updater.targetVersion }}</template>
							</MkInput>
						</div>
						<template v-if="taskKind === 'upgrade'">
							<MkInfo>{{ i18n.ts._adminPanel._updater.onlineSourceHint }}</MkInfo>
							<template v-if="taskSource === 'online'">
								<MkInfo v-if="!canUseOnlineRelease" warn>{{ i18n.ts._adminPanel._updater.checkRequired }}</MkInfo>
								<MkInfo v-else>{{ i18n.ts._adminPanel._updater.updateAvailable }}: {{ checkResult?.release?.version }}</MkInfo>
							</template>
							<template v-else>
								<MkInput v-model="manifestPath" type="text" placeholder="/var/lib/miuno-updater/incoming/manifest.json">
									<template #label>{{ i18n.ts._adminPanel._updater.manifestPath }}</template>
								</MkInput>
								<MkInput v-model="packagePath" type="text" placeholder="/var/lib/miuno-updater/incoming/miuno.tar.gz">
									<template #label>{{ i18n.ts._adminPanel._updater.packagePath }}</template>
								</MkInput>
								<div :class="[$style.muted, $style.hint]">{{ i18n.ts._adminPanel._updater.pathHint }}</div>
							</template>
						</template>
						<MkInfo v-else>{{ i18n.ts._adminPanel._updater.rollbackNotice }}</MkInfo>
						<div :class="$style.actions">
							<MkButton primary :disabled="!canSubmit || submitting" @click="submitTask">
								<i class="ti ti-rocket"></i> {{ submitting ? i18n.ts._adminPanel._updater.submitting : i18n.ts._adminPanel._updater.submitTask }}
							</MkButton>
						</div>
						<MkInfo v-if="submitMessage !== ''">{{ submitMessage }}</MkInfo>
						<MkInfo v-if="submitError !== ''" warn>{{ submitError }}</MkInfo>
					</section>

					<section :class="[$style.card, '_panel']">
						<div :class="$style.cardTitle"><i class="ti ti-package"></i> {{ i18n.ts._adminPanel._updater.releases }}</div>
						<div v-if="releaseList.length === 0" :class="$style.muted">{{ i18n.ts._adminPanel._updater.noReleases }}</div>
						<div v-else class="_gaps">
							<article v-for="release in releaseList" :key="release.version" :class="$style.release">
								<div :class="$style.releaseHeader">
									<strong class="_selectable">{{ release.version }}</strong>
									<span :class="$style.pill">{{ release.channel }}</span>
								</div>
								<div :class="$style.releaseFields">
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.packageUrl }}</div>
										<a :href="release.packageUrl" target="_blank" rel="noopener noreferrer" :class="[$style.value, '_selectable']">{{ release.packageUrl }}</a>
									</div>
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.sha256 }}</div>
										<div :class="[$style.value, $style.mono, '_selectable']">{{ release.sha256 }}</div>
									</div>
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.size }}</div>
										<div :class="$style.value">{{ bytes(release.size, 1) }}</div>
									</div>
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.minSupportedVersion }}</div>
										<div :class="[$style.value, '_selectable']">{{ release.minSupportedVersion }}</div>
									</div>
									<div :class="$style.field">
										<div :class="$style.label">{{ i18n.ts._adminPanel._updater.migrationRollback }}</div>
										<div :class="$style.value">
											<span :class="[$style.badge, release.migrationRollbackCompatible ? $style.badgeOk : $style.badgeWarn]">
												{{ release.migrationRollbackCompatible ? i18n.ts._adminPanel._updater.rollbackCompatible : i18n.ts._adminPanel._updater.rollbackIncompatible }}
											</span>
										</div>
									</div>
								</div>
							</article>
						</div>
					</section>

					<section :class="[$style.card, '_panel']">
						<div :class="$style.cardTitle"><i class="ti ti-history"></i> {{ i18n.ts._adminPanel._updater.taskHistory }}</div>
						<div v-if="taskList.length === 0" :class="$style.muted">{{ i18n.ts._adminPanel._updater.noTasks }}</div>
						<div v-else class="_gaps">
							<article v-for="task in taskList" :key="task.id" :class="$style.task">
								<div :class="$style.releaseHeader">
									<strong class="_selectable">{{ task.kind }} · {{ task.fromVersion }} → {{ task.toVersion }}</strong>
									<span :class="$style.pill" class="_selectable">{{ task.state }}</span>
								</div>
								<div :class="$style.taskMeta">
									<span class="_selectable">{{ task.id }}</span>
									<span>{{ task.createdAt }} → {{ task.updatedAt }}</span>
									<span v-if="task.errorCode != null" :class="$style.errorCode">{{ task.errorCode }}</span>
								</div>
								<MkInfo v-if="task.recoveryInstructions" warn>{{ task.recoveryInstructions }}</MkInfo>
								<div>
									<MkButton small @click="toggleDetail(task.id)">
										<i :class="selectedTaskId === task.id ? 'ti ti-chevron-up' : 'ti ti-chevron-down'"></i>
										{{ selectedTaskId === task.id ? i18n.ts._adminPanel._updater.hideDetails : i18n.ts._adminPanel._updater.taskDetails }}
									</MkButton>
								</div>
								<template v-if="selectedTaskId === task.id">
									<MkLoading v-if="detailLoading"/>
									<MkInfo v-else-if="detailError !== ''" warn>{{ detailError }}</MkInfo>
									<div v-else-if="selectedTask != null" :class="$style.detail">
										<div :class="$style.fields">
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.taskId }}</div>
												<div :class="[$style.value, $style.mono, '_selectable']">{{ selectedTask.task.id }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.operator }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.operatorId || i18n.ts._adminPanel._updater.none }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.channel }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.channel || i18n.ts._adminPanel._updater.none }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.fromVersion }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.fromVersion }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.toVersion }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.toVersion }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.startedAt }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.startedAt || i18n.ts._adminPanel._updater.none }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.finishedAt }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.finishedAt || i18n.ts._adminPanel._updater.none }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.createdAt }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.createdAt }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.updatedAt }}</div>
												<div :class="[$style.value, '_selectable']">{{ selectedTask.task.updatedAt }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.manifestSha256 }}</div>
												<div :class="[$style.value, $style.mono, '_selectable']">{{ selectedTask.task.manifestSha256 || i18n.ts._adminPanel._updater.none }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.packageSha256 }}</div>
												<div :class="[$style.value, $style.mono, '_selectable']">{{ selectedTask.task.packageSha256 || i18n.ts._adminPanel._updater.none }}</div>
											</div>
											<div :class="$style.field">
												<div :class="$style.label">{{ i18n.ts._adminPanel._updater.backupPath }}</div>
												<div :class="[$style.value, $style.mono, '_selectable']">{{ selectedTask.task.backupPath || i18n.ts._adminPanel._updater.none }}</div>
											</div>
										</div>
										<MkInfo v-if="selectedTask.task.recoveryInstructions" warn>{{ selectedTask.task.recoveryInstructions }}</MkInfo>
										<div :class="$style.subsection">
											<div :class="$style.subTitle">{{ i18n.ts._adminPanel._updater.auditLog }}</div>
											<div v-if="selectedTask.audit.length === 0" :class="$style.muted">{{ i18n.ts._adminPanel._updater.noAudit }}</div>
											<div v-else class="_gaps">
												<article v-for="entry in selectedTask.audit" :key="entry.id" :class="$style.audit">
													<div :class="$style.taskMeta">
														<strong>{{ entry.action }}</strong>
														<span>{{ entry.fromState }} → {{ entry.toState }}</span>
														<span>{{ entry.createdAt }}</span>
														<span v-if="entry.errorCode != null" :class="$style.errorCode">{{ entry.errorCode }}</span>
													</div>
													<div :class="$style.taskMeta">
														<span>{{ i18n.ts._adminPanel._updater.operator }}: {{ entry.actorUserId || i18n.ts._adminPanel._updater.none }}</span>
													</div>
													<div v-if="entry.detail != null" :class="[$style.mono, $style.detailJson, '_selectable']">{{ i18n.ts._adminPanel._updater.auditDetail }}: {{ formatDetail(entry.detail) }}</div>
												</article>
											</div>
										</div>
									</div>
								</template>
							</article>
						</div>
					</section>
				</template>
			</div>
		</SearchMarker>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import { useMkSelect } from '@/composables/use-mkselect.js';
import { definePage } from '@/page.js';
import { i18n } from '@/i18n.js';
import { miunoApi } from '@/utility/misskey-api.js';
import bytes from '@/filters/bytes.js';

type UpdaterStatusValue = 'not_configured' | 'not_installed' | 'ready' | 'incompatible' | 'check_failed';

type UpdaterPublicKey = {
	id: string;
	algorithm: string;
};

type UpdaterService = {
	version: string;
	protocol: string;
	channel: string;
	releaseSource: string;
	publicKeys: UpdaterPublicKey[];
	capabilities: string[];
};

type UpdaterTask = {
	id: string;
	kind: string;
	state: string;
	fromVersion: string;
	toVersion: string;
	channel: string;
	operatorId: string;
	manifestSha256: string;
	packageSha256: string;
	backupPath: string | null;
	errorCode: string | null;
	createdAt: string;
	updatedAt: string;
	startedAt: string | null;
	finishedAt: string | null;
	recoveryInstructions?: string;
};

type UpdaterAudit = {
	id: number;
	taskId: string;
	actorUserId: string | null;
	action: string;
	fromState: string;
	toState: string;
	errorCode: string | null;
	detail: unknown;
	createdAt: string;
};

type UpdaterTaskDetail = {
	task: UpdaterTask;
	audit: UpdaterAudit[];
};

type UpdaterStatus = {
	currentVersion: string;
	enabled: boolean;
	status: UpdaterStatusValue;
	channel: string;
	releaseSource: string;
	publicKeyCount: number;
	updater: UpdaterService | null;
	recentTasks: UpdaterTask[];
};

type UpdaterRelease = {
	version: string;
	channel: string;
	packageUrl: string;
	sha256: string;
	size: number;
	minSupportedVersion: string;
	migrationRollbackCompatible: boolean;
	releaseNotes: string;
};

type UpdaterReleases = {
	status: Exclude<UpdaterStatusValue, 'check_failed'>;
	channel: string;
	releases: UpdaterRelease[];
};

type UpdaterCheckResult = {
	currentVersion: string;
	enabled: boolean;
	status: UpdaterStatusValue;
	channel: string;
	releaseSource: string;
	checkedAt: string | null;
	signatureValid: boolean | null;
	updateAvailable: boolean;
	release: UpdaterRelease | null;
	errorCode: string | null;
	errorMessage: string | null;
};

const status = ref<UpdaterStatus | null>(null);
const releases = ref<UpdaterReleases | null>(null);
const loading = ref(true);
const loadFailed = ref(false);

const {
	model: taskKind,
	def: taskKindDef,
} = useMkSelect({
	items: [
		{ label: i18n.ts._adminPanel._updater.kindUpgrade, value: 'upgrade' },
		{ label: i18n.ts._adminPanel._updater.kindRollback, value: 'rollback' },
	],
	initialValue: 'upgrade',
});
const {
	model: taskSource,
	def: taskSourceDef,
} = useMkSelect({
	items: [
		{ label: i18n.ts._adminPanel._updater.sourceOnline, value: 'online' },
		{ label: i18n.ts._adminPanel._updater.sourceLocal, value: 'local' },
	],
	initialValue: 'online',
});
const checkResult = ref<UpdaterCheckResult | null>(null);
const checking = ref(false);
const checkError = ref('');
const targetVersion = ref('');
const manifestPath = ref('');
const packagePath = ref('');
const submitting = ref(false);
const submitMessage = ref('');
const submitError = ref('');

const selectedTaskId = ref('');
const selectedTask = ref<UpdaterTaskDetail | null>(null);
const detailLoading = ref(false);
const detailError = ref('');

const service = computed(() => status.value?.updater ?? null);
const releaseList = computed(() => releases.value?.releases ?? []);
const taskList = computed(() => status.value?.recentTasks ?? []);

const canUseOnlineRelease = computed(() => (
	checkResult.value?.status === 'ready' &&
	checkResult.value.signatureValid === true &&
	checkResult.value.updateAvailable &&
	checkResult.value.release != null
));

const canSubmit = computed(() => {
	if (status.value?.status !== 'ready' || submitting.value) return false;
	if (targetVersion.value.trim() === '') return false;
	if (taskKind.value === 'upgrade') {
		if (taskSource.value === 'online') {
			return canUseOnlineRelease.value && targetVersion.value.trim() === checkResult.value?.release?.version;
		}
		return manifestPath.value.trim() !== '' && packagePath.value.trim() !== '';
	}
	return true;
});

const statusLabel = computed(() => {
	switch (status.value?.status) {
		case 'ready': return i18n.ts._adminPanel._updater.statusReady;
		case 'not_installed': return i18n.ts._adminPanel._updater.statusNotInstalled;
		case 'incompatible': return i18n.ts._adminPanel._updater.statusIncompatible;
		case 'not_configured':
		default: return i18n.ts._adminPanel._updater.statusNotConfigured;
	}
});

const statusHint = computed(() => {
	switch (status.value?.status) {
		case 'not_configured': return i18n.ts._adminPanel._updater.hintNotConfigured;
		case 'not_installed': return i18n.ts._adminPanel._updater.hintNotInstalled;
		case 'incompatible': return i18n.ts._adminPanel._updater.hintIncompatible;
		default: return '';
	}
});

const statusBadge = computed(() => {
	switch (status.value?.status) {
		case 'ready': return 'ok';
		case 'not_configured': return 'muted';
		default: return 'warn';
	}
});

function errorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

function formatDetail(detail: unknown): string {
	if (typeof detail === 'string') return detail;
	try {
		return JSON.stringify(detail);
	} catch {
		return String(detail);
	}
}

async function load() {
	loading.value = true;
	loadFailed.value = false;
	try {
		const [nextStatus, nextReleases] = await Promise.all([
			miunoApi('admin/updater/status', {}),
			miunoApi('admin/updater/releases', {}),
		]);
		status.value = nextStatus as UpdaterStatus;
		releases.value = nextReleases as UpdaterReleases;
	} catch (err) {
		console.error(err);
		loadFailed.value = true;
	} finally {
		loading.value = false;
	}
}

function useCheckedVersion() {
	const release = checkResult.value?.release;
	if (release == null || !checkResult.value?.updateAvailable) return;
	taskKind.value = 'upgrade';
	taskSource.value = 'online';
	targetVersion.value = release.version;
}

async function checkForUpdates() {
	if (status.value?.status !== 'ready' || checking.value) return;
	checking.value = true;
	checkError.value = '';
	checkResult.value = null;
	try {
		const result = await miunoApi('admin/updater/check', {}) as UpdaterCheckResult;
		checkResult.value = result;
		if (taskKind.value === 'upgrade' && taskSource.value === 'online') {
			targetVersion.value = result.status === 'ready' && result.updateAvailable && result.release != null
				? result.release.version
				: '';
		}
	} catch (err) {
		console.error(err);
		checkError.value = `${i18n.ts._adminPanel._updater.checkFailed}: ${errorMessage(err)}`;
	} finally {
		checking.value = false;
	}
}

async function submitTask() {
	if (!canSubmit.value) return;
	if (!window.confirm(i18n.ts._adminPanel._updater.confirmTask)) return;

	submitting.value = true;
	submitMessage.value = '';
	submitError.value = '';
	try {
		const version = targetVersion.value.trim();
		const created = taskKind.value === 'upgrade'
			? await miunoApi('admin/updater/create-task', taskSource.value === 'online'
				? { kind: 'upgrade', source: 'online', version }
				: {
					kind: 'upgrade',
					source: 'local',
					version,
					manifestPath: manifestPath.value.trim(),
					packagePath: packagePath.value.trim(),
				})
			: await miunoApi('admin/updater/create-task', {
				kind: 'rollback',
				version,
			});
		submitMessage.value = i18n.ts._adminPanel._updater.taskSubmitted;
		targetVersion.value = '';
		manifestPath.value = '';
		packagePath.value = '';
		checkResult.value = null;
		await load();
		await selectTask(created.id);
	} catch (err) {
		console.error(err);
		submitError.value = `${i18n.ts._adminPanel._updater.submitFailed}: ${errorMessage(err)}`;
	} finally {
		submitting.value = false;
	}
}

async function selectTask(taskId: string) {
	selectedTaskId.value = taskId;
	selectedTask.value = null;
	detailError.value = '';
	detailLoading.value = true;
	try {
		selectedTask.value = await miunoApi('admin/updater/task', { taskId }) as UpdaterTaskDetail;
	} catch (err) {
		console.error(err);
		detailError.value = `${i18n.ts._adminPanel._updater.detailFailed}: ${errorMessage(err)}`;
	} finally {
		detailLoading.value = false;
	}
}

async function toggleDetail(taskId: string) {
	if (selectedTaskId.value === taskId) {
		selectedTaskId.value = '';
		selectedTask.value = null;
		detailError.value = '';
		return;
	}
	await selectTask(taskId);
}

const headerActions = computed(() => [{
	text: i18n.ts.reload,
	icon: 'ti ti-refresh',
	handler: load,
}]);

const headerTabs = computed(() => []);

onMounted(load);

definePage(() => ({
	title: i18n.ts._adminPanel._updater.title,
	icon: 'ti ti-cloud-download',
}));
</script>

<style module lang="scss">
.failed {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	flex-wrap: wrap;
}

.card {
	padding: 20px;
	display: flex;
	flex-direction: column;
	gap: 16px;
	border-radius: 12px;
}

.cardTitle {
	display: flex;
	align-items: center;
	gap: 8px;
	font-weight: 700;
}

.fields,
.releaseFields,
.formGrid {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
	gap: 14px;
}

.field {
	display: flex;
	flex-direction: column;
	gap: 4px;
	min-width: 0;
}

.label {
	font-size: 0.85em;
	opacity: 0.75;
}

.value {
	overflow-wrap: anywhere;
}

.mono {
	font-family: monospace;
	font-size: 0.9em;
}

.muted {
	opacity: 0.7;
}

.hint {
	font-size: 0.9em;
}

.notes {
	white-space: pre-wrap;
	overflow-wrap: anywhere;
}

.actions {
	display: flex;
	gap: 8px;
	flex-wrap: wrap;
}

.pills {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
}

.pill {
	display: inline-flex;
	align-items: center;
	padding: 2px 8px;
	border-radius: 999px;
	background: var(--MI_THEME-buttonBg);
	font-size: 0.85em;
}

.badge {
	display: inline-flex;
	align-items: center;
	padding: 2px 8px;
	border-radius: 6px;
	font-size: 0.85em;
}

.badgeOk {
	background: rgba(52, 168, 83, 0.16);
	color: var(--MI_THEME-success);
}

.badgeWarn {
	background: rgba(251, 191, 36, 0.18);
	color: var(--MI_THEME-warn);
}

.badgeMuted {
	background: var(--MI_THEME-buttonBg);
	opacity: 0.8;
}

.subsection {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.subTitle {
	font-weight: 600;
}

.release,
.task,
.audit {
	padding: 14px;
	border-radius: 10px;
	background: var(--MI_THEME-buttonBg);
	display: flex;
	flex-direction: column;
	gap: 10px;
}

.releaseHeader {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	flex-wrap: wrap;
}

.taskMeta {
	display: flex;
	flex-wrap: wrap;
	gap: 10px;
	font-size: 0.85em;
	opacity: 0.8;
}

.detail {
	display: flex;
	flex-direction: column;
	gap: 14px;
	padding-top: 4px;
	border-top: 1px solid var(--MI_THEME-divider);
}

.audit {
	background: var(--MI_THEME-bg);
}

.detailJson {
	overflow-wrap: anywhere;
	white-space: pre-wrap;
}

.errorCode {
	color: var(--MI_THEME-error);
}
</style>
