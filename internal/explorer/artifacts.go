package explorer

import (
	"context"
	"errors"
	"fmt"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/eduardofuncao/squix/internal/db"
)

// countsHandle holds the cancel func of the in-flight counts query so a
// section load can preempt it (some drivers serialize queries on one
// connection, so a slow count would block opening a section).
type countsHandle struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func newCountsHandle() *countsHandle { return &countsHandle{} }

func (h *countsHandle) set(cancel context.CancelFunc) {
	h.mu.Lock()
	h.cancel = cancel
	h.mu.Unlock()
}

func (h *countsHandle) clear() {
	h.mu.Lock()
	h.cancel = nil
	h.mu.Unlock()
}

func (h *countsHandle) cancelNow() {
	h.mu.Lock()
	cancel := h.cancel
	h.cancel = nil
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

type countsMsg struct {
	counts db.ArtifactCounts
	err    error
}

type artifactLoadedMsg struct {
	artifact     string
	items        []string
	routineKinds map[string]string
	err          error

	forSearch bool
	seq       int
}

func countsCmd(conn db.DatabaseConnection, h *countsHandle) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if h != nil {
			h.set(cancel)
		}
		counts, err := conn.GetArtifactCounts(ctx)
		return countsMsg{counts: counts, err: err}
	}
}

// cancelCounts aborts the startup counts query, if still running, so a
// section load is never stuck behind it.
func (m Model) cancelCounts() {
	if m.countsHandle != nil {
		m.countsHandle.cancelNow()
	}
}

func loadArtifactCmd(conn db.DatabaseConnection, artifact string) tea.Cmd {
	return loadCmd(conn, artifact, false, 0)
}

func searchLoadCmd(conn db.DatabaseConnection, artifact string, seq int) tea.Cmd {
	return loadCmd(conn, artifact, true, seq)
}

func loadCmd(conn db.DatabaseConnection, artifact string, forSearch bool, seq int) tea.Cmd {
	return func() tea.Msg {
		items, kinds, err := loadArtifact(conn, artifact)
		return artifactLoadedMsg{
			artifact:     artifact,
			items:        items,
			routineKinds: kinds,
			err:          err,
			forSearch:    forSearch,
			seq:          seq,
		}
	}
}

// loadArtifact fetches and normalises the names for a single section.
func loadArtifact(conn db.DatabaseConnection, artifact string) ([]string, map[string]string, error) {
	switch artifact {
	case ArtifactTables:
		names, err := conn.GetTables()
		return dedupeSorted(names), nil, err
	case ArtifactViews:
		names, err := conn.GetViews()
		return dedupeSorted(names), nil, err
	case ArtifactMatViews:
		names, err := conn.GetMaterializedViews()
		return dedupeSorted(names), nil, err
	case ArtifactSequences:
		names, err := conn.GetSequences()
		return dedupeSorted(names), nil, err
	case ArtifactRoutines:
		routines, err := conn.GetRoutines()
		if err != nil {
			return nil, nil, err
		}
		names := make([]string, 0, len(routines))
		kinds := make(map[string]string, len(routines))
		for _, r := range routines {
			names = append(names, r.Name)
			kinds[r.Name] = r.Kind
		}
		return dedupeSorted(names), kinds, nil
	default:
		return nil, nil, fmt.Errorf("unknown artifact type %q", artifact)
	}
}

func (m Model) handleCounts(msg countsMsg) Model {
	if m.countsHandle != nil {
		m.countsHandle.clear()
	}
	if msg.err != nil {
		// Cancelled by a section load: leave countsFetched false so counts
		// are retried next time the explorer is opened.
		if errors.Is(msg.err, context.Canceled) ||
			errors.Is(msg.err, context.DeadlineExceeded) {
			return m
		}
		m.countsFetched = true
		return m
	}
	m.countsFetched = true
	for i := range m.sections {
		sec := &m.sections[i]
		if sec.state != sectionUnloaded || sec.total >= 0 {
			continue
		}
		switch sec.artifact {
		case ArtifactTables:
			sec.total = msg.counts.Tables
		case ArtifactViews:
			sec.total = msg.counts.Views
		case ArtifactMatViews:
			sec.total = msg.counts.MatViews
		case ArtifactSequences:
			sec.total = msg.counts.Sequences
		case ArtifactRoutines:
			sec.total = msg.counts.Routines
		}
	}
	return m
}

func (m Model) handleArtifactLoaded(msg artifactLoadedMsg) (tea.Model, tea.Cmd) {
	si := m.sectionIdxByArtifact(msg.artifact)
	if si < 0 {
		return m, nil
	}

	sec := &m.sections[si]
	if msg.err != nil {
		sec.state = sectionError
		sec.err = msg.err
	} else {
		sec.items = msg.items
		sec.kinds = msg.routineKinds
		sec.state = sectionReady
		sec.err = nil
		sec.total = len(msg.items)
	}
	m.rebuildRows()

	if msg.forSearch && m.searchPending && msg.seq == m.searchSeq {
		return m.finishSearch()
	}
	return m, nil
}

// retrySection reloads a section whose fetch failed.
func (m Model) retrySection() (tea.Model, tea.Cmd) {
	si := m.currentSectionIdx()
	if si < 0 || si >= len(m.sections) {
		return m, nil
	}

	sec := &m.sections[si]
	sec.state = sectionLoading
	sec.err = nil
	m.cancelCounts()
	m.rebuildRows()
	return m, loadArtifactCmd(m.conn, sec.artifact)
}
