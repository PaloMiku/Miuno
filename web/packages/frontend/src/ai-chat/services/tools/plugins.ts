/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { isSafeMode } from '@@/js/config.js';
import { translate } from '../../i18n/index.js';
import { confirmPluginActionInChat } from './pluginConfirm.js';
import type { ClientToolDefinition } from '../api/types.js';
import type { ClientToolContext } from './registry.js';
import type { AiScriptPluginMeta, Plugin } from '@/plugin.js';
import type { PluginConfirmAction } from './pluginConfirm.js';
import { prefer } from '@/preferences.js';
import {
	changePluginActive,
	installPlugin,
	parsePluginMeta,
	pluginLogs,
	reloadPlugin,
	uninstallPlugin,
} from '@/plugin.js';

const PLUGIN_GUIDE = `Miuno 前端插件是一段在浏览器中运行的 AiScript 脚本（@syuilo/aiscript），由客户端加载并执行。插件源码必须满足：

## 1. 文件头
第一行必须是语言版本声明，版本 >= 0.12.0：
/// @ 0.12.0

## 2. 元数据块
使用 ### 后接对象字面量声明元数据（对象换行分隔字段，不需要逗号）：
### {
  name: "插件名称"
  version: "1.0.0"
  author: "作者"
  description: "插件说明"
  permissions: ["read:notes-write"]
  config: {
    prefix: {
      type: "string"
      label: "前缀"
      description: "显示在标题前的前缀"
      default: ""
    }
  }
}
- name、version、author 必填；name 在同一浏览器内必须唯一，重复会安装失败。
- permissions 对应 Misskey/Miuno API 权限名，仅在使用 Mk:api 访问需要权限的接口时需要声明；安装时用户会被要求授权并生成令牌。
- config 是插件配置表单定义，每项包含 type（string / number / boolean / enum / radio / range / array / object）及 default、label、description 等。配置值通过 Plugin:config.<key> 读取。

## 3. 插件逻辑
顶层代码在插件启动时执行，用于注册 handler；不要依赖顶层延迟逻辑。
可用全局 API：
- 常量：USER_ID、USER_NAME、USER_USERNAME、CUSTOM_EMOJIS、LOCALE、SERVER_URL
- Mk:dialog(title, text, type)、Mk:confirm(title, text, type)、Mk:toast(text)
- Mk:api(endpoint, param, token?)：调用 Miuno/Misskey API；未传 token 时使用插件授权令牌；endpoint 不能包含 "://" 或 ".."
- Mk:save(key, value) / Mk:load(key) / Mk:remove(key)：按插件隔离的本地存储
- Mk:url()：当前页面地址；Mk:nyaize(text)
- Plugin:open_url(url)：在新标签页打开链接
- Plugin:config：插件配置对象
注意：Mk:apiExternal 已禁用。字符串拼接请使用模板字符串（如 \`{a}{b}\`），AiScript 的 + 只作用于数字。

## 4. 扩展点注册
- Plugin:register:post_form_action(title, handler)：发帖框动作按钮。handler 接收 (form, update)，update(key, value) 修改表单字段。
- Plugin:register:user_action(title, handler)：用户右键/更多菜单项。handler 接收 (user)。
- Plugin:register:note_action(title, handler)：帖文菜单项。handler 接收 (note)。
- Plugin:register:note_view_interruptor(handler)：查看帖文前修改或隐藏帖文。同步执行，必须返回 note 或 null（不要使用异步操作）。
- Plugin:register:note_post_interruptor(handler)：发帖前修改帖文。同步执行，返回修改后的 note。
- Plugin:register:page_view_interruptor(handler)：页面查看前修改页面。同步执行，返回修改后的 page。
旧命名（Plugin:register_user_action 等）为兼容别名，新代码请使用带冒号的名称。

## 5. 示例
/// @ 0.12.0
### {
  name: "复制帖文文本"
  version: "1.0.0"
  author: "Miu"
  description: "在帖文菜单中添加复制纯文本的入口"
}
Plugin:register:note_action("复制文本", @(note) {
  Mk:toast(note.text)
})

带配置的示例：
/// @ 0.12.0
### {
  name: "帖文前缀"
  version: "1.0.0"
  author: "Miu"
  description: "发帖时按配置自动添加前缀"
  config: {
    prefix: {
      type: "string"
      label: "前缀"
      default: "[Miuno] "
    }
  }
}
Plugin:register:note_post_interruptor(@(note) {
  note.text = \`{Plugin:config.prefix}{note.text}\`
  note
})

## 6. 注意事项
- 安装或更新前应先用 miuno_validate_plugin 校验语法与元数据。
- 无法在当前浏览器安全模式（Safe Mode）下启动插件。
- handler 的错误会记录在插件日志中；同步 interruptor 中使用 Mk:api 等异步操作会失败。
`;

export const MIUNO_PLUGIN_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_list_plugins',
		description:
			'列出当前浏览器中已安装的 Miuno 前端插件（AiScript 插件），返回 installId、名称、版本、作者、启用状态、权限、配置键与配置值。仅在用户要求查看、管理或编写 Miuno 插件时调用。',
		input_schema: {
			type: 'object',
			properties: {},
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_get_plugin',
		description:
			'按 installId 或插件名称读取一个已安装 Miuno 插件的完整信息，包括源码、配置表单定义、当前配置值、启用状态、权限和最近日志。修改或排查插件前先调用此工具；用户要求查看某个插件源码时也使用此工具。',
		input_schema: {
			type: 'object',
			properties: {
				plugin: {
					type: 'string',
					description: '插件的 installId 或名称',
				},
			},
			required: ['plugin'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_get_plugin_guide',
		description:
			'获取 Miuno 前端 AiScript 插件的编写指南：语言版本头、元数据格式、可用 API、扩展点注册签名与示例。用户要求编写或修改 Miuno 插件、或需要生成插件源码时，必须先调用此工具，再写出符合规范的完整源码。',
		input_schema: {
			type: 'object',
			properties: {},
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_validate_plugin',
		description:
			'校验一段 Miuno AiScript 插件源码的语言版本、语法与元数据（name、version、author、permissions、config），返回解析出的元数据及是否与已安装插件重名。仅在编写或修改插件后、安装前调用；只做静态校验，不执行插件。',
		input_schema: {
			type: 'object',
			properties: {
				source: {
					type: 'string',
					description: '完整的 AiScript 插件源码',
				},
			},
			required: ['source'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_install_plugin',
		description:
			'把一段 AiScript 插件源码安装到当前浏览器的 Miuno 客户端。安装前会校验元数据，并在对话流中显示确认卡片等待用户确认；若插件声明了权限，还会弹出授权窗口。仅在用户要求安装 Miuno 插件时调用，且应先调用 miuno_get_plugin_guide 与 miuno_validate_plugin。',
		input_schema: {
			type: 'object',
			properties: {
				source: {
					type: 'string',
					description: '完整的 AiScript 插件源码（包含 /// 版本声明与 ### 元数据块）',
				},
			},
			required: ['source'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_update_plugin',
		description:
			'替换一个已安装 Miuno 插件的源码，更新元数据（名称、版本、作者、说明、配置表单定义与权限），并在插件处于启用状态时重新加载。操作前会在对话流中显示确认卡片等待用户确认。仅在用户要求修改已安装 Miuno 插件源码时调用。',
		input_schema: {
			type: 'object',
			properties: {
				plugin: {
					type: 'string',
					description: '要更新的插件 installId 或名称',
				},
				source: {
					type: 'string',
					description: '新的完整 AiScript 插件源码',
				},
			},
			required: ['plugin', 'source'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_uninstall_plugin',
		description:
			'卸载一个已安装的 Miuno 插件：停止插件、移除本地存储、吊销授权令牌。操作前会在对话流中显示确认卡片等待用户确认。仅在用户明确要求卸载 Miuno 插件时调用。',
		input_schema: {
			type: 'object',
			properties: {
				plugin: {
					type: 'string',
					description: '要卸载的插件 installId 或名称',
				},
			},
			required: ['plugin'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_set_plugin_active',
		description:
			'启用或停用一个已安装的 Miuno 插件。停用会中止运行中的插件并移除其作用；启用会重新启动插件。操作前会在对话流中显示确认卡片等待用户确认。仅在用户要求启用或停用 Miuno 插件时调用。',
		input_schema: {
			type: 'object',
			properties: {
				plugin: {
					type: 'string',
					description: '插件 installId 或名称',
				},
				active: {
					type: 'boolean',
					description: 'true 为启用，false 为停用',
				},
			},
			required: ['plugin', 'active'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_reload_plugin',
		description:
			'重新加载一个已启用的 Miuno 插件（中止当前实例并重新执行源码），返回最新日志。操作前会在对话流中显示确认卡片等待用户确认。修改插件配置或排查插件问题时使用；若要修改源码请用 miuno_update_plugin。',
		input_schema: {
			type: 'object',
			properties: {
				plugin: {
					type: 'string',
					description: '插件 installId 或名称',
				},
			},
			required: ['plugin'],
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_configure_plugin',
		description:
			'修改一个已安装 Miuno 插件的配置值（合并到现有配置中），并在插件启用时重新加载。仅能设置插件配置表单中已声明的键。操作前会在对话流中显示确认卡片等待用户确认。仅在用户要求修改 Miuno 插件配置时调用。',
		input_schema: {
			type: 'object',
			properties: {
				plugin: {
					type: 'string',
					description: '插件 installId 或名称',
				},
				config: {
					type: 'object',
					description: '要更新的配置键值对，键必须存在于插件的配置表单定义中',
					additionalProperties: true,
				},
			},
			required: ['plugin', 'config'],
			additionalProperties: false,
		},
	},
];

type ToolResult = { content: string; isError?: boolean };

const isRecord = (value: unknown): value is Record<string, unknown> =>
	value !== null && typeof value === 'object' && !Array.isArray(value);

const toolError = (message: string): ToolResult => ({ content: message, isError: true });

const describeError = (error: unknown): string => {
	if (error instanceof Error) return error.message;
	if (isRecord(error) && typeof error.message === 'string') return error.message;
	return String(error);
};

const parseSource = (input: Record<string, unknown>, key = 'source'): string | null => {
	const source = input[key];
	return typeof source === 'string' && source.trim() !== '' ? source : null;
};

const resolvePlugin = (reference: unknown): Plugin | null => {
	const key = typeof reference === 'string' ? reference.trim() : '';
	if (!key) return null;
	const plugins = prefer.s.plugins;
	return plugins.find((plugin) => plugin.installId === key) ??
		plugins.find((plugin) => plugin.name === key) ?? null;
};

const pluginNotFound = (reference: unknown): ToolResult => {
	const key = typeof reference === 'string' ? reference.trim() : '';
	const installed = prefer.s.plugins.map((plugin) => `${plugin.name}（${plugin.installId}）`);
	return toolError(
		`未找到插件：${key || '(空)'}。已安装插件：${installed.length > 0 ? installed.join('、') : '无'}`,
	);
};

const logsOf = (installId: string) =>
	(pluginLogs.value.get(installId) ?? []).slice(-80).map((log) => ({
		at: new Date(log.at).toISOString(),
		message: log.message,
		...(log.isSystem ? { system: true } : {}),
		...(log.isError ? { error: true } : {}),
	}));

const describeConfigForm = (plugin: Plugin) => {
	const form: Record<string, unknown> = plugin.config ?? {};
	return Object.entries(form).map(([key, item]) => {
		const value: Record<string, unknown> = isRecord(item) ? item : {};
		const rawOptions = Array.isArray(value.enum) ? value.enum : value.options;
		const options: unknown[] | undefined = Array.isArray(rawOptions) ? rawOptions : undefined;
		return {
			key,
			type: typeof value.type === 'string' ? value.type : undefined,
			...(typeof value.label === 'string' ? { label: value.label } : {}),
			...(typeof value.description === 'string' ? { description: value.description } : {}),
			...(Object.hasOwn(value, 'default') ? { default: value.default } : {}),
			...(options
				? {
					options: options.map((option) =>
						isRecord(option) && Object.hasOwn(option, 'value') ? option.value : option,
					),
				}
				: {}),
			...(typeof value.min === 'number' ? { min: value.min } : {}),
			...(typeof value.max === 'number' ? { max: value.max } : {}),
		};
	});
};

const summarizePlugin = (plugin: Plugin, opts?: { source?: boolean; logs?: boolean }) => ({
	installId: plugin.installId,
	name: plugin.name,
	version: plugin.version,
	author: plugin.author ?? null,
	description: plugin.description ?? null,
	active: plugin.active,
	permissions: plugin.permissions ?? [],
	config: describeConfigForm(plugin),
	configData: plugin.configData,
	...(opts?.source ? { source: plugin.src ?? null } : {}),
	...(opts?.logs ? { logs: logsOf(plugin.installId) } : {}),
});

const describeMetaDetails = (meta: AiScriptPluginMeta): string[] => [
	translate('pluginConfirmLinePlugin', { name: meta.name, version: meta.version }),
	...(meta.author ? [translate('pluginConfirmLineAuthor', { author: meta.author })] : []),
	...(meta.description
		? [translate('pluginConfirmLineDescription', { description: meta.description })]
		: []),
	...(meta.permissions?.length
		? [translate('pluginConfirmLinePermissions', { permissions: meta.permissions.join('、') })]
		: []),
];

const describePluginDetails = (plugin: Plugin): string[] => [
	translate('pluginConfirmLinePlugin', { name: plugin.name, version: plugin.version }),
	...(plugin.author ? [translate('pluginConfirmLineAuthor', { author: plugin.author })] : []),
	...(plugin.permissions?.length
		? [translate('pluginConfirmLinePermissions', { permissions: plugin.permissions.join('、') })]
		: []),
];

const cancelledResult = (pluginName: string): ToolResult => ({
	content: JSON.stringify({
		cancelled: true,
		pluginName,
		message: translate('pluginConfirmToolCancelled'),
	}),
	isError: true,
});

const requestPluginConfirm = (
	context: ClientToolContext,
	action: PluginConfirmAction,
	pluginName: string,
	details: string[],
) =>
	confirmPluginActionInChat(context, {
		action,
		pluginName,
		details,
	});

const validateMeta = async (source: string): Promise<AiScriptPluginMeta> => {
	const meta = await parsePluginMeta(source);
	if (!meta.name.trim() || !meta.version.trim() || !meta.author.trim()) {
		throw new Error('元数据中 name、version、author 不能为空');
	}
	return meta;
};

const listPlugins = (): ToolResult => {
	const plugins = prefer.s.plugins.map((plugin) => summarizePlugin(plugin));
	return { content: JSON.stringify({ plugins }) };
};

const getPlugin = (input: Record<string, unknown>): ToolResult => {
	const plugin = resolvePlugin(input.plugin);
	if (!plugin) return pluginNotFound(input.plugin);
	return {
		content: JSON.stringify(summarizePlugin(plugin, { source: true, logs: true })),
	};
};

const validatePlugin = async (input: Record<string, unknown>): Promise<ToolResult> => {
	const source = parseSource(input);
	if (!source) return toolError('source 不能为空');
	let meta: AiScriptPluginMeta;
	try {
		meta = await parsePluginMeta(source);
	} catch (error) {
		return toolError(`插件校验失败：${describeError(error)}`);
	}
	const duplicate = prefer.s.plugins.find((plugin) => plugin.name === meta.name) ?? null;
	return {
		content: JSON.stringify({
			valid: true,
			meta,
			nameConflict: duplicate
				? { installId: duplicate.installId, name: duplicate.name, version: duplicate.version }
				: null,
		}),
	};
};

const installPluginTool = async (
	input: Record<string, unknown>,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const source = parseSource(input);
	if (!source) return toolError('source 不能为空');
	if (isSafeMode) return toolError('当前处于安全模式，无法安装或启动插件。');
	let meta: AiScriptPluginMeta;
	try {
		meta = await validateMeta(source);
	} catch (error) {
		return toolError(`插件校验失败：${describeError(error)}`);
	}
	const existing = prefer.s.plugins.find((plugin) => plugin.name === meta.name);
	if (existing) {
		return toolError(
			`已存在同名插件「${meta.name}」（installId: ${existing.installId}）。如需修改请先更新或卸载旧插件。`,
		);
	}
	const confirmed = await requestPluginConfirm(context, 'install', meta.name, [
		...describeMetaDetails(meta),
		translate('pluginConfirmHintInstall'),
	]);
	if (!confirmed || context.signal.aborted) return cancelledResult(meta.name);
	try {
		await installPlugin(source, meta);
	} catch (error) {
		const installed = prefer.s.plugins.find((plugin) => plugin.name === meta.name) ?? null;
		return {
			content: JSON.stringify({
				installed: installed !== null,
				installId: installed?.installId ?? null,
				name: meta.name,
				launched: false,
				error: describeError(error),
				logs: installed ? logsOf(installed.installId) : [],
			}),
			isError: true,
		};
	}
	const installed = prefer.s.plugins.find((plugin) => plugin.name === meta.name) ?? null;
	return {
		content: JSON.stringify({
			installed: true,
			launched: true,
			plugin: installed ? summarizePlugin(installed, { logs: true }) : meta,
		}),
	};
};

const updatePlugin = async (
	input: Record<string, unknown>,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const plugin = resolvePlugin(input.plugin);
	if (!plugin) return pluginNotFound(input.plugin);
	const source = parseSource(input);
	if (!source) return toolError('source 不能为空');
	if (isSafeMode) return toolError('当前处于安全模式，无法修改或启动插件。');
	let meta: AiScriptPluginMeta;
	try {
		meta = await validateMeta(source);
	} catch (error) {
		return toolError(`插件校验失败：${describeError(error)}`);
	}
	const other = prefer.s.plugins.find(
		(item) => item.name === meta.name && item.installId !== plugin.installId,
	);
	if (other) {
		return toolError(`已存在同名插件「${meta.name}」（installId: ${other.installId}）。`);
	}
	const confirmed = await requestPluginConfirm(context, 'update', plugin.name, [
		translate('pluginConfirmLineUpdate', { name: plugin.name, version: plugin.version }),
		...describeMetaDetails(meta),
		translate('pluginConfirmHintUpdate'),
	]);
	if (!confirmed || context.signal.aborted) return cancelledResult(plugin.name);
	const updated: Plugin = {
		...plugin,
		name: meta.name,
		version: meta.version,
		author: meta.author,
		description: meta.description,
		permissions: meta.permissions,
		config: meta.config ?? plugin.config ?? {},
		src: source,
	};
	prefer.commit(
		'plugins',
		prefer.s.plugins.map((item) => (item.installId === plugin.installId ? updated : item)) as typeof prefer.s.plugins,
	);
	let launchError: string | null = null;
	if (updated.active) {
		try {
			await reloadPlugin(updated);
		} catch (error) {
			launchError = describeError(error);
		}
	}
	return {
		content: JSON.stringify({
			updated: true,
			launched: updated.active && launchError === null,
			plugin: summarizePlugin(updated, { logs: true }),
			...(launchError ? { error: launchError } : {}),
		}),
		...(launchError ? { isError: true } : {}),
	};
};

const uninstallPluginTool = async (
	input: Record<string, unknown>,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const plugin = resolvePlugin(input.plugin);
	if (!plugin) return pluginNotFound(input.plugin);
	const confirmed = await requestPluginConfirm(context, 'uninstall', plugin.name, [
		...describePluginDetails(plugin),
		translate('pluginConfirmHintUninstall'),
	]);
	if (!confirmed || context.signal.aborted) return cancelledResult(plugin.name);
	try {
		await uninstallPlugin(plugin);
	} catch (error) {
		return toolError(`卸载失败：${describeError(error)}`);
	}
	return {
		content: JSON.stringify({
			uninstalled: true,
			installId: plugin.installId,
			name: plugin.name,
		}),
	};
};

const setPluginActive = async (
	input: Record<string, unknown>,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const plugin = resolvePlugin(input.plugin);
	if (!plugin) return pluginNotFound(input.plugin);
	const active = input.active;
	if (typeof active !== 'boolean') return toolError('active 必须是布尔值');
	if (active && isSafeMode) return toolError('当前处于安全模式，无法启用插件。');
	if (plugin.active === active) {
		return {
			content: JSON.stringify({
				changed: false,
				plugin: summarizePlugin(plugin, { logs: true }),
			}),
		};
	}
	const confirmed = await requestPluginConfirm(context, 'active', plugin.name, [
		...describePluginDetails(plugin),
		translate(active ? 'pluginConfirmLineActiveOn' : 'pluginConfirmLineActiveOff'),
		translate('pluginConfirmHintActive'),
	]);
	if (!confirmed || context.signal.aborted) return cancelledResult(plugin.name);
	let launchError: string | null = null;
	try {
		await changePluginActive(plugin, active);
	} catch (error) {
		launchError = describeError(error);
	}
	const updated = resolvePlugin(plugin.installId) ?? plugin;
	return {
		content: JSON.stringify({
			changed: true,
			plugin: summarizePlugin(updated, { logs: true }),
			...(launchError ? { error: launchError } : {}),
		}),
		...(launchError ? { isError: true } : {}),
	};
};

const reloadPluginTool = async (
	input: Record<string, unknown>,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const plugin = resolvePlugin(input.plugin);
	if (!plugin) return pluginNotFound(input.plugin);
	if (!plugin.active) return toolError(`插件「${plugin.name}」当前未启用，请先启用后再重载。`);
	if (isSafeMode) return toolError('当前处于安全模式，无法运行插件。');
	const confirmed = await requestPluginConfirm(context, 'reload', plugin.name, [
		...describePluginDetails(plugin),
		translate('pluginConfirmHintReload'),
	]);
	if (!confirmed || context.signal.aborted) return cancelledResult(plugin.name);
	let launchError: string | null = null;
	try {
		await reloadPlugin(plugin);
	} catch (error) {
		launchError = describeError(error);
	}
	return {
		content: JSON.stringify({
			reloaded: launchError === null,
			plugin: summarizePlugin(plugin, { logs: true }),
			...(launchError ? { error: launchError } : {}),
		}),
		...(launchError ? { isError: true } : {}),
	};
};

const formItemAccepts = (item: unknown, value: unknown): boolean => {
	if (!isRecord(item)) return true;
	switch (item.type) {
		case 'string':
		case 'stringText':
			return typeof value === 'string';
		case 'number':
		case 'range':
			if (typeof value !== 'number' || !Number.isFinite(value)) return false;
			if (typeof item.min === 'number' && value < item.min) return false;
			if (typeof item.max === 'number' && value > item.max) return false;
			return true;
		case 'boolean':
			return typeof value === 'boolean';
		case 'enum': {
			const allowed = Array.isArray(item.enum)
				? item.enum.map((option) =>
					isRecord(option) && Object.hasOwn(option, 'value') ? option.value : option,
				)
				: [];
			return allowed.includes(value);
		}
		case 'radio': {
			const allowed = Array.isArray(item.options)
				? item.options.map((option) =>
					isRecord(option) && Object.hasOwn(option, 'value') ? option.value : option,
				)
				: [];
			return allowed.includes(value);
		}
		case 'array':
			return Array.isArray(value);
		case 'object':
			return isRecord(value);
		default:
			return true;
	}
};

const configurePlugin = async (
	input: Record<string, unknown>,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const plugin = resolvePlugin(input.plugin);
	if (!plugin) return pluginNotFound(input.plugin);
	if (!plugin.config || Object.keys(plugin.config).length === 0) {
		return toolError(`插件「${plugin.name}」没有可配置项。`);
	}
	if (!isRecord(input.config)) return toolError('config 必须是对象');
	const form = plugin.config;
	const next: Record<string, unknown> = { ...plugin.configData };
	for (const [key, value] of Object.entries(input.config)) {
		if (!Object.hasOwn(form, key)) {
			return toolError(
				`插件「${plugin.name}」没有配置项 ${key}。可用配置项：${Object.keys(form).join('、')}`,
			);
		}
		if (!formItemAccepts(form[key], value)) {
			return toolError(`配置项 ${key} 的值类型或取值无效。`);
		}
		next[key] = value;
	}
	const confirmed = await requestPluginConfirm(context, 'configure', plugin.name, [
		...describePluginDetails(plugin),
		translate('pluginConfirmLineConfig', { config: JSON.stringify(input.config) }),
		translate('pluginConfirmHintConfigure'),
	]);
	if (!confirmed || context.signal.aborted) return cancelledResult(plugin.name);
	prefer.commit(
		'plugins',
		prefer.s.plugins.map((item) =>
			item.installId === plugin.installId ? { ...item, configData: next } : item,
		),
	);
	const updated = resolvePlugin(plugin.installId) ?? plugin;
	let launchError: string | null = null;
	if (updated.active) {
		try {
			await reloadPlugin(updated);
		} catch (error) {
			launchError = describeError(error);
		}
	}
	return {
		content: JSON.stringify({
			configured: true,
			plugin: summarizePlugin(updated, { logs: true }),
			...(launchError ? { error: launchError } : {}),
		}),
		...(launchError ? { isError: true } : {}),
	};
};

export const executePluginTool = async (
	name: string,
	input: unknown,
	context: ClientToolContext,
): Promise<ToolResult> => {
	const args = isRecord(input) ? input : {};
	try {
		switch (name) {
			case 'miuno_list_plugins':
				return listPlugins();
			case 'miuno_get_plugin':
				return getPlugin(args);
			case 'miuno_get_plugin_guide':
				return { content: PLUGIN_GUIDE };
			case 'miuno_validate_plugin':
				return await validatePlugin(args);
			case 'miuno_install_plugin':
				return await installPluginTool(args, context);
			case 'miuno_update_plugin':
				return await updatePlugin(args, context);
			case 'miuno_uninstall_plugin':
				return await uninstallPluginTool(args, context);
			case 'miuno_set_plugin_active':
				return await setPluginActive(args, context);
			case 'miuno_reload_plugin':
				return await reloadPluginTool(args, context);
			case 'miuno_configure_plugin':
				return await configurePlugin(args, context);
			default:
				return toolError(`未知工具：${name}`);
		}
	} catch (error) {
		return toolError(`插件操作失败：${describeError(error)}`);
	}
};
