package explorer

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/db"
)

type fakeConn struct {
	*db.BaseConnection
	tables    []string
	views     []string
	matviews  []string
	sequences []string
	routines  []db.RoutineInfo
	err       error

	tableCalls  int
	viewCalls   int
	blockCounts bool
}

func newFakeConn() *fakeConn {
	return &fakeConn{BaseConnection: &db.BaseConnection{Name: "fake", DbType: "fake"}}
}

func (f *fakeConn) GetTables() ([]string, error) {
	f.tableCalls++
	return f.tables, f.err
}

func (f *fakeConn) GetViews() ([]string, error) {
	f.viewCalls++
	return f.views, f.err
}

func (f *fakeConn) GetMaterializedViews() ([]string, error) { return f.matviews, f.err }

func (f *fakeConn) GetSequences() ([]string, error) { return f.sequences, f.err }

func (f *fakeConn) GetRoutines() ([]db.RoutineInfo, error) { return f.routines, f.err }

func (f *fakeConn) GetArtifactCounts(ctx context.Context) (db.ArtifactCounts, error) {
	if f.blockCounts {
		<-ctx.Done()
		return db.ArtifactCounts{}, ctx.Err()
	}
	return db.ArtifactCounts{
		Tables:    len(f.tables),
		Views:     len(f.views),
		MatViews:  len(f.matviews),
		Sequences: len(f.sequences),
		Routines:  len(f.routines),
	}, f.err
}

func newTestModel(t *testing.T, conn db.DatabaseConnection, kinds []string) Model {
	t.Helper()
	return New(conn, kinds, config.UIVisibility{FooterKeymaps: false}, nil)
}

func runCmd(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatalf("expected a command, got nil")
	}
	return cmd()
}

func names(prefix string, n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("%s%03d", prefix, i))
	}
	return out
}

func findRow(m Model, kind rowKind, item int) int {
	for i, r := range m.rows {
		if r.kind == kind && (kind != rowItem || r.item == item) {
			return i
		}
	}
	return -1
}

func TestNewStartsFoldedAndLazy(t *testing.T) {
	conn := newFakeConn()
	conn.tables = names("t", 50)

	m := newTestModel(t, conn, []string{ArtifactTables, ArtifactViews})

	if len(m.sections) != 2 {
		t.Fatalf("sections = %d, want 2", len(m.sections))
	}
	for _, sec := range m.sections {
		if !sec.folded {
			t.Errorf("section %q should start folded", sec.title)
		}
		if sec.state != sectionUnloaded {
			t.Errorf("section %q should start unloaded", sec.title)
		}
		if got := sectionCountLabel(sec); got != "(…)" {
			t.Errorf("section %q label = %q, want (…)", sec.title, got)
		}
	}
	if conn.tableCalls != 0 {
		t.Errorf("tables fetched %d times before unfold, want 0", conn.tableCalls)
	}
	if len(m.rows) != 2 {
		t.Errorf("rows = %d, want 2 headers", len(m.rows))
	}
}

func TestUnfoldLoadsEntireSection(t *testing.T) {
	conn := newFakeConn()
	conn.tables = names("t", 450)

	m := newTestModel(t, conn, []string{ArtifactTables})
	m.cursor = 0 // Tables header

	next, cmd := m.toggleFold()
	m = next.(Model)
	if findRow(m, rowLoading, 0) < 0 {
		t.Errorf("loading row missing while section loads")
	}
	msg := runCmd(t, cmd).(artifactLoadedMsg)
	if conn.tableCalls != 1 {
		t.Fatalf("tables fetched %d times, want 1", conn.tableCalls)
	}
	next, _ = m.handleArtifactLoaded(msg)
	m = next.(Model)

	if m.sections[0].state != sectionReady {
		t.Fatalf("state = %v, want ready", m.sections[0].state)
	}
	if got := findRow(m, rowItem, 449); got < 0 {
		t.Errorf("last item not rendered")
	}
	if got := sectionCountLabel(m.sections[0]); got != "(450)" {
		t.Errorf("label = %q, want (450)", got)
	}
}

func TestJumpToLastRow(t *testing.T) {
	conn := newFakeConn()
	conn.tables = names("t", 450)

	m := newTestModel(t, conn, []string{ArtifactTables})
	m.cursor = 0
	next, cmd := m.toggleFold()
	m = next.(Model)
	msg := runCmd(t, cmd).(artifactLoadedMsg)
	next, _ = m.handleArtifactLoaded(msg)
	m = next.(Model)

	m = m.jumpToLastRow()
	r := m.rows[m.cursor]
	if r.kind != rowItem || r.item != 449 {
		t.Errorf("cursor = %+v, want last item 449", r)
	}
}

func TestCountsFillInTotals(t *testing.T) {
	conn := newFakeConn()
	m := newTestModel(t, conn, []string{ArtifactTables, ArtifactViews})

	if got := sectionCountLabel(m.sections[0]); got != "(…)" {
		t.Errorf("label before counts = %q, want (…)", got)
	}

	m = m.handleCounts(countsMsg{counts: db.ArtifactCounts{Tables: 1234, Views: 0}})

	if total := m.sections[0].total; total != 1234 {
		t.Errorf("tables total = %d, want 1234", total)
	}
	if total := m.sections[1].total; total != 0 {
		t.Errorf("views total = %d, want 0", total)
	}
	if got := sectionCountLabel(m.sections[0]); got != "(1234)" {
		t.Errorf("label = %q", got)
	}
}

func TestSearchOnlyCurrentSection(t *testing.T) {
	conn := newFakeConn()
	conn.tables = []string{"alpha", "target_table"}
	conn.views = names("v", 450)
	conn.views[250] = "target_view"
	conn.routines = []db.RoutineInfo{{Name: "target_proc", Kind: "procedure"}}

	m := newTestModel(
		t, conn,
		[]string{ArtifactTables, ArtifactViews, ArtifactRoutines},
	)
	m.cursor = 1 // Views header

	m.searchQuery = "target"
	next, cmd := m.executeSearch()
	m = next.(Model)
	for cmd != nil {
		msg := runCmd(t, cmd).(artifactLoadedMsg)
		next, cmd = m.handleArtifactLoaded(msg)
		m = next.(Model)
	}

	if m.searchPending {
		t.Errorf("search still pending")
	}
	if len(m.searchMatches) != 1 {
		t.Fatalf("matches = %d, want 1 (views only)", len(m.searchMatches))
	}
	if m.statusMessage == "" {
		t.Errorf("search should report a status message")
	}
	if conn.viewCalls != 1 {
		t.Errorf("views fetched %d times, want 1", conn.viewCalls)
	}
	if conn.tableCalls != 0 {
		t.Errorf("tables fetched %d times, want 0 (search scoped to cursor section)", conn.tableCalls)
	}
	if m.sections[0].state != sectionUnloaded {
		t.Errorf("tables section should stay unloaded, state = %v", m.sections[0].state)
	}
	if m.sections[2].state != sectionUnloaded {
		t.Errorf("routines section should stay unloaded, state = %v", m.sections[2].state)
	}
	if !m.sections[0].folded || !m.sections[2].folded {
		t.Errorf("non-searched sections should stay folded")
	}
	if m.sections[1].folded {
		t.Errorf("matching section should be unfolded")
	}
	if got := findRow(m, rowItem, 250); got < 0 {
		t.Errorf("matched view not rendered")
	}

	r := m.rows[m.cursor]
	if r.kind != rowItem || r.section != 1 {
		t.Fatalf("cursor = %+v, want views item", r)
	}
	if got := m.sections[r.section].items[r.item]; got != "target_view" {
		t.Errorf("match = %q, want target_view", got)
	}
}

func TestSearchLoadedSectionNoMatchOutsideScope(t *testing.T) {
	conn := newFakeConn()
	conn.tables = []string{"alpha"}
	conn.views = []string{"target_view"}

	m := newTestModel(t, conn, []string{ArtifactTables, ArtifactViews})
	m.cursor = 0 // Tables header

	// Load tables only.
	next, cmd := m.toggleFold()
	m = next.(Model)
	msg := runCmd(t, cmd).(artifactLoadedMsg)
	next, _ = m.handleArtifactLoaded(msg)
	m = next.(Model)

	m.searchQuery = "target"
	next, cmd = m.executeSearch()
	m = next.(Model)
	if cmd != nil {
		t.Fatalf("loaded section should search immediately, got cmd")
	}
	if len(m.searchMatches) != 0 {
		t.Errorf("matches = %d, want 0 (target only in views)", len(m.searchMatches))
	}
	if conn.viewCalls != 0 {
		t.Errorf("views fetched %d times, want 0", conn.viewCalls)
	}
}

func TestSectionErrorThenRetry(t *testing.T) {
	conn := newFakeConn()
	conn.tables = names("t", 10)
	conn.err = fmt.Errorf("boom")

	m := newTestModel(t, conn, []string{ArtifactTables})
	m.cursor = 0
	next, cmd := m.toggleFold()
	m = next.(Model)
	msg := runCmd(t, cmd).(artifactLoadedMsg)
	next, _ = m.handleArtifactLoaded(msg)
	m = next.(Model)

	if m.sections[0].state != sectionError {
		t.Fatalf("state = %v, want error", m.sections[0].state)
	}
	if findRow(m, rowNotice, 0) < 0 {
		t.Fatalf("error notice row missing")
	}

	m.cursor = findRow(m, rowNotice, 0)
	conn.err = nil
	next, cmd = m.retrySection()
	m = next.(Model)
	msg = runCmd(t, cmd).(artifactLoadedMsg)
	next, _ = m.handleArtifactLoaded(msg)
	m = next.(Model)

	if m.sections[0].state != sectionReady {
		t.Errorf("state = %v, want ready after retry", m.sections[0].state)
	}
}

func TestSectionLoadCancelsCounts(t *testing.T) {
	conn := newFakeConn()
	conn.tables = names("t", 3)
	conn.blockCounts = true

	m := newTestModel(t, conn, []string{ArtifactTables})
	m.cursor = 0

	countsResult := make(chan tea.Msg, 1)
	go func() { countsResult <- countsCmd(conn, m.countsHandle)() }()

	// Wait until the counts goroutine has registered its cancel func.
	deadline := time.Now().Add(2 * time.Second)
	for {
		m.countsHandle.mu.Lock()
		ready := m.countsHandle.cancel != nil
		m.countsHandle.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("counts goroutine never registered cancel")
		}
		time.Sleep(time.Millisecond)
	}

	next, cmd := m.toggleFold()
	m = next.(Model)
	if findRow(m, rowLoading, 0) < 0 {
		t.Fatalf("loading row missing while counts still running")
	}

	msg := runCmd(t, cmd).(artifactLoadedMsg)
	next, _ = m.handleArtifactLoaded(msg)
	m = next.(Model)
	if m.sections[0].state != sectionReady {
		t.Fatalf("state = %v, want ready (load must not wait for counts)", m.sections[0].state)
	}

	select {
	case raw := <-countsResult:
		cm := raw.(countsMsg)
		if !errors.Is(cm.err, context.Canceled) {
			t.Errorf("counts err = %v, want context.Canceled", cm.err)
		}
		m = m.handleCounts(cm)
		if m.countsFetched {
			t.Errorf("cancelled counts marked fetched; should retry on reopen")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("counts goroutine never returned after cancel")
	}
}
