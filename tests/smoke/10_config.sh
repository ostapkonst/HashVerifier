#!/usr/bin/env bash

# config: show/reset/edit, file-creation rules, ephemeral-mode exit codes.
smoke_config() {
    echo "== config =="

    "$BIN" config show > cfg_show.txt 2>&1
    expect_code "config show (first run, no file)" 0 $?
    [ ! -f "$SMOKE_SETTINGS_FILE" ] \
        && ok "config show does not create the file" \
        || bad "config show created the file"
    expect_grep "config show prints settings" cfg_show.txt "current_page"

    "$BIN" config reset --yes > cfg_reset.txt 2>&1
    expect_code "config reset --yes" 0 $?
    expect_file "config reset created settings.yaml" "$SMOKE_SETTINGS_FILE"

    EDITOR=true VISUAL=true "$BIN" config edit > cfg_edit.txt 2>&1
    expect_code "config edit with trivial editor" 0 $?

    "$BIN" --no-config config reset --yes > /dev/null 2>&1
    expect_code "config reset in --no-config mode" 78 $?
    "$BIN" --no-config config show > /dev/null 2>&1
    expect_code "config show works in --no-config mode" 0 $?
}
