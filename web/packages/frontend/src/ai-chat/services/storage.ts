/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export const AI_CHAT_STORAGE_PREFIX = 'miuno:ai-chat:';

/** 当前登录的 Miuno 账号；由助手页或个人设置页在加载对话模块前设置，按账号隔离本地存储。 */
export let storageName = '';

export const setStorageUserId = (userId: string) => {
	if (!userId) throw new Error('Missing Miuno account');
	storageName = `${AI_CHAT_STORAGE_PREFIX}${userId}`;
};

export const getStorageName = (): string => {
	if (!storageName) throw new Error('Miuno AI chat storage is not initialized');
	return storageName;
};
