package explorer

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/db"
	"github.com/eduardofuncao/squix/internal/editor"
	"github.com/eduardofuncao/squix/internal/explain"
	"github.com/eduardofuncao/squix/internal/spinner"
	"github.com/eduardofuncao/squix/internal/styles"
)

const relationsDepth = 2

type panelMsg struct {
	target string
	kind   string
	text   string
	err    error
}

type spinnerTickMsg struct{}

func (m Model) openRelations() (tea.Model, tea.Cmd) {
	name, ok := m.selectedItemName()
	if !ok {
		m.statusMessage = styles.Faint.Render("Not available for this item")
		return m, nil
	}
	kind, ok := m.currentSectionKind()
	if !ok || !relatableKind(kind) {
		m.statusMessage = styles.Faint.Render("Not available for this item")
		return m, nil
	}
	return m.openPanel("relations", name, loadRelationsCmd(m.conn, name))
}

func (m Model) openDefinition() (tea.Model, tea.Cmd) {
	name, ok := m.selectedItemName()
	if !ok {
		m.statusMessage = styles.Faint.Render("Not available for this item")
		return m, nil
	}
	kind, ok := m.currentSectionKind()
	if !ok || kind == "" {
		m.statusMessage = styles.Faint.Render("Not available for this item")
		return m, nil
	}
	if kind == "sequence" {
		return m.openSequenceInfo()
	}
	return m.openPanel("definition", name, loadDefinitionCmd(m.conn, kind, name))
}

func (m Model) openPanel(kind, target string, cmd tea.Cmd) (tea.Model, tea.Cmd) {
	m.panelKind = kind
	m.panelTarget = target
	m.panelText = ""
	m.panelScroll = 0
	m.panelLoading = true
	m.panelLoadStart = time.Now()
	m.statusMessage = ""
	return m, tea.Batch(cmd, m.spinCmd())
}

func loadRelationsCmd(conn db.DatabaseConnection, tableName string) tea.Cmd {
	return func() tea.Msg {
		return panelMsg{
			target: tableName,
			text:   explain.BuildTree(conn, tableName, relationsDepth, false),
		}
	}
}

func loadDefinitionCmd(conn db.DatabaseConnection, kind, name string) tea.Cmd {
	return func() tea.Msg {
		def, err := conn.GetDefinition(kind, name)
		return panelMsg{
			target: name,
			kind:   kind,
			text:   def,
			err:    err,
		}
	}
}

func (m Model) handlePanelMsg(msg panelMsg) (tea.Model, tea.Cmd) {
	if msg.target != m.panelTarget {
		return m, nil
	}
	if m.panelKind == "definition" {
		return m.openDefinitionInEditor(msg.kind, msg.target, msg.text, msg.err)
	}
	if m.panelKind == "sequence-info" && msg.err != nil {
		m.clearPanel()
		m.statusMessage = styles.Error.Render(fmt.Sprintf("Could not load sequence info: %v", msg.err))
		return m, nil
	}
	m.panelLoading = false
	m.panelText = msg.text
	m.panelScroll = 0
	return m, nil
}

// openDefinitionInEditor discards the panel state and opens the fetched
// definition in $EDITOR (read-only viewing; edits are discarded).
func (m Model) openDefinitionInEditor(kind, name, def string, loadErr error) (tea.Model, tea.Cmd) {
	m.clearPanel()
	if loadErr != nil {
		m.statusMessage = styles.Error.Render(fmt.Sprintf("Could not load definition: %v", loadErr))
		return m, nil
	}

	content := definitionHeader(kind, name) + def

	tmpFile, err := os.CreateTemp("", "squix-definition-*.sql")
	if err != nil {
		m.statusMessage = styles.Error.Render(fmt.Sprintf("Could not create temp file: %v", err))
		return m, nil
	}
	tmpPath := tmpFile.Name()

	if _, err := tmpFile.WriteString(content); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		m.statusMessage = styles.Error.Render(fmt.Sprintf("Could not write temp file: %v", err))
		return m, nil
	}
	tmpFile.Close()

	cmd := editor.BuildCommand(editor.GetEditorCommand(), tmpPath, content, editor.CursorAtTop)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		os.Remove(tmpPath)
		return nil
	})
}

func definitionHeader(kind, name string) string {
	label := strings.ToUpper(kind)
	if kind == "matview" {
		label = "MATERIALIZED VIEW"
	}
	return fmt.Sprintf("-- %s %s\n\n", label, name)
}

func (m *Model) clearPanel() {
	m.panelKind = ""
	m.panelTarget = ""
	m.panelText = ""
	m.panelScroll = 0
	m.panelLoading = false
}

func (m Model) spinCmd() tea.Cmd {
	if !m.panelLoading {
		return nil
	}
	return tea.Tick(spinner.TickInterval, func(time.Time) tea.Msg {
		return spinnerTickMsg{}
	})
}

func (m Model) handleSpinnerTick() Model {
	if m.panelLoading {
		m.spinnerFrame = (m.spinnerFrame + 1) % len(spinner.Stages)
	}
	return m
}

func (m Model) handlePanelKeyPress(key string) (tea.Model, tea.Cmd) {
	action, matched := m.keyMap.ResolveKey(config.ModeExplorerRelations, key)
	if matched {
		switch action {
		case config.ActionQuit:
			m.clearPanel()
			return m, nil

		case config.ActionMoveUp:
			return m.scrollPanel(-1), nil
		case config.ActionMoveDown:
			return m.scrollPanel(1), nil
		}
	}
	return m, nil
}

func (m Model) scrollPanel(delta int) Model {
	maxScroll := max(len(m.panelLines())-m.panelViewportHeight(), 0)
	next := clampInt(m.panelScroll+delta, 0, maxScroll)
	m.panelScroll = next
	return m
}

func clampInt(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}
