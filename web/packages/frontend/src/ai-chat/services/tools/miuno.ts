/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ClientToolDefinition } from '../api/types.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { prefer } from '@/preferences.js';
import { loadNoteImages } from './image.js';
import type { NoteImageCandidate, ToolResultImage } from './image.js';

type TimelineKind = 'home' | 'local' | 'social' | 'global';

type MiunoUser = {
	id?: string
	username?: string
	name?: string | null
	host?: string | null
};

type MiunoFile = {
	name?: string | null
	type?: string | null
	url?: string | null
};

type MiunoNote = {
	id: string
	createdAt?: string
	text?: string | null
	cw?: string | null
	visibility?: string
	url?: string
	uri?: string
	user?: MiunoUser
	files?: MiunoFile[]
	poll?: {
		choices?: { text?: string; votes?: number }[]
		multiple?: boolean
	} | null
	channel?: { name?: string } | null
	renoteId?: string | null
	replyId?: string | null
	renoteCount?: number
	repliesCount?: number
	reactionCount?: number
	renote?: unknown
	reply?: unknown
};

type MiunoNotification = {
	id: string
	createdAt?: string
	type?: string
	user?: MiunoUser
	userId?: string
	note?: MiunoNote
	reaction?: string
	message?: string | null
	achievement?: string
	exportedEntity?: string
	fileId?: string
	header?: string | null
	body?: string | null
	icon?: string | null
	role?: unknown
	invitation?: unknown
	noteDraft?: unknown
	reactions?: { reaction?: string; user?: MiunoUser }[]
	users?: MiunoUser[]
};

const TIMELINE_KINDS: TimelineKind[] = ['home', 'local', 'social', 'global'];
const NOTIFICATION_TYPES = [
	'note',
	'follow',
	'mention',
	'reply',
	'renote',
	'quote',
	'reaction',
	'pollEnded',
	'scheduledNotePosted',
	'scheduledNotePostFailed',
	'receiveFollowRequest',
	'followRequestAccepted',
	'roleAssigned',
	'achievementEarned',
	'exportCompleted',
	'login',
	'createToken',
	'app',
	'test',
	'chatRoomInvitationReceived',
] as const;
const DEFAULT_LIMIT = 10;
const MAX_LIMIT = 20;
const MAX_TEXT_LENGTH = 2000;

export const MIUNO_READ_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_get_timeline',
		description:
			'只读查看 Miuno 站内时间线帖文。仅在用户明确要求查看 Miuno 的首页、本地、社交或全局时间线时调用；不要用于新闻、网页搜索、知识问答或其他非 Miuno 站内内容。返回帖文 ID、作者、发布时间、正文、内容警告、附件与互动摘要；帖文附带的图片会直接提供查看（单次最多 4 张）；需要某条帖文的完整内容时可再用 miuno_get_note 查询。',
		input_schema: {
			type: 'object',
			properties: {
				timeline: {
					type: 'string',
					enum: TIMELINE_KINDS,
					description: 'home（关注/首页）、local（本地）、social（社交）、global（全局），默认 home',
				},
				limit: {
					type: 'integer',
					minimum: 1,
					maximum: MAX_LIMIT,
					description: `返回帖文数量，默认 ${DEFAULT_LIMIT}，最多 ${MAX_LIMIT}`,
				},
			},
			additionalProperties: false,
		},
	},
	{
		name: 'miuno_get_note',
		description:
			'按帖文 ID 只读查看一条 Miuno 站内帖文及其内容（正文、作者、发布时间、附件、投票、引用/回复关系与互动摘要）；帖文附带的图片会直接提供查看（最多 4 张）。仅在用户明确给出 Miuno 帖文 ID/链接或要求查看某条 Miuno 帖文详情时调用；不要用于其他网站或普通问答。',
		input_schema: {
			type: 'object',
			properties: {
				noteId: {
					type: 'string',
					description: '要查看的 Miuno 帖文 ID',
				},
			},
			required: ['noteId'],
			additionalProperties: false,
		},
	},
];

export const MIUNO_NOTIFICATION_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_get_notifications',
		description:
			'只读查看当前 Miuno 账号的最近通知（提及、回复、转帖、引用、回应、关注、投票结束、系统通知等），不会将通知标记为已读。仅在用户明确要求查看 Miuno 站内通知时调用；不要用于其他网站、新闻或普通问答。返回通知 ID、类型、时间、触发用户、关联帖文摘要及附加信息。',
		input_schema: {
			type: 'object',
			properties: {
				limit: {
					type: 'integer',
					minimum: 1,
					maximum: MAX_LIMIT,
					description: `返回通知数量，默认 ${DEFAULT_LIMIT}，最多 ${MAX_LIMIT}`,
				},
				types: {
					type: 'array',
					items: { type: 'string', enum: [...NOTIFICATION_TYPES] },
					description: '只返回这些类型的通知；省略时返回全部类型',
				},
			},
			additionalProperties: false,
		},
	},
];

export const MIUNO_EMOJI_TOOLS: ClientToolDefinition[] = [
	{
		name: 'miuno_get_emojis',
		description:
			'读取 Miuno 实例可用的自定义表情符号列表（名称、别名、分类）。返回的 name 可直接以 :名称: 的形式写入回复，渲染后会显示为自定义表情。用户要求使用实例自定义表情、在回复里添加表情，或想看站点有哪些表情时调用；可用 query 按名称、别名或分类过滤，避免一次读取过多。',
		input_schema: {
			type: 'object',
			properties: {
				query: {
					type: 'string',
					description: '按名称、别名或分类过滤的关键词，不区分大小写；省略时按顺序返回表情',
				},
				limit: {
					type: 'integer',
					minimum: 1,
					maximum: 200,
					description: '返回表情数量，默认 60，最多 200',
				},
			},
			additionalProperties: false,
		},
	},
];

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

const truncate = (value: string, length: number) =>
	value.length > length ? `${value.slice(0, length)}…` : value;

const summarizeUser = (user: MiunoUser | undefined) =>
	user
		? {
			id: user.id,
			username: user.username,
			name: user.name ?? null,
			host: user.host ?? null,
		}
		: null;

const summarizeNote = (note: MiunoNote, depth = 0): Record<string, unknown> => ({
	id: note.id,
	createdAt: note.createdAt ?? null,
	user: summarizeUser(note.user),
	text: note.text ? truncate(note.text, MAX_TEXT_LENGTH) : null,
	...(note.cw ? { cw: truncate(note.cw, MAX_TEXT_LENGTH) } : {}),
	...(note.visibility ? { visibility: note.visibility } : {}),
	...(note.url || note.uri ? { url: note.url ?? note.uri } : {}),
	...(note.channel?.name ? { channel: note.channel.name } : {}),
	...(note.files?.length
		? {
			files: note.files.map((file) => ({
				name: file.name ?? null,
				type: file.type ?? null,
				url: file.url ?? null,
			})),
		}
		: {}),
	...(note.poll?.choices?.length
		? {
			poll: {
				multiple: note.poll.multiple ?? false,
				choices: note.poll.choices.map((choice) => ({
					text: choice.text ?? '',
					votes: choice.votes ?? 0,
				})),
			},
		}
		: {}),
	...(note.replyId ? { replyId: note.replyId } : {}),
	...(note.renoteId ? { renoteId: note.renoteId } : {}),
	renoteCount: note.renoteCount ?? 0,
	repliesCount: note.repliesCount ?? 0,
	reactionCount: note.reactionCount ?? 0,
	...(depth === 0 && isRecord(note.renote)
		? { renote: summarizeNote(note.renote as MiunoNote, 1) }
		: {}),
	...(depth === 0 && isRecord(note.reply)
		? { reply: summarizeNote(note.reply as MiunoNote, 1) }
		: {}),
});

const collectNoteImages = (
	note: MiunoNote,
	out: NoteImageCandidate[],
	depth = 0,
) => {
	for (const file of note.files ?? []) {
		out.push({ noteId: note.id, file });
	}
	if (depth >= 1) {
		return;
	}
	for (const nested of [note.renote, note.reply]) {
		if (isRecord(nested)) {
			collectNoteImages(nested as MiunoNote, out, depth + 1);
		}
	}
};

const summarizeNotification = (notification: MiunoNotification): Record<string, unknown> => {
	const out: Record<string, unknown> = {
		id: notification.id,
		createdAt: notification.createdAt ?? null,
		type: notification.type ?? null,
	};
	if (notification.user) {
		out.user = summarizeUser(notification.user);
	}
	if (notification.note) {
		out.note = summarizeNote(notification.note);
	}
	if (typeof notification.reaction === 'string') {
		out.reaction = notification.reaction;
	}
	if (typeof notification.message === 'string' && notification.message) {
		out.message = truncate(notification.message, MAX_TEXT_LENGTH);
	}
	if (typeof notification.achievement === 'string') {
		out.achievement = notification.achievement;
	}
	if (typeof notification.exportedEntity === 'string') {
		out.exportedEntity = notification.exportedEntity;
	}
	if (typeof notification.fileId === 'string') {
		out.fileId = notification.fileId;
	}
	if (typeof notification.header === 'string' && notification.header) {
		out.header = truncate(notification.header, MAX_TEXT_LENGTH);
	}
	if (typeof notification.body === 'string' && notification.body) {
		out.body = truncate(notification.body, MAX_TEXT_LENGTH);
	}
	if (typeof notification.icon === 'string' && notification.icon) {
		out.icon = notification.icon;
	}
	if (isRecord(notification.role)) {
		out.role = {
			id: typeof notification.role.id === 'string' ? notification.role.id : null,
			name: typeof notification.role.name === 'string' ? notification.role.name : null,
		};
	}
	if (isRecord(notification.noteDraft)) {
		const draft = notification.noteDraft;
		out.noteDraft = {
			id: typeof draft.id === 'string' ? draft.id : null,
			text: typeof draft.text === 'string' ? truncate(draft.text, MAX_TEXT_LENGTH) : null,
			cw: typeof draft.cw === 'string' ? truncate(draft.cw, MAX_TEXT_LENGTH) : null,
			scheduledAt: typeof draft.scheduledAt === 'number' ? draft.scheduledAt : null,
		};
	}
	if (isRecord(notification.invitation)) {
		const invitation = notification.invitation;
		const room = isRecord(invitation.room) ? invitation.room : null;
		out.invitation = {
			id: typeof invitation.id === 'string' ? invitation.id : null,
			roomName: room && typeof room.name === 'string' ? room.name : null,
			user: isRecord(invitation.user)
				? summarizeUser(invitation.user as MiunoUser)
				: null,
		};
	}
	if (notification.reactions?.length) {
		out.reactions = notification.reactions.map((item) => ({
			reaction: item.reaction ?? null,
			user: summarizeUser(item.user),
		}));
	}
	if (notification.users?.length) {
		out.users = notification.users.map((user) => summarizeUser(user));
	}
	return out;
};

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

const readTimeline = async (input: Record<string, unknown>, signal: AbortSignal) => {
	const requested = typeof input.timeline === 'string' ? input.timeline : 'home';
	if (!TIMELINE_KINDS.includes(requested as TimelineKind)) {
		return toolError(`timeline 必须是 ${TIMELINE_KINDS.join('、')} 之一`);
	}
	const rawLimit = typeof input.limit === 'number' ? input.limit : DEFAULT_LIMIT;
	if (!Number.isFinite(rawLimit)) {
		return toolError('limit 必须是数字');
	}
	const limit = Math.min(MAX_LIMIT, Math.max(1, Math.floor(rawLimit)));
	const kind = requested as TimelineKind;
	const notes = await (() => {
		switch (kind) {
			case 'local':
				return miunoApi('notes/local-timeline', { limit }, undefined, signal);
			case 'social':
				return miunoApi('notes/hybrid-timeline', { limit }, undefined, signal);
			case 'global':
				return miunoApi('notes/global-timeline', { limit }, undefined, signal);
			default:
				return miunoApi('notes/timeline', { limit }, undefined, signal);
		}
	})();
	const list = (Array.isArray(notes) ? notes : []) as unknown as MiunoNote[];
	const candidates: NoteImageCandidate[] = [];
	for (const note of list) {
		collectNoteImages(note, candidates);
	}
	const images = await loadNoteImages(candidates, signal);
	return {
		content: JSON.stringify({
			timeline: kind,
			notes: list.map((note) => summarizeNote(note)),
		}),
		images,
	};
};

const readNote = async (input: Record<string, unknown>, signal: AbortSignal) => {
	const noteId = typeof input.noteId === 'string' ? input.noteId.trim() : '';
	if (!noteId) {
		return toolError('noteId 不能为空');
	}
	const note = (await miunoApi('notes/show', { noteId }, undefined, signal)) as unknown as MiunoNote;
	const candidates: NoteImageCandidate[] = [];
	if (isRecord(note)) {
		collectNoteImages(note, candidates);
	}
	const images = await loadNoteImages(candidates, signal);
	return {
		content: JSON.stringify(summarizeNote(note)),
		images,
	};
};

const readNotifications = async (input: Record<string, unknown>, signal: AbortSignal) => {
	const rawLimit = typeof input.limit === 'number' ? input.limit : DEFAULT_LIMIT;
	if (!Number.isFinite(rawLimit)) {
		return toolError('limit 必须是数字');
	}
	const limit = Math.min(MAX_LIMIT, Math.max(1, Math.floor(rawLimit)));
	let includeTypes: string[] | undefined;
	if (input.types !== undefined) {
		if (
			!Array.isArray(input.types) ||
			input.types.length === 0 ||
			input.types.some(
				(type) =>
					typeof type !== 'string' ||
					!(NOTIFICATION_TYPES as readonly string[]).includes(type),
			)
		) {
			return toolError(
				`types 必须是由以下通知类型组成的非空数组：${NOTIFICATION_TYPES.join('、')}`,
			);
		}
		includeTypes = [...new Set(input.types as string[])];
	}
	const notifications = (await miunoApi('i/notifications', {
		limit,
		markAsRead: false,
		...(includeTypes ? { includeTypes } : {}),
	}, undefined, signal)) as unknown as MiunoNotification[];
	const list = Array.isArray(notifications) ? notifications : [];
	return {
		content: JSON.stringify({
			notifications: list.map((notification) => summarizeNotification(notification)),
		}),
	};
};

const EMOJI_DEFAULT_LIMIT = 60;
const EMOJI_MAX_LIMIT = 200;

type MiunoEmoji = {
	name?: string
	aliases?: string[]
	category?: string | null
	url?: string
};

const readEmojis = async (input: Record<string, unknown>, signal: AbortSignal) => {
	const rawLimit = typeof input.limit === 'number' ? input.limit : EMOJI_DEFAULT_LIMIT;
	if (!Number.isFinite(rawLimit)) {
		return toolError('limit 必须是数字');
	}
	const limit = Math.min(EMOJI_MAX_LIMIT, Math.max(1, Math.floor(rawLimit)));
	const query = typeof input.query === 'string' ? input.query.trim().toLowerCase() : '';
	const response = (await miunoApi('emojis', {}, undefined, signal)) as unknown as { emojis?: MiunoEmoji[] };
	const all = Array.isArray(response?.emojis) ? response.emojis : [];
	const matched = query
		? all.filter((emoji) => {
			const fields = [emoji.name ?? '', emoji.category ?? '', ...(emoji.aliases ?? [])];
			return fields.some((field) => field.toLowerCase().includes(query));
		})
		: all;
	return {
		content: JSON.stringify({
			total: all.length,
			matched: matched.length,
			emojis: matched.slice(0, limit).map((emoji) => ({
				name: emoji.name ?? '',
				...(emoji.aliases?.length ? { aliases: emoji.aliases } : {}),
				...(emoji.category ? { category: emoji.category } : {}),
				...(emoji.url ? { url: emoji.url } : {}),
			})),
			hint: '在回复中写 :name: 即可显示对应的自定义表情。',
		}),
	};
};

export const executeMiunoTool = async (
	name: string,
	input: unknown,
	signal: AbortSignal,
): Promise<{ content: string; images?: ToolResultImage[]; isError?: boolean }> => {
	const args = isRecord(input) ? input : {};
	try {
		switch (name) {
			case 'miuno_get_timeline':
				return await readTimeline(args, signal);
			case 'miuno_get_note':
				return await readNote(args, signal);
			case 'miuno_get_notifications':
				return await readNotifications(args, signal);
			case 'miuno_get_setting':
				return readSetting(args);
			case 'miuno_set_setting':
				return writeSetting(args);
			case 'miuno_get_emojis':
				return await readEmojis(args, signal);
			default:
				return toolError(`未知工具：${name}`);
		}
	} catch (error) {
		signal.throwIfAborted();
		return toolError(`Miuno API 调用失败：${describeApiError(error)}`);
	}
};
