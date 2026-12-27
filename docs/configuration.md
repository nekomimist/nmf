# Configuration

NMF loads `config.json` from the OS-specific app config directory:

- Linux/Unix: `$XDG_CONFIG_HOME/nekomimist/nmf/config.json`, or
  `~/.config/nekomimist/nmf/config.json`
- macOS: `~/Library/Application Support/nekomimist/nmf/config.json`
- Windows: `%APPDATA%\nekomimist\nmf\config.json`

The schema source of truth is `internal/config/config.go`. Missing fields use
defaults. `config.json` is read-only from the app's point of view: NMF never
writes to it. Frequently-changing runtime state (remembered cursor positions,
navigation history, file filter history, and the last-applied sort) instead
lives in a separate `state.json`; see [Runtime State](#runtime-state) below.

Unknown object fields and invalid bounded/enum values are startup errors rather
than silently ignored settings. This includes non-positive window sizes and
entry limits, negative spacing/scroll margins/viewer sizes/cursor thickness,
and unsupported sort, viewer-pane, romaji-table, or cursor-style values. Known legacy
runtime-state fields remain accepted until their one-time migration to
`state.json` completes.
Only a missing `config.json` selects defaults; permission and other read errors
are reported.

After `config.json` is loaded, NMF also loads an optional `init.star` from the
same directory. Starlark settings overlay JSON for the current run and can define
custom commands for key bindings. See `docs/starlark-configuration.md`.

## Data Directory Overrides

Three CLI flags redirect where NMF reads and writes its user-data files, for
running an isolated profile (useful for screenshots and GUI verification runs
that must not touch real settings):

- `-profile DIR` — `config.json`, `init.star`, the default debug-log
  directory, and `state.json` all live under `DIR`.
  Example: `nmf -profile ~/nmf-test-profile`
- `-config-dir DIR` — overrides only the config directory (`config.json`,
  `init.star`, and the default debug-log directory).
  Example: `nmf -config-dir /tmp/nmf-config`
- `-state-dir DIR` — overrides only the state directory (`state.json`).
  Example: `nmf -state-dir /tmp/nmf-state`

`-config-dir` and `-state-dir` each take precedence over `-profile` for their
own piece, so `-profile DIR -config-dir OTHER` puts `config.json` under
`OTHER` while `state.json` still lands under `DIR`. With none of these flags
set, NMF uses the OS-default locations described above.

Since `init.star` and the default debug-log directory (see
[Debug Logging](#debug-logging) below) both derive from the config path, they
automatically follow `-profile`/`-config-dir` too. Target directories are
created on demand, and a missing `config.json` under the overridden path
simply means NMF starts with built-in defaults, same as the non-overridden
case.

**Caveat:** using `-state-dir` alone is not full isolation. `state.json`'s
first-run migration reads legacy runtime-state keys out of `config.json` at
the *real*, non-overridden config path (`config.json` is never written to, so
this is read-only), which means a fresh `state.json` under `-state-dir` can
still be seeded from your real config's legacy data. Use `-profile` when you
need a config path and a state path that are both isolated from the real
ones.

Not redirected by any of these flags: archive-open temp files (the system
temp directory), SMB credentials cached in the OS keyring (service
`nmf.smb`), and Fyne's own internal app storage.

## Example

```json
{
  "window": {
    "width": 1000,
    "height": 720,
    "x": 100,
    "y": 80,
    "bringAllToFront": false,
    "moveSourceOnNewWindow": false
  },
  "startup": {
    "directory": "~/projects"
  },
  "theme": {
    "dark": true,
    "fontSize": 14,
    "fontName": "Noto Sans CJK JP",
    "fontPath": "",
    "monospaceFontName": "UDEV Gothic",
    "monospaceFontPath": "",
    "colors": {
      "cursor": {
        "dark": "foreground",
        "light": [0, 0, 0, 255]
      },
      "selectionBackground": "selection"
    }
  },
  "debug": {
    "enabled": false,
    "logDirectory": "",
    "maxLogFiles": 10
  },
  "ui": {
    "showHiddenFiles": true,
    "sort": {
      "sortBy": "name",
      "sortOrder": "asc",
      "directoriesFirst": true
    },
    "itemSpacing": 4,
    "scrollMargin": 3,
    "copy": {
      "preserveTimestamps": false
    },
    "viewer": {
      "maxWidth": 0,
      "maxHeight": 0,
      "defaultPane": "auto",
      "defaultWrap": false
    },
    "archive": {
      "zipNameEncoding": "shift_jis"
    },
    "ime": {
      "enabled": true
    },
    "search": {
      "romajiTable": "default"
    },
    "cursorStyle": {
      "type": "underline",
      "thickness": 2
    },
    "directoryJumps": {
      "entries": [
        { "shortcut": "p", "directory": "~/projects" },
        { "shortcut": "d", "directory": "~/Downloads" }
      ]
    },
    "keyBindings": [
      { "key": "C-N", "command": "window.new" },
      { "key": "A-X", "command": "externalCommand.menu" }
    ],
    "externalCommands": [
      {
        "name": "Open in Vim",
        "extensions": ["go", "md"],
        "command": "vim",
        "args": ["{file}"],
        "cwd": "{dir}"
      }
    ]
  }
}
```

## Sections

`window`

- `width`, `height`: initial window size in pixels.
- `x`, `y`: optional initial window position. On Windows, NMF requests this
  position before displaying the first window, then clamps its final outer
  bounds into the nearest monitor's work area if monitor layout changes would
  otherwise put it off-screen. Other platforms currently ignore these fields.
- `bringAllToFront`: Windows-only opt-in. When `true`, activating a File Manager
  brings its other visible, non-minimized File Manager windows directly behind
  it. The active window keeps focus; minimized windows and the Jobs window are
  unchanged. The default is `false` while this behavior is being evaluated.
- `moveSourceOnNewWindow`: Windows-only opt-in. When `true` and `window.new`
  cannot place a new window directly beside the sole existing File Manager, NMF
  may move that source window horizontally by the minimum distance needed to
  fit the pair. Maximized, minimized, and snapped source windows are not moved.
  The default is `false` while this behavior is being evaluated.

`startup`

- `directory`: starting directory used when no `-path` flag or positional path
  argument is supplied. Command-line paths always take precedence.

`theme`

- `dark`: `true` for dark theme, `false` for light theme.
- `fontSize`: base text size. `0` keeps the default.
- `fontName`: preferred system font name. Empty uses the built-in fallback list.
- `fontPath`: explicit font file path. Empty disables explicit file loading.
- `monospaceFontName`: preferred system font name for file/path style text.
  Empty or `"auto"` uses the built-in monospace fallback list, which prefers
  CJK-capable fixed-pitch faces and ends at Fyne's embedded DejaVu Sans Mono.
  A configured name that cannot be found now falls back to that list too,
  instead of degrading to the proportional UI font. (Previously, an empty or
  unresolvable name inherited the regular font; if monospace text looks
  different after upgrading, this is why.)
- `monospaceFontPath`: explicit font file path for file/path style text. Empty
  falls back to `monospaceFontName` resolution above.
- `colors`: optional app-specific color overrides. Values can be RGBA arrays,
  Fyne theme color names, or Fyne primary color names.

`debug`

- `enabled`: enable persistent debug logging for normal startup.
- `logDirectory`: directory for per-startup log files. Empty creates a `logs`
  directory next to `config.json` and `init.star`. Relative paths are resolved
  from that same config directory.
- `maxLogFiles`: number of `nmf-*.log` session files to keep. Older matching
  files are deleted after a new log is opened.

`ui`

- `showHiddenFiles` defaults to true. Set it to false to hide dotfiles and
  entries with the Windows hidden attribute. Each window applies the setting
  to its file list, including cached listings and watcher updates.
- `sort.sortBy`: one of `name`, `size`, `modified`, or `extension`.
- `sort.sortOrder`: `asc` or `desc`.
- `sort.directoriesFirst`: keep directories before regular files.
- `itemSpacing`: list item spacing. `0` keeps the default.
- `scrollMargin`: number of rows kept between the cursor and the approaching
  top or bottom edge before scrolling begins. Defaults to `3`; `0` restores
  scrolling only when the cursor reaches the edge. The effective value is
  reduced when the viewport is too short to keep the cursor visible.
- `copy.preserveTimestamps`: default state for the Copy dialog's
  "Preserve timestamps" checkbox. When enabled for a copy, NMF preserves file
  and directory modification times; directory times are restored after children
  are copied.
- `viewer.maxWidth`, `viewer.maxHeight`: optional maximum size for the built-in
  file viewer dialog. `0` means uncapped.
- `viewer.defaultPane`: initial built-in viewer pane. `auto` opens supported
  images on Image, other binary files on Hex, Markdown files on Markdown, and
  other files on Text. Use `text` to prefer raw text for Markdown files. Other
  values are `markdown` and `hex`; explicitly selecting `hex` also starts image
  files on Hex.
- `viewer.defaultWrap`: initial wrapping state for each Text, Markdown, and Hex
  pane. Defaults to `false`; the Wrap button or `w` changes the active pane
  independently for the current viewer dialog.
- `archive.zipNameEncoding`: fallback charset for ZIP entry names that are not
  marked as UTF-8. Default is `shift_jis`; common alternatives include `cp437`
  and `utf-8`.
- `ime.enabled`: enable native IME candidate/composition position hints on
  platforms that support them. Set to `false` to disable this integration.
- `search.romajiTable` selects `default` (gomigemo) or `azik` (DDSKK-style
  AZIK) for [search matching](#search-matching).
- `cursorStyle.type`: one of `underline`, `border`, or `background`.
- `cursorStyle.thickness`: underline or border thickness.

## Debug Logging

For one-off debugging, `-d` still enables debug output to stderr and
`-debug-log /path/to/debug.log` writes to the specified file.

For long-running reproduction work, set `debug.enabled` in `config.json`.
NMF creates a new session log on each startup using names like
`nmf-20260608-213000-12345.log` and prunes old `nmf-*.log` files in that
directory according to `maxLogFiles`.

With debug logging enabled, NMF takes one baseline heap profile in the
background after showing the first window. Click the gear in the main toolbar
to log the KeyManager stack, modifiers, pressed keys, pending input transitions,
and cursor state. The same click records process-wide Go memory statistics before
and after a requested garbage collection, then saves a sampled heap profile.
The log includes allocated heap bytes, idle heap bytes still held by Go,
and bytes returned to the OS. On Windows it also includes the working set,
private commit, and private working set when available.

The baseline is named `nmf-heap-startup-*.pprof` and toolbar captures are
named `nmf-heap-manual-*.pprof`. Both go beside the active debug log.
With stderr-only `-d`, profiles go in the configured log directory (by
default, `logs` beside `config.json`). The debug log reports the path and capture duration.
To see which call stacks hold the most bytes, run
`go tool pprof -top -inuse_space path/to/profile.pprof`. To compare two
captures from the same session, run
`go tool pprof -top -inuse_space -base before.pprof after.pprof`.
`maxLogFiles` applies only to session logs. Remove old profiles when finished.

## Colors

`theme.colors` customizes NMF-specific colors without replacing the whole Fyne
theme. Missing values keep the built-in defaults.

```json
{
  "theme": {
    "colors": {
      "fileRegular": "foreground",
      "fileDirectory": [135, 206, 250, 255],
      "cursor": {
        "dark": "foreground",
        "light": [0, 0, 0, 255]
      },
      "lineEditCursor": "foreground",
      "lineEditSelection": "selection",
      "dialogListCursor": [80, 120, 180, 140]
    }
  }
}
```

Configurable color names:

- `fileRegular`, `fileDirectory`, `fileSymlink`, `fileHidden`
- `statusAdded`, `statusDeleted`, `statusModified`
- `selectionBackground`, `cursor`
- `lineEditCursor`, `lineEditSelection`, `dialogListCursor`, `menuCursor`
- `copyMoveOpenDestination`
- `searchOverlayBackground`, `searchOverlayForeground`
- `busyOverlayBackground`

`lineEditCursor` and `lineEditSelection` apply to one-line edit dialogs and
the built-in File Viewer search/line inputs. `lineEditSelection` also applies
to mouse text selection in the File Viewer content panes.
`dialogListCursor` applies to keyboard cursor rows in Navigation History,
Directory Jump, Filter, Copy/Move, and Jobs lists.
`menuCursor` applies to command menu cursor rows.
`copyMoveOpenDestination` applies to Copy/Move and Compare Directories
destination rows and Navigation History rows that are open in a File Manager
window, including the current one. It also colors the matching File Manager
frames and the owning dialog frame shown above the modal dim layer.

Color values:

- RGBA array: `[r, g, b, a]`, each value from `0` to `255`.
- Fyne theme color name: `background`, `foreground`, `primary`, `selection`,
  `focus`, `overlayBackground`, and other `theme.ColorName*` string values.
- Fyne primary color name: `red`, `orange`, `yellow`, `green`, `blue`,
  `purple`, `brown`, or `gray`.

Use an object when dark and light themes should differ:

```json
{
  "theme": {
    "colors": {
      "cursor": {
        "dark": "foreground",
        "light": [0, 0, 0, 255]
      }
    }
  }
}
```

Set `dark` or `light` to `null` to force that variant to keep the built-in
default even when `value` is set.

## Runtime State

NMF persists frequently-changing runtime state — remembered cursor positions,
navigation history (including saved History Jump paths), file filter history
plus the currently applied filter, creation name histories, and the last-applied
sort — to a separate `state.json` file. The app treats `config.json` as read-only.

`state.json` location:

- Linux/Unix: `$XDG_STATE_HOME/nekomimist/nmf/state.json`, or
  `~/.local/state/nekomimist/nmf/state.json`
- macOS: `~/Library/Application Support/nekomimist/nmf/state.json`
- Windows: `%LOCALAPPDATA%\nekomimist\nmf\state.json`

NMF schedules a save five seconds after the last change or 30 seconds after
the first pending change, whichever comes first. It writes the full state to
a temporary file and renames it over `state.json`. On shutdown, NMF saves
pending changes immediately and waits for the write to finish.

Shape of `state.json`:

```json
{
  "cursorMemory": {
    "entries": {},
    "lastUsed": {}
  },
  "navigationHistory": {
    "entries": [],
    "lastUsed": {},
    "useCount": {},
    "pinned": []
  },
  "fileFilter": {
    "entries": [],
    "current": null,
    "enabled": false
  },
  "createDirectoryHistory": ["notes"],
  "createTextFileHistory": ["todo.txt"],
  "sort": {
    "sortBy": "name",
    "sortOrder": "asc",
    "directoriesFirst": true
  }
}
```

- `cursorMemory.entries`/`lastUsed`: remembered cursor file name per
  directory, and its LRU timestamp. The entry limit is
  `ui.cursorMemory.maxEntries` (in `config.json`).
- `navigationHistory.entries`/`lastUsed`/`useCount`: visited-path history,
  shown by default in zoxide-style frecency order. History Jump, Copy, Move,
  Extract, and Compare Directories have an order radio that switches the view
  to newest `lastUsed` first; `Ctrl+R` toggles the same mode. This is the time
  recorded in nmf's navigation history, not the filesystem access time.
  Each dialog starts in Frecency mode when opened. Copy, Move, Extract, and
  Compare keep open-window destinations before regular history in Frecency
  mode; Last Access sorts all candidates by `lastUsed`, with missing times
  last and ties preserving the Frecency view's order.
  On Windows these dialogs hide paths on unassigned drive letters, including
  open-window and pinned paths. Reopening the dialog after reconnecting the
  drive under the same letter restores its candidates and saved ranking.
  `useCount` stores usage counters; missing values are migrated to `1`.
  The entry limit is
  `ui.navigationHistory.maxEntries` (in `config.json`).
- `navigationHistory.pinned`: saved History Jump paths. They are shown before
  regular history in the default view and are never pruned by `maxEntries`.
  Last Access mode instead orders every candidate solely by `lastUsed`.
- `fileFilter.entries`/`current`/`enabled`: filter history, the currently
  applied filter, and whether it is enabled. New windows start with the saved
  filter settings. Each open window tracks its own active and last-used pattern. Entries use `pattern`,
  `lastUsed`, and `useCount`; text after `;;` in a pattern is a searchable
  comment, and only the text before `;;` is used for matching. The entry
  limit is `ui.fileFilter.maxEntries` (in `config.json`).
- `createDirectoryHistory` and `createTextFileHistory` each hold up to 20
  distinct names successfully created from the corresponding dialog, newest
  first. Empty histories are omitted.
- `sort`: the sort last applied through the Sort dialog, omitted until a sort
  has been applied. While present, it overrides `ui.sort` from `config.json`;
  `config.json`'s `ui.sort` is only used as the initial default before any
  sort has been applied, or after the `sort` key is removed from
  `state.json`.
- history timestamps use Go's JSON `time.Time` format.
- navigation history paths are normalized when recorded or shown; SMB/UNC forms
  are stored as canonical `smb://host/share/...` paths.

`config.json` keeps the configurable entry limits
(`ui.cursorMemory.maxEntries`, `ui.navigationHistory.maxEntries`,
`ui.fileFilter.maxEntries`) plus `ui.sort`, used as described above.

### Migration from older config.json

Older NMF versions stored this runtime state directly in `config.json` under
`ui.cursorMemory`, `ui.navigationHistory`, and `ui.fileFilter`. The first time
NMF runs with no `state.json` present, it performs a one-time migration: it
reads those legacy keys out of `config.json` (without ever writing to
`config.json`) and uses them to seed a new `state.json`.

This migration is triggered by `state.json` being absent, not by any marker
in `config.json`. Deleting `state.json` while the old runtime keys are still
present in `config.json` re-triggers migration and resurrects that old
cursor/history/filter data on the next startup. To fully reset runtime state,
also remove the old `entries`/`current`/`enabled`/etc. sub-fields from
`ui.cursorMemory`, `ui.navigationHistory`, and `ui.fileFilter` in
`config.json` by hand, leaving only `maxEntries` in each.

## Search Matching

Navigation History, Apply Filter history, Incremental Search, and destination
search use case-insensitive substring matching plus Migemo expansion for
Japanese names.
Whitespace-separated query tokens are combined as unordered AND conditions.
Migemo uses the embedded dictionary and is enabled automatically when it loads;
if it is unavailable, the app falls back to substring matching.
History Jump also includes `navigationHistory.pinned` paths; saved rows are
marked with `*`.

Directory Jump is intentionally separate: it filters only by configured shortcut
prefix and does not use migemo.

### AZIK input

Set `ui.search.romajiTable` to `"azik"` in `config.json` and restart NMF to
use the [DDSKK AZIK layout](https://ddskk.readthedocs.io/ja/latest/07_other-IM.html)
in all windows. Omit the setting or use `"default"` to keep gomigemo's
standard romaji rules. At startup, [`nmf.search(romaji_table = "azik")`](starlark-configuration.md#configuration-api)
in `init.star` can override the JSON setting for the current run.

| AZIK query | Example match |
| --- | --- |
| `kzji` | 漢字 |
| `kgp` | 京都 |
| `nihlgo` or `nihoqgo` | 日本語 |
| `ga;kp` | 学校 |
| `xxa` | ぁ |

Some keystrokes have a different reading in AZIK. For example, `ng` starts
the にゃ row, so `nihongo` reads as にほにょ. Both `:` and `'` enter the long
vowel mark ー. Uppercase letters still start Migemo clauses, with the
special sequences `kA` (ヵ), `kE` (ヶ), and `wA` (ゎ).
The setting affects only Migemo expansion. Literal searches, paths entered
directly, and applied glob patterns keep the original input.

## Directory Jumps

`ui.directoryJumps.entries` is a list of jump targets.

```json
{
  "ui": {
    "directoryJumps": {
      "entries": [
        { "shortcut": "p", "directory": "~/projects" },
        { "shortcut": "", "directory": "/tmp" }
      ]
    }
  }
}
```

- `shortcut`: empty or a shortcut prefix. Matching is case-insensitive.
- `directory`: path as written in config; path resolution happens when used.

The Directory Jump dialog filters by shortcut prefix. When a non-empty filter
leaves exactly one candidate, nmf jumps to that directory automatically. The
unfiltered list shows shortcut entries first, sorted by shortcut length and then
alphabetically; entries without shortcuts appear last.

## Key Bindings

`ui.keyBindings` adds key bindings. User bindings are evaluated before built-in
defaults for the same target, so a binding for the same key overrides the
default behavior. `target` is optional and defaults to `main`; supported values
are `main`, `lineEdit`, and `fileViewer`.

```json
{
  "ui": {
    "keyBindings": [
      { "key": "S-A-C-F2", "command": "rename.show" },
      { "key": "C-N", "command": "window.new" },
      { "key": "F12", "command": "maintenance.show" },
      { "key": "S-S", "command": "noop" },
      { "target": "lineEdit", "key": "C-A", "command": "lineEdit.cursor.start" },
      { "target": "fileViewer", "key": "J", "command": "fileViewer.page.down" }
    ]
  }
}
```

Key syntax:

- plain key: `F2`, `Return`, `Delete`, `A`
- Shift: `S-Key`
- Alt/Meta: `A-Key`
- Ctrl: `C-Key`
- modifiers can be combined, for example `S-A-C-F2` or `S-C-Up`

`Key` must be a valid `fyne.KeyName` value. Common values include `Up`,
`Down`, `Return`, `BackSpace`, `Delete`, `F1` through `F12`, letters, digits,
and punctuation key values such as `-`, `.`, `/`, `\`, `[`, and `]`.

Supported aliases:

- `Backspace` -> `BackSpace`
- `Enter` -> `Return`
- `Esc` -> `Escape`
- `PageUp` -> `Prior`
- `PageDown` -> `Next`
- `Comma` -> `,`
- `Period` or `Dot` -> `.`
- `Backtick` or `Backquote` -> `` ` ``
- `Semicolon` -> `;`
- `Del` -> `Delete`

Invalid key names, invalid modifiers, and unknown commands are logged as
warnings and only that binding entry is ignored. Unknown `target` values are
also warned at startup, and the entry is ignored.

Bindings fire when the key combination activates (Fyne typed key or shortcut,
chosen automatically from the key spec) and repeat while the key is held. The
legacy `event` field (`typed`/`down`/`up`) is deprecated: it is accepted for
backward compatibility but ignored with a warning.

Built-in window-size reset bindings are `S-Q` for the current File Manager
window and `C-S-Q` for all File Manager windows.
The built-in navigation bindings are `Backspace` for `history.back`, `S-6`
for `directory.parent`, and `\` for `directory.root`. The root command opens
the local filesystem or Windows drive root, the SMB share root, or the root
inside the current archive.
The built-in History Jump save binding is `S-B`, which pins the current
directory in `navigationHistory.pinned`.

Press `F1` in the main screen, a line-edit input, or the File Viewer to open
key-binding help. It shows all three modes, with the originating mode first.
Each row contains the key, command ID, short English description, and
`Default` or `Custom` source. The list reflects validated effective bindings:
configured overrides replace defaults, equivalent key names are combined,
and `noop` overrides appear as disabled actions. Named user commands show
their registered ID; callable bindings show their Starlark function name.

Help uses the built-in Markdown viewer without creating a temporary file.
Viewer navigation, selection, copy, and search work there. File-list
navigation and marking are inactive, and repeated help requests do not stack
viewers. `Escape` leaves a search/line input or closes help; closing restores
the previous mode and focus. Help always retains `Escape` as its close key
even if normal viewer bindings remap it. Its search state is separate from
normal previews.

`help.bindings` is available in all three targets and can be rebound like
other commands. To replace `F1`, bind it to `noop` and assign `help.bindings`
to the desired key for each target. Standard text-entry and clipboard
shortcuts retain their widget behavior in the viewer's search/line inputs;
non-text help keys such as `F1` also work while these inputs have focus.
The line-edit section lists common configurable bindings; native widget
editing and composite-dialog shortcuts are described separately from that
table.

Available main-screen commands:

- `help.bindings`
- `cursor.up`, `cursor.down`, `cursor.pageUp`, `cursor.pageDown`
- `cursor.first`, `cursor.last`
- `open`, `open.defaultApp`, `selection.toggle`, `selection.markAll`
- `selection.invert`, `selection.invertWithDirectories`
- `directory.parent`, `directory.root`, `directory.refresh`, `directory.home`,
  `directory.create`
- `clipboard.createTextFile`
- `window.new`, `window.reopen`, `window.focusLeft`, `window.focusRight`
- `window.resetSize`, `window.resetAllSizes`
- `tree.show`, `history.back`, `history.show`, `history.pinCurrent`, `directoryJump.show`
- `filter.show`, `filter.clear`, `filter.toggle`
- `search.show`, `sort.show`, `jobs.show`
- `path.edit`, `app.quit`
- `copy.show`, `move.show`, `archive.extract`, `compare.show`, `rename.show`
- `delete.trash`, `delete.permanent`
- `explorerContext.show`
- `externalCommand.menu`
- `viewer.show`
- `maintenance.show`
- `noop`

Starlark `init.star` can register additional command IDs with the `user.`
prefix and bind them through the same key binding mechanism.

Available line-edit commands:

- `help.bindings`
- `lineEdit.accept`, `lineEdit.cancel`
- `lineEdit.cursor.start`, `lineEdit.cursor.end`
- `lineEdit.cursor.left`, `lineEdit.cursor.right`
- `lineEdit.delete.before`, `lineEdit.delete.at`
- `lineEdit.delete.beforeStart`, `lineEdit.delete.afterEnd`
- `lineEdit.paste`
- `noop`

Available file-viewer commands:

- `help.bindings`
- `fileViewer.close`
- `fileViewer.line.down`, `fileViewer.line.up`
- `fileViewer.page.down`, `fileViewer.page.up`
- `fileViewer.home`, `fileViewer.end`
- `fileViewer.column.left`, `fileViewer.column.right`
- `fileViewer.wrap.toggle`
- `fileViewer.pane.image`, `fileViewer.pane.text`, `fileViewer.pane.markdown`,
  `fileViewer.pane.hex`
- `fileViewer.image.zoom.toggle`, `fileViewer.image.zoom.in`,
  `fileViewer.image.zoom.out`
- `fileViewer.file.previous`, `fileViewer.file.next`,
  `fileViewer.file.markToggle`
- `fileViewer.search.next`, `fileViewer.search.previous`, `fileViewer.search.focus`
- `fileViewer.line.focus`
- `fileViewer.selection.selectAll`, `fileViewer.selection.clear`,
  `fileViewer.selection.copy`
- `noop`

## External Commands

`ui.externalCommands` defines commands shown from the main-screen external
command menu.

```json
{
  "ui": {
    "externalCommands": [
      {
        "name": "Open in editor",
        "key": "E",
        "extensions": ["go", "md"],
        "command": "vim",
        "args": ["{file}"],
        "edit": true
      },
      {
        "name": "Compare selected",
        "extensions": ["*"],
        "command": "meld",
        "args": ["{files}"]
      }
    ]
  }
}
```

- `name`: menu label.
- `key`: optional single printable character. In the command menu, the first
  visible item using a key wins case-insensitively; later duplicates behave as
  if they had no key.
- `extensions`: optional case-insensitive extension list. Dots are optional;
  `*` matches all files. Empty list also matches all files.
- `command`: executable name or path. It may be empty when `edit` is true.
- `args`: optional argument templates. If omitted, selected target paths are
  passed as arguments.
- `cwd`: optional working directory. It supports `{file}`, `{dir}`, and
  `{name}` placeholders. If omitted, nmf preserves the existing process working
  directory behavior. Virtual paths such as archives and direct SMB providers
  are ignored.
- `edit`: optional boolean. When true, nmf shows the final command line in a
  one-line edit dialog before running it.

Supported argument placeholders:

- `{file}`: first target path.
- `{files}`: all target paths. If used as the whole argument, each file becomes
  its own argument.
- `{all_files}`: marked files from all open file manager windows, without cursor
  fallback. If used as the whole argument, each file becomes its own argument.
- `{dir}`: current directory.
- `{name}`: base name of the first target.

Edited command lines are split with shell-like quote and backslash handling, but
are still executed directly without a shell.
