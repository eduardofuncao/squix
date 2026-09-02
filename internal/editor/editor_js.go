//go:build js && wasm

package editor

import (
	"os"

	"github.com/eduardofuncao/squix/internal/tuiio"
)

// The js/wasm build has no external $EDITOR to exec. Editing happens in
// the in-terminal Session editor (session.go) over the same BubbleTea
// input/output as every other TUI in squix.

// GetEditorCommand returns the pseudo-editor name shown in help text.
func GetEditorCommand() string { return "squix-editor" }

// CheckEditor always succeeds in the browser build.
func CheckEditor() (string, error) { return GetEditorCommand(), nil }

// runSession runs a standalone editor session and returns it.
func runSession(content string, hint CursorHint, readOnly bool, title string) (*Session, error) {
	s := NewSession(content, hint, readOnly, title)
	if w, h := tuiio.Size(); w > 0 && h > 0 {
		s.width, s.height = w, h
	}
	final, err := tuiio.RunProgram("editor", s)
	if err != nil {
		return s, err
	}
	if fs, ok := final.(*Session); ok {
		return fs, nil
	}
	return s, nil
}

// EditTempFile runs the session editor over content. cancelled mirrors
// the native semantics: true when the user exits without saving.
func EditTempFile(content, prefix string) (string, bool, error) {
	s, err := runSession(content, CursorAtTop, false, "squix editor")
	if err != nil {
		return "", false, err
	}
	if !s.Saved() {
		return "", true, nil
	}
	return s.Content(), false, nil
}

// EditTempFileWithTemplate is EditTempFile plus instruction stripping,
// matching the native implementation.
func EditTempFileWithTemplate(template, prefix string) (string, bool, error) {
	editedContent, cancelled, err := EditTempFile(template, prefix)
	if err != nil {
		return "", false, err
	}
	if cancelled {
		return "", true, nil
	}
	if HasInstructions(editedContent) {
		editedContent = StripInstructions(editedContent)
	}
	return editedContent, false, nil
}

// EditFile opens path in the session editor; on save the file is rewritten.
func EditFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s, err := runSession(string(data), CursorAtTop, false, path)
	if err != nil {
		return err
	}
	if !s.Saved() {
		return nil
	}
	return os.WriteFile(path, []byte(s.Content()), 0644)
}
