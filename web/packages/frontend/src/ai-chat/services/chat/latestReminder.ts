/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { formatDate } from '../../utils/format.js';
import { getLocale, translate } from '../../i18n/index.js';

/** 模型约定的五项信息（位置字段留空）；日期与星期使用浏览器本地时区，避免 UTC 日期跨日。 */
export const createLatestReminder = (now = new Date()): string => {
	return [
		formatDate(now),
		new Intl.DateTimeFormat(getLocale(), { weekday: 'long' }).format(now),
		'',
		'Web',
		translate('latestReminderLanguage'),
	].join(',');
};
