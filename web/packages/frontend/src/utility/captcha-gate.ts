/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createApp } from 'vue';
import MkCaptchaGate from '@/components/MkCaptchaGate.vue';

/**
 * Shows human verification inside the loading screen in place of the progress
 * bar before booting when a browser has not opened the instance for a long time.
 */
export async function runCaptchaGate(): Promise<void> {
	let required = false;
	try {
		const res = await window.fetch('/captcha-gate/status', {
			credentials: 'same-origin',
			cache: 'no-store',
		});
		if (res.ok) {
			const data = await res.json() as { required?: boolean };
			required = data.required === true;
		}
	} catch {
		return;
	}
	if (!required) return;

	const splash = window.document.getElementById('splash');
	const container = splash ?? window.document.body;
	splash?.classList.add('captcha');

	await new Promise<void>((resolve) => {
		const host = window.document.createElement('div');
		host.id = 'captcha_gate';
		container.appendChild(host);
		const cleanup = () => {
			app.unmount();
			host.remove();
			splash?.classList.remove('captcha');
			resolve();
		};
		const app = createApp(MkCaptchaGate, {
			onVerified: cleanup,
		});
		app.mount(host);
	});
}
