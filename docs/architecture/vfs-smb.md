# VFS and SMB Architecture

## Goals and Non-Goals

Goals:

- Windows: handle `\\server\share\path` and `smb://server/share/path`
  through native UNC access, with credential retry on access failures.
- Linux: treat `smb://server/share/path` and `//server/share/path` as SMB;
  prefer existing CIFS/SMB mounts, otherwise use the direct SMB provider.
- Keep UI, history, watcher, tree dialog, file opening, and jobs code stable
  through the resolver/VFS boundary.

Non-goals:

- Network browsing and share enumeration.
- Kernel filesystem notifications for SMB; remote paths use polling.
- Full direct-SMB provider parity on non-Linux until the platform support
  policy is decided.

## Path Model

Two forms are used throughout the app:

- Display/canonical path:
  - Local: absolute filesystem path
  - SMB: canonical `smb://host/share/...`; host names are lower-cased, and
    WSL's `wsl$` host alias is normalized to `wsl.localhost`
  - Archive: `outer.zip!/inner/path`
- Native/provider path:
  - OS/provider-specific path used for I/O (`Parsed.Native`)
  - Archive: path inside the archive, rooted at `.`

Resolver entrypoints:

- `ResolvePathDisplay`: normalize user input for UI/display.
- `CanonicalDisplayPath`: normalize user input for display/history without
  requiring accessibility.
- `ResolveDirectoryPath`: normalize + require directory semantics (SMB allowed without stat check).
- `ResolveAccessibleDirectoryPath`: normalize + require accessible/stat'able directory.
- `ResolveRead`: select provider and return parsed/native path.

SMB host, share, and path components reject `.` and `..`. When a Linux SMB
share is already mounted, the resolved native path is also checked with a
relative-path containment test so it cannot escape the matched mount root.

Path input and history use canonical display paths. SMB URL credentials can be
parsed from path-entry navigation and used to seed the in-memory credential
cache before provider access.

Archive paths are read-only. The root display path for an archive is
`archive-file!/`; nested archive navigation is intentionally unsupported.
Virtual-path parsing recognizes archive filenames and common ZIP-based
application extensions, including Office/OpenDocument files, JAR, APK, and
EPUB. It does not perform I/O, so history and remote paths remain parseable
while unavailable. Opening probes at most 64 KiB of the source stream on a cancellable worker.
If the contents identify an archive with an unusual suffix, nmf represents it as
`nmf-archive:<percent-escaped outer path>!/inner/path`. The explicit prefix
keeps its entries accessible from offline history without ambiguity. A direct
SMB archive is staged in full when the listing or extraction opens it.
Ordinary `bang!/` directory components are skipped when locating the archive
boundary; this guard must not reject recognized ZIP-container filenames.
ZIP entry names without the UTF-8 flag use the configured fallback charset
(`ui.archive.zipNameEncoding`, default `shift_jis`); valid UTF-8 names are kept
as UTF-8 even when the flag is absent.
Password-protected 7z/RAR archives prompt for a password and cache it in memory
for the current session only after an entry's data can actually be decrypted;
header-only validation is not sufficient. Password-protected ZIP archives are
not supported by the current archive backend.

## Provider Selection Rules

### Windows

- UNC (`\\server\\share\\...`) and `smb://...` are resolved to local/UNC access.
- Provider is `local` (`LocalFS`), not direct SMB provider.
- On access errors for UNC, portable read path may trigger a temporary SMB connection retry.

### Linux

For `smb://...` or `//host/share/...`:

1. If a matching CIFS mount exists, use `LocalFS` with mount path.
2. Otherwise, use direct SMB provider (`newSMBProvider`).

Current implementation detail:

- Direct SMB provider is implemented on Linux (`smbfs_linux.go`).
- Windows uses the native UNC branch described above.
- Other platforms return an explicit unsupported error for direct SMB. They do
  not fall back to `LocalFS`, because an SMB-relative path such as `/etc` must
  never be interpreted as a local absolute path.

## Credentials Flow

Credential and archive-password caches are application-scoped. They are
installed once by `ApplicationRuntime`; creating a second FileManager window
only registers that window as an interactive prompt target. The prompt broker
selects an active open window at request time and serializes prompts, so a new
window cannot redirect the global provider permanently to itself.

Credential lookup order for SMB:

1. in-memory cache
2. OS keyring store (if available)
3. interactive provider prompt

Wiring is installed in `NewFileManager`:

- `SetCredentialsProvider(NewCachedCredentialsProvider(...))`
- `SetSecretStore(...)` when keyring backend is available

## VFS Usage Rules

- A `VFS` returned by `ResolveRead`/`ResolveReadContext` may own resources.
  Callers that do not return the VFS must `defer fileinfo.CloseVFS(vfs)` after
  a successful resolve. `OpenPortable` transfers that responsibility to its
  returned reader and closes both the file and VFS from `Close`.
- In particular, resolving an entry inside a remote archive downloads a
  temporary local archive source. `ArchiveVFS.Close` removes it idempotently;
  parse-only, stat, list, preview, compare, watcher, and job path resolution
  paths must not abandon that VFS.

Implemented VFS providers expose:

- `ReadDir(path string) ([]os.DirEntry, error)`
- `Stat(path string) (os.FileInfo, error)`
- `Open(path string) (io.ReadCloser, error)`
- `Join(elem ...string) string`
- `Base(path string) string`
- `Capabilities() Capabilities`

- Directory listing/metadata should go through portable APIs:
  - `ReadDirPortable`
  - `StatPortable`
- Path joining/parent/base for display paths should use `internal/fileinfo/pathutil.go` helpers:
  - `JoinPath`, `ParentPath`, `BaseName`
- Avoid raw `filepath.Join` for `smb://` display paths.
- Directory tree dialogs should also use the portable read/stat APIs.
- Directory watcher uses shared fswatcher-backed path sources for watchable
  local paths, then portable listing to refresh snapshots after events. Watcher
  registration failures fall back to polling.
- Direct SMB/archive providers currently report `Watch: false`, so main-window
  directory watching is not started for those paths.

## File Opening Behavior

Main-list `Return` uses the `open` command. It enters directories directly.
For files, a window-owned worker probes for an archive, resolves a shortcut
when applicable, or calls `fileinfo.OpenWithDefaultAppContext`. Extract uses
the same cancellable worker to probe the captured selection before showing
destination choices.
On Windows, `.lnk` shortcut files are resolved before default-app delegation:
shortcuts to directories enter the target directory, and shortcuts to files
enter the target file's parent directory. Shortcut COM reads and target
accessibility checks run on a background worker behind the main busy guard;
Escape logically cancels the operation and late operating-system results are
discarded. A shortcut that cannot be parsed is still delegated to Windows on
that worker, while an inaccessible parsed target is reported directly instead
of invoking the same unreachable target again through `ShellExecuteW`.

Main-list `Shift+Return` uses `open.defaultApp`. It enters directories but
delegates files directly to `fileinfo.OpenWithDefaultAppContext`, so archive-like
application formats such as `.xlsx` can be launched with the OS-associated app.

- Windows: uses `ShellExecuteW("open")`; `smb://` is converted to UNC first.
- Unix-like: prefers local mount path when available, then tries openers in order:
  - `xdg-open`
  - `gio open`
  - `gvfs-open`
  - `gnome-open`
  - `kde-open`
- Archive entries: extract the selected file to an `nmf-archive-open-*`
  temporary directory, then delegate to the same platform opener.

When `Return` is pressed on a supported archive file, the UI navigates to
`archive-file!/` instead of launching the archive externally.

## Built-in Preview Viewer

Main-list `V` opens the selected file with the internal viewer instead of the
platform default application.

- Reads go through `ResolveRead` and the selected provider's `VFS.Open`, so
  local, mounted/direct SMB, and archive entry previews share the same path
  model.
- Text and hex previews retain only the first 1 MiB and report truncation in
  the dialog status. Recognized images continue decoding from the same VFS
  stream without retaining the compressed file in memory; closing or replacing
  a viewer load cancels the read on a best-effort basis.
- Text decoding uses `github.com/gogs/chardet` for non-empty preview data,
  converts the detected charset to valid UTF-8, and displays replacement text
  if detection or conversion fails.
- Text and Markdown tabs operate on decoded text; the hex tab operates on the
  original bytes that were read.
- PNG, JPEG, WebP, GIF, BMP, and TIFF are recognized from their contents rather
  than their filename. A recognized image opens with Image and Hex panes only;
  animated formats show their decoded static frame.
- Image decoding is limited to 64 megapixels and 32,768 pixels per edge. A
  corrupt or oversized recognized image falls back to a Hex-only viewer and
  reports the reason in the status line.

## Jobs and SMB Execution Paths

`internal/jobs` resolves each source/destination into an execution backend:

- local backend: standard `os`/`filepath` operations
- SMB backend: provider-native operations (`SMBPathOps`), with per-job session reuse by share root
- archive backend: read-only `ArchiveVFS` source operations

Constraints:

- If direct SMB provider capability is unavailable for a path that resolves to SMB backend, job execution fails with an explicit backend error.
- Platform parity for direct SMB backend remains a low-priority follow-up item (see `docs/todo.md`).
- Archive paths can be copy sources. Archive destinations, move, rename, and
  delete are rejected because archive mutation is out of scope.
- Interactive rename and create operations use provider/OS no-replace
  primitives at the mutation point. The earlier `Stat` is only for a readable
  error; it is not the safety boundary. Linux uses
  `renameat2(RENAME_NOREPLACE)`, macOS uses `renamex_np(RENAME_EXCL)`, Windows
  uses `MoveFileW` without replace, SMB rename sends `ReplaceIfExists=0`, text
  creation uses `O_EXCL`, and directory creation uses single-level `Mkdir`
  rather than `MkdirAll`.
- The pinned `go-smb2` revision `9183ba99b24b` includes bounds checks for
  directory listings and truncated packets. The next upstream merge changes
  `Share.Rename` to replace existing files. Any upgrade past that merge must
  preserve no-replace behavior for interactive renames and transfer jobs.
  See [upstream PR #92](https://github.com/hirochachacha/go-smb2/pull/92).
- Flagged rename is not implemented by every filesystem. 9p/drvfs (WSL's
  `/mnt/<drive>` and its UNC mounts), vfat, exfat and several network mounts
  answer `EINVAL`, old kernels answer `ENOSYS`, and macOS answers `ENOTSUP` off
  APFS. Rejecting those would make rename impossible on the Windows drives and
  shares Linux users browse, so `renameNativeSameDir` degrades to a plain
  rename guarded by an immediate `Lstat`. On those filesystems only, the
  safety boundary is that check rather than the kernel, which is the guarantee
  this package offered before flagged rename was introduced.
- A case-only rename on a case-insensitive filesystem surfaces as `EEXIST`
  from the flagged syscall, because the destination resolves to the source
  itself. `RenamePortable` has already proven that with `sameNativeFile`, so
  that specific `EEXIST` takes the same degraded path; every other `EEXIST` is
  reported as a real conflict.

Delete behavior:

- Permanent delete uses the same execution backend model as copy/move.
- Provider-native SMB not-found statuses are normalized by
  `fileinfo.IsNotExist`; create, rename, and conflict checks therefore treat a
  missing direct-SMB target like `fs.ErrNotExist` instead of aborting early.
- Trash delete uses OS trash/recycle APIs for local-provider paths.
- Direct SMB trash is unsupported; users must use explicit permanent delete for
  direct SMB paths.

## Transfer destination safety

Jobs create unique temporary files exclusively beside their destinations. A
non-overwrite transfer also refuses replacement when it publishes its output,
so a file created after the conflict check is preserved. Native filesystems
without no-replace rename use exclusive creation and copying as a fallback;
the final file can be visible while that fallback completes.

SMB replacement preserves the previous destination under a unique backup name
until publication succeeds. If publication fails, jobs restore the backup; if
restoration also fails, the error identifies the retained backup. This sequence
is not atomic, so an interruption may leave a `.nmf-*.backup` file. Symlink
replacement also creates its new link before replacing the previous destination.

Local archive extraction uses `os.Root` to confine reads and writes to the
opened extraction directory, including when an intermediate path changes to a
symlink during extraction. Windows UNC paths handled by the local provider use
this same boundary. Direct SMB extraction checks existing parent components
for links and creates missing parents individually. Its path-based provider
API cannot make a concurrent remote directory replacement atomic; this is a
remaining backend limitation.
