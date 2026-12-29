# Progress

## Phase 1 — Core editor

Done.

- `internal/buffer`: `[][]rune` lines, cursor + anchor selection, undo/redo
  groups (typing bursts merge until a pause > 1 s, a cursor move, or another
  command), change events, dirty tracking, CRLF round-trip.
- `internal/keymap`: canonical key names, WebStorm-style defaults with Alt
  fallbacks, config overrides, Double Shift detector, `ged --keytest`.
- `internal/command`: every action is a named command; key handlers only look
  up a command name.
- `internal/view`: gutter, horizontal scroll, wide-character aware columns,
  selection and match highlights, status bar.
- Tabs, `ged path:line:col`, smart Home, word movement, shift-selection,
  copy/cut/paste (internal clipboard + OSC 52; whole-line copy without a
  selection), auto-indent, bracket pairing, indent/unindent, comment toggle.
- Indent rules per language with detection of the file's existing style
  (`internal/lang`); YAML never gets tabs.

## Phase 1b — External changes, autosave, crash recovery

Done.

- `internal/watch`: fsnotify on parent directories, 100 ms debounce, batched
  delivery. Polling of open files every 2 s and a full re-check on focus
  regain (focus reporting is on).
- Own writes are recognised by size + mtime + SHA-256; a "racy" mtime (within
  2 s) is always hashed.
- Clean buffers reload (one undo step, cursor kept); dirty buffers get the
  `[R]/[K]/[D]` banner; deleted files are marked and recreated on save;
  batches give one summary ("Reloaded 49 files, 1 conflict").
- Autosave modes `on_focus_lost`, `on_switch`, `after_delay`, `off`, with the
  exclusions (untitled, read-only, conflict, pending banner, globs).
- Safe save: temp file + fsync + rename, keeping permissions; symlinks and
  hard links are written in place.
- Hot backups every 5 s to `~/.local/state/ged/backup/`; restore banner on
  open; optional `hot_exit`.

Tests: `internal/app/app_test.go` covers every case from the quality bar.

## Phase 2 — Highlight, navigation, in-file search

Done.

- Chroma behind `highlight.Highlighter`. Files up to 3,000 lines are
  highlighted synchronously; larger files in the background (the previous
  spans are shown meanwhile).
- Go to line / line:column, navigation history (every jump is recorded),
  find with incremental highlight, case / whole-word / regex toggles
  (Alt+C/W/X), replace one / all (regex groups with `$1`).

## Phase 3 — Project search and replace

Done.

- `internal/search`: ripgrep (`--json`) when on PATH, otherwise a Go walker
  (`internal/walk`) that honours nested `.gitignore` files. Mask
  (`*.ts,*.tsx`, `!*.test.ts`), case / word / regex toggles.
- Results panel grouped by file with line:col and highlighted snippet; Enter
  opens; F3 / Shift+F3 step through results.
- Replace in files: diff preview first, Ctrl+Enter (or Alt+Enter) applies.
  Dirty open buffers receive the change in the buffer; others are written to
  disk. `Ctrl+Shift+U` undoes the whole operation (files changed since are
  left alone).

## Phase 4 — LSP integration

Done.

- `internal/lsp`: own JSON-RPC 2.0 client (Content-Length framing, requests,
  notifications, server-to-client requests such as `workspace/configuration`).
- Server manager: one process per (server, root), started the first time a
  file it serves opens; fallbacks tried in order; a missing binary shows the
  install command once and never crashes the editor; `shutdown` + `exit` on
  quit.
- A buffer can attach to several servers (Tailwind next to the TS server):
  sync goes to all, definition / references / call hierarchy to the primary,
  diagnostics merged and labelled by source, hover from all servers shown
  together.
- Incremental sync when the server allows it (full otherwise), version
  bumped on every flush, 100 ms debounce, always flushed before a request.
  Changes are converted to LSP ranges at edit time for UTF-8, UTF-16 and
  UTF-32, and the server's negotiated `positionEncoding` picks which list is
  sent.
- Go to definition (picker for several results), find usages (panel grouped
  by file), "used by" call tree (Right expands, Left collapses; falls back to
  references), diagnostics in the gutter and status bar, hover popup.
- `workspace/didChangeWatchedFiles` for changed files that are not open.
- `ged --check-servers`.

Tests: `internal/lsp/integration_test.go` starts the real servers against
`testdata/` (TS, Python, Go incl. call hierarchy, YAML, Bash, Markdown,
Tailwind hover on `p-4`), skipping any that is not installed;
`internal/app/lsp_test.go` drives the editor against gopls (definition,
usages, back, diagnostics after an edit).

## Phase 4b — Search Everywhere

Done.

- `internal/symbols`: fuzzy matcher with tiers exact > prefix >
  camel-hump/initials > fuzzy (`gUB`, `get_ub`, `US.find`), tag scanners for
  JS/TS, Python, Go, Bash, Markdown headings and YAML keys, and an in-memory
  index built in the background with a gob cache in `.ged/index`.
- Popup with tabs All / Files / Classes / Symbols / Actions, prefixes
  `#`, `@`, `:`, `>`, `/`, 50 ms debounce, stale queries dropped, recents
  when empty, Alt+L includes library code, at most 100 rows plus "N more…".
- Sources combined and de-duplicated: LSP `workspace/symbol` (results outside
  the project hidden unless Alt+L), `documentSymbol` for the current file and
  file structure, and the fallback tag index (works with no server at all;
  also used by go to definition when no server answers).
- Boosts: open and recent files, recently used symbols, the current language,
  user code over libraries.
- Speed: 25,000 symbols in 5,000 files answer in about 10 ms per query
  (`TestSearchSpeed`).

## Autocomplete (added after Phase 4b)

Done. Asked for by Arif after the spec listed an autocomplete UI as a
non-goal.

- `textDocument/completion` from the primary server (no snippet support
  declared; snippet text from servers is flattened to plain text).
- The popup opens by itself after an identifier character (80 ms debounce)
  or a server trigger character such as `.`, and on Ctrl+Space. Typing
  narrows the list locally (case-sensitive prefix > prefix > subsequence,
  then the server's sortText).
- Tab accepts (one undo step, uses the item's textEdit when given), ↑/↓ or
  Ctrl+N/P choose, Esc closes. Enter, cursor moves and other commands close
  it; Tab indents as before when no popup is open. Stale answers are dropped.
- Tests: `internal/app/complete_test.go` (filtering, keys, textEdit, undo,
  stale results, and a gopls run that completes `fmt.Sprin`), and
  `internal/lsp/completion_test.go`.

## Project tree (added after autocomplete)

Done. Asked for by Arif; the spec had no tree panel.

- Commands `toggle-project-tree` (Alt+1) and `reveal-in-project-tree`
  (Alt+F1), both remappable through `[keys]`.
- Expand/collapse folders, open files, folders first, ignore rules shared
  with project search, the active file is highlighted and revealed when the
  tree opens. Mouse support came with Phase 5.
- Tests: `internal/app/tree_test.go`, `TestReadDirMatchesWalkRules` in
  `internal/walk`.

## Tab bar (added after the project tree)

- Every opened file gets a tab at the top; opening a file that is already
  open switches to its tab. The active tab is highlighted, a tab with
  unsaved changes shows an orange `●`, and the right end shows
  `active/total`. Files with the same name show their parent directory
  (`a/index.ts`, `b/index.ts`).
- When tabs don't fit, the bar scrolls so the active tab stays visible and
  shows `‹N` / `N›` for the tabs hidden on each side.
- Commands (remappable): `next-tab`, `prev-tab` (also Ctrl+Tab in kitty
  terminals), `switch-tab` (Ctrl+E popup, filterable, Enter returns to the
  previous tab), `move-tab-left/right`, `close-other-tabs` (keeps unsaved
  tabs).
- Tests: `internal/app/tabs_test.go`.

## Keyboard shortcut help (added after autocomplete)

Done. Asked for by Arif: there was no screen that lists the shortcuts.

- F1 (fallback Alt+K, since some terminals keep F1 for their own help) opens
  a "Keyboard shortcuts" popup. It reads the live keymap, so `[keys]` from
  the config shows up, with every key of each command, grouped by section.
  Bound commands no section names land in "Other".
- Keys handled inside prompts and popups (Alt+C/W/X/M, Tab in Search
  Everywhere...) are listed as fixed text at the end.
- Typing filters by title (fuzzy), key ("ctrl+g") or command name; Enter
  runs the selected command; Esc closes.
- Tests: `internal/app/shortcuts_test.go`.

## Phase 5 — rename and mouse

Done, except the piece table (not needed yet, see decisions).

- Rename symbol: Shift+F6 / F2. `textDocument/prepareRename` when the
  server supports it, a prompt with the current name, then
  `textDocument/rename`. The `WorkspaceEdit` (`changes` or
  `documentChanges`, any position encoding) is checked completely first,
  then applied: open buffers in one undo step each, other files written to
  disk and re-indexed, servers told about the disk changes. Ctrl+Shift+U
  undoes the whole rename. File create/rename/delete operations are refused.
- Mouse: click, drag selection with autoscroll past the edges, double click
  word, triple click line (drag extends by word / line), Shift+click,
  Ctrl+click go to definition, gutter click/drag selects lines, wheel and
  Shift+wheel scroll without moving the cursor, tab click / middle-click
  close (clicking `‹N` / `N›` shows the next hidden tab), project tree click (folders toggle, double click opens a file),
  results panel click / double click, picker click / click outside.
  `mouse = false` in the config turns it off.
- The F1 shortcut help lists `rename-symbol` under Code intelligence and
  the mouse gestures with the fixed context keys.

Tests: `internal/lsp/edit_test.go` (applying edits with UTF-16 columns,
CRLF, multi-line and overlapping edits, `documentChanges` decoding,
`prepareRename` result shapes); `internal/app/mouse_test.go` (clicks, drags,
double/triple click, gutter, wheel, tabs, results panel);
`internal/app/rename_test.go` (cursor kept after edits; gopls renames
`GetUserByID` across an open and a closed file, then one undo restores
both).

## End-to-end tests (added after Phase 5)

- `e2e/` builds `cmd/ged`, starts it in a pseudo terminal
  (`github.com/creack/pty`) and renders its output in a virtual terminal
  (`charm.land/cvt`). Tests send the bytes a legacy xterm sends (no kitty
  protocol, so Ctrl+Shift keys are reached through their Alt fallbacks)
  and mouse clicks, then wait for text on screen, the cursor position in
  the status bar, or file contents on disk. Nothing sleeps for a fixed
  time except the 150 ms after a lone Esc that the key reader needs.
- Each session gets fresh project, `HOME`, config and state folders, and a
  `PATH` of `/usr/bin:/bin`, so no language server starts.
- Covered: start-up and `-version`, `file:line:col`, typing and saving,
  editing keys, undo/redo, comment toggle, quit with unsaved changes
  (save / discard / cancel), reload after an outside change, hot exit and
  crash backup restore, find / replace in file, go to line, find and
  replace in files with undo (via Find action), Search Everywhere, go to
  file, file structure, Find action, project tree (open, reveal), tabs
  (next / previous, move, Ctrl+E, close, ask to save, autosave on switch),
  F1 help with filter, mouse click in text and on a tab. With gopls: go to
  definition and back, hover, find usages, diagnostics, rename across
  files.
- `-short` only skips the gopls tests; the rest take about 15 seconds.
- `.github/workflows/ci.yml` runs vet and all tests (with gopls) on pushes
  to main and on pull requests.
- Bugs the tests found and fixed:
  - ged hung before drawing anything when a file was opened whose
    language server is not installed: `lsp.Manager.Ensure` called the
    `Failed` callback synchronously, which sends to the Bubble Tea program
    from its own goroutine. It is now called in the background.
  - Ctrl+/ did nothing in terminals without the kitty protocol, which send
    it as Ctrl+_ (0x1f). `ctrl+_` is now bound to toggle-comment too.

## Language code by family (added after the WebStorm look)

Asked for by Arif, so PyCharm-like (Python) and WebStorm-like (JS/TS)
features each have one place.

- New `internal/langs/{python,javascript,golang,bash,web}` packages, each
  with a `kit.Support`: language servers, templates, formatter, run tasks.
  The app calls `internal/langs` instead of switching on languages in
  `runner.go`, `format.go`, `snippet.go`, `install.go` and `lsp.go`.
- Comment tokens, "has code" and "colon opens a block" are now fields of
  `lang.Language` instead of switches in `edit.go` and `usages.go`.
- No change in behaviour, except that `--check-servers` lists the servers
  in family order (JS/TS, Go, Python, Bash, then the web languages).
- Tests: `internal/langs/langs_test.go` (every language in at most one
  family, every `Server` defined, template lookup order, format hints);
  the real-server tests moved to `internal/langs/servers_test.go`.

## Python like PyCharm, first batch (after the language packages)

Asked for by Arif ("Python should feel like PyCharm"). From the PyCharm
audit, priority 1:

- Interpreter: `python.Env` finds `.venv`/`venv` up to the project root,
  then `$VIRTUAL_ENV`, then `$CONDA_PREFIX`. The server gets it as
  `python.pythonPath` through the new `Spec.SettingsFor` hook (pyright did
  not find a `.venv` at all; basedpyright only in the root).
- basedpyright gets `typeCheckingMode = "standard"` unless the project has
  `pyrightconfig.json` or `[tool.basedpyright]`/`[tool.pyright]`: its
  default flags every unused call result.
- Run: `python file.py` (working folder = the file's folder) for the
  `__main__` block and for any non-test file; `Ctrl+Shift+F10` runs the
  file when nothing at the cursor runs; `manage.py runserver`; unittest
  (`python -m unittest tests.test_x.TestY.test_z`) when neither the
  environment nor the project config has pytest.
- Ruff: `ruff server` is a second server for Python files (when `ruff` is
  on PATH). Secondary servers are now generic (`Spec.Also`,
  `Spec.RootFor`); Tailwind uses the same hooks.
- Optimize imports (`Ctrl+Alt+O`, Code menu): the servers'
  `source.organizeImports` action, Ruff first. Works for TS and Go too.
- Tests: `internal/langs/python/python_test.go` (venv/env lookup, server
  settings, scripts, unittest/pytest choice, Django, Ruff root);
  `internal/app/python_test.go` with real servers (a package only in the
  activated environment resolves and standard mode is on; Ruff sorts
  imports on Ctrl+Alt+O).

Not yet (see the audit): debugger, Python console, test results tree,
docstring stubs, override/implement methods, refactorings beyond the
server's, go to test, poetry environments outside the project.

## Alt+Enter like WebStorm and PyCharm

An audit with real servers (tsgo, basedpyright) found 10 of 15 common
WebStorm/PyCharm Alt+Enter cases working. This closes the rest:

- TypeScript refactorings next to tsgo: tsgo (and TypeScript 7) send no
  refactorings, so `typescript-language-server` with TypeScript 6's
  tsserver runs beside it as a secondary server that only answers
  `refactor` code actions (`Spec.OnlyActions`: ged keeps only its
  text-sync and code-action capabilities and drops its problems). It joins
  only when a tsserver.js is found (the project's own, or next to the
  program: ged's install, npm -g, the full build) and the file's own server
  is not typescript-language-server already (`Spec.CanRun`). Install it
  from Code menu > Install language servers ("TypeScript refactorings").
- typescript-language-server as the main server now gets `tsserver.path`
  when the project has no TypeScript of its own (`Spec.InitOptionsFor`);
  before, it failed to start.
- Declare property 'y' in A (TypeScript, class or interface in the same
  file; the type comes from an assignment, else `any`) and Add attribute
  'y' to class A (Python: `self.y = None` in `__init__`, which is added
  when missing), in `internal/fixes/members.go`.
- Install package for a Python import that is not found: `uv add`,
  `poetry add` or `pipenv install` by lock file, else pip of the project's
  Python (`python.InstallTask`). Known module/package name differences
  (yaml → PyYAML, cv2 → opencv-python, ...) are mapped.
- The server's `from x import y` counts as an import, so ged's own
  "Import 'y' from x" is not listed twice.
- Tests: `internal/fixes/members_test.go`, `internal/langs/javascript`
  (finding tsserver.js), `python.InstallTask`, and e2e with real servers
  (`TestSuggestionsRealServers` new cases, `TestSuggestionPythonPackage`,
  `TestTypeScriptRefactorsNextToTsgo`). CI installs typescript@6 and
  typescript-language-server.

Not yet: Add method for a call to a missing method, members of classes in
other files, `tsc --lsp` of TypeScript 7 as a server command.

## Not done yet (notes)

- Piece table (Phase 5): not started; rune-slice lines are still fast
  enough. Simple auto-indent and bracket pairing from Phase 5 are in.
- `workspaceSymbol/resolve` is declared but not used: a symbol without a
  range opens at the top of its file.

## Full build: Python, Node.js and language servers inside ged

- `internal/bundle` unpacks an embedded payload on first start and appends
  its folders to PATH; `cmd/ged` calls it before anything looks for a
  server. `ged --version` lists the bundled versions.
- `scripts/bundle.sh <goos> <goarch>` builds `ged-full`; the Release
  workflow builds it for the six targets as `ged-full_<tag>_<os>_<arch>`.
- Checked: linux/amd64 full binary is 168 MB (payload 158 MB, ~560 MB
  unpacked, ~5 s first start). With PATH limited to the bundle plus Go,
  every LSP integration test passes (TypeScript, Python, Go, YAML, Bash,
  Markdown, Tailwind) and `go test ./internal/app/` passes. windows/amd64
  cross-builds (149 MB) but was not run on Windows; macOS was not built here.
- Offline (Dec 19): added ShellCheck and the fallback
  typescript-language-server + TypeScript 6. With the network cut
  (`unshare -n`) and PATH limited to the bundle (+ a Go toolchain for
  gopls), every LSP integration test passes, the TypeScript test also
  passes with tsgo hidden (fallback server), and `internal/app` tests pass.
  linux/amd64 full binary: 175 MB.

## Copy and paste with other programs

- Ctrl+V only knew what was copied inside ged, and in a prompt it pasted into
  the file behind it; pickers ignored it. Now copy, cut, paste and select all
  work with the desktop's clipboard in the editor, prompts and pickers;
  Ctrl+C also copies the chosen row of a results panel and the path of the
  chosen file in the tree.
- `internal/clip` reaches the clipboard, `internal/app/clipboard.go` decides
  where a paste goes.
- A terminal's own paste goes to every cursor, and no longer into the file
  while a question is open.
- Not tried on real macOS, Windows or WSL: only built or unit tested for them.
