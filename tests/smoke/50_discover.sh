#!/usr/bin/env bash

# discover: report/add/fix/remove actions with CRC-32 oracle renames, custom
# delimited name formats, and rejection of invalid name formats and flags.
smoke_discover() {
    echo "== discover =="

    mkdir -p disc
    echo "movie-content" > disc/movie.mkv
    M_CRC=$(crc32 disc/movie.mkv)
    mv disc/movie.mkv "disc/movie [$M_CRC].mkv"
    "$BIN" --no-config discover disc > disc1.log 2>&1
    expect_code "discover correct embedded crc" 0 $?
    expect_grep "SUCCESS for correct crc" disc1.log "SUCCESS"

    echo "other" > "disc/bad [deadbeef].mkv"
    "$BIN" --no-config discover disc > disc2.log 2>&1
    expect_code "mismatched crc -> exit 1" 1 $?
    expect_grep "MISMATCH for wrong crc" disc2.log "MISMATCH"

    echo "plain" > disc/clip.mkv
    C_CRC=$(crc32 disc/clip.mkv)
    "$BIN" --no-config discover disc --files-to-scan all --action add_missing > disc3.log 2>&1
    expect_code "add_missing adds crc to plain name" 1 $?
    expect_file "clip.mkv renamed with correct crc" "disc/clip [$C_CRC].mkv"

    B_CRC=$(crc32 "disc/bad [deadbeef].mkv")
    "$BIN" --no-config discover disc --action add_or_fix > disc4.log 2>&1
    expect_code "add_or_fix repairs wrong crc, then green" 0 $?
    expect_file "wrong crc replaced with correct one" "disc/bad [$B_CRC].mkv"

    "$BIN" --no-config discover disc > disc5.log 2>&1
    expect_code "all green after fixes" 0 $?

    "$BIN" --no-config discover "disc/movie [$M_CRC].mkv" --action remove > /dev/null 2>&1
    expect_code "remove strips embedded crc" 0 $?
    expect_file "name restored to plain" disc/movie.mkv

    mkdir -p discfmt
    echo "fmt-content" > discfmt/video.avi
    V_CRC=$(crc32 discfmt/video.avi)
    mv discfmt/video.avi "discfmt/video-$V_CRC.avi"
    "$BIN" --no-config discover discfmt --name-format "%FILENAME-%HASH-%DOTEXT" > /dev/null 2>&1
    expect_code "custom delimited name format works" 0 $?

    "$BIN" --no-config discover discfmt --name-format "%FILENAME%HASH%DOTEXT" > /dev/null 2>&1
    expect_code "ambiguous name format rejected" 1 $?
    "$BIN" --no-config discover discfmt --name-format "%FILENAME-%HASH%DOTEXT" > /dev/null 2>&1
    expect_code "hash-dotext adjacency rejected" 1 $?
    "$BIN" --no-config discover discfmt --name-format "%HASH%FILENAME%DOTEXT" > /dev/null 2>&1
    expect_code "adjacent hash-first name format rejected" 1 $?

    mkdir -p discfirst
    echo "first-content" > discfirst/clip.avi
    F_CRC=$(crc32 discfirst/clip.avi)
    mv discfirst/clip.avi "discfirst/$F_CRC-clip.avi"
    "$BIN" --no-config discover discfirst --name-format "%HASH-%FILENAME%DOTEXT" > discfirst.log 2>&1
    expect_code "leading-hash name format accepted" 0 $?
    expect_grep "leading-hash name parsed and verified" discfirst.log "SUCCESS"
    "$BIN" --no-config discover disc --files-to-scan bogus > /dev/null 2>&1
    expect_code "invalid --files-to-scan rejected" 1 $?
    "$BIN" --no-config discover disc --action bogus > /dev/null 2>&1
    expect_code "invalid --action rejected" 1 $?
    "$BIN" --no-config discover disc/missing-dir > /dev/null 2>&1
    expect_code "unavailable source -> exit 1" 1 $?
}
