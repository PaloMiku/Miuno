<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/email-settings" :label="i18n.ts.emailServer" :keywords="['email']" icon="ti ti-mail">
			<div class="_gaps_m">
				<SearchMarker>
					<MkSwitch v-model="enableEmail">
						<template #label><SearchLabel>{{ i18n.ts.enableEmail }}</SearchLabel> ({{ i18n.ts.recommended }})</template>
						<template #caption><SearchText>{{ i18n.ts.emailConfigInfo }}</SearchText></template>
					</MkSwitch>
				</SearchMarker>

				<template v-if="enableEmail">
					<SearchMarker>
						<MkInput v-model="email" type="email">
							<template #label><SearchLabel>{{ i18n.ts.emailAddress }}</SearchLabel></template>
						</MkInput>
					</SearchMarker>

					<SearchMarker>
						<MkSelect v-model="emailProvider" :items="emailProviderDef">
							<template #label><SearchLabel>{{ i18n.ts.emailProvider }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.emailProviderDescription }}</SearchText></template>
						</MkSelect>
					</SearchMarker>

					<SearchMarker v-if="emailProvider === 'smtp'">
						<FormSection>
							<template #label><SearchLabel>{{ i18n.ts.smtpConfig }}</SearchLabel></template>

							<div class="_gaps_m">
								<FormSplit :minWidth="280">
									<SearchMarker>
										<MkInput v-model="smtpHost">
											<template #label><SearchLabel>{{ i18n.ts.smtpHost }}</SearchLabel></template>
										</MkInput>
									</SearchMarker>
									<SearchMarker>
										<MkInput v-model="smtpPort" type="number">
											<template #label><SearchLabel>{{ i18n.ts.smtpPort }}</SearchLabel></template>
										</MkInput>
									</SearchMarker>
								</FormSplit>

								<FormSplit :minWidth="280">
									<SearchMarker>
										<MkInput v-model="smtpUser">
											<template #label><SearchLabel>{{ i18n.ts.smtpUser }}</SearchLabel></template>
										</MkInput>
									</SearchMarker>
									<SearchMarker>
										<MkInput v-model="smtpPass" type="password" autocomplete="new-password">
											<template #label><SearchLabel>{{ i18n.ts.smtpPass }}</SearchLabel></template>
										</MkInput>
									</SearchMarker>
								</FormSplit>

								<FormInfo>{{ i18n.ts.emptyToDisableSmtpAuth }}</FormInfo>

								<SearchMarker>
									<MkSwitch v-model="smtpSecure">
										<template #label><SearchLabel>{{ i18n.ts.smtpSecure }}</SearchLabel></template>
										<template #caption><SearchText>{{ i18n.ts.smtpSecureInfo }}</SearchText></template>
									</MkSwitch>
								</SearchMarker>
							</div>
						</FormSection>
					</SearchMarker>

					<SearchMarker v-else-if="emailProvider === 'resend'">
						<FormSection>
							<template #label><SearchLabel>Resend</SearchLabel></template>

							<div class="_gaps_m">
								<MkInput v-model="resendApiKey" type="password" autocomplete="new-password">
									<template #label><SearchLabel>{{ i18n.ts.resendApiKey }}</SearchLabel></template>
								</MkInput>
							</div>
						</FormSection>
					</SearchMarker>

					<SearchMarker v-else-if="emailProvider === 'sendgrid'">
						<FormSection>
							<template #label><SearchLabel>SendGrid</SearchLabel></template>

							<div class="_gaps_m">
								<MkInput v-model="sendgridApiKey" type="password" autocomplete="new-password">
									<template #label><SearchLabel>{{ i18n.ts.sendgridApiKey }}</SearchLabel></template>
								</MkInput>
							</div>
						</FormSection>
					</SearchMarker>

					<SearchMarker v-else-if="emailProvider === 'mailgun'">
						<FormSection>
							<template #label><SearchLabel>Mailgun</SearchLabel></template>

							<div class="_gaps_m">
								<MkInput v-model="mailgunApiKey" type="password" autocomplete="new-password">
									<template #label><SearchLabel>{{ i18n.ts.mailgunApiKey }}</SearchLabel></template>
								</MkInput>
								<MkInput v-model="mailgunDomain">
									<template #label><SearchLabel>{{ i18n.ts.mailgunDomain }}</SearchLabel></template>
								</MkInput>
								<MkSelect v-model="mailgunRegion" :items="mailgunRegionDef">
									<template #label><SearchLabel>{{ i18n.ts.mailgunRegion }}</SearchLabel></template>
								</MkSelect>
							</div>
						</FormSection>
					</SearchMarker>

					<SearchMarker v-else-if="emailProvider === 'ses'">
						<FormSection>
							<template #label><SearchLabel>Amazon SES</SearchLabel></template>

							<div class="_gaps_m">
								<MkInput v-model="sesAccessKeyId" autocomplete="off">
									<template #label><SearchLabel>{{ i18n.ts.sesAccessKeyId }}</SearchLabel></template>
								</MkInput>
								<MkInput v-model="sesSecretAccessKey" type="password" autocomplete="new-password">
									<template #label><SearchLabel>{{ i18n.ts.sesSecretAccessKey }}</SearchLabel></template>
								</MkInput>
								<MkInput v-model="sesRegion" placeholder="us-east-1">
									<template #label><SearchLabel>{{ i18n.ts.sesRegion }}</SearchLabel></template>
								</MkInput>
							</div>
						</FormSection>
					</SearchMarker>
				</template>
			</div>
		</SearchMarker>
	</div>
	<template #footer>
		<div :class="$style.footer">
			<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 16px;">
				<div class="_buttons">
					<MkButton primary rounded @click="save"><i class="ti ti-check"></i> {{ i18n.ts.save }}</MkButton>
					<MkButton rounded @click="testEmail"><i class="ti ti-send"></i> {{ i18n.ts.testEmail }}</MkButton>
				</div>
			</div>
		</div>
	</template>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, computed } from 'vue';
import type * as Misskey from 'misskey-js';
import MkSwitch from '@/components/MkSwitch.vue';
import MkInput from '@/components/MkInput.vue';
import MkSelect from '@/components/MkSelect.vue';
import FormInfo from '@/components/MkInfo.vue';
import FormSplit from '@/components/form/split.vue';
import FormSection from '@/components/form/section.vue';
import * as os from '@/os.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { fetchInstance, instance } from '@/instance.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import MkButton from '@/components/MkButton.vue';

type EmailProvider = 'smtp' | 'resend' | 'sendgrid' | 'mailgun' | 'ses';

type MailMeta = {
	enableEmail: boolean;
	email: string | null;
	smtpSecure: boolean;
	smtpHost: string | null;
	smtpPort: number | null;
	smtpUser: string | null;
	smtpPass: string | null;
	emailProvider: string | null;
	resendApiKey: string | null;
	sendgridApiKey: string | null;
	mailgunApiKey: string | null;
	mailgunDomain: string | null;
	mailgunRegion: string | null;
	sesAccessKeyId: string | null;
	sesSecretAccessKey: string | null;
	sesRegion: string | null;
};

function storedProvider(value: string | null): EmailProvider {
	switch (value) {
		case 'smtp':
		case 'resend':
		case 'sendgrid':
		case 'mailgun':
		case 'ses':
			return value;
		default:
			return 'smtp';
	}
}

const meta = await misskeyApi('admin/meta') as unknown as MailMeta;

const enableEmail = ref(meta.enableEmail);
const email = ref(meta.email);
const emailProvider = ref<EmailProvider>(storedProvider(meta.emailProvider));
const smtpSecure = ref(meta.smtpSecure);
const smtpHost = ref(meta.smtpHost);
const smtpPort = ref(meta.smtpPort);
const smtpUser = ref(meta.smtpUser);
const smtpPass = ref(meta.smtpPass);
const resendApiKey = ref(meta.resendApiKey ?? '');
const sendgridApiKey = ref(meta.sendgridApiKey ?? '');
const mailgunApiKey = ref(meta.mailgunApiKey ?? '');
const mailgunDomain = ref(meta.mailgunDomain ?? '');
const mailgunRegion = ref<'us' | 'eu'>(meta.mailgunRegion === 'eu' ? 'eu' : 'us');
const sesAccessKeyId = ref(meta.sesAccessKeyId ?? '');
const sesSecretAccessKey = ref(meta.sesSecretAccessKey ?? '');
const sesRegion = ref(meta.sesRegion ?? 'us-east-1');

const emailProviderDef: { value: EmailProvider; label: string }[] = [
	{ value: 'smtp', label: 'SMTP' },
	{ value: 'resend', label: 'Resend' },
	{ value: 'sendgrid', label: 'SendGrid' },
	{ value: 'mailgun', label: 'Mailgun' },
	{ value: 'ses', label: 'Amazon SES' },
];

const mailgunRegionDef = [
	{ value: 'us' as const, label: i18n.ts.mailgunRegionUs },
	{ value: 'eu' as const, label: i18n.ts.mailgunRegionEu },
];

async function testEmail() {
	const { canceled, result: destination } = await os.inputText({
		title: 'To',
		type: 'email',
		default: instance.maintainerEmail ?? '',
		placeholder: 'test@example.com',
		minLength: 1,
	});
	if (canceled) return;
	os.apiWithDialog('admin/send-email', {
		to: destination,
		subject: 'Test email',
		text: 'Yo',
	});
}

function save() {
	const data: Record<string, unknown> = {
		enableEmail: enableEmail.value,
		email: email.value,
		emailProvider: emailProvider.value,
	};

	switch (emailProvider.value) {
		case 'smtp':
			data.smtpSecure = smtpSecure.value;
			data.smtpHost = smtpHost.value;
			data.smtpPort = smtpPort.value;
			data.smtpUser = smtpUser.value;
			data.smtpPass = smtpPass.value;
			break;
		case 'resend':
			data.resendApiKey = resendApiKey.value;
			break;
		case 'sendgrid':
			data.sendgridApiKey = sendgridApiKey.value;
			break;
		case 'mailgun':
			data.mailgunApiKey = mailgunApiKey.value;
			data.mailgunDomain = mailgunDomain.value;
			data.mailgunRegion = mailgunRegion.value;
			break;
		case 'ses':
			data.sesAccessKeyId = sesAccessKeyId.value;
			data.sesSecretAccessKey = sesSecretAccessKey.value;
			data.sesRegion = sesRegion.value;
			break;
	}

	os.apiWithDialog('admin/update-meta', data as unknown as Misskey.Endpoints['admin/update-meta']['req']).then(() => {
		fetchInstance(true);
	});
}

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.emailServer,
	icon: 'ti ti-mail',
}));
</script>

<style lang="scss" module>
.footer {
	-webkit-backdrop-filter: var(--MI-blur, blur(15px));
	backdrop-filter: var(--MI-blur, blur(15px));
}
</style>
