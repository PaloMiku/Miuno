/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type ComposerValidationIssue = {
	source: 'content' | 'text' | 'cw' | 'poll' | 'media' | 'visibility';
	field: string;
	severity: 'error' | 'warning';
	code: string;
	display: 'submit' | 'text-counter' | 'cw-input' | 'poll-editor' | 'upload-queue' | 'specified-mention-warning';
};

export type ComposerValidationInput = {
	textLength: number;
	maxTextLength: number;
	hasFiles: boolean;
	hasPendingUploads: boolean;
	hasPoll: boolean;
	hasLottery?: boolean;
	pollChoiceCount: number | null;
	hasRenote: boolean;
	hasQuote: boolean;
	useCw: boolean;
	cw: string | null;
	maxCwTextLength: number;
	mediaReady: boolean;
	hasMissingSpecifiedMention?: boolean;
};

export function validateComposer(input: ComposerValidationInput): ComposerValidationIssue[] {
	const issues: ComposerValidationIssue[] = [];
	const hasContent = input.textLength > 0 || input.hasFiles || input.hasPendingUploads || input.hasPoll || input.hasLottery || input.hasRenote || input.hasQuote;

	if (!hasContent) issues.push({ source: 'content', field: 'content', severity: 'error', code: 'empty', display: 'submit' });
	if (input.textLength > input.maxTextLength) issues.push({ source: 'text', field: 'text', severity: 'error', code: 'too-long', display: 'text-counter' });
	if (input.useCw && (input.cw == null || input.cw.trim() === '')) {
		issues.push({ source: 'cw', field: 'cw', severity: 'error', code: 'required', display: 'cw-input' });
	}
	if (input.useCw && (input.cw?.length ?? 0) > input.maxCwTextLength) {
		issues.push({ source: 'cw', field: 'cw', severity: 'error', code: 'too-long', display: 'cw-input' });
	}
	if (input.hasPoll && (input.pollChoiceCount ?? 0) < 2) {
		issues.push({ source: 'poll', field: 'poll.choices', severity: 'error', code: 'too-few-choices', display: 'poll-editor' });
	}
	if (!input.mediaReady) issues.push({ source: 'media', field: 'files', severity: 'error', code: 'not-ready', display: 'upload-queue' });
	if (input.hasMissingSpecifiedMention) {
		issues.push({ source: 'visibility', field: 'visibleUserIds', severity: 'warning', code: 'mention-not-specified', display: 'specified-mention-warning' });
	}

	return issues;
}

export function hasBlockingComposerIssues(issues: ComposerValidationIssue[]): boolean {
	return issues.some(issue => issue.severity === 'error');
}
