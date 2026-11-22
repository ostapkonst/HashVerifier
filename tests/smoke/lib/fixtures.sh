#!/usr/bin/env bash

# Shared test data for the smoke groups. The suite root is the current directory
# when a group runs; generate/verify/hash share `data/` and the generated
# manifests, discover builds its own sandbox per scenario.

# CRC-32 oracle independent of the implementation under test (python3 zlib).
crc32() {
    python3 -c "import zlib,sys;print(format(zlib.crc32(open(sys.argv[1],'rb').read()) & 0xffffffff,'08x'))" "$1"
}

# make_base_fixture creates the directory tree used by generate/verify/hash:
# nested and unusual names on purpose (leading whitespace, hidden entries).
make_base_fixture() {
    mkdir -p data/nested data/.hiddendir data/excluded
    echo "hello world" > data/report.txt
    echo "notes" > data/notes.md
    head -c 65536 /dev/urandom > data/nested/deep.bin
    echo "leading" > "data/ leading space.txt"
    echo "hidden" > data/.hiddenfile
    echo "inner" > data/.hiddendir/inner.txt
    echo "secret" > data/excluded/secret.txt
}
