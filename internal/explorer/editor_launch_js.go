//go:build js && wasm

package explorer

import (
	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/editor"
)

// launchEditor opens the in-terminal editor session inside this model.
// See table's js launchEditor.
func (m Model) launchEditor(content, tempPattern string, hint editor.CursorHint, cancelOnUnmodified, readOnly bool, done func(sql string, cancelled bool, err error) tea.Msg) (tea.Model, tea.Cmd) {
	s := editor.NewSession(content, hint, readOnly, "")
	s.SetSize(m.width, m.height)
	m.editorSession = s
	m.editorDone = done
	return m, tea.ClearScreen
}
