package explorer

import (
	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/styles"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.editorSession != nil {
		if ws, ok := msg.(tea.WindowSizeMsg); ok {
			m = m.handleWindowResize(ws)
			m.editorSession.SetSize(ws.Width, ws.Height)
			return m, nil
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			m.editorSession.Update(msg)
			if m.editorSession.Done() {
				done := m.editorDone
				content, cancelled := m.editorSession.Content(), !m.editorSession.Saved()
				m.editorSession, m.editorDone = nil, nil
				if done != nil {
					if emsg := done(content, cancelled, nil); emsg != nil {
						return m.Update(emsg)
					}
				}
				return m, tea.ClearScreen
			}
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.handleKeyPress(msg)
	case panelMsg:
		return m.handlePanelMsg(msg)
	case countsMsg:
		return m.handleCounts(msg), nil
	case artifactLoadedMsg:
		return m.handleArtifactLoaded(msg)
	case spinnerTickMsg:
		return m.handleSpinnerTick(), m.spinCmd()
	case tea.WindowSizeMsg:
		return m.handleWindowResize(msg), nil
	}
	return m, nil
}

func (m Model) handleKeyPress(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.helpOverlay {
		action, matched := m.keyMap.ResolveKey(config.ModeHelp, key)
		if matched && action == config.ActionHelpClose {
			m.helpOverlay = false
		}
		return m, nil
	}

	if m.panelKind != "" {
		return m.handlePanelKeyPress(key)
	}

	if m.searchMode {
		return m.handleSearchInput(msg)
	}

	if key == "esc" && (m.searchPending || len(m.searchMatches) > 0) {
		return m.clearSearch(), nil
	}

	action, matched := m.keyMap.ResolveKey(config.ModeExplorer, key)
	if !matched {
		return m, nil
	}

	switch action {
	case config.ActionQuit:
		return m, tea.Quit
	case config.ActionHelp:
		m.helpOverlay = true
		return m, nil
	case config.ActionToggleFooter:
		m.uiVisibility.FooterKeymaps = !m.uiVisibility.FooterKeymaps
		return m, nil

	case config.ActionMoveUp:
		return m.moveUp(), nil
	case config.ActionMoveDown:
		return m.moveDown(), nil
	case config.ActionJumpFirstRow:
		return m.jumpToFirstRow(), nil
	case config.ActionJumpLastRow:
		return m.jumpToLastRow(), nil
	case config.ActionPageUp:
		return m.pageUp(), nil
	case config.ActionPageDown:
		return m.pageDown(), nil

	case config.ActionExplorerSelect:
		if m.cursorOnHeader() {
			return m.toggleFold()
		}
		if m.cursorOnLoading() {
			return m, nil
		}
		if m.cursorOnNotice() {
			return m.retrySection()
		}
		return m.defaultSelectAction()
	case config.ActionExplorerColumns:
		return m.selectForQuery(ActionColumns)
	case config.ActionExplorerIndexes:
		return m.selectForQuery(ActionIndexes)
	case config.ActionExplorerRelations:
		return m.openRelations()
	case config.ActionExplorerDefinition:
		return m.openDefinition()
	case config.ActionExplorerToggleFold:
		return m.toggleFold()

	case config.ActionSearch:
		return m.startSearch(), nil
	case config.ActionNextMatch:
		return m.nextMatch(), nil
	case config.ActionPrevMatch:
		return m.prevMatch(), nil
	}

	return m, nil
}

// defaultSelectAction picks the most useful action for the kind of item
// under the cursor so that enter always does something sensible
func (m Model) defaultSelectAction() (tea.Model, tea.Cmd) {
	kind, ok := m.currentSectionKind()
	if !ok {
		return m, nil
	}
	switch kind {
	case "routine":
		return m.openDefinition()
	case "sequence":
		return m.openSequenceInfo()
	default:
		return m.selectForQuery(ActionSelectAll)
	}
}

func (m Model) selectForQuery(action PendingAction) (tea.Model, tea.Cmd) {
	name, ok := m.selectedItemName()
	if !ok {
		return m, nil
	}
	kind, ok := m.currentSectionKind()
	if !ok || !actionAllowed(kind, action) {
		m.statusMessage = styles.Faint.Render("Not available for this item")
		return m, nil
	}
	m.pendingAction = action
	m.selectedTable = name
	return m, tea.Quit
}

// actionAllowed reports whether the pending action makes sense for the kind
// of item under the cursor (e.g. indexes only exist on tables and
// materialized views)
func actionAllowed(kind string, action PendingAction) bool {
	switch action {
	case ActionIndexes:
		return indexableKind(kind)
	default:
		return queryableKind(kind)
	}
}

func (m Model) moveUp() Model {
	if m.cursor > 0 {
		m.cursor--
		m.clampOffset()
	}
	return m
}

func (m Model) moveDown() Model {
	if m.cursor < m.numRows()-1 {
		m.cursor++
		m.clampOffset()
	}
	return m
}

func (m Model) jumpToFirstRow() Model {
	m.cursor = 0
	m.offsetY = 0
	return m
}

func (m Model) jumpToLastRow() Model {
	if len(m.rows) > 0 {
		m.cursor = len(m.rows) - 1
	}
	m.clampOffset()
	return m
}

func (m Model) pageUp() Model {
	m.cursor -= m.visibleRows
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.clampOffset()
	return m
}

func (m Model) pageDown() Model {
	if m.numRows() == 0 {
		return m
	}
	m.cursor += m.visibleRows
	if m.cursor >= m.numRows() {
		m.cursor = m.numRows() - 1
	}
	m.clampOffset()
	return m
}

func (m Model) toggleFold() (tea.Model, tea.Cmd) {
	si := m.currentSectionIdx()
	if si < 0 || si >= len(m.sections) {
		return m, nil
	}

	prevKind := m.rows[m.cursor].kind
	prevItem := m.rows[m.cursor].item
	wasFolded := m.sections[si].folded
	m.sections[si].folded = !wasFolded

	var cmd tea.Cmd
	if !m.sections[si].folded {
		sec := &m.sections[si]
		if sec.state == sectionUnloaded || sec.state == sectionError {
			sec.state = sectionLoading
			sec.err = nil
			m.cancelCounts()
			cmd = loadArtifactCmd(m.conn, sec.artifact)
		}
	}

	m.rebuildRows()
	if len(m.searchMatches) > 0 {
		m.searchMatches = nil
		m.matchIdx = 0
	}

	if wasFolded {
		m.setCursorToHeader(si)
	} else if prevKind == rowItem {
		if !m.setCursorToItem(si, prevItem) {
			m.setCursorToHeader(si)
		}
	} else {
		m.setCursorToHeader(si)
	}
	return m, cmd
}

func (m *Model) setCursorToHeader(sectionIdx int) {
	for i, r := range m.rows {
		if r.kind == rowHeader && r.section == sectionIdx {
			m.cursor = i
			m.clampOffset()
			return
		}
	}
	m.clampCursor()
}

func (m *Model) setCursorToItem(sectionIdx, itemIdx int) bool {
	for i, r := range m.rows {
		if r.kind == rowItem && r.section == sectionIdx && r.item == itemIdx {
			m.cursor = i
			m.clampOffset()
			return true
		}
	}
	return false
}

func (m *Model) clampCursor() {
	if m.cursor >= m.numRows() {
		m.cursor = m.numRows() - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *Model) clampOffset() {
	m.clampCursor()
	if m.visibleRows <= 0 {
		return
	}
	if m.cursor < m.offsetY {
		m.offsetY = m.cursor
	}
	if m.cursor >= m.offsetY+m.visibleRows {
		m.offsetY = m.cursor - m.visibleRows + 1
	}
	if m.offsetY > max(m.numRows()-m.visibleRows, 0) {
		m.offsetY = max(m.numRows()-m.visibleRows, 0)
	}
	if m.offsetY < 0 {
		m.offsetY = 0
	}
}

func (m Model) handleWindowResize(msg tea.WindowSizeMsg) Model {
	m.width = msg.Width
	m.height = msg.Height
	// Keep the viewport height tied to the window, not to the current row
	// count: sections grow as they are lazily loaded.
	m.visibleRows = max(m.height-chromeLines(), 3)
	m.clampOffset()
	return m
}
