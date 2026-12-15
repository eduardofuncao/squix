package editor

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func keyMsg(code rune) tea.KeyPressMsg {
	// v2 KeyPressMsg: Code field holds the special key code.
	return tea.KeyPressMsg{Code: code}
}

func TestSessionDeleteUpdateValue(t *testing.T) {
	content := "UPDATE employees\nSET salary = '75000'\nWHERE id = '1';"
	s := NewSession(content, CursorAtUpdateValue, false, "")
	s.SetSize(100, 30)
	t.Logf("cursor row=%d col=%d line=%q", s.row, s.col, string(s.lines[s.row]))

	// Simulate Delete key (tea.KeyDelete) five times.
	for i := 0; i < 5; i++ {
		s.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	}
	for _, r := range "91000" {
		s.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	t.Logf("content after edit:\n%s", s.Content())
	if got := s.Content(); got != "UPDATE employees\nSET salary = '91000'\nWHERE id = '1';" {
		t.Fatalf("unexpected content: %q", got)
	}
	_ = keyMsg
}
