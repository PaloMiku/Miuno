<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section :class="[styles.card, !interactive && styles.cardResult]">
	<div v-if="interactive && !submitting" :class="styles.head">
		<span :class="styles.title">{{ t('askUserTitle') }}</span>
	</div>
	<div v-for="(question, index) in step.questions" :key="index" :class="styles.question">
		<div v-if="question.header" :class="styles.header">{{ question.header }}</div>
		<div :class="styles.questionText">{{ question.question }}</div>
		<template v-if="interactive && !submitting">
			<div :class="styles.options" :role="question.multiple ? 'group' : 'radiogroup'">
				<button
					v-for="option in question.options"
					:key="option.label"
					type="button"
					:role="question.multiple ? 'checkbox' : 'radio'"
					:aria-checked="isSelected(index, option.label) ? 'true' : 'false'"
					:class="[styles.option, isSelected(index, option.label) && styles.optionSelected]"
					@click="toggleOption(index, option.label)"
				>
					<span
						:class="[
							styles.marker,
							question.multiple && styles.markerMultiple,
							isSelected(index, option.label) && styles.markerSelected,
						]"
						aria-hidden="true"
					></span>
					<span :class="styles.optionBody">
						<span :class="styles.optionLabel">{{ option.label }}</span>
						<span v-if="option.description" :class="styles.optionDescription">
							{{ option.description }}
						</span>
					</span>
				</button>
			</div>
			<input
				v-if="question.allowOther"
				type="text"
				:class="styles.otherInput"
				:value="custom[index] ?? ''"
				:placeholder="t('askUserOtherPlaceholder')"
				:aria-label="t('askUserOtherPlaceholder')"
				@input="onOtherInput(index, $event, question.multiple)"
			/>
		</template>
		<template v-else>
			<div v-if="answersFor(index).length > 0" :class="styles.answers">
				<span v-for="answer in answersFor(index)" :key="answer" :class="styles.answerChip">
					{{ answer }}
				</span>
			</div>
		</template>
	</div>
	<div v-if="step.status === 'pending'" :class="styles.footer">
		<template v-if="submitting">
			<span :class="styles.statusText">{{ t('askUserSubmitting') }}</span>
		</template>
		<template v-else-if="interactive">
			<button type="button" :class="styles.skipButton" @click="skip">
				{{ t('askUserSkip') }}
			</button>
			<button
				type="button"
				:class="styles.submitButton"
				:disabled="!canSubmit"
				@click="submit"
			>
				{{ t('askUserSubmit') }}
			</button>
		</template>
	</div>
	<div v-else :class="styles.footer">
		<span :class="styles.statusText">
			{{
				step.status === 'answered'
					? t('askUserAnswered')
					: step.status === 'skipped'
						? t('askUserSkipped')
						: step.status === 'expired'
							? t('askUserExpired')
							: t('askUserFailed')
			}}
		</span>
	</div>
</section>
</template>

<script lang="ts" setup>
import { computed, reactive, ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import {
	answerAskUser,
	skipAskUser,
	usePendingAskUser,
} from '../../services/tools/askUser.js';
import styles from './QuestionStep.module.css';
import type { AskUserAnswer } from '../../services/tools/askUser.js';
import type { QuestionStep as QuestionStepType } from '../../services/chat/view.js';

const props = defineProps<{
	step: QuestionStepType
}>();

const t = useTranslate();
const pending = usePendingAskUser((state) => state.pending[props.step.callId]);
const selections = reactive<Record<number, string[]>>({});
const custom = reactive<Record<number, string>>({});
const submitting = ref(false);

const interactive = computed(() => props.step.status === 'pending' && !!pending.value);

const isSelected = (index: number, label: string) =>
	(selections[index] ?? []).includes(label);

const toggleOption = (index: number, label: string) => {
	const question = props.step.questions[index];
	if (!question) return;
	const current = selections[index] ?? [];
	if (question.multiple) {
		selections[index] = current.includes(label)
			? current.filter((item) => item !== label)
			: [...current, label];
		return;
	}
	selections[index] = current.includes(label) && !custom[index]?.trim() ? [] : [label];
	custom[index] = '';
};

const onOtherInput = (index: number, event: Event, multiple: boolean) => {
	const value = (event.target as HTMLInputElement).value;
	custom[index] = value;
	if (!multiple && value.trim()) {
		selections[index] = [];
	}
};

const answers = computed<AskUserAnswer[]>(() =>
	props.step.questions.map((question, index) => {
		const selected = [...(selections[index] ?? [])];
		if (question.allowOther) {
			const other = (custom[index] ?? '').trim();
			if (other) selected.push(other);
		}
		return {
			question: question.question,
			selected: [...new Set(selected)],
		};
	}),
);

const answersFor = (index: number): string[] => {
	if (props.step.status === 'answered') {
		return props.step.answers?.[index]?.selected ?? [];
	}
	return answers.value[index]?.selected ?? [];
};

const canSubmit = computed(() =>
	props.step.questions.every((_, index) => (answers.value[index]?.selected.length ?? 0) > 0),
);

const submit = () => {
	if (!interactive.value || !canSubmit.value || submitting.value) return;
	submitting.value = true;
	if (!answerAskUser(props.step.callId, answers.value)) {
		submitting.value = false;
	}
};

const skip = () => {
	if (!interactive.value || submitting.value) return;
	submitting.value = true;
	if (!skipAskUser(props.step.callId)) {
		submitting.value = false;
	}
};
</script>
