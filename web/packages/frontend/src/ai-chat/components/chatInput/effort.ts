/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { TranslationKey } from '../../i18n/index.js';
import type { ThinkingEffort } from '../../services/providers/types.js';

export const EFFORTS: ThinkingEffort[] = ['none', 'low', 'high', 'max'];

export const EFFORT_LABELS: Record<ThinkingEffort, TranslationKey> = {
	none: 'effortNone',
	low: 'effortLow',
	high: 'effortHigh',
	max: 'effortMax',
};
