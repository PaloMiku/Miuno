<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section :class="$style.root" class="_panel">
	<div :class="$style.heading">
		<strong><i class="ti ti-ticket"></i> {{ i18n.ts._noteLottery.title }}</strong>
		<span :class="$style.state">{{ i18n.ts._noteLottery.states[lottery.state] }}</span>
	</div>
	<div :class="$style.details">
		<span>{{ i18n.ts._noteLottery.participantCount }}: {{ number(lottery.participantCount) }}</span>
		<span>{{ i18n.ts._noteLottery.winnerCount }}: {{ number(lottery.winnerCount) }}</span>
		<span>{{ i18n.ts._noteLottery.endsAt }}: <MkTime :time="lottery.endsAt" mode="detail"/></span>
	</div>
	<div v-if="lottery.state === 'open' && lottery.myParticipation" :class="$style.joined">
		<i class="ti ti-check"></i> {{ i18n.ts._noteLottery.joined }}
	</div>
	<MkA :to="`/lotteries/${lottery.id}`" :class="$style.link">{{ i18n.ts._noteLottery.openDetails }} <i class="ti ti-arrow-right"></i></MkA>
</section>
</template>

<script lang="ts" setup>
import { i18n } from '@/i18n.js';
import number from '@/filters/number.js';

defineProps<{
	lottery: {
		id: string;
		state: 'open' | 'frozen' | 'drawn' | 'cancelled';
		winnerCount: number;
		endsAt: string;
		participantCount: number;
		myParticipation?: boolean;
	};
}>();
</script>

<style lang="scss" module>
.root {
	margin-top: 10px;
	padding: 12px;
	border-radius: 10px;
	background: color-mix(in srgb, var(--MI_THEME-accent) 7%, var(--MI_THEME-panel));
}

.heading,
.details {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px 16px;
}

.heading {
	justify-content: space-between;
}

.state {
	padding: 2px 8px;
	border-radius: 99px;
	background: var(--MI_THEME-panel);
	font-size: .85em;
}

.details {
	margin-top: 8px;
	color: var(--MI_THEME-fgTransparentWeak);
	font-size: .9em;
}

.joined {
	margin-top: 8px;
	color: var(--MI_THEME-success);
}

.link {
	display: inline-flex;
	gap: 6px;
	align-items: center;
	margin-top: 10px;
	color: var(--MI_THEME-accent);
}

:global(html[data-miuno-theme]) {
	.root {
		padding: 14px;
		border: 1px solid color-mix(in srgb, var(--MI_THEME-accent) 22%, transparent);
		border-radius: var(--MI-radiusControl);
		background: linear-gradient(110deg, color-mix(in srgb, var(--MI_THEME-accent) 10%, transparent), color-mix(in srgb, var(--MI_THEME-love) 5%, transparent));
	}

	.heading strong {
		display: inline-flex;
		align-items: center;
		gap: 8px;

		i {
			color: var(--MI_THEME-accent);
			font-size: 1.2em;
		}
	}

	.state,
	.details,
	.link {
		font-size: max(12px, .9em);
	}

	.state {
		color: var(--MI_THEME-accent);
		background: var(--MI-softAccentBg);
	}

	.details {
		gap: 4px 18px;
		color: color-mix(in srgb, var(--MI_THEME-fg) 80%, transparent);
	}

	.link {
		font-weight: 600;
	}
}
</style>
