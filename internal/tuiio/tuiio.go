// Package tuiio holds the process-wide terminal input/output used by
// BubbleTea programs in squix. Native builds leave both nil and BubbleTea
// falls back to os.Stdin/os.Stdout exactly as before. The browser (js/wasm)
// build installs a byte pipe fed by the page and a writer that forwards
// rendered frames to the page's terminal emulator, so the same TUI models
// run unchanged in a browser tab.
package tuiio

import (
	"io"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// Input is the master feed of terminal bytes from the page (js/wasm
// build). A single dispatcher goroutine (StartDispatcher) is the only
// reader of Input; it routes bytes one at a time to the currently
// registered sink Pipe (the prompt, a BubbleTea program, or the REPL
// line reader). This matters because BubbleTea's input goroutine can
// outlive its program: with two readers on one pipe, a dead program's
// goroutine would steal bytes meant for the next prompt. Nil on native
// builds, where BubbleTea uses os.Stdin directly.
var Input io.Reader

// Output is where BubbleTea programs render. Nil means "use os.Stdout".
var Output io.Writer

// ExitPanic unwinds a command that wants to terminate the process.
// Native main recovers it and calls os.Exit(code). The browser (js/wasm)
// entry point recovers it per command and returns to its prompt, so one
// squix invocation (or one failed update inside the table TUI) can never
// kill the page session. printError helpers panic with it instead of
// calling os.Exit directly.
type ExitPanic struct{ Code int }

// ExitNow terminates the current command with the given exit code.
func ExitNow(code int) {
	panic(ExitPanic{Code: code})
}

// ClipboardWrite, when set, receives text the user copies (yank/export in
// the table view). Used by the browser build to reach navigator.clipboard.
var ClipboardWrite func(text string) error

// EventSink, when set, receives machine-readable events from running
// programs: {"key", kind, key} for every key press inside a TUI program.
// The browser learn page uses it to recognise tutorial steps.
var EventSink func(ev map[string]any)

var (
	mu      sync.Mutex
	width   int
	height  int
	current *tea.Program

	promptPipe = NewPipe()
	sinkMu     sync.Mutex
	sink       = promptPipe
	sinkStack  []func()
	dispatch1  sync.Once
)

// PromptPipe returns the pipe the prompt loop reads from; it is the
// default sink whenever no program/REPL has registered its own.
func PromptPipe() *Pipe { return promptPipe }

// RegisterSink makes p the byte sink the dispatcher routes Input to and
// returns the previous sink.
func RegisterSink(p *Pipe) *Pipe {
	sinkMu.Lock()
	prev := sink
	sink = p
	sinkMu.Unlock()
	return prev
}

// PushSink registers p as the active sink and returns a function that
// restores the previous sink. Used by the REPL line reader and by
// RunProgram (whose program runs nested inside the REPL).
func PushSink(p *Pipe) func() {
	prev := RegisterSink(p)
	var once sync.Once
	return func() {
		once.Do(func() { RegisterSink(prev) })
	}
}

// SinkPipe makes a fresh pipe and registers it as the active sink.
// The caller restores the previous sink via PushSink-style pairing;
// see PushSink for the combined helper.
func SinkPipe() *Pipe {
	p := NewPipe()
	RegisterSink(p)
	return p
}

// StartDispatcher starts the single goroutine forwarding Input bytes to
// the active sink. Idempotent; no-op when Input is nil (native).
func StartDispatcher() {
	if Input == nil {
		return
	}
	dispatch1.Do(func() { go dispatchLoop() })
}

func dispatchLoop() {
	one := make([]byte, 1)
	for {
		n, err := Input.Read(one)
		if n > 0 {
			sinkMu.Lock()
			s := sink
			sinkMu.Unlock()
			_, _ = s.Write(one)
		}
		if err != nil {
			return
		}
	}
}

// SetSize records the terminal size in cells and notifies the running
// program, if any.
func SetSize(w, h int) {
	mu.Lock()
	width, height = w, h
	p := current
	mu.Unlock()
	if p != nil {
		p.Send(tea.WindowSizeMsg{Width: w, Height: h})
	}
}

// Size returns the last known terminal size.
func Size() (int, int) {
	mu.Lock()
	defer mu.Unlock()
	return width, height
}

// optionsFor returns BubbleTea options wiring the installed output and
// the given per-program input pipe. Returns nil on native builds where
// nothing was installed, preserving default behaviour byte-for-byte.
func optionsFor(input io.Reader) []tea.ProgramOption {
	if Input == nil && Output == nil {
		return nil
	}
	opts := []tea.ProgramOption{
		tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithoutSignals(),
		tea.WithInput(input),
	}
	if Output != nil {
		opts = append(opts, tea.WithOutput(Output))
	}
	if w, h := Size(); w > 0 && h > 0 {
		opts = append(opts, tea.WithWindowSize(w, h))
	}
	return opts
}

// NewProgram builds a BubbleTea program for model and registers itself as
// the current program so resizes can reach it. kind names the program
// ("table", "explore", …) for EventSink key events. In the browser build
// the program gets its own input pipe, registered as the active sink;
// RunProgram restores the prompt pipe when the program exits.
func NewProgram(kind string, model tea.Model) *tea.Program {
	StartDispatcher()
	progPipe := NewPipe()
	restore := PushSink(progPipe)
	sinkStack = append(sinkStack, restore)
	p := tea.NewProgram(wrapModel{Model: model, kind: kind}, optionsFor(progPipe)...)
	mu.Lock()
	current = p
	mu.Unlock()
	return p
}

// ClearCurrent unregisters the current program (call after Run returns).
func ClearCurrent(p *tea.Program) {
	mu.Lock()
	defer mu.Unlock()
	if current == p {
		current = nil
	}
}

// RunProgram is NewProgram + Run + unregister, returning the final model
// unwrapped to the caller's own model type.
func RunProgram(kind string, model tea.Model) (tea.Model, error) {
	p := NewProgram(kind, model)
	defer func() {
		ClearCurrent(p)
		sinkMu.Lock()
		if n := len(sinkStack); n > 0 {
			restore := sinkStack[n-1]
			sinkStack = sinkStack[:n-1]
			sinkMu.Unlock()
			restore()
		} else {
			sinkMu.Unlock()
		}
	}()
	final, err := p.Run()
	if wm, ok := final.(wrapModel); ok {
		return wm.Model, err
	}
	return final, err
}

type wrapModel struct {
	tea.Model
	kind string
}

func (w wrapModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if km, ok := msg.(tea.KeyPressMsg); ok && EventSink != nil {
		EventSink(map[string]any{
			"type": "key",
			"kind": w.kind,
			"key":  km.String(),
		})
	}
	m, cmd := w.Model.Update(msg)
	return wrapModel{Model: m, kind: w.kind}, cmd
}

// Pipe is a single-producer io.Reader fed by Write. Reads block until at
// least one byte is available and preserve exact byte order. Used as
// BubbleTea input (and prompt-line input) in the browser build: the page
// writes key/mouse bytes here.
type Pipe struct {
	mu   sync.Mutex
	cond *sync.Cond
	buf  []byte
}

// NewPipe makes an empty Pipe.
func NewPipe() *Pipe {
	p := &Pipe{}
	p.cond = sync.NewCond(&p.mu)
	return p
}

// Write appends a copy of b to the pipe.
func (p *Pipe) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	p.mu.Lock()
	p.buf = append(p.buf, b...)
	p.mu.Unlock()
	p.cond.Broadcast()
	return len(b), nil
}

// Read implements io.Reader.
func (p *Pipe) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.buf) == 0 {
		p.cond.Wait()
	}
	n := copy(b, p.buf)
	p.buf = append([]byte(nil), p.buf[n:]...)
	return n, nil
}
