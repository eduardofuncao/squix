package params

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/eduardofuncao/squix/internal/parser"
	"github.com/eduardofuncao/squix/internal/styles"
	"github.com/eduardofuncao/squix/internal/tuiio"
)

type InputModel struct {
	sql           string
	missingParams []string
	defaults      map[string]string
	currentValues map[string]string
	cursorIndex   int
	cursorPos     int
	aborted       bool
}

func NewInputModel(sql string, missingParams []string, defaults map[string]string) InputModel {
	currentValues := make(map[string]string)
	for _, param := range missingParams {
		if def, ok := defaults[param]; ok {
			currentValues[param] = def
		} else {
			currentValues[param] = ""
		}
	}

	cursorPos := 0
	if len(missingParams) > 0 {
		cursorPos = len(currentValues[missingParams[0]])
	}

	return InputModel{
		sql:           sql,
		missingParams: missingParams,
		defaults:      defaults,
		currentValues: currentValues,
		cursorIndex:   0,
		cursorPos:     cursorPos,
		aborted:       false,
	}
}

func (m InputModel) Init() tea.Cmd {
	return nil
}

func (m InputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.aborted = true
			return m, tea.Quit

		case "enter":
			// Submit and quit
			return m, tea.Quit

		case "down":
			if m.cursorIndex < len(m.missingParams)-1 {
				m.cursorIndex++
				m.cursorPos = len(m.currentValues[m.missingParams[m.cursorIndex]])
			}

		case "up":
			if m.cursorIndex > 0 {
				m.cursorIndex--
				m.cursorPos = len(m.currentValues[m.missingParams[m.cursorIndex]])
			}

		case "left":
			if m.cursorPos > 0 {
				m.cursorPos--
			}

		case "right":
			if m.cursorPos < len(m.currentValues[m.missingParams[m.cursorIndex]]) {
				m.cursorPos++
			}

		case "backspace":
			currentParam := m.missingParams[m.cursorIndex]
			currentVal := m.currentValues[currentParam]
			if m.cursorPos > 0 && len(currentVal) > 0 {
				m.currentValues[currentParam] = currentVal[:m.cursorPos-1] + currentVal[m.cursorPos:]
				m.cursorPos--
			}

		default:
			// Handle regular character input
			if t := msg.Key().Text; t != "" {
				currentParam := m.missingParams[m.cursorIndex]
				currentVal := m.currentValues[currentParam]
				m.currentValues[currentParam] = currentVal[:m.cursorPos] + t + currentVal[m.cursorPos:]
				m.cursorPos += len(t)
			}
		}
	case tea.PasteMsg:
		currentParam := m.missingParams[m.cursorIndex]
		currentVal := m.currentValues[currentParam]
		m.currentValues[currentParam] = currentVal[:m.cursorPos] + msg.Content + currentVal[m.cursorPos:]
		m.cursorPos += len(msg.Content)
	}

	return m, nil
}

func (m InputModel) View() tea.View {
	var b strings.Builder

	// Title
	b.WriteString(styles.Title.Render("Enter runtime params"))
	b.WriteString("\n")

	// SQL display (formatted with line breaks and syntax highlighting)
	formattedSQL := parser.FormatSQLWithLineBreaks(m.sql)
	highlightedSQL := parser.HighlightSQL(formattedSQL)
	b.WriteString(highlightedSQL)
	b.WriteString("\n\n")

	// Parameter input fields
	for i, param := range m.missingParams {
		currentValue := m.currentValues[param]

		// Style differently for focused vs unfocused
		if i == m.cursorIndex {
			// Focused field
			prompt := lipgloss.NewStyle().
				Foreground(lipgloss.Color(styles.ActiveScheme.Primary)).
				Bold(true).
				Render(param + " > ")

			pos := m.cursorPos
			if pos < 0 {
				pos = 0
			}
			if pos > len(currentValue) {
				pos = len(currentValue)
			}

			inputBox := lipgloss.NewStyle().
				Foreground(lipgloss.Color(styles.ActiveScheme.Muted)).
				Render(currentValue[:pos] + "▏" + currentValue[pos:])

			b.WriteString(prompt + inputBox + "\n")
		} else {
			// Unfocused field
			prompt := lipgloss.NewStyle().
				Foreground(lipgloss.Color(styles.ActiveScheme.Muted)).
				Render(param + "   ")

			inputBox := lipgloss.NewStyle().
				Foreground(lipgloss.Color(styles.ActiveScheme.Muted)).
				Render(currentValue)

			b.WriteString(prompt + inputBox + "\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(styles.Faint.Render("↑/↓: field  ←/→: move cursor  Enter: submit  Esc: cancel"))

	return tea.NewView(b.String())
}

func (m InputModel) GetValues() map[string]string {
	return m.currentValues
}

func (m InputModel) WasAborted() bool {
	return m.aborted
}

func CollectParameters(sql string, missingParams []string, defaults map[string]string) (map[string]string, error) {
	model := NewInputModel(sql, missingParams, defaults)
	finalModel, err := tuiio.RunProgram("params", model)
	if err != nil {
		return nil, err
	}

	inputModel := finalModel.(InputModel)
	if inputModel.WasAborted() {
		return nil, ErrAborted
	}

	return inputModel.GetValues(), nil
}

var ErrAborted = fmt.Errorf("parameter input aborted")
