#!/usr/bin/env bash

# hash: default and extended algorithms against coreutils, export format and
# overwrite rules. Single-entry export records the base name only, so the
# checksum file belongs next to the source (as the GUI save dialog proposes).
smoke_hash() {
    echo "== hash =="

    "$BIN" --no-config hash data/report.txt > hash1.log 2>&1
    expect_code "hash default algorithms" 0 $?
    for alg in md5 sha1 sha256; do
        SYS=$(${alg}sum data/report.txt | cut -d' ' -f1)
        expect_grep "hash $alg matches coreutils" hash1.log "$SYS"
    done

    "$BIN" --no-config hash data/report.txt --algorithms .blake3,.xxh128 > hash2.log 2>&1
    expect_code "hash blake3+xxh128" 0 $?
    # Anchor each digest to its algorithm-labelled row: an unanchored 32-hex
    # pattern would also match inside the 64-hex blake3 digest.
    expect_grep "blake3 digest is 64 hex" hash2.log "blake3.*[0-9a-f]{64}"
    expect_grep "xxh128 digest is 32 hex" hash2.log "xxh128.*[0-9a-f]{32}"

    "$BIN" --no-config hash data/report.txt --export data/exp.sha256 > /dev/null 2>&1
    expect_code "hash --export" 0 $?
    expect_grep "export carries sha256 of source" data/exp.sha256 "$H_APP"
    expect_grep "export footer" data/exp.sha256 "Status: exported"
    "$BIN" --no-config verify data/exp.sha256 > /dev/null 2>&1
    expect_code "exported file verifies next to source" 0 $?

    "$BIN" --no-config hash data/report.txt --export data/exp.sha256 > /dev/null 2>&1
    expect_code "export refuses overwrite" 1 $?
    "$BIN" --no-config hash data/report.txt --export data/exp.sha256 --force > /dev/null 2>&1
    expect_code "export --force" 0 $?

    "$BIN" --no-config hash data/report.txt --algorithms .sha256 --export wrong.md5 > /dev/null 2>&1
    expect_code "export algorithm not computed -> exit 1" 1 $?

    "$BIN" --no-config hash data/report.txt --export data/report.txt > /dev/null 2>&1
    expect_code "export onto the source itself refused" 1 $?
    expect_grep "source intact after refused export" data/report.txt "hello world"
}
