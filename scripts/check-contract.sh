#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that every endpoint the client calls is one the port serves.
#
# .DESCRIPTION
# The declarations of the endpoints are the contract of the port: the registry
# names them, and the client calls them by the same names. The parameter table
# and the client types were captured at the independence cutover and are
# frozen, so the two of them cannot drift unless a call of the client names an
# endpoint that the port does not serve.
#
# The check reads the names out of the registry of the port and the calls out
# of the source of the client, with line and block comments dropped: a call
# that is written in a comment is not a call. A call names its endpoint with
# a literal, or with an expression. Expressions are counted by file and held
# to an allowlist, so a new call the check cannot read is a failure instead of
# a gap in the contract. A call the port does not serve also fails the check.
#
# The scan reads whole files rather than lines: a call whose first argument is
# on the next line is still a call, and so is one that picks between two
# literals with a ternary expression.
#
# The other direction is reported rather than checked: the port serves endpoints
# that the client does not call, some of them because only an administrator
# calls them and some because the client of the instance added them. Coverage
# of the client is a fact the plan records, not a promise of parity.
#
# .EXAMPLE
#   bash scripts/check-contract.sh
set -euo pipefail

# The names are ASCII path segments, and the order of them is the order of the
# bytes in both sides of the comparison below.
export LC_ALL=C

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
Backend=$MIUNO_BACKEND_DIR
Client=$MIUNO_CLIENT_SRC

if [ ! -d "$Client" ]; then
    printf 'check-contract: %s is not there; the client is not checked out\n' "$Client" >&2
    exit 1
fi

Served=$(
    cd "$Backend" && go run ./tools/apilist | python3 -c 'import json, sys; print("\n".join(json.load(sys.stdin)))'
    # Routes the upstream backend answers outside of the endpoint registry.
    printf '%s\n' 'clear-browser-cache'
)
Served=$(printf '%s\n' "$Served" | sort -u)
Native=$(cd "$Backend" && go run ./tools/apilist -native | python3 -c 'import json, sys; print("\n".join(json.load(sys.stdin)))')
Native=$(printf '%s\n' "$Native" | sort -u)
# The calls of the client, with the comments of the source dropped. The names
# go to stdout; the account of what could not be read goes to stderr, so the
# comparison below still sees a clean list.
Inventory=$(python3 - "$Client" "$MIUNO_CONTRACT_ALLOWLIST" <<'PY'
import pathlib
import json
import re
import sys
from collections import Counter

roots = [
    (pathlib.Path(sys.argv[1]), ""),
    (pathlib.Path(sys.argv[1]).parents[1] / "frontend-embed/src", "frontend-embed/"),
    (pathlib.Path(sys.argv[1]).parents[1] / "sw/src", "sw/"),
]
allowlist = pathlib.Path(sys.argv[2])
extensions = {".vue", ".ts", ".js", ".mjs", ".mts"}
call = re.compile(
    r"(?<!function )\b(misskeyApi(?:Get)?|apiWithDialog|"
    r"Paginator|swos\.api)(?:<[^>\n]+>)?\("
)
literal = re.compile(r"\s*(?:'([^']*)'|\"([^\"]*)\"|`([^`]*)`)", re.S)
ternary = re.compile(r"\s*[^\n?]*\?\s*'([^']+)'\s*:\s*'([^']+)'")
endpoint = re.compile(r"[a-zA-Z0-9_/-]+")
raw_api_path = re.compile(
    r"\$\{(?:config\.)?apiUrl\}/([a-zA-Z0-9_/-]+)"
    r"|\bapiUrl\s*\+\s*['\"]/([a-zA-Z0-9_/-]+)['\"]"
    r"|['\"`]\/api\/([a-zA-Z0-9_/-]+)"
)
# Exclude path separators and dots so imports such as `operations.js` are not
# mistaken for references to an operation in the generated registry.
operation_reference = re.compile(r"(?<![\w$./-])operations(?:\.([a-zA-Z][a-zA-Z0-9]*)|\[\s*['\"]([^'\"]+)['\"]\s*\])")

names = set()
native_names = set()
unresolved = Counter()
unexpected_compatibility = []
native_calls = Counter()
compatibility_calls = Counter()
embed_pagination_names = set()
native_wrappers = {"misskeyApi", "misskeyApiGet", "apiWithDialog", "Paginator", "swos.api"}
legacy_markers = ("misskeyCompatibilityApi", "compatibilityRequest", "Misskey.api.APIClient")
for root, prefix in roots:
    if not root.is_dir():
        continue
    for path in sorted(root.rglob("*")):
        if path.suffix not in extensions or ".stories." in path.name or ".test." in path.name:
            continue
        text = re.sub(r"/\*.*?\*/", "", path.read_text(errors="ignore"), flags=re.S)
        text = "\n".join(line.split("//", 1)[0] for line in text.splitlines())
        relative = prefix + str(path.relative_to(root))
        for marker in legacy_markers:
            if marker in text:
                unexpected_compatibility.append((relative, marker))
        if re.search(r"\$\{(?:config\.)?apiUrl\}/\$\{|\bapiUrl\s*\+\s*['\"]\/['\"]\s*\+", text):
            unexpected_compatibility.append((relative, "dynamic /api/<name> URL"))
        for match in raw_api_path.finditer(text):
            value = next(group for group in match.groups() if group is not None)
            if value.startswith("miuno/v1/"):
                continue
            value = value.removeprefix("api/")
            if endpoint.fullmatch(value) and value != "clear-browser-cache":
                names.add(value)
                unexpected_compatibility.append((relative, value))
        for match in operation_reference.finditer(text):
            value = next(group for group in match.groups() if group is not None)
            if endpoint.fullmatch(value):
                names.add(value)
                native_names.add(value)
        if prefix == "frontend-embed/" and relative.startswith("frontend-embed/pages/"):
            for value in re.findall(r"\bendpoint\s*:\s*['\"]([^'\"]+)['\"]", text):
                if endpoint.fullmatch(value):
                    names.add(value)
                    embed_pagination_names.add(value)
        for match in call.finditer(text):
            is_native_call = match.group(1) in native_wrappers
            if is_native_call:
                native_calls[relative] += 1
            else:
                compatibility_calls[relative] += 1
            called = names
            tail = text[match.end():match.end() + 240]
            found = literal.match(tail)
            if found:
                value = next(group for group in found.groups() if group is not None)
                if "${" in value or not endpoint.fullmatch(value):
                    unresolved[relative] += 1
                else:
                    called.add(value)
                    if is_native_call:
                        if value != "clear-browser-cache":
                            native_names.add(value)
                    else:
                        unexpected_compatibility.append((relative, value))
                continue
            either = ternary.match(tail)
            if either:
                called.update(either.groups())
                if is_native_call:
                    native_names.update(value for value in either.groups() if value != "clear-browser-cache")
            else:
                unresolved[relative] += 1

        # The Emoji manager passes its fixed endpoint list through a generic
        # helper, so its literals are the source for both contracts here.
        if relative == "pages/admin/custom-emojis-manager.operations.ts":
            for value in re.findall(r"\bcall(?:<[^>]*>)?\(\s*['\"]([^'\"]+)['\"]", text):
                if endpoint.fullmatch(value):
                    names.add(value)
                    native_names.add(value)

if embed_pagination_names:
    pagination_file = "frontend-embed/components/EmPagination.vue"
    if compatibility_calls[pagination_file] > 0 or native_calls[pagination_file] == 0:
        unexpected_compatibility.extend((pagination_file, value) for value in sorted(embed_pagination_names))
    else:
        native_names.update(embed_pagination_names)

allowed = {}
for line in allowlist.read_text().splitlines():
    line = line.split("#", 1)[0].strip()
    if not line:
        continue
    name, count = line.rsplit(":", 1)
    allowed[name.strip()] = int(count)

problems = []
for name, count in sorted(unresolved.items()):
    limit = allowed.get(name, 0)
    if count > limit:
        problems.append("  %s: %d dynamic calls, the allowlist names %d" % (name, count, limit))
for relative, endpoint in unexpected_compatibility:
    problems.append("  %s: %s uses a legacy compatibility route" % (relative, endpoint))
if problems:
    sys.stderr.write("check-contract: the client has an unreadable call or a legacy API request:\n")
    sys.stderr.write("\n".join(problems) + "\n")
    sys.stderr.write("  name the endpoint as a literal, or register the file in the allowlist\n")
    sys.exit(1)

for name in sorted(set(allowed) - set(unresolved)):
    sys.stderr.write("check-contract: %s is allowlisted but has no dynamic call left\n" % name)

sys.stderr.write(
    "check-contract: %d endpoints resolved, %d static endpoints use v1, %d dynamic calls require strict v1 dispatch\n"
    % (len(names), len(native_names), sum(unresolved.values()))
)
print(json.dumps({"called": sorted(names), "native": sorted(native_names)}))
PY
)

Called=$(python3 -c 'import json, sys; print("\n".join(json.load(sys.stdin)["called"]))' <<< "$Inventory")
NativeCalled=$(python3 -c 'import json, sys; print("\n".join(json.load(sys.stdin)["native"]))' <<< "$Inventory")

MissingNative=$(comm -23 <(printf '%s\n' "$NativeCalled") <(printf '%s\n' "$Native") || true)
if [ -n "$MissingNative" ]; then
    printf 'check-contract: these static business endpoints have no native v1 operation:\n' >&2
    printf '%s\n' "$MissingNative" | sed 's/^/  /' >&2
    exit 1
fi

Missing=$(comm -23 <(printf '%s\n' "$Called") <(printf '%s\n' "$Served") || true)
if [ -n "$Missing" ]; then
    printf 'check-contract: the port does not serve these endpoints of the client:\n' >&2
    printf '%s\n' "$Missing" | sed 's/^/  /' >&2
    exit 1
fi

ServedCount=$(printf '%s\n' "$Served" | grep -c . || true)
CalledCount=$(printf '%s\n' "$Called" | grep -c . || true)
UncalledCount=$(comm -13 <(printf '%s\n' "$Called") <(printf '%s\n' "$Served") | grep -c . || true)
NativeCount=$(printf '%s\n' "$NativeCalled" | grep -c . || true)

printf 'check-contract: the client calls %s endpoints, the port serves them all and %s more\n' \
    "$CalledCount" "$UncalledCount"
printf 'check-contract: %s static business endpoints resolve to native v1 operations\n' "$NativeCount"
printf 'check-contract: the port serves %s endpoints\n' "$ServedCount"
