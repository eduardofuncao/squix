---
name: squix
description: Run SQL queries across databases (Postgres, MySQL, SQLite, etc.) via the squix CLI. Use for running named queries, exploring schema, or parameterized queries. Always use -f for non-interactive output.
---

# Squix Skill for AI Coding Agents

## What is Squix

Squix is a CLI tool for managing and executing SQL queries across multiple
databases: PostgreSQL, MySQL/MariaDB, SQLite, SQL Server, ClickHouse, Oracle,
Firebird, DuckDB and Snowflake. Driver availability depends on the build
variant (full, lite, minimal), so run `squix --drivers` to see what this
binary includes before assuming a type works.

It stores named queries as per-group `.sql` files in the `queries/` folder
under the config dir (on Linux, `~/.config/squix/queries/`).

**Shared query libraries:** Connections named `{service}:{env}` (e.g. `ecommerce:dev`, `ecommerce:prod`) share one query library keyed by service, a query added on one is visible on siblings. `conn_string` stays per-connection. See [docs/configuration.md](docs/configuration.md#shared-query-libraries).

Sample database: `squix example [path] [--force]` creates an office-themed
SQLite database (`./example.db` by default, refused overwrite without
`--force`) with employees, departments and timesheets tables. Prefer it for
testing over real databases.

This file ships in the repo root. Run `squix skill` in any project directory
to drop a copy there for your coding agent (refuses to overwrite without
`--force`).

## Critical Rules

1. **Always use `-f` with `squix run`**, including mutations. Without it, SELECT results open an interactive TUI; with it, SELECT output goes to stdout and non-SELECT confirmation goes to stderr only (without `-f`, success plus highlighted SQL pollutes stdout)
2. **No inline connection flag**, must `squix switch <name>` (alias `use`) before queries
3. **Check first**: `squix status` to verify reachability, `squix --drivers` if a database type errors as not included in this build
4. **Confirm before mutating** (INSERT, UPDATE, DELETE) and before `remove` commands. There is no dry run

## Non-Interactive Output

```bash
squix run <query> -f json        # JSON array of objects
squix run <query> -f csv         # CSV with header row
squix run <query> -f tsv         # Tab-separated values
squix run <query> -f markdown    # Markdown table
squix run <query> -f html        # HTML table
squix run <query> -f sql         # INSERT statements
squix run "SELECT 1" -f json     # Inline SQL works too
squix run --last -f csv          # Re-run last query
```

Output goes to stdout, errors to stderr. Exit code 1 on failure.
Pipe cleanly: `squix run list_users -f json > users.json`

Empty SELECT results: "No results found" on stderr, nothing on stdout, exit 0.

## Setup Workflow

```bash
squix example
squix init --name example --type sqlite --conn example.db
squix switch example
squix add list_users "SELECT * FROM users"                     # SQL must be inline
squix run list_users -f json                                   # always use -f
```

Init forms: positional `init <name> <conn>` (type inferred from the connection string, fails if unrecognized), legacy `init <name> <type> <conn> [schema]`, or flags `--name/-n`, `--type/-t`, `--conn/--conn-string/-c`, `--schema/-s`. Prefer explicit flags in scripts. Bare `squix init` opens an interactive UI, avoid it.

## Explore Schema

```bash
squix explore --oneline       # Non-interactive: artifact names, one per line
squix explore --oneline --tables --views
                              # Artifact flags combine: --tables, --views,
                              # --matviews, --sequences, --routines (default: all)
squix explain orders -d 2     # FK relationships as ASCII tree (--depth, -v/--verbose too)
```

Explorer TUI (avoid, see below) keys: `enter`=open, `c`=columns, `i`=indexes,
`d`=definition in $EDITOR, `r`=relationships, `Tab`=fold section,
`/`=search current section, `n`/`N`=next/previous match, `H`=help,
`q`=quit. Sections start folded (counts shown as `…` while loading) and load
fully on unfold. Defaults can be overridden with `explorer_*` entries under
`keybindings:` in config.yaml, see docs/keybindings.md.

## List Queries

```bash
squix list queries [search-term]     # Format: ◆ <id>/<name> (<table>), then formatted SQL
squix list queries --oneline         # Compact: <id> <name> <table>
squix list connections               # List all configured connections (alias: squix ls)
squix run <id>                       # Run by numeric ID too
```

## Parameterized Queries

Named params use `:name` syntax. Optional defaults with `:name|default`:

```bash
squix add user_by_id "SELECT * FROM users WHERE id = :user_id"
squix run user_by_id --user_id 42 -f csv    # named, any order
squix run user_by_id 42 -f csv              # positional, in SQL order
```

## Status & Cleanup

```bash
squix status                 # Two lines, e.g.:
                             # ● Using postgres/mydb (schema: public)
                             #   3 saved queries, reachable
squix remove <name-or-id>    # Delete query (no confirmation needed)
echo y | squix remove -c mydb  # Delete connection (asks confirmation; deletes its
                               # queries, and the shared group file if it was the last sibling)
squix disconnect             # Clears the current connection; switch/init needed after
```

`squix history` is a stub ("To be implemented"), do not rely on it.

## Commands to Avoid (Interactive)

- `squix run <query>` without `-f` on a SELECT, opens TUI (same for `--last` without `-f`)
- `squix run <query> --edit` / `-e`, opens `$EDITOR`
- `squix shell`, interactive REPL
- `squix edit`, opens `$EDITOR`
- `squix config`, opens the config file in `$EDITOR`
- `squix explore`, interactive schema explorer TUI (use `--oneline`)
- `squix explore <table>`, opens TUI
- `squix add <name>` without SQL, opens `$EDITOR`
- `squix run` with no args, opens `$EDITOR`
- bare `squix init`, opens an interactive UI
