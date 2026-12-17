/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { onBeforeUnmount, onMounted, ref } from 'vue';

const hasFiles = (event: DragEvent) => event.dataTransfer?.types.includes('Files') ?? false;

/**
 * 拖拽上传：页面任意位置拖入文件即显示全屏遮罩，松手后交给 onDrop。
 */
export const useFileDrop = (onDrop: (files: File[]) => void) => {
	const dragging = ref(false);
	let depth = 0;
	const dropHandler = onDrop;

	// 保持最新的回调
	const enter = (event: DragEvent) => {
		if (hasFiles(event)) {
			depth++;
			dragging.value = true;
		}
	};
	const leave = (event: DragEvent) => {
		if (hasFiles(event) && --depth <= 0) {
			depth = 0;
			dragging.value = false;
		}
	};
	const over = (event: DragEvent) => {
		if (hasFiles(event)) {
			event.preventDefault();
		}
	};
	const drop = (event: DragEvent) => {
		if (!hasFiles(event)) {
			return;
		}
		event.preventDefault();
		depth = 0;
		dragging.value = false;
		dropHandler(Array.from(event.dataTransfer?.files ?? []));
	};

	onMounted(() => {
		window.document.addEventListener('dragenter', enter);
		window.document.addEventListener('dragleave', leave);
		window.document.addEventListener('dragover', over);
		window.document.addEventListener('drop', drop);
	});
	onBeforeUnmount(() => {
		window.document.removeEventListener('dragenter', enter);
		window.document.removeEventListener('dragleave', leave);
		window.document.removeEventListener('dragover', over);
		window.document.removeEventListener('drop', drop);
	});

	return { dragging };
};
