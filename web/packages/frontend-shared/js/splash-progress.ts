/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type SplashStage =
	| 'start'
	| 'resources'
	| 'settings'
	| 'server'
	| 'session'
	| 'theme'
	| 'emojis'
	| 'interface'
	| 'mount'
	| 'ready';

type SplashProgress = (percent: number, stage?: SplashStage) => void;

export function reportSplashProgress(percent: number, stage: SplashStage): void {
	const report = (window as typeof window & { __miunoSplashProgress?: SplashProgress }).__miunoSplashProgress;
	report?.(percent, stage);
}
