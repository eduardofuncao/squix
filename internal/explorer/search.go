package explorer

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/styles"
)

func shouldUseCaseSensitive(query string) bool {
	for _, r := range query {
		if r >= 'A' && r <= 'Z' {
			return true
		}
	}
	return false
}

func containsMatch(value, query string, caseSensitive bool) bool {
	if caseSensitive {
		return strings.Contains(value, query)
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(query))
}

func (m Model) startSearch() Model {
	m.searchMode = true
	m.searchCursor = len(m.searchQuery)
	return m
}

func (m Model) handleSearchInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		return m.executeSearch()
	case "esc":
		m.searchMode = false
		if m.searchQuery == "" {
			m.clearSearch()
		}
		return m, nil
	case "backspace":
		if m.searchCursor > 0 && len(m.searchQuery) > 0 {
			m.searchQuery = m.searchQuery[:m.searchCursor-1] + m.searchQuery[m.searchCursor:]
			m.searchCursor--
		}
	case "left":
		if m.searchCursor > 0 {
			m.searchCursor--
		}
	case "right":
		if m.searchCursor < len(m.searchQuery) {
			m.searchCursor++
		}
	default:
		if len(msg.String()) == 1 {
			before := m.searchQuery[:m.searchCursor]
			after := ""
			if m.searchCursor < len(m.searchQuery) {
				after = m.searchQuery[m.searchCursor:]
			}
			m.searchQuery = before + msg.String() + after
			m.searchCursor++
		}
	}
	return m, nil
}

// executeSearch searches only the section the cursor is currently in. That
// section is loaded first if it has not been fetched yet.
func (m Model) executeSearch() (tea.Model, tea.Cmd) {
	m.searchMode = false

	if m.searchQuery == "" {
		return m.clearSearch(), nil
	}

	si := m.currentSectionIdx()
	if si < 0 || si >= len(m.sections) {
		return m.clearSearch(), nil
	}
	m.searchSection = si

	if m.sections[si].state == sectionReady {
		return m.finishSearch()
	}

	m.searchSeq++
	m.searchPending = true
	sec := &m.sections[si]
	sec.state = sectionLoading
	sec.err = nil
	m.cancelCounts()
	m.rebuildRows()
	m.statusMessage = styles.Faint.Render(fmt.Sprintf(
		"Searching %q in %s…", m.searchQuery, sec.title,
	))
	return m, searchLoadCmd(m.conn, sec.artifact, m.searchSeq)
}

// finishSearch computes matches in the searched section only, unfolds it on
// a hit and jumps to the first match.
func (m Model) finishSearch() (tea.Model, tea.Cmd) {
	m.searchPending = false

	si := m.searchSection
	if si < 0 || si >= len(m.sections) {
		return m.clearSearch(), nil
	}
	sec := &m.sections[si]
	if sec.state != sectionReady {
		msg := "load failed"
		if sec.err != nil {
			msg = sec.err.Error()
		}
		m.statusMessage = styles.Error.Render(msg)
		m.rebuildRows()
		return m, nil
	}

	caseSensitive := shouldUseCaseSensitive(m.searchQuery)
	matched := false
	for _, item := range sec.items {
		if containsMatch(item, m.searchQuery, caseSensitive) {
			matched = true
			break
		}
	}

	if !matched {
		m.searchMatches = nil
		m.matchIdx = 0
		m.statusMessage = styles.Error.Render(
			fmt.Sprintf("No matches for %q in %s", m.searchQuery, sec.title),
		)
		m.rebuildRows()
		return m, nil
	}

	sec.folded = false
	m.rebuildRows()

	m.searchMatches = m.searchMatches[:0]
	for ri, r := range m.rows {
		if r.kind != rowItem || r.section != si {
			continue
		}
		item := m.sections[r.section].items[r.item]
		if containsMatch(item, m.searchQuery, caseSensitive) {
			m.searchMatches = append(m.searchMatches, ri)
		}
	}

	m.matchIdx = 0
	m.cursor = m.searchMatches[0]
	m.clampOffset()
	m.statusMessage = styles.Faint.Render(
		fmt.Sprintf("Found %d matches for %q in %s", len(m.searchMatches), m.searchQuery, sec.title),
	)
	return m, nil
}

func (m Model) clearSearch() Model {
	m.searchMode = false
	m.searchQuery = ""
	m.searchCursor = 0
	m.searchSeq++
	m.searchPending = false
	m.searchSection = -1
	m.searchMatches = nil
	m.matchIdx = 0
	m.statusMessage = ""
	return m
}

func (m Model) nextMatch() Model {
	if len(m.searchMatches) == 0 {
		return m
	}
	m.matchIdx = (m.matchIdx + 1) % len(m.searchMatches)
	m.cursor = m.searchMatches[m.matchIdx]
	m.clampOffset()
	return m
}

func (m Model) prevMatch() Model {
	if len(m.searchMatches) == 0 {
		return m
	}
	m.matchIdx = (m.matchIdx - 1 + len(m.searchMatches)) % len(m.searchMatches)
	m.cursor = m.searchMatches[m.matchIdx]
	m.clampOffset()
	return m
}
