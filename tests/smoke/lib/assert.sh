#!/usr/bin/env bash

# Assertion helpers and the pass/fail counters shared by every smoke group.
# Groups run with `set -u` but without `set -e`: an expected non-zero exit is
# a normal test subject, never a reason to abort the suite.

PASS=0
FAIL=0

ok() {
    PASS=$((PASS + 1))
    echo "  PASS: $1"
}

bad() {
    FAIL=$((FAIL + 1))
    echo "  FAIL: $1"
}

# expect_code <name> <expected exit code> <actual exit code>
expect_code() {
    if [ "$2" -eq "$3" ]; then
        ok "$1 (exit $3)"
    else
        bad "$1: expected exit $2, got $3"
    fi
}

# expect_grep <name> <file> <extended regex>
expect_grep() {
    if grep -qE "$3" "$2"; then
        ok "$1"
    else
        bad "$1: pattern '$3' not found in $2"
    fi
}

# expect_not_grep <name> <file> <extended regex>
# Only grep status 1 proves absence; status 2 (missing/unreadable file) is a failure,
# otherwise a vanished output file could satisfy an "omitted" assertion.
expect_not_grep() {
    grep -qE "$3" "$2"

    case $? in
        0) bad "$1: pattern '$3' unexpectedly present in $2" ;;
        1) ok "$1" ;;
        *) bad "$1: cannot search $2 (grep error)" ;;
    esac
}

# expect_file <name> <path>
expect_file() {
    if [ -f "$2" ]; then
        ok "$1"
    else
        bad "$1: file $2 is missing"
    fi
}
