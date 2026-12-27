# Changelog

## Unreleased

## 0.3.5 - 2026-12-27

- Search Japanese names with DDSKK-style AZIK by setting `ui.search.romajiTable`
  to `"azik"` in `config.json` or calling `nmf.search(romaji_table = "azik")`
  in `init.star`. Standard romaji remains the default.

## 0.3.4 - 2026-12-23

- Reduce writes to `state.json` by saving five seconds after the last change
  or every 30 seconds during continuous updates. NMF still saves pending
  changes on exit.

## 0.3.3 - 2026-12-12

- Revert Fyne from v2.8.4 to v2.8.3 because repeatedly opening the viewer
  and other dialogs could keep multiple copies of the same font in memory.
  This was especially noticeable with large custom fonts.
- Reduce memory growth when switching files in the viewer, changing window
  focus, opening command menus, and updating status messages.

## 0.3.2 - 2026-12-09

- Improve handling of malformed BMP, TIFF, WebP, JPEG XL, RAR, and 7z files.
  Previewing an animated JPEG XL image now decodes only its first frame.
- Fix Markdown previews that could crash on fenced code blocks with tabs.
- Keep accented Latin letters one cell wide in text and Markdown previews
  under East Asian locales. Release cached font faces when dialogs close.
- Prevent a malformed directory listing from crashing the Linux SMB client.
- Fix file filters that combine brace alternatives and character classes.
- Starlark now counts execution steps at calls and loop back edges. Scripts
  near the step limit may stop at a different point.

## 0.3.1 - 2026-12-06

- Preserve the color of command menu shortcuts when dimming translucent text.
- Hide paths on unassigned Windows drive letters in History Jump and the
  Copy, Move, Extract, and Compare destination lists. Saved and pinned paths
  reappear when the drive letter returns.
- Refreshing a deleted folder opens its nearest available parent. If a Windows
  drive has disappeared, the window clears the old listing and keeps the path
  ready to retry after reconnection while keeping navigation dialogs (History
  Jump, Edit Path, Directory Tree, and Directory Jump) available.
- Fix semi-transparent custom theme colors (such as added/modified/deleted file
  highlights, marked-row selection tint, configured `[r, g, b, a]` color
  overrides, and alpha-dimmed cursors) washing out into shifted hues by storing
  them as non-premultiplied `NRGBA` values instead of premultiplied `RGBA`.
- Dragging an unmarked file out of NMF now clears existing marks in that window,
  moves the cursor to the dragged item, and drags only that item. Dragging a
  marked item continues to drag all marked items in the window while moving the
  cursor to the dragged item.

## 0.3.0 - 2026-12-01

- Refresh the main file-manager window to match the updated dialog styling while
  preserving file-list density: paint row selection and status tints behind
  text, align size and timestamp columns with muted metadata styling, and
  harmonize default file-list colors with the light and dark palettes.
- Separate the main header (toolbar and clickable inset path bar with
  leaf-preserving elision and SMB/archive badges) and footer status bar (with
  highlighted mark counts, active filter badge, clickable sort chip, accented
  notices, and error-bordered stale cache badges).
- Style the Jobs button by state (flat when idle, primary when active, danger
  when failures are unacknowledged), mark the active window header with a thin
  accent line, present the busy overlay in a compact centered card, and slim
  the open-destination window highlight frame.
- Update the README screenshots to show copying between two windows in dark
  theme and the filtered file list and image viewer in light theme.

## 0.2.1 - 2026-11-25

- Fix memory growth from font caching when dialogs are opened repeatedly.
- Return unused Go heap memory to the operating system after NMF has been in
  the background for a minute without active file jobs and memory use is high.

## 0.2.0 - 2026-11-24

- Refresh dialog and popup styling across light and dark themes with updated
  surface and separator colors, compact control padding (keeping main file-list
  density unchanged), single-line headers, rounded inset lists, and
  right-aligned action buttons.
- Style the permanent-delete confirmation button as a destructive action that
  stays disabled until `DELETE` is entered.
- Streamline the built-in file viewer header, underline tabs, and flat toolbar
  controls; combine search and sort/preview bars in history, compare, and
  filter dialogs; render Directory Jump shortcuts as keycap badges; and replace
  the inverted incremental-search bar with a focused accent-bordered bar that
  highlights zero-match queries.

## 0.1.9 - 2026-11-22

- Repeatedly opening the copy or move dialog uses less memory with a long
  destination history.

## 0.1.8 - 2026-11-22

- Cursor memory keeps the position just saved when directories share a
  last-used timestamp and the history is full.

- Debug mode saves a baseline Go heap profile at startup. Click the debug
  toolbar action to log memory usage and capture another profile for comparison.

- The image viewer releases decoded images for garbage collection when you
  close the viewer or switch files, even if the window stays idle.

## 0.1.7 - 2026-11-21

- Jobs shows the full paths of successfully deleted or trashed items, even
  when a batch fails or is canceled. Successful renames appear in Jobs history
  with both the original and new full paths.
- Compare Directories can mark subdirectories missing from the destination.
  The dialog also opens when the current directory has no files.
- Create Directory and Create Text File remember their last 20 names across
  restarts. Use Up/Down or Ctrl+P/Ctrl+N to recall a name.

## 0.1.6 - 2026-11-20

- Hidden files remain visible by default. **Breaking:** an explicit
  `ui.showHiddenFiles: false` now hides dotfiles and entries with the Windows
  hidden attribute. Remove that setting or set it to `true` to keep them visible.
- Copy, move, rename and delete preserve the exact selected filename, including
  trailing whitespace. Renaming a conflict now checks the new destination's
  type and modification time before applying an overwrite decision.
- Copy and extraction populate read-only directories before applying their
  final permissions and timestamps. Directory comparison reports unreadable
  entries and partial read failures.
- Keep password keystrokes out of debug logs, and omit credential-bearing SMB
  addresses from path entry, configured directory jumps and startup errors.
- Opening files and checking selections for extraction keep the window
  responsive. Remote archive detection reads at most 64 KiB. Archives with
  unusual extensions support navigation and parent jumps.
- Canceling a preview or transfer interrupts direct SMB I/O. An interrupted
  SMB replacement attempts to restore the previous destination and reports the
  backup location if recovery fails.
- Directory watches catch changes made during navigation and converge after
  event bursts. Creating or renaming an entry respects the active listing
  order and filter. Each window restores and toggles its own filter.
- Collecting marked files for a drag, restoring the cursor after a refresh and
  updating the Jobs window scale better with large listings. Moving a directory also updates
  pinned and historical descendants across local and SMB paths.
- Long text lines and hex previews render the visible range on demand.
  BOM-marked UTF-16 text opens in the Text pane, and backward search wraps
  correctly from the first match. Tree navigation and filtering long lists of
  destinations also reuse previously computed rows.

## 0.1.5 - 2026-11-17

- Show effective key bindings for Main, Line Edit, and File Viewer with F1,
  including command descriptions and default/custom assignments. Close help
  to resume the previous input or preview.
- Scroll wrapped Text, Markdown, and Hex previews by displayed rows, including
  within long lines, and limit paging to one row in a one-row viewport.
- Reveal search matches in wrapped lines even when they occur beyond the first
  screen of the line.

## 0.1.4 - 2026-11-15

- Switch destination lists in Copy, Move, Extract, and Compare Directories
  between Frecency and Last Access order using the order radio or Ctrl+R.
- Serialize RGBA theme colors as JSON arrays instead of Base64 strings so they
  retain their values when encoded and decoded.

## 0.1.3 - 2026-10-27

- Show the total size of marked files after the status bar's mark count when
  entries are marked, counting directories as zero bytes.

## 0.1.2 - 2026-09-27

- Show Starlark command errors in a dismissible dialog with the source location,
  call history, and a Copy details action, even when debug logging is disabled.

## 0.1.1 - 2026-09-22

- Install and update Windows x64 and ARM64 builds through the
  [nekomimist Scoop bucket](https://github.com/nekomimist/scoop-bucket).
- Refresh the file list immediately after changing sort order, including from
  Starlark menus, when the cursor stays on `..` or another unchanged row.

## 0.1.0 - 2026-09-18

- Establish the first Semantic Versioning release, with the existing keyboard-driven
  file manager, local/SMB/archive browsing, background file operations, and
  multi-window support.
- Rename the main window from "File Manager" to "Nekomimist Filer".
  **Breaking:** update window-title matching in personal automation scripts.
- Provide Windows x64 and ARM64 ZIP downloads with license documents on GitHub
  Releases.
