<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
	<PageWithHeader :header="i18n.ts._noteLottery.title">
		<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px">
			<MkLoading v-if="loading" />
			<MkError v-else-if="error" @retry="load" />
			<template v-else-if="lottery">
				<section class="_panel" :class="$style.panel">
					<div :class="$style.header">
						<div>
							<h1>{{ i18n.ts._noteLottery.title }}</h1>
						</div>
						<MkA v-if="lottery.noteId" :to="`/notes/${lottery.noteId}`" class="_button"> <i class="ti ti-notes"></i> {{ i18n.ts._noteLottery.openPost }} </MkA>
					</div>
					<div :class="[$style.stage, stageClass[lottery.state]]" role="status">
						<i :class="`ti ti-${stageIcon[lottery.state]}`"></i>
						<div>
							<strong>{{ i18n.ts._noteLottery.states[lottery.state] }}</strong>
							<p>{{ i18n.ts._noteLottery.stageDescriptions[lottery.state] }}</p>
						</div>
					</div>
					<div :class="$style.summary">
						<div :class="$style.metric">
							<small>{{ i18n.ts._noteLottery.endsAt }}</small
							><MkTime :time="lottery.endsAt" mode="detail" />
						</div>
						<div :class="$style.metric">
							<small>{{ i18n.ts._noteLottery.participantCount }}</small
							>{{ lottery.participantCount }}
						</div>
						<div :class="$style.metric">
							<small>{{ i18n.ts._noteLottery.winnerCount }}</small
							>{{ lottery.winnerCount }}
						</div>
						<div v-if="lottery.beaconRound" :class="$style.metric">
							<small>{{ i18n.ts._noteLottery.beaconRound }}</small
							>{{ lottery.beaconRound }}
						</div>
					</div>
					<div v-if="lottery.state === 'open'" :class="$style.actions">
						<MkButton v-if="$i && (!participation?.participated || participation.state === 'withdrawn')" primary @click="join">{{ i18n.ts._noteLottery.join }}</MkButton>
						<MkButton v-else-if="$i && participation?.state === 'joined'" @click="leave">{{ i18n.ts._noteLottery.leave }}</MkButton>
						<span v-else-if="!$i">{{ i18n.ts._noteLottery.signInToJoin }}</span>
						<MkButton v-if="isOwner" danger @click="cancel">{{ i18n.ts._noteLottery.cancel }}</MkButton>
					</div>
					<div v-if="participation?.credential" :class="$style.credential">
						<strong>{{ i18n.ts._noteLottery.credential }}</strong>
						<div :class="$style.credentialValue">
							<code>{{ participation.credential }}</code>
							<button class="_button" @click="copyCredential"><i class="ti ti-copy"></i> {{ i18n.ts.copy }}</button>
						</div>
						<small>{{ i18n.ts._noteLottery.credentialDescription }}</small>
					</div>
				</section>

				<section v-if="lottery.state === 'frozen' || lottery.state === 'drawn'" class="_panel" :class="$style.section">
					<h2>{{ i18n.ts._noteLottery.participantSnapshot }} ({{ visibleParticipants.length }} / {{ participants.length }})</h2>
					<MkButton v-if="visibleParticipants.length < participants.length" :class="$style.loadMore" @click="loadMoreParticipants">{{
						i18n.ts._noteLottery.loadMoreParticipants
					}}</MkButton>
					<ol :class="$style.list">
						<li v-for="participant in visibleParticipants" :key="participant.userId" :class="$style.person">
							<span :class="$style.personPosition">{{ participant.position }}</span>
							<MkA v-if="userProfiles[participant.userId]" :to="userPage(userProfiles[participant.userId])" :class="$style.personProfile">
								<MkAvatar :user="userProfiles[participant.userId]" :class="$style.personAvatar" />
								<span :class="$style.personName"><MkUserName :user="userProfiles[participant.userId]" /><MkAcct :user="userProfiles[participant.userId]" /></span>
							</MkA>
							<code>{{ participant.userId }}</code>
						</li>
					</ol>
				</section>

				<section v-if="lottery.state === 'drawn' && lottery.proof" class="_panel" :class="$style.section">
					<h2>{{ i18n.ts._noteLottery.result }}</h2>
					<ol :class="$style.list">
						<li v-for="(winner, index) in lottery.proof.winners" :key="winner" :class="$style.person">
							<span :class="$style.personPosition">{{ index + 1 }}</span>
							<MkA v-if="userProfiles[winner]" :to="userPage(userProfiles[winner])" :class="$style.personProfile">
								<MkAvatar :user="userProfiles[winner]" :class="$style.personAvatar" />
								<span :class="$style.personName"><MkUserName :user="userProfiles[winner]" /><MkAcct :user="userProfiles[winner]" /></span>
							</MkA>
							<code>{{ winner }}</code>
						</li>
					</ol>
					<div :class="$style.proofActions">
						<MkButton primary :disabled="verification === 'checking'" @click="verifyProof">
							{{ verification === 'checking' ? i18n.ts._noteLottery.verifying : i18n.ts._noteLottery.verify }}
						</MkButton>
						<button class="_button" @click="downloadProof"><i class="ti ti-download"></i> {{ i18n.ts._noteLottery.downloadProof }}</button>
					</div>
					<p v-if="verification === 'valid'" role="status" :class="$style.valid"><i class="ti ti-circle-check"></i> {{ i18n.ts._noteLottery.proofValid }}</p>
					<p v-else-if="verification === 'invalid'" role="alert" :class="$style.invalid">
						<i class="ti ti-circle-x"></i> {{ i18n.ts._noteLottery.proofInvalid }}: {{ verificationError }}
					</p>
				</section>

				<section v-if="audit.length > 0" class="_panel" :class="$style.section">
					<h2>{{ i18n.ts._noteLottery.audit }}</h2>
					<ol :class="$style.audit">
						<li v-for="event in audit" :key="event.id">
							<strong>{{ event.action }}</strong>
							<span><MkTime :time="event.createdAt" mode="detail" /></span>
							<code v-if="event.actorId">{{ event.actorId }}</code>
						</li>
					</ol>
				</section>
			</template>
		</div>
	</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, ref, useCssModule } from 'vue';
import type * as Misskey from 'misskey-js';
import type { OperationOutputs, NoteLotteryProof } from '../../../../../sdk/typescript/src/miuno.js';
import { miunoApi, misskeyApi } from '@/utility/misskey-api.js';
import { verifyNoteLotteryProof } from '@/utility/note-lottery-proof.js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import MkButton from '@/components/MkButton.vue';
import { copyToClipboard } from '@/utility/copy-to-clipboard.js';
import { userPage } from '@@/js/user.js';

const props = defineProps<{ lotteryId: string }>();
const lotteryId = props.lotteryId;
type Lottery = OperationOutputs['notes/lotteries/show'];
type Participation = OperationOutputs['notes/lotteries/my-participation'];
type ParticipantResponse = OperationOutputs['notes/lotteries/participants'];

const styles = useCssModule();
const stageClass = {
	open: styles.stageOpen,
	frozen: styles.stageFrozen,
	drawn: styles.stageDrawn,
	cancelled: styles.stageCancelled,
} satisfies Record<Lottery['state'], string>;
const stageIcon = {
	open: 'ticket',
	frozen: 'lock',
	drawn: 'trophy',
	cancelled: 'circle-x',
} satisfies Record<Lottery['state'], string>;
const participantPageSize = 50;

const loading = ref(true);
const error = ref(false);
const lottery = ref<Lottery | null>(null);
const participation = ref<Participation | null>(null);
const participants = ref<ParticipantResponse['participants']>([]);
const visibleParticipantCount = ref(participantPageSize);
const visibleParticipants = computed(() => participants.value.slice(0, visibleParticipantCount.value));
const userProfiles = ref<Record<string, Misskey.entities.UserDetailed>>({});
const audit = ref<ParticipantResponse['audit']>([]);
const isOwner = ref(false);
const verification = ref<'idle' | 'checking' | 'valid' | 'invalid'>('idle');
const verificationError = ref('');

async function load() {
	loading.value = true;
	error.value = false;
	visibleParticipantCount.value = participantPageSize;
	try {
		lottery.value = await miunoApi('notes/lotteries/show', { lotteryId });
		if (lottery.value.state === 'frozen' || lottery.value.state === 'drawn') {
			const snapshot = await miunoApi('notes/lotteries/participants', { lotteryId });
			participants.value = snapshot.participants;
			audit.value = snapshot.audit;
			void loadUserProfiles([...visibleParticipants.value.map((participant) => participant.userId), ...(lottery.value.proof?.winners ?? [])]);
		}
		if ($i) {
			participation.value = await miunoApi('notes/lotteries/my-participation', { lotteryId });
		}
		if ($i && lottery.value.noteId) {
			try {
				const note = await misskeyApi('notes/show', { noteId: lottery.value.noteId });
				isOwner.value = note.userId === $i.id;
			} catch {
				isOwner.value = false;
			}
		}
	} catch {
		error.value = true;
	} finally {
		loading.value = false;
	}
}

async function loadUserProfiles(userIds: string[]) {
	const missingUserIds = [...new Set(userIds)].filter((userId) => !userProfiles.value[userId]);
	if (missingUserIds.length === 0) return;
	try {
		const response = await misskeyApi('users/show', { userIds: missingUserIds });
		const users = Array.isArray(response) ? response : [response];
		userProfiles.value = {
			...userProfiles.value,
			...Object.fromEntries(users.map((user) => [user.id, user])),
		};
	} catch {}
}

async function loadMoreParticipants() {
	visibleParticipantCount.value = Math.min(visibleParticipantCount.value + participantPageSize, participants.value.length);
	await loadUserProfiles(visibleParticipants.value.map((participant) => participant.userId));
}

function copyCredential() {
	if (participation.value?.credential) copyToClipboard(participation.value.credential);
}

function downloadProof() {
	if (!lottery.value?.proof) return;
	const objectUrl = URL.createObjectURL(new Blob([JSON.stringify(lottery.value.proof, null, 2)], { type: 'application/json' }));
	const link = window.document.createElement('a');
	link.href = objectUrl;
	link.download = `note-lottery-${lottery.value.id}-proof.json`;
	link.click();
	URL.revokeObjectURL(objectUrl);
}

async function join() {
	try {
		await miunoApi('notes/lotteries/join', { lotteryId });
		await load();
	} catch (cause) {
		await os.alert({ type: 'error', text: String(cause) });
	}
}

async function leave() {
	try {
		await miunoApi('notes/lotteries/leave', { lotteryId });
		await load();
	} catch (cause) {
		await os.alert({ type: 'error', text: String(cause) });
	}
}

async function cancel() {
	const confirmation = await os.confirm({ type: 'warning', text: i18n.ts._noteLottery.cancelConfirm });
	if (confirmation.canceled) return;
	try {
		await miunoApi('notes/lotteries/cancel', { lotteryId });
		await load();
	} catch (cause) {
		await os.alert({ type: 'error', text: String(cause) });
	}
}

async function verifyProof() {
	if (!lottery.value?.proof) return;
	verification.value = 'checking';
	verificationError.value = '';
	try {
		await verifyNoteLotteryProof(lottery.value.proof as NoteLotteryProof);
		verification.value = 'valid';
	} catch (cause) {
		verification.value = 'invalid';
		verificationError.value = cause instanceof Error ? cause.message : String(cause);
	}
}

await load();
</script>

<style lang="scss" module>
.panel,
.section {
	padding: 20px;
}

.section {
	margin-top: 16px;
}

.header,
.actions,
.proofActions {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 12px;
}

.header {
	justify-content: space-between;
}

.header h1,
.section h2 {
	margin: 0;
}

.stage {
	display: flex;
	align-items: flex-start;
	gap: 12px;
	margin-top: 16px;
	padding: 14px 16px;
	border: 1px solid transparent;
	border-radius: 10px;
}

.stage > i {
	font-size: 1.25em;
	line-height: 1.4;
}

.stage strong {
	display: block;
}

.stage p {
	margin: 4px 0 0;
	color: var(--MI_THEME-fgTransparentWeak);
}

.stageOpen {
	color: var(--MI_THEME-accent);
	background: color-mix(in srgb, var(--MI_THEME-accent) 10%, var(--MI_THEME-panel));
}

.stageFrozen {
	color: var(--MI_THEME-fg);
	background: color-mix(in srgb, var(--MI_THEME-fg) 5%, var(--MI_THEME-panel));
	border-color: var(--MI_THEME-divider);
}

.stageDrawn {
	color: var(--MI_THEME-success);
	background: color-mix(in srgb, var(--MI_THEME-success) 10%, var(--MI_THEME-panel));
}

.stageCancelled {
	color: var(--MI_THEME-error);
	background: color-mix(in srgb, var(--MI_THEME-error) 8%, var(--MI_THEME-panel));
}

.summary {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
	gap: 8px;
	margin-top: 16px;
}

.metric {
	display: grid;
	gap: 4px;
	padding: 12px;
	border-radius: 8px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 4%, var(--MI_THEME-panel));
}

.summary small {
	color: var(--MI_THEME-fgTransparentWeak);
}

.actions,
.proofActions {
	margin-top: 18px;
}

.credential {
	display: grid;
	gap: 6px;
	margin-top: 16px;
}

.credentialValue {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px;
}

.credentialValue code {
	flex: 1;
	min-width: 0;
}

.credential > small {
	color: var(--MI_THEME-fgTransparentWeak);
}

.credential code,
.list code,
.audit code {
	font-family: var(--MI_FONT-monospace);
	word-break: break-all;
}

.list {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
	gap: 8px;
	max-height: 360px;
	overflow: auto;
	margin: 12px 0 0;
	padding: 0;
	list-style: none;
}

.person {
	display: grid;
	grid-template-columns: auto minmax(0, 1fr);
	gap: 6px 10px;
	align-items: center;
	min-width: 0;
	padding: 10px;
	border-radius: 8px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 4%, var(--MI_THEME-panel));
}

.personPosition {
	display: grid;
	place-items: center;
	width: 24px;
	height: 24px;
	border-radius: 50%;
	background: color-mix(in srgb, var(--MI_THEME-accent) 12%, var(--MI_THEME-panel));
	color: var(--MI_THEME-accent);
	font-size: 0.8em;
	font-weight: 700;
}

.personProfile {
	display: flex;
	align-items: center;
	gap: 8px;
	min-width: 0;
	color: inherit;
	text-decoration: none;
}

.personAvatar {
	flex: 0 0 auto;
	width: 32px;
	height: 32px;
}

.personName {
	display: grid;
	gap: 2px;
	min-width: 0;
	overflow: hidden;
}

.personName > :last-child {
	color: var(--MI_THEME-fgTransparentWeak);
	font-size: 0.8em;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.person code {
	grid-column: 2;
	min-width: 0;
	color: var(--MI_THEME-fgTransparentWeak);
	font-size: 0.72em;
}

.loadMore {
	margin-top: 12px;
}

.audit {
	margin: 12px 0 0;
	padding: 0;
	list-style: none;
}

.audit li {
	display: flex;
	flex-wrap: wrap;
	gap: 6px 12px;
	align-items: center;
	padding: 8px 0;
	border-top: 1px solid var(--MI_THEME-divider);
}

.audit li span {
	color: var(--MI_THEME-fgTransparentWeak);
}

.valid {
	color: var(--MI_THEME-success);
}

.invalid {
	color: var(--MI_THEME-error);
	word-break: break-word;
}
</style>
