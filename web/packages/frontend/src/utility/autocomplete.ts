/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { nextTick, ref, defineAsyncComponent } from 'vue';
import getCaretCoordinates from 'textarea-caret';
import { toASCII } from 'punycode.js';
import type { Ref } from 'vue';
import { applyAutocompleteCompletion } from '@/composer/text.js';
import { createTextareaAdapter } from '@/composer/textarea-adapter.js';
import { getAutocompleteTrigger } from '@/composer/autocomplete.js';
import type { CompleteInfo, SuggestionType } from '@/composer/autocomplete.js';
import { popup } from '@/os.js';

export type { SuggestionType } from '@/composer/autocomplete.js';

type CompleteProps<T extends keyof CompleteInfo> = {
	type: T;
	value: CompleteInfo[T]['payload'];
};

function isCompleteType<T extends keyof CompleteInfo>(expectedType: T, props: CompleteProps<keyof CompleteInfo>): props is CompleteProps<T> {
	return props.type === expectedType;
}

type InputAdapter = ReturnType<typeof createTextareaAdapter>;
type ComposerInput = {
	el: HTMLElement;
	adapter: InputAdapter;
	coords?: () => { left: number; top: number };
};

export class Autocomplete {
	private suggestion: {
		x: Ref<number>;
		y: Ref<number>;
		q: Ref<any>;
		close: () => void;
	} | null;
	private textarea: HTMLElement;
	private managed = false;
	private coordinates?: () => { left: number; top: number };
	private input: InputAdapter;
	private currentType: keyof CompleteInfo | undefined;
	private opening: boolean;
	private onlyType: SuggestionType[];

	private get text(): string {
		// Use raw .value to get the latest value
		// (Because v-model does not update while composition)
		return this.input.getText();
	}

	private set text(text: string) {
		// Use ref value to notify other watchers
		// (Because .value setter never fires input/change events)
		this.input.setText(text);
	}

	/**
	 * 対象のテキストエリアを与えてインスタンスを初期化します。
	 */
	constructor(textarea: HTMLInputElement | HTMLTextAreaElement | ComposerInput, textRef: Ref<string | number | null>, onlyType?: SuggestionType[]) {
		//#region BIND
		this.onInput = this.onInput.bind(this);
		this.complete = this.complete.bind(this);
		this.close = this.close.bind(this);
		//#endregion

		this.suggestion = null;
		this.textarea = 'adapter' in textarea ? textarea.el : textarea;
		this.managed = 'adapter' in textarea;
		if ('adapter' in textarea) this.coordinates = textarea.coords;
		this.input = 'adapter' in textarea ? textarea.adapter : createTextareaAdapter(
			() => textarea,
			() => String(textRef.value ?? ''),
			text => { textRef.value = text; },
		);
		this.opening = false;
		this.onlyType = onlyType ?? ['user', 'hashtag', 'emoji', 'mfmTag', 'mfmParam'];

		this.attach();
	}

	/**
	 * このインスタンスにあるテキストエリアの入力のキャプチャを開始します。
	 */
	public attach() {
		if (!this.managed) this.textarea.addEventListener('input', this.onInput);
	}

	/**
	 * このインスタンスにあるテキストエリアの入力のキャプチャを解除します。
	 */
	public detach() {
		this.textarea.removeEventListener('input', this.onInput);
		this.close();
	}

	/**
	 * テキスト入力時
	 */
	public onInput() {
		const caret = this.input.getSelection().start;
		const currentLine = this.text.substring(0, caret).split('\n').pop()!;
		const trigger = getAutocompleteTrigger(currentLine, this.onlyType);

		if (trigger == null) {
			this.close();
			return;
		}

		this.open(trigger.type, trigger.query);
	}

	/**
	 * サジェストを提示します。
	 */
	private async open(type: keyof CompleteInfo, q: CompleteInfo[keyof CompleteInfo]['query']) {
		if (type !== this.currentType) {
			this.close();
		}
		if (this.opening) return;
		this.opening = true;
		this.currentType = type;

		//#region サジェストを表示すべき位置を計算
		const rect = this.textarea.getBoundingClientRect();
		const caret = this.coordinates?.() ?? getCaretCoordinates(this.textarea as HTMLTextAreaElement, this.input.getSelection().start);
		const x = this.coordinates ? caret.left : rect.left + caret.left - this.textarea.scrollLeft;
		const y = this.coordinates ? caret.top : rect.top + caret.top - this.textarea.scrollTop;
		//#endregion

		if (this.suggestion) {
			this.suggestion.x.value = x;
			this.suggestion.y.value = y;
			this.suggestion.q.value = q;

			this.opening = false;
		} else {
			const _x = ref(x);
			const _y = ref(y);
			const _q = ref(q);

			const { dispose } = popup(defineAsyncComponent(() => import('@/components/MkAutocomplete.vue')), {
				textarea: this.textarea,
				close: this.close,
				type: type,
				//@ts-expect-error popupは今のところジェネリック型のコンポーネントに対応していない
				q: _q,
				x: _x,
				y: _y,
			}, {
				done: (res) => {
					this.complete(res);
				},
			});

			this.suggestion = {
				q: _q,
				x: _x,
				y: _y,
				close: () => dispose(),
			};

			this.opening = false;
		}
	}

	/**
	 * サジェストを閉じます。
	 */
	public close() {
		if (this.suggestion == null) return;

		this.suggestion.close();
		this.suggestion = null;

		this.input.focus();
	}

	/**
	 * オートコンプリートする
	 */
	private complete<T extends keyof CompleteInfo>(props: CompleteProps<T>) {
		this.close();

		const caret = this.input.getSelection().start;
		let result: ReturnType<typeof applyAutocompleteCompletion> | null = null;

		if (isCompleteType('user', props)) {
			const acct = props.value.host === null ? props.value.username : `${props.value.username}@${toASCII(props.value.host)}`;
			result = applyAutocompleteCompletion(this.text, caret, 'user', acct);
		} else if (isCompleteType('hashtag', props)) {
			result = applyAutocompleteCompletion(this.text, caret, 'hashtag', props.value);
		} else if (isCompleteType('emoji', props)) {
			result = applyAutocompleteCompletion(this.text, caret, 'emoji', props.value);
		} else if (isCompleteType('emojiComplete', props)) {
			result = applyAutocompleteCompletion(this.text, caret, 'emojiComplete', props.value);
		} else if (isCompleteType('mfmTag', props)) {
			result = applyAutocompleteCompletion(this.text, caret, 'mfmTag', props.value);
		} else if (isCompleteType('mfmParam', props)) {
			result = applyAutocompleteCompletion(this.text, caret, 'mfmParam', props.value);
		}

		if (result == null) return;

		this.text = result.text;
		nextTick(() => {
			this.input.focus();
			this.input.setSelection({ start: result.caret, end: result.caret });
		});
	}
}
