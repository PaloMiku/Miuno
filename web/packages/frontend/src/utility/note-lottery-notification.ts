/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type NoteLotteryNotificationKind = 'winner' | 'cancelled';

export interface NoteLotteryNotification {
	kind: NoteLotteryNotificationKind;
	lotteryId: string;
}

export function parseNoteLotteryNotification(header: string, body: string): NoteLotteryNotification | null {
	let kind: NoteLotteryNotificationKind;
	switch (header) {
		case 'You won a note lottery':
			kind = 'winner';
			break;
		case 'A note lottery was cancelled':
			kind = 'cancelled';
			break;
		default:
			return null;
	}

	const match = /^\[View lottery\]\(\/lotteries\/([a-z0-9]+)\)$/i.exec(body);
	if (!match) return null;

	return { kind, lotteryId: match[1] };
}
