package main

import (
	"fmt"
	"os"

	"github.com/eduardofuncao/squix/internal/styles"
	"github.com/eduardofuncao/squix/internal/tuiio"
)

// exitPanic is tuiio.ExitPanic (shared so internal packages' printError
// helpers can unwind the same way). Native main recovers it and calls
// os.Exit(code); the browser entry recovers it per command.
type exitPanic = tuiio.ExitPanic

// exitNow terminates the current command with the given exit code.
func exitNow(code int) {
	tuiio.ExitNow(code)
}

func printError(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stderr, styles.Error.Render("✗ Error:"), msg)
	exitNow(1)
}

func printWarning(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stderr, styles.Faint.Render("⚠ Warning:"), msg)
}
