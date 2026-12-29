<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<SearchMarker path="/settings/security" :label="i18n.ts.security" :keywords="['security']" icon="ti ti-lock" :inlining="['2fa']">
	<div class="_gaps_m">
		<MkFeatureBanner icon="/fluent-emoji/1f510.png" color="#ffbf00">
			<SearchText>{{ i18n.ts._settings.securityBanner }}</SearchText>
		</MkFeatureBanner>

		<SearchMarker :keywords="['password']">
			<FormSection first>
				<template #label><SearchLabel>{{ i18n.ts.password }}</SearchLabel></template>

				<SearchMarker>
					<MkButton primary :wait="changingPassword" @click="change()">
						<SearchLabel>{{ i18n.ts.changePassword }}</SearchLabel>
					</MkButton>
				</SearchMarker>
			</FormSection>
		</SearchMarker>

		<X2fa/>

		<SearchMarker :keywords="['oauth', 'oidc', 'external', 'sso', 'login']">
			<FormSection>
				<template #label><i class="ti ti-key"></i> <SearchLabel>{{ i18n.ts._oauth.connectTitle }}</SearchLabel></template>
				<template #description>{{ i18n.ts._oauth.connectDescription }}</template>

				<div v-if="providers.length === 0" class="oauthEmpty">{{ i18n.ts._oauth.noProviders }}</div>
				<div v-else class="_gaps_s">
					<div v-for="provider in providers" :key="provider.id" class="oauthRow">
						<div class="oauthInfo">
							<i :class="iconOf(provider.type)"></i>
							<div>
								<div>{{ provider.name }}</div>
								<div v-if="bindingOf(provider.id)" class="oauthSub">
									{{ i18n.tsx._oauth.connectedAs({ username: bindingOf(provider.id)!.username }) }}
								</div>
							</div>
						</div>
						<MkButton v-if="bindingOf(provider.id)" danger @click="unbind(bindingOf(provider.id)!)">
							{{ i18n.ts._oauth.disconnect }}
						</MkButton>
						<MkButton v-else primary @click="bind(provider)">
							{{ i18n.ts._oauth.connect }}
						</MkButton>
					</div>
				</div>
			</FormSection>
		</SearchMarker>

		<SearchMarker :keywords="['signin', 'login', 'history', 'log']">
			<FormSection>
				<template #label><SearchLabel>{{ i18n.ts.signinHistory }}</SearchLabel></template>
				<MkPagination :paginator="paginator" withControl :forceDisableInfiniteScroll="true">
					<template #default="{items}">
						<div>
							<div v-for="item in items" :key="item.id" v-panel class="timnmucd">
								<header>
									<i v-if="item.success" class="ti ti-check icon succ"></i>
									<i v-else class="ti ti-circle-x icon fail"></i>
									<code class="ip _monospace">{{ item.ip }}</code>
									<MkTime :time="item.createdAt" class="time"/>
								</header>
							</div>
						</div>
					</template>
				</MkPagination>
			</FormSection>
		</SearchMarker>

		<SearchMarker :keywords="['regenerate', 'refresh', 'reset', 'token']">
			<FormSection>
				<FormSlot>
					<MkButton danger @click="regenerateToken"><i class="ti ti-refresh"></i> <SearchLabel>{{ i18n.ts.regenerateLoginToken }}</SearchLabel></MkButton>
					<template #caption>{{ i18n.ts.regenerateLoginTokenDescription }}</template>
				</FormSlot>
			</FormSection>
		</SearchMarker>
	</div>
</SearchMarker>
</template>

<script lang="ts" setup>
import { computed, markRaw, onMounted, ref } from 'vue';
import X2fa from './2fa.vue';
import FormSection from '@/components/form/section.vue';
import FormSlot from '@/components/form/slot.vue';
import MkButton from '@/components/MkButton.vue';
import MkPagination from '@/components/MkPagination.vue';
import * as os from '@/os.js';
import { misskeyApi, miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import MkFeatureBanner from '@/components/MkFeatureBanner.vue';
import { Paginator } from '@/utility/paginator.js';

type OAuthProvider = {
	id: string;
	name: string;
	type: string;
};

type OAuthBinding = {
	id: string;
	provider: string;
	username: string;
	createdAt: string;
};

const providers = ref<OAuthProvider[]>([]);
const bindings = ref<OAuthBinding[]>([]);

function bindingOf(provider: string): OAuthBinding | undefined {
	return bindings.value.find((binding) => binding.provider === provider);
}

function iconOf(type: string): string {
	switch (type) {
		case 'github': return 'ti ti-brand-github';
		case 'google': return 'ti ti-brand-google';
		default: return 'ti ti-key';
	}
}

async function bind(provider: OAuthProvider): Promise<void> {
	try {
		const { url } = await miunoApi('miuno/oauth/url', { provider: provider.id, binding: true });
		window.location.href = url;
	} catch (err) {
		os.alert({
			type: 'error',
			title: i18n.ts._oauth.failed,
			text: err instanceof Error ? err.message : i18n.ts._oauth.failedDescription,
		});
	}
}

async function unbind(binding: OAuthBinding): Promise<void> {
	const { canceled } = await os.confirm({
		type: 'warning',
		title: i18n.ts._oauth.disconnect,
		text: i18n.tsx._oauth.disconnectConfirm({ x: binding.username }),
	});
	if (canceled) return;

	await os.promiseDialog(miunoApi('miuno/oauth/unbind', { provider: binding.provider }).then(() => {
		bindings.value = bindings.value.filter((item) => item.provider !== binding.provider);
	}));
}

onMounted(() => {
	miunoApi('miuno/oauth/providers', {}, null).then((res) => {
		providers.value = res;
	}).catch(() => {});
	miunoApi('miuno/oauth/bindings', {}).then((res) => {
		bindings.value = res;
	}).catch(() => {});
});

const paginator = markRaw(new Paginator('i/signin-history', {
	limit: 5,
}));

const changingPassword = ref(false);

async function change() {
	const { canceled: canceled2, result: newPassword } = await os.inputText({
		title: i18n.ts.newPassword,
		type: 'password',
		autocomplete: 'new-password',
		minLength: 1,
	});
	if (canceled2 || newPassword == null) return;

	const { canceled: canceled3, result: newPassword2 } = await os.inputText({
		title: i18n.ts.newPasswordRetype,
		type: 'password',
		autocomplete: 'new-password',
		minLength: 1,
	});
	if (canceled3 || newPassword2 == null) return;

	if (newPassword !== newPassword2) {
		os.alert({
			type: 'error',
			text: i18n.ts.retypedNotMatch,
		});
		return;
	}

	const auth = await os.authenticateDialog();
	if (auth.canceled) return;

	changingPassword.value = true;
	try {
		await misskeyApi('i/change-password', {
			currentPassword: auth.result.password,
			token: auth.result.token,
			newPassword,
		});
		os.alert({ type: 'success', title: i18n.ts.changePassword, text: i18n.ts.saved });
	} catch (err) {
		const code = err != null && typeof err === 'object' && 'code' in err ? err.code : null;
		os.alert({
			type: 'error',
			title: i18n.ts.changePassword,
			text: code === 'INCORRECT_PASSWORD' ? i18n.ts.incorrectPassword :
			code === 'AUTHENTICATION_FAILED' ? i18n.ts.incorrectTotp :
			code === 'RATE_LIMIT_EXCEEDED' ? i18n.ts.cannotPerformTemporaryDescription :
			i18n.ts.somethingHappened,
		});
	} finally {
		changingPassword.value = false;
	}
}

async function regenerateToken() {
	const auth = await os.authenticateDialog();
	if (auth.canceled) return;

	misskeyApi('i/regenerate-token', {
		password: auth.result.password,
		token: auth.result.token,
	});
}

const headerActions = computed(() => []);

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.security,
	icon: 'ti ti-lock',
}));
</script>

<style lang="scss" scoped>
.oauthEmpty {
	opacity: 0.7;
	font-size: 0.9em;
}

.oauthRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
}

.oauthInfo {
	display: flex;
	align-items: center;
	gap: 10px;
	min-width: 0;

	> i {
		font-size: 1.3em;
		opacity: 0.8;
	}
}

.oauthSub {
	font-size: 0.85em;
	opacity: 0.65;
	word-break: break-all;
}

.timnmucd {
	padding: 12px;

	&:first-child {
		border-top-left-radius: 6px;
		border-top-right-radius: 6px;
	}

	&:last-child {
		border-bottom-left-radius: 6px;
		border-bottom-right-radius: 6px;
	}

	&:not(:last-child) {
		border-bottom: solid 0.5px var(--MI_THEME-divider);
	}

	> header {
		display: flex;
		align-items: center;

		> .icon {
			width: 1em;
			margin-right: 0.75em;

			&.succ {
				color: var(--MI_THEME-success);
			}

			&.fail {
				color: var(--MI_THEME-error);
			}
		}

		> .ip {
			flex: 1;
			min-width: 0;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
			margin-right: 12px;
		}

		> .time {
			margin-left: auto;
			opacity: 0.7;
		}
	}
}
</style>
