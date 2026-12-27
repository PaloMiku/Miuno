<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkA :to="'/@' + username" :class="$style.root">
	<MkAvatar v-if="user" :class="$style.avatar" :user="user"/>
	<MkUserName v-if="user" :class="$style.name" :user="user"/>
	<span v-else :class="$style.name">@{{ username }}</span>
</MkA>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { misskeyApi } from '@/utility/misskey-api.js';

const props = defineProps<{
	username: string;
}>();

const userCache = new Map<string, Misskey.entities.UserDetailed>();
const userPromises = new Map<string, Promise<Misskey.entities.UserDetailed | null>>();

function getUser(username: string): Promise<Misskey.entities.UserDetailed | null> {
	let promise = userPromises.get(username);
	if (promise == null) {
		promise = misskeyApi<Misskey.entities.UserDetailed>('users/show', { username })
			.then(user => {
				userCache.set(username, user);
				return user;
			})
			.catch(() => {
				userPromises.delete(username);
				return null;
			});
		userPromises.set(username, promise);
	}
	return promise;
}

const user = ref<Misskey.entities.UserDetailed | null>(null);

watch(() => props.username, async (username) => {
	const cached = userCache.get(username);
	if (cached != null) {
		user.value = cached;
		return;
	}
	user.value = null;
	const loaded = await getUser(username);
	if (props.username === username) user.value = loaded;
}, { immediate: true });
</script>

<style lang="scss" module>
.root {
	display: inline-flex;
	align-items: center;
	gap: 0.35em;
	min-width: 0;
	max-width: 100%;
}

.avatar {
	flex: none;
	width: var(--novel-author-avatar, 1.25em);
	height: var(--novel-author-avatar, 1.25em);
}

.name {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}
</style>
