<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 800px;">
		<div class="_gaps_m">
			<MkInfo v-if="pending.length > 0">{{ i18n.ts._adminPanel._signupApproval.description }}</MkInfo>

			<div v-if="pending.length > 0" :class="$style.toolbar">
				<label :class="$style.selectAll">
					<input type="checkbox" :checked="allSelected" :disabled="busy" @change="toggleAll($event)"/>
					<span>{{ i18n.ts._adminPanel._signupApproval.selectAll }}</span>
				</label>
				<div :class="$style.bulkActions">
					<MkButton small primary :disabled="busy || selectedIds.length === 0" @click="approve(selectedIds)">
						{{ i18n.ts._adminPanel._signupApproval.approveSelected }} ({{ selectedIds.length }})
					</MkButton>
					<MkButton small danger :disabled="busy || selectedIds.length === 0" @click="reject(selectedIds)">
						{{ i18n.ts._adminPanel._signupApproval.rejectSelected }} ({{ selectedIds.length }})
					</MkButton>
				</div>
			</div>

			<MkLoading v-if="loading && pending.length === 0"/>
			<MkError v-else-if="error" @retry="fetchPending"/>
			<MkResult v-else-if="pending.length === 0" type="empty">
				{{ i18n.ts._adminPanel._signupApproval.empty }}
			</MkResult>
			<div v-else class="_gaps_s">
				<div v-for="item in pending" :key="item.id" :class="[$style.item, { [$style.itemSelected]: selected.has(item.id) }]">
					<label :class="$style.itemCheck">
						<input type="checkbox" :checked="selected.has(item.id)" :disabled="busy" @change="toggle(item.id, $event)"/>
					</label>
					<div :class="$style.itemBody">
						<div :class="$style.itemHeader">
							<span :class="$style.username">@{{ item.username }}</span>
							<time :class="$style.date">{{ dateString(item.createdAt) }}</time>
						</div>
						<div v-if="item.email" :class="$style.field"><i class="ti ti-mail"></i> {{ item.email }}</div>
						<div v-if="item.reason" :class="$style.reason"><i class="ti ti-message"></i> {{ item.reason }}</div>
					</div>
					<div :class="$style.itemActions">
						<MkButton small primary :disabled="busy" @click="approve([item.id])">
							{{ i18n.ts._adminPanel._signupApproval.approve }}
						</MkButton>
						<MkButton small danger :disabled="busy" @click="reject([item.id])">
							{{ i18n.ts._adminPanel._signupApproval.reject }}
						</MkButton>
					</div>
				</div>
			</div>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import type { OperationInputs, OperationOutputs } from '../../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { dateString } from '@/filters/date.js';
import { definePage } from '@/page.js';

type PendingApproval = OperationOutputs['admin/signup-approval/list'][number];
type ApprovalResult = OperationOutputs['admin/signup-approval/approve'];

const pending = ref<PendingApproval[]>([]);
const selected = ref(new Set<string>());
const loading = ref(false);
const error = ref(false);
const busy = ref(false);

const selectedIds = computed(() => pending.value.filter(item => selected.value.has(item.id)).map(item => item.id));
const allSelected = computed(() => pending.value.length > 0 && selectedIds.value.length === pending.value.length);

async function fetchPending() {
	if (loading.value) return;
	loading.value = true;
	error.value = false;
	try {
		pending.value = await miunoApi('admin/signup-approval/list', {});
		const existing = new Set(pending.value.map(item => item.id));
		for (const id of selected.value) {
			if (!existing.has(id)) selected.value.delete(id);
		}
	} catch {
		error.value = true;
	} finally {
		loading.value = false;
	}
}

function toggle(id: string, event: Event) {
	if ((event.target as HTMLInputElement).checked) {
		selected.value.add(id);
	} else {
		selected.value.delete(id);
	}
}

function toggleAll(event: Event) {
	if ((event.target as HTMLInputElement).checked) {
		selected.value = new Set(pending.value.map(item => item.id));
	} else {
		selected.value.clear();
	}
}

function usernameOf(id: string) {
	return pending.value.find(item => item.id === id)?.username ?? id;
}

async function reportResult(kind: 'approve' | 'reject', result: ApprovalResult) {
	const label = i18n.ts._adminPanel._signupApproval;
	if (result.failed.length === 0) {
		await os.alert({
			type: 'success',
			text: kind === 'approve'
				? i18n.tsx._adminPanel._signupApproval.approved({ count: result.succeeded.length })
				: i18n.tsx._adminPanel._signupApproval.rejected({ count: result.succeeded.length }),
		});
		return;
	}

	const lines = result.failed.map(item => `@${usernameOf(item.id)}: ${item.error}`).join('\n');
	await os.alert({
		type: 'warning',
		title: label.failedTitle,
		text: result.succeeded.length > 0
			? `${i18n.tsx._adminPanel._signupApproval.partialSuccess({ count: result.succeeded.length })}\n\n${lines}`
			: lines,
	});
}

async function approve(ids: string[]) {
	if (busy.value || ids.length === 0) return;
	busy.value = true;
	try {
		const result = await miunoApi('admin/signup-approval/approve', { ids });
		await reportResult('approve', result);
	} catch (err) {
		await os.alert({ type: 'error', text: String(err) });
	} finally {
		busy.value = false;
		await fetchPending();
	}
}

async function reject(ids: string[]) {
	if (busy.value || ids.length === 0) return;

	const { canceled, result: note } = await os.inputText({
		title: i18n.ts._adminPanel._signupApproval.rejectTitle,
		text: i18n.ts._adminPanel._signupApproval.rejectNote,
		default: '',
	});
	if (canceled || note == null) return;

	const input: OperationInputs['admin/signup-approval/reject'] = { ids };
	if (note.trim() !== '') input.note = note.trim();

	busy.value = true;
	try {
		const result = await miunoApi('admin/signup-approval/reject', input);
		await reportResult('reject', result);
	} catch (err) {
		await os.alert({ type: 'error', text: String(err) });
	} finally {
		busy.value = false;
		await fetchPending();
	}
}

const headerActions = computed(() => [{
	icon: 'ti ti-refresh',
	text: i18n.ts._adminPanel._signupApproval.refresh,
	handler: () => {
		fetchPending();
	},
}]);

const headerTabs = computed(() => []);

await fetchPending();

definePage(() => ({
	title: i18n.ts._adminPanel._signupApproval.title,
	icon: 'ti ti-user-check',
}));
</script>

<style lang="scss" module>
.toolbar {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
}

.selectAll,
.itemCheck {
	display: inline-flex;
	align-items: center;
	gap: 8px;
	cursor: pointer;

	> input {
		width: 18px;
		height: 18px;
		margin: 0;
		accent-color: var(--MI_THEME-accent);
	}
}

.bulkActions,
.itemActions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
}

.item {
	display: flex;
	align-items: flex-start;
	gap: 12px;
	padding: 16px;
	border-radius: var(--MI-radius);
	background: var(--MI_THEME-panel);
}

.itemSelected {
	background: var(--MI_THEME-panelHighlight);
}

.itemCheck {
	padding-top: 2px;
}

.itemBody {
	flex: 1;
	min-width: 0;
	display: flex;
	flex-direction: column;
	gap: 6px;
}

.itemHeader {
	display: flex;
	flex-wrap: wrap;
	align-items: baseline;
	justify-content: space-between;
	gap: 8px;
}

.username {
	font-weight: 700;
	overflow-wrap: anywhere;
}

.date {
	color: var(--MI_THEME-fgTransparentWeak);
	font-size: 0.85em;
}

.field,
.reason {
	overflow-wrap: anywhere;
}

.reason {
	white-space: pre-wrap;
}

.itemActions {
	flex-shrink: 0;
}

@media (max-width: 600px) {
	.item {
		flex-wrap: wrap;
	}

	.itemActions {
		width: 100%;
		justify-content: flex-end;
	}
}
</style>
