/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';

export type ComposerMediaState = {
	files: Misskey.entities.DriveFile[];
};

export function addMediaFiles(state: ComposerMediaState, files: Misskey.entities.DriveFile[]): void {
	state.files.push(...files);
}

export function completeMediaUpload(
	state: ComposerMediaState,
	file: Misskey.entities.DriveFile | null,
	removeFromQueue: () => void,
): void {
	if (file == null) return;
	addMediaFiles(state, [file]);
	removeFromQueue();
}

export function replaceMediaFiles(state: ComposerMediaState, files: Misskey.entities.DriveFile[]): void {
	state.files = [...files];
}

export function detachMediaFile(state: ComposerMediaState, id: Misskey.entities.DriveFile['id']): void {
	state.files = state.files.filter(file => file.id !== id);
}

export function setMediaFileSensitive(state: ComposerMediaState, id: Misskey.entities.DriveFile['id'], isSensitive: boolean): boolean {
	const file = state.files.find(file => file.id === id);
	if (file == null) return false;

	file.isSensitive = isSensitive;
	return true;
}

export function setMediaFileName(state: ComposerMediaState, id: Misskey.entities.DriveFile['id'], name: Misskey.entities.DriveFile['name']): boolean {
	const file = state.files.find(file => file.id === id);
	if (file == null) return false;

	file.name = name;
	return true;
}

export function setMediaFileComment(state: ComposerMediaState, id: Misskey.entities.DriveFile['id'], comment: Misskey.entities.DriveFile['comment']): boolean {
	const file = state.files.find(file => file.id === id);
	if (file == null) return false;

	file.comment = comment;
	return true;
}

export function getMediaFileIds(state: ComposerMediaState): Misskey.entities.DriveFile['id'][] {
	return state.files.map(file => file.id);
}

export function isWithinMediaFileLimit(state: ComposerMediaState): boolean {
	return state.files.length <= 16;
}
