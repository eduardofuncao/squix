#!/bin/sh
# Prepares the module setup for a js/wasm build without touching go.mod, and
# prints the path of the modfile to pass to go build with -modfile.
#
# Two dependencies do not compile for js/wasm as released, so this copies
# each out of the module cache into .wasm-build/ and patches the copy:
#
#   charm.land/bubbletea/v2  has TTY and signal files for unix and windows
#                            only. The copy gets stubs/bubbletea_tty_js.go.in
#                            as tty_js.go.
#   github.com/xo/terminfo   imports os/user, which has no js/wasm
#                            implementation. In the copy, load.go derives
#                            $HOME/.terminfo from os.UserHomeDir instead of
#                            user.Current().
#
# go.mod and go.sum are never changed: the replace directives go into a copy,
# .wasm-build/go.wasm.mod, which only the browser build reads.
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out="$root/.wasm-build"
export GOWORK=off
cd "$root"
mkdir -p "$out"

cp go.mod "$out/go.wasm.mod"
cp go.sum "$out/go.wasm.sum"
printf '\n' >>"$out/go.wasm.mod"

# go list -m prints an empty directory for a module that is not in the module
# cache yet, so the two modules copied below are downloaded first.
# -mod=mod everywhere: this repo vendors its deps, and vendor mode would
# make `go list -m` report empty dirs and ignore the replaces below.
go mod download -modfile "$out/go.wasm.mod" charm.land/bubbletea/v2 github.com/xo/terminfo

bt=$(go list -mod=mod -modfile "$out/go.wasm.mod" -m -f '{{.Dir}}' charm.land/bubbletea/v2)
rm -rf "$out/bubbletea"
cp -R "$bt" "$out/bubbletea"
chmod -R u+w "$out/bubbletea"
cp "$here/stubs/bubbletea_tty_js.go.in" "$out/bubbletea/tty_js.go"

ti=$(go list -mod=mod -modfile "$out/go.wasm.mod" -m -f '{{.Dir}}' github.com/xo/terminfo)
rm -rf "$out/terminfo"
cp -R "$ti" "$out/terminfo"
chmod -R u+w "$out/terminfo"
# load.go: drop the os/user import and the user.Current() block.
awk '
	/"os\/user"/ { next }
	/u, err := user\.Current\(\)/ {
		print "\tvar err error"
		print "\tif homeDir, herr := os.UserHomeDir(); herr == nil && homeDir != \"\" {"
		print "\t\tcheckDirs = append(checkDirs, path.Join(homeDir, \".terminfo\"))"
		print "\t}"
		skip = 4
		next
	}
	skip > 0 { skip--; next }
	{ print }
' "$out/terminfo/load.go" >"$out/terminfo/load.go.tmp"
mv "$out/terminfo/load.go.tmp" "$out/terminfo/load.go"

# -modfile resolves relative replace paths against the main module root.
printf 'replace charm.land/bubbletea/v2 => ./.wasm-build/bubbletea\n' >>"$out/go.wasm.mod"
printf 'replace github.com/xo/terminfo => ./.wasm-build/terminfo\n' >>"$out/go.wasm.mod"
echo "$out/go.wasm.mod"
