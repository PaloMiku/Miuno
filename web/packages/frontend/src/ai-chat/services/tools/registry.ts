/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ASK_USER_TOOLS, executeAskUserTool } from './askUser.js';
import { DATETIME_TOOLS, executeDatetimeTool } from './datetime.js';
import { executePluginTool, MIUNO_PLUGIN_TOOLS } from './plugins.js';
import {
	executeMiunoTool,
	MIUNO_EMOJI_TOOLS,
	MIUNO_NOTIFICATION_TOOLS,
	MIUNO_READ_TOOLS,
	MIUNO_SETTING_TOOLS,
} from './miuno.js';
import type { ClientToolDefinition } from '../api/types.js';
import type { ToolResultImage } from './image.js';
import { translate } from '../../i18n/index.js';

export type ClientToolResult = {
	content: string
	/** 随文本结果一起回传给模型的图片块 */
	images?: ToolResultImage[]
	isError?: boolean
};

export type ClientToolContext = {
	sessionId: string
	messageId: string
	toolUseId: string
	signal: AbortSignal
};

export type ClientToolGroup = {
	id: string
	enabled: boolean
	tools: ClientToolDefinition[]
	execute: (name: string, input: unknown, context: ClientToolContext) => Promise<ClientToolResult>
};

export const createClientToolGroups = (capabilities: {
	miunoRead: boolean
	miunoNotifications: boolean
	miunoSettings: boolean
	miunoEmojis: boolean
	miunoPlugins: boolean
}): ClientToolGroup[] => [
	{
		id: 'ask-user',
		enabled: true,
		tools: ASK_USER_TOOLS,
		execute: (name, input, context) => executeAskUserTool(name, input, context),
	},
	{
		id: 'datetime',
		enabled: true,
		tools: DATETIME_TOOLS,
		execute: (name, input) => executeDatetimeTool(name, input),
	},
	{
		id: 'miuno-read',
		enabled: capabilities.miunoRead,
		tools: MIUNO_READ_TOOLS,
		execute: (name, input, context) => executeMiunoTool(name, input, context.signal),
	},
	{
		id: 'miuno-notifications',
		enabled: capabilities.miunoNotifications,
		tools: MIUNO_NOTIFICATION_TOOLS,
		execute: (name, input, context) => executeMiunoTool(name, input, context.signal),
	},
	{
		id: 'miuno-settings',
		enabled: capabilities.miunoSettings,
		tools: MIUNO_SETTING_TOOLS,
		execute: (name, input, context) => executeMiunoTool(name, input, context.signal),
	},
	{
		id: 'miuno-emojis',
		enabled: capabilities.miunoEmojis,
		tools: MIUNO_EMOJI_TOOLS,
		execute: (name, input, context) => executeMiunoTool(name, input, context.signal),
	},
	{
		id: 'miuno-plugins',
		enabled: capabilities.miunoPlugins,
		tools: MIUNO_PLUGIN_TOOLS,
		execute: (name, input, context) => executePluginTool(name, input, context),
	},
];

export type SelectedClientTools = {
	groups: ClientToolGroup[]
	tools: ClientToolDefinition[]
};

export const selectClientTools = (groups: ClientToolGroup[]): SelectedClientTools => {
	const selected = groups.filter((group) => group.enabled);
	return {
		groups: selected,
		tools: selected.flatMap((group) => group.tools),
	};
};

export const executeClientTool = async (
	selected: SelectedClientTools,
	name: string,
	input: unknown,
	context: ClientToolContext,
): Promise<ClientToolResult> => {
	context.signal.throwIfAborted();
	for (const group of selected.groups) {
		if (group.tools.some((tool) => tool.name === name)) {
			return group.execute(name, input, context);
		}
	}
	return { content: translate('toolUnavailable'), isError: true };
};
