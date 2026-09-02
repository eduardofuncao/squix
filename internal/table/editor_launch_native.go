//go:build !js

package table

import (
	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/editor"
)

// launchEditor opens content in $EDITOR (native builds): temp file +
// tea.ExecProcess via editor.OpenExternal. done receives the edited
// content on exit, or cancelled=true when the file was left untouched
// (if cancelOnUnmodified). readOnly is a js-only concern; native editors
// open read-write and callers discard the result where documented.
func (m Model) launchEditor(content, tempPattern string, hint editor.CursorHint, cancelOnUnmodified, readOnly bool, done func(sql string, cancelled bool, err error) tea.Msg) (tea.Model, tea.Cmd) {
	return m, editor.OpenExternal(content, tempPattern, hint, cancelOnUnmodified, done)
}
