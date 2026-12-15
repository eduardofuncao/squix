package table

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/editor"
	"github.com/eduardofuncao/squix/internal/styles"
)

func (m Model) editAndRerunQuery() (tea.Model, tea.Cmd) {
	return m.launchEditor(m.currentQuery.SQL, "squix-edit-query-*.sql", editor.CursorAtEndOfFile, true, false,
		func(sql string, cancelled bool, err error) tea.Msg {
			if err != nil {
				return nil
			}
			if cancelled {
				return queryEditCompleteMsg{sql: "", cancelled: true}
			}
			editedSQL := strings.TrimSpace(sql)
			if editedSQL == "" {
				return nil
			}
			return queryEditCompleteMsg{
				sql:       editedSQL,
				cancelled: false,
			}
		})
}

type queryEditCompleteMsg struct {
	sql       string
	cancelled bool
}

func (m Model) handleQueryEditComplete(msg queryEditCompleteMsg) (tea.Model, tea.Cmd) {
	// If user cancelled (exited without saving)
	if msg.cancelled {
		m.statusMessage = styles.Error.Render("✗ Edit canceled")
		return m, tea.Tick(time.Millisecond*500, func(t time.Time) tea.Msg {
			return blinkMsg{}
		})
	}

	m.editedQuery = msg.sql
	m.shouldRerunQuery = true

	return m, tea.Quit
}
