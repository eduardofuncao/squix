---
title: All Commands
description: Full command reference for the Squix CLI.
order: 2
---

# All Commands

## Connection Management

| Command | Description | Example |
|---------|-------------|---------|
| `init --name <n> --type <t> --conn <cs> [--schema <s>]` | Create new database connection (flag mode) | `squix init --name mydb --conn "postgres://..."` |
| `init <name> <conn-string>` | Create connection, type auto-inferred | `squix init mydb "postgres://..."` |
| `init <name> <type> <conn-string> [schema]` | Create connection (legacy positional) | `squix init mydb postgres "postgresql://..."` |
| `init` | Interactive connection setup | `squix init` |
| `use/switch <name>` | Switch to a different connection | `squix use production` |
| `disconnect` | Clear the current active connection | `squix disconnect` |
| `status` | Show current active connection | `squix status` |
| `list connections` | List all configured connections | `squix list connections` |
| `ls` | Alias for `list connections` | `squix ls` |
| `--drivers` | Show drivers included in this build | `squix --drivers` |

## Query Operations

| Command | Description | Example |
|---------|-------------|---------|
| `add <name> [sql]` | Save a new named query (alias: `save`); opens `$EDITOR` if SQL omitted | `squix add users "SELECT * FROM users"` |
| `remove <name\|id>` | Remove a saved query (aliases: `rm`, `delete`) | `squix remove users` or `squix remove 3` |
| `list queries` | List all saved queries | `squix list queries` |
| `list queries --oneline` | Lists each query in one line | `squix list -o` |
| `list queries <searchterm>` | Lists queries containing search term | `squix list employees` |
| `run <name\|id\|sql>` | Execute a query (alias: `query`) | `squix run users` or `squix run 2` |
| `run` | Create and run a new query in the editor | `squix run` |
| `run --edit`, `-e` | Edit query before running | `squix run users --edit` |
| `run --last`, `-l` | Re-run last executed query | `squix run --last` |
| `run <query> --<param> <value>` | Pass named parameters (or positional args in SQL order) | `squix run emp_by_salary --min_sal 50000` |
| `run -f/--format <fmt>` | Print results instead of opening the table UI (csv, json, tsv, html, sql, markdown) | `squix run users -f json` |
| `run --hide-query-name/--hide-query-sql` | Hide the query name/SQL header in the table view | `squix run users --hide-query-sql` |
| `history` | Show query execution history (placeholder, not implemented yet) | `squix history` |
| `shell` | Interactive query REPL (alias: `repl`) | `squix shell` |


## Database Exploration

| Command | Description | Example |
|---------|-------------|---------|
| `explore` | Open interactive schema explorer (lazy sections, all artifact kinds) | `squix explore` |
| `explore --oneline/-o [--tables] [--views] [--matviews] [--sequences] [--routines]` | Print artifact names one per line | `squix explore --oneline` |
| `explore <table> [-l N]` | Query a table with optional row limit | `squix explore employees --limit 100` |
| `explore <file.csv>` | View a local CSV file in the results view (read-only) | `squix explore sales.csv` |
| `explain <table> [-d N] [-v]` | Visualize foreign key relationships | `squix explain employees --depth 2` |
| `example [path] [--force]` | Create a sample office-themed SQLite database to try squix | `squix example` |

## Configuration

| Command | Description | Example |
|---------|-------------|---------|
| `config` | Edit main configuration file | `squix config` |
| `edit` | Edit all queries for current connection's library (shared across `{service}:{env}` siblings) | `squix edit` |
| `edit <name\|id>` | Edit a single named query | `squix edit 3` |
| `remove --connection <name>` | Remove a db connection (short: `-c`) | `squix remove --connection dev4` |
| `completion <bash\|zsh\|fish>` | Print shell completion script to stdout | `squix completion bash` |
| `skill [path] [--force]` | Write SKILL.md for AI coding agents into the current directory | `squix skill` |
| `help [command]` | Show help information | `squix help run` |

