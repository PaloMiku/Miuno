#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
set -eu

Root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
Temp=$(mktemp -d)
trap 'rm -rf "$Temp"' EXIT

mkdir -p "$Temp/scripts" "$Temp/bin"
cp "$Root/scripts/check-test-ratchet.sh" "$Root/scripts/_layout.sh" "$Temp/scripts/"
printf 'packages: 2\nfiles: 2\n' > "$Temp/test-package-budget.txt"
printf 'package one\n' > "$Temp/one_test.go"
printf 'package two\n' > "$Temp/two_test.go"
cat > "$Temp/bin/go" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' 'pkg/one' 'pkg/two'
EOF
chmod +x "$Temp/bin/go"

run_gate() {
    MIUNO_ROOT="$Temp" PATH="$Temp/bin:$PATH" bash "$Temp/scripts/check-test-ratchet.sh"
}

if run_gate >"$Temp/pass.out" 2>&1; then
    :
else
    cat "$Temp/pass.out" >&2
    exit 1
fi

printf 'packages: 3\nfiles: 2\n' > "$Temp/test-package-budget.txt"
if run_gate >"$Temp/packages.out" 2>&1; then
    printf 'ratchet accepted package count below its configured floor\n' >&2
    exit 1
fi
if ! grep -q 'only 2 packages carry tests, the floor is 3' "$Temp/packages.out"; then
    cat "$Temp/packages.out" >&2
    printf 'ratchet rejected the package fixture for an unexpected reason\n' >&2
    exit 1
fi

printf 'packages: 2\nfiles: 3\n' > "$Temp/test-package-budget.txt"
if run_gate >"$Temp/files.out" 2>&1; then
    printf 'ratchet accepted test-file count below its configured floor\n' >&2
    exit 1
fi
if ! grep -q 'only 2 test files remain, the floor is 3' "$Temp/files.out"; then
    cat "$Temp/files.out" >&2
    printf 'ratchet rejected the file fixture for an unexpected reason\n' >&2
    exit 1
fi
printf 'check-test-ratchet tests: at-floor accepted; package and file deficits rejected\n'

if MIUNO_TEST_RATCHET_BACKEND_DIR="$Temp" MIUNO_TEST_RATCHET_BUDGET_FILE="$Temp/test-package-budget.txt" \
    bash "$Root/scripts/check-test-ratchet.sh" >"$Temp/override.out" 2>&1; then
    :
else
    cat "$Temp/override.out" >&2
    printf 'repository ratchet failed with ignored environment variables set\n' >&2
    exit 1
fi
if ! grep -q 'the floor is 40/140' "$Temp/override.out"; then
    cat "$Temp/override.out" >&2
    printf 'repository ratchet did not retain its configured package floor\n' >&2
    exit 1
fi
printf 'check-test-ratchet tests: test environment cannot override repository floors\n'
