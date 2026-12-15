package main

import (
	"fmt"
	"log"

	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/editor"
	"github.com/eduardofuncao/squix/internal/styles"
)

func (a *App) handleConfig() {
	if _, err := editor.CheckEditor(); err != nil {
		printError("%v", err)
	}

	// Open config file in editor
	if err := editor.EditFile(config.CfgFile); err != nil {
		printError("Failed to open editor: %v", err)
	}

	newConfig, err := config.LoadConfig(config.CfgFile)
	if err != nil {
		log.Printf("Warning: Could not reload config: %v", err)
	} else {
		a.config = newConfig
		fmt.Println(styles.Success.Render("✓ Configuration reloaded successfully"))
	}
}
