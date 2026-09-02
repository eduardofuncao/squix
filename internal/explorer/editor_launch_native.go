//go:build !js

package explorer

import (
	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/editor"
)

// launchEditor opens content in $EDITOR (native builds). See
// table.launchEditor; explorer uses it read-only for definitions.
func (m Model) launchEditor(content, tempPattern string, hint editor.CursorHint, cancelOnUnmodified, readOnly bool, done func(sql string, cancelled bool, err error) tea.Msg) (tea.Model, tea.Cmd) {
	return m, editor.OpenExternal(content, tempPattern, hint, cancelOnUnmodified, done)
}
