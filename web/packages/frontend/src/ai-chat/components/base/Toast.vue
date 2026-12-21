<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Teleport :to="topLayerTarget ?? 'body'" :disabled="topLayerTarget == null">
	<template v-if="message">
		<div v-if="typeof message === 'string'" :key="id" :class="styles.toast" role="status">
			{{ message }}
		</div>
		<div v-else :key="id" :class="[styles.toast, message.type === 'error' && styles.error]" role="status">
			<span v-if="message.type === 'error'" :class="styles.icon"><IconToastError16/></span>
			<span :class="styles.content">
				{{ t(message.key, message.params) }}
				<a
					v-if="message.link"
					:class="styles.link"
					:href="message.link.href"
					target="_blank"
					rel="noreferrer"
				>
					{{ t(message.link.key) }}
				</a>
			</span>
		</div>
	</template>
</Teleport>
</template>

<script lang="ts" setup>
import { useTranslate } from '../../i18n/index.js';
import { IconToastError16 } from './icons.js';
import { useToast } from './toastState.js';
import { useTopLayerTarget } from './portal.js';
import styles from './Toast.module.css';

const t = useTranslate();
const topLayerTarget = useTopLayerTarget();
const id = useToast((state) => state.id);
const message = useToast((state) => state.message);
</script>
