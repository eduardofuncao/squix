<picture>
  <source media="(max-width: 768px)" srcset="https://github.com/user-attachments/assets/7d3ba51b-7d74-4482-a006-6beaeb782f9f">
  <img width="1344" height="auto" alt="squix-hero" src="https://github.com/user-attachments/assets/ac7a5d49-ec57-4b13-aaf7-b9b283a55673">
</picture>

<div align="center">

> Try out the [live demo](https://squix.eduardofuncao.com/#demo) straight from the website, where you can go through [short guided lessons](https://squix.eduardofuncao.com/#learn)

---

[![MIT License](https://img.shields.io/badge/license-MIT-white.svg)](LICENSE)
![go badge](https://img.shields.io/badge/g=Go-1.25+-00ADD8?%20logo=go&logoColor=white&label=go)
[![Matrix](https://img.shields.io/matrix/squix:matrix.org?server_fqdn=matrix.org&label=chat&color=green)](https://matrix.to/#/#squix-sql:matrix.org)
[![Sponsor](https://img.shields.io/badge/sponsor-%E2%9D%A4-pink.svg)](https://github.com/sponsors/eduardofuncao)

**A CLI tool for managing and executing SQL queries across multiple databases. Written in Go, made beautiful with BubbleTea**

[**Website**](https://squix.eduardofuncao.com) • [**Live demo**](https://squix.eduardofuncao.com/#demo) • [**Documentation**](https://squix.eduardofuncao.com/docs) • [Quick Start](#--------quick-start) • [Configuration](https://squix.eduardofuncao.com/docs/configuration) • [All Commands](https://squix.eduardofuncao.com/docs/commands) • [Keybindings](https://squix.eduardofuncao.com/docs/keybindings) • [Feature Overview](https://squix.eduardofuncao.com/docs/features) • [Completion](https://squix.eduardofuncao.com/docs/completion) • [Databases](https://squix.eduardofuncao.com/docs/databases) • [Roadmap](#--------roadmap) • [Contributing](https://github.com/eduardofuncao/squix/blob/main/CONTRIBUTING.md)


> This project is currently in beta, please report unexpected behavior through the issues tab

</div>

---

### Highlights

- **The Query Stash** - Save, search and run your most used SQL
- **Scrollable Results** - Update, delete and scroll through your query results with keyboard navigation
- **Database Support** - The same binary works with PostgreSQL, MySQL, SQLite, ClickHouse, DuckDB and more
- **Export Anywhere** - Export results as CSV, JSON, Markdown or HTML
- **Your Stack** - Edit using your preferred $EDITOR, autocomplete with your shell
- **Robot Ready** - A skill teaches agents how to run squix


See [Feature Overview](https://squix.eduardofuncao.com/docs/features) for details and examples


---

<h2>
    <img width="auto" height="24" alt="image" style="vertical-align:middle;" src="https://github.com/user-attachments/assets/30765e98-13b3-4c18-81e7-faf224b60e0b" />
    Quick Start
</h2>

### Installation
Go to [the releases page](https://github.com/eduardofuncao/squix/releases) and find the correct version for your system. Download it and make sure the file is executable and moved to a directory in your $PATH. Alternatively, use one of the methods below:


<details>
<summary>Go install</summary>

Use go to install `squix` directly
```bash
go install github.com/eduardofuncao/squix/cmd/squix@latest
```
this will put the binary `squix` in your $GOBIN path (usually `~/go/bin`)
</details>

<details>
<summary>Build Manually</summary>

Follow these instructions to build the project locally
```bash
git clone https://github.com/eduardofuncao/squix

go build -o squix ./cmd/squix
```
The squix binary will be available in the root project directory

See [Build variants](https://squix.eduardofuncao.com/docs/features#build-variants) for the full/lite/minimal builds and which drivers each one includes.
</details>

<details>
<summary>Nixpkgs</summary>

Squix is available in [nixpkgs](https://search.nixos.org/packages?query=squix) (v0.4.0-beta+).

```bash
# Try it
nix-shell -p squix

# Or with flakes
nix run nixpkgs#squix
```
</details>

<details>
<summary>Nix / NixOS (Flake)</summary>

Squix is available as a Nix flake for easy installation on NixOS and systems with
Nix.


#### Run directly without installing
```bash
nix run github:eduardofuncao/squix
```

#### Install to user profile
```bash
nix profile install github:eduardofuncao/squix
```

#### Enter development shell
```bash
nix develop github:eduardofuncao/squix
```

#### NixOS System-wide

Add to your flake-based configuration.nix or flake.nix:

```nix
{
description = "My NixOS config";

inputs = {
  nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  squix.url = "github:eduardofuncao/squix";
};

outputs = { self, nixpkgs, squix, ... }: {
  nixosConfigurations.myHostname = nixpkgs.lib.nixosSystem {
    system = "x86_64-linux";
    modules = [
      {
        environment.systemPackages = [
          squix.packages.x86_64-linux.default
        ];
      }
    ];
  };
};
}
```

Then rebuild: sudo nixos-rebuild switch

#### Home Manager

Add to your home.nix or flake config:

```nix
{
inputs = {
  nixpkgs.url = "github:NixOS/nixpkgs/nix-unstable";
  squix.url = "github:eduardofuncao/squix";
};

outputs = { self, nixpkgs, squix, ... }: {
  homeConfigurations."username" = {
    pkgs = nixpkgs.legacyPackages.x86_64-linux;
    modules = [
      {
        home.packages = [
          squix.packages.x86_64-linux.default
        ];
      }
    ];
  };
};
}
```

Then apply: home-manager switch
</details>

<details>
<summary>Homebrew</summary>

```bash
brew tap eduardofuncao/squix
brew install squix
```

</details>

<details>
<summary>Arch (AUR) - Unofficial</summary>
  
There's also an unofficial AUR package for squix available at: [squix-bin](https://aur.archlinux.org/packages/squix-bin)
  
</details>

### Basic Usage

### Basic Usage

No database handy? Start with the sample one, or connect your own:

```bash
# Create the sample database and connect to it
squix example
squix init --name example --type sqlite --conn example.db

# Or create your first connection (PostgreSQL example)
squix init mydb postgres "postgresql://user:pass@localhost:5432/mydb"
squix switch mydb

# Add a saved query
squix add list_users "SELECT * FROM users"

# List your saved queries
squix list queries

# Run it, this opens the interactive table viewer
squix run list_users

# Or run inline SQL
squix run "SELECT * FROM products WHERE price > 100"
```

Working with an AI? Run `squix skill` here to drop a `SKILL.md` that teaches the coding agent how to work with squix.


### Navigating the Table

Once your query results appear, you can navigate and interact with the data:

```bash
# Use vim-style navigation or arrow-keys
j/k        # Move down/up
h/l        # Move left/right
g/G        # Jump to first/last row

# Copy data
y          # Yank (copy) current cell
v          # Enter visual mode to select multiple cells and copy with y
x          # Export selected data as csv, tsv, json, sql, markdown or html

# Edit data directly
u          # Update current cell (opens your $EDITOR)
D          # Delete current row

# Modify and re-run
e          # Edit the query and re-run it

# Search around
/          # Search cell's contents (n/N to cycle through results)
f          # Search column names (,/; to cycle through results)

# Help
H          # Show keyboard shortcuts overlay
?          # Toggle footer keybinds

# Exit
q          # Quit back to terminal
```

---

<h2>
    <img width="auto" height="24" alt="image" style="vertical-align:middle;" src="https://github.com/user-attachments/assets/c46a2565-a58c-472c-9393-96724d9716da" />
    Database Support
</h2>

PostgreSQL, MySQL, MariaDB, SQL Server, SQLite, Oracle, ClickHouse, Firebird, DuckDB and Snowflake.

See connection init examples at [website docs](https://squix.eduardofuncao.com/docs/databases).


---

<h2>
    <img width="auto" height="24" alt="image" src="https://github.com/user-attachments/assets/be97c01c-9140-4503-92df-e1b6f2d7c31a" />
    Shell Completion
</h2>

Dynamic tab completion for bash, zsh, and fish that includes your saved queries and connections.

See [Shell Completion](https://squix.eduardofuncao.com/docs/completion)

---

<h2>
    <img width="auto" height="24" alt="image" style="vertical-align:middle" src="https://github.com/user-attachments/assets/8f5037c9-e616-4065-adfc-cd598621c887" />
    Configuration
</h2>

Row limits, column widths, color schemes (`dracula`, `gruvbox`, `catppuccin-mocha`, etc.) and UI visibility options can be set through the config file at `~/.config/squix/config.yaml`.

Connections named `{service}:{env}` (e.g. `ecommerce:dev`, `ecommerce:prod`) share one saved-query library, add a query once, run it on any sibling environment. See [Shared query libraries](https://squix.eduardofuncao.com/docs/configuration#shared-query-libraries).

See [Configuration](https://squix.eduardofuncao.com/docs/configuration)

---

<h2>
    <img width="auto" height="24" alt="image" style="vertical-align:middle;" src="https://github.com/user-attachments/assets/4b1425ae-7918-4a3f-b37c-41c3e443929e" />
    All Commands
</h2>

See [Commands](https://squix.eduardofuncao.com/docs/commands) for the full command reference and database init examples

---

<h2>
    <img width="auto" height="24" alt="image" style="vertical-align:middle;" src="https://github.com/user-attachments/assets/504a8488-69bf-43b4-860b-0659a6db3c69" />
    TUI Table Navigation
</h2>

See [Keybindings](https://squix.eduardofuncao.com/docs/keybindings) for all navigation, editing, search, and visual mode keybindings on the results table view

---


<h2>
  <img width="auto" height="24" alt="image" src="https://github.com/user-attachments/assets/ebbabd15-87c4-47e5-b881-968b03e1d85d" />
    For Robots
</h2>

Squix ships a `SKILL.md` file in the repo root, a simple reference for AI
coding agents (Claude Code, Copilot, etc.) to use squix non-interactively. It
covers safe commands, format flags, parameterized queries, and which commands
to avoid (TUI/editor). Point your agent at it if you want it to run SQL queries
as part of your workflow. Run `squix skill` in any directory to create this file there.

---

<h2>
    <img width="auto" height="24" alt="image" style="vertical-align:middle;" src="https://github.com/user-attachments/assets/432c6b41-b2e0-4326-a3cc-7b349a987bb0" />
    Roadmap
</h2>

> This project is currently in beta, please report unexpected behavior through the issues tab

### v0.6.0 - Chonk 🍔
- [x] File-based query libraries per group in `~/.config/squix/queries/<group>.sql`, shared across `{service}:{env}` siblings
- [x] Schema explorer TUI (`squix explore`): lazy-loading sections with counts, search, columns/indexes/DDL/relationships panels
- [x] Matviews, sequences, routines in database explorer
- [x] Search terms persist per kind (`/` and `f` separately), search and visual counters in footer
- [x] `squix tables` removed, replaced by `squix explore`

### v1.0.0 - Scrat 🧊
- [ ] Allow update and delete on selection of cells
- [ ] Differentiate between 'save' and 'save as' keybinds
- [ ] Table/column name completion??
- [ ] Option to encrypt sensitive data in the config file


---
 
<h2>
    <img width="auto" height="24" alt="image" src="https://github.com/user-attachments/assets/cd243b3c-c39f-4e3f-9003-14ef6d713169" />
    Sponsor
</h2>

If Squix saves you time, consider supporting its development through [GitHub Sponsors](https://github.com/sponsors/eduardofuncao). I work on Squix in my spare time and your support helps me dedicate more hours to it, keep the [website and live demo](https://squix.eduardofuncao.com) running, and cover GitHub Actions minutes for cross-platform builds, instead of relying on local builds.

Any amount is greatly appreciated ❤

---

<h2>
    <img width="auto" height="24" alt="image" src="https://github.com/user-attachments/assets/20aad60b-adc7-4a4d-971b-cb37f8a0cbbf" />
    Contributing & acknowledgements
</h2>

We welcome contributions! Get started with detailed instructions from [CONTRIBUTING.md](https://github.com/eduardofuncao/squix/blob/main/CONTRIBUTING.md)

Thanks a lot to all the contributors:

<a href="https://github.com/DeprecatedLuar"><img src="https://github.com/DeprecatedLuar.png" width="40" /></a>
<a href="https://github.com/caiolandgraf"><img src="https://github.com/caiolandgraf.png" width="40" /></a>
<a href="https://github.com/g4brielklein"><img src="https://github.com/g4brielklein.png" width="40" /></a>
<a href="https://github.com/eduardofuncao"><img src="https://github.com/eduardofuncao.png" width="40" /></a>
<a href="https://github.com/udirona"><img src="https://github.com/udirona.png" width="40" /></a>
<a href="https://github.com/Leosallin"><img src="https://github.com/Leosallin.png" width="40" /></a>
<a href="https://github.com/chasinglogic"><img src="https://github.com/chasinglogic.png" width="40" /></a>
<a href="https://github.com/akdev1l"><img src="https://github.com/akdev1l.png" width="40" /></a>
<a href="https://github.com/KalebJS"><img src="https://github.com/KalebJS.png" width="40" /></a>
<a href="https://github.com/Liferenko"><img src="https://github.com/Liferenko.png" width="40" /></a>

Squix wouldn't exist without the inspiration and groundwork laid by these fantastic projects:

- **[naggie/dstask](https://github.com/naggie/dstask)** - For the elegant CLI design patterns and file-based data storage approach
- **[DeprecatedLuar/better-curl-saul](https://github.com/DeprecatedLuar/better-curl-saul)** - For demonstrating a simple and genius approach to making a CLI tool
- **[dbeaver](https://github.com/dbeaver/dbeaver)** - The OG database management tool

Built with: 
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - The TUI framework
- Go standard library and various database drivers

<div align="center">

<img height="56" alt="Squix logo" src="https://github.com/user-attachments/assets/8d84e782-1eaa-457b-8760-12e6fe27793e" />

**Made with 🐿️ by [@eduardofuncao](https://github.com/eduardofuncao)**

[Website](https://squix.eduardofuncao.com) • [Documentation](https://squix.eduardofuncao.com/docs) • [Sponsor](https://github.com/sponsors/eduardofuncao)

</div>

