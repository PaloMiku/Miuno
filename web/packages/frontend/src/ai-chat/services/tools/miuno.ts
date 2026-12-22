/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ClientToolDefinition } from '../providers/types.js';
import { prefer } from '@/preferences.js';

type PreferenceKey = keyof typeof prefer.s;

type JsonType = 'string' | 'number' | 'boolean' | 'array' | 'object' | 'null';

const SETTING_DESCRIPTIONS: Partial<Record<PreferenceKey, string>> = {
	accounts: '已保存的账号列表',
	pinnedUserLists: '置顶的用户列表',
	uploadFolder: '默认上传文件夹 ID',
	widgets: '侧边栏小部件配置',
	'deck.profile': '当前使用的 Deck 配置 ID',
	'deck.profiles': 'Deck 配置列表',
	emojiPalettes: '自定义表情面板',
	emojiPaletteForReaction: '回应使用的表情面板 ID',
	emojiPaletteForMain: '主表情面板 ID',
	overridedDeviceKind: '强制使用的设备类型',
	themes: '自定义主题',
	lightTheme: '浅色主题',
	darkTheme: '深色主题',
	syncDeviceDarkMode: '将深色模式与设备设置同步',
	defaultNoteVisibility: '新帖文的默认可见性',
	defaultNoteLocalOnly: '新帖文默认仅本地可见',
	keepCw: '发帖后保留内容警告',
	rememberNoteVisibility: '记住上次发帖使用的可见性',
	reportError: '自动报告错误',
	collapseRenotes: '折叠转帖内容',
	menu: '导航菜单项目',
	statusbars: '状态栏配置',
	serverDisconnectedBehavior: '与服务器断开连接时的行为',
	nsfw: '敏感内容显示方式',
	highlightSensitiveMedia: '高亮敏感媒体',
	animation: '界面动画与过渡效果',
	animatedMfm: '动态 MFM 表情动画',
	advancedMfm: '启用高级 MFM',
	showReactionsCount: '显示帖文回应数量',
	enableQuickAddMfmFunction: '启用 MFM 快捷添加功能',
	loadRawImages: '直接加载原始图片',
	imageNewTab: '在新标签页打开图片',
	disableShowingAnimatedImages: '禁用动态图片',
	emojiStyle: '表情显示样式',
	menuStyle: '导航菜单样式',
	useBlurEffectForModal: '弹窗使用模糊效果',
	useBlurEffect: '界面使用模糊效果',
	useStickyIcons: '固定显示导航图标',
	enableHighQualityImagePlaceholders: '启用高质量图片占位图',
	showFixedPostForm: '在时间线顶部固定显示发帖框',
	showFixedPostFormInChannel: '在频道顶部固定显示发帖框',
	enableInfiniteScroll: '启用无限滚动',
	useReactionPickerForContextMenu: '在右键菜单中使用回应选择器',
	instanceTicker: '实例标识显示方式',
	emojiPickerScale: '表情选择器缩放',
	emojiPickerWidth: '表情选择器宽度',
	emojiPickerHeight: '表情选择器高度',
	emojiPickerStyle: '表情选择器样式',
	squareAvatars: '使用方形头像',
	showAvatarDecorations: '显示头像装饰',
	numberOfPageCache: '页面缓存数量',
	pollingInterval: '轮询间隔档位',
	showNoteActionsOnlyHover: '仅在悬停时显示帖文操作按钮',
	showClipButtonInNoteFooter: '在帖文底部显示剪辑按钮',
	reactionsDisplaySize: '回应显示大小',
	limitWidthOfReaction: '限制回应显示宽度',
	forceShowAds: '强制显示广告',
	aiChanMode: '启用 Ai 模式',
	devMode: '开发者模式',
	mediaListWithOneImageAppearance: '单图媒体列表外观',
	showMediaListByGridInWideArea: '宽屏时以网格显示媒体列表',
	notificationPosition: '通知弹窗位置',
	notificationStackAxis: '通知堆叠方向',
	keepScreenOn: '保持屏幕常亮',
	useGroupedNotifications: '合并通知',
	dataSaver: '流量节省设置',
	hemisphere: '所在半球',
	enableSeasonalScreenEffect: '启用季节特效',
	enableHorizontalSwipe: '启用水平滑动切换',
	enablePullToRefresh: '启用下拉刷新',
	useNativeUiForVideoAudioPlayer: '使用原生音视频播放器界面',
	keepOriginalFilename: '上传时保留原始文件名',
	alwaysConfirmFollow: '关注前总是确认',
	confirmWhenRevealingSensitiveMedia: '显示敏感媒体前确认',
	contextMenu: '右键菜单类型',
	skipNoteRender: '跳过帖文重绘优化',
	showSoftWordMutedWord: '显示软屏蔽词',
	confirmOnReact: '回应前确认',
	defaultFollowWithReplies: '默认关注包含回复',
	makeEveryTextElementsSelectable: '所有文本可选中',
	showNavbarSubButtons: '显示导航栏子按钮',
	showTitlebar: '显示窗口标题栏',
	showAvailableReactionsFirstInNote: '在帖文中优先显示可用回应',
	showPageTabBarBottom: '页面标签栏显示在底部',
	plugins: '已安装的客户端插件',
	mutingEmojis: '屏蔽的表情',
	watermarkPresets: '水印预设',
	defaultWatermarkPresetId: '默认水印预设 ID',
	imageFramePresets: '图片边框预设',
	defaultImageCompressionLevel: '默认图片压缩等级',
	defaultVideoCompressionLevel: '默认视频压缩等级',
	'sound.masterVolume': '主音量',
	'sound.notUseSound': '禁用所有提示音',
	'sound.useSoundOnlyWhenActive': '仅在页面活跃时播放提示音',
	'sound.on.note': '新帖文提示音',
	'sound.on.noteMy': '自己发帖提示音',
	'sound.on.notification': '通知提示音',
	'sound.on.reaction': '回应提示音',
	'sound.on.chatMessage': '聊天消息提示音',
	'deck.alwaysShowMainColumn': 'Deck 始终显示主栏',
	'deck.navWindow': 'Deck 导航窗口',
	'deck.useSimpleUiForNonRootPages': 'Deck 非根页面使用简化界面',
	'deck.columnAlign': 'Deck 列对齐方式',
	'deck.columnGap': 'Deck 列间距',
	'deck.menuPosition': 'Deck 菜单位置',
	'deck.navbarPosition': 'Deck 导航栏位置',
	'deck.wallpaper': 'Deck 壁纸',
	'chat.showSenderName': '聊天中显示发送者名称',
	'chat.sendOnEnter': '按回车发送聊天消息',
	'game.dropAndFusion': '合成游戏设置',
	translationProvider: '翻译服务提供商',
	'experimental.stackingRouterView': '启用堆叠路由视图',
	'experimental.enableFolderPageView': '启用文件夹页面视图',
	'experimental.enableHapticFeedback': '启用触觉反馈',
};

const SETTING_OPTIONS: Partial<Record<PreferenceKey, readonly (string | number)[]>> = {
	defaultNoteVisibility: ['public', 'home', 'followers', 'specified'],
	serverDisconnectedBehavior: ['quiet', 'reload', 'dialog'],
	nsfw: ['respect', 'force', 'ignore'],
	emojiStyle: ['native', 'fluentEmoji', 'twemoji'],
	menuStyle: ['auto', 'popup', 'drawer'],
	instanceTicker: ['none', 'remote', 'always'],
	emojiPickerStyle: ['auto', 'popup', 'drawer'],
	reactionsDisplaySize: ['small', 'medium', 'large'],
	mediaListWithOneImageAppearance: ['expand', '16_9', '1_1', '2_3'],
	notificationPosition: ['leftTop', 'leftBottom', 'rightTop', 'rightBottom'],
	notificationStackAxis: ['vertical', 'horizontal'],
	hemisphere: ['N', 'S'],
	contextMenu: ['app', 'appWithShift', 'native'],
	translationProvider: ['google', 'yandex', 'huoshan', 'translatecom'],
	'deck.columnAlign': ['left', 'center'],
	'deck.menuPosition': ['right', 'bottom'],
	'deck.navbarPosition': ['left', 'top', 'bottom'],
	defaultImageCompressionLevel: [0, 1, 2, 3],
	defaultVideoCompressionLevel: [0, 1, 2, 3],
	pollingInterval: [1, 2, 3],
};

const NULLABLE_TYPES: Partial<Record<PreferenceKey, JsonType>> = {
	uploadFolder: 'string',
	'deck.profile': 'string',
	emojiPaletteForReaction: 'string',
	emojiPaletteForMain: 'string',
	overridedDeviceKind: 'string',
	lightTheme: 'object',
	darkTheme: 'object',
	defaultWatermarkPresetId: 'string',
	'deck.wallpaper': 'string',
};

const jsonType = (value: unknown): JsonType => {
	if (value === null) return 'null';
	if (Array.isArray(value)) return 'array';
	if (typeof value === 'number') return 'number';
	if (typeof value === 'string') return 'string';
	if (typeof value === 'boolean') return 'boolean';
	return 'object';
};

const settingKeys = () => Object.keys(prefer.s) as PreferenceKey[];

const isPreferenceKey = (key: string): key is PreferenceKey =>
	// 管理面板设置不在客户端偏好存储中，这里只允许用户设置项。
	!key.startsWith('admin.') && Object.hasOwn(prefer.s, key);

const describeSetting = (key: PreferenceKey) => {
	const value = prefer.s[key];
	const options = SETTING_OPTIONS[key];
	const description = SETTING_DESCRIPTIONS[key];
	const allowed = value === null && NULLABLE_TYPES[key]
		? `${NULLABLE_TYPES[key]} | null`
		: jsonType(value);
	return {
		key,
		value,
		type: allowed,
		...(description ? { description } : {}),
		...(options ? { options } : {}),
	};
};

const readSetting = (input: Record<string, unknown>) => {
	if (input.key === undefined) {
		return { content: JSON.stringify({ settings: settingKeys().map(describeSetting) }) };
	}
	const key = typeof input.key === 'string' ? input.key.trim() : '';
	if (!isPreferenceKey(key)) {
		return toolError(`未知的设置项：${key || '(空)'}。请先不带 key 调用 miuno_get_setting 查看可用设置项。`);
	}
	return { content: JSON.stringify(describeSetting(key)) };
};

const writeSetting = (input: Record<string, unknown>) => {
	const key = typeof input.key === 'string' ? input.key.trim() : '';
	if (!isPreferenceKey(key)) {
		return toolError(`未知的设置项：${key || '(空)'}。请先不带 key 调用 miuno_get_setting 查看可用设置项。`);
	}
	const previous = prefer.s[key];
	const expectedType = previous === null && NULLABLE_TYPES[key]
		? NULLABLE_TYPES[key]
		: jsonType(previous);
	const value = input.value;
	const actualType = jsonType(value);
	if (value === null) {
		if (!Object.hasOwn(NULLABLE_TYPES, key)) {
			return toolError(`${key} 不支持 null`);
		}
	} else if (actualType !== expectedType) {
		return toolError(`${key} 必须是 ${expectedType} 类型，当前传入的是 ${actualType}`);
	}
	const options = SETTING_OPTIONS[key];
	if (options && !options.includes(value as string | number)) {
		return toolError(`${key} 必须是以下值之一：${options.join('、')}`);
	}
	try {
		(prefer.commit as (key: PreferenceKey, value: unknown) => void)(key, value);
	} catch (error) {
		return toolError(`设置修改失败：${describeApiError(error)}`);
	}
	return {
		content: JSON.stringify({
			key,
			previous,
			value: prefer.s[key],
		}),
	};
};

export const MIUNO_SETTING_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_get_setting',
		description:
			'读取当前用户的 Miuno 客户端偏好设置项（不包含管理面板设置）。仅在用户明确要求查看其 Miuno 界面或客户端偏好设置时调用；不要用于普通问答、新闻或其他应用设置。不传 key 时列出全部设置项、当前值、类型、可选值与说明；传入 key 时读取该项的当前值。',
		input_schema: {
			type: 'object',
			properties: {
				key: { type: 'string', description: '要读取的设置项 key；省略时列出全部设置项' },
			},
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_set_setting',
		description:
			'修改当前用户的 Miuno 客户端偏好设置项（不包含管理面板设置）。仅在用户明确要求更改其 Miuno 界面或客户端偏好设置时调用；不要用于普通问答、新闻或其他应用设置。修改前可先用 miuno_get_setting 查看可用 key、当前值、类型和可选值；value 必须是符合该设置项类型的完整 JSON 值。',
		input_schema: {
			type: 'object',
			properties: {
				key: { type: 'string', description: '要修改的设置项 key' },
				value: {
					description: '新的完整设置值，类型与可选值需符合该设置项当前格式，可传布尔、数字、字符串、数组、对象或 null',
				},
			},
			required: ['key', 'value'],
			additionalProperties: false,
		},
	},
];

const isRecord = (value: unknown): value is Record<string, unknown> =>
	value !== null && typeof value === 'object' && !Array.isArray(value);

const toolError = (message: string) => ({ content: message, isError: true });

const describeApiError = (error: unknown): string => {
	if (error instanceof Error) {
		return error.message;
	}
	if (isRecord(error) && typeof error.message === 'string') {
		return error.message;
	}
	return String(error);
};

export const executeMiunoTool = async (
	name: string,
	input: unknown,
	signal: AbortSignal,
): Promise<{ content: string; isError?: boolean }> => {
	const args = isRecord(input) ? input : {};
	try {
		switch (name) {
			case 'miuno_get_setting':
				return readSetting(args);
			case 'miuno_set_setting':
				return writeSetting(args);
			default:
				return toolError(`未知工具：${name}`);
		}
	} catch (error) {
		signal.throwIfAborted();
		return toolError(`Miuno 设置工具调用失败：${describeApiError(error)}`);
	}
};
