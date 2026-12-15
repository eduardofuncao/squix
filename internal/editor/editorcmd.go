//go:build !js

package editor

import (
	"fmt"
	"os/exec"
)

// BuildCommand creates an exec.Cmd with cursor positioning based on the editor type.
// Native builds only: the js/wasm build uses Session (session.go) instead.
func BuildCommand(editorCmd, tmpPath, content string, cursorHint CursorHint) *exec.Cmd {
	line, col := findCursorPosition(content, cursorHint)

	switch editorCmd {
	case "vim", "nvim":
		// For vim/neovim:  +call cursor(line, col)
		return exec.Command(editorCmd, fmt.Sprintf("+call cursor(%d,%d)", line, col), tmpPath)
	case "nano":
		// For nano: +LINE,COLUMN
		return exec.Command(editorCmd, fmt.Sprintf("+%d,%d", line, col), tmpPath)
	case "emacs":
		// For emacs: +LINE: COLUMN
		return exec.Command(editorCmd, fmt.Sprintf("+%d:%d", line, col), tmpPath)
	case "code", "vscode":
		// For VS Code: --goto file:line:column --wait
		return exec.Command(editorCmd, "--goto", fmt.Sprintf("%s:%d:%d", tmpPath, line, col), "--wait")
	default:
		// Fallback:  just open the file
		return exec.Command(editorCmd, tmpPath)
	}
}
