/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createStore } from '../../services/store.js';

/** 文档识别结果预览；草稿卡片与已发送消息共用同一个弹窗 */
export type OcrPreview = {
	name: string
	text: string
	pages?: number
};

type OcrPreviewState = { preview: OcrPreview | null };

export const useOcrPreview = createStore<OcrPreviewState>(() => ({ preview: null }));

export const openOcrPreview = (preview: OcrPreview) => useOcrPreview.setState({ preview });

export const closeOcrPreview = () => useOcrPreview.setState({ preview: null });
