//go:build js && wasm

package clipboard

import (
	"errors"

	"github.com/eduardofuncao/squix/internal/tuiio"
)

// ErrUnavailable is returned when no page-side clipboard hook is installed.
var ErrUnavailable = errors.New("clipboard unavailable")

// WriteAll forwards text to the page-registered clipboard hook
// (navigator.clipboard.writeText in the browser build).
func WriteAll(text string) error {
	if tuiio.ClipboardWrite == nil {
		return ErrUnavailable
	}
	return tuiio.ClipboardWrite(text)
}
