<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<template v-if="open">
	<div :class="styles.drawerMask" @click="closeMobileSider"></div>
	<div :class="styles.drawer">
		<Sider mobile/>
	</div>
</template>
</template>

<script lang="ts" setup>
import Sider from './Sider.vue';
import { closeMobileSider, useMobileSider } from './mobileSiderState.js';
import styles from './Sider.module.css';

const open = useMobileSider((state) => state.open);
</script>
