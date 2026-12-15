#!/bin/sh
# Builds squix for the browser and writes the files the website's live
# demo needs into one directory (default: website/public/learn).
#
# Usage: cmd/squix-wasm/build.sh [outdir]
#
# Needs go and gzip. See prepare.sh for the patched-dependency modfile.
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out=${1:-"$root/website/public/learn"}
mkdir -p "$out"
out=$(cd "$out" && pwd)
cd "$root"

modfile=$("$here/prepare.sh")
export GOWORK=off

# SQLite only: every other driver is excluded by its existing build tag.
GOOS=js GOARCH=wasm go build -mod=mod -modfile "$modfile" -trimpath -ldflags "-s -w" \
	-tags "noduckdb,nosnowflake,noracle,noclickhouse,nofirebird,nosqlserver,nopostgres,nomysql" \
	-o "$out/squix.wasm" ./cmd/squix
gzip -9 -n -c "$out/squix.wasm" >"$out/squix.wasm.gz"
rm -f "$out/squix.wasm"

rm -f "$out/wasm_exec.js"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
cp "$root/cmd/squix/example.sql" "$out/example.sql"

ref=$(git rev-parse HEAD 2>/dev/null || echo dev)
wasmhash=$(sha256sum "$out/squix.wasm.gz" | awk '{print $1}')
rawsize=$(wc -c <"$out/squix.wasm.gz")
# Raw size: decompress and count (portable; busybox gzip -l format differs).
rawsize_uncompressed=$(gzip -dc "$out/squix.wasm.gz" | wc -c | tr -d ' ')
{
	printf '{\n'
	printf '  "base": "/learn/",\n'
	printf '  "wasm": "squix.wasm.gz",\n'
	printf '  "wasmBytes": %s,\n' "$rawsize"
	printf '  "wasmRawBytes": %s,\n' "$rawsize_uncompressed"
	printf '  "wasmHash": "%s",\n' "$wasmhash"
	printf '  "ref": "%s"\n' "$ref"
	printf '}\n'
} >"$out/engine.json"

echo "squix.wasm.gz: $rawsize bytes (raw $rawsize_uncompressed), ref $ref"
echo "wrote $out"
