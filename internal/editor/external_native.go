//go:build !js

package editor

import (
	"os"

	tea "charm.land/bubbletea/v2"
)

// OpenExternal writes content to a temp file, opens it in $EDITOR via
// tea.ExecProcess, and invokes done with the edited content when the
// editor exits. When cancelOnUnmodified is true, an editor exit that
// leaves the file untouched (vim :q, esc-cancel in the web editor) is
// reported as cancelled=true instead of the original content.
// Native builds only; js/wasm uses Session embedded in the host model.
func OpenExternal(content, tempPattern string, hint CursorHint, cancelOnUnmodified bool, done func(sql string, cancelled bool, err error) tea.Msg) tea.Cmd {
	tmpFile, err := os.CreateTemp("", tempPattern)
	if err != nil {
		return func() tea.Msg { return done("", false, err) }
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.WriteString(content); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return func() tea.Msg { return done("", false, err) }
	}
	tmpFile.Close()

	before, statErr := os.Stat(tmpPath)
	if statErr != nil {
		os.Remove(tmpPath)
		return func() tea.Msg { return done("", false, statErr) }
	}

	cmd := BuildCommand(GetEditorCommand(), tmpPath, content, hint)
	return tea.ExecProcess(cmd, func(execErr error) tea.Msg {
		defer os.Remove(tmpPath)
		if cancelOnUnmodified {
			after, err := os.Stat(tmpPath)
			if err == nil && !after.ModTime().After(before.ModTime()) {
				return done("", true, nil)
			}
		}
		if execErr != nil {
			return done("", false, execErr)
		}
		data, err := os.ReadFile(tmpPath)
		if err != nil {
			return done("", false, err)
		}
		return done(string(data), false, nil)
	})
}
