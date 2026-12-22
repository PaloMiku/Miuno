/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { getProvider } from '../../services/providers/index.js';
import { startRecording } from '../../services/speech/recorder.js';
import { useSettings } from '../../services/settings.js';
import { getCredential } from '../../services/credential.js';
import { showToast } from '../base/toastState.js';
import type { Recording } from '../../services/speech/recorder.js';
import type { TranslationMessage } from '../../i18n/index.js';

export type VoiceInputStatus = 'idle' | 'recording' | 'transcribing';

/**
 * 录音依赖 getUserMedia，只在安全上下文可用（HTTPS、localhost、file://）。
 * 普通 HTTP 页面上直接禁用入口，避免点击后必然失败。
 */
const AVAILABLE = typeof window === 'undefined' || window.isSecureContext;

const describeRecordingError = (error: unknown): TranslationMessage => {
	if (error instanceof DOMException) {
		if (error.name === 'NotAllowedError' || error.name === 'SecurityError') {
			return { key: 'voiceInputPermissionDenied' };
		}
		if (error.name === 'NotFoundError') {
			return { key: 'voiceInputNoDevice' };
		}
	}
	return { key: 'voiceInputFailed' };
};

export type VoiceInputOptions = {
	/** 提示消息默认使用助手内轻提示；其他页面可传入自己的提示方式 */
	notify?: (message: TranslationMessage) => void
};

/**
 * 语音输入（oneshot）：点击开始录音，再次点击结束并转写，结果交给 onText 填入输入框。
 * 转写中再次点击取消。录满 120 秒自动结束。
 */
export const useVoiceInput = (onText: (text: string) => void, options: VoiceInputOptions = {}) => {
	const notify = options.notify ?? showToast;
	const supported = useSettings((state) =>
		state.voiceInputEnabled && getProvider(state.aiProvider).speech !== undefined,
	);
	const available = computed(() => AVAILABLE && supported.value);
	const status = ref<VoiceInputStatus>('idle');
	/** 本次录音已录秒数，只在录音中递增 */
	const seconds = ref(0);
	let recording: Recording | null = null;
	let controller: AbortController | null = null;
	let operation = 0;
	let onTextHandler = onText;

	const cancelOperation = () => {
		operation++;
		recording?.cancel();
		recording = null;
		controller?.abort();
		controller = null;
	};

	const cancel = () => {
		cancelOperation();
		status.value = 'idle';
	};

	const finish = async () => {
		const current = recording;
		if (!current) {
			// 仍在等待麦克风授权时也允许取消；迟到的录音对象会立即释放。
			cancel();
			return;
		}
		const op = operation;
		recording = null;
		let localController: AbortController | null = null;
		try {
			let audio: Blob | null;
			try {
				audio = await current.stop();
			} finally {
				current.cancel();
			}
			if (operation !== op || !audio) {
				return;
			}
			localController = new AbortController();
			controller = localController;
			status.value = 'transcribing';
			const credential = getCredential();
			const speech = getProvider().speech;
			if (!credential || !speech) {
				notify({ key: 'voiceInputFailed' });
				return;
			}
			const text = await speech.transcribe(credential, audio, localController.signal);
			if (localController.signal.aborted || operation !== op) {
				return;
			}
			if (text.trim()) {
				onTextHandler(text.trim());
			} else {
				notify({ key: 'voiceInputEmpty' });
			}
		} catch {
			if (operation === op && !localController?.signal.aborted) {
				notify({ key: 'voiceInputFailed' });
			}
		} finally {
			if (operation === op) {
				controller = null;
				status.value = 'idle';
			}
		}
	};

	const toggle = async () => {
		if (!available.value) {
			return;
		}
		if (status.value === 'recording') {
			await finish();
			return;
		}
		if (status.value === 'transcribing') {
			cancel();
			return;
		}
		const op = ++operation;
		status.value = 'recording';
		try {
			const next = await startRecording(() => {
				if (operation === op) {
					notify({ key: 'voiceInputLimitReached' });
					void finish();
				}
			});
			if (operation !== op) {
				next.cancel();
				return;
			}
			recording = next;
		} catch (error) {
			if (operation === op) {
				status.value = 'idle';
				notify(describeRecordingError(error));
			}
		}
	};

	watch(supported, (value) => {
		if (!value) {
			cancel();
		}
	});

	watch(
		status,
		(current, _previous, onCleanup) => {
			if (current !== 'recording') {
				return;
			}
			const startedAt = Date.now();
			seconds.value = 0;
			// 半秒刷新一次，让显示的秒数与实际录音时长保持一致
			const timer = window.setInterval(() => {
				seconds.value = Math.floor((Date.now() - startedAt) / 1000);
			}, 500);
			onCleanup(() => window.clearInterval(timer));
		},
		{ immediate: true },
	);

	onBeforeUnmount(cancelOperation);

	/** 当前录音的频谱分析节点，未录音时为 null */
	const getAnalyser = () => recording?.analyser ?? null;

	return {
		status,
		seconds,
		getAnalyser,
		toggle,
		cancel,
		available,
		supported,
		setOnText: (handler: (text: string) => void) => (onTextHandler = handler),
	};
};
