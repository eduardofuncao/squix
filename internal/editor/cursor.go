package editor

import (
	"regexp"
	"strings"
)

// CursorHint selects where an editor session places its cursor on open.
type CursorHint int

const (
	CursorAtTop         CursorHint = iota // Top of file (line 1, col 1)
	CursorAtUpdateValue                   // Inside the value in UPDATE SET col = 'value'
	CursorAtWhereClause                   // Inside the value in WHERE col = 'value'
	CursorAtEndOfFile                     // At the end of the file
)

// findCursorPosition returns the 1-based line and byte column a text
// editor should place its cursor at for the given hint.
func findCursorPosition(content string, hint CursorHint) (line int, col int) {
	lines := strings.Split(content, "\n")

	switch hint {
	case CursorAtTop:
		return 1, 1
	case CursorAtUpdateValue:
		// Look for:  SET column = 'value'
		re := regexp.MustCompile(`SET\s+\w+\s*=\s*'`)
		for i, lineText := range lines {
			match := re.FindStringIndex(lineText)
			if match != nil {
				return i + 1, match[1] + 1
			}
		}
		return 3, 1

	case CursorAtWhereClause:
		// Look for: WHERE column = 'value' and position inside the quotes
		re := regexp.MustCompile(`WHERE\s+\w+\s*=\s*'`)
		for i, lineText := range lines {
			match := re.FindStringIndex(lineText)
			if match != nil {
				return i + 1, match[1] + 1
			}
		}
		// Fallback: position after WHERE
		for i, lineText := range lines {
			if strings.Contains(strings.ToUpper(lineText), "WHERE") {
				idx := strings.Index(strings.ToUpper(lineText), "WHERE")
				if idx != -1 {
					return i + 1, idx + 7
				}
			}
		}
		return len(lines), 1

	case CursorAtEndOfFile:
		for i := len(lines) - 1; i >= 0; i-- {
			if strings.TrimSpace(lines[i]) != "" {
				return i + 1, len(lines[i]) + 1
			}
		}
		return len(lines), 1

	default:
		return 1, 1
	}
}
