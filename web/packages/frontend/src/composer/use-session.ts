/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { reactive, shallowReactive, toRaw } from 'vue';
import { createComposerSession, snapshotComposerSession } from './session.js';
import type { ComposerContext, ComposerState } from './session.js';

export function useComposerSession<TContext extends ComposerContext>(context: TContext, state: ComposerState) {
	const session = createComposerSession(context, state);
	const reactiveContext = shallowReactive(session.context);
	const reactiveState = reactive(session.state);

	return {
		context: reactiveContext,
		state: reactiveState,
		snapshot: () => snapshotComposerSession({
			context: session.context,
			state: { ...session.state, files: session.state.files.map(file => toRaw(file)) },
		}),
	};
}
