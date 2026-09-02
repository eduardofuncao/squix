//go:build !js

package main

import (
	"fmt"
	"os"

	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/styles"
)

func main() {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(exitPanic); ok {
				os.Exit(e.Code)
			}
			panic(r)
		}
	}()

	cfg, err := config.LoadConfig(config.CfgFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, styles.Error.Render("✗ Error:"), "Could not load config file", err)
		os.Exit(1)
	}

	// Initialize color scheme
	styles.InitScheme(cfg.ColorScheme, cfg.CustomColorScheme)

	app := NewApp(cfg)
	app.Run()
}
