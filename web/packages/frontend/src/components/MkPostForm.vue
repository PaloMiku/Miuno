<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div
	:class="[$style.root]"
	@dragover.stop="onDragover"
	@dragenter="onDragenter"
	@dragleave="onDragleave"
	@drop.stop="onDrop"
>
	<header :class="$style.header">
		<div :class="$style.headerLeft">
			<button v-if="!fixed" :class="$style.cancel" class="_button" @click="cancel"><i class="ti ti-x"></i></button>
			<button ref="accountMenuEl" v-click-anime v-tooltip="i18n.ts.account" class="_button" :disabled="isEditing" @click="openAccountMenu">
				<img :class="$style.avatar" :src="(postAccount ?? $i).avatarUrl" style="border-radius: 100%;"/>
			</button>
		</div>
		<div :class="$style.headerRight">
			<template v-if="!(targetChannel != null && fixed)">
				<button v-if="targetChannel == null" ref="visibilityButton" v-tooltip="i18n.ts.visibility" :class="['_button', $style.headerRightItem, $style.visibility]" :disabled="isEditing" @click="setVisibility">
					<span v-if="visibility === 'public'"><i class="ti ti-world"></i></span>
					<span v-if="visibility === 'home'"><i class="ti ti-home"></i></span>
					<span v-if="visibility === 'followers'"><i class="ti ti-lock"></i></span>
					<span v-if="visibility === 'specified'"><i class="ti ti-mail"></i></span>
					<span :class="$style.headerRightButtonText">{{ i18n.ts._visibility[visibility] }}</span>
				</button>
				<button v-else-if="targetChannel != null" class="_button" :class="[$style.headerRightItem, $style.visibility]" disabled>
					<span><i class="ti ti-device-tv"></i></span>
					<span :class="$style.headerRightButtonText">{{ targetChannel.name }}</span>
				</button>
			</template>
			<button v-if="visibility !== 'specified'" v-tooltip="i18n.ts._visibility.disableFederation" class="_button" :class="[$style.headerRightItem, { [$style.danger]: localOnly }]" :disabled="isEditing || targetChannel != null" @click="toggleLocalOnly">
				<span v-if="!localOnly"><i class="ti ti-rocket"></i></span>
				<span v-else><i class="ti ti-rocket-off"></i></span>
			</button>
			<button ref="otherSettingsButton" v-tooltip="i18n.ts.other" class="_button" :class="$style.headerRightItem" @click="showOtherSettings"><i class="ti ti-dots"></i></button>
			<button ref="submitButtonEl" v-click-anime class="_button" :class="$style.submit" :disabled="!canPost" data-testid="post-form-submit" @click="post">
				<div :class="$style.submitInner">
					<template v-if="posted"></template>
					<template v-else-if="posting"><MkEllipsis/></template>
					<template v-else>{{ submitText }}</template>
					<i style="margin-left: 6px;" :class="submitIcon"></i>
				</div>
			</button>
		</div>
	</header>
	<MkNoteSimple v-if="replyTargetNote" :class="$style.targetNote" :note="replyTargetNote"/>
	<MkNoteSimple v-if="renoteTargetNote" :class="$style.targetNote" :note="renoteTargetNote"/>
	<div v-if="quoteId" :class="$style.withQuote"><i class="ti ti-quote"></i> {{ i18n.ts.quoteAttached }}<button @click="quoteId = null; renoteTargetNote = null;"><i class="ti ti-x"></i></button></div>
	<div v-if="visibility === 'specified'" :class="$style.toSpecified">
		<span style="margin-right: 8px;">{{ i18n.ts.recipient }}</span>
		<div :class="$style.visibleUsers">
			<span v-for="u in visibleUsers" :key="u.id" :class="$style.visibleUser">
				<MkAcct :user="u"/>
				<button v-if="!isEditing" class="_button" style="padding: 4px 8px;" @click="removeVisibleUser(u.id)"><i class="ti ti-x"></i></button>
			</span>
			<button v-if="!isEditing" class="_buttonPrimary" style="padding: 4px; border-radius: 8px;" @click="addVisibleUser"><i class="ti ti-plus ti-fw"></i></button>
		</div>
	</div>
	<MkInfo v-if="!store.r.tips.value.postForm" :class="$style.showHowToUse" closable @close="closeTip('postForm')">
		<button class="_textButton" @click="showTour">{{ i18n.ts._postForm.showHowToUse }}</button>
	</MkInfo>
	<MkInfo v-if="scheduledAt != null" :class="$style.scheduledAt">
		<I18n :src="i18n.ts.scheduleToPostOnX" tag="span">
			<template #x>
				<MkTime :time="scheduledAt" :mode="'detail'" style="font-weight: bold;"/>
			</template>
		</I18n> - <button class="_textButton" @click="cancelSchedule()">{{ i18n.ts.cancel }}</button>
	</MkInfo>
	<MkInfo v-if="hasNotSpecifiedMentions" warn :class="$style.hasNotSpecifiedMentions">{{ i18n.ts.notSpecifiedMentionWarning }} - <button class="_textButton" @click="addMissingMention()">{{ i18n.ts.add }}</button></MkInfo>
	<div v-show="useCw" :class="$style.cwOuter">
		<input ref="cwInputEl" v-model="cw" :class="$style.cw" :placeholder="i18n.ts.annotation" @keydown="onKeydown" @keyup="onKeyup" @compositionend="onCompositionEnd">
		<div v-if="maxCwTextLength - cwTextLength < 20" :class="['_acrylic', $style.cwTextCount, { [$style.cwTextOver]: cwTextLength > maxCwTextLength }]">{{ maxCwTextLength - cwTextLength }}</div>
	</div>
	<div :class="[$style.textOuter, { [$style.withCw]: useCw }]">
		<div v-if="targetChannel" :class="$style.colorBar" :style="{ background: targetChannel.color }"></div>
		<textarea ref="textareaEl" v-model="text" :class="[$style.text]" :disabled="posting || posted" :readonly="textAreaReadOnly" :placeholder="placeholder" data-testid="post-form-text" @keydown="onKeydown" @keyup="onKeyup" @paste="onPaste" @compositionupdate="onCompositionUpdate" @compositionend="onCompositionEnd"></textarea>
		<div v-if="maxTextLength - textLength < 100" :class="['_acrylic', $style.textCount, { [$style.textOver]: textLength > maxTextLength }]">{{ maxTextLength - textLength }}</div>
	</div>
	<input v-show="withHashtags && !isEditing" ref="hashtagsInputEl" v-model="hashtags" :class="$style.hashtags" :placeholder="i18n.ts.hashtags" list="hashtags">
	<XPostFormAttaches
		:modelValue="files"
		@update:modelValue="media.replaceFiles"
		@detach="media.detachFile"
		@changeSensitive="updateFileSensitive"
		@changeName="media.updateName"
		@changeComment="media.updateComment"
		@deleteFile="media.deleteFile"
	/>
	<div v-if="uploader.items.value.length > 0" style="padding: 12px;">
		<MkTip k="postFormUploader">
			{{ i18n.ts._postForm.uploaderTip }}
		</MkTip>
		<MkUploaderItems :items="uploader.items.value" @showMenu="(item, ev) => showPerUploadItemMenu(item, ev)" @showMenuViaContextmenu="(item, ev) => showPerUploadItemMenuViaContextmenu(item, ev)"/>
	</div>
	<MkInfo v-if="isEditing && poll != null" warn :class="$style.pollEditNotice">{{ i18n.ts.noteEditPollResetNotice }}</MkInfo>
	<MkPollEditor v-if="poll" v-model="poll" @destroyed="poll = null"/>
	<div v-if="lotteryEnabled" :class="$style.lottery">
		<div :class="$style.lotteryFields">
			<label>
				<span>{{ i18n.ts._noteLottery.endsAt }}</span>
				<input v-model="lotteryEndsAt" type="datetime-local" :min="lotteryMinimumEndsAt" :class="$style.lotteryInput">
			</label>
			<label>
				<span>{{ i18n.ts._noteLottery.winnerCount }}</span>
				<input v-model.number="lotteryWinnerCount" type="number" min="1" :max="lotteryMaxWinners" step="1" :class="$style.lotteryInput">
			</label>
			<p v-if="!lotteryConfigValid" :class="$style.lotteryError" role="alert"><i class="ti ti-alert-circle"></i> {{ i18n.ts._noteLottery.invalidConfiguration }}</p>
		</div>
	</div>
	<MkNotePreview v-if="showPreview" :class="$style.preview" :text="text" :files="files" :poll="poll ?? undefined" :useCw="useCw" :cw="cw" :user="postAccount ?? $i"/>
	<div v-if="showingOptions" style="padding: 8px 16px;">
	</div>
	<footer ref="footerEl" :class="$style.footer">
		<MkPostFormToolbar
			:hasPoll="poll != null"
			:hasLottery="lotteryEnabled"
			:showLottery="!isEditing && (lotteryFeatureEnabled || lotteryEnabled)"
			:canToggleLottery="lotteryEligible"
			:useCw="useCw"
			:withHashtags="withHashtags"
			:showHashtags="!isEditing"
			:showAddMfmFunction="showAddMfmFunction"
			:hasActions="postFormActions.length > 0"
			@chooseFileFromPc="chooseFileFromPc"
			@chooseFileFromDrive="chooseFileFromDrive"
			@togglePoll="togglePoll"
			@toggleLottery="toggleLottery"
			@toggleCw="useCw = !useCw"
			@toggleHashtags="withHashtags = !withHashtags"
			@insertMention="insertMention"
			@insertMfmFunction="insertMfmFunction"
			@showActions="showActions"
			@insertEmoji="insertEmoji"
		/>
	</footer>
	<datalist id="hashtags">
		<option v-for="hashtag in recentHashtags" :key="hashtag" :value="hashtag"></option>
	</datalist>
</div>
</template>

<script lang="ts" setup>
import { watch, nextTick, onMounted, defineAsyncComponent, provide, ref, computed, useTemplateRef, onBeforeUnmount, toRef } from 'vue';
import * as mfm from 'mfm-js';
import * as Misskey from 'misskey-js';
import { toASCII } from 'punycode.js';
import { host, url } from '@@/js/config.js';
import MkUploaderItems from './MkUploaderItems.vue';
import type { PostFormProps } from '@/types/post-form.js';
import type { MenuItem } from '@/types/menu.js';
import type { PollEditorModelValue } from '@/components/MkPollEditor.vue';
import type { UploaderItem } from '@/composables/use-uploader.js';
import MkNotePreview from '@/components/MkNotePreview.vue';
import MkPostFormToolbar from '@/components/MkPostFormToolbar.vue';
import XPostFormAttaches from '@/components/MkPostFormAttaches.vue';
import XTextCounter from '@/components/MkPostForm.TextCounter.vue';
import MkPollEditor from '@/components/MkPollEditor.vue';
import MkNoteSimple from '@/components/MkNoteSimple.vue';
import { unique } from '@/utility/array.js';
import { extractMentions } from '@/utility/extract-mentions.js';
import { formatTimeString } from '@/utility/format-time-string.js';
import { Autocomplete } from '@/utility/autocomplete.js';
import * as os from '@/os.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { chooseDriveFile } from '@/utility/drive.js';
import { store } from '@/store.js';
import MkInfo from '@/components/MkInfo.vue';
import { i18n } from '@/i18n.js';
import { instance } from '@/instance.js';
import { ensureSignin, notesCount, incNotesCount } from '@/i.js';
import { getAccounts, getAccountMenu } from '@/accounts.js';
import { deepClone } from '@/utility/clone.js';
import MkRippleEffect from '@/components/MkRippleEffect.vue';
import { miLocalStorage } from '@/local-storage.js';
import { claimAchievement } from '@/utility/achievements.js';
import { emojiPicker } from '@/utility/emoji-picker.js';
import { mfmFunctionPicker } from '@/utility/mfm-function-picker.js';
import { prefer } from '@/preferences.js';
import { getPluginHandlers } from '@/plugin.js';
import { DI } from '@/di.js';
import { globalEvents } from '@/events.js';
import type { NoteEditedPatch } from '@/events.js';
import { checkDragDataType, getDragData } from '@/drag-and-drop.js';
import { startTour } from '@/utility/tour.js';
import { closeTip } from '@/tips.js';
import { clearComposerText } from '@/composer/session.js';
import { createLocalComposerDraftRepository, getComposerDraftKeys } from '@/composer/draft.js';
import type { ComposerDraftV1 } from '@/composer/draft.js';
import { hasBlockingComposerIssues, validateComposer } from '@/composer/validation.js';
import { buildComposerEditRequest, buildComposerPostRequest, createPublishLifecycle } from '@/composer/publication.js';
import type { NoteLotteryOptions } from '@/composer/publication.js';
import type { PublishPhase } from '@/composer/publication.js';
import { createNote, editNote } from '@/composer/publication-infrastructure.js';
import { addVisibleUserToList, hasMissingSpecifiedMention, removeVisibleUserFromList, resolveInitialVisibility } from '@/composer/visibility.js';
import { useComposerMedia } from '@/composer/use-media.js';
import { useComposerSession } from '@/composer/use-session.js';
import { createTextareaAdapter } from '@/composer/textarea-adapter.js';

const $i = ensureSignin();

function toDateTimeLocal(date: Date): string {
	return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

const props = withDefaults(defineProps<PostFormProps & {
	fixed?: boolean;
	autofocus?: boolean;
	freezeAfterPosted?: boolean;
	mock?: boolean;
}>(), {
	initialVisibleUsers: () => [],
	autofocus: true,
	mock: false,
	initialLocalOnly: undefined,
});

provide(DI.mock, props.mock);

const isEditing = computed(() => props.editNote != null);

const emit = defineEmits<{
	(ev: 'posted'): void;
	(ev: 'cancel'): void;
	(ev: 'esc'): void;

	// Mock用
	(ev: 'fileChangeSensitive', fileId: string, to: boolean): void;
}>();

const textareaEl = useTemplateRef('textareaEl');
const cwInputEl = useTemplateRef('cwInputEl');
const hashtagsInputEl = useTemplateRef('hashtagsInputEl');
const visibilityButton = useTemplateRef('visibilityButton');
const otherSettingsButton = useTemplateRef('otherSettingsButton');
const accountMenuEl = useTemplateRef('accountMenuEl');
const footerEl = useTemplateRef('footerEl');
const submitButtonEl = useTemplateRef('submitButtonEl');

const composerSession = useComposerSession({
	accountId: $i.id,
	reply: props.reply ?? null,
	renote: props.renote ?? null,
	quoteId: null as string | null,
	channel: props.channel ?? null,
	editNote: props.editNote ?? props.initialNote ?? null,
}, {
	text: props.initialText ?? '',
	useCw: !!props.initialCw,
	cw: props.initialCw ?? null,
	visibility: props.editNote?.visibility ?? props.initialVisibility ?? (prefer.s.rememberNoteVisibility ? store.s.visibility : prefer.s.defaultNoteVisibility),
	localOnly: props.editNote?.localOnly ?? props.initialLocalOnly ?? (prefer.s.rememberNoteVisibility ? store.s.localOnly : prefer.s.defaultNoteLocalOnly),
	files: props.initialFiles ?? [],
});

const media = useComposerMedia(composerSession, { mock: props.mock });

const sessionContext = composerSession.context;
const sessionState = composerSession.state;

const text = toRef(sessionState, 'text');
const useCw = toRef(sessionState, 'useCw');
const cw = toRef(sessionState, 'cw');
const localOnly = toRef(sessionState, 'localOnly');
const visibility = toRef(sessionState, 'visibility');
const files = media.files;
const textInput = createTextareaAdapter(() => textareaEl.value, () => text.value, value => { text.value = value; });
const renoteTargetNote = toRef(sessionContext, 'renote');
const replyTargetNote = toRef(sessionContext, 'reply');
const quoteId = toRef(sessionContext, 'quoteId');
const targetChannel = toRef(sessionContext, 'channel');

const posting = ref(false);
const posted = ref(false);
const publishState = ref<PublishPhase>('idle');
const publishLifecycle = createPublishLifecycle(phase => { publishState.value = phase; });
const poll = ref<PollEditorModelValue | null>(null);
const lotteryEnabled = ref(false);
const lotteryEndsAt = ref(toDateTimeLocal(new Date(Date.now() + 24 * 60 * 60 * 1000)));
const lotteryWinnerCount = ref(1);
const showPreview = ref(store.s.showPreview);
watch(showPreview, () => store.set('showPreview', showPreview.value));
const showAddMfmFunction = ref(prefer.s.enableQuickAddMfmFunction);
watch(showAddMfmFunction, () => prefer.commit('enableQuickAddMfmFunction', showAddMfmFunction.value));
const visibleUsers = ref<Misskey.entities.UserDetailed[]>([]);
if (props.initialVisibleUsers) {
	props.initialVisibleUsers.forEach(u => pushVisibleUser(u));
}
const reactionAcceptance = ref(store.s.reactionAcceptance);
const scheduledAt = ref<number | null>(null);
const draghover = ref(false);
const hasNotSpecifiedMentions = ref(false);
const storedHashtags = miLocalStorage.getItemAsJson('hashtags');
const recentHashtags = ref<string[]>(Array.isArray(storedHashtags) ? storedHashtags.filter((tag): tag is string => typeof tag === 'string') : []);
const imeText = ref('');
const showingOptions = ref(false);
const textAreaReadOnly = ref(false);
const justEndedComposition = ref(false);
const serverDraftId = ref<string | null>(null);
const postFormActions = getPluginHandlers('post_form_action');

let textAutocomplete: Autocomplete | null = null;
let cwAutocomplete: Autocomplete | null = null;
let hashtagAutocomplete: Autocomplete | null = null;

const uploader = media.uploader;

const draftKeys = computed(() => getComposerDraftKeys({
	accountId: sessionContext.accountId,
	channelId: targetChannel.value?.id ?? null,
	renoteId: renoteTargetNote.value?.id ?? null,
	replyId: replyTargetNote.value?.id ?? null,
}));
const localDrafts = createLocalComposerDraftRepository({
	read: () => miLocalStorage.getItem('drafts'),
	write: value => {
		if (!miLocalStorage.setItem('drafts', value)) throw new Error('Failed to persist composer drafts');
	},
});
let localDraftWriteBlocked = false;
let suppressDraftSave = false;

const placeholder = computed((): string => {
	if (renoteTargetNote.value) {
		return i18n.ts._postForm.quotePlaceholder;
	} else if (replyTargetNote.value) {
		return i18n.ts._postForm.replyPlaceholder;
	} else if (targetChannel.value) {
		return i18n.ts._postForm.channelPlaceholder;
	} else {
		const xs = [
			i18n.ts._postForm._placeholders.a,
			i18n.ts._postForm._placeholders.b,
			i18n.ts._postForm._placeholders.c,
			i18n.ts._postForm._placeholders.d,
			i18n.ts._postForm._placeholders.e,
			i18n.ts._postForm._placeholders.f,
		];
		return xs[Math.floor(Math.random() * xs.length)];
	}
});

const submitText = computed((): string => {
	return isEditing.value
		? i18n.ts.save
		: scheduledAt.value != null
			? i18n.ts.schedule
			: renoteTargetNote.value
				? i18n.ts.quote
				: replyTargetNote.value
					? i18n.ts.reply
					: i18n.ts.note;
});

const submitIcon = computed((): string => {
	return posted.value ? 'ti ti-check' : isEditing.value ? 'ti ti-check' : scheduledAt.value != null ? 'ti ti-calendar-time' : replyTargetNote.value ? 'ti ti-arrow-back-up' : renoteTargetNote.value ? 'ti ti-quote' : 'ti ti-send';
});

const textLength = computed((): number => {
	return (text.value + imeText.value).length;
});

const maxTextLength = computed((): number => {
	return instance ? instance.maxNoteTextLength : 1000;
});

const cwTextLength = computed((): number => {
	return cw.value?.length ?? 0;
});

const maxCwTextLength = 100;

const validationIssues = computed(() => validateComposer({
	textLength: textLength.value,
	maxTextLength: maxTextLength.value,
	hasFiles: files.value.length > 0,
	hasPendingUploads: uploader.items.value.length > 0,
	hasPoll: poll.value != null,
	hasLottery: lotteryEnabled.value,
	pollChoiceCount: poll.value?.choices.length ?? null,
	hasRenote: renoteTargetNote.value != null || (isEditing.value && props.editNote?.renoteId != null),
	hasQuote: quoteId.value != null,
	useCw: useCw.value,
	cw: cw.value,
	maxCwTextLength,
	mediaReady: media.canPost.value,
	hasMissingSpecifiedMention: hasNotSpecifiedMentions.value,
}));

type NoteLotteryPolicy = {
	canCreateNoteLottery?: boolean;
	noteLotteryMaxDuration?: number;
	noteLotteryMaxWinners?: number;
};

const lotteryFeatureEnabled = computed(() =>
	(instance as typeof instance & { enableNoteLottery?: boolean }).enableNoteLottery !== false &&
	($i.policies as typeof $i.policies & NoteLotteryPolicy).canCreateNoteLottery !== false,
);
const lotteryEligible = computed(() => lotteryFeatureEnabled.value && !props.initialNote && !props.editNote &&
	visibility.value === 'public' && targetChannel.value == null && replyTargetNote.value == null &&
	renoteTargetNote.value == null && quoteId.value == null && scheduledAt.value == null && poll.value == null,
);
const lotteryMaxWinners = computed(() => Math.max(1, Math.min(1000,
	($i.policies as typeof $i.policies & NoteLotteryPolicy).noteLotteryMaxWinners ?? 100,
)));
const lotteryMaxDuration = computed(() =>
	($i.policies as typeof $i.policies & NoteLotteryPolicy).noteLotteryMaxDuration ?? 30 * 24 * 60 * 60,
);
const lotteryMinimumEndsAt = computed(() => toDateTimeLocal(new Date(Date.now() + 60_000)));
const lotteryConfigValid = computed(() => {
	const endsAt = new Date(lotteryEndsAt.value).getTime();
	return lotteryEligible.value && Number.isFinite(endsAt) && endsAt > Date.now() &&
		endsAt - Date.now() <= lotteryMaxDuration.value * 1000 &&
		Number.isInteger(lotteryWinnerCount.value) && lotteryWinnerCount.value >= 1 &&
		lotteryWinnerCount.value <= lotteryMaxWinners.value;
});

const canPost = computed((): boolean => {
	return !props.mock && publishState.value === 'idle' && !posting.value && !posted.value &&
		(!lotteryEnabled.value || lotteryConfigValid.value) &&
		!hasBlockingComposerIssues(validationIssues.value);
});

// cannot save pure renote as draft
const canSaveAsServerDraft = computed((): boolean => {
	return canPost.value && (textLength.value > 0 || files.value.length > 0 || poll.value != null);
});

const withHashtags = store.model('postFormWithHashtags');
const hashtags = store.model('postFormHashtags');

watch(text, () => {
	checkMissingMention();
}, { immediate: true });

watch(visibility, () => {
	checkMissingMention();
}, { immediate: true });

watch(visibleUsers, () => {
	checkMissingMention();
}, {
	deep: true,
});

if (props.mention) {
	text.value = props.mention.host ? `@${props.mention.username}@${toASCII(props.mention.host)}` : `@${props.mention.username}`;
	text.value += ' ';
}

if (replyTargetNote.value && (replyTargetNote.value.user.username !== $i.username || (replyTargetNote.value.user.host != null && replyTargetNote.value.user.host !== host))) {
	text.value = `@${replyTargetNote.value.user.username}${replyTargetNote.value.user.host != null ? '@' + toASCII(replyTargetNote.value.user.host) : ''} `;
}

if (replyTargetNote.value && replyTargetNote.value.text != null) {
	const ast = mfm.parse(replyTargetNote.value.text);
	const otherHost = replyTargetNote.value.user.host;

	for (const x of extractMentions(ast)) {
		const mention = x.host ?
			`@${x.username}@${toASCII(x.host)}` :
			(otherHost == null || otherHost === host) ?
				`@${x.username}` :
				`@${x.username}@${toASCII(otherHost)}`;

		// 自分は除外
		if ($i.username === x.username && (x.host == null || x.host === host)) continue;

		// 重複は除外
		if (text.value.includes(`${mention} `)) continue;

		text.value += `${mention} `;
	}
}

if (targetChannel.value) {
	localOnly.value = true; // TODO: チャンネルが連合するようになった折には消す
}

visibility.value = isEditing.value ? visibility.value : resolveInitialVisibility({
	current: visibility.value,
	isSilenced: $i.isSilenced,
	isChannel: targetChannel.value != null,
	replyVisibility: replyTargetNote.value?.visibility ?? null,
});

// 公開以外へのリプライでは指定ユーザーも引き継ぐ
if (replyTargetNote.value && ['home', 'followers', 'specified'].includes(replyTargetNote.value.visibility) && visibility.value === 'specified') {
	if (replyTargetNote.value.visibleUserIds) {
		misskeyApi('users/show', {
			userIds: replyTargetNote.value.visibleUserIds.filter(uid => uid !== $i.id && uid !== replyTargetNote.value?.userId),
		}).then(users => {
			users.forEach(u => pushVisibleUser(u));
		});
	}

	if (replyTargetNote.value.userId !== $i.id) {
		misskeyApi('users/show', { userId: replyTargetNote.value.userId }).then(user => {
			pushVisibleUser(user);
		});
	}
}

if (props.specified) {
	visibility.value = 'specified';
	pushVisibleUser(props.specified);
}

// keep cw when reply
if (prefer.s.keepCw && replyTargetNote.value && replyTargetNote.value.cw) {
	useCw.value = true;
	cw.value = replyTargetNote.value.cw;
}

function watchForDraft() {
	watch(text, () => saveDraft());
	watch(useCw, () => saveDraft());
	watch(cw, () => saveDraft());
	watch(poll, () => saveDraft());
	watch(files, () => saveDraft(), { deep: true });
	watch(visibility, () => saveDraft());
	watch(localOnly, () => saveDraft());
	watch(quoteId, () => saveDraft());
	watch(reactionAcceptance, () => saveDraft());
	watch(scheduledAt, () => saveDraft());
}

function checkMissingMention() {
	if (visibility.value === 'specified') {
		hasNotSpecifiedMentions.value = hasMissingSpecifiedMention({
			mentions: extractMentions(mfm.parse(text.value)),
			visibleUsers: visibleUsers.value,
			localHost: host,
		});
		return;
	}
	hasNotSpecifiedMentions.value = false;
}

function addMissingMention() {
	const ast = mfm.parse(text.value);

	for (const x of extractMentions(ast)) {
		if (!visibleUsers.value.some(u => (u.username === x.username) && (u.host === x.host))) {
			misskeyApi('users/show', { username: x.username, host: x.host }).then(user => {
				pushVisibleUser(user);
			});
		}
	}
}

function togglePoll() {
	if (poll.value) {
		poll.value = null;
	} else {
		poll.value = {
			choices: ['', ''],
			multiple: false,
			expiresAt: null,
			expiredAfter: null,
		};
	}
}

function toggleLottery() {
	if (lotteryEnabled.value) {
		lotteryEnabled.value = false;
	} else if (lotteryEligible.value) {
		lotteryEnabled.value = true;
	}
}

function addTag(tag: string) {
	if (textareaEl.value == null) return;
	textInput.insertText(` #${tag} `);
}

function focus() {
	if (textareaEl.value) {
		const end = textInput.getText().length;
		textInput.focus();
		textInput.setSelection({ start: end, end });
	}
}

function chooseFileFromPc(ev: PointerEvent) {
	if (props.mock) return;

	os.chooseFileFromPc({ multiple: true }).then(files => {
		if (files.length === 0) return;
		media.addLocalFiles(files);
	});
}

function chooseFileFromDrive(ev: PointerEvent) {
	if (props.mock) return;

	chooseDriveFile({ multiple: true }).then(driveFiles => {
		media.addDriveFiles(driveFiles);
	});
}

async function updateFileSensitive(file: Misskey.entities.DriveFile, isSensitive: boolean) {
	if (props.mock) {
		emit('fileChangeSensitive', file.id, isSensitive);
	}
	await media.updateSensitive(file, isSensitive);
}

function setVisibility() {
	if (isEditing.value) return;
	if (targetChannel.value) {
		visibility.value = 'public';
		localOnly.value = true; // TODO: チャンネルが連合するようになった折には消す
		return;
	}

	const { dispose } = os.popup(defineAsyncComponent(() => import('@/components/MkVisibilityPicker.vue')), {
		currentVisibility: visibility.value,
		isSilenced: $i.isSilenced,
		anchorElement: visibilityButton.value,
		...(replyTargetNote.value ? { isReplyVisibilitySpecified: replyTargetNote.value.visibility === 'specified' } : {}),
	}, {
		changeVisibility: v => {
			visibility.value = v;
			if (prefer.s.rememberNoteVisibility) {
				store.set('visibility', visibility.value);
			}
		},
		closed: () => dispose(),
	});
}

async function toggleLocalOnly() {
	if (isEditing.value) return;
	if (targetChannel.value) {
		visibility.value = 'public';
		localOnly.value = true; // TODO: チャンネルが連合するようになった折には消す
		return;
	}

	const neverShowInfo = miLocalStorage.getItem('neverShowLocalOnlyInfo');

	if (!localOnly.value && neverShowInfo !== 'true') {
		const confirm = await os.actions({
			type: 'question',
			title: i18n.ts.disableFederationConfirm,
			text: i18n.ts.disableFederationConfirmWarn,
			actions: [
				{
					value: 'yes' as const,
					text: i18n.ts.disableFederationOk,
					primary: true,
				},
				{
					value: 'neverShow' as const,
					text: `${i18n.ts.disableFederationOk} (${i18n.ts.neverShow})`,
					danger: true,
				},
				{
					value: 'no' as const,
					text: i18n.ts.cancel,
				},
			],
		});
		if (confirm.canceled) return;
		if (confirm.result === 'no') return;

		if (confirm.result === 'neverShow') {
			miLocalStorage.setItem('neverShowLocalOnlyInfo', 'true');
		}
	}

	localOnly.value = !localOnly.value;
	if (prefer.s.rememberNoteVisibility) {
		store.set('localOnly', localOnly.value);
	}
}

async function toggleReactionAcceptance() {
	const select = await os.select({
		title: i18n.ts.reactionAcceptance,
		items: [
			{ value: null, label: i18n.ts.all },
			{ value: 'likeOnlyForRemote' as const, label: i18n.ts.likeOnlyForRemote },
			{ value: 'nonSensitiveOnly' as const, label: i18n.ts.nonSensitiveOnly },
			{ value: 'nonSensitiveOnlyForLocalLikeOnlyForRemote' as const, label: i18n.ts.nonSensitiveOnlyForLocalLikeOnlyForRemote },
			{ value: 'likeOnly' as const, label: i18n.ts.likeOnly },
		],
		default: reactionAcceptance.value,
	});
	if (select.canceled) return;
	reactionAcceptance.value = select.result;
}

//#region その他の設定メニューpopup
function showOtherSettings() {
	if (isEditing.value) {
		const editMenuItems = [{
			type: 'component',
			component: XTextCounter,
			props: {
				textLength: textLength,
			},
		}, { type: 'divider' }, {
			type: 'switch',
			icon: 'ti ti-eye',
			text: i18n.ts.preview,
			ref: showPreview,
		}] satisfies MenuItem[];

		os.popupMenu(editMenuItems, otherSettingsButton.value);
		return;
	}

	let reactionAcceptanceIcon = 'ti ti-icons';
	let reactionAcceptanceCaption = '';

	switch (reactionAcceptance.value) {
		case 'likeOnly':
			reactionAcceptanceIcon = 'ti ti-heart _love';
			reactionAcceptanceCaption = i18n.ts.likeOnly;
			break;

		case 'likeOnlyForRemote':
			reactionAcceptanceIcon = 'ti ti-heart-plus';
			reactionAcceptanceCaption = i18n.ts.likeOnlyForRemote;
			break;

		case 'nonSensitiveOnly':
			reactionAcceptanceCaption = i18n.ts.nonSensitiveOnly;
			break;

		case 'nonSensitiveOnlyForLocalLikeOnlyForRemote':
			reactionAcceptanceCaption = i18n.ts.nonSensitiveOnlyForLocalLikeOnlyForRemote;
			break;

		default:
			reactionAcceptanceCaption = i18n.ts.all;
			break;
	}

	const menuItems = [{
		type: 'component',
		component: XTextCounter,
		props: {
			textLength: textLength,
		},
	}, { type: 'divider' }, {
		icon: reactionAcceptanceIcon,
		text: i18n.ts.reactionAcceptance,
		caption: reactionAcceptanceCaption,
		action: () => {
			toggleReactionAcceptance();
		},
	}, { type: 'divider' }, {
		type: 'button',
		text: i18n.ts._drafts.saveToDraft,
		icon: 'ti ti-cloud-upload',
		action: async () => {
			if (!canSaveAsServerDraft.value) {
				return os.alert({
					type: 'error',
					text: i18n.ts._drafts.cannotCreateDraft,
				});
			}
			saveServerDraft();
		},
	}, ...($i.policies.scheduledNoteLimit > 0 ? [{
		icon: 'ti ti-calendar-time',
		text: i18n.ts.schedulePost + '...',
		action: () => {
			schedule();
		},
	}] : []), { type: 'divider' }, {
		type: 'switch',
		icon: 'ti ti-eye',
		text: i18n.ts.preview,
		ref: showPreview,
	}, {
		icon: 'ti ti-trash',
		text: i18n.ts.reset,
		danger: true,
		action: async () => {
			if (props.mock) return;
			const { canceled } = await os.confirm({
				type: 'question',
				text: i18n.ts.resetAreYouSure,
			});
			if (canceled) return;
			clear();
		},
	}] satisfies MenuItem[];

	os.popupMenu(menuItems, otherSettingsButton.value);
}
//#endregion

function pushVisibleUser(user: Misskey.entities.UserDetailed) {
	addVisibleUserToList(visibleUsers.value, user);
}

function addVisibleUser() {
	os.selectUser().then(user => {
		pushVisibleUser(user);

		if (!text.value.toLowerCase().includes(`@${user.username.toLowerCase()}`)) {
			text.value = `@${Misskey.acct.toString(user)} ${text.value}`;
		}
	});
}

function removeVisibleUser(id: string) {
	visibleUsers.value = removeVisibleUserFromList(visibleUsers.value, id);
}

function clear() {
	suppressDraftSave = true;
	deleteDraft();
	clearComposerText(composerSession);
	poll.value = null;
	lotteryEnabled.value = false;
	lotteryEndsAt.value = toDateTimeLocal(new Date(Date.now() + 24 * 60 * 60 * 1000));
	lotteryWinnerCount.value = 1;
	scheduledAt.value = null;
	media.replaceFiles([]);
	media.reset();
	nextTick(() => { suppressDraftSave = false; });
}

function onKeydown(ev: KeyboardEvent) {
	if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey) && canPost.value) post();

	// justEndedComposition.value is for Safari, which keyDown occurs after compositionend.
	// ev.isComposing is for another browsers.
	if (ev.key === 'Escape' && !justEndedComposition.value && !ev.isComposing) emit('esc');
}

function onKeyup(ev: KeyboardEvent) {
	justEndedComposition.value = false;
}

function onCompositionUpdate(ev: CompositionEvent) {
	imeText.value = ev.data;
}

function onCompositionEnd(ev: CompositionEvent) {
	imeText.value = '';
	justEndedComposition.value = true;
}

const pastedFileName = 'yyyy-MM-dd HH-mm-ss [{{number}}]';

async function onPaste(ev: ClipboardEvent) {
	if (props.mock) return;
	if (ev.clipboardData == null) return;
	if (textareaEl.value == null) return;

	let pastedFiles: File[] = [];
	for (const { item, i } of Array.from(ev.clipboardData.items, (data, x) => ({ item: data, i: x }))) {
		if (item.kind === 'file') {
			const file = item.getAsFile();
			if (!file) continue;
			const lio = file.name.lastIndexOf('.');
			const ext = lio >= 0 ? file.name.slice(lio) : '';
			const formattedName = `${formatTimeString(new Date(file.lastModified), pastedFileName).replace(/{{number}}/g, `${i + 1}`)}${ext}`;
			const renamedFile = new File([file], formattedName, { type: file.type });
			pastedFiles.push(renamedFile);
		}
	}
	if (pastedFiles.length > 0) {
		ev.preventDefault();
		media.addLocalFiles(pastedFiles);
		return;
	}

	const paste = ev.clipboardData.getData('text');

	if (!renoteTargetNote.value && !quoteId.value && paste.startsWith(url + '/notes/')) {
		ev.preventDefault();

		const { canceled } = await os.confirm({
			type: 'info',
			text: i18n.ts.quoteQuestion,
		});

		if (canceled) {
			textInput.insertText(paste);
			return;
		}

		quoteId.value = paste.substring(url.length).match(/^\/notes\/(.+?)\/?$/)?.[1] ?? null;
	}

	if (paste.length > 1000) {
		ev.preventDefault();

		const { canceled } = await os.confirm({
			type: 'info',
			text: i18n.ts.attachAsFileQuestion,
		});

		if (canceled) {
			textInput.insertText(paste);
			return;
		}

		const fileName = formatTimeString(new Date(), pastedFileName).replace(/{{number}}/g, '0');
		const file = new File([paste], `${fileName}.txt`, { type: 'text/plain' });
		media.addLocalFiles([file]);
	}
}

function onDragover(ev: DragEvent) {
	if (ev.dataTransfer == null) return;
	if (ev.dataTransfer.items[0] == null) return;

	const isFile = ev.dataTransfer.items[0].kind === 'file';
	if (isFile || checkDragDataType(ev, ['driveFiles'])) {
		ev.preventDefault();
		draghover.value = true;
		switch (ev.dataTransfer.effectAllowed) {
			case 'all':
			case 'uninitialized':
			case 'copy':
			case 'copyLink':
			case 'copyMove':
				ev.dataTransfer.dropEffect = 'copy';
				break;
			case 'linkMove':
			case 'move':
				ev.dataTransfer.dropEffect = 'move';
				break;
			default:
				ev.dataTransfer.dropEffect = 'none';
				break;
		}
	}
}

function onDragenter() {
	draghover.value = true;
}

function onDragleave() {
	draghover.value = false;
}

function onDrop(ev: DragEvent): void {
	draghover.value = false;

	// ファイルだったら
	if (ev.dataTransfer && ev.dataTransfer.files.length > 0) {
		ev.preventDefault();
		media.addLocalFiles(Array.from(ev.dataTransfer.files));
		return;
	}

	//#region ドライブのファイル
	{
		const droppedData = getDragData(ev, 'driveFiles');
		if (droppedData != null) {
			media.addDriveFiles(droppedData);
			ev.preventDefault();
		}
	}
	//#endregion
}

function saveDraft() {
	if (isEditing.value || props.instant || props.mock || localDraftWriteBlocked || suppressDraftSave) return;

	const saved = localDrafts.save(draftKeys.value.key, sessionContext.accountId, composerSession.snapshot(), {
		poll: poll.value,
		visibleUserIds: visibleUsers.value.map(user => user.id),
		reactionAcceptance: reactionAcceptance.value,
		scheduledAt: scheduledAt.value,
	});
	if (!saved) {
		localDraftWriteBlocked = true;
		void os.alert({ type: 'warning', text: i18n.ts._postForm.localDraftUnavailable });
	}
}

function deleteDraft() {
	if (localDrafts.remove(draftKeys.value.key)) localDraftWriteBlocked = false;
}

async function restoreLocalDraft(): Promise<ComposerDraftV1 | null> {
	const keys = draftKeys.value;
	const snapshot = composerSession.snapshot();
	let result = localDrafts.load({ ...keys, accountId: sessionContext.accountId, snapshot });

	if (result.status === 'legacy-unscoped') {
		const { canceled } = await os.confirm({
			type: 'warning',
			text: i18n.ts._postForm.unscopedDraftConfirm,
		});
		if (canceled) return null;
		result = localDrafts.adoptLegacy({
			key: keys.key,
			legacyKey: keys.legacyKey,
			accountId: sessionContext.accountId,
			snapshot,
			legacy: result.legacy,
		});
	}

	if (result.status === 'loaded') return result.draft;
	if (result.status === 'incompatible' || result.status === 'storage-error') {
		localDraftWriteBlocked = true;
		await os.alert({ type: 'warning', text: i18n.ts._postForm.localDraftUnavailable });
	}
	return null;
}

function applyLocalDraft(draft: ComposerDraftV1) {
	text.value = draft.snapshot.state.text;
	useCw.value = draft.snapshot.state.useCw;
	cw.value = draft.snapshot.state.cw;
	visibility.value = draft.snapshot.state.visibility;
	localOnly.value = draft.snapshot.state.localOnly;
	media.replaceFiles(draft.snapshot.state.files.filter(file => file != null));
	if (draft.poll) poll.value = draft.poll;
	if (draft.visibleUserIds.length > 0) {
		misskeyApi('users/show', { userIds: draft.visibleUserIds }).then(users => {
			users.forEach(user => pushVisibleUser(user));
		});
	}
	quoteId.value = draft.snapshot.context.quoteId;
	reactionAcceptance.value = draft.reactionAcceptance;
	scheduledAt.value = draft.scheduledAt;
}

async function saveServerDraft(options: {
	isActuallyScheduled?: boolean;
} = {}) {
	return await os.apiWithDialog(serverDraftId.value == null ? 'notes/drafts/create' : 'notes/drafts/update', {
		...(serverDraftId.value == null ? {} : { draftId: serverDraftId.value }),
		text: text.value,
		cw: useCw.value ? cw.value || null : null,
		visibility: visibility.value,
		localOnly: localOnly.value,
		hashtag: hashtags.value,
		fileIds: media.getFileIds(),
		poll: poll.value,
		visibleUserIds: visibleUsers.value.map(x => x.id),
		renoteId: renoteTargetNote.value ? renoteTargetNote.value.id : quoteId.value ? quoteId.value : null,
		replyId: replyTargetNote.value ? replyTargetNote.value.id : null,
		channelId: targetChannel.value ? targetChannel.value.id : null,
		reactionAcceptance: reactionAcceptance.value,
		scheduledAt: scheduledAt.value,
		isActuallyScheduled: options.isActuallyScheduled ?? false,
	});
}

function pollChanged(original: Misskey.entities.Note['poll'] | null | undefined, next: PollEditorModelValue | null): boolean {
	if (original == null || next == null) return (original == null) !== (next == null);
	if (original.multiple !== next.multiple) return true;
	if (original.choices.length !== next.choices.length) return true;
	if (original.choices.some((choice, i) => choice.text !== next.choices[i])) return true;
	const expiresAt = original.expiresAt != null ? new Date(original.expiresAt).getTime() : null;
	return expiresAt !== next.expiresAt;
}

function pollView(next: PollEditorModelValue | null): Misskey.entities.Note['poll'] {
	if (next == null) return null;
	return {
		expiresAt: next.expiresAt != null ? new Date(next.expiresAt).toISOString() : null,
		multiple: next.multiple,
		choices: next.choices.map(text => ({ text, votes: 0, isVoted: false })),
	};
}

async function submitEdit() {
	try {
		if (uploader.items.value.some(x => x.uploaded == null)) {
			await uploadFiles();
			if (uploader.items.value.some(x => x.uploaded == null)) return;
		}

		if (hasBlockingComposerIssues(validationIssues.value)) return;

		const note = props.editNote;
		if (note == null) return;
		const fileIds = media.getFileIds();
		const request = buildComposerEditRequest({
			noteId: note.id,
			text: text.value,
			fileIds,
			poll: poll.value == null ? null : {
				choices: poll.value.choices,
				multiple: poll.value.multiple,
				expiresAt: poll.value.expiresAt,
			},
			useCw: useCw.value,
			cw: cw.value,
		});

		posting.value = true;
		publishLifecycle.transition('publishing');
		await editNote(request);

		const patch: NoteEditedPatch = {
			text: request.text,
			cw: request.cw,
			fileIds,
			files: files.value.map(file => ({ ...file })),
			updatedAt: new Date().toISOString(),
		};
		if (pollChanged(note.poll, poll.value)) {
			patch.poll = pollView(poll.value);
		}
		globalEvents.emit('noteEdited', note.id, patch);

		posted.value = true;
		publishLifecycle.transition('success');
		nextTick(() => {
			posting.value = false;
			emit('posted');
		});
	} catch (err) {
		posting.value = false;
		publishLifecycle.transition('failure');
		const error = err as { message: string; id?: string };
		os.alert({
			type: 'error',
			text: error.message + '\n' + error.id,
		});
	} finally {
		publishLifecycle.finish({ keepSuccess: posted.value });
	}
}

function isAnnoying(text: string): boolean {
	return text.includes('$[x2') ||
		text.includes('$[x3') ||
		text.includes('$[x4') ||
		text.includes('$[scale') ||
		text.includes('$[position');
}

async function uploadFiles() {
	await media.upload();
}

async function post(ev?: PointerEvent) {
	if (!canPost.value || !publishLifecycle.begin()) return;

	if (ev != null) {
		const el = (ev.currentTarget ?? ev.target) as HTMLElement | null;

		if (el && prefer.s.animation) {
			const rect = el.getBoundingClientRect();
			const x = rect.left + (el.offsetWidth / 2);
			const y = rect.top + (el.offsetHeight / 2);
			const { dispose } = os.popup(MkRippleEffect, { x, y }, {
				end: () => dispose(),
			});
		}
	}

	if (isEditing.value) {
		await submitEdit();
		return;
	}

	try {
		if (scheduledAt.value != null) {
			if (uploader.items.value.some(x => x.uploaded == null)) {
				await uploadFiles();

				// アップロード失敗したものがあったら中止
				if (uploader.items.value.some(x => x.uploaded == null)) {
					return;
				}
			}

			await postAsScheduled();
			clear();
			publishLifecycle.transition('success');
			return;
		}

		if (props.mock) return;

		if (visibility.value === 'public' && (
			(useCw.value && cw.value != null && cw.value.trim() !== '' && isAnnoying(cw.value)) || // CWが迷惑になる場合
			((!useCw.value || cw.value == null || cw.value.trim() === '') && text.value != null && text.value.trim() !== '' && isAnnoying(text.value)) // CWが無い かつ 本文が迷惑になる場合
		)) {
			const { canceled, result } = await os.actions({
				type: 'warning',
				text: i18n.ts.thisPostMayBeAnnoying,
				actions: [{
					value: 'home',
					text: i18n.ts.thisPostMayBeAnnoyingHome,
					primary: true,
				}, {
					value: 'cancel',
					text: i18n.ts.thisPostMayBeAnnoyingCancel,
				}, {
					value: 'ignore',
					text: i18n.ts.thisPostMayBeAnnoyingIgnore,
				}],
			});

			if (canceled) return;
			if (result === 'cancel') return;
			if (result === 'home') {
				visibility.value = 'home';
			}
		}

		if (uploader.items.value.some(x => x.uploaded == null)) {
			await uploadFiles();

			// アップロード失敗したものがあったら中止
			if (uploader.items.value.some(x => x.uploaded == null)) {
				return;
			}
		}

		if (hasBlockingComposerIssues(validationIssues.value)) return;

		let postData = buildComposerPostRequest({
			text: text.value,
			fileIds: files.value.length > 0 ? media.getFileIds() : [],
			replyId: replyTargetNote.value?.id ?? null,
			renoteId: renoteTargetNote.value?.id ?? quoteId.value,
			channelId: targetChannel.value?.id ?? null,
			poll: poll.value,
			lottery: lotteryEnabled.value && lotteryConfigValid.value ? {
				endsAt: new Date(lotteryEndsAt.value).getTime(),
				winnerCount: lotteryWinnerCount.value,
			} satisfies NoteLotteryOptions : null,
			useCw: useCw.value,
			cw: cw.value,
			localOnly: localOnly.value,
			visibility: visibility.value,
			visibleUserIds: visibleUsers.value.map(user => user.id),
			reactionAcceptance: reactionAcceptance.value,
			withHashtags: withHashtags.value,
			hashtags: hashtags.value ?? '',
		});

		// plugin
		const notePostInterruptors = getPluginHandlers('note_post_interruptor');
		if (notePostInterruptors.length > 0) {
			for (const interruptor of notePostInterruptors) {
				try {
					postData = await interruptor.handler(deepClone(postData)) as typeof postData;
				} catch (err) {
					console.error(err);
				}
			}
		}

		let token: string | undefined = undefined;

		if (postAccount.value) {
			const storedAccounts = await getAccounts();
			const storedAccount = storedAccounts.find(x => x.id === postAccount.value?.id);
			if (storedAccount && storedAccount.token != null) {
				token = storedAccount.token;
			} else {
				await os.alert({
					type: 'error',
					text: 'cannot find the token of the selected account.',
				});
				return;
			}
		}

		posting.value = true;
		publishLifecycle.transition('publishing');
		const res = await createNote(postData, token);
		if (props.freezeAfterPosted) {
			posted.value = true;
		} else {
			clear();
		}

		globalEvents.emit('notePosted', res.createdNote);
		publishLifecycle.transition('success');

		nextTick(() => {
			deleteDraft();
			emit('posted');
			if (postData.text && postData.text !== '') {
				const hashtags_ = mfm.parse(postData.text).map(x => x.type === 'hashtag' && x.props.hashtag).filter(x => x) as string[];
				const storedHashtags = miLocalStorage.getItemAsJson('hashtags');
				const history = Array.isArray(storedHashtags) ? storedHashtags.filter((tag): tag is string => typeof tag === 'string') : [];
				miLocalStorage.setItem('hashtags', JSON.stringify(unique(hashtags_.concat(history))));
			}
			posting.value = false;
			postAccount.value = null;

			incNotesCount();
			if (notesCount === 1) {
				claimAchievement('notes1');
			}

			const text = postData.text ?? '';
			const lowerCase = text.toLowerCase();
			if ((lowerCase.includes('love') || lowerCase.includes('❤')) && (lowerCase.includes('miuno') || lowerCase.includes('misskey'))) {
				claimAchievement('iLoveMisskey');
			}
			if ([
				'https://youtu.be/Efrlqw8ytg4',
				'https://www.youtube.com/watch?v=Efrlqw8ytg4',
				'https://m.youtube.com/watch?v=Efrlqw8ytg4',

				'https://youtu.be/XVCwzwxdHuA',
				'https://www.youtube.com/watch?v=XVCwzwxdHuA',
				'https://m.youtube.com/watch?v=XVCwzwxdHuA',

				'https://open.spotify.com/track/3Cuj0mZrlLoXx9nydNi7RB',
				'https://open.spotify.com/track/7anfcaNPQWlWCwyCHmZqNy',
				'https://open.spotify.com/track/5Odr16TvEN4my22K9nbH7l',
				'https://open.spotify.com/album/5bOlxyl4igOrp2DwVQxBco',
			].some(url => text.includes(url))) {
				claimAchievement('brainDiver');
			}

			if (renoteTargetNote.value && (renoteTargetNote.value.userId === $i.id) && text.length > 0) {
				claimAchievement('selfQuote');
			}

			const date = new Date();
			const h = date.getHours();
			const m = date.getMinutes();
			const s = date.getSeconds();
			if (h >= 0 && h <= 3) {
				claimAchievement('postedAtLateNight');
			}
			if (m === 0 && s === 0) {
				claimAchievement('postedAt0min0sec');
			}

			if (serverDraftId.value != null) {
				misskeyApi('notes/drafts/delete', { draftId: serverDraftId.value });
			}
		});
	} catch (err) {
		posting.value = false;
		publishLifecycle.transition('failure');
		const error = err as { message: string; id?: string };
		os.alert({
			type: 'error',
			text: error.message + '\n' + error.id,
		});
	} finally {
		publishLifecycle.finish({ keepSuccess: posted.value });
	}
}

async function postAsScheduled() {
	if (props.mock) return;

	await saveServerDraft({
		isActuallyScheduled: true,
	});
}

function cancel() {
	emit('cancel');
}

function insertMention() {
	os.selectUser({ localOnly: localOnly.value, includeSelf: true }).then(user => {
		if (textareaEl.value == null) return;
		textInput.insertText('@' + Misskey.acct.toString(user) + ' ');
	});
}

async function insertEmoji(ev: PointerEvent) {
	textAreaReadOnly.value = true;
	const target = ev.currentTarget ?? ev.target;
	if (target == null) return;

	// emojiPickerはダイアログが閉じずにtextareaとやりとりするので、
	// focustrapをかけているとinsertTextAtCursorが効かない
	// そのため、投稿フォームのテキストに直接注入する
	// See: https://github.com/misskey-dev/misskey/pull/14282
	//      https://github.com/misskey-dev/misskey/issues/14274

	const initialSelection = textInput.getSelection();
	let pos = initialSelection.start;
	let posEnd = initialSelection.end;
	emojiPicker.show(
		target as HTMLElement,
		emoji => {
			textInput.replaceRange({ start: pos, end: posEnd }, emoji);
			pos += emoji.length;
			posEnd += emoji.length;
		},
		() => {
			textAreaReadOnly.value = false;
			nextTick(() => {
				if (textareaEl.value) {
					textInput.focus();
					textInput.setSelection({ start: pos, end: posEnd });
				}
			});
		},
	);
}

async function insertMfmFunction(ev: PointerEvent) {
	if (textareaEl.value == null) return;
	const initialSelection = textInput.getSelection();
	let pos = initialSelection.start;
	let posEnd = initialSelection.end;
	mfmFunctionPicker(
		ev.currentTarget ?? ev.target,
		(tag) => {
			const result = textInput.wrapRange({ start: pos, end: posEnd }, `$[${tag} `, ']');
			pos = result.selection.start;
			posEnd = result.selection.end;
		},
		() => {
			nextTick(() => {
				if (textareaEl.value) {
					textInput.focus();
					textInput.setSelection({ start: pos, end: posEnd });
				}
			});
		},
	);
}

function showActions(ev: PointerEvent) {
	os.popupMenu(postFormActions.map(action => ({
		text: action.title,
		action: () => {
			action.handler({
				text: text.value,
				cw: cw.value,
			}, (key, value) => {
				if (typeof key !== 'string' || typeof value !== 'string') return;
				if (key === 'text') { text.value = value; }
				if (key === 'cw') { useCw.value = value !== null; cw.value = value; }
			});
		},
	})), ev.currentTarget ?? ev.target);
}

const postAccount = ref<Misskey.entities.UserDetailed | null>(null);

async function openAccountMenu(ev: PointerEvent) {
	if (props.mock || isEditing.value) return;

	function showDraftsDialog(scheduled: boolean) {
		const { dispose } = os.popup(defineAsyncComponent(() => import('@/components/MkNoteDraftsDialog.vue')), {
			scheduled,
		}, {
			restore: async (draft: Misskey.entities.NoteDraft) => {
				text.value = draft.text ?? '';
				useCw.value = draft.cw != null;
				cw.value = draft.cw ?? null;
				visibility.value = draft.visibility;
				localOnly.value = draft.localOnly ?? false;
				media.replaceFiles(draft.files ?? []);
				hashtags.value = draft.hashtag ?? '';
				if (draft.hashtag) withHashtags.value = true;
				if (draft.poll) {
					// 投票を一時的に空にしないと反映されないため
					poll.value = null;
					nextTick(() => {
						poll.value = {
							choices: draft.poll!.choices,
							multiple: draft.poll!.multiple,
							expiresAt: draft.poll!.expiresAt ? (new Date(draft.poll!.expiresAt)).getTime() : null,
							expiredAfter: null,
						};
					});
				}
				if (draft.visibleUserIds) {
					misskeyApi('users/show', { userIds: draft.visibleUserIds }).then(users => {
						users.forEach(u => pushVisibleUser(u));
					});
				}
				quoteId.value = draft.renoteId ?? null;
				renoteTargetNote.value = draft.renote ?? null;
				replyTargetNote.value = draft.reply ?? null;
				reactionAcceptance.value = draft.reactionAcceptance;
				scheduledAt.value = draft.scheduledAt ?? null;
				if (draft.channel) targetChannel.value = draft.channel as unknown as Misskey.entities.Channel;

				visibleUsers.value = [];
				draft.visibleUserIds?.forEach(uid => {
					if (!visibleUsers.value.some(u => u.id === uid)) {
						misskeyApi('users/show', { userId: uid }).then(user => {
							pushVisibleUser(user);
						});
					}
				});

				serverDraftId.value = draft.id;
			},
			cancel: () => {

			},
			closed: () => {
				dispose();
			},
		});
	}

	const items = await getAccountMenu({
		withExtraOperation: false,
		includeCurrentAccount: true,
		active: postAccount.value != null ? postAccount.value.id : $i.id,
		onChoose: (account) => {
			if (account.id === $i.id) {
				postAccount.value = null;
			} else {
				postAccount.value = account;
			}
		},
	});

	os.popupMenu([{
		type: 'button',
		text: i18n.ts._drafts.listDrafts,
		icon: 'ti ti-cloud-download',
		action: () => {
			showDraftsDialog(false);
		},
	}, {
		type: 'button',
		text: i18n.ts._drafts.listScheduledNotes,
		icon: 'ti ti-clock-down',
		action: () => {
			showDraftsDialog(true);
		},
	}, { type: 'divider' }, ...items], (ev.currentTarget ?? ev.target ?? undefined) as HTMLElement | undefined);
}

function showPerUploadItemMenu(item: UploaderItem, ev: PointerEvent) {
	const menu = uploader.getMenu(item);
	os.popupMenu(menu, ev.currentTarget ?? ev.target);
}

function showPerUploadItemMenuViaContextmenu(item: UploaderItem, ev: PointerEvent) {
	const menu = uploader.getMenu(item);
	os.contextMenu(menu, ev);
}

async function schedule() {
	const { canceled, result } = await os.inputDatetime({
		title: i18n.ts.schedulePost,
	});
	if (canceled) return;
	if (result.getTime() <= Date.now()) return;

	scheduledAt.value = result.getTime();
}

function cancelSchedule() {
	scheduledAt.value = null;
}

function showTour() {
	if (textareaEl.value == null ||
		footerEl.value == null ||
		accountMenuEl.value == null ||
		visibilityButton.value == null ||
		otherSettingsButton.value == null ||
		submitButtonEl.value == null) {
		return;
	}

	startTour([{
		element: textareaEl.value,
		title: i18n.ts._postForm._howToUse.content_title,
		description: i18n.ts._postForm._howToUse.content_description,
	}, {
		element: footerEl.value,
		title: i18n.ts._postForm._howToUse.toolbar_title,
		description: i18n.ts._postForm._howToUse.toolbar_description,
	}, {
		element: accountMenuEl.value,
		title: i18n.ts._postForm._howToUse.account_title,
		description: i18n.ts._postForm._howToUse.account_description,
	}, {
		element: visibilityButton.value,
		title: i18n.ts._postForm._howToUse.visibility_title,
		description: i18n.ts._postForm._howToUse.visibility_description,
	}, {
		element: otherSettingsButton.value,
		title: i18n.ts._postForm._howToUse.menu_title,
		description: i18n.ts._postForm._howToUse.menu_description,
	}, {
		element: submitButtonEl.value,
		title: i18n.ts._postForm._howToUse.submit_title,
		description: i18n.ts._postForm._howToUse.submit_description,
	}]).then(() => {
		closeTip('postForm');
	});
}

onMounted(() => {
	if (props.autofocus) {
		focus();

		nextTick(() => {
			focus();
		});
	}

	if (textareaEl.value) textAutocomplete = new Autocomplete(textareaEl.value, text);
	if (cwInputEl.value) cwAutocomplete = new Autocomplete(cwInputEl.value, cw);
	if (hashtagsInputEl.value) hashtagAutocomplete = new Autocomplete(hashtagsInputEl.value, hashtags);

	nextTick(async () => {
		// 書きかけの投稿を復元
		if (!isEditing.value && !props.instant && !props.mention && !props.specified && !props.mock) {
			const draft = await restoreLocalDraft();
			if (draft != null) applyLocalDraft(draft);
		}

		// 編集時の初期値
		if (sessionContext.editNote) {
			const init = sessionContext.editNote;
			text.value = init.text ? init.text : '';
			useCw.value = init.cw != null;
			cw.value = init.cw ?? null;
			visibility.value = init.visibility;
			localOnly.value = init.localOnly ?? false;
			media.replaceFiles(init.files ?? []);
			if (init.poll) {
				poll.value = {
					choices: init.poll.choices.map(x => x.text),
					multiple: init.poll.multiple,
					expiresAt: init.poll.expiresAt ? (new Date(init.poll.expiresAt)).getTime() : null,
					expiredAfter: null,
				};
			}
			if (init.visibleUserIds) {
				misskeyApi('users/show', { userIds: init.visibleUserIds }).then(users => {
					users.forEach(u => pushVisibleUser(u));
				});
			}
			quoteId.value = renoteTargetNote.value ? renoteTargetNote.value.id : null;
			reactionAcceptance.value = init.reactionAcceptance;
		}

		if (!isEditing.value) watchForDraft();
	});
});

onBeforeUnmount(() => {
	uploader.abortAll();
	if (textAutocomplete) {
		textAutocomplete.detach();
	}
	if (cwAutocomplete) {
		cwAutocomplete.detach();
	}
	if (hashtagAutocomplete) {
		hashtagAutocomplete.detach();
	}
});

async function canClose() {
	if (!uploader.allItemsUploaded.value) {
		const { canceled } = await os.confirm({
			type: 'question',
			text: i18n.ts._postForm.quitInspiteOfThereAreUnuploadedFilesConfirm,
			okText: i18n.ts.yes,
			cancelText: i18n.ts.no,
		});
		if (canceled) return false;
	}

	return true;
}

defineExpose({
	clear,
	abortUploader: () => uploader.abortAll(),
	canClose,
});
</script>

<style lang="scss" module>
.root {
	position: relative;
	container-type: inline-size;
}

//#region header
.header {
	z-index: 1000;
	min-height: 50px;
	display: flex;
	flex-wrap: nowrap;
	gap: 4px;
}

.headerLeft {
	display: flex;
	flex: 1;
	flex-wrap: nowrap;
	align-items: center;
	gap: 6px;
	padding-left: 12px;
}

.cancel {
	padding: 8px;
}

.avatar {
	display: block;
	width: 28px;
	height: 28px;
	margin: auto;
	object-fit: cover;
}

.headerRight {
	display: flex;
	min-height: 48px;
	font-size: 0.9em;
	flex-wrap: nowrap;
	align-items: center;
	margin-left: auto;
	gap: 4px;
	overflow: clip;
	padding-left: 4px;
}

.submit {
	margin: 12px 12px 12px 6px;
	vertical-align: bottom;

	&:focus-visible {
		outline: none;

		> .submitInner {
			outline: 2px solid var(--MI_THEME-fgOnAccent);
			outline-offset: -4px;
		}
	}

	&:disabled {
		opacity: 0.7;
	}

	&.posting {
		cursor: wait;
	}

	&:not(:disabled):hover {
		> .submitInner {
			background: linear-gradient(90deg, hsl(from var(--MI_THEME-accent) h s calc(l + 5)), hsl(from var(--MI_THEME-accent) h s calc(l + 5)));
		}
	}

	&:not(:disabled):active {
		> .submitInner {
			background: linear-gradient(90deg, hsl(from var(--MI_THEME-accent) h s calc(l + 5)), hsl(from var(--MI_THEME-accent) h s calc(l + 5)));
		}
	}
}

.colorBar {
	position: absolute;
	top: 0px;
	left: 12px;
	width: 5px;
	height: 100% ;
	border-radius: 999px;
	pointer-events: none;
}

.submitInner {
	padding: 0 12px;
	line-height: 34px;
	font-weight: bold;
	border-radius: 6px;
	min-width: 90px;
	box-sizing: border-box;
	color: var(--MI_THEME-fgOnAccent);
	background: linear-gradient(90deg, var(--MI_THEME-buttonGradateA), var(--MI_THEME-buttonGradateB));
}

.headerRightItem {
	margin: 0;
	padding: 8px;
	border-radius: 6px;

	&:hover {
		background: light-dark(rgba(0, 0, 0, 0.05), rgba(255, 255, 255, 0.05));
	}

	&:disabled {
		background: none;
	}

	&.danger {
		color: #ff2a2a;
	}
}

.headerRightButtonText {
	padding-left: 6px;
}

.visibility {
	overflow: clip;
	text-overflow: ellipsis;
	white-space: nowrap;
	max-width: 210px;

	&:enabled {
		> .headerRightButtonText {
			opacity: 0.8;
		}
	}
}
//#endregion

.preview {
	padding: 16px 20px 0 20px;
	min-height: 75px;
	max-height: 150px;
	overflow: auto;
	background-size: auto auto;
}

.pollEditNotice {
	margin: 8px 16px 0;
}

html[data-color-scheme=dark] .preview {
	background-image: repeating-linear-gradient(135deg, transparent, transparent 5px, #0004 5px, #0004 10px);
}

html[data-color-scheme=light] .preview {
	background-image: repeating-linear-gradient(135deg, transparent, transparent 5px, #00000005 5px, #00000005 10px);
}

.targetNote {
	padding: 0 20px 16px 20px;
}

.withQuote {
	margin: 0 0 8px 0;
	color: var(--MI_THEME-accent);
}

.toSpecified {
	padding: 6px 24px;
	margin-bottom: 8px;
	overflow: auto;
	white-space: nowrap;
}

.visibleUsers {
	display: inline;
	top: -1px;
	font-size: 14px;
}

.visibleUser {
	margin-right: 14px;
	padding: 8px 0 8px 8px;
	border-radius: 8px;
	background: light-dark(rgba(0, 0, 0, 0.1), rgba(255, 255, 255, 0.1));
}

.hasNotSpecifiedMentions {
	margin: 0 20px 16px 20px;
}

.scheduledAt {
	margin: 0 20px 16px 20px;
}

.showHowToUse {
	margin: 0 20px 16px 20px;
}

.cw,
.hashtags,
.text {
	display: block;
	box-sizing: border-box;
	padding: 0 24px;
	margin: 0;
	width: 100%;
	font-size: 110%;
	border: none;
	border-radius: 0;
	background: transparent;
	color: var(--MI_THEME-fg);
	font-family: inherit;

	&:focus {
		outline: none;
	}

	&:disabled {
		opacity: 0.5;
	}
}

.cwOuter {
	width: 100%;
	position: relative;
}

.cw {
	z-index: 1;
	padding-bottom: 8px;
	border-bottom: solid 0.5px var(--MI_THEME-divider);
}

.cwTextCount {
	position: absolute;
	top: 0;
	right: 2px;
	padding: 2px 6px;
	font-size: .9em;
	color: var(--MI_THEME-warn);
	border-radius: 6px;
	max-width: 100%;
	min-width: 1.6em;
	text-align: center;

	&.cwTextOver {
		color: #ff2a2a;
	}
}

.hashtags {
	z-index: 1;
	padding-top: 8px;
	padding-bottom: 8px;
	border-top: solid 0.5px var(--MI_THEME-divider);
}

.textOuter {
	width: 100%;
	position: relative;

	&.withCw {
		padding-top: 8px;
	}
}

.text {
	max-width: 100%;
	min-width: 100%;
	width: 100%;
	min-height: 90px;
	max-height: 500px;
	field-sizing: content;
}

.textCount {
	position: absolute;
	top: 0;
	right: 2px;
	padding: 4px 6px;
	font-size: .9em;
	color: var(--MI_THEME-warn);
	border-radius: 6px;
	min-width: 1.6em;
	text-align: center;

	&.textOver {
		color: #ff2a2a;
	}
}

.footer {
	display: flex;
	padding: 0 16px 16px 16px;
	font-size: 1em;
}

.previewButtonActive {
	color: var(--MI_THEME-accent);
}

.lottery {
	margin: 0 16px 12px;
	padding: 8px 12px;
}

.lotteryFields {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 8px 12px;
}

.lotteryError {
	grid-column: 1 / -1;
	margin: 0;
	color: var(--MI_THEME-warn);
	font-size: .85em;
}

.lotteryFields label {
	display: grid;
	gap: 6px;
	min-width: 0;
}

.lotteryInput {
	box-sizing: border-box;
	min-width: 0;
	width: 100%;
	padding: 8px;
	color: var(--MI_THEME-fg);
	background: var(--MI_THEME-panel);
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 8px;
}

@container (max-width: 420px) {
	.lotteryFields {
		grid-template-columns: 1fr;
	}
}

@container (max-width: 500px) {
	.headerRight {
		font-size: .9em;
	}

	.headerRightButtonText {
		display: none;
	}

	.visibility {
		overflow: initial;
	}

	.submit {
		margin: 8px 8px 8px 4px;
	}

	.toSpecified {
		padding: 6px 16px;
	}

	.preview {
		padding: 16px 14px 0 14px;
	}
	.cw,
	.hashtags,
	.text {
		padding: 0 16px;
	}

	.text {
		min-height: 80px;
	}

	.footer {
		padding: 0 8px 8px 8px;
	}
}

@container (max-width: 350px) {
	.footer {
		font-size: 0.9em;
	}

	.headerRight {
		gap: 0;
	}

}
</style>
