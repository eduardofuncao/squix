package explorer

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/db"
)

func (m Model) openSequenceInfo() (tea.Model, tea.Cmd) {
	name, ok := m.selectedItemName()
	if !ok {
		return m, nil
	}
	return m.openPanel("sequence-info", name, loadSequenceInfoCmd(m.conn, name))
}

func loadSequenceInfoCmd(conn db.DatabaseConnection, name string) tea.Cmd {
	return func() tea.Msg {
		info, err := conn.GetSequenceInfo(name)
		if err != nil {
			return panelMsg{
				kind:   "sequence-info",
				target: name,
				err:    err,
			}
		}
		return panelMsg{
			kind:   "sequence-info",
			target: name,
			text:   formatSequenceInfo(info),
		}
	}
}

func formatSequenceInfo(info *db.SequenceInfo) string {
	lastValue := info.LastValue
	if strings.TrimSpace(lastValue) == "" {
		lastValue = "(not used yet)"
	}

	fields := []struct {
		label string
		value string
	}{
		{"last value:", lastValue},
		{"start:", info.StartValue},
		{"increment:", info.Increment},
		{"min:", info.MinValue},
		{"max:", info.MaxValue},
		{"cache:", info.CacheSize},
		{"cycle:", info.Cycle},
	}

	var b strings.Builder
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		fmt.Fprintf(&b, "%-12s %s\n", f.label, f.value)
	}

	if owner := strings.TrimSpace(info.OwnerTable); owner != "" {
		owned := owner
		if col := strings.TrimSpace(info.OwnerColumn); col != "" {
			owned = fmt.Sprintf("%s.%s", owner, col)
		}
		fmt.Fprintf(&b, "%-12s %s\n", "owned by:", owned)
	}

	if b.Len() == 0 {
		return "No sequence information available"
	}
	return strings.TrimSuffix(b.String(), "\n")
}
