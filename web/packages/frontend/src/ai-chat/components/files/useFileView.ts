/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, onScopeDispose, ref, toValue, watch } from 'vue';
import { getFileViewType, isImage } from '../../services/attachments.js';
import { loadFile } from '../../services/chat/db.js';
import type { MaybeRefOrGetter } from 'vue';

const createViewUrl = (original: Blob, type: string) => {
	const blob = original.slice(0, original.size, type || 'application/octet-stream');
	if (type !== 'image/svg+xml') {
		return URL.createObjectURL(blob);
	}
	// SVG 缩略图用 data: 地址，单独打开图片时也与应用隔离。
	return new Promise<string>((resolve, reject) => {
		const reader = new FileReader();
		reader.onload = () => resolve(reader.result as string);
		reader.onerror = () => reject(reader.error);
		reader.readAsDataURL(blob);
	});
};

/** 草稿传 File，已发送的附件传 IndexedDB 原件 ID。 */
export const useFileView = (
	source: MaybeRefOrGetter<File | string>,
	name: MaybeRefOrGetter<string>,
) => {
	const type = computed(() => getFileViewType(toValue(name)));
	const state = ref<{ source: File | string; type: string; url: string | null }>();
	let currentUrl: string | null = null;

	const cleanup = () => {
		if (currentUrl?.startsWith('blob:')) {
			URL.revokeObjectURL(currentUrl);
		}
		currentUrl = null;
	};

	watch(
		[() => toValue(source), type],
		([currentSource, currentType], _previous, onCleanup) => {
			let active = true;
			const original =
				typeof currentSource === 'string' ? loadFile(currentSource) : Promise.resolve(currentSource);
			const pending = original
				.then((blob) => (active && blob ? createViewUrl(blob, currentType) : null))
				.catch(() => null);
			void pending.then((url) => {
				if (active) {
					cleanup();
					currentUrl = url;
					state.value = { source: currentSource, type: currentType, url };
				}
			});
			onCleanup(() => {
				active = false;
				void pending.then((url) => {
					if (url?.startsWith('blob:')) {
						URL.revokeObjectURL(url);
					}
				});
			});
		},
		{ immediate: true },
	);

	onScopeDispose(cleanup);

	const url = computed(() => {
		const current = state.value;
		return current?.source === toValue(source) && current.type === type.value ? current.url : undefined;
	});
	const image = computed(() => isImage(type.value));
	const openInTab = computed(
		() => type.value === 'application/pdf' || (image.value && type.value !== 'image/svg+xml'),
	);
	const link = computed(() => {
		if (!url.value) {
			return undefined;
		}
		return openInTab.value
			? { href: url.value, target: '_blank', rel: 'noreferrer' }
			: { href: url.value, download: toValue(name) };
	});
	return { url, image, link };
};
