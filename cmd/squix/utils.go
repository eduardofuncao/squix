package main

import (
	"fmt"
	"os"

	"github.com/eduardofuncao/squix/internal/styles"
)

func printError(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stderr, styles.Error.Render("✗ Error:"), msg)
	os.Exit(1)
}

func printWarning(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stderr, styles.Faint.Render("⚠ Warning:"), msg)
}
