#!/usr/bin/env bash

# CLI smoke suite: builds no code itself, expects the binary path as $1
# (use `make smoke` to build and run). Each group file defines one function;
# groups share the sandbox in a fixed order because verify/hash consume the
# manifests that generate produces. GUI mode is not covered.
#
# SMOKE_KEEP=1 preserves the sandbox for debugging instead of deleting it.

set -uo pipefail

SUITE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ $# -ne 1 ]; then
    echo "usage: $0 <path to hashverifier binary>" >&2
    exit 2
fi

# Portable absolute path (BSD/macOS readlink has no -f).
BIN="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
if [ ! -x "$BIN" ]; then
    echo "ERROR: '$1' is not an executable binary" >&2
    exit 2
fi

for cmd in python3 sha256sum md5sum sha1sum; do
    if ! command -v "$cmd" > /dev/null; then
        echo "ERROR: required tool '$cmd' is not available" >&2
        exit 2
    fi
done

source "$SUITE_DIR/lib/assert.sh"
source "$SUITE_DIR/lib/fixtures.sh"

for group in "$SUITE_DIR"/[0-9][0-9]_*.sh; do
    source "$group"
done

SANDBOX="$(mktemp -d /tmp/hashverifier-smoke.XXXXXX)"
trap 'if [ "${SMOKE_KEEP:-}" = "1" ]; then echo "sandbox kept: $SANDBOX"; else rm -rf "$SANDBOX"; fi' EXIT

# Settings are isolated from the real user profile on every host: Linux honors
# XDG_CONFIG_HOME, while macOS resolves settings under HOME, so both are sandboxed.
# Most commands additionally run with --no-config for reproducibility.
export XDG_CONFIG_HOME="$SANDBOX/xdg"
export HOME="$SANDBOX/home"
mkdir -p "$HOME"

case "$(uname -s)" in
    Darwin) SMOKE_SETTINGS_FILE="$HOME/Library/Application Support/hashverifier/settings.yaml" ;;
    *)      SMOKE_SETTINGS_FILE="$XDG_CONFIG_HOME/hashverifier/settings.yaml" ;;
esac
export SMOKE_SETTINGS_FILE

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
