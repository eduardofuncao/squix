package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/eduardofuncao/squix/internal/parser"
)

// Session is a minimal in-terminal text editor. It is the editor for
// js/wasm builds (where no external $EDITOR can run): the user edits the
// buffer with arrows/home/end/pgup/pgdn, `ctrl+s` saves, `esc` cancels.
// The same model also runs standalone (see EditFile in the js build).
// Native builds never instantiate it; they keep exec-ing $EDITOR.
type Session struct {
	Title    string
	ReadOnly bool

	lines  [][]rune
	row    int // cursor row
	col    int // cursor column, in runes
	top    int // first visible row
	width  int
	height int

	done  bool
	saved bool
}

// NewSession builds a Session over content (split on \n; a trailing
// newline is preserved by Content) with the cursor placed per hint.
func NewSession(content string, hint CursorHint, readOnly bool, title string) *Session {
	raw := strings.Split(content, "\n")
	lines := make([][]rune, len(raw))
	for i, l := range raw {
		lines[i] = []rune(l)
	}
	s := &Session{Title: title, ReadOnly: readOnly, lines: lines}
	line, col := findCursorPosition(content, hint)
	s.row = min(max(line-1, 0), len(lines)-1)
	// findCursorPosition reports a byte column; convert to runes.
	s.col = len([]rune(lines[s.row][:min(col-1, len(lines[s.row]))]))
	return s
}

// Content returns the edited text.
func (s *Session) Content() string {
	parts := make([]string, len(s.lines))
	for i, l := range s.lines {
		parts[i] = string(l)
	}
	return strings.Join(parts, "\n")
}

// Done reports whether the session has finished (saved or cancelled).
func (s *Session) Done() bool { return s.done }

// SetSize records the viewport size (used when embedded in a host model
// that owns WindowSizeMsg handling).
func (s *Session) SetSize(w, h int) { s.width, s.height = w, h }

// Saved reports whether the user saved (false = cancelled / read-only).
func (s *Session) Saved() bool { return s.saved }

// Init implements tea.Model.
func (s *Session) Init() tea.Cmd { return nil }

func (s *Session) clampCol() {
	if s.row < 0 {
		s.row = 0
	}
	if s.row > len(s.lines)-1 {
		s.row = len(s.lines) - 1
	}
	if s.col < 0 {
		s.col = 0
	}
	if s.col > len(s.lines[s.row]) {
		s.col = len(s.lines[s.row])
	}
}

// Update implements tea.Model.
func (s *Session) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
		return s, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+s":
			if !s.ReadOnly {
				s.saved = true
				s.done = true
				return s, tea.Batch(tea.ClearScreen, tea.Quit)
			}
			return s, nil
		case "esc", "ctrl+c":
			s.done = true
			return s, tea.Batch(tea.ClearScreen, tea.Quit)
		case "q":
			if s.ReadOnly {
				s.done = true
				return s, tea.Batch(tea.ClearScreen, tea.Quit)
			}
		case "up":
			s.row--
		case "down":
			s.row++
		case "left":
			s.col--
		case "right":
			s.col++
		case "ctrl+a":
			s.col = 0
		case "ctrl+e":
			s.col = len(s.lines[s.row])
		case "home":
			s.col = 0
		case "end":
			s.col = len(s.lines[s.row])
		case "pgup":
			s.row -= s.pageRows()
		case "pgdown":
			s.row += s.pageRows()
		case "enter":
			if s.ReadOnly {
				s.done = true
				return s, tea.Batch(tea.ClearScreen, tea.Quit)
			}
			s.splitLine()
		case "backspace":
			if !s.ReadOnly {
				s.backspace()
			}
		case "delete":
			if !s.ReadOnly {
				s.deleteChar()
			}
		default:
			if s.ReadOnly {
				return s, nil
			}
			if t := msg.Key().Text; t != "" {
				s.insertText(t)
			}
		}
		s.clampCol()
		s.ensureVisible()
		return s, nil
	}
	return s, nil
}

func (s *Session) pageRows() int {
	if s.height > 3 {
		return s.height - 3
	}
	return 10
}

func (s *Session) insertText(t string) {
	for _, r := range t {
		if r == '\n' {
			s.splitLine()
			continue
		}
		if !unicode.IsPrint(r) && r != '\t' {
			continue
		}
		line := s.lines[s.row]
		line = append(line, 0)
		copy(line[s.col+1:], line[s.col:])
		line[s.col] = r
		s.lines[s.row] = line
		s.col++
	}
}

func (s *Session) splitLine() {
	line := s.lines[s.row]
	rest := append([]rune(nil), line[s.col:]...)
	s.lines[s.row] = line[:s.col]
	s.lines = append(s.lines, nil)
	copy(s.lines[s.row+2:], s.lines[s.row+1:])
	s.lines[s.row+1] = rest
	s.row++
	s.col = 0
}

func (s *Session) backspace() {
	if s.col > 0 {
		line := s.lines[s.row]
		s.lines[s.row] = append(line[:s.col-1], line[s.col:]...)
		s.col--
		return
	}
	if s.row > 0 {
		prev := s.lines[s.row-1]
		s.col = len(prev)
		s.lines[s.row-1] = append(prev, s.lines[s.row]...)
		s.lines = append(s.lines[:s.row], s.lines[s.row+1:]...)
		s.row--
	}
}

func (s *Session) deleteChar() {
	line := s.lines[s.row]
	switch {
	case s.col < len(line):
		s.lines[s.row] = append(line[:s.col], line[s.col+1:]...)
	case s.row < len(s.lines)-1:
		s.lines[s.row] = append(line, s.lines[s.row+1]...)
		s.lines = append(s.lines[:s.row+1], s.lines[s.row+2:]...)
	}
}

func (s *Session) ensureVisible() {
	h := s.pageRows()
	if s.row < s.top {
		s.top = s.row
	}
	if s.row >= s.top+h {
		s.top = s.row - h + 1
	}
	if s.top < 0 {
		s.top = 0
	}
}

var (
	sessionTitleStyle  = lipgloss.NewStyle().Bold(true)
	sessionFootStyle   = lipgloss.NewStyle().Faint(true)
	sessionCursorStyle = lipgloss.NewStyle().Reverse(true)
)

// View implements tea.Model.
func (s *Session) View() tea.View {
	title := s.Title
	if title == "" {
		title = "squix editor"
	}
	var b strings.Builder
	b.WriteString(sessionTitleStyle.Render("◆ " + title))
	b.WriteString("\n")
	h := s.pageRows()
	if s.height > 0 {
		h = min(h, s.height-2)
		if h < 1 {
			h = 1
		}
	}
	s.ensureVisible()
	for i := 0; i < h; i++ {
		idx := s.top + i
		if idx >= len(s.lines) {
			b.WriteString("\n")
			continue
		}
		b.WriteString(s.renderLine(idx))
		b.WriteString("\n")
	}
	foot := "ctrl+s: save   esc/ctrl+c: cancel   arrows/home/end: move   enter: newline"
	if s.ReadOnly {
		foot = "read-only   q/esc: close   ↑↓←→: scroll"
	}
	b.WriteString(sessionFootStyle.Render(foot))
	return tea.NewView(b.String())
}

func (s *Session) renderLine(idx int) string {
	plain := string(s.lines[idx])
	highlighted := parser.HighlightSQL(plain)
	if idx != s.row {
		return highlighted
	}
	return insertCursor(highlighted, s.col)
}

// insertCursor wraps the visible rune at col in reverse video inside an
// already-styled string, skipping ANSI escape sequences when counting.
func insertCursor(styled string, col int) string {
	var b strings.Builder
	visible := 0
	inserted := false
	for i := 0; i < len(styled); {
		if styled[i] == 0x1b && i+1 < len(styled) && styled[i+1] == '[' {
			j := i + 2
			for j < len(styled) && !(styled[j] >= 0x40 && styled[j] <= 0x7e) {
				j++
			}
			if j < len(styled) {
				j++
			}
			b.WriteString(styled[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(styled[i:])
		if visible == col {
			b.WriteString("\x1b[7m")
			b.WriteRune(r)
			b.WriteString("\x1b[27m")
			inserted = true
		} else {
			b.WriteRune(r)
		}
		visible++
		i += size
	}
	if !inserted {
		b.WriteString("\x1b[7m \x1b[27m")
	}
	return b.String()
}
