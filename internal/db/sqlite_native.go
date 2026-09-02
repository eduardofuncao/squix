//go:build !js && !nosqlite

package db

// Registers the "sqlite" database/sql driver (modernc, pure Go).
// The js/wasm build registers the same driver name from the JS bridge
// instead: modernc.org/sqlite has no js/wasm target.
import _ "modernc.org/sqlite"
