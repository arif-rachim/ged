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
- Ctrl+Alt+Left/Right switch workspaces on many Linux desktops, and Alt+[ is
  the start of an escape sequence in older terminals. So Alt+Left/Right go
  back and forward, unlike WebStorm, where they switch tabs; tabs have
  Ctrl+PgUp/PgDn. Switching tabs and clicking more than 10 lines away count as
  jumps.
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
  insdogd of `go.lsp.dev/*`. The protocol subset we need is small, and owning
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
  the buffer (one undo step) insdogd of on disk.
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

- Tab and Enter both accept, as in WebStorm (first only Tab did; Arif asked
  for both). Enter stays a new line when the word is already complete, or when
  the list was opened by a space, so typing is not hijacked.
- Only the primary server is asked (Tailwind is not merged in). Tab
  visits the places to fill in of a snippet.
- Imports come from `additionalTextEdits`. tsgo only sends them on
  `completionItem/resolve`, so the word goes in at once and the import follows
  when the answer arrives, unless the text above changed. The import is its
  own undo step.
- An `isIncomplete` list is asked for again while typing; an entry chosen with
  the arrows stays selected.
- Without a server `words.go` suggests names from open files of the same
  language, nearest first. In prose, strings and comments only on Ctrl+Space.

## Actions, parameter info, formatting

- Alt+Enter asks for actions at the cursor. When no problem is under it, the
  first problem on the line is used, so the cursor need not be on the word.
- tsgo only reports problems when asked (`textDocument/diagnostic`), so ged
  asks for the active file after changes (`pulldiag.go`).
- Edits from actions, renames and server commands share
  `applyWorkspaceEdit`: all files are checked first, one undo step per buffer,
  and Ctrl+Shift+U undoes everything. Actions that create, move or delete
  files are refused.
- A formatter in the project wins over the language server. `setText` only
  touches lines that differ and keeps the cursor after the same characters.
- format_on_save is off by default: it runs a program from the project. It
  applies to Ctrl+S only, and a failing formatter never stops the save.

## Several cursors, templates, selection

- The buffer keeps one cursor; the others live in `carets.go` and count only
  while text and cursor are unchanged, like a column selection. Commands that
  work at every cursor are listed in `caretCommand`; any other ends them.
  `Buffer.Grouped` makes it one undo step.
- Alt+J adds a cursor as in WebStorm. Ctrl+W closes tabs here, so extend
  selection is Alt+Up/Down (WebStorm's keys on macOS).
- Extend selection works on brackets, strings, commas and indentation, not on
  a syntax tree, so it is the same for every language and needs no server.
- Live templates and completion snippets share `snippet.go`. Tab first
  expands a template, then goes to the next place, then indents. A number
  used twice is only visited once (no mirrored editing).

## File operations, history, project lists

- Renaming asks the language servers for import changes first
  (`workspace/willRenameFiles`; tsgo and basedpyright answer, gopls does
  not), applies them, then moves. Open tabs, bookmarks and recent files
  follow.
- Deleted files go to `trash` in the state folder for 30 days. Only the last
  rename or delete can be undone from ged; import edits have their own undo.
- Local history keeps up to 100 versions per file for 30 days, also in the
  state folder. Saves less than a minute apart become one version. Files
  over 2 MiB are skipped.
- Project problems: servers that push diagnostics (gopls) already sent them;
  servers that answer on request (tsgo) are asked for up to 2000 files.
  basedpyright only reports opened files unless its own settings say more.

## Opening another project

- One window holds one project, as when WebStorm opens a project in the
  same window. A terminal tab is the "new window".
- `Window` wraps the `Model`. Opening a folder shuts the model's services
  down and builds a fresh `Model` for the new root, so no state can leak
  from one project to the next. Every message a model produces is stamped
  with its generation; whatever the old project still had in flight is
  dropped. Bubble Tea's own messages (quit, batches) pass through.
- Unsaved files are asked about like on quit. With `hot_exit` they are
  backed up instead and come back when the project is opened again; on
  start, hot-exit backups of other projects are left for their project.
- Each project remembers its open tabs and cursors (with bookmarks and
  recent files) and reopens them when started without files to open.
  `recent-projects.json` in the state folder keeps the last 20 projects.
- `Ctrl+Shift+O` is free in WebStorm's keymap (it has no default for
  Open); terminals without the kitty protocol use the File menu.

## Git

- `internal/git` runs the `git` program, so configuration, hooks and signing
  work as in a terminal. Reading never takes locks.
- Changed lines compare the text in the editor with the last commit (not the
  staging area). Reverting one is an edit, so undo works.
- The commit window ticks changed files; new ones start unticked. It commits
  whole files as they are on disk (`git commit --only`), and other staged
  files stay staged. The message is one line.
- No push, pull, branches or merges: those belong in a terminal.
- Status is read again after saves and file changes, and when `HEAD` or the
  index change (checked every 3 seconds).

## Split, folding, sticky lines

- The focused pane is the ordinary editor. Of the other one ged keeps the
  file, scroll position and cursor, and draws it without a cursor. Tabs are
  shared; there are at most two panes, side by side.
- Folds and sticky lines follow the indentation, not a syntax tree.
  `folding.go` has every conversion between screen rows and lines.
- A fold opens when the cursor gets into it or its hidden text is edited.
  Folds are not kept after closing the file.
- Sticky lines (at most three) are off for plain text and Markdown, in small
  windows, and with `sticky_lines = false`.

## Running scripts and tests

- `runner.go` finds what can be run: package.json scripts (npm, pnpm, yarn or
  bun, by lock file), Go tests and `main`, pytest, Vitest and Jest. Nothing
  runs unless the user asks.
- One program at a time, without input: it is not a terminal. Starting
  another one stops the first, with everything it started. Closing ged does
  too.
- Enter on a line of output opens the file it names. The last 10,000 lines
  are kept.

## Suggested repairs

- Servers report problems but often offer no repair (tsgo and basedpyright
  almost none, JSON and YAML none at all), so `internal/fixes` makes them from
  the message and the text: "did you mean", misspelt names, unused imports,
  missing brackets and commas, `async`, `?.`, and so on. It is a pure package;
  a rule that does not recognise a message does nothing. Messages are matched
  in English, as the servers write them.
- Misspelt names are compared with what the server completes at that place, so
  only names that exist there are suggested. Missing imports use the same
  suggestions as autocomplete.
- A repair is never made for text that changed since the problem was found.
- Order: imports, names, other repairs, creating something new, refactorings,
  and last the ways to silence a problem.
- The best repair is shown behind the line of the cursor after 350 ms, for one
  line only: more would be noise. Wrong text is underlined.
- `npm install x` is only run when it is chosen, and shown in the run panel.
- XML, HTML (tags) and Makefile (spaces instead of a tab) are checked by ged
  itself (`fixes/check.go`): there is no server, or it does not report these.
  `.env`, Markdown and plain text have no repairs.
- CSS and HTML servers come from the same npm package as JSON and share its
  folder. ShellCheck is installed with the Bash server and started once then,
  because it downloads its program on first use.

## Look

- The default theme copies WebStorm's dark theme (new UI): its editor,
  panel, selection and syntax colours, given as 24-bit colours
  (`view.RGB`). Bubble Tea lowers them to 256 or 16 colours on terminals
  that cannot show more, so no second palette is kept for them.
- The terminal's own default colours are set to the editor's (`View`'s
  background and foreground colours), and `-1` in a style means those
  colours, so cells ged never paints still match. `view.Reset` returns to
  them rather than to the terminal's colours.
- File icons are two coloured letters ("TS", "{}", "<>"), not Nerd Font
  glyphs: they show in any font.
- The project tree sits beside the tab bar, as in WebStorm, rather than
  below it. Tabs end in a close button; an unsaved file shows a dot there.
- `theme = "classic"` keeps ged's first look, in the 256-colour palette.

## Project tree

- A left side panel (Alt+1, like WebStorm) spans from the menu bar to the
  status bar; the editor, banner and bottom panel shrink to the remaining width.
  Width is a quarter of the screen, between 24 and 40 cells.
- Folders are read lazily with `walk.ReadDir`, which applies the same
  `ignore_dirs` and `.gitignore` rules as project search. Listings are
  cached and re-read when files change on disk or the terminal regains focus.
- `.env` files are the one exception to `.gitignore`, in the tree and in go to
  file: nearly every project ignores them and everyone edits them. Project
  search still skips ignored ones, with ripgrep and without.
- Alt+1 shows and focuses the tree; on a focused tree it hides it; on an
  unfocused one it focuses it. Opening a focused bottom panel takes focus.
  Ctrl/Alt shortcuts still run while the tree has focus; plain letters do a
  jump-to-name insdogd of typing into the file.

- The tree is open at start-up (`project_tree = false` turns that off) with
  the cursor in the editor, so typing right after start still edits.

## New file

- The type only decides the extension: it is added unless the name already
  has one ged knows. Files start empty; there are no templates.
- The file goes to the folder selected in the tree when the tree has focus,
  otherwise next to the active file. The prompt always names the folder.
- An existing file is never overwritten; the prompt stays open to fix the
  name.

## Popups

- Prompts, questions, pickers and menus all float with the same border and
  padding. Prompts used to be a line at the bottom, which was easy to miss.
- Find and replace in file move the popup away from the current match.
- Find in files is a picker that searches while typing (150 ms delay, first
  1000 matches). Enter pressed before the results arrive waits for them, so
  it never opens a match of an older query.

## Menu bar

- The top row lists menus built from command names, so titles and shortcuts
  always follow the command registry and the `[keys]` config.
- F10 opens it, with Alt+M as fallback because some terminals keep F10. The
  usual Alt+letter per menu is not used: Alt+F, Alt+S... are already the
  fallbacks for Ctrl+Shift shortcuts.
- Right-click menus (`context.go`) reuse the same drop-down. They leave out
  entries that cannot work on the target (no usages without a language
  server, no cut in a read-only file) insdogd of greying them out.
- Find usages is always offered on a symbol. Without a server it falls back to
  a whole-word search (`usages.go`), labelled "text match". Results are grouped
  by the enclosing function, guessed from indentation.
- Language servers are installed on request, each in its own folder below
  `~/.local/share/ged/servers` (`internal/lsp/install.go`), never globally and
  never without a yes. npm runs with `--ignore-scripts` and outside the
  project, so a project's `.npmrc` has no say. The question ignores keys for
  its first half second, because it opens by itself while someone may type.
- Uses of the symbol at the cursor are highlighted (`occurrences.go`). When the
  server supports `documentHighlight` only its answer is shown, so equal names
  in other scopes never flash up first; otherwise names are compared.
- Call hierarchy is in the Go menu and on its key only, as in WebStorm. Next to
  find usages in the right-click menu the two looked the same.
- A right click moves the cursor unless it lands inside the selection.
- `menu_bar = false` gives the row back to the editor; F10 then shows the
  bar only while a menu is open.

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
- Column selection (`block.go`) lives next to the buffer's own selection. It is
  tied to the buffer version and cursor, so commands that know nothing about it
  just end it. Lines too short to reach the block are skipped when typing.
- Ctrl+click jumps on release, because Ctrl+press may start a block. Alt+drag
  is WebStorm's gesture, but some window managers use it to move windows.
- Hit testing reuses the layout functions of the renderer; tab positions
  and the picker box are recorded while drawing.

## Full build with Python, Node.js and language servers

- Arif asked for one build file that also holds a Python environment and a
  Node runtime, so the language servers work out of the box.
- The payload (`bin/`, `node/`, `python/`, `servers/`) is a tar.gz that
  `go:embed` puts inside the binary when built with `-tags bundle`;
  `scripts/bundle.sh` makes it. A plain build has no payload and is unchanged.
- One file rather than an archive with folders: nothing to keep together,
  and files ged unpacks itself carry no macOS quarantine flag. Appending the
  payload after the binary was rejected: it breaks the macOS code signature.
- Unpacked once per payload into `DataDir/bundle/<id>` (id = hash of the
  manifest), through a temporary folder and a rename so a cut-off unpack is
  never used. Older bundles are removed.
- Its folders go at the end of PATH (ged's own and its children's), so the
  servers resolve with the existing `exec.LookPath` code, the runner finds
  `python3`, and the npm installer finds `npm`. User-installed tools win.
- npm's `.bin` links are made for the build machine, so `launchers.mjs`
  writes `bin/` launchers (sh / .cmd) that run each server with the bundled
  node. npm's `--os/--cpu` fetches the target's native packages (tsgo).
- Python is python-build-standalone (stripped, tests and Tk demos removed);
  Node and Python are pinned in the script, servers take `@latest` like
  ged's own installer. Not bundled: the Go toolchain.
- Offline is the goal (Arif): every built-in server is in the bundle, so
  `Resolve` always finds one and the install prompt never opens. Also
  bundled: ShellCheck (koalaman release; x64 on Windows Arm) and
  typescript-language-server with TypeScript 6, pinned because TypeScript 7
  has no tsserver. The install picker says "bundled with ged" for them.
  YAML/JSON schemas from the web just stay unchecked offline (tested: the
  YAML server reports nothing, no error).

## One package per language family

- Everything special about a language lives in `internal/langs/<family>`:
  `python`, `javascript` (JS/JSX/TS/TSX), `golang`, `bash` and `web`
  (JSON, CSS, HTML, YAML, Markdown, Tailwind). Each fills in one
  `kit.Support`: its language servers, live templates, formatter, and run
  tasks (the test at the cursor, the tests of a file, the project's tasks).
  A PyCharm-like feature goes in `python`, a WebStorm-like one in
  `javascript`.
- `internal/langs` lists the families (`All`) and is the only thing
  `internal/app` asks; `internal/langs/kit` holds the types, so the family
  packages do not import each other or the app.
- `internal/lang` keeps detection and plain facts about a language (comment
  token, indent defaults, whether `:` opens a block), because the buffer
  and highlighter need them without the rest.
- The server specs moved out of `internal/lsp` (it keeps the `Spec` type and
  the client). The tests that start real servers moved with them to
  `internal/langs/servers_test.go`.
- Not moved yet: the quick fixes (`internal/fixes`) and the symbol scanners
  (`internal/symbols`), which are organised by problem and by parser.

## TypeScript refactorings beside tsgo

- tsgo is kept as the main TypeScript server (fast, what TypeScript 7 is),
  and tsserver runs beside it only for refactorings rather than switching
  back to tsserver for everything. It costs a second process per project,
  so it starts only when a TypeScript 6 tsserver.js is there; projects
  without one keep working as before.
- Declare property and Add attribute are made by ged from the message,
  like the other own fixes, because neither tsgo nor basedpyright offers
  them.

## Clipboard

- Ctrl+V reads the desktop's clipboard with the system's programs (pbpaste,
  wl-paste, xclip, xsel, PowerShell in WSL; the Windows API through
  `atotto/clipboard`). OSC 52 alone is not enough: few terminals let a program
  read the clipboard, and some do not let it write either. Copy does both.
- Without such a program, and over SSH without a display, the terminal is
  asked with OSC 52. A terminal that does not answer in 500 ms is not waited
  for again; then ged's own last copy is pasted.
- Reading is asynchronous. Keys and the mouse are held back until the paste
  is in, so what is typed right after Ctrl+V lands after it.
- In an input, copy and cut without a selection take the whole input. Find
  and Find in files open with the last query selected, so a paste replaces it.

## Open questions

- Piece table: not needed yet; a 10k-line file edits instantly with rune
  slices.
