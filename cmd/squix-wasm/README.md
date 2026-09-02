# squix in the browser

This is the build behind the live terminal at squix.eduardofuncao.com:
the real squix CLI compiled to WebAssembly (`GOOS=js GOARCH=wasm`),
running in a browser tab with no server. Every command runs the same
handlers as the native binary (`cmd/squix`), one invocation per prompt
line. Past that:

- **Terminal**, the page owns an xterm.js terminal. BubbleTea programs
  (table view, explorer, prompts) are wired to it through
  `internal/tuiio`; plain command output rides the Go stdio → memfs
  bridge in `website/src/learn/memfs.ts`.
- **SQLite**, `modernc.org/sqlite` has no js/wasm target, so the
  `sqlite` database/sql driver is a bridge (`cmd/squix/sqlite_js.go`)
  forwarding statements synchronously to a real SQLite engine in the
  page (sql.js, `website/src/learn/db.ts`). One in-page database per
  connection-string path; the demo seeds the `example` connection.
- **Editor**, no `$EDITOR` to exec in a browser. The js build uses an
  in-terminal editor session (`internal/editor/session.go`): ctrl+s
  saves, esc cancels, ctrl+u clears the line. The table view embeds it
  via `launchEditor` (native builds keep the temp-file + `$EDITOR`
  flow in `editor.OpenExternal`).
- **Shell REPL**, `squix shell` reads lines from the tuiio input pipe
  (`cmd/squix/shell_js.go`) instead of chzyer/readline.
- **Exits**, command handlers used to call `os.Exit`; they now panic
  with `tuiio.ExitPanic`, recovered by native `main` (→ `os.Exit`) or
  per-command by the wasm prompt loop.

## Build it

```sh
cmd/squix-wasm/build.sh             # writes website/public/learn/
node cmd/squix-wasm/smoke.mjs       # headless Node check (engine only)
node cmd/squix-wasm/browser-smoke.mjs /tmp/shot.png   # needs `npm run preview` in website/
```

`build.sh` writes `squix.wasm.gz`, `wasm_exec.js`, `example.sql` and an
`engine.json` manifest into the output dir. `prepare.sh` builds a
patched-dependency modfile (`.wasm-build/go.wasm.mod`), bubbletea gets
a `tty_js.go` stub and xo/terminfo drops `os/user`, without touching
the real `go.mod`. The Docker image build runs the same script in a Go
stage.

Only `cmd/squix/*_js.go`, this directory, and the `!js` build-tagged
splits are browser-specific. Everything else is the squix every other
build runs.
