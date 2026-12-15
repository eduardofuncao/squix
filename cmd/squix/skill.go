package main

import (
	_ "embed"
	"fmt"
	"os"
	"strings"

	"github.com/eduardofuncao/squix/internal/styles"
)

//go:embed skill.md
var skillDoc []byte

func (a *App) handleSkill() {
	path := "SKILL.md"
	force := false

	for _, arg := range os.Args[2:] {
		switch {
		case arg == "--force":
			force = true
		case !strings.HasPrefix(arg, "-"):
			path = arg
		default:
			printError("unknown flag: %s", arg)
		}
	}

	if _, err := os.Stat(path); err == nil {
		if !force {
			printError("%s already exists (use --force to overwrite)", path)
		}
	} else if !os.IsNotExist(err) {
		printError("stat %s: %v", path, err)
	}

	if err := os.WriteFile(path, skillDoc, 0644); err != nil {
		printError("write skill file: %v", err)
	}

	fmt.Printf("%s created %s\n", styles.Success.Render("●"), styles.Title.Render(path))
	fmt.Println(styles.Faint.Render("point your AI coding agent at this file to teach it squix CLI usage"))
}
