<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.grid">
	<slot></slot>
</div>
</template>

<style lang="scss" module>
.grid {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 20px 12px;

	> * {
		min-width: 0;
	}
}

@container (max-width: 279px) {
	.grid {
		grid-template-columns: repeat(2, minmax(0, 1fr));
	}
}

@container (min-width: 460px) {
	.grid {
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 24px 16px;
	}
}

@container (min-width: 650px) {
	.grid {
		grid-template-columns: repeat(5, minmax(0, 1fr));
	}
}
</style>
