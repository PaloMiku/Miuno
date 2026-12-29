/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

declare module 'foliate-js/view.js' {
	export class UnsupportedTypeError extends Error {}

	export interface FoliateTocItem {
		label?: string;
		href?: string;
		subitems?: FoliateTocItem[];
	}

	export interface FoliateSection {
		id?: string;
		createDocument?(): Promise<Document>;
		load?(): Promise<string> | string;
	}

	export interface FoliateBook {
		metadata?: Record<string, unknown>;
		toc?: FoliateTocItem[];
		sections?: FoliateSection[];
		resolveHref?(href: string): { index: number; anchor?: unknown } | null;
		getCover?(): Promise<Blob | null> | Blob | null;
		destroy?(): void;
	}

	export function makeBook(file: Blob & { name?: string }): Promise<FoliateBook>;
}
