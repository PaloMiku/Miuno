<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/object-storage" :label="i18n.ts.objectStorage" :keywords="['objectStorage']" icon="ti ti-cloud">
			<div class="_gaps_m">
				<SearchMarker>
					<MkSelect v-model="selectedStorageBackend" :items="storageBackendOptions">
						<template #label><SearchLabel>{{ i18n.ts.driveStorageBackend }}</SearchLabel></template>
						<template #caption><SearchText>{{ i18n.ts.driveStorageBackendDesc }}</SearchText></template>
					</MkSelect>
				</SearchMarker>

				<template v-if="usesLocal">
				<SearchMarker>
					<MkInput v-model="driveFolder" placeholder="./files/">
						<template #label><SearchLabel>{{ i18n.ts.driveStorageFolder }}</SearchLabel></template>
						<template #caption><SearchText>{{ i18n.ts.driveStorageFolderDesc }}</SearchText></template>
					</MkInput>
				</SearchMarker>

				<SearchMarker>
					<MkInput v-model="driveBaseUrl" placeholder="https://files.example.com" type="url">
						<template #label><SearchLabel>{{ i18n.ts.driveStorageBaseUrl }}</SearchLabel></template>
						<template #caption><SearchText>{{ i18n.ts.driveStorageBaseUrlDesc }}</SearchText></template>
					</MkInput>
				</SearchMarker>

				<SearchMarker>
					<MkSwitch v-model="driveAllowNonDurableWrites">
						<SearchLabel>{{ i18n.ts.driveAllowNonDurableWrites }}</SearchLabel>
						<template #caption><SearchText>{{ i18n.ts.driveAllowNonDurableWritesDesc }}</SearchText></template>
					</MkSwitch>
				</SearchMarker>

				<SearchMarker>
					<MkTextarea v-model="drivePreviousFolders" placeholder="./old-files/">
						<template #label><SearchLabel>{{ i18n.ts.drivePreviousLocalFolders }}</SearchLabel></template>
						<template #caption><SearchText>{{ i18n.ts.drivePreviousLocalFoldersDesc }}</SearchText></template>
					</MkTextarea>
				</SearchMarker>

				<SearchMarker>
					<MkTextarea v-model="drivePreviousS3" :code="true">
						<template #label><SearchLabel>{{ i18n.ts.drivePreviousRemoteLocations }}</SearchLabel></template>
						<template #caption><SearchText>{{ i18n.ts.drivePreviousRemoteLocationsDesc }}</SearchText></template>
					</MkTextarea>
				</SearchMarker>

				</template>

				<template v-if="selectedStorageBackend === 'legacy'">
					<SearchMarker>
						<MkSwitch v-model="useObjectStorage"><SearchLabel>{{ i18n.ts.useObjectStorage }}</SearchLabel></MkSwitch>
					</SearchMarker>
				</template>

				<template v-if="usesS3">
					<SearchMarker>
						<MkInput v-model="objectStorageBaseUrl" :placeholder="'https://example.com'" type="url">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageBaseUrl }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.objectStorageBaseUrlDesc }}</SearchText></template>
						</MkInput>
					</SearchMarker>

					<SearchMarker>
						<MkInput v-model="objectStorageBucket">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageBucket }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.objectStorageBucketDesc }}</SearchText></template>
						</MkInput>
					</SearchMarker>

					<SearchMarker>
						<MkInput v-model="objectStoragePrefix">
							<template #label><SearchLabel>{{ i18n.ts.objectStoragePrefix }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.objectStoragePrefixDesc }}</SearchText></template>
						</MkInput>
					</SearchMarker>

					<SearchMarker>
						<MkInput v-model="objectStorageEndpoint" :placeholder="'example.com'">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageEndpoint }}</SearchLabel></template>
							<template #prefix>https://</template>
							<template #caption><SearchText>{{ i18n.ts.objectStorageEndpointDesc }}</SearchText></template>
						</MkInput>
					</SearchMarker>

					<SearchMarker>
						<MkInput v-model="objectStorageRegion">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageRegion }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.objectStorageRegionDesc }}</SearchText></template>
						</MkInput>
					</SearchMarker>

					<FormSplit :minWidth="280">
						<SearchMarker>
							<MkInput v-model="objectStorageAccessKey">
								<template #prefix><i class="ti ti-key"></i></template>
								<template #label><SearchLabel>{{ i18n.ts.driveStorageAccessKey }}</SearchLabel></template>
							</MkInput>
						</SearchMarker>

						<SearchMarker>
							<MkInput v-model="objectStorageSecretKey" type="password" autocomplete="new-password">
								<template #prefix><i class="ti ti-key"></i></template>
								<template #label><SearchLabel>{{ i18n.ts.driveStorageSecretKey }}</SearchLabel></template>
							</MkInput>
						</SearchMarker>
					</FormSplit>

					<SearchMarker>
						<MkSwitch v-model="objectStorageUseSSL">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageUseSSL }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.objectStorageUseSSLDesc }}</SearchText></template>
						</MkSwitch>
					</SearchMarker>

					<SearchMarker>
						<MkSwitch v-model="objectStorageUseProxy">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageUseProxy }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.objectStorageUseProxyDesc }}</SearchText></template>
						</MkSwitch>
					</SearchMarker>

					<SearchMarker>
						<MkSwitch v-model="objectStorageSetPublicRead">
							<template #label><SearchLabel>{{ i18n.ts.objectStorageSetPublicRead }}</SearchLabel></template>
						</MkSwitch>
					</SearchMarker>

					<SearchMarker>
						<MkSwitch v-model="objectStorageS3ForcePathStyle">
							<template #label><SearchLabel>{{ i18n.ts.driveStorageS3ForcePathStyle }}</SearchLabel></template>
							<template #caption><SearchText>{{ i18n.ts.s3ForcePathStyleDesc }}</SearchText></template>
						</MkSwitch>
					</SearchMarker>
				</template>

				<template v-if="selectedStorageBackend === 'webdav'">
					<SearchMarker><MkInput v-model="webdavUrl" type="url" placeholder="https://dav.example.com/files/"><template #label><SearchLabel>{{ i18n.ts.driveStorageWebdavUrl }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="webdavRoot"><template #label><SearchLabel>{{ i18n.ts.driveStorageRemoteRoot }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="webdavPrefix"><template #label><SearchLabel>{{ i18n.ts.driveStorageKeyPrefix }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="webdavUsername"><template #label><SearchLabel>{{ i18n.ts.username }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="webdavPassword" type="password" autocomplete="new-password"><template #label><SearchLabel>{{ i18n.ts.password }}</SearchLabel></template><template #caption><SearchText>{{ i18n.ts.driveStorageKeepPassword }}</SearchText></template></MkInput></SearchMarker>
				</template>

				<template v-if="selectedStorageBackend === 'sftp'">
					<SearchMarker><MkInput v-model="sftpAddress"><template #label><SearchLabel>{{ i18n.ts.driveStorageServerAddress }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="sftpPort" type="number"><template #label><SearchLabel>{{ i18n.ts.driveStoragePort }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="sftpUsername"><template #label><SearchLabel>{{ i18n.ts.username }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="sftpRoot"><template #label><SearchLabel>{{ i18n.ts.driveStorageRemoteRoot }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="sftpPrefix"><template #label><SearchLabel>{{ i18n.ts.driveStorageKeyPrefix }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkTextarea v-model="sftpHostKey"><template #label><SearchLabel>{{ i18n.ts.driveStorageSshHostKey }}</SearchLabel></template><template #caption><SearchText>{{ i18n.ts.driveStorageSshHostKeyDesc }}</SearchText></template></MkTextarea></SearchMarker>
					<SearchMarker><MkInput v-model="sftpPassword" type="password" autocomplete="new-password"><template #label><SearchLabel>{{ i18n.ts.password }}</SearchLabel></template><template #caption><SearchText>{{ i18n.ts.driveStorageKeepPassword }}</SearchText></template></MkInput></SearchMarker>
					<SearchMarker><MkTextarea v-model="sftpPrivateKey"><template #label><SearchLabel>{{ i18n.ts.driveStoragePrivateKey }}</SearchLabel></template><template #caption><SearchText>{{ i18n.ts.driveStorageKeepKey }}</SearchText></template></MkTextarea></SearchMarker>
				</template>

				<template v-if="selectedStorageBackend === 'ftps'">
					<SearchMarker><MkInput v-model="ftpsAddress"><template #label><SearchLabel>{{ i18n.ts.driveStorageServerAddress }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="ftpsPort" type="number"><template #label><SearchLabel>{{ i18n.ts.driveStorageExplicitTlsPort }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="ftpsUsername"><template #label><SearchLabel>{{ i18n.ts.username }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="ftpsRoot"><template #label><SearchLabel>{{ i18n.ts.driveStorageRemoteRoot }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="ftpsPrefix"><template #label><SearchLabel>{{ i18n.ts.driveStorageKeyPrefix }}</SearchLabel></template></MkInput></SearchMarker>
					<SearchMarker><MkInput v-model="ftpsPassword" type="password" autocomplete="new-password"><template #label><SearchLabel>{{ i18n.ts.password }}</SearchLabel></template><template #caption><SearchText>{{ i18n.ts.driveStorageFtpsPasswordDesc }}</SearchText></template></MkInput></SearchMarker>
				</template>
			</div>
		</SearchMarker>
	</div>
	<template #footer>
		<div :class="$style.footer">
			<div class="_spacer" style="--MI_SPACER-w: 700px; --MI_SPACER-min: 16px; --MI_SPACER-max: 16px;">
				<MkButton primary rounded @click="save"><i class="ti ti-check"></i> {{ i18n.ts.save }}</MkButton>
			</div>
		</div>
	</template>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, computed } from 'vue';
import MkSwitch from '@/components/MkSwitch.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkInput from '@/components/MkInput.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import FormSplit from '@/components/form/split.vue';
import * as os from '@/os.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { fetchInstance } from '@/instance.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import MkButton from '@/components/MkButton.vue';

const meta = await misskeyApi('admin/meta');
const selectedStorageBackend = ref(meta.driveStorageBackend || 'legacy');
const storageBackendOptions = [
	{ label: i18n.ts.driveStorageCompatibility, value: 'legacy' },
	{ label: i18n.ts.driveStorageLocalBackend, value: 'local' },
	{ label: 'S3', value: 's3' },
	{ label: i18n.ts.driveStorageWebdav, value: 'webdav' },
	{ label: 'SFTP', value: 'sftp' },
	{ label: i18n.ts.driveStorageFtps, value: 'ftps' },
];
const existingStorageConfig = (meta.driveStorageConfig ?? {}) as Record<string, unknown>;
const configText = (key: string, fallback = ''): string => {
	const value = existingStorageConfig[key];
	return typeof value === 'string' ? value : typeof value === 'number' ? String(value) : fallback;
};
const configNumber = (key: string, fallback: number): number => {
	const value = existingStorageConfig[key];
	return typeof value === 'number' ? value : typeof value === 'string' && value !== '' ? Number(value) : fallback;
};

const webdavUrl = ref(configText('url'));
const webdavRoot = ref(configText('root'));
const webdavPrefix = ref(configText('prefix'));
const webdavUsername = ref(configText('username'));
const webdavPassword = ref('');
const sftpAddress = ref(configText('address'));
const sftpPort = ref(configNumber('port', 22));
const sftpUsername = ref(configText('username'));
const sftpRoot = ref(configText('root', '.'));
const sftpPrefix = ref(configText('prefix'));
const sftpHostKey = ref(configText('hostKey'));
const sftpPassword = ref('');
const sftpPrivateKey = ref('');
const ftpsAddress = ref(configText('address'));
const ftpsPort = ref(configNumber('port', 21));
const ftpsUsername = ref(configText('username'));
const ftpsRoot = ref(configText('root', '.'));
const ftpsPrefix = ref(configText('prefix'));
const ftpsPassword = ref('');

const driveFolder = ref(meta.driveFolder);
const driveBaseUrl = ref(meta.driveBaseUrl ?? '');
const driveAllowNonDurableWrites = ref(meta.driveAllowNonDurableWrites);
const drivePreviousFolders = ref((meta.drivePreviousFolders ?? []).join('\n'));
const drivePreviousS3 = ref(JSON.stringify(meta.drivePreviousS3 ?? [], null, 2));

const useObjectStorage = ref(meta.useObjectStorage);
const usesLocal = computed(() => selectedStorageBackend.value === 'local' || (selectedStorageBackend.value === 'legacy' && !useObjectStorage.value));
const usesS3 = computed(() => selectedStorageBackend.value === 's3' || (selectedStorageBackend.value === 'legacy' && useObjectStorage.value));
const objectStorageBaseUrl = ref(meta.objectStorageBaseUrl);
const objectStorageBucket = ref(meta.objectStorageBucket);
const objectStoragePrefix = ref(meta.objectStoragePrefix);
const objectStorageEndpoint = ref(meta.objectStorageEndpoint);
const objectStorageRegion = ref(meta.objectStorageRegion);
const objectStoragePort = ref(meta.objectStoragePort);
const objectStorageAccessKey = ref(meta.objectStorageAccessKey);
const objectStorageSecretKey = ref(meta.objectStorageSecretKey);
const objectStorageUseSSL = ref(meta.objectStorageUseSSL);
const objectStorageUseProxy = ref(meta.objectStorageUseProxy);
const objectStorageSetPublicRead = ref(meta.objectStorageSetPublicRead);
const objectStorageS3ForcePathStyle = ref(meta.objectStorageS3ForcePathStyle);

function save() {
	let previousS3: unknown;
	try {
		previousS3 = JSON.parse(drivePreviousS3.value);
	} catch {
		os.alert({ type: 'error', text: i18n.ts.drivePreviousLocationsInvalidJson });
		return;
	}
	if (!Array.isArray(previousS3)) {
		os.alert({ type: 'error', text: i18n.ts.drivePreviousLocationsArrayError });
		return;
	}
	const driveStorageConfig = selectedStorageBackend.value === 'webdav' ? {
		url: webdavUrl.value,
		root: webdavRoot.value,
		prefix: webdavPrefix.value,
		username: webdavUsername.value,
		password: webdavPassword.value,
	} : selectedStorageBackend.value === 'sftp' ? {
		address: sftpAddress.value,
		port: sftpPort.value,
		username: sftpUsername.value,
		root: sftpRoot.value,
		prefix: sftpPrefix.value,
		hostKey: sftpHostKey.value,
		password: sftpPassword.value,
		privateKey: sftpPrivateKey.value,
	} : selectedStorageBackend.value === 'ftps' ? {
		address: ftpsAddress.value,
		port: ftpsPort.value,
		username: ftpsUsername.value,
		root: ftpsRoot.value,
		prefix: ftpsPrefix.value,
		password: ftpsPassword.value,
	} : undefined;

	os.apiWithDialog('admin/update-meta', {
		driveFolder: driveFolder.value,
		driveBaseUrl: driveBaseUrl.value,
		driveAllowNonDurableWrites: driveAllowNonDurableWrites.value,
		drivePreviousFolders: drivePreviousFolders.value.split('\n').map(x => x.trim()).filter(Boolean),
		drivePreviousS3: previousS3,
		driveStorageBackend: selectedStorageBackend.value === 'legacy' ? '' : selectedStorageBackend.value,
		...(driveStorageConfig === undefined ? {} : { driveStorageConfig }),
		useObjectStorage: useObjectStorage.value,
		objectStorageBaseUrl: objectStorageBaseUrl.value,
		objectStorageBucket: objectStorageBucket.value,
		objectStoragePrefix: objectStoragePrefix.value,
		objectStorageEndpoint: objectStorageEndpoint.value,
		objectStorageRegion: objectStorageRegion.value,
		objectStoragePort: objectStoragePort.value,
		objectStorageAccessKey: objectStorageAccessKey.value,
		objectStorageSecretKey: objectStorageSecretKey.value,
		objectStorageUseSSL: objectStorageUseSSL.value,
		objectStorageUseProxy: objectStorageUseProxy.value,
		objectStorageSetPublicRead: objectStorageSetPublicRead.value,
		objectStorageS3ForcePathStyle: objectStorageS3ForcePathStyle.value,
	}).then(() => {
		fetchInstance(true);
	});
}

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.objectStorage,
	icon: 'ti ti-cloud',
}));
</script>

<style lang="scss" module>
.footer {
	-webkit-backdrop-filter: var(--MI-blur, blur(15px));
	backdrop-filter: var(--MI-blur, blur(15px));
}
</style>
