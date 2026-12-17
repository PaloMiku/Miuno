/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as Misskey from 'misskey-js';
import { url } from '@@/js/config.js';
import { MIUNO_API_BASE, operations } from '../../../../../sdk/typescript/src/miuno.js';
import type { UploaderFeatures } from '@/composables/use-uploader.js';
import * as os from '@/os.js';
import { misskeyApi, miunoApi } from '@/utility/misskey-api.js';
import { useStream } from '@/stream.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
import { $i } from '@/i.js';
import { instance } from '@/instance.js';
import { globalEvents } from '@/events.js';
import { getProxiedImageUrl } from '@/utility/media-proxy.js';
import { genId } from '@/utility/id.js';

type UploadReturnType = {
	filePromise: Promise<Misskey.entities.DriveFile>;
	abort: () => void;
};

export class UploadAbortedError extends Error {
	constructor() {
		super('Upload aborted');
	}
}

type UploadApiError = {
	code?: string;
	message?: string;
	id?: string;
	status?: number;
};

const CHUNKED_UPLOAD_MIN_SIZE = 8 * 1024 * 1024;
const UPLOAD_PART_ATTEMPTS = 3;

function apiUrl(path: string): string {
	return `${url.replace(/\/+$/, '')}${MIUNO_API_BASE}${path}`;
}

function showUploadError(error: UploadApiError): void {
	if (error.status === 413) {
		os.alert({
			type: 'error',
			title: i18n.ts.failedToUpload,
			text: i18n.ts.cannotUploadBecauseExceedsFileSizeLimit,
		});
	} else if (error.id === 'bec5bd69-fba3-43c9-b4fb-2894b66ad5d2') {
		os.alert({
			type: 'error',
			title: i18n.ts.failedToUpload,
			text: i18n.ts.cannotUploadBecauseInappropriate,
		});
	} else if (error.id === 'd08dbc37-a6a9-463a-8c47-96c32ab5f064') {
		os.alert({
			type: 'error',
			title: i18n.ts.failedToUpload,
			text: i18n.ts.cannotUploadBecauseNoFreeSpace,
		});
	} else if (error.id === '4becd248-7f2c-48c4-a9f0-75edc4f9a1ea') {
		os.alert({
			type: 'error',
			title: i18n.ts.failedToUpload,
			text: i18n.ts.cannotUploadBecauseUnallowedFileType,
		});
	} else {
		os.alert({
			type: 'error',
			title: i18n.ts.failedToUpload,
			text: `${error.message}\n${error.code}\n${error.id}`,
		});
	}
}

function parseUploadError(xhr: XMLHttpRequest): UploadApiError {
	let answer: unknown;
	try {
		answer = xhr.responseText === '' ? undefined : JSON.parse(xhr.responseText);
	} catch {
		answer = undefined;
	}
	const rawError = typeof answer === 'object' && answer != null && 'error' in answer
		? (answer as { error?: unknown }).error
		: undefined;
	if (typeof rawError === 'object' && rawError != null) {
		const error = rawError as Record<string, unknown>;
		return {
			code: typeof error.code === 'string' ? error.code : undefined,
			message: typeof error.message === 'string' ? error.message : undefined,
			id: typeof error.id === 'string' ? error.id : undefined,
			status: xhr.status,
		};
	}
	return {
		message: xhr.status === 0 ? 'Network error' : `Upload request failed with HTTP ${xhr.status}`,
		status: xhr.status,
	};
}

function isRetryableUploadError(error: unknown): boolean {
	if (typeof error !== 'object' || error == null || !('status' in error)) return false;
	const status = (error as { status?: unknown }).status;
	return typeof status === 'number' && (status === 0 || status === 429 || status >= 500);
}

function waitForUploadRetry(ms: number, signal: AbortSignal): Promise<void> {
	return new Promise((resolve, reject) => {
		if (signal.aborted) {
			reject(new UploadAbortedError());
			return;
		}
		const onAbort = () => {
			window.clearTimeout(timer);
			reject(new UploadAbortedError());
		};
		const timer = window.setTimeout(() => {
			signal.removeEventListener('abort', onAbort);
			resolve();
		}, ms);
		signal.addEventListener('abort', onAbort, { once: true });
	});
}

function uploadDrivePart(
	uploadId: string,
	partNumber: number,
	part: Blob,
	signal: AbortSignal,
	onProgress: (loaded: number) => void,
): Promise<void> {
	return new Promise((resolve, reject) => {
		if (signal.aborted) {
			reject(new UploadAbortedError());
			return;
		}
		const xhr = new XMLHttpRequest();
		let settled = false;
		const finish = (callback: () => void) => {
			if (settled) return;
			settled = true;
			signal.removeEventListener('abort', abort);
			callback();
		};
		const abort = () => {
			xhr.abort();
			finish(() => reject(new UploadAbortedError()));
		};
		signal.addEventListener('abort', abort, { once: true });
		const operation = operations['drive/uploads/part'];
		const path = operation.path
			.replace('{uploadId}', encodeURIComponent(uploadId))
			.replace('{partNumber}', String(partNumber));
		xhr.open(operation.method, apiUrl(path), true);
		xhr.setRequestHeader('Authorization', `Bearer ${$i?.token}`);
		xhr.onload = () => {
			if (xhr.status >= 200 && xhr.status < 300) {
				finish(resolve);
				return;
			}
			const error = parseUploadError(xhr);
			finish(() => reject(error));
		};
		xhr.onerror = () => finish(() => reject({ message: 'Network error', status: 0 }));
		xhr.onabort = () => finish(() => reject(new UploadAbortedError()));
		xhr.upload.onprogress = ev => {
			if (ev.lengthComputable) onProgress(ev.loaded);
		};
		const formData = new FormData();
		formData.append('file', part);
		xhr.send(formData);
	});
}

async function uploadDrivePartWithRetry(
	uploadId: string,
	partNumber: number,
	part: Blob,
	signal: AbortSignal,
	onProgress: (loaded: number) => void,
): Promise<void> {
	for (let attempt = 1; ; attempt++) {
		try {
			await uploadDrivePart(uploadId, partNumber, part, signal, onProgress);
			return;
		} catch (error) {
			if (signal.aborted || error instanceof UploadAbortedError || attempt >= UPLOAD_PART_ATTEMPTS || !isRetryableUploadError(error)) {
				throw error;
			}
			await waitForUploadRetry(attempt * 500, signal);
		}
	}
}

async function uploadFileInParts(
	file: File | Blob,
	options: {
		name?: string;
		folderId?: string | null;
		isSensitive?: boolean;
		caption?: string | null;
		onProgress?: (ctx: { total: number; loaded: number; }) => void;
	},
	signal: AbortSignal,
): Promise<Misskey.entities.DriveFile> {
	let uploadId: string | undefined;
	let completed = false;
	try {
		const created = await miunoApi('drive/uploads/create', {
			size: file.size,
			name: options.name ?? (file instanceof File ? file.name : 'untitled'),
			isSensitive: options.isSensitive ?? false,
			...(options.folderId ? { folderId: options.folderId } : {}),
			...(options.caption != null ? { comment: options.caption } : {}),
		}, undefined, signal);
		uploadId = created.uploadId;
		if (uploadId == null) throw new Error('the upload session has no id');
		const partSize = created.partSize;
		const totalParts = created.totalParts;
		if (partSize == null || partSize <= 0 || totalParts == null || totalParts <= 0) {
			throw new Error('the upload session has invalid part information');
		}
		const uploadedParts = new Set<number>();
		for (const part of created.parts ?? []) {
			if (part.number != null) uploadedParts.add(part.number);
		}
		let uploadedBytes = 0;
		options.onProgress?.({ total: file.size, loaded: 0 });
		for (let partNumber = 0; partNumber < totalParts; partNumber++) {
			if (signal.aborted) throw new UploadAbortedError();
			const start = partNumber * partSize;
			const end = Math.min(file.size, start + partSize);
			const partLength = end - start;
			if (uploadedParts.has(partNumber)) {
				uploadedBytes += partLength;
			} else {
				await uploadDrivePartWithRetry(uploadId, partNumber, file.slice(start, end), signal, loaded => {
					options.onProgress?.({
						total: file.size,
						loaded: uploadedBytes + Math.min(loaded, partLength),
					});
				});
				uploadedBytes += partLength;
			}
			options.onProgress?.({ total: file.size, loaded: uploadedBytes });
		}
		const driveFile = await miunoApi('drive/uploads/complete', { uploadId }, undefined, signal) as Misskey.entities.DriveFile;
		completed = true;
		globalEvents.emit('driveFileCreated', driveFile);
		return driveFile;
	} catch (error) {
		if (uploadId != null && !completed) {
			void miunoApi('drive/uploads/cancel', { uploadId }).catch(() => {});
		}
		throw error;
	}
}

export function uploadFile(file: File | Blob, options: {
	name?: string;
	folderId?: string | null;
	isSensitive?: boolean;
	caption?: string | null;
	onProgress?: (ctx: { total: number; loaded: number; }) => void;
} = {}): UploadReturnType {
	const xhr = new XMLHttpRequest();
	const abortController = new AbortController();
	const { signal } = abortController;

	const filePromise = new Promise<Misskey.entities.DriveFile>((resolve, reject) => {
		if ($i == null) return reject();

		// こっち側で検出するMIME typeとサーバーで検出するMIME typeは異なる場合があるため、こっち側ではやらないことにする
		// https://github.com/misskey-dev/misskey/issues/16091
		//const allowedMimeTypes = $i.policies.uploadableFileTypes;
		//const isAllowedMimeType = allowedMimeTypes.some(mimeType => {
		//	if (mimeType === '*' || mimeType === '*/*') return true;
		//	if (mimeType.endsWith('/*')) return file.type.startsWith(mimeType.slice(0, -1));
		//	return file.type === mimeType;
		//});
		//if (!isAllowedMimeType) {
		//	os.alert({
		//		type: 'error',
		//		title: i18n.ts.failedToUpload,
		//		text: i18n.ts.cannotUploadBecauseUnallowedFileType,
		//	});
		//	return reject();
		//}

		if ((file.size > instance.maxFileSize) || (file.size > ($i.policies.maxFileSizeMb * 1024 * 1024))) {
			os.alert({
				type: 'error',
				title: i18n.ts.failedToUpload,
				text: i18n.ts.cannotUploadBecauseExceedsFileSizeLimit,
			});
			return reject();
		}

		signal.addEventListener('abort', () => {
			reject(new UploadAbortedError());
		}, { once: true });

		if (file.size > CHUNKED_UPLOAD_MIN_SIZE) {
			uploadFileInParts(file, options, signal).then(resolve, error => {
				if (error instanceof UploadAbortedError || signal.aborted) {
					reject(new UploadAbortedError());
					return;
				}
				showUploadError(error as UploadApiError);
				reject(error);
			});
			return;
		}

		signal.addEventListener('abort', () => {
			xhr.abort();
		}, { once: true });

		const operation = operations['drive/files/create'];
		xhr.open(operation.method, apiUrl(operation.path), true);
		xhr.setRequestHeader('Authorization', `Bearer ${$i.token}`);
		xhr.onload = ((ev: ProgressEvent<XMLHttpRequest>) => {
			if (xhr.status !== 200 || ev.target == null || ev.target.response == null) {
				if (xhr.status === 413) {
					showUploadError({ status: 413 });
				} else if (ev.target?.response) {
					showUploadError(parseUploadError(xhr));
				} else {
					os.alert({
						type: 'error',
						title: 'Failed to upload',
						text: `${JSON.stringify(ev.target?.response)}, ${JSON.stringify(xhr.response)}`,
					});
				}

				reject();
				return;
			}

			const driveFile = JSON.parse(ev.target.response);
			globalEvents.emit('driveFileCreated', driveFile);
			resolve(driveFile);
		}) as (ev: ProgressEvent<EventTarget>) => void;

		if (options.onProgress) {
			xhr.upload.onprogress = ev => {
				if (ev.lengthComputable && options.onProgress != null) {
					options.onProgress({
						total: ev.total,
						loaded: ev.loaded,
					});
				}
			};
		}

		const formData = new FormData();
		formData.append('force', 'true');
		formData.append('file', file);
		formData.append('name', options.name ?? (file instanceof File ? file.name : 'untitled'));
		formData.append('isSensitive', options.isSensitive ? 'true' : 'false');
		if (options.caption != null) formData.append('comment', options.caption);
		if (options.folderId) formData.append('folderId', options.folderId);

		xhr.send(formData);
	});

	const abort = () => {
		abortController.abort();
	};

	return { filePromise, abort };
}

export function chooseFileFromPcAndUpload(
	options: {
		multiple?: boolean;
		features?: UploaderFeatures;
		folderId?: string | null;
	} = {},
): Promise<Misskey.entities.DriveFile[]> {
	return new Promise((res, rej) => {
		os.chooseFileFromPc({ multiple: options.multiple }).then(files => {
			if (files.length === 0) return;
			os.launchUploader(files, {
				folderId: options.folderId,
				features: options.features,
			}).then(driveFiles => {
				res(driveFiles);
			});
		});
	});
}

export function chooseDriveFile(options: {
	multiple?: boolean;
	excludeSensitive?: boolean;
} = {}): Promise<Misskey.entities.DriveFile[]> {
	return new Promise((resolve, rej) => {
		let dispose: () => void;
		os.popupAsyncWithDialog(import('@/components/MkDriveFileSelectDialog.vue').then(x => x.default), {
			multiple: options.multiple ?? false,
			excludeSensitive: options.excludeSensitive ?? false,
		}, {
			done: files => {
				if (files) {
					resolve(files);
				}
			},
			closed: () => dispose(),
		}).then((d) => dispose = d.dispose, rej);
	});
}

export function chooseFileFromUrl(): Promise<Misskey.entities.DriveFile> {
	return new Promise((res, rej) => {
		os.inputText({
			title: i18n.ts.uploadFromUrl,
			type: 'url',
			placeholder: i18n.ts.uploadFromUrlDescription,
		}).then(({ canceled, result: url }) => {
			if (canceled || url == null) return;

			const marker = genId();

			// TODO: no websocketモード対応
			const connection = useStream().useChannel('main');
			connection.on('urlUploadFinished', urlResponse => {
				if (urlResponse.marker === marker) {
					res(urlResponse.file);
					connection.dispose();
				}
			});

			misskeyApi('drive/files/upload-from-url', {
				url: url,
				folderId: prefer.s.uploadFolder,
				marker,
			});

			os.alert({
				title: i18n.ts.uploadFromUrlRequested,
				text: i18n.ts.uploadFromUrlMayTakeTime,
			});
		});
	});
}

function select(anchorElement: HTMLElement | EventTarget | null, label: string | null, multiple: boolean, features?: UploaderFeatures): Promise<Misskey.entities.DriveFile[]> {
	return new Promise((res, rej) => {
		os.popupMenu([label ? {
			text: label,
			type: 'label',
		} : null, {
			text: i18n.ts.upload,
			icon: 'ti ti-upload',
			action: () => chooseFileFromPcAndUpload({ multiple, features }).then(files => res(files)),
		}, {
			text: i18n.ts.fromDrive,
			icon: 'ti ti-cloud',
			action: () => chooseDriveFile({ multiple }).then(files => res(files)),
		}, {
			text: i18n.ts.fromUrl,
			icon: 'ti ti-link',
			action: () => chooseFileFromUrl().then(file => res([file])),
		}], anchorElement);
	});
}

type SelectFileOptions<M extends boolean> = {
	anchorElement: HTMLElement | EventTarget | null;
	multiple: M;
	label?: string | null;
	features?: UploaderFeatures;
};

export async function selectFile<
	M extends boolean,
	MR extends M extends true ? Misskey.entities.DriveFile[] : Misskey.entities.DriveFile,
>(opts: SelectFileOptions<M>): Promise<MR> {
	const files = await select(opts.anchorElement, opts.label ?? null, opts.multiple ?? false, opts.features);
	return opts.multiple ? (files as MR) : (files[0]! as MR);
}

export async function createCroppedImageDriveFileFromImageDriveFile(imageDriveFile: Misskey.entities.DriveFile, options: {
	aspectRatio: number | null;
}): Promise<Misskey.entities.DriveFile> {
	return new Promise((resolve, reject) => {
		const imgUrl = getProxiedImageUrl(imageDriveFile.url, undefined, true);
		const image = new Image();
		image.src = imgUrl;
		image.onload = () => {
			const canvas = window.document.createElement('canvas');
			const ctx = canvas.getContext('2d')!;
			canvas.width = image.width;
			canvas.height = image.height;
			ctx.drawImage(image, 0, 0);
			canvas.toBlob(blob => {
				if (blob == null) {
					reject();
					return;
				}

				os.cropImageFile(blob, {
					aspectRatio: options.aspectRatio,
				}).then(croppedImageFile => {
					const { filePromise } = uploadFile(croppedImageFile, {
						name: imageDriveFile.name,
						folderId: imageDriveFile.folderId,
					});

					filePromise.then(driveFile => {
						resolve(driveFile);
					});
				});
			});
		};
	});
}

export async function selectDriveFolder(initialFolder: Misskey.entities.DriveFolder['id'] | null): Promise<{
	canceled: false;
	folders: (Misskey.entities.DriveFolder | null)[];
} | {
	canceled: true;
	folders: undefined;
}> {
	return new Promise((resolve, reject) => {
		let dispose: () => void;
		os.popupAsyncWithDialog(import('@/components/MkDriveFolderSelectDialog.vue').then(x => x.default), {
			initialFolder,
		}, {
			done: folders => {
				resolve(folders == null ? {
					canceled: true,
					folders: undefined,
				} : {
					canceled: false,
					folders,
				});
			},
			closed: () => dispose(),
		}).then(d => dispose = d.dispose, reject);
	});
}
