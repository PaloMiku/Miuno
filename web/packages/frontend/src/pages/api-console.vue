<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 700px;">
		<div class="_gaps_m">
			<div class="_gaps_m">
				<MkInput v-model="endpoint" :datalist="endpoints" @update:modelValue="onEndpointChange()">
					<template #label>Endpoint</template>
				</MkInput>
				<MkTextarea v-model="body" code>
					<template #label>Params (JSON or JSON5)</template>
				</MkTextarea>
				<MkSwitch v-model="withCredential">
					With credential
				</MkSwitch>
				<MkButton primary :disabled="sending" @click="send">
					<template v-if="sending"><MkEllipsis/></template>
					<template v-else><i class="ti ti-send"></i> Send</template>
				</MkButton>
			</div>
			<div v-if="res">
				<MkTextarea v-model="res" code readonly tall>
					<template #label>Response</template>
				</MkTextarea>
			</div>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref, computed } from 'vue';
import JSON5 from 'json5';
import type { Endpoints } from 'misskey-js';
import MkButton from '@/components/MkButton.vue';
import MkInput from '@/components/MkInput.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { url } from '@@/js/config.js';
import { MIUNO_API_BASE, operations } from '../../../../../sdk/typescript/src/miuno.js';
import type { OperationName, OperationSpec } from '../../../../../sdk/typescript/src/miuno.js';
import { misskeyApi, pendingApiRequestsCount } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';

type OpenApiSchema = {
	type?: string | string[];
	default?: unknown;
	$ref?: string;
	properties?: Record<string, OpenApiSchema>;
	oneOf?: OpenApiSchema[];
	anyOf?: OpenApiSchema[];
	allOf?: OpenApiSchema[];
};

type OpenApiOperation = {
	parameters?: { name: string; schema: OpenApiSchema }[];
	requestBody?: { content?: Record<string, { schema?: OpenApiSchema }> };
};

type OpenApiDocument = {
	paths?: Record<string, Record<string, OpenApiOperation>>;
	components?: { schemas?: Record<string, OpenApiSchema> };
};

const body = ref('{}');
const endpoint = ref('');
const endpoints = ref<OperationName[]>(Object.keys(operations).sort() as OperationName[]);
const sending = ref(false);
const res = ref('');
const withCredential = ref(true);

pendingApiRequestsCount.value++;
const openApiDocument = window.fetch(new URL(`${MIUNO_API_BASE}/openapi.json`, url), {
	method: 'GET',
	credentials: 'omit',
	cache: 'default',
}).then(async (response) => {
	if (!response.ok) return null;
	return await response.json() as OpenApiDocument;
}).catch(() => null).finally(() => {
	pendingApiRequestsCount.value--;
});

function defaultValue(schema: OpenApiSchema | undefined, components: Record<string, OpenApiSchema>, depth = 0): unknown {
	if (schema == null || depth > 12) return null;
	if (Object.hasOwn(schema, 'default')) return schema.default;
	if (schema.$ref != null) {
		const componentName = schema.$ref.split('/').at(-1);
		if (componentName != null && components[componentName] != null) {
			return defaultValue(components[componentName], components, depth + 1);
		}
	}
	const alternative = schema.oneOf?.[0] ?? schema.anyOf?.[0] ?? schema.allOf?.[0];
	if (alternative != null) return defaultValue(alternative, components, depth + 1);
	const type = Array.isArray(schema.type) ? schema.type.find(value => value !== 'null') : schema.type;
	switch (type) {
		case 'string': return '';
		case 'number':
		case 'integer': return 0;
		case 'boolean': return false;
		case 'array': return [];
		case 'object': return {};
		case 'null': return null;
		default: return null;
	}
}

function operationFor(document: OpenApiDocument | null, spec: OperationSpec): OpenApiOperation | undefined {
	return document?.paths?.[`${MIUNO_API_BASE}${spec.path}`]?.[spec.method.toLowerCase()];
}

function send() {
	sending.value = true;
	const requestBody = JSON5.parse(body.value);
	misskeyApi(endpoint.value as keyof Endpoints, requestBody, requestBody.i || (withCredential.value ? undefined : null)).then(resp => {
		sending.value = false;
		res.value = JSON5.stringify(resp, null, 2);
	}, err => {
		sending.value = false;
		res.value = JSON5.stringify(err, null, 2);
	});
}

async function onEndpointChange() {
	const name = endpoint.value as OperationName;
	const spec = operations[name];
	if (spec == null) {
		body.value = '{}';
		return;
	}

	const document = await openApiDocument;
	const operation = operationFor(document, spec);
	const components = document?.components?.schemas ?? {};
	const endpointBody: Record<string, unknown> = {};
	for (const param of operation?.parameters ?? []) {
		endpointBody[param.name] = defaultValue(param.schema, components);
	}
	const content = operation?.requestBody?.content ?? {};
	const requestSchema = content['application/json']?.schema ?? Object.values(content).find(media => media.schema != null)?.schema;
	for (const [param, schema] of Object.entries(requestSchema?.properties ?? {})) {
		endpointBody[param] = defaultValue(schema, components);
	}
	for (const param of [...spec.pathParams, ...spec.queryParams, ...spec.bodyParams]) {
		if (!Object.hasOwn(endpointBody, param)) endpointBody[param] = null;
	}
	body.value = JSON5.stringify(endpointBody, null, 2);
}

const headerActions = computed(() => []);

const headerTabs = computed(() => []);

definePage(() => ({
	title: 'API console',
	icon: 'ti ti-terminal-2',
}));
</script>
