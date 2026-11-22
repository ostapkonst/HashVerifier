#!/usr/bin/env bash

# generate: formats, digest correctness against coreutils/zlib, footer stats,
# exclude/skip-hidden/flat-paths, overwrite and unsafe-target refusal.
smoke_generate() {
    echo "== generate =="

    "$BIN" --no-config generate data out.sha256 > gen1.log 2>&1
    expect_code "generate sha256" 0 $?
    expect_grep "footer status success" out.sha256 "Status: success"
    expect_grep "nested file listed" out.sha256 "nested/deep\.bin"
    expect_grep "leading-space file listed" out.sha256 "leading space\.txt"

    H_APP=$(sha256sum data/report.txt | cut -d' ' -f1)
    expect_grep "sha256 digest matches coreutils" out.sha256 "$H_APP"

    "$BIN" --no-config generate data out.sha256 > /dev/null 2>&1
    expect_code "refuse overwrite without --force" 1 $?
    "$BIN" --no-config generate data out.sha256 --force > /dev/null 2>&1
    expect_code "overwrite with --force" 0 $?

    "$BIN" --no-config generate data out_excl.sha256 --exclude excluded/ --skip-hidden > /dev/null 2>&1
    expect_code "generate with exclude+skip-hidden" 0 $?
    expect_not_grep "excluded dir omitted" out_excl.sha256 "secret"
    expect_not_grep "hidden files omitted" out_excl.sha256 "hidden"
    expect_grep "skipped counter present" out_excl.sha256 "Skipped: 3"

    "$BIN" --no-config generate data out_flat.md5 --flat-paths > /dev/null 2>&1
    expect_code "generate flat-paths md5" 0 $?
    expect_not_grep "flat paths have no data/ prefix" out_flat.md5 "data/"

    "$BIN" --no-config generate data out.sfv > /dev/null 2>&1
    expect_code "generate SFV" 0 $?
    CRC_APP=$(crc32 "data/ leading space.txt")
    expect_grep "SFV entry keeps leading whitespace + correct crc" out.sfv "data/ leading space\.txt $CRC_APP"

    "$BIN" --no-config generate data bad.nope --algorithm .badalgo > /dev/null 2>&1
    expect_code "invalid algorithm rejected" 1 $?

    mkdir -p outdir_target
    "$BIN" --no-config generate data outdir_target > /dev/null 2>&1
    expect_code "output path that is a directory refused" 1 $?
}
