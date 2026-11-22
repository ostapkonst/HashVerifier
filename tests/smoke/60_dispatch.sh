#!/usr/bin/env bash

# dispatch: CLI argument handling that every command relies on.
smoke_dispatch() {
    echo "== dispatch =="

    "$BIN" --no-config badcommand arg > /dev/null 2>&1
    expect_code "unknown command -> exit 1" 1 $?

    "$BIN" --no-config generate --help > help.log 2>&1
    expect_code "per-command help works" 0 $?
}
