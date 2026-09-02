package table

import (
	"fmt"
	"os"

	"github.com/eduardofuncao/squix/internal/styles"
	"github.com/eduardofuncao/squix/internal/tuiio"
)

func printError(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stderr, styles.Error.Render("✗ Error:"), msg)
	tuiio.ExitNow(1)
}
