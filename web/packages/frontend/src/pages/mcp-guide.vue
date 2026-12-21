<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 680px; --MI_SPACER-min: 16px;">
		<div class="_gaps_m">
			<FormSection first>
				<template #label>{{ i18n.ts._mcp.endpoint }}</template>
				<template #description>{{ i18n.ts._mcp.intro }}</template>
				<div class="_gaps_m">
					<div class="_panel" :class="$style.address">
						<code class="_selectable">{{ endpoint }}</code>
						<MkButton primary @click="copyToClipboard(endpoint)"><i class="ti ti-copy"></i> {{ i18n.ts._mcp.copyEndpoint }}</MkButton>
					</div>
					<div>{{ i18n.ts._mcp.authorize }}</div>
					<div class="_gaps_s">
						<MkFolder>
							<template #label>{{ i18n.ts._mcp.promptTitle }}</template>
							<div class="_gaps_m">
								<div class="_selectable" :class="$style.prompt">{{ agentPrompt }}</div>
								<MkButton @click="copyToClipboard(agentPrompt)"><i class="ti ti-copy"></i> {{ i18n.ts._mcp.copyPrompt }}</MkButton>
							</div>
						</MkFolder>
						<MkFolder>
							<template #label>{{ i18n.ts._mcp.manualTitle }}</template>
							<MkCode :code="configJson" lang="json" forceShow/>
						</MkFolder>
					</div>
				</div>
			</FormSection>

			<FormSection>
				<template #label>{{ i18n.ts._mcp.scopesTitle }}</template>
				<div class="_gaps_m">
					<dl :class="$style.scopes">
						<dt><code>read</code></dt>
						<dd>{{ i18n.ts._mcp.readBody }}</dd>
						<dt><code>write</code></dt>
						<dd>{{ i18n.ts._mcp.writeBody }}</dd>
					</dl>
					<MkInfo>{{ i18n.ts._mcp.warning }}</MkInfo>
					<FormLink to="/settings/apps">{{ i18n.ts._mcp.manageTokens }}</FormLink>
				</div>
			</FormSection>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { url } from '@@/js/config.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { copyToClipboard } from '@/utility/copy-to-clipboard.js';
import MkButton from '@/components/MkButton.vue';
import MkCode from '@/components/MkCode.vue';
import MkFolder from '@/components/MkFolder.vue';
import MkInfo from '@/components/MkInfo.vue';
import FormLink from '@/components/form/link.vue';
import FormSection from '@/components/form/section.vue';

const endpoint = new URL('/mcp', url).toString();
const agentPrompt = computed(() => i18n.tsx._mcp.agentPrompt({ endpoint }));
const configJson = JSON.stringify({ mcpServers: { miuno: { url: endpoint } } }, null, 2);

const headerActions = computed(() => []);
const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts._mcp.title,
	icon: 'ti ti-plug-connected',
}));
</script>

<style module lang="scss">
.address {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 12px;
	padding: 14px 16px;

	> code {
		flex: 1 1 16em;
		min-width: 0;
		overflow-wrap: anywhere;
		user-select: all;
	}
}

.prompt {
	line-height: 1.7;
	overflow-wrap: anywhere;
}

.scopes {
	display: grid;
	grid-template-columns: auto 1fr;
	gap: 12px 20px;
	margin: 0;
	line-height: 1.6;

	> dd {
		margin: 0;
	}
}
</style>
