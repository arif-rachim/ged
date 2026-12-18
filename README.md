# ged

A small, fast terminal code editor written in Go. It edits JS, JSX, TS, TSX,
JSON, Python, YAML, XML, HTML, CSS, SCSS, `.env`, Go, Bash and Markdown, uses
WebStorm-style shortcuts, and gets code intelligence (go to definition, find
usages, call hierarchy, hover, diagnostics, workspace symbols) from existing
language servers over LSP.

## Install

```sh
go install github.com/arif-rachim/ged/cmd/ged@latest
```

Or download a ready-made binary for Linux, macOS or Windows from the
[Releases](https://github.com/arif-rachim/ged/releases) page.

Needs Go 1.26+ (only when installing with `go install`). Run `ged --check-servers` to see which external tools were
found.

```sh
ged                       # empty buffer in the current folder
ged src/app.tsx:42:7      # open at line 42, column 7
ged a.go b.go README.md   # several files, one tab each
ged --keytest             # print decoded key events (debug your terminal)
ged --check-servers       # list language servers and versions
```

## External tools

| Tool | Used for | Install |
|---|---|---|
| `rg` (ripgrep) | find in files (a built-in search is used without it) | `apt install ripgrep` / `brew install ripgrep` |
| `tsgo` (or `typescript-language-server`, `vtsls`) | JS/JSX/TS/TSX | `npm i -g @typescript/native-preview` |
| `basedpyright-langserver` (or `ty`, `pyright-langserver`) | Python | `pip install basedpyright` |
| `vscode-json-language-server` | JSON | `npm i -g vscode-langservers-extracted` |
| `yaml-language-server` | YAML (+ SchemaStore schemas) | `npm i -g yaml-language-server` |
| `gopls` | Go | `go install golang.org/x/tools/gopls@latest` |
| `bash-language-server` + `shellcheck` | Bash | `npm i -g bash-language-server shellcheck` |
| `vscode-css-language-server`, `vscode-html-language-server` | CSS, SCSS, HTML | `npm i -g vscode-langservers-extracted` |
| `marksman` | Markdown links and headings | [releases](https://github.com/artempyanykh/marksman/releases) |
| `tailwindcss-language-server` | Tailwind classes in JSX/TSX/HTML/CSS | `npm i -g @tailwindcss/language-server` |

ged offers to install a missing server when you open a file that needs it, and
**Code > Install language servers** lists them all. It uses `npm`, `uv` or `go`
and puts them in `~/.local/share/ged/servers`, not in your global packages; a
server on `PATH` wins. Enter on one installed this way updates it. `marksman`
has to be installed by hand.

Every server is optional: without one, highlighting, search and Search
Everywhere (via the built-in symbol index) still work.

Accepting a suggestion from another file or package also adds its import.
Without a server, autocomplete suggests names from the open files.

Reformat uses the project's own Prettier when `node_modules` has it, ruff or
black for Python and shfmt for Bash, else the language server.

Find usages groups its results by file and by the function around them. Without
a server it matches names in files of the same language (comments are skipped)
and says "text match" in the title; with one the results are exact. With the
cursor on a symbol, all its uses in the file are highlighted. Call hierarchy
(who calls this function, who calls them...) needs a server.

## Shortcuts

| Action | Key | Fallback |
|---|---|---|
| New file (choose a type, then type a name; `folder/name` works too) | Alt+Insert, or click + in the project tree's title | Ctrl+Alt+N |
| Save | Ctrl+S | |
| Undo / Redo | Ctrl+Z / Ctrl+Shift+Z | Ctrl+Y |
| Find / Replace in file | Ctrl+F / Ctrl+R | |
| Find in files | Ctrl+Shift+F | Alt+F |
| Replace in files | Ctrl+Shift+R | Alt+R |
| Undo last replace in files | Ctrl+Shift+U | |
| Go to line[:column] | Ctrl+G | |
| Search Everywhere | Shift Shift | Ctrl+T, Alt+Space |
| Go to file | Ctrl+Shift+N | Alt+N, Ctrl+P |
| Project tree (show / focus / hide) | Alt+1 | |
| Select opened file in project tree | Alt+F1, or click ◉ in the tree's title | |
| Go to class | Ctrl+N | Alt+C |
| Go to symbol | Ctrl+Alt+Shift+N | Alt+S |
| File structure | Ctrl+F12 | Alt+O |
| Find action (command palette) | Ctrl+Shift+A | Alt+A |
| Go to definition | Ctrl+B, F12 | |
| Find usages | Alt+F7 | Ctrl+Alt+U |
| Call hierarchy (callers, and their callers) | Ctrl+Alt+H | Alt+H |
| Rename or move, delete, in the project tree (Ctrl+Z there undoes it) | F2, Delete | |
| Set or remove bookmark / list them | F11 / Shift+F11 | Alt+Shift+B / Alt+Shift+K |
| Problems in the whole project | Alt+Shift+E | |
| Local history, TODO and FIXME list | File and Code menus | |
| Git: commit / list commits (more in the Git menu: changes, blame, file history) | Alt+0 / Alt+9 | |
| Next / previous change since the last commit | Ctrl+Alt+Shift+Down / Up | click the bar beside the line |
| Split editor, go to the other side / close the split | Alt+\ / Alt+Shift+\ | |
| Fold / unfold block | Alt+- / Alt+= | click the arrow left of the line number |
| Run a package.json script, program or tests / run the last one again | Alt+X / Shift+F10 | click ▶ beside a test or script |
| Run the test at the cursor / stop | Alt+Shift+X / Ctrl+F2 | Ctrl+Shift+F10 |
| Move line up / down | Alt+Shift+Up / Down | |
| Extend / shrink selection (word, argument, call, block...) | Alt+Up / Alt+Down | |
| Add a cursor at the next occurrence / remove the last | Alt+J / Alt+Shift+J | Ctrl+Alt+Shift+J: all |
| Add a cursor above / below | Ctrl+Alt+Up / Down | Alt+click |
| Go to matching bracket | Ctrl+Shift+M | Alt+B |
| Expand a live template (`log`, `fori`, `rfc`, `def`...), next place in it | Tab | |
| Fix or refactor: quick fixes, add import, extract, inline... | Alt+Enter | click the suggestion behind the line |
| Next / previous problem | Alt+. / Alt+, | |
| Parameter info (opens by itself after `(`) | Alt+P | |
| Go to implementation / type definition | Ctrl+Alt+B / Ctrl+Shift+B | Alt+I / Alt+T |
| Reformat file or selection | Ctrl+Alt+L | Alt+L |
| Rename symbol (whole project, via the language server) | Shift+F6 | F2 |
| Hover | Ctrl+K | |
| Autocomplete (opens by itself while typing; Tab or Enter accepts, ↑/↓ choose, Esc closes) | Ctrl+Space | |
| Problems in file | Alt+E | |
| Back / Forward to where you were | Alt+Left / Alt+Right | Ctrl+Alt+Left / Right, Alt+[ / Alt+] |
| Next / previous result | F3 / Shift+F3 | |
| Next / previous tab | Ctrl+PgDn / Ctrl+PgUp | Ctrl+Tab / Ctrl+Shift+Tab (kitty terminals) |
| Recent files: open tabs, then closed ones (Enter = previous tab) | Ctrl+E | |
| Move tab left / right | Alt+Shift+Left / Alt+Shift+Right | Ctrl+Shift+PgUp / Ctrl+Shift+PgDn |
| Close tab | Ctrl+W | |
| Close other tabs (keeps tabs with unsaved changes) | Find action: "Close other tabs" | |
| Duplicate line | Ctrl+D | |
| Comment line | Ctrl+/ | |
| Quit | Ctrl+Q | |
| Keyboard shortcuts (this list, searchable; Enter runs) | F1 | Alt+K |
| Menu bar (arrows move, Enter runs, Esc closes) | F10 | Alt+M |

Every search and question opens as a popup; Esc or a click outside closes it.
Find in files searches while you type: Enter opens the selected match,
Alt+Enter lists them all in a panel at the bottom.

Inside prompts: Alt+C (case), Alt+W (whole word), Alt+X (regex), Alt+M (file
mask, find in files). In Search Everywhere: Tab switches scope, prefixes `#`
symbols, `@` current file, `:` line, `>` actions, `/` files; Alt+L includes
library code. In the replace-in-files preview: Ctrl+Enter or Alt+Enter
applies. In the project tree: ↑/↓ move, → expands (or steps into) a folder,
← collapses or goes to the parent, Enter opens a file and returns to the
editor, Space opens without leaving the tree, a letter jumps to the next
name starting with it, Esc goes back to the editor.

Ctrl+Shift shortcuts and Double Shift need a terminal with the kitty keyboard
protocol (kitty, WezTerm, foot, Ghostty, recent iTerm2/Alacritty). Elsewhere
ged says so once in the status bar and the Alt fallbacks work. Many
terminals keep Ctrl+Shift+F/C/V/T/N for themselves; see
[docs/decisions.md](docs/decisions.md#known-conflicts).

## Mouse

Click a title in the menu bar to open its menu; each entry shows its shortcut.
Right click opens a menu for what is under the mouse: text, a tab, a file or
folder in the project tree, or a search result. It only lists what works there.
Click places the cursor, drag selects, double click selects a word and
triple click a line (keep dragging to extend by words or lines), Shift+click
extends the selection, Ctrl+drag (or Alt+drag) selects a rectangle: typing,
delete, copy, cut and paste then work on all its lines at once. Ctrl+click goes
to the definition, a click on the
line numbers selects lines. The wheel scrolls without moving the cursor
(Shift+wheel scrolls sideways). Click a tab to switch to it, middle-click to
close it. In the project tree a click on a folder opens or closes it and a
double click opens a file. In the results panel a click selects and a double click opens; in
pickers a click opens and a click outside closes.

While ged uses the mouse, the terminal's own selection usually needs
Shift+drag. Set `mouse = false` to turn mouse support off.

## Configuration

`~/.config/ged/config.toml`:

```toml
hot_exit = false            # quit without asking; restore unsaved buffers next start
mouse = true                # click, drag to select, wheel; false leaves the mouse to the terminal
menu_bar = true             # menu bar on the top row (F10 still opens it when false)
project_tree = true         # show the project tree at start-up
fix_hints = true            # show the best repair behind a line with a problem
sticky_lines = true         # keep the start of the current blocks at the top
format_on_save = false      # reformat on Ctrl+S (never on autosave)
eslint_on_save = false      # run eslint --fix on Ctrl+S
install_prompt = true       # offer to install a missing language server

[autosave]
on_focus_lost = true
on_switch = true
after_delay = false
delay_ms = 1000
off = false
autosave_exclude = ["*.lock"]

[keys]
"ctrl+k" = "hover"          # any command name; "" unbinds
"alt+g" = "goto-line"

[templates.javascript]      # also for TypeScript, JSX and TSX
todo = "// TODO(${1:me}): $0" # type todo, press Tab; "" removes a built-in one

[servers.python]
commands = [["pyright-langserver", "--stdio"]]

[servers.markdown]
disabled = true
```

`ignore_dirs` (default `node_modules .git dist build __pycache__ .venv .ged`)
applies to project search and the symbol index. `.env` files show up in the
project tree and in go to file even when `.gitignore` names them, but find and
replace in files skip ignored ones, so secrets stay out of the results.

Crash-recovery backups live in `~/.local/state/ged/backup/`; the symbol
index cache in `<project>/.ged/index`.

## Development

```sh
go test ./...            # unit + integration + end-to-end tests (servers that are missing are skipped)
go test -short ./...     # skip the language-server tests
go test ./e2e/ -v        # only the end-to-end tests
go vet ./... && staticcheck ./...
```

The end-to-end tests in `e2e/` build the real `ged` binary, run it in a
pseudo terminal (Linux and macOS) and drive it with keys and mouse clicks
the way a user would, then check the screen and the files on disk. They
start ged with a clean `HOME` and a `PATH` without language servers, so
they behave the same on every machine; the tests in `e2e/lsp_test.go` add
`gopls` when it is installed. The `CI` workflow
(`.github/workflows/ci.yml`) runs everything on each pull request.

Design notes are in [docs/decisions.md](docs/decisions.md), phase notes in
[docs/progress.md](docs/progress.md).

## Making a release

Push a tag that starts with `v`:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The `Release` workflow (`.github/workflows/release.yml`) runs the tests,
builds `ged` for Linux, macOS and Windows (amd64 and arm64) with the tag as
the version shown by `ged --version`, and publishes the archives plus
`checksums.txt` as a GitHub Release with generated notes. A tag with a dash,
such as `v0.2.0-beta.1`, becomes a pre-release.
