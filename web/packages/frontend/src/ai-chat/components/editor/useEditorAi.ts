/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, nextTick, onBeforeUnmount, ref } from 'vue';
import * as os from '@/os.js';
import { translate } from '../../i18n/index.js';
import { classifyApiError } from '../../services/providers/errors.js';
import { hasCredential } from '../../services/credential.js';
import { EditorAiError, runEditorAi } from '../../services/editorAi.js';
import { useVoiceInput } from '../chatInput/useVoiceInput.js';
import type { TranslationMessage } from '../../i18n/index.js';
import type { EditorAiAction } from '../../services/editorAi.js';
import type { MenuItem } from '@/types/menu.js';

export type EditorTarget = {
	getText: () => string
	getSelection: () => { start: number; end: number }
	replaceRange: (range: { start: number; end: number }, value: string) => void
	focus: () => void
};

const notify = (message: TranslationMessage | string) => {
	os.toast(typeof message === 'string' ? message : translate(message.key, message.params));
};

const describeError = (error: unknown): string => {
	if (error instanceof EditorAiError) {
		if (error.kind === 'noKey') return translate('editorAiNoApiKey');
		if (error.kind === 'noModel') return translate('assistantNoModel');
		if (error.kind === 'refused') return translate('editorAiRefused');
		return translate('editorAiFailed');
	}
	switch (classifyApiError(error)) {
		case 'unauthorized':
			return translate('replyInvalidApiKey');
		case 'insufficientBalance':
			return translate('replyInsufficientBalance');
		case 'rateLimited':
			return translate('replyRateLimited');
		case 'serverBusy':
			return translate('completionServerBusyToast');
		case 'network':
			return translate('commonNetworkErrorToast');
		default:
			return translate('editorAiFailed');
	}
};

export const useEditorAi = (getEditor: () => EditorTarget | null) => {
	const busy = ref(false);
	let controller: AbortController | null = null;

	const insertVoiceText = (text: string) => {
		const editor = getEditor();
		if (!editor) return;
		editor.replaceRange(editor.getSelection(), text);
		editor.focus();
	};
	const voice = useVoiceInput(insertVoiceText, { notify });

	const applyAction = async (action: EditorAiAction) => {
		const editor = getEditor();
		if (!editor || busy.value) return;
		const text = editor.getText();
		const selection = editor.getSelection();
		const range = selection.start !== selection.end
			? selection
			: { start: 0, end: text.length };
		const raw = text.slice(range.start, range.end);
		const content = raw.trim();
		if (!content) {
			notify({ key: 'editorAiEmptyText' });
			return;
		}
		if (!hasCredential()) {
			notify({ key: 'editorAiNoApiKey' });
			return;
		}

		const leading = raw.match(/^\s*/)?.[0] ?? '';
		const trailing = raw.match(/\s*$/)?.[0] ?? '';
		busy.value = true;
		const currentController = new AbortController();
		controller = currentController;
		const closeWaiting = os.waiting({ text: translate('editorAiProcessing') });
		await nextTick();
		let errorText: string | null = null;
		try {
			const result = await runEditorAi(action, content, currentController.signal);
			const target = getEditor();
			if (target) {
				target.replaceRange(range, leading + result + trailing);
				target.focus();
			}
		} catch (error) {
			if (!currentController.signal.aborted) {
				errorText = describeError(error);
			}
		} finally {
			if (controller === currentController) {
				controller = null;
			}
			busy.value = false;
			closeWaiting();
		}
		if (errorText) {
			os.toast(errorText);
		}
	};

	const openMenu = (ev: PointerEvent) => {
		if (voice.status.value === 'recording' || voice.status.value === 'transcribing') {
			void voice.toggle();
			return;
		}
		const anchor = (ev.currentTarget ?? ev.target) as HTMLElement | null;
		const menu: MenuItem[] = [];
		if (voice.supported.value) {
			menu.push(
				{
					type: 'button',
					text: translate('voiceInput'),
					icon: 'ti ti-activity',
					action: () => {
						if (!voice.available.value) {
							os.toast(translate('voiceInputRequiresHttps'));
							return;
						}
						void voice.toggle();
					},
				},
				{ type: 'divider' },
			);
		}
		menu.push(
			{
				type: 'button',
				text: translate('editorAiMfm'),
				icon: 'ti ti-palette',
				action: () => {
					void applyAction('mfm');
				},
			},
			{
				type: 'button',
				text: translate('editorAiShorten'),
				icon: 'ti ti-minimize',
				action: () => {
					void applyAction('shorten');
				},
			},
			{
				type: 'button',
				text: translate('editorAiExpand'),
				icon: 'ti ti-maximize',
				action: () => {
					void applyAction('expand');
				},
			},
		);
		void os.popupMenu(menu, anchor);
	};

	const hint = computed(() => {
		if (voice.status.value === 'recording') return translate('voiceInputStop');
		if (voice.status.value === 'transcribing') return translate('voiceInputCancel');
		return translate('editorAi');
	});

	onBeforeUnmount(() => {
		controller?.abort();
		controller = null;
	});

	return {
		status: voice.status,
		seconds: voice.seconds,
		hint,
		openMenu,
	};
};
