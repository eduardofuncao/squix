//go:build js && wasm

package table

import (
	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/editor"
)

// launchEditor opens the in-terminal editor session inside this model
// (js/wasm builds have no $EDITOR to exec). Update/View route to the
// session while editorSession != nil; on completion done is invoked
// exactly as the native ExecProcess callback would be.
func (m Model) launchEditor(content, tempPattern string, hint editor.CursorHint, cancelOnUnmodified, readOnly bool, done func(sql string, cancelled bool, err error) tea.Msg) (tea.Model, tea.Cmd) {
	s := editor.NewSession(content, hint, readOnly, "")
	s.SetSize(m.width, m.height)
	m.editorSession = s
	m.editorDone = done
	return m, tea.ClearScreen
}
