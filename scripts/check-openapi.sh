#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks the descriptions of the API that the instance writes.
#
# .DESCRIPTION
# The instance writes two descriptions out of one registry of the endpoints:
#
#   - /api.json, the compatibility layer that the client of misskey-js and the
#     Misskey clients read, and whose generator reads it as a POST per path;
#   - /api/miuno/v1/openapi.json, the versioned Miuno API, whose paths carry
#     the method the route names and whose parameters move from the body into
#     the path and the query.
#
# The generator of the client cannot read a description it did not expect, so
# both are held to the shape they promise:
#
#   - a JSON document of OpenAPI 3.1 with paths and components;
#   - every path of the compatibility layer holds a POST whose operationId is
#     `post___` followed by the name of the endpoint with the slashes replaced
#     by underscores, and a GET only with an operationId of the same form;
#   - every operation of the versioned API names a method that the route
#     declares, carries an operationId of its own, and declares each `{name}`
#     of its path as a required parameter in the path;
#   - every operation of both answers with a 200 or a 204;
#   - every reference of either document names a component of it.
#
# The command needs no database and no Redis: the endpoints are registered in
# the process that writes the description.
#
# .EXAMPLE
#   bash scripts/check-openapi.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

Compatibility=$(mktemp)
Native=$(mktemp)
trap 'rm -f "$Compatibility" "$Native"' EXIT

(cd "$MIUNO_BACKEND_DIR" && go run ./cmd/miuno api-json) > "$Compatibility"
(cd "$MIUNO_BACKEND_DIR" && go run ./cmd/miuno api-native-json) > "$Native"

python3 - "$Compatibility" "$Native" <<'PY'
import json
import re
import sys

compatibility_path, native_path = sys.argv[1], sys.argv[2]

with open(compatibility_path, encoding='utf-8') as f:
    compatibility = json.load(f)
with open(native_path, encoding='utf-8') as f:
    native = json.load(f)

errors = []


def check_components(doc, label):
    components = (doc.get('components') or {}).get('schemas') or {}
    if not components:
        errors.append(f'{label}: the document holds no component')

    def walk(node):
        if isinstance(node, dict):
            ref = node.get('$ref')
            if isinstance(ref, str):
                prefix = '#/components/schemas/'
                name = ref[len(prefix):] if ref.startswith(prefix) else None
                if name is None or name not in components:
                    errors.append(f'{label}: the reference {ref} names no component')
            for value in node.values():
                walk(value)
        elif isinstance(node, list):
            for value in node:
                walk(value)

    walk(doc)
    return components


def check_document(doc, label):
    if not doc.get('openapi', '').startswith('3.1'):
        errors.append(f'{label}: the document does not name OpenAPI 3.1')
    paths = doc.get('paths') or {}
    if not paths:
        errors.append(f'{label}: the document holds no path')
    return paths


# The compatibility layer: one POST per path, and a GET of the same form.
paths = check_document(compatibility, 'api.json')
components = check_components(compatibility, 'api.json')
seen = set()
for route, item in paths.items():
    name = route.lstrip('/')
    post = item.get('post')
    if post is None:
        errors.append(f'api.json: {route}: no post')
        continue
    operations = [('post', post)]
    if item.get('get') is not None:
        operations.append(('get', item['get']))
    for method, op in operations:
        operation_id = op.get('operationId')
        expected = method + '___' + name.replace('/', '___')
        if operation_id != expected:
            errors.append(f'api.json: {route}: the operation of the {method} is {operation_id!r}, expected {expected!r}')
        if operation_id in seen:
            errors.append(f'api.json: {route}: the operation {operation_id!r} is written twice')
        seen.add(operation_id)
        responses = op.get('responses') or {}
        if '200' not in responses and '204' not in responses:
            errors.append(f'api.json: {route}: the {method} answers with neither 200 nor 204')

# The versioned API: the method of the route, its path parameters, one
# operationId per operation.
native_paths = check_document(native, 'openapi.json')
native_components = check_components(native, 'openapi.json')
native_operations = set()
placeholder = re.compile(r'\{([^}]+)\}')
for route, item in native_paths.items():
    methods = [method for method in item if method in {'get', 'post', 'put', 'patch', 'delete'}]
    if not methods:
        errors.append(f'openapi.json: {route}: no operation')
        continue
    declared = set(placeholder.findall(route))
    for method in methods:
        op = item[method]
        operation_id = op.get('operationId')
        if not operation_id:
            errors.append(f'openapi.json: {route}: the {method} has no operationId')
        elif operation_id in native_operations:
            errors.append(f'openapi.json: {route}: the operation {operation_id!r} is written twice')
        native_operations.add(operation_id)
        responses = op.get('responses') or {}
        if '200' not in responses and '204' not in responses:
            errors.append(f'openapi.json: {route}: the {method} answers with neither 200 nor 204')
        parameters = op.get('parameters') or []
        in_path = {
            parameter.get('name')
            for parameter in parameters
            if parameter.get('in') == 'path' and parameter.get('required') is True
        }
        missing = declared - in_path
        if missing:
            errors.append(f'openapi.json: {route}: the {method} does not declare {sorted(missing)} as required path parameters')
        if not op.get('security'):
            errors.append(f'openapi.json: {route}: the {method} declares no security')

if errors:
    print('check-openapi: a description of the API is not readable:', file=sys.stderr)
    for error in errors[:50]:
        print('  ' + error, file=sys.stderr)
    sys.exit(1)

print(f'check-openapi: {len(paths)} paths, {len(components)} components, {len(seen)} operations')
print(f'check-openapi: native {len(native_paths)} routes, {len(native_components)} components, {len(native_operations)} operations')
PY
