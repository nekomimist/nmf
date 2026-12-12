# Repository Guidelines

nmf is a cross-platform keyboard-driven GUI file manager built with Go + Fyne
(VFS with local/SMB/archive support, background jobs, and multi-window support).
Go and module versions are declared in `go.mod`.

## Project Structure & Module Organization
- Root: `main.go` (startup/flag handling), `go.mod`, and split `*_ui.go` /
  runtime files for `FileManager` behavior.
- Key packages under `internal/`:
  - `config/` manages read-only application configuration and persisted runtime state.
  - `configscript/` provides optional Starlark configuration and user commands.
  - `fileinfo/` provides portable path, VFS, file metadata, platform opener, and icon services.
  - `ui/` contains widgets and dialogs. Its input wrappers include `key_sink.go` (a focusable wrapper that forwards key events to `KeyManager` and captures Tab) and `tab_entry.go` (an `Entry` that accepts Tab to suppress default focus traversal).
  - `watcher/` monitors directory changes and manages watcher lifecycle.
  - `jobs/` manages the copy/move/delete queue and background workers.
  - `keymanager/` owns the keyboard event stack and handlers.
  - See [the architecture overview](docs/architecture/overview.md) for `browser`, support packages, package boundaries, and runtime ownership.
- Build outputs are written under `dist/` by the Makefile.

## Build, Test, and Development Commands
- Development shell: `.envrc` contains comments only and does not activate direnv or Nix. Run native Go/Fyne commands from the host shell; use `nix develop` explicitly when a pinned Flake environment is needed.
- On Windows, use `./scripts/dev-windows.ps1 build`, `run`, `test`, or `vet` with Windows Go and Zig on `PATH`. The development build is `dist/nmf-dev.exe`; the script scopes cgo and Windows cache settings to its invocation. For targeted tests, pass `-Arguments @('./internal/config')`; see `docs/testing.md`. Keep race checks on Linux for now.
- For opt-in native GUI smoke tests on Windows x64 with MXC support, use `./scripts/test-gui-windows.ps1`. It runs keyboard assertions and captures the Fyne canvas in a separate IsolationSession, retaining artifacts under `.cache/gui-windows/runs/`; see `docs/testing.md` for prerequisites and cleanup recovery. Ordinary builds do not include its capture bridge.
- Run app from the native host environment: `go run -tags migrated_fynedo .` (flags: `-d` for debug, `-path /some/dir`).
- On Linux, build the native binary with `make build` or `make build-linux` (outputs `dist/nmf`). The Makefile rejects `NMF_NIX_DEV_SHELL=1` for this target so WSLg can use the host GL/EGL libraries.
- Build Windows amd64 from Linux with `make build-windows` (outputs `dist/nmf.exe`) or Windows arm64 with `make build-windows-arm64` (outputs `dist/nmf-arm64.exe`). These targets enter the pinned Nix shell automatically when invoked outside it.
- For Go changes, run targeted tests for affected packages, such as `go test -tags migrated_fynedo ./internal/config`. Use `make test` when several internal packages are affected, and `make test-all` for cross-package or repository-wide changes. Use `make test-race` for concurrency-sensitive changes.
- Lint/vet affected packages with `go vet -tags migrated_fynedo ./path/to/affected/package`; use `go vet -tags migrated_fynedo ./...` for cross-package changes. Format only changed Go files, replacing the placeholders with actual paths: `gofmt -s -w path/to/changed.go path/to/another_changed.go`.
- Docs-only changes generally need reference/link review and `git diff --check`; do not run Go tests automatically for them.
- Modules: `go mod tidy` after dependency changes.
- Optional packaging: use `fyne package` directly when needed; the Makefile's Windows target already invokes it.

## Coding Style & Naming Conventions
- Language: Go; follow standard Go style (tabs; 1TBS braces via `gofmt`).
- Files: lower_snake_case (e.g., `tree_dialog.go`).
- Names: exported `CamelCase`, unexported `camelCase`; constants `MixedCase` in Go style.
- Errors: return wrapped errors; use `internal/errors` types where appropriate.
- Packages: keep UI elements in `internal/ui`, OS/path logic in `internal/fileinfo`, configuration in `internal/config`.
- Platform-specific files may use either `platform_*.go` or `*_windows.go` / `*_unix.go` with build tags, as appropriate.

## Testing Guidelines
- Framework: Go `testing` with table‑driven tests where practical.
- Location: `*_test.go` alongside sources (e.g., `internal/config/config_test.go`).
- Include edge cases, including platform-specific behavior in `platform_*.go`,
  `*_windows.go`, and `*_unix.go`.
- Aim for meaningful coverage of config merge, path handling, and file status rendering.

### Fyne upgrades

Before accepting a Fyne upgrade, compare memory use on the pinned and
candidate versions. Fyne v2.8.4 retained repeated parses of the same fonts
when dialogs used scoped themes, even when the regular tests passed.

1. Run each version in a fresh process with the same nmf code, files, and
   large custom CJK fonts for both UI and monospace text. Enable `-d` and
   follow the [heap profiling instructions](docs/configuration.md#debug-logging).
2. In each process, run three rounds. Open the viewer, switch through
   at least ten images with `Shift+Down`, then move to a text file and
   visit the Text, Markdown, and Hex tabs. Close the viewer and click
   the toolbar gear after each round to capture the heap after GC.
3. Compare the increase in post-GC heap from the first to the third round
   across versions. For each run, inspect the two manual profiles with
   `go tool pprof -top -cum -inuse_space -base first.pprof third.pprof`.
   Check for retained allocations under `font.ParseTTF`. Record the results
   and defer the upgrade if it causes abnormal growth.

## Commit & Pull Request Guidelines
- Commits: concise imperative subject (≤72 chars). Conventional Commits type prefixes such as `fix:` and `refactor:` are accepted.
- PRs: include summary, rationale, before/after notes for UI, and reproduction/test steps. Link issues when available; add screenshots/GIFs for visual changes.

## Versioning & Releases
- Use Semantic Versioning; `VERSION` is the application version source of truth.
- Add user-visible improvements, features, fixes, and behavior changes to the root `CHANGELOG.md` under `Unreleased`; mark incompatible changes with `**Breaking:**` and migration advice. Keep entries in English and user-focused. Internal-only changes do not need entries.
- Follow [the release guide](docs/releasing.md) for version bumps, dated changelog entries, `vVERSION` tags, and Windows x64/ARM64 ZIP releases. Include `LICENSE`, `THIRD_PARTY_LICENSES.txt`, and collected dependency notices in every release archive.

## Configuration Tips
- Config file: OS‑specific path ending in `config.json` (XDG/AppData conventions). Use `internal/config.Manager` to load it; it is read-only from the app (never saved back to).
- Runtime state (cursor memory, navigation history, file filter history, last-applied sort) lives in a separate `state.json`, managed by `internal/config.StateManager`; see "Runtime State" in `docs/configuration.md`.
- For isolated test/screenshot runs, pass `-profile DIR` (or `-config-dir`/`-state-dir` for finer control) to redirect `config.json`, `init.star`, the default debug-log directory, and `state.json`; explicit log-path overrides still apply; see "Data Directory Overrides" in `docs/configuration.md`.
- Debugging: run `go run -tags migrated_fynedo . -d` or `./dist/nmf -d` after `make build` to enable verbose logs via `debugPrint`.
- Config schema source of truth: `internal/config/config.go`.
- Default main-screen key bindings: `defaultMainScreenBindings()` in
  `internal/keymanager/mainscreen_handler.go`; binding syntax in
  `docs/configuration.md`; dialog key handling in `docs/architecture/ui-input.md`.
- Durable architecture details live under `docs/architecture/`.

## Debug Logging Guidelines
- Use `debugPrint` for debug-only logs and keep messages short enough to scan in a stream.
- Start every `debugPrint` message with a source prefix, e.g. `FileManager:`, `KeyManager:`, `SortDialog:`, `DirectoryWatcher:`, `Config:`, or existing package prefixes such as `jobs:`.
- For high-frequency keyboard logs, prefer compact `key=value` details such as `KeyManager: KeyDown MainScreen handled=false mod=false` instead of prose.
- Do not duplicate the global `DEBUG:` prefix; `debugPrint` adds it centrally.

## Architecture References
- Runtime/module overview: `docs/architecture/overview.md`.
- VFS/SMB and file opening behavior: `docs/architecture/vfs-smb.md`.
- Watcher and jobs lifecycle contracts: `docs/architecture/watcher-jobs.md`.
- Keyboard/focus interaction model: `docs/architecture/ui-input.md`.
- Remaining lower-priority work: `docs/todo.md`.

## Quick Guardrails
- Route browser/UI/tree/watcher directory listing and metadata reads through `internal/fileinfo` portable APIs. Backend implementations such as the local jobs backend may use native `os` operations; see `docs/architecture/vfs-smb.md`.
- Use `internal/fileinfo/path_resolve.go` helpers for canonical display/state paths and path resolution; use `NormalizeInputPath` in `internal/fileinfo/resolver.go` when converting input to a provider-native navigation path.
- For keyboard-driven dialogs, keep the token returned by `PushHandler`, remove that entry with `RemoveHandler(token)` on every close path, and retain focus on `ui.KeySink`.
- Always release lifecycle hooks on close (jobs unsubscribe, watcher stop, dialog handler removal).
- Match each key binding on exactly one activation path (typed-key vs rune), and route popup dismissal, including outside taps, through `Dismiss()` (details: `docs/architecture/ui-input.md`).
- When a wrapper embeds an already-extended widget, build the embedded part unextended so the wrapper claims the widget impl slot (e.g. `newLineEditEntryForEmbedding`); otherwise scoped theme overrides silently miss.

## Documentation

- Write repository documentation in English.
