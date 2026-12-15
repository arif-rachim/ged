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
