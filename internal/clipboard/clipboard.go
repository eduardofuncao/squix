//go:build !js

// Package clipboard copies text to the system clipboard. Native builds
// shell out via atotto/clipboard; the browser build (clipboard_js.go)
// forwards to the page, which writes via navigator.clipboard.
package clipboard

import "github.com/atotto/clipboard"

// WriteAll copies text to the clipboard.
func WriteAll(text string) error {
	return clipboard.WriteAll(text)
}
