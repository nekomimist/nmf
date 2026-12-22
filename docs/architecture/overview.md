# NMF Architecture Overview

## Scope

This document describes runtime composition, package boundaries, and core state ownership.

## Runtime Startup Flow

1. `main.go`
   - Parse CLI flags (`-d`, `-path`) and normalize startup path via `resolveDirectoryPath` (`internal/fileinfo.ResolveDirectoryPath`).
   - Load config via `internal/config.Manager`, then load runtime state via
     `internal/config.StateManager` (migrating legacy `config.json` runtime
     keys into `state.json` on first run), set up configured debug logging,
     then, on Windows, set the internal Fyne DPI-detection workaround before
     probing the primary display and constructing any Fyne windows. Finally,
     apply optional `init.star` via `internal/configscript`.
   - Create Fyne app and apply custom theme.
   - Install jobs debug hook (`internal/jobs.SetDebug`).
2. `bootstrap.go` (`NewFileManager`)
   - Construct `FileManager` state from the shared `ApplicationRuntime`.
   - Initialize the window-owned icon service, directory watcher, and key manager.
   - Build UI (`setupUI`) and load the initial directory (`LoadDirectory`).
     The watcher starts after a directory load successfully applies.
   - Register the title-bar close intercept through `QuitApplication`, the
     same confirmation path used by the keyboard command.
3. Runtime method groups are split across focused files:
   - `directory_loading.go`: navigation, directory-result application, and
     watcher poll policy.
   - `list_controls.go`: sorting/filter/search/list cursor operations.
   - `navigation_ui.go`: navigation dialogs and path edit operations.
   - `viewer_ui.go`: built-in image/text/Markdown/hex preview dialog entrypoint.
   - `jobs_ui.go`: job enqueue/indicator integration.
   - `window_lifecycle.go`: close/quit cleanup logic.

## Core State Ownership

`ApplicationRuntime` (`application_runtime.go`) is the application composition
root. It owns the app-wide config and runtime state, their managers, theme and
optional config script, the ordered window registry, navigation-history event
hub, watcher hub, jobs services, credential/archive-password caches, and the
interactive prompt broker. A new window receives this runtime rather than a
list of shared dependencies.

`internal/browser.Model` owns mutable browsing state for one window:

- current path, complete directory baseline, and the derived visible listing. Hidden-file policy applies before the active glob to real reads, cache hits, and watcher updates.
- selection and cursor path/index cache
- storage information, active sort, and active filter

The model is widget-free and synchronized internally. Callers receive value
snapshots or cloned slices/maps; they cannot mutate its collections directly.
Operations that must keep several fields consistent (directory replacement,
watcher merges, filtering, sorting, create/rename updates, and range selection)
run behind the model's lock. Widget refreshes always happen after those
operations return.

Synchronization is guaranteed per model method call, not across a sequence of
independent getters. Code that needs a consistent compound observation or
mutation must add/use a transactional model operation (for example,
`CursorFile`, `ListingStats`, `SelectAll`, or `ApplyFilter`) rather than compose
fine-grained getters and assume the lock spans them.

`internal/browser.DirectoryLoader` owns directory I/O and its latest-request
lifecycle. It reads through portable VFS APIs, performs the confirmed-missing
parent fallback, builds and sorts a widget-free result, and cancels the
previous context whenever a newer generation begins. `Finish` accepts only the
active generation, so a stale or close-canceled callback cannot replace newer
browsing state.

Each `FileManager` also owns a small `internal/browser.DirectoryCache`. It
retains accepted real directory results in RAM for two minutes, up to eight
paths and 100,000 file records in total per window, and never persists them.
Oldest snapshots are evicted to fit both limits; a single listing above the
file-record limit is displayed normally but not cached. This bounds retained
record count, not bytes: path lengths and the active UI listing still contribute
to memory use. Navigating to a cached path displays that
snapshot immediately while `DirectoryLoader` revalidates it. The provisional
listing is navigation-only: cursor and direct directory navigation remain available,
while marks, file opening, sorting/filtering, external commands, drag/drop, and
filesystem mutations are blocked by a semantic main-command gate and the
corresponding pointer entry points. A successful real read replaces the cache
view and restores normal input; a failed revalidation leaves it visibly stale
and navigation-only. Same-directory explicit refreshes do not replay cache.

`internal/ui.BusyController` owns the per-window delayed busy overlay and the
matching `BusyKeyHandler` token. It blocks input immediately, delays visuals to
avoid flicker, rejects stale timer generations, and releases exactly its own
handler on every end path.

`FileManager` (`file_manager.go`) is the per-window UI coordinator. It owns the
Fyne window/widgets, key-handler stack and search overlay, window-local watcher
and icon service, jobs indicator, and viewer lifecycle. It delegates browsing
state to `browser.Model`, directory work to `browser.DirectoryLoader`, busy
input/visual state to `ui.BusyController`, and uses `ApplicationRuntime` for
app-wide services. Directory completion code remains here because applying a
result coordinates Fyne widgets, cursor restoration, history, focus, and the
window watcher.

Process integration and cross-window behavior:

- The VFS provider hooks in `internal/fileinfo` are installed once when the
  runtime is created. Opening another window registers a prompt target but
  does not replace the global cache/provider.
- Interactive SMB, archive-password, and job-conflict prompts are serialized.
  The broker selects an active open window when a request actually needs UI;
  queued jobs retain the application broker rather than their source
  `FileManager`.

Window shutdown:

- Closing the last FileManager window always opens the quit confirmation;
  when jobs are pending or running, the dialog requires an explicit
  `Quit Anyway` action.
- Programmatic destruction is idempotent. Before window-owned subscriptions
  and widgets are released, the active directory load is canceled and its
  generation is invalidated so an already queued completion cannot revive the
  watcher or refocus the closed window.
- Closing a window unregisters its prompt target. Later job conflicts are
  routed to another open window, or cancel conservatively when none remains.
- Each registered prompt target owns a cancellation context. Unregistering a
  window cancels an in-flight SMB, archive-password, or conflict prompt and
  releases the application prompt slot without waiting for a queued Fyne close
  callback; shutdown may discard queued UI functions.
- Each window closes its `IconService` before destroying widgets. Close stops
  its workers and batch notifier, drops callbacks, and makes late icon results
  inert; the callback also checks the window generation before refreshing.
- External commands and OS opener processes are started asynchronously, but a
  lightweight waiter goroutine always calls `Wait` so completed children do
  not remain unreaped.
- Cross-window enumeration uses registry insertion order. Destination choices
  and multi-window operations therefore remain stable instead of inheriting
  the nondeterministic iteration order of the former `sync.Map` registry.

Window placement:

- `Ctrl-N` creates a new `FileManager` beside the source window when the
  platform supports native placement.
- Windows uses `driver.NativeWindow` plus Win32 `HWND` APIs in
  `window_position_windows.go`.
- With `window.moveSourceOnNewWindow` enabled, if the source is the only
  existing, normal unsnapped File Manager and the two window widths fit its
  monitor work area, Windows may move the source by the minimum horizontal
  distance needed to make the pair fit. Multiple existing File Managers retain
  the non-moving fallback behavior.
- Optional Windows activation grouping keeps the active File Manager focused
  and raises visible, non-minimized sibling File Managers immediately behind it.
- Other platforms intentionally use the window manager's default placement via
  `window_position_other.go`.

Other platform-specific desktop integrations, including native shell context
menus and outbound file dragging, are summarized in `platform-behavior.md`.

## Package Boundaries

- `internal/browser`: synchronized, widget-free per-window browsing model plus
  portable directory loading, latest-request generation control, and the
  bounded in-memory directory snapshot cache.
- `internal/config`: read-only `config.json` schema/loading (`Manager`) plus
  `state.json` runtime state and its async persistence (`StateManager`).
- `internal/configscript`: optional Starlark overlay configuration and custom command registration.
- `internal/fileinfo`: path resolver, VFS abstraction, platform file openers,
  bounded preview loading, SMB support, icon service.
- `internal/watcher`: shared fswatcher-backed path monitor with polling
  fallback and run-generation lifecycle protection.
- `internal/jobs`: copy/move queue manager and background worker.
- `internal/keymanager`: stacked key handlers and modifier state. The main
  handler receives responsibility-specific ports through
  `MainScreenDependencies`; Starlark/custom commands see the separate,
  narrower `CommandFileManager` port.
- `internal/ui`: dialogs, wrappers, and visual widgets.

## Configuration Model

Source of truth: `internal/config/config.go` (`config.json`, read-only from
the app) and `internal/config/state.go` (`state.json`, runtime state).

User-facing `config.json` syntax and examples are documented in
`docs/configuration.md`. Optional Starlark configuration is documented in
`docs/starlark-configuration.md`.

Top-level config sections:

- `window`: `width`, `height`, `x`, `y`, `bringAllToFront`,
  `moveSourceOnNewWindow`
- `theme`: `dark`, `fontSize`, `fontName`, `fontPath`,
  `monospaceFontName`, `monospaceFontPath`, `colors`
- `debug`: `enabled`, `logDirectory`, `maxLogFiles`
- `ui`:
  - `showHiddenFiles`, `sort`, `itemSpacing`
  - `cursorStyle`
  - `cursorMemory` (`maxEntries` only; see Runtime State below)
  - `navigationHistory` (`maxEntries` only; see Runtime State below)
  - `fileFilter` (`maxEntries` only; see Runtime State below)
  - `directoryJumps`
  - `keyBindings`
  - `externalCommands`

Main-screen keyboard shortcuts are resolved through the key manager command
registry. Configured `keyBindings` map key specifications such as `C-N`,
`S-J`, `S-Q`, or `F2` to stable internal command IDs. `externalCommands` define the
commands shown from the main-screen external command menu. Runtime-state
maintenance tools are exposed through the `maintenance.show` command.

If `init.star` is present next to `config.json`, it is loaded after JSON and
before Fyne theme/window construction. Starlark can overlay all user-editable
configuration fields, append or replace list-style configuration, and register
`user.*` command IDs for key bindings. Since `config.json` is never written by
the app, there is no save-time transform to reconcile Starlark-owned fields
with JSON; the overlay only affects the running process.

Configured debug logging creates one `nmf-*.log` file per startup under the
configured log directory and prunes old matching logs. When enabled, the main
toolbar can dump KeyManager state and capture process-wide memory statistics
and a Go heap profile. See [Debug Logging](../configuration.md#debug-logging).

Operational notes:

- `Manager.Load` is the only operation on `config.json`; the app never saves
  to it.
- Interactive updates (cursor memory, navigation history, file filter, sort)
  go through `StateManager.ScheduleSave` against `state.json` instead. See
  "Runtime State (state.json)" below.

## Runtime State (state.json)

Frequently-changing runtime state that used to live in `config.json` —
remembered cursor positions, navigation history (including pinned History
Jump paths), file filter history plus the currently applied filter, and the
last-applied sort — is now owned by `internal/config/state.go`'s `State`
struct and persisted separately to `state.json`, managed by `StateManager`.
Full JSON shape and OS-specific paths are documented in
`docs/configuration.md`'s "Runtime State" section.

- Interactive mutations reset a five-second timer, capped at 30 seconds
  from the first pending change. The timer queues a snapshot on the Fyne
  call thread. Each capture starts a new window for subsequent changes.
  The manager serializes background writes by revision. `Flush` and `Close`
  capture any pending changes synchronously on the owner thread or after
  the event loop exits.
- Writes are atomic: `saveState` marshals to a temp file in the state
  directory, then renames it over `state.json`, so a crash mid-write cannot
  leave a corrupt file behind.
- One-time migration: `StateManager.Load` seeds `state.json` from legacy
  runtime keys in `config.json` only when `state.json` does not yet exist,
  then writes `state.json` so its existence marks the migration as done.
  `config.json` is never modified by this process; deleting `state.json`
  while old runtime keys remain in `config.json` re-runs the migration.
- Sort precedence: `State.EffectiveSort` returns `state.Sort` when a sort has
  been applied via the Sort dialog, otherwise falls back to `config.json`'s
  `ui.sort`. Navigation history keeps `lastUsed` and `useCount` runtime
  stats, sorts saved entries by zoxide-style frecency, and defaults to
  retaining 10000 paths; `navigationHistory.pinned` stores saved History Jump
  paths outside that pruning limit.

## Architecture Invariants

- `main.go` remains process-entry focused; app-wide orchestration belongs to
  `ApplicationRuntime`, browsing data belongs to `internal/browser.Model`, and
  Fyne coordination belongs to `FileManager` and its split modules.
- UI code must not retain or mutate browser-model collections. Use model
  operations for writes and value snapshots for rendering or background work.
- Model locking covers one API call at a time. Prefer compound model methods
  whenever a read/modify/write sequence must remain atomic.
- Background directory work must return a `DirectoryLoadResult`; only the
  active loader generation may apply it on the Fyne thread.
- Do not grow a catch-all keymanager-facing FileManager interface. Add a method
  to the smallest existing main-screen port, or create a separate consumer
  port when command-context and UI-handler needs differ.
- New cross-cutting behavior must be documented under `docs/architecture/` in the same change.
