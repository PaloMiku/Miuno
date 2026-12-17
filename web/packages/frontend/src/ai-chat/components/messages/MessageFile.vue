<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<FileCard
	v-if="file.text"
	:name="file.name"
	:size="file.size"
	:note="file.pages ? t('ocrPages', { count: file.pages }) : undefined"
	:onOpen="() => openOcrPreview({ name: file.name, text: file.text ?? '', pages: file.pages })"
/>
<template v-else-if="image && url !== null">
	<a v-if="link" :class="[styles.image, styles.imageThumb]" v-bind="link" :title="file.name">
		<span v-if="failedUrl === url" :class="styles.failedIcon" role="img" :aria-label="file.name">
			<IconPhotoErrorFill20/>
		</span>
		<img v-else-if="url" :src="url" :alt="file.name" @error="failedUrl = url ?? null"/>
	</a>
	<div v-else :class="styles.image"></div>
</template>
<FileCard v-else :name="file.name" :size="file.size" :link="link"/>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconPhotoErrorFill20 } from '../base/icons.js';
import FileCard from '../files/FileCard.vue';
import { openOcrPreview } from '../files/ocrPreviewState.js';
import { useFileView } from '../files/useFileView.js';
import styles from './MessageFile.module.css';
import type { FileAttachment } from '../../services/chat/types.js';

const props = defineProps<{ file: FileAttachment }>();
const t = useTranslate();
const { image, url, link } = useFileView(props.file.id, props.file.name);
const failedUrl = ref<string | null>(null);
</script>
