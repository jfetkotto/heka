#!/bin/sh
# Converts the SystemVerilog grammar into the tables that heka embeds. Run it
# from the root of the repository after changing the commit below, and then the
# tests of internal/syntax. Both the grammar and the converter are pinned, so
# that running it again gives the same file.
set -eu

commit=2cb57bd63138f79f9c96ba59f7ac168c44550500
converter=v1.0.0-rc.2
out=$PWD/internal/syntax/systemverilog

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q "$tmp/grammar"
git -C "$tmp/grammar" fetch -q --depth 1 https://github.com/gmlarumbe/tree-sitter-systemverilog "$commit"
git -C "$tmp/grammar" checkout -q FETCH_HEAD

GOBIN=$tmp go install "github.com/odvcencio/gotreesitter/cmd/ts2go@$converter"
mkdir "$tmp/out"
"$tmp/ts2go" -input "$tmp/grammar/src/parser.c" -output "$tmp/out/sv.go" -package sv -name systemverilog
cp "$tmp/out/grammar_blobs/systemverilog.bin" "$tmp/grammar/LICENSE" "$out/"
