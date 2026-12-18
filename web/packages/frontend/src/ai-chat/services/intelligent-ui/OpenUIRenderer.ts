/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { defineComponent, h, onBeforeUnmount, onMounted, shallowRef, watch } from 'vue';
import { createRendererRuntime } from '@openuidev/lang-core/runtime';
import { renderValue } from './components.js';
import { library } from './library.js';
import { translate } from '../../i18n/index.js';
import './intelligent-ui.css';
import { webUrl } from './style.js';
import type { RenderContext } from './components.js';
import type { ActionEvent, ElementNode, OpenUIError } from '@openuidev/lang-core';
import type { PropType } from 'vue';
import type { RendererRuntime } from '@openuidev/lang-core/runtime';

export default defineComponent({
	name: 'OpenUIRenderer',
	props: {
		code: { type: String, required: true },
		onToAssistant: {
			type: Function as PropType<(message: string) => void>,
			default: undefined,
		},
	},
	setup(props) {
		const root = shallowRef<ElementNode | null>(null);
		const errors = shallowRef<OpenUIError[]>([]);
		const ctx = {
			view: null as unknown as RenderContext['view'],
			renderNode: (value: unknown) => renderValue(value, ctx),
		};

		let runtime: RendererRuntime | null = null;
		let unsubscribe: (() => void) | null = null;

		const handleAction = (event: ActionEvent) => {
			if (event.type === 'continue_conversation') {
				const message =
					typeof event.humanFriendlyMessage === 'string'
						? event.humanFriendlyMessage.trim()
						: '';
				if (message) {
					props.onToAssistant?.(message);
				}
				return;
			}
			if (event.type === 'open_url') {
				const url = webUrl((event.params as { url?: unknown }).url);
				if (url) {
					window.open(url, '_blank', 'noopener,noreferrer');
				}
			}
		};

		const update = () => {
			if (!runtime) return;
			const output = runtime.render(props.code, false);
			ctx.view = output.view;
			root.value = output.tree.root;
			runtime.commit();
		};

		onMounted(() => {
			runtime = createRendererRuntime({
				library,
				callbacks: () => ({
					onError: (next) => {
						errors.value = next;
					},
					onAction: handleAction,
				}),
			});
			update();
			runtime.mount();
			unsubscribe = runtime.subscribe(update);
		});

		watch(
			() => props.code,
			() => update(),
		);

		onBeforeUnmount(() => {
			unsubscribe?.();
			unsubscribe = null;
			runtime?.unmount();
			runtime = null;
		});

		return () => {
			const children = [];
			if (root.value) {
				children.push(renderValue(root.value, ctx));
			} else if (errors.value.length > 0) {
				children.push(
					h('div', { class: 'iui-fallback', role: 'status' }, [
						h('p', { class: 'iui-fallback-title' }, translate('intelligentUiRenderFailed')),
						...errors.value.slice(0, 2).map((error) => h('p', { class: 'iui-fallback-message' }, error.message)),
					]),
				);
			}
			if (root.value && errors.value.length > 0) {
				children.push(
					h('div', { class: 'iui-warning', role: 'status' }, [
						h('p', { class: 'iui-warning-title' }, translate('intelligentUiPartialRenderFailed')),
						h('p', { class: 'iui-warning-message' }, errors.value[0]?.message ?? ''),
					]),
				);
			}
			return h('div', { class: 'iui-host iui-root' }, children);
		};
	},
});
