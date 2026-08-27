package explorer

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/db"
)

type section struct {
	title  string
	items  []string
	kinds  map[string]string
	folded bool
	kind   string
}

type rowKind int

const (
	rowHeader rowKind = iota
	rowItem
)

type row struct {
	kind    rowKind
	section int
	item    int
}

type PendingAction int

const (
	ActionNone PendingAction = iota
	ActionSelectAll
	ActionColumns
	ActionIndexes
)

type Artifacts struct {
	Tables    []string
	Views     []string
	MatViews  []string
	Sequences []string
	Routines  []Routine
}

type Routine struct {
	Name string
	Kind string
}

type Model struct {
	width  int
	height int

	sections []section
	rows     []row
	cursor   int

	offsetY     int
	visibleRows int

	searchMode   bool
	searchQuery  string
	searchCursor int

	searchMatches []int
	matchIdx      int

	spinnerFrame   int
	panelKind      string
	panelTarget    string
	panelText      string
	panelScroll    int
	panelLoading   bool
	panelLoadStart time.Time

	helpOverlay bool

	conn         db.DatabaseConnection
	uiVisibility config.UIVisibility
	keyMap       *config.KeyMap

	pendingAction PendingAction
	selectedTable string

	statusMessage string
}

func New(
	conn db.DatabaseConnection,
	artifacts Artifacts,
	visibility config.UIVisibility,
	keyMap *config.KeyMap,
) Model {
	if keyMap == nil {
		keyMap = config.BuildKeyMap(nil)
	}

	m := Model{
		sections: []section{
			{title: "Tables", items: dedupeSorted(artifacts.Tables), kind: "table"},
			{title: "Views", items: dedupeSorted(artifacts.Views), kind: "view"},
			{title: "Materialized Views", items: dedupeSorted(artifacts.MatViews), kind: "matview"},
			{title: "Sequences", items: dedupeSorted(artifacts.Sequences), kind: "sequence"},
			{title: "Routines", items: routineNames(artifacts.Routines), kinds: routineKinds(artifacts.Routines), kind: "routine"},
		},
		visibleRows:  10,
		conn:         conn,
		uiVisibility: visibility,
		keyMap:       keyMap,
	}

	m.rebuildRows()
	m.clampOffset()
	return m
}

// Reopen clears the transient fields so that the same model can be run again
func (m Model) Reopen() Model {
	m.pendingAction = ActionNone
	m.selectedTable = ""
	m.statusMessage = ""
	return m
}

// SetStatusMessage shows a message in the explorer status line (e.g. when a
// selected table turns out to be empty)
func (m *Model) SetStatusMessage(msg string) {
	m.statusMessage = msg
}

func (m Model) Init() tea.Cmd {
	return tea.ClearScreen
}

func (m Model) PendingAction() PendingAction {
	return m.pendingAction
}

func (m Model) SelectedTable() string {
	return m.selectedTable
}

func (m Model) Cursor() int {
	return m.cursor
}

func (m Model) numRows() int {
	return len(m.rows)
}

func (m Model) selectedItemName() (string, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return "", false
	}
	r := m.rows[m.cursor]
	if r.kind != rowItem {
		return "", false
	}
	return m.sections[r.section].items[r.item], true
}

func (m Model) currentSectionKind() (string, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return "", false
	}
	si := m.rows[m.cursor].section
	if si < 0 || si >= len(m.sections) {
		return "", false
	}
	return m.sections[si].kind, true
}

func (m Model) currentSectionIdx() int {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return -1
	}
	return m.rows[m.cursor].section
}

func (m Model) cursorOnHeader() bool {
	return m.cursor >= 0 && m.cursor < len(m.rows) &&
		m.rows[m.cursor].kind == rowHeader
}

func queryableKind(kind string) bool {
	return kind == "table" || kind == "view" || kind == "matview"
}

func indexableKind(kind string) bool {
	return kind == "table" || kind == "matview"
}

func relatableKind(kind string) bool {
	return kind == "table"
}

func routineNames(routines []Routine) []string {
	names := make([]string, 0, len(routines))
	for _, r := range routines {
		names = append(names, r.Name)
	}
	return names
}

func routineKinds(routines []Routine) map[string]string {
	kinds := make(map[string]string, len(routines))
	for _, r := range routines {
		kinds[r.Name] = r.Kind
	}
	return kinds
}

func dedupeSorted(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, it := range items {
		name := strings.TrimSpace(it)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func (m *Model) rebuildRows() {
	var rows []row
	for si, sec := range m.sections {
		if len(sec.items) == 0 {
			continue
		}

		rows = append(rows, row{kind: rowHeader, section: si})
		if !sec.folded {
			for ii := range sec.items {
				rows = append(rows, row{kind: rowItem, section: si, item: ii})
			}
		}
	}

	m.rows = rows
	m.clampCursor()
}
