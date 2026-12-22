/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ASK_USER_TOOLS, executeAskUserTool } from './askUser.js';
import { DATETIME_TOOLS, executeDatetimeTool } from './datetime.js';
import { executeMcpTool, MIUNO_MCP_TOOLS } from './mcp.js';
import { executeMiunoTool, MIUNO_SETTING_TOOLS } from './miuno.js';
import { executeWebSearchTool, WEB_SEARCH_TOOLS } from './webSearch.js';
import type { ClientToolDefinition } from '../providers/types.js';
import type { WebSearchProvider } from '../settings.js';
import { translate } from '../../i18n/index.js';

export type ClientToolResult = {
	content: string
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
	tools: ClientToolDefinition[]
	execute: (name: string, input: unknown, context: ClientToolContext) => Promise<ClientToolResult>
};

export type ClientToolOptions = {
	webSearchEnabled: boolean
	webSearchProvider: WebSearchProvider
};

export const createClientToolGroups = (
	options: ClientToolOptions,
	miunoDirectTools: ClientToolDefinition[] = [],
): ClientToolGroup[] => {
	const groups: ClientToolGroup[] = [
		{
			id: 'ask-user',
			tools: ASK_USER_TOOLS,
			execute: (name, input, context) => executeAskUserTool(name, input, context),
		},
		{
			id: 'datetime',
			tools: DATETIME_TOOLS,
			execute: (name, input) => executeDatetimeTool(name, input),
		},
		{
			id: 'miuno-mcp',
			tools: [...miunoDirectTools, ...MIUNO_MCP_TOOLS],
			execute: (name, input, context) => executeMcpTool(name, input, context.signal),
		},
		{
			id: 'miuno-settings',
			tools: MIUNO_SETTING_TOOLS,
			execute: (name, input, context) => executeMiunoTool(name, input, context.signal),
		},
	];
	if (options.webSearchEnabled && options.webSearchProvider !== 'deepseek') {
		groups.push({
			id: 'web-search',
			tools: WEB_SEARCH_TOOLS,
			execute: (name, input, context) => executeWebSearchTool(name, input, context),
		});
	}
	return groups;
};

export type SelectedClientTools = {
	groups: ClientToolGroup[]
	tools: ClientToolDefinition[]
};

export const selectClientTools = (groups: ClientToolGroup[]): SelectedClientTools => ({
	groups,
	tools: groups.flatMap((group) => group.tools),
});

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
