#!/usr/bin/env bash

# Prerequisites for the CLI smoke suite: the host platform and the external
# commands every group relies on. run.sh calls smoke_check_prerequisites once,
# before it sources any group, so an unsupported host or a missing tool fails
# with exit code 2 instead of surfacing as a confusing per-group failure.

# smoke_require_platform rejects every host but Linux: the oracles depend on
# GNU coreutils output and the settings path the suite isolates is Linux-specific.
smoke_require_platform() {
    local os
    os="$(uname -s)"

    if [ "$os" != "Linux" ]; then
        echo "ERROR: the smoke suite supports Linux only (detected: $os)" >&2
        exit 2
    fi
}

# smoke_require_commands reports every missing command in one pass, so a fresh
# container can be fixed with a single install instead of one tool per run.
smoke_require_commands() {
    local missing=()
    local entry cmd purpose

    for entry in \
        "python3:independent CRC-32 oracle" \
        "sha256sum:digest oracle for .sha256" \
        "sha1sum:digest oracle for .sha1" \
        "md5sum:digest oracle for .md5" \
        "grep:assertions" \
        "cut:digest extraction" \
        "head:fixture generation" \
        "readlink:binary path resolution" \
        "mktemp:sandbox creation" \
        "mkdir:fixture setup" \
        "cp:fixture copies" \
        "mv:discover rename scenarios" \
        "rm:sandbox cleanup"
    do
        cmd="${entry%%:*}"
        purpose="${entry#*:}"

        if ! command -v "$cmd" > /dev/null 2>&1; then
            missing+=("$cmd ($purpose)")
        fi
    done

    if [ "${#missing[@]}" -gt 0 ]; then
        echo "ERROR: the smoke suite is missing required commands:" >&2
        printf '  - %s\n' "${missing[@]}" >&2
        echo "Install the packages that provide them, then re-run 'make smoke'." >&2
        exit 2
    fi
}

# smoke_require_zlib verifies that the python3 the suite will use can import
# zlib; a build without compression support turns every CRC-32 assertion into a
# misleading hash mismatch.
smoke_require_zlib() {
    if ! python3 -c 'import zlib' > /dev/null 2>&1; then
        echo "ERROR: python3 cannot import zlib (required by the independent CRC-32 oracle)" >&2
        exit 2
    fi
}

# smoke_check_prerequisites is the single entry point run.sh calls.
smoke_check_prerequisites() {
    smoke_require_platform
    smoke_require_commands
    smoke_require_zlib
}
