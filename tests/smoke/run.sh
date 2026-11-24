#!/usr/bin/env bash

# CLI smoke suite: builds no code itself, expects the binary path as $1
# (use `make smoke` to build and run). Each group file defines one function;
# groups share the sandbox in a fixed order because verify/hash consume the
# manifests that generate produces. Linux only: lib/prereqs.sh rejects other
# hosts and reports every missing tool before the first group runs.
# GUI mode is not covered.
#
# SMOKE_KEEP=1 preserves the sandbox for debugging instead of deleting it.

set -uo pipefail

SUITE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ $# -ne 1 ]; then
    echo "usage: $0 <path to hashverifier binary>" >&2
    exit 2
fi

source "$SUITE_DIR/lib/prereqs.sh"
smoke_check_prerequisites

BIN="$(readlink -f "$1")"
if [ ! -x "$BIN" ]; then
    echo "ERROR: '$1' is not an executable binary" >&2
    exit 2
fi

source "$SUITE_DIR/lib/assert.sh"
source "$SUITE_DIR/lib/fixtures.sh"

for group in "$SUITE_DIR"/[0-9][0-9]_*.sh; do
    source "$group"
done

SANDBOX="$(mktemp -d /tmp/hashverifier-smoke.XXXXXX)"
trap 'if [ "${SMOKE_KEEP:-}" = "1" ]; then echo "sandbox kept: $SANDBOX"; else rm -rf "$SANDBOX"; fi' EXIT

# The settings file is isolated from the real user profile: on Linux the app
# resolves it under XDG_CONFIG_HOME. Most commands additionally run with
# --no-config for reproducibility; HOME is sandboxed as a fallback for the
# same lookup.
export XDG_CONFIG_HOME="$SANDBOX/xdg"
export HOME="$SANDBOX/home"
mkdir -p "$HOME"

export SMOKE_SETTINGS_FILE="$XDG_CONFIG_HOME/hashverifier/settings.yaml"

cd "$SANDBOX" || exit 2
make_base_fixture

SMOKE_GROUPS=(smoke_config smoke_generate smoke_verify smoke_hash smoke_discover smoke_dispatch)
SUITE_START=$SECONDS

for group in "${SMOKE_GROUPS[@]}"; do
    pass_before=$PASS
    fail_before=$FAIL
    group_start=$SECONDS

    "$group"

    echo "  -- $group: $((PASS - pass_before)) passed, $((FAIL - fail_before)) failed, $((SECONDS - group_start))s"
done

echo
echo "RESULT: $PASS passed, $FAIL failed, $((SECONDS - SUITE_START))s total"
[ "$FAIL" -eq 0 ]
