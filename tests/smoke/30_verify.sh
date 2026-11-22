#!/usr/bin/env bash

# verify: green run, mismatch/unreadable exit codes, recovery, and the SFV
# leading-whitespace round-trip (a written entry must verify, not vanish).
smoke_verify() {
    echo "== verify =="

    "$BIN" --no-config verify out.sha256 > ver1.log 2>&1
    expect_code "verify all matched" 0 $?
    expect_grep "MATCHED rows present" ver1.log "MATCHED"

    cp data/report.txt report.bak
    echo "corrupted" >> data/report.txt
    "$BIN" --no-config verify out.sha256 > ver2.log 2>&1
    expect_code "corrupted file -> exit 1" 1 $?
    expect_grep "MISMATCH reported" ver2.log "MISMATCH"
    mv report.bak data/report.txt

    mv data/notes.md notes.bak
    "$BIN" --no-config verify out.sha256 > ver3.log 2>&1
    expect_code "missing file -> exit 1" 1 $?
    expect_grep "UNREADABLE reported" ver3.log "UNREADABLE"
    mv notes.bak data/notes.md

    "$BIN" --no-config verify out.sha256 > /dev/null 2>&1
    expect_code "verify green again after restore" 0 $?

    "$BIN" --no-config verify out.sfv > ver_sfv.log 2>&1
    expect_code "verify SFV (leading whitespace round-trip)" 0 $?
    expect_grep "leading-space SFV entry verified, not dropped" ver_sfv.log "leading space"

    "$BIN" --no-config verify missing.sha256 > /dev/null 2>&1
    expect_code "nonexistent checksum file -> exit 1" 1 $?
}
