# Design decisions

This file records the choices made while building `ged`, and why. When a
requirement turned out to be unclear or impossible in some terminal, the
simplest reasonable behaviour was picked and noted here.

## Go version

Go 1.26 (latest stable at the time of writing). Bubble Tea v2 needs it.

## TUI library: Bubble Tea v2 (`charm.land/bubbletea/v2`)

Picked over `tcell/v2` because:

- Bubble Tea v2 speaks the kitty keyboard protocol (progressive keyboard
  enhancement) out of the box. It asks for "disambiguate escape codes" by
  default, and a view can ask for more (`ReportEventTypes`,
  `ReportAllKeysAsEscapeCodes`, `ReportAssociatedText`). The terminal answers
  with a `KeyboardEnhancementsMsg`, which tells us whether Ctrl+Shift+letter
  can be told apart from Ctrl+letter. `tcell/v2` has no kitty support;
  `tcell/v3` added some, but it is newer and less documented.
- It reports focus in/out (`FocusMsg`/`BlurMsg`, CSI ?1004h), bracketed paste,
  OSC 52 clipboard (`tea.SetClipboard`) and mouse.
- Its renderer ("cursed renderer") diffs the screen cell by cell, so only
  changed cells are written to the terminal. The editor builds a full frame
  string each update, but that is cheap compared with terminal I/O, and only
  the visible lines are built.

The editor does not use `bubbles` or `lipgloss`; it writes its own SGR
sequences. That keeps the dependency list short.

## Key handling

- Bubble Tea decodes keys. `internal/keymap` turns a `tea.Key` into a
  canonical string such as `ctrl+shift+f` and looks it up in the binding
  table (`key string -> command name`). No logic lives in key handlers.
- The view requests `ReportEventTypes` and `ReportAllKeysAsEscapeCodes` so a
  kitty-compatible terminal reports Shift presses and releases on their own.
  That is what makes Double Shift possible. Terminals that don't support it
  simply ignore the request.
- When no `KeyboardEnhancementsMsg` arrives within 500 ms of start-up (or it
  arrives without disambiguation), the status bar shows one hint that
  Ctrl+Shift shortcuts must use the Alt fallbacks.
- Double Shift: two Shift *press* events within 300 ms with no other key
  between them (key releases of Shift itself are ignored; any other key press
  resets the detector).

### Known conflicts

- Many terminals take Ctrl+Shift+C/V (copy/paste), Ctrl+Shift+F (search in
  GNOME Terminal, Windows Terminal), Ctrl+Shift+T/N (new tab/window) and
  Ctrl+Shift+A. Use the Alt fallbacks (Alt+F, Alt+R, Alt+N, Alt+A) or unbind
  them in the terminal.
- Ctrl+Q / Ctrl+S are XON/XOFF flow control on some terminals. Bubble Tea puts
  the tty in raw mode, which turns flow control off.
- Ctrl+Alt+Left/Right switch workspaces on many Linux desktops; use Alt+[ and
  Alt+] instead.
- F12 opens a drop-down terminal in some setups (Guake, Yakuake).
- Ctrl+F12 and Alt+F7 are taken by some window managers; Alt+O and Ctrl+Alt+U
  are the fallbacks.
- Ctrl+Q is both Quit (from the spec table) and suggested for Hover. Quit
  wins; Hover is bound to Ctrl+K (K-style) and is remappable.

## Buffer

- `[][]rune` lines (a variant of "slice of lines"). Rune slices make
  (line, rune column) indexing O(1) and edits cheap for normal source files.
  A piece table can replace it later behind the same API.
- All positions are `(line, rune column)`, zero-based. Display width (wide
  CJK/emoji = 2 cells, tabs to the next tab stop) is computed only in the
  view.
- Undo/redo is a stack of groups. Consecutive typing (inserting single
  characters at the cursor, or backspacing) is merged into one group until
  the user pauses for over a second, moves the cursor, or runs another
  command. A group records the cursor before and after.
- Line endings: files with CRLF are read as LF and written back with CRLF.
- The buffer publishes `Change` events (range replaced, new text). LSP sync
  and the symbol indexer subscribe to them; the buffer imports nothing from
  UI or LSP.

## LSP

- Own small JSON-RPC 2.0 client over stdio (`internal/lsp/jsonrpc.go`)
  instead of `go.lsp.dev/*`. The protocol subset we need is small, and owning
  the types avoids the large generated packages and their version churn.
- Position conversion (rune column <-> UTF-16 code unit / UTF-8 byte) lives
  only in `internal/lsp/position.go`.

## Language server commands (checked December 2026)

| Language | Command used | Checked how |
|---|---|---|
| JS/TS | `tsgo --lsp --stdio` | `tsgo --lsp --help` (7.0.0-dev) lists `-stdio`; without it tsgo expects `-pipe`/`-socket`, so `--stdio` is required |
| JS/TS fallback | `typescript-language-server --stdio`, `vtsls --stdio` | project READMEs |
| Python | `basedpyright-langserver --stdio`, then `ty server`, then `pyright-langserver --stdio` | ty docs (`ty server` starts the LSP) |
| JSON | `vscode-json-language-server --stdio` | vscode-langservers-extracted |
| YAML | `yaml-language-server --stdio` + `yaml.schemaStore.enable` sent via `workspace/didChangeConfiguration` and answered on `workspace/configuration` | |
| Go | `gopls` (stdio is the default) | gopls v0.25 |
| Bash | `bash-language-server start` | v5.8 |
| Markdown | `marksman server` | release 2026-02-08 |
| Tailwind | `tailwindcss-language-server --stdio` (npm `@tailwindcss/language-server`) | hover on `p-4` returns `.p-4 { padding: 1rem }` in the integration test |

All of these were run by the integration tests in this environment.

## Smaller choices

- **Hover key**: Ctrl+Q is Quit in the spec table, so hover is Ctrl+K.
- **Ctrl+Enter in Search Everywhere** opens the result in a tab, which is
  what Enter does too: every opened file gets a tab (no split panes).
- **Banner answers** (`R`/`K`/`D`/`X`) are plain letters while the banner is
  shown; other keys type normally.
- **Replace in files** applies with Ctrl+Enter or Alt+Enter from the preview
  (Enter on a preview line opens that file), and Ctrl+Shift+U undoes the
  whole operation. Open buffers with unsaved changes get the replacement in
  the buffer (one undo step) instead of on disk.
- **Racy mtimes**: a file whose mtime is within 2 s of now is always hashed,
  because two writes within the timestamp granularity look identical by stat.
- **Status messages** clear after 8 s.
- **Workspace symbols** outside the project root (stdlib, module cache) are
  hidden unless "include libraries" (Alt+L) is on.
- **Index cache** lives in `<root>/.ged/index`; add `.ged/` to `.gitignore`.

## Packages beyond the suggested layout

- `internal/app`: the Bubble Tea model that wires buffers, views, panels,
  commands and services together.
- `internal/lang`: language detection (extension, file name, shebang) and
  indent rules.
- `internal/fileio`: safe save (temp + fsync + rename), fingerprints.
- `internal/watch`: fsnotify parent-directory watcher with debounce + mtime
  polling fallback.
- `internal/backup`: hot-backup files for crash recovery.
- `internal/config`: TOML config.

## Autocomplete

- Tab (not Enter) accepts a suggestion, as Arif asked; Enter keeps making a
  new line so typing is never hijacked. Tab indents when no popup is open.
- Only the primary server is asked (Tailwind is not merged in) and
  `completionItem/resolve`, `additionalTextEdits` (auto-imports) and snippet
  tab stops are not supported yet: snippets insert their default text.

## Project tree

- A left side panel (Alt+1, like WebStorm) spans from the tab bar to the
  prompt; the editor, banner and bottom panel shrink to the remaining width.
  Width is a quarter of the screen, between 24 and 40 cells.
- Folders are read lazily with `walk.ReadDir`, which applies the same
  `ignore_dirs` and `.gitignore` rules as project search. Listings are
  cached and re-read when files change on disk or the terminal regains focus.
- Alt+1 shows and focuses the tree; on a focused tree it hides it; on an
  unfocused one it focuses it. Opening a focused bottom panel takes focus.
  Ctrl/Alt shortcuts still run while the tree has focus; plain letters do a
  jump-to-name instead of typing into the file.

## Rename (Phase 5)

- Shift+F6 (JetBrains) with F2 as fallback. `prepareRename` is used when
  the server offers it, so the prompt starts with the server's idea of the
  name and refuses keywords and library symbols up front.
- The whole `WorkspaceEdit` is checked before anything is written: edits
  that overlap, a read-only file or an open buffer that changed after the
  request cancel the rename. Edits that create, rename or delete files
  (`documentChanges` resource operations, e.g. renaming a Go package) are
  refused rather than applied half way.
- Open buffers get the edit in the buffer (one Ctrl+Z step each, cursor
  kept on the renamed text); other files are written to disk. The rename
  reuses the replace-in-files record, so Ctrl+Shift+U undoes it everywhere.
- No preview: the language server's edit is exact, and the undo covers it.

## Mouse (Phase 5)

- On by default (`mouse = false` turns it off), cell-motion mode, so the
  terminal only reports motion while a button is held. Native terminal
  selection then needs Shift+drag in most terminals.
- The viewport only snaps back to the cursor when the cursor, selection,
  text or window size changed, so the wheel can scroll away from the cursor
  and a timer tick does not jump back.
- Hit testing reuses the layout functions of the renderer; tab positions
  and the picker box are recorded while drawing.

## Open questions

- Piece table: not needed yet; a 10k-line file edits instantly with rune
  slices.
