package explorer

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/db"
	"github.com/eduardofuncao/squix/internal/editor"
)

// Artifact type names, shared with cmd/squix flag parsing.
const (
	ArtifactTables    = "tables"
	ArtifactViews     = "views"
	ArtifactMatViews  = "matviews"
	ArtifactSequences = "sequences"
	ArtifactRoutines  = "routines"
)

// sectionDefs is the fixed display order of explorer sections.
var sectionDefs = []struct {
	artifact string
	title    string
	kind     string
}{
	{ArtifactTables, "Tables", "table"},
	{ArtifactViews, "Views", "view"},
	{ArtifactMatViews, "Materialized Views", "matview"},
	{ArtifactSequences, "Sequences", "sequence"},
	{ArtifactRoutines, "Routines", "routine"},
}

type sectionState int

const (
	sectionUnloaded sectionState = iota
	sectionLoading
	sectionReady
	sectionError
)

type section struct {
	title    string
	artifact string
	kind     string

	items  []string          // names, nil until loaded
	kinds  map[string]string // routine name -> kind
	folded bool
	state  sectionState
	err    error
	total  int // -1 when unknown
}

type rowKind int

const (
	rowHeader rowKind = iota
	rowItem
	rowLoading
	rowNotice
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

type Model struct {
	width  int
	height int

	// editorSession is non-nil only in the js/wasm build while the
	// read-only in-terminal editor shows a definition.
	editorSession *editor.Session
	editorDone    func(sql string, cancelled bool, err error) tea.Msg

	sections []section
	rows     []row
	cursor   int

	offsetY     int
	visibleRows int

	countsFetched bool
	countsHandle  *countsHandle

	searchMode    bool
	searchQuery   string
	searchCursor  int
	searchSeq     int
	searchPending bool
	searchSection int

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
	artifacts []string,
	visibility config.UIVisibility,
	keyMap *config.KeyMap,
) Model {
	if keyMap == nil {
		keyMap = config.BuildKeyMap(nil)
	}

	m := Model{
		visibleRows:   10,
		searchSection: -1,
		countsHandle:  newCountsHandle(),
		conn:          conn,
		uiVisibility:  visibility,
		keyMap:        keyMap,
	}

	for _, def := range sectionDefs {
		if !slices.Contains(artifacts, def.artifact) {
			continue
		}
		m.sections = append(m.sections, section{
			title:    def.title,
			artifact: def.artifact,
			kind:     def.kind,
			folded:   true,
			state:    sectionUnloaded,
			total:    -1,
		})
	}

	m.rebuildRows()
	m.clampOffset()
	return m
}

// Reopen clears the transient fields so that the same model can be run again.
// Loaded sections and fold state are preserved.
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
	if m.conn == nil || m.countsFetched {
		return tea.ClearScreen
	}
	return tea.Batch(tea.ClearScreen, countsCmd(m.conn, m.countsHandle))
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

func (m Model) cursorOnLoading() bool {
	return m.cursor >= 0 && m.cursor < len(m.rows) &&
		m.rows[m.cursor].kind == rowLoading
}

func (m Model) cursorOnNotice() bool {
	return m.cursor >= 0 && m.cursor < len(m.rows) &&
		m.rows[m.cursor].kind == rowNotice
}

func (m Model) sectionIdxByArtifact(artifact string) int {
	for i, sec := range m.sections {
		if sec.artifact == artifact {
			return i
		}
	}
	return -1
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

// sectionCountLabel renders the parenthesised counter next to a section title.
func sectionCountLabel(sec section) string {
	switch sec.state {
	case sectionReady:
		return fmt.Sprintf("(%d)", len(sec.items))
	case sectionLoading:
		if sec.total >= 0 {
			return fmt.Sprintf("(…/%d)", sec.total)
		}
		return "(…)"
	case sectionError:
		return "(⚠)"
	}
	if sec.total >= 0 {
		return fmt.Sprintf("(%d)", sec.total)
	}
	return "(…)"
}

func (m *Model) rebuildRows() {
	var rows []row
	for si, sec := range m.sections {
		rows = append(rows, row{kind: rowHeader, section: si})
		if sec.folded {
			continue
		}
		switch sec.state {
		case sectionLoading:
			rows = append(rows, row{kind: rowLoading, section: si})
		case sectionError:
			rows = append(rows, row{kind: rowNotice, section: si})
		case sectionReady:
			for ii := range sec.items {
				rows = append(rows, row{kind: rowItem, section: si, item: ii})
			}
		}
	}

	m.rows = rows
	m.searchMatches = nil
	m.matchIdx = 0
	m.clampCursor()
}
