package table

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func searchTestModel() Model {
	return Model{
		columns:     []string{"id", "name"},
		data:        [][]string{{"1", "alpha"}, {"2", "beta"}},
		visibleRows: 10,
		visibleCols: 10,
	}
}

func executeCellTerm(t *testing.T, m Model, term string) Model {
	t.Helper()
	m = m.startCellSearch()
	m.searchQuery = term
	m.searchCursor = len(term)
	out, _ := m.executeSearch()
	return out
}

func executeColTerm(t *testing.T, m Model, term string) Model {
	t.Helper()
	m = m.startColumnSearch()
	m.searchQuery = term
	m.searchCursor = len(term)
	out, _ := m.executeSearch()
	return out
}

func TestSearchTermPersistsPerKind(t *testing.T) {
	m := executeCellTerm(t, searchTestModel(), "alp")
	m = executeColTerm(t, m, "nam")

	if got := m.startCellSearch().searchQuery; got != "alp" {
		t.Errorf("cell search prefill = %q, want alp", got)
	}
	if got := m.startColumnSearch().searchQuery; got != "nam" {
		t.Errorf("column search prefill = %q, want nam", got)
	}

	// Cursor lands at end of the prefilled term.
	if cur := m.startCellSearch().searchCursor; cur != 3 {
		t.Errorf("cell search cursor = %d, want 3 (end)", cur)
	}

	// Matches from the executed searches survive reopening the input.
	reopened := m.startCellSearch()
	if len(reopened.searchMatches) != 1 {
		t.Errorf("cell matches after reopen = %d, want 1", len(reopened.searchMatches))
	}
}

func TestSearchEscRestoresPersistedTerm(t *testing.T) {
	m := executeCellTerm(t, searchTestModel(), "alp")

	m = m.startCellSearch()
	m.searchQuery = "alpX"
	m.searchCursor = len(m.searchQuery)

	out, _ := m.handleSearchInput(tea.KeyPressMsg{Code: tea.KeyEscape})
	if out.searchMode {
		t.Errorf("esc should exit search input mode")
	}
	if out.searchQuery != "alp" {
		t.Errorf("query after esc = %q, want restored alp", out.searchQuery)
	}
	if len(out.searchMatches) != 1 {
		t.Errorf("matches after esc = %d, want 1 (kept)", len(out.searchMatches))
	}
	if out.cellSearchQuery != "alp" {
		t.Errorf("persisted term after esc = %q, want alp", out.cellSearchQuery)
	}
}

func TestSearchEmptyExecuteClearsOwnKindOnly(t *testing.T) {
	m := executeCellTerm(t, searchTestModel(), "alp")
	m = executeColTerm(t, m, "nam")

	m = executeCellTerm(t, m, "")
	if m.cellSearchQuery != "" {
		t.Errorf("cell term = %q, want cleared", m.cellSearchQuery)
	}
	if len(m.searchMatches) != 0 {
		t.Errorf("cell matches = %d, want 0", len(m.searchMatches))
	}
	if m.columnSearchQuery != "nam" {
		t.Errorf("column term = %q, want nam (untouched)", m.columnSearchQuery)
	}
	if len(m.searchColMatches) != 1 {
		t.Errorf("column matches = %d, want 1 (untouched)", len(m.searchColMatches))
	}
}

func TestSearchTermSavedOnNoMatch(t *testing.T) {
	m := executeCellTerm(t, searchTestModel(), "zzz")
	if m.cellSearchQuery != "zzz" {
		t.Errorf("cell term = %q, want zzz saved despite no match", m.cellSearchQuery)
	}
	if got := m.startCellSearch().searchQuery; got != "zzz" {
		t.Errorf("prefill = %q, want zzz", got)
	}
}
