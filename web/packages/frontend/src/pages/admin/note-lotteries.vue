<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :header="i18n.ts._noteLottery.adminTitle">
	<div class="_spacer" style="--MI_SPACER-w: 900px;">
		<div class="_gaps">
			<MkSelect v-model="stateFilter" :items="stateOptions" @update:modelValue="changeFilter"/>
			<MkLoading v-if="loading && items.length === 0"/>
			<MkError v-else-if="error" @retry="load(true)"/>
			<MkInfo v-else-if="items.length === 0">{{ i18n.ts.noNotes }}</MkInfo>
			<div v-else class="_gaps">
				<section v-for="lottery in items" :key="lottery.id" class="_panel" :class="$style.card">
					<div :class="$style.header">
						<div>
							<strong>{{ i18n.ts._noteLottery.states[lottery.state] }}</strong>
							<small>{{ i18n.ts._noteLottery.createdAt }} <MkTime :time="lottery.createdAt ?? lottery.endsAt" mode="detail"/></small>
						</div>
						<MkA :to="`/lotteries/${lottery.id}`" class="_button">{{ i18n.ts._noteLottery.openDetails }}</MkA>
					</div>
					<div :class="$style.details">
						<span>{{ i18n.ts._noteLottery.participantCount }}: {{ lottery.participantCount }}</span>
						<span>{{ i18n.ts._noteLottery.winnerCount }}: {{ lottery.winnerCount }}</span>
						<span>{{ i18n.ts._noteLottery.endsAt }}: <MkTime :time="lottery.endsAt" mode="detail"/></span>
						<span v-if="lottery.ownerId">{{ i18n.ts._noteLottery.owner }}: <MkA :to="`/admin/user/${lottery.ownerId}`"><code>{{ lottery.ownerId }}</code></MkA></span>
						<span v-if="lottery.noteId">{{ i18n.ts._noteLottery.openPost }}: <MkA :to="`/notes/${lottery.noteId}`"><code>{{ lottery.noteId }}</code></MkA></span>
					</div>
					<div v-if="iAmAdmin && lottery.state === 'open'" :class="$style.cancel">
						<MkTextarea v-model="cancelReasons[lottery.id]" :max="500">
							<template #label>{{ i18n.ts._noteLottery.moderationCancelReason }}</template>
						</MkTextarea>
						<MkButton danger :disabled="!cancelReasons[lottery.id]?.trim()" @click="cancelLottery(lottery)">{{ i18n.ts._noteLottery.moderationCancel }}</MkButton>
					</div>
				</section>
				<MkButton v-if="nextCursor" :disabled="loading" @click="load(false)">{{ i18n.ts._noteLottery.loadMore }}</MkButton>
				<MkLoading v-if="loading"/>
			</div>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, reactive } from 'vue';
import type { OperationInputs, OperationOutputs } from '../../../../../../sdk/typescript/src/miuno.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { iAmAdmin } from '@/i.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { definePage } from '@/page.js';
import MkSelect from '@/components/MkSelect.vue';
import MkButton from '@/components/MkButton.vue';
import MkTextarea from '@/components/MkTextarea.vue';

type State = NonNullable<OperationInputs['admin/notes/lotteries/list']['state']>;
type Lottery = OperationOutputs['admin/notes/lotteries/list']['items'][number];

const stateFilter = ref<State | 'all'>('all');
const stateOptions = [
	{ value: 'all', label: i18n.ts._noteLottery.filterAll },
	{ value: 'open', label: i18n.ts._noteLottery.states.open },
	{ value: 'frozen', label: i18n.ts._noteLottery.states.frozen },
	{ value: 'drawn', label: i18n.ts._noteLottery.states.drawn },
	{ value: 'cancelled', label: i18n.ts._noteLottery.states.cancelled },
];
const items = ref<Lottery[]>([]);
const cancelReasons = reactive<Record<string, string>>({});
const nextCursor = ref<string | null>(null);
const loading = ref(false);
const error = ref(false);

async function load(reset = true) {
	if (loading.value) return;
	loading.value = true;
	error.value = false;
	try {
		const input: OperationInputs['admin/notes/lotteries/list'] = { limit: 50 };
		if (stateFilter.value !== 'all') input.state = stateFilter.value;
		if (!reset && nextCursor.value) input.beforeId = nextCursor.value;
		const result = await miunoApi('admin/notes/lotteries/list', input);
		items.value = reset ? result.items : [...items.value, ...result.items];
		nextCursor.value = result.nextCursor;
	} catch {
		error.value = true;
	} finally {
		loading.value = false;
	}
}

function changeFilter() {
	void load(true);
}

async function cancelLottery(lottery: Lottery) {
	const reason = cancelReasons[lottery.id]?.trim();
	if (!iAmAdmin || !reason) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		title: i18n.ts._noteLottery.moderationCancel,
		text: `${i18n.ts._noteLottery.states.open}: ${lottery.id}`,
	});
	if (canceled) return;
	try {
		await miunoApi('admin/notes/lotteries/cancel', { lotteryId: lottery.id, reason });
		cancelReasons[lottery.id] = '';
		await load(true);
	} catch (cause) {
		await os.alert({ type: 'error', text: cause instanceof Error ? cause.message : String(cause) });
	}
}

await load();

definePage(() => ({
	title: i18n.ts._noteLottery.manage,
	icon: 'ti ti-confetti',
}));
</script>

<style lang="scss" module>
.card {
	padding: 16px;
}

.header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
}

.header > div,
.details,
.cancel {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 12px;
}

.header > div {
	align-items: flex-start;
	flex-direction: column;
}

.details {
	margin-top: 12px;
	opacity: 0.8;
}

.cancel {
	align-items: flex-end;
	margin-top: 16px;
}

.cancel > :first-child {
	flex: 1 1 320px;
}
</style>
