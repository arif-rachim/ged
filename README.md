<div align="center">

# ged

**WebStorm muscle memory, in your terminal.**

A small, fast terminal code editor written in Go, with JetBrains-style shortcuts and real code intelligence over LSP.

[![CI](https://github.com/arif-rachim/ged/actions/workflows/ci.yml/badge.svg)](https://github.com/arif-rachim/ged/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/arif-rachim/ged)](https://github.com/arif-rachim/ged/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/arif-rachim/ged)](go.mod)
![Platforms](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-blue)

<img src="docs/screenshot.png" alt="ged with the project tree, tabs and a right-click menu" width="800">

</div>

---

## Why ged?

You SSH into a server, open a file, and your fingers press `Shift` `Shift`. Nothing happens.

ged is for that moment. It is one binary that behaves like the IDE you already know: Search Everywhere, go to definition, find usages, call hierarchy, rename across the project, replace in files with a preview. No plugins to pick, no modes to learn, and nothing to configure before the first keystroke.

## Highlights

- **The shortcuts you already know.** `Shift` `Shift`, `Ctrl+B`, `Alt+F7`, `Shift+F6`, `Ctrl+Shift+F`: the WebStorm keymap, with an `Alt` fallback for every key a terminal cannot send.
- **Real code intelligence.** Go to definition, find usages, call hierarchy, hover, diagnostics, rename and autocomplete come from language servers; ged offers to install a missing one.
- **Suggested fixes.** The best repair for a problem shows behind its line; `Alt+Enter` applies it or lists the others: add import, create function, declare property, add attribute, install package (npm, pip, uv, Poetry), and TypeScript's refactorings.
- **Git, tests and scripts built in.** Commit, blame and file history, and run a test or a `package.json` script without leaving the editor.
- **Useful with zero servers.** Highlighting, find in files and Search Everywhere work out of the box through a built-in symbol index. Every language server is optional.
- **Project-wide search and replace.** Find in files searches while you type. Replace in files shows a preview first and can be undone with one key.
- **Looks like WebStorm.** The colours of WebStorm's dark theme, file icons in the tree and tabs, a close button on every tab, menus and popups drawn the JetBrains way, and errors underlined with a wavy line.
- **A full mouse, if you want it.** Menu bar, right-click menus, tabs, a project tree, and rectangular selection with `Ctrl+drag`.
- **Hard to lose work.** Autosave, crash-recovery backups, and an optional hot exit that restores unsaved buffers on the next start.
- **Runs everywhere.** Ready-made binaries for Linux, macOS and Windows, on amd64 and arm64.

**Languages:** JS, JSX, TS, TSX, JSON, Python, YAML, XML, HTML, CSS, SCSS, `.env`, Go, Bash and Markdown.

## Install

```sh
go install github.com/arif-rachim/ged/cmd/ged@latest
```

Or download a binary for Linux, macOS or Windows from the [Releases page](https://github.com/arif-rachim/ged/releases).

Go 1.26+ is needed only when installing with `go install`.

### The full build: everything in one file

Each release also has a **`ged-full`** archive per platform. Its single `ged` binary carries Python 3.14, Node.js 26 and the language servers (TypeScript with tsgo plus typescript-language-server as a fallback, Python, JSON, CSS, HTML, YAML, Bash with ShellCheck, Markdown, Tailwind CSS, Go's gopls) plus ruff, so code intelligence works out of the box on a machine with nothing installed, and fully offline: nothing is downloaded or installed at run time. It is about 175 MB.

On its first start it unpacks them once into `~/.local/share/ged/bundle/` (a few seconds) and puts them at the end of `PATH` for ged and every program it starts: the terminal, Run and the tests see the bundled `python3`, `node` and `npm` too. Anything you installed yourself still wins, and so does a project's `.venv`. `ged --version` lists what is bundled, and **Code > Install language servers** shows them as "bundled with ged". Go still needs its own toolchain for gopls to understand a project. Offline, YAML and JSON files cannot fetch schemas from the internet, so only their syntax is checked.

Build one yourself with `scripts/bundle.sh <goos> <goarch>` (needs Go, Node.js with npm, curl, tar, unzip; cross-building works).

## Quick start

```sh
ged                        # the current folder is the project
ged ~/code/app             # open a folder as the project
ged src/app.tsx:42:7       # open at line 42, column 7
ged a.go b.go README.md    # several files, one tab each
ged --check-servers        # list language servers and versions
ged --keytest              # print decoded key events (debug your terminal)
```

Then press `F1` for the searchable shortcut list, or `F10` for the menu bar.

## The essentials

| Action | Key | Fallback |
| --- | --- | --- |
| Search Everywhere | `Shift` `Shift` | `Ctrl+T`, `Alt+Space` |
| Go to file | `Ctrl+Shift+N` | `Alt+N`, `Ctrl+P` |
| Find in files | `Ctrl+Shift+F` | `Alt+F` |
| Replace in files | `Ctrl+Shift+R` | `Alt+R` |
| Go to definition | `Ctrl+B`, `F12` | |
| Find usages | `Alt+F7` | `Ctrl+Alt+U` |
| Call hierarchy | `Ctrl+Alt+H` | `Alt+H` |
| Rename symbol | `Shift+F6` | `F2` |
| Find action (command palette) | `Ctrl+Shift+A` | `Alt+A` |
| Project tree | `Alt+1` | |
| Back / Forward | `Alt+Left` / `Alt+Right` | `Alt+[` / `Alt+]` |

<details>
<summary><b>All shortcuts</b></summary>

| Action | Key | Fallback |
| --- | --- | --- |
| New file (choose a type, then type a name; `folder/name` works too) | `Alt+Insert`, or click `+` in the project tree's title | `Ctrl+Alt+N` |
| Open Folder (type a path; `Tab` goes into a folder, `Backspace` after `/` goes up) | `Ctrl+Shift+O` | File menu |
| Recent Projects | File menu | |
| Save | `Ctrl+S` | |
| Undo / Redo | `Ctrl+Z` / `Ctrl+Shift+Z` | `Ctrl+Y` |
| Find / Replace in file | `Ctrl+F` / `Ctrl+R` | |
| Find in files | `Ctrl+Shift+F` | `Alt+F` |
| Replace in files | `Ctrl+Shift+R` | `Alt+R` |
| Undo last replace in files | `Ctrl+Shift+U` | |
| Go to line[:column] | `Ctrl+G` | |
| Search Everywhere | `Shift` `Shift` | `Ctrl+T`, `Alt+Space` |
| Go to file | `Ctrl+Shift+N` | `Alt+N`, `Ctrl+P` |
| Project tree (show / focus / hide) | `Alt+1` | |
| Select opened file in project tree | `Alt+F1`, or click `◉` in the tree's title | |
| Go to class | `Ctrl+N` | `Alt+C` |
| Go to symbol | `Ctrl+Alt+Shift+N` | `Alt+S` |
| File structure | `Ctrl+F12` | `Alt+O` |
| Find action (command palette) | `Ctrl+Shift+A` | `Alt+A` |
| Go to definition | `Ctrl+B`, `F12` | |
| Find usages | `Alt+F7` | `Ctrl+Alt+U` |
| Call hierarchy (callers, and their callers) | `Ctrl+Alt+H` | `Alt+H` |
| Rename or move, delete, in the project tree (`Ctrl+Z` there undoes it) | `F2`, `Delete` | |
| Set or remove bookmark / list them | `F11` / `Shift+F11` | `Alt+Shift+B` / `Alt+Shift+K` |
| Problems in the whole project | `Alt+Shift+E` | |
| Local history, TODO and FIXME list | File and Code menus | |
| Git: commit / list commits (more in the Git menu: changes, blame, file history) | `Alt+0` / `Alt+9` | |
| Next / previous change since the last commit | `Ctrl+Alt+Shift+Down` / Up | click the bar beside the line |
| Split editor, go to the other side / close the split | `Alt+\` / `Alt+Shift+\` | |
| Fold / unfold block | `Alt+-` / `Alt+=` | click the arrow left of the line number |
| Run a package.json script, program or tests / run the last one again | `Alt+X` / `Shift+F10` | click ▶ beside a test or script |
| Run the test or script at the cursor, else the whole file / stop | `Alt+Shift+X` / `Ctrl+F2` | `Ctrl+Shift+F10` |
| Move line up / down | `Alt+Shift+Up` / Down | |
| Extend / shrink selection (word, argument, call, block...) | `Alt+Up` / `Alt+Down` | |
| Add a cursor at the next occurrence / remove the last | `Alt+J` / `Alt+Shift+J` | `Ctrl+Alt+Shift+J`: all |
| Add a cursor above / below | `Ctrl+Alt+Up` / Down | Alt+click |
| Go to matching bracket | `Ctrl+Shift+M` | `Alt+B` |
| Expand a live template (`log`, `fori`, `rfc`, `def`...), next place in it | `Tab` | |
| Fix or refactor: quick fixes, add import, extract, inline... | `Alt+Enter` | click the suggestion behind the line |
| Next / previous problem | `Alt+.` / `Alt+,` | |
| Parameter info (opens by itself after `(`) | `Alt+P` | |
| Go to implementation / type definition | `Ctrl+Alt+B` / `Ctrl+Shift+B` | `Alt+I` / `Alt+T` |
| Reformat file or selection | `Ctrl+Alt+L` | `Alt+L` |
| Optimize imports (sort, drop unused) | `Ctrl+Alt+O` | |
| Rename symbol (whole project, via the language server) | `Shift+F6` | `F2` |
| Hover | `Ctrl+K` | |
| Autocomplete (opens by itself while typing; `Tab` or `Enter` accepts, `↑`/`↓` choose, `Esc` closes) | `Ctrl+Space` | |
| Problems in file | `Alt+E` | |
| Back / Forward to where you were | `Alt+Left` / `Alt+Right` | `Ctrl+Alt+Left` / `Right`, `Alt+[` / `Alt+]` |
| Next / previous result | `F3` / `Shift+F3` | |
| Next / previous tab | `Ctrl+PgDn` / `Ctrl+PgUp` | `Ctrl+Tab` / `Ctrl+Shift+Tab` (kitty terminals) |
| Recent files: open tabs, then closed ones (`Enter` = previous tab) | `Ctrl+E` | |
| Move tab left / right | `Alt+Shift+Left` / `Alt+Shift+Right` | `Ctrl+Shift+PgUp` / `Ctrl+Shift+PgDn` |
| Close tab | `Ctrl+W` | |
| Close other tabs (keeps tabs with unsaved changes) | Find action: "Close other tabs" | |
| Duplicate line | `Ctrl+D` | |
| Comment line | `Ctrl+/` | |
| Quit | `Ctrl+Q` | |
| Keyboard shortcuts (this list, searchable; `Enter` runs) | `F1` | `Alt+K` |
| Menu bar (arrows move, `Enter` runs, `Esc` closes) | `F10` | `Alt+M` |

</details>

Every search and question opens as a popup; `Esc` or a click outside closes it. Find in files searches while you type: `Enter` opens the selected match, `Alt+Enter` lists them all in a panel at the bottom.

<details>
<summary><b>Inside prompts, Search Everywhere and the project tree</b></summary>

- **Prompts:** `Alt+C` (case), `Alt+W` (whole word), `Alt+X` (regex), `Alt+M` (file mask, find in files).
- **Search Everywhere:** `Tab` switches scope. Prefixes: `#` symbols, `@` current file, `:` line, `>` actions, `/` files. `Alt+L` includes library code.
- **Replace-in-files preview:** `Ctrl+Enter` or `Alt+Enter` applies.
- **Project tree:** `↑`/`↓` move, `→` expands (or steps into) a folder, `←` collapses or goes to the parent, `Enter` opens a file and returns to the editor, `Space` opens without leaving the tree, a letter jumps to the next name starting with it, `Esc` goes back to the editor.

</details>

> **Terminal support.** `Ctrl+Shift` shortcuts and Double Shift need a terminal with the kitty keyboard protocol (kitty, WezTerm, foot, Ghostty, recent iTerm2/Alacritty). Elsewhere ged says so once in the status bar and the `Alt` fallbacks work. Many terminals keep `Ctrl+Shift+F/C/V/T/N` for themselves; see [docs/decisions.md](docs/decisions.md).

## Code intelligence

ged talks to standard language servers over LSP. Run `ged --check-servers` to see which ones were found.

| Tool | Used for | Install |
| --- | --- | --- |
| `rg` (ripgrep) | Find in files (a built-in search is used without it) | `apt install ripgrep` / `brew install ripgrep` |
| `tsgo` (or `typescript-language-server`, `vtsls`) | JS/JSX/TS/TSX | `npm i -g @typescript/native-preview` |
| `basedpyright-langserver` (or `ty`, `pyright-langserver`) | Python | `pip install basedpyright` |
| `ruff` | Python lint rules and Optimize imports (also Reformat) | `pip install ruff` |
| `vscode-json-language-server` | JSON | `npm i -g vscode-langservers-extracted` |
| `yaml-language-server` | YAML (+ SchemaStore schemas) | `npm i -g yaml-language-server` |
| `gopls` | Go | `go install golang.org/x/tools/gopls@latest` |
| `bash-language-server` + `shellcheck` | Bash | `npm i -g bash-language-server shellcheck` |
| `vscode-css-language-server`, `vscode-html-language-server` | CSS, SCSS, HTML | `npm i -g vscode-langservers-extracted` |
| `marksman` | Markdown links and headings | [releases](https://github.com/artempyanykh/marksman/releases) |
| `tailwindcss-language-server` | Tailwind classes in JSX/TSX/HTML/CSS | `npm i -g @tailwindcss/language-server` |

ged offers to install a missing server when you open a file that needs it, and **Code > Install language servers** lists them all. It uses `npm`, `uv` or `go` and puts them in `~/.local/share/ged/servers`, not in your global packages; a server on `PATH` wins. `Enter` on one installed this way updates it. `marksman` has to be installed by hand.

**Every server is optional.** Without one, highlighting, search and Search Everywhere (via the built-in symbol index) still work.

- **Find usages** groups results by file and by the function around them. With a server the results are exact. Without one, ged matches names in files of the same language (comments are skipped) and says "text match" in the title.
- **Highlight under cursor:** with the cursor on a symbol, all its uses in the file are highlighted.
- **Autocomplete** also adds the import of a suggestion from another file or package. Without a server it suggests names from the open files.
- **Reformat** uses the project's own Prettier when `node_modules` has it, ruff or black for Python and shfmt for Bash, else the language server.
- **Call hierarchy** (who calls this function, who calls them...) needs a server.
- **Python** uses the project's interpreter: a `.venv` or `venv` folder, else the activated `$VIRTUAL_ENV` or conda environment. The language server is told about it (so installed packages resolve), and running uses it: `python file.py` in the file's folder (▶ beside `if __name__ == "__main__":`), pytest, or `python -m unittest` when the project has no pytest, and `manage.py runserver` in Django projects. basedpyright runs in its `standard` mode unless the project configures it (`pyrightconfig.json` or `[tool.basedpyright]`). When `ruff` is installed its server adds its lint rules next to the type checker.

## Mouse

- **Menus:** click a title in the menu bar to open its menu; each entry shows its shortcut. Right click opens a menu for what is under the mouse (text, a tab, a file or folder in the project tree, or a search result) and only lists what works there.
- **Selecting:** click places the cursor, drag selects, double click selects a word and triple click a line (keep dragging to extend by words or lines). `Shift+click` extends the selection. A click on the line numbers selects lines.
- **Copy and paste everywhere:** `Ctrl+C`, `Ctrl+X` and `Ctrl+V` use the clipboard of your desktop, in the editor and in every search bar and prompt (`Shift+arrows` and `Ctrl+A` select there). On Linux this needs `wl-clipboard`, `xclip` or `xsel`. Without one, and over SSH, ged asks the terminal; if the terminal does not answer, paste with its own key (`Ctrl+Shift+V`, `Shift+Insert` or `Cmd+V`).
- **Rectangular selection:** `Ctrl+drag` (or `Alt+drag`) selects a rectangle; typing, delete, copy, cut and paste then work on all its lines at once.
- **Navigation:** `Ctrl+click` goes to the definition. The wheel scrolls without moving the cursor (`Shift+wheel` scrolls sideways).
- **Tabs:** click to switch, middle-click to close.
- **Project tree:** a click on a folder opens or closes it; a double click opens a file.
- **Results and pickers:** in the results panel a click selects and a double click opens; in pickers a click opens and a click outside closes.

While ged uses the mouse, the terminal's own selection usually needs `Shift+drag`. Set `mouse = false` to turn mouse support off.

## Configuration

`~/.config/ged/config.toml`:

```toml
hot_exit = false      # quit without asking; restore unsaved buffers next start
theme = "webstorm-dark" # or "classic", ged's first 256-colour look
mouse = true          # click, drag to select, wheel; false leaves the mouse to the terminal
menu_bar = true       # menu bar on the top row (F10 still opens it when false)
project_tree = true   # show the project tree at start-up
fix_hints = true      # show the best repair behind a line with a problem
sticky_lines = true   # keep the start of the current blocks at the top
format_on_save = false  # reformat on Ctrl+S (never on autosave)
eslint_on_save = false  # run eslint --fix on Ctrl+S
install_prompt = true # offer to install a missing language server

[autosave]
on_focus_lost = true
on_switch = true
after_delay = false
delay_ms = 1000
off = false
autosave_exclude = ["*.lock"]

[keys]
"ctrl+k" = "hover"    # any command name; "" unbinds
"alt+g" = "goto-line"

[templates.javascript]   # also for TypeScript, JSX and TSX
todo = "// TODO(${1:me}): $0"  # type todo, press Tab; "" removes a built-in one

[servers.python]
commands = [["pyright-langserver", "--stdio"]]

[servers.markdown]
disabled = true
```

- `ignore_dirs` (default `node_modules .git dist build __pycache__ .venv .ged`) applies to project search and the symbol index.
- `.env` files show up in the project tree and in go to file even when `.gitignore` names them, but find and replace in files skip ignored ones, so secrets stay out of the results.
- Crash-recovery backups live in `~/.local/state/ged/backup/`; the symbol index cache in `<project>/.ged/index`.

## Development

```sh
go test ./...                      # unit + integration + end-to-end tests (missing servers are skipped)
go test -short ./...               # skip the language-server tests
go test ./e2e/ -v                  # only the end-to-end tests
GED_SHOTS=/tmp/shots go test -run TestShots ./e2e/  # save the main screens as HTML, colours included
go vet ./... && staticcheck ./...
```

The end-to-end tests in `e2e/` build the real `ged` binary, run it in a pseudo terminal (Linux and macOS) and drive it with keys and mouse clicks the way a user would, then check the screen and the files on disk. They start ged with a clean `HOME` and a `PATH` without language servers, so they behave the same on every machine; the language-server tests use the servers that are installed and skip the others. The CI workflow (`.github/workflows/ci.yml`) runs everything on each pull request.

Design notes are in [docs/decisions.md](docs/decisions.md), phase notes in [docs/progress.md](docs/progress.md).

### Making a release

Push a tag that starts with `v`:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The Release workflow (`.github/workflows/release.yml`) runs the tests, builds ged for Linux, macOS and Windows (amd64 and arm64) with the tag as the version shown by `ged --version`, builds the full ged with Python, Node.js and the language servers inside (`ged-full_*`), and publishes the archives plus `checksums.txt` as a GitHub Release with generated notes. A tag with a dash, such as `v0.2.0-beta.1`, becomes a pre-release.

Creating the release on GitHub's "Draft a new release" page with a new tag works too: the workflow then attaches the files to that release instead of making a second one.
