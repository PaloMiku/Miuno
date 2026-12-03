/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, toRef } from 'vue';
import * as Misskey from 'misskey-js';
import { useUploader } from '@/composables/use-uploader.js';
import { globalEvents } from '@/events.js';
import type { ComposerSession } from './session.js';
import {
	addMediaFiles,
	completeMediaUpload,
	detachMediaFile,
	getMediaFileIds,
	isWithinMediaFileLimit,
	replaceMediaFiles,
	setMediaFileComment,
	setMediaFileName,
	setMediaFileSensitive,
} from './media.js';
import { deleteDriveFile, updateDriveFile } from './media-infrastructure.js';

export function useComposerMedia(session: ComposerSession, options: { mock?: boolean } = {}) {
	const uploader = useUploader({ multiple: true });
	const files = toRef(session.state, 'files');

	uploader.events.on('itemUploaded', ({ item }) => {
		completeMediaUpload(session.state, item.uploaded, () => uploader.removeItem(item));
	});
	const canPost = computed(() => isWithinMediaFileLimit(session.state) &&
		!uploader.uploading.value &&
		(uploader.items.value.length === 0 || uploader.readyForUpload.value));

	return {
		files,
		uploader,
		canPost,
		addLocalFiles: (files: File[]) => uploader.addFiles(files),
		addDriveFiles: (files: Misskey.entities.DriveFile[]) => addMediaFiles(session.state, files),
		replaceFiles: (files: Misskey.entities.DriveFile[]) => replaceMediaFiles(session.state, files),
		detachFile: (id: Misskey.entities.DriveFile['id']) => detachMediaFile(session.state, id),
		getFileIds: () => getMediaFileIds(session.state),
		updateSensitive: async (file: Misskey.entities.DriveFile, isSensitive: boolean) => {
			if (!options.mock) await updateDriveFile(file.id, { isSensitive });
			setMediaFileSensitive(session.state, file.id, isSensitive);
		},
		updateName: async (file: Misskey.entities.DriveFile, name: Misskey.entities.DriveFile['name']) => {
			if (!options.mock) await updateDriveFile(file.id, { name });
			setMediaFileName(session.state, file.id, name);
		},
		updateComment: async (file: Misskey.entities.DriveFile, comment: Misskey.entities.DriveFile['comment']) => {
			if (!options.mock) await updateDriveFile(file.id, { comment });
			setMediaFileComment(session.state, file.id, comment);
		},
		deleteFile: async (file: Misskey.entities.DriveFile) => {
			if (options.mock) return;
			await deleteDriveFile(file.id);
			globalEvents.emit('driveFilesDeleted', [file]);
		},
		upload: () => uploader.upload(),
		reset: () => uploader.reset(),
	};
}
