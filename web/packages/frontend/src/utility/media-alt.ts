/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */
import type * as Misskey from 'misskey-js';

export function requiresAltText(file: Pick<Misskey.entities.DriveFile, 'type'>): boolean {
	return file.type.startsWith('image/') || file.type.startsWith('video/');
}

export function isAltTextMissing(file: Pick<Misskey.entities.DriveFile, 'type' | 'comment'>): boolean {
	return requiresAltText(file) && (file.comment == null || file.comment.trim() === '');
}
