//go:build js && wasm

package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/tuiio"
)

// pipeLineReader is the js/wasm lineReader: it reads bytes one at a time
// from its own sink pipe (registered with tuiio's dispatcher, so bytes
// are never stolen by a BubbleTea program's input goroutine) and echoes
// them to stdout itself. No buffering: bytes typed ahead for a TUI
// launched from the REPL stay in the pipe for that program. Supports
// enter, backspace, ctrl+c/ctrl+d, and up/down history recall.
type pipeLineReader struct {
	src     *tuiio.Pipe
	restore func()
	prompt  string
	history []string
	browse  int // -1 = current unsaved line
	saved   string
}

func newLineReader(prompt string) (lineReader, error) {
	p := tuiio.NewPipe()
	return &pipeLineReader{src: p, restore: tuiio.PushSink(p), prompt: prompt, browse: -1}, nil
}

func (r *pipeLineReader) SetPrompt(prompt string) { r.prompt = prompt }

func (r *pipeLineReader) SaveHistory(line string) {
	r.history = append(r.history, line)
	r.browse = -1
}

func (r *pipeLineReader) Close() error {
	if r.restore != nil {
		r.restore()
	}
	return nil
}

func (r *pipeLineReader) Readline() (string, error) {
	fmt.Fprint(os.Stdout, r.prompt)
	var line []rune
	r.browse = -1
	r.saved = ""
	for {
		b, err := r.readByte()
		if err != nil {
			return string(line), err
		}
		switch b {
		case '\r', '\n':
			fmt.Fprint(os.Stdout, "\r\n")
			return string(line), nil
		case 0x03: // ctrl+c
			fmt.Fprint(os.Stdout, "^C\r\n")
			return "", errInterrupt
		case 0x04: // ctrl+d
			if len(line) == 0 {
				return "", io.EOF
			}
		case 0x7f, 0x08: // backspace
			if len(line) > 0 {
				line = line[:len(line)-1]
				fmt.Fprint(os.Stdout, "\b \b")
			}
		case '\t':
			line = r.complete(line)
		case 0x1b:
			if repl, ok := r.handleEscape(line); ok {
				line = repl
			}
		default:
			if b < 0x20 {
				continue
			}
			// Reassemble one UTF-8 rune (b is the first byte).
			buf := []byte{b}
			for !utf8.FullRune(buf) {
				nb, err := r.readByte()
				if err != nil {
					return string(line), err
				}
				buf = append(buf, nb)
			}
			rn, _ := utf8.DecodeRune(buf)
			line = append(line, rn)
			fmt.Fprint(os.Stdout, string(rn))
		}
	}
}

// complete handles Tab at the prompt: completes the current word from
// commands, saved queries, connections, or flags (same sources as
// `squix completion`), listing candidates when the prefix is ambiguous.
func (r *pipeLineReader) complete(line []rune) []rune {
	text := string(line)
	if !strings.ContainsAny(text, " \t") {
		if strings.HasPrefix("squix", text) {
			suffix := "squix"[len(text):]
			fmt.Fprint(os.Stdout, suffix)
			return append(line, []rune(suffix)...)
		}
		return line
	}

	args, isSquix := tokenize(text)
	if !isSquix {
		return line
	}
	trailing := strings.HasSuffix(text, " ") || strings.HasSuffix(text, "\t")
	current := ""
	words := args
	if !trailing && len(words) > 0 {
		current = words[len(words)-1]
		words = words[:len(words)-1]
	}

	cfg, err := config.LoadConfig(config.CfgFile)
	if err != nil {
		return line
	}

	var candidates []string
	switch {
	case len(words) == 0:
		candidates = getSubcommands()
	case words[0] == "run" || words[0] == "query":
		if len(words) >= 2 && (words[len(words)-1] == "--format" || words[len(words)-1] == "-f") {
			candidates = []string{"csv", "json", "tsv", "html", "sql", "markdown"}
		} else {
			candidates = append(getCurrentConnectionQueries(cfg), "--format", "-f")
		}
	case words[0] == "switch" || words[0] == "use":
		candidates = getAllConnections(cfg)
	case words[0] == "list" || words[0] == "ls":
		if len(words) == 1 {
			candidates = append([]string{"queries", "connections"}, getCurrentConnectionQueries(cfg)...)
		} else if words[1] == "queries" {
			candidates = getCurrentConnectionQueries(cfg)
		}
	case words[0] == "explore":
		candidates = []string{"--oneline", "-o", "--tables", "--views", "--matviews", "--sequences", "--routines", "--limit", "-l"}
	case words[0] == "edit" || words[0] == "remove" || words[0] == "rm" || words[0] == "delete":
		candidates = getCurrentConnectionQueries(cfg)
	}

	var matches []string
	for _, c := range candidates {
		if strings.HasPrefix(c, current) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return line
	}

	insert := matches[0]
	for _, m := range matches[1:] {
		for len(insert) > 0 && !strings.HasPrefix(m, insert) {
			insert = insert[:len(insert)-1]
		}
	}
	if len(insert) <= len(current) {
		if len(matches) > 1 {
			fmt.Fprintf(os.Stdout, "\r\n%s\r\n%s%s", strings.Join(matches, "  "), r.prompt, string(line))
		}
		return line
	}

	for range []rune(current) {
		fmt.Fprint(os.Stdout, "\b \b")
	}
	fmt.Fprint(os.Stdout, insert)
	line = append(line[:len(line)-len([]rune(current))], []rune(insert)...)
	return line
}

func (r *pipeLineReader) readByte() (byte, error) {
	var one [1]byte
	for {
		n, err := r.src.Read(one[:])
		if err != nil {
			return 0, err
		}
		if n == 1 {
			return one[0], nil
		}
	}
}

// handleEscape consumes a CSI sequence after ESC and applies history
// navigation for up/down. Returns the (possibly replaced) line.
func (r *pipeLineReader) handleEscape(line []rune) ([]rune, bool) {
	// Only CSI: ESC [ ... final
	b, err := r.readByte()
	if err != nil || b != '[' {
		return line, false
	}
	for {
		c, err := r.readByte()
		if err != nil {
			return line, false
		}
		if c >= 0x40 && c <= 0x7e {
			switch c {
			case 'A':
				return r.historyUp(line), true
			case 'B':
				return r.historyDown(line), true
			}
			return line, true
		}
	}
}

func (r *pipeLineReader) historyUp(line []rune) []rune {
	if len(r.history) == 0 {
		return line
	}
	if r.browse == -1 {
		r.saved = string(line)
		r.browse = len(r.history) - 1
	} else if r.browse > 0 {
		r.browse--
	}
	return r.replaceLine(line, r.history[r.browse])
}

func (r *pipeLineReader) historyDown(line []rune) []rune {
	if r.browse == -1 {
		return line
	}
	if r.browse < len(r.history)-1 {
		r.browse++
		return r.replaceLine(line, r.history[r.browse])
	}
	r.browse = -1
	return r.replaceLine(line, r.saved)
}

func (r *pipeLineReader) replaceLine(old []rune, newText string) []rune {
	for range old {
		fmt.Fprint(os.Stdout, "\b \b")
	}
	fmt.Fprint(os.Stdout, newText)
	return []rune(newText)
}
