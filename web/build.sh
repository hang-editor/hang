#!/bin/sh
# Builds hang for the browser into web/dist (or the folder given):
# hang.wasm runs in a web worker, zirric.wasm in one worker per Zirric
# program (zirric lsp, zirric dap, zirric run). Serve the folder over
# HTTP to try it, e.g. python3 -m http.server -d web/dist.
set -eu
cd "$(dirname "$0")/.."
out=${1:-web/dist}
mkdir -p "$out"
out=$(cd "$out" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# fzf's util package starts processes in ways js/wasm lacks: build with a
# copy whose util_unix.go stays out of js builds, replaced by
# web/fzf_util_js.go.
# The sources of the two modules are copied from, which a fresh checkout has yet to download.
go mod download github.com/junegunn/fzf github.com/zirric-lang/zirric
fzf=$(go list -m -f '{{.Dir}}' github.com/junegunn/fzf)
cp -R "$fzf" "$tmp/fzf"
chmod -R u+w "$tmp/fzf"
sed -i.orig 's#^//go:build !windows$#//go:build !windows \&\& !js#' "$tmp/fzf/src/util/util_unix.go"
cp web/fzf_util_js.go "$tmp/fzf/src/util/util_js.go"
cp go.mod "$tmp/go.mod"
cp go.sum "$tmp/go.sum"
go mod edit -modfile="$tmp/go.mod" -replace "github.com/junegunn/fzf=$tmp/fzf"

GOOS=js GOARCH=wasm go build -modfile="$tmp/go.mod" -trimpath -ldflags "-s -w" -o "$out/hang.wasm" ./cmd/hang-wasm

# Zirric's own command for the browser, from the Zirric go.mod names.
zirric=$(go list -m -f '{{.Dir}}' github.com/zirric-lang/zirric)
(cd "$zirric" && GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o "$out/zirric.wasm" ./cmd/zirric-wasm)
cp -f "$zirric/cmd/zirric-wasm/web/memfs.js" "$zirric/cmd/zirric-wasm/web/zirric-worker.js" "$out/"

cp -f "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
cp web/index.html web/hang-worker.js web/project.js "$out/"
# What came from the module cache is read-only, which the next build would fail to overwrite.
chmod u+w "$out"/*
ls -l "$out"
