/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { defineComponent, h, onMounted, ref, watch } from 'vue';

export type Katex = typeof import('katex').default;

let katex: Katex | null = null;
let katexPromise: Promise<Katex> | null = null;

/** 按需加载 KaTeX 及其样式、化学公式扩展；已加载时同步返回 */
export const ensureKatex = (): Katex | Promise<Katex> => {
	if (katex !== null) {
		return katex;
	}
	katexPromise ??= Promise.all([
		import('katex'),
		import('katex/contrib/mhchem'),
		import('katex/dist/katex.min.css'),
	]).then(([module]) => (katex = module.default));
	return katexPromise;
};

export const MfmMath = defineComponent({
	name: 'MfmMath',
	props: {
		formula: {
			type: String,
			required: true,
		},
		block: {
			type: Boolean,
			default: false,
		},
	},
	setup(props) {
		const loader = ensureKatex();
		const katexInstance = ref<Katex | null>(loader instanceof Promise ? null : loader);
		const html = ref<string | null>(null);

		onMounted(() => {
			if (loader instanceof Promise) {
				loader.then((value) => {
					katexInstance.value = value;
				}, () => {});
			}
		});

		const render = () => {
			if (katexInstance.value == null) {
				html.value = null;
				return;
			}
			try {
				html.value = katexInstance.value.renderToString(props.formula, {
					throwOnError: true,
					strict: false,
					displayMode: props.block,
				});
			} catch {
				html.value = null;
			}
		};

		watch([() => props.formula, () => props.block, katexInstance], render, { immediate: true });

		return () => {
			if (html.value == null) {
				return h('code', props.formula);
			}
			return h('span', {
				class: props.block ? 'mfm-math-block' : 'mfm-math-inline',
				style: props.block ? 'display: block;' : undefined,
				innerHTML: html.value,
			});
		};
	},
});
