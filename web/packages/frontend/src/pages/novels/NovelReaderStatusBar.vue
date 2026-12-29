<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
	<div :class="$style.statusBar" role="status" :aria-label="t.readerStatusBar">
		<span :class="$style.item">{{ batteryLabel }}</span>
		<span :class="$style.item">{{ timeLabel }}</span>
		<span :class="$style.item">{{ page }}/{{ pageCount }}</span>
		<span :class="$style.chapter" :title="chapter">{{ chapter }}</span>
	</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, triggerRef } from 'vue';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	page: number;
	pageCount: number;
	chapter: string;
}>();

type BatteryManagerLike = EventTarget & {
	level: number;
	charging: boolean;
};
type NavigatorWithBattery = Navigator & {
	getBattery?: () => Promise<BatteryManagerLike>;
};

const t = i18n.ts._novels;
const now = ref(new Date());
const battery = shallowRef<BatteryManagerLike | null>(null);
let disposed = false;
let clockTimer: number | null = null;

const timeLabel = computed(() => {
	const hours = String(now.value.getHours()).padStart(2, '0');
	const minutes = String(now.value.getMinutes()).padStart(2, '0');
	return `${hours}:${minutes}`;
});

const batteryLabel = computed(() => {
	if (battery.value == null) return '--%';
	const level = Math.round(Math.max(0, Math.min(1, battery.value.level)) * 100);
	return `${level}%`;
});

function onBatteryChange(): void {
	triggerRef(battery);
}

onMounted(async () => {
	clockTimer = window.setInterval(() => {
		now.value = new Date();
	}, 10_000);
	now.value = new Date();
	const navigatorWithBattery = navigator as NavigatorWithBattery;
	if (typeof navigatorWithBattery.getBattery !== 'function') return;
	try {
		const manager = await navigatorWithBattery.getBattery();
		if (disposed || manager == null) return;
		battery.value = manager;
		manager.addEventListener('levelchange', onBatteryChange);
		manager.addEventListener('chargingchange', onBatteryChange);
	} catch {
		// Battery Status API is unavailable or denied.
	}
});

onBeforeUnmount(() => {
	disposed = true;
	if (clockTimer != null) window.clearInterval(clockTimer);
	battery.value?.removeEventListener('levelchange', onBatteryChange);
	battery.value?.removeEventListener('chargingchange', onBatteryChange);
});
</script>

<style lang="scss" module>
.statusBar {
	position: sticky;
	bottom: 0;
	z-index: 8;
	display: grid;
	grid-template-columns: auto auto auto minmax(0, 1fr);
	gap: 10px;
	align-items: center;
	box-sizing: border-box;
	margin-top: auto;
	padding: 5px 10px;
	border-top: solid 0.5px var(--MI_THEME-divider);
	background: color-mix(in srgb, var(--MI_THEME-bg) 90%, transparent);
	backdrop-filter: blur(10px);
	color: var(--MI_THEME-fg);
	font-size: 11px;
	line-height: 1.4;
	font-variant-numeric: tabular-nums;
	opacity: 0.85;
}

.item {
	white-space: nowrap;
}

.chapter {
	min-width: 0;
	overflow: hidden;
	text-align: end;
	text-overflow: ellipsis;
	white-space: nowrap;
}
</style>
