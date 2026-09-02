//go:build js && wasm

package main

// Browser entry point: squix-wasm runs the real squix commands in a tab.
//
// The page owns the terminal emulator (xterm.js) and SQLite (see
// sqlite_js.go for the driver bridge); this file owns everything squix:
// a prompt loop over the tuiio input pipe, one App.Run per line with
// os.Args swapped (exactly like separate CLI invocations), BubbleTea
// programs wired to the page through internal/tuiio, and an event sink
// (command results + TUI keys) the learn page matches tutorial steps on.
//
// Native builds use main.go instead; both share all command handlers.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall/js"

	"github.com/eduardofuncao/squix/internal/config"
	"github.com/eduardofuncao/squix/internal/styles"
	"github.com/eduardofuncao/squix/internal/tuiio"
)

var inputPipe = tuiio.NewPipe()

// narrowClient is set by the host page when the terminal viewport is
// small or coarse-pointer (phones), where TUI navigation is fiddly.
var narrowClient bool

// jsWriter forwards BubbleTea output bytes to the page terminal.
type jsWriter struct{}

func (jsWriter) Write(p []byte) (int, error) {
	emitBytes("__squixOut", p)
	return len(p), nil
}

func emitBytes(global string, p []byte) {
	fn := js.Global().Get(global)
	if !fn.Truthy() {
		return
	}
	arr := js.Global().Get("Uint8Array").New(len(p))
	js.CopyBytesToJS(arr, p)
	fn.Invoke(arr)
}

func emitEvent(ev map[string]any) {
	fn := js.Global().Get("__squixEvent")
	if !fn.Truthy() {
		return
	}
	// js.ValueOf cannot carry []string nested in a map; sanitize first.
	// Any failure here must never sink a command.
	defer func() { _ = recover() }()
	fn.Invoke(js.ValueOf(sanitizeEvent(ev)))
}

func sanitizeEvent(ev map[string]any) map[string]any {
	out := make(map[string]any, len(ev))
	for k, v := range ev {
		out[k] = sanitizeValue(v)
	}
	return out
}

func sanitizeValue(v any) any {
	switch v := v.(type) {
	case []string:
		out := make([]any, len(v))
		for i, s := range v {
			out[i] = s
		}
		return out
	case []any:
		for i := range v {
			v[i] = sanitizeValue(v[i])
		}
		return v
	case map[string]any:
		return sanitizeEvent(v)
	default:
		return v
	}
}

func main() {
	// Respect a HOME the host (page shim or Node harness) set before Go
	// started; default to the in-memory guest home otherwise.
	if os.Getenv("HOME") == "" {
		_ = os.Setenv("HOME", "/home/guest")
	}
	_ = os.Setenv("USER", "guest")
	_ = os.Setenv("TERM", "xterm-256color")
	_ = os.Setenv("COLORTERM", "truecolor")
	_ = os.Setenv("CLICOLOR_FORCE", "1")

	config.CfgPath = filepath.Join(os.Getenv("HOME"), ".config", "squix")
	config.CfgFile = config.CfgPath + "/config.yaml"

	cols, rows := 100, 30
	if v := js.Global().Get("__squixInitialSize"); v.Truthy() && v.Length() == 2 {
		cols, rows = v.Index(0).Int(), v.Index(1).Int()
	}

	if v := js.Global().Get("__squixNarrow"); v.Truthy() {
		narrowClient = v.Bool()
	}

	tuiio.Input = inputPipe
	tuiio.Output = jsWriter{}
	tuiio.SetSize(cols, rows)
	tuiio.StartDispatcher()
	tuiio.EventSink = emitEvent
	tuiio.ClipboardWrite = func(text string) error {
		fn := js.Global().Get("__squixClipboard")
		if !fn.Truthy() {
			return fmt.Errorf("clipboard unavailable")
		}
		_, err := callJS(js.Global(), fn, js.ValueOf(text))
		return err
	}

	exposeAPI()

	if fn := js.Global().Get("onSquixReady"); fn.Truthy() {
		fn.Invoke()
	}

	promptLoop()
}

// exposeAPI installs window.__squixApi = {input, resize} for the page.
func exposeAPI() {
	api := js.Global().Get("Object").New()
	api.Set("input", js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) == 0 {
			return nil
		}
		var buf []byte
		switch a := args[0]; a.Type() {
		case js.TypeString:
			buf = []byte(a.String())
		case js.TypeObject:
			buf = make([]byte, a.Length())
			js.CopyBytesToGo(buf, a)
		}
		if len(buf) > 0 {
			_, _ = inputPipe.Write(buf)
		}
		return nil
	}))
	api.Set("resize", js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) == 2 {
			tuiio.SetSize(args[0].Int(), args[1].Int())
		}
		return nil
	}))
	js.Global().Set("__squixApi", api)
}

func promptLoop() {
	cfg, err := config.LoadConfig(config.CfgFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "squix: could not load config: %v\r\n", err)
		cfg = &config.Config{}
	}
	styles.InitScheme(cfg.ColorScheme, cfg.CustomColorScheme)

	// Blank terminal on open: auto-run the example `squix init` so visitors
	// immediately see a connection being made. Guidance lives in the page
	// sidebar, not a banner.
	initArgs := []string{"init", "example", "sqlite", "example.db"}
	code := runCommand(initArgs)
	fmt.Fprint(os.Stdout, "\r\n")
	emitEvent(map[string]any{"type": "command", "args": initArgs, "code": code})

	// Narrow terminal (phones): keyboard-driven TUIs are fiddly there.
	// Point at the Show me button and a real keyboard, right in the terminal.
	if cols, _ := tuiio.Size(); narrowClient || (cols > 0 && cols < 70) {
		fmt.Fprintln(os.Stdout, styles.Faint.Render("tip: navigating TUIs (hjkl, q, /) is much easier"))
		fmt.Fprintln(os.Stdout, styles.Faint.Render("with a physical keyboard. In guided tracks, use"))
		fmt.Fprintln(os.Stdout, styles.Faint.Render("the Show me button and squix will type for you."))
		fmt.Fprintln(os.Stdout, styles.Faint.Render("Try this page on a computer for the full experience."))
		fmt.Fprintln(os.Stdout)
	}

	reader := &pipeLineReader{src: tuiio.PromptPipe(), browse: -1}
	for {
		reader.SetPrompt(styles.Title.Render("❯ "))
		line, err := reader.Readline()
		if err != nil {
			// ctrl+c / EOF on an empty prompt: just re-prompt.
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		reader.SaveHistory(line)

		args, isSquix := tokenize(line)
		if isSquix {
			code := runCommand(args)
			// Jump one line after every command: blank line before the next prompt.
			fmt.Fprint(os.Stdout, "\r\n")
			emitEvent(map[string]any{"type": "command", "args": args, "code": code})
			continue
		}
		if code, ok := runBuiltin(args, reader); ok {
			fmt.Fprint(os.Stdout, "\r\n")
			emitEvent(map[string]any{"type": "command", "args": args, "code": code})
			continue
		}
		word := args[0]
		fmt.Fprintf(os.Stdout, "%s: %s\r\n", styles.Error.Render("command not found"), styles.Faint.Render(word+", try `squix help`"))
		fmt.Fprint(os.Stdout, "\r\n")
		emitEvent(map[string]any{"type": "command", "args": args, "code": 127})
	}
}

// tokenize splits a prompt line shell-style (single/double quotes,
// backslash escapes). Only lines starting with "squix" run; the second
// return value is false for bare command words (reported not found).
func tokenize(line string) ([]string, bool) {
	var args []string
	var cur strings.Builder
	inS, inD := false, false
	escaped := false
	has := false
	flush := func() {
		if has {
			args = append(args, cur.String())
			cur.Reset()
			has = false
		}
	}
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			has = true
			escaped = false
		case r == '\\' && !inS:
			escaped = true
			has = true
		case r == '\'' && !inD:
			inS = !inS
			has = true
		case r == '"' && !inS:
			inD = !inD
			has = true
		case (r == ' ' || r == '\t') && !inS && !inD:
			flush()
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	flush()
	if escaped {
		cur.WriteRune('\\')
	}
	if len(args) == 0 {
		return args, true
	}
	if args[0] != "squix" {
		return args, false
	}
	return args[1:], true
}

// runBuiltin executes bare shell builtins at the prompt. Only `clear`
// is kept: ls/cd/etc. are intentionally not emulated (bare `ls` should
// be rejected like any other non-squix word, use `squix ls`).
func runBuiltin(args []string, reader *pipeLineReader) (int, bool) {
	if args[0] == "clear" {
		fmt.Fprint(os.Stdout, "\x1b[H\x1b[2J\x1b[3J")
		return 0, true
	}
	return 0, false
}

// runCommand executes one squix invocation exactly like a fresh CLI
// process: reload config from disk, swap os.Args, run. exitPanic (the
// printError/os.Exit path) and any other panic are recovered so the
// prompt survives.
func runCommand(args []string) (code int) {
	defer func() {
		if r := recover(); r != nil {
			switch e := r.(type) {
			case exitPanic:
				code = e.Code
			default:
				fmt.Fprintf(os.Stderr, "%s %v\r\n", styles.Error.Render("✗ Error:"), e)
				code = 1
			}
		}
	}()

	os.Args = append([]string{"squix"}, args...)

	cfg, err := config.LoadConfig(config.CfgFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s Could not load config file %v\r\n", styles.Error.Render("✗ Error:"), err)
		return 1
	}
	styles.InitScheme(cfg.ColorScheme, cfg.CustomColorScheme)

	NewApp(cfg).Run()
	return 0
}
