package main

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/config"
	"nmf/internal/fileinfo"
	"nmf/internal/keymanager"
	customtheme "nmf/internal/theme"
	"nmf/internal/ui"
)

func TestApplyTemporarySortRefreshesVisibleRows(t *testing.T) {
	for _, cursor := range []struct {
		name  string
		index int
	}{
		{name: "parent", index: 0},
		{name: "stationary_file", index: 2},
		{name: "moving_file", index: 1},
	} {
		t.Run(cursor.name, func(t *testing.T) {
			app := test.NewApp()
			defer app.Quit()

			files := []fileinfo.FileInfo{
				{Name: "..", Path: "/tmp", IsDir: true},
				{Name: "alpha.txt", Path: "/tmp/sort/alpha.txt", Size: 10, Modified: time.Unix(1, 0)},
				{Name: "beta.txt", Path: "/tmp/sort/beta.txt", Size: 20, Modified: time.Unix(2, 0)},
				{Name: "gamma.txt", Path: "/tmp/sort/gamma.txt", Size: 30, Modified: time.Unix(3, 0)},
			}
			fm, _ := newTrackedCursorTestFileManager(0, 0)
			fm.browser = newTestBrowser(testBrowserOptions{files: files})
			fm.SetCursorByIndex(cursor.index)
			window := test.NewWindow(fm.fileList)
			defer window.Close()
			window.Resize(fyne.NewSize(900, 300))
			fm.RefreshCursor()

			assertVisibleNames := func(want []string) {
				t.Helper()
				for index, name := range want {
					row := fm.fileListRows[index]
					if row == nil || !fm.fileListItemVisible(index) {
						t.Fatalf("row %d is not visible", index)
					}
					label := test.WidgetRenderer(row.NameLabel).Objects()[0].(*canvas.Text)
					if label.Text != name {
						t.Errorf("visible row %d = %q, want %q", index, label.Text, name)
					}
				}
				if got := fm.cursorAnchor.path; got != files[cursor.index].Path {
					t.Errorf("cursor anchor = %q, want %q", got, files[cursor.index].Path)
				}
			}
			assertVisibleNames([]string{"..", "alpha.txt", "beta.txt", "gamma.txt"})

			// Read the rendered labels immediately, without moving the cursor
			// or refreshing the list as part of the assertion.
			fm.ApplyTemporarySort(config.SortConfig{SortBy: "name", SortOrder: "desc", DirectoriesFirst: true})
			assertVisibleNames([]string{"..", "gamma.txt", "beta.txt", "alpha.txt"})

			fm.ApplyTemporarySort(config.SortConfig{SortBy: "name", SortOrder: "asc", DirectoriesFirst: true})
			assertVisibleNames([]string{"..", "alpha.txt", "beta.txt", "gamma.txt"})
		})
	}
}

func TestWatcherAdditionUsesActiveTemporarySort(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			sort: config.SortConfig{SortBy: "modified", SortOrder: "desc", DirectoriesFirst: true},
		}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config: &config.Config{
			UI: config.UIConfig{
				Sort: config.SortConfig{SortBy: "name", SortOrder: "asc", DirectoriesFirst: true},
			},
		},
	}
	newer := fileinfo.FileInfo{Name: "a.txt", Path: "/tmp/a.txt", Modified: time.Unix(2, 0)}
	older := fileinfo.FileInfo{Name: "z.txt", Path: "/tmp/z.txt", Modified: time.Unix(1, 0)}

	fm.ApplyChanges([]fileinfo.FileInfo{older, newer}, nil, nil)

	got := fm.GetFiles()
	if len(got) != 2 || got[0].Name != "a.txt" || got[1].Name != "z.txt" {
		t.Fatalf("files sorted by active sort = %+v, want newer first", got)
	}
}

func TestApplyFilterUsesEffectivePatternBeforeComment(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{files: []fileinfo.FileInfo{
			{Name: "main.go", Path: "/tmp/main.go"},
			{Name: "notes.md", Path: "/tmp/notes.md"},
			{Name: "docs", Path: "/tmp/docs", IsDir: true},
		}}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config: &config.Config{
			UI: config.UIConfig{
				FileFilter: config.FileFilterConfig{},
				Sort:       config.SortConfig{SortBy: "name", SortOrder: "asc", DirectoriesFirst: true},
			},
		},
		state: &config.State{},
	}

	fm.ApplyFilter(&config.FilterEntry{Pattern: "*.go ;; 日本語"})

	got := fm.GetFiles()
	if len(got) != 2 {
		t.Fatalf("filtered files = %+v, want go file plus directory", got)
	}
	if got[0].Name != "docs" || got[1].Name != "main.go" {
		t.Fatalf("filtered files = %+v, want directory and go file sorted by name", got)
	}
}

func TestApplyFilterClearActionClearsActiveFilter(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	entry := &config.FilterEntry{Pattern: "*.go"}
	allFiles := []fileinfo.FileInfo{
		{Name: "main.go", Path: "/tmp/main.go"},
		{Name: "notes.md", Path: "/tmp/notes.md"},
	}
	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{files: allFiles}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config: &config.Config{UI: config.UIConfig{
			Sort: config.SortConfig{SortBy: "name", SortOrder: "asc"},
		}},
		state: &config.State{},
	}

	fm.ApplyFilter(entry)
	fm.ApplyFilter(&config.FilterEntry{})

	if fm.browserModel().Filter() != nil || fm.state.FileFilter.Current != nil || fm.state.FileFilter.Enabled {
		t.Fatalf("filter state not cleared: model=%#v state=%#v", fm.browserModel().Filter(), fm.state.FileFilter)
	}
	if got, want := namesOf(fm.GetFiles()), []string{"main.go", "notes.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("files after clear action = %v, want %v", got, want)
	}
}

func TestApplyFilterRejectsInvalidPatternWithoutChangingState(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{files: []fileinfo.FileInfo{
			{Name: "main.go", Path: "/tmp/main.go"},
			{Name: "notes.md", Path: "/tmp/notes.md"},
		}}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config: &config.Config{UI: config.UIConfig{
			Sort: config.SortConfig{SortBy: "name", SortOrder: "asc", DirectoriesFirst: true},
		}},
		state: &config.State{},
	}
	valid := &config.FilterEntry{Pattern: "*.go"}
	fm.ApplyFilter(valid)
	fm.ApplyFilter(&config.FilterEntry{Pattern: "["})

	if fm.state.FileFilter.Current != valid || !fm.state.FileFilter.Enabled {
		t.Fatalf("filter state after invalid pattern = %+v enabled=%t, want previous valid filter", fm.state.FileFilter.Current, fm.state.FileFilter.Enabled)
	}
	if active := fm.browserModel().Filter(); active == nil || active.Pattern != "*.go" {
		t.Fatalf("model filter after invalid pattern = %+v, want previous valid filter", active)
	}
	if got := fm.GetFiles(); len(got) != 1 || got[0].Name != "main.go" {
		t.Fatalf("visible files after invalid pattern = %+v, want prior filtered listing", got)
	}
}

func TestRefreshCursorEmptyFileListDoesNotPanic(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
	}

	fm.RefreshCursor()
	if fm.cursorRefreshSeq != 1 {
		t.Fatalf("cursorRefreshSeq = %d, want 1", fm.cursorRefreshSeq)
	}
	if fm.cursorItemUpdateSeq != 0 {
		t.Fatalf("cursorItemUpdateSeq = %d, want 0 without a cursor row", fm.cursorItemUpdateSeq)
	}
}

func newScrollMarginTestFileManager(count, margin int) *FileManager {
	files := make([]fileinfo.FileInfo, count)
	for i := range files {
		files[i] = fileinfo.FileInfo{
			Name: fmt.Sprintf("file-%02d", i),
			Path: fmt.Sprintf("/tmp/file-%02d", i),
		}
	}

	item := widget.NewLabel("row")
	fm := &FileManager{
		browser:            newTestBrowser(testBrowserOptions{files: files}),
		fileListItemHeight: item.MinSize().Height,
		config: &config.Config{
			UI: config.UIConfig{ScrollMargin: margin},
		},
	}
	fm.fileList = widget.NewList(
		fm.FileCount,
		func() fyne.CanvasObject { return widget.NewLabel("row") },
		func(widget.ListItemID, fyne.CanvasObject) {},
	)
	return fm
}

func newTrackedCursorTestFileManager(count, margin int) (*FileManager, *int) {
	files := make([]fileinfo.FileInfo, count)
	for i := range files {
		files[i] = fileinfo.FileInfo{
			Name: fmt.Sprintf("file-%02d", i),
			Path: fmt.Sprintf("/tmp/file-%02d", i),
		}
	}

	cfg := config.Default()
	cfg.UI.ScrollMargin = margin
	fm := &FileManager{
		browser:      newTestBrowser(testBrowserOptions{files: files}),
		config:       cfg,
		customTheme:  customtheme.NewCustomTheme(cfg, nil),
		windowActive: true,
	}
	fm.fileListItemHeight = fm.newFileListRow().MinSize().Height
	updates := 0
	fm.fileList = widget.NewList(
		fm.FileCount,
		fm.newFileListRow,
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			updates++
			fm.updateFileListRow(id, obj)
		},
	)
	return fm, &updates
}

func TestRefreshCursorUpdatesTrackedRowsWithoutFullListRefresh(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm, updates := newTrackedCursorTestFileManager(40, 3)
	fm.SetCursorByIndex(0)
	window := test.NewWindow(fm.fileList)
	defer window.Close()
	window.SetPadded(false)

	padding := fm.fileList.Theme().Size(theme.SizeNamePadding)
	rowStride := fm.fileListItemHeight + padding
	window.Resize(fyne.NewSize(400, fm.fileListItemHeight+9*rowStride))
	fm.RefreshCursor()
	if _, _, ok := fm.trackedVisibleFileListRow(0); !ok {
		t.Fatal("initial cursor row is not tracked as visible")
	}

	*updates = 0
	fm.SetCursorByIndex(1)
	fm.RefreshCursor()
	if *updates != 0 {
		t.Fatalf("UpdateItem calls for an in-viewport cursor move = %d, want 0", *updates)
	}
	if got := fm.cursorAnchor.path; got != "/tmp/file-01" {
		t.Fatalf("cursor anchor after direct update = %q, want file-01", got)
	}

	lastFullyVisible := int((fm.fileList.Size().Height - fm.fileListItemHeight) / rowStride)
	lastWithoutScroll := lastFullyVisible - fm.config.UI.ScrollMargin
	for i := 2; i <= lastWithoutScroll; i++ {
		fm.SetCursorByIndex(i)
		fm.RefreshCursor()
	}
	*updates = 0
	fm.SetCursorByIndex(lastWithoutScroll + 1)
	fm.RefreshCursor()
	if got := fm.fileList.GetScrollOffset(); got <= 0 {
		t.Fatalf("scroll offset after entering margin = %v, want positive", got)
	}
	if *updates <= 0 || *updates >= 5 {
		t.Fatalf("UpdateItem calls for one-row offset scroll = %d, want only newly visible rows", *updates)
	}
	if got := fm.cursorAnchor.path; got != fmt.Sprintf("/tmp/file-%02d", lastWithoutScroll+1) {
		t.Fatalf("cursor anchor after offset scroll = %q", got)
	}

	*updates = 0
	fm.SetCursorByIndex(-1)
	fm.RefreshCursor()
	if *updates != 0 {
		t.Fatalf("UpdateItem calls while clearing cursor = %d, want 0", *updates)
	}
	if fm.cursorAnchor.object != nil || fm.cursorAnchor.path != "" {
		t.Fatalf("cursor anchor after clearing cursor = %+v, want empty", fm.cursorAnchor)
	}
}

func TestCursorScrollTargetAppliesMarginAndClampsToList(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := newScrollMarginTestFileManager(20, 3)
	padding := fm.fileList.Theme().Size(theme.SizeNamePadding)
	rowStride := fm.fileListItemHeight + padding
	fm.fileList.Resize(fyne.NewSize(300, fm.fileListItemHeight+6*rowStride))

	tests := []struct {
		name      string
		cursor    int
		direction int
		want      int
	}{
		{name: "down", cursor: 5, direction: 1, want: 8},
		{name: "up", cursor: 5, direction: -1, want: 2},
		{name: "top", cursor: 1, direction: -1, want: 0},
		{name: "bottom", cursor: 18, direction: 1, want: 19},
		{name: "neutral", cursor: 5, direction: 0, want: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fm.cursorScrollTarget(tt.cursor, tt.direction); got != tt.want {
				t.Fatalf("cursorScrollTarget(%d, %d) = %d, want %d", tt.cursor, tt.direction, got, tt.want)
			}
		})
	}

	fm.config.UI.ScrollMargin = 0
	if got := fm.cursorScrollTarget(5, 1); got != 5 {
		t.Fatalf("zero-margin target = %d, want cursor row 5", got)
	}
}

func TestCursorScrollTargetCapsMarginForShortViewport(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := newScrollMarginTestFileManager(20, 100)
	padding := fm.fileList.Theme().Size(theme.SizeNamePadding)
	rowStride := fm.fileListItemHeight + padding
	// Three complete rows fit, so at most two row steps can be kept beside
	// the cursor without forcing the cursor itself out of view.
	fm.fileList.Resize(fyne.NewSize(300, fm.fileListItemHeight+2*rowStride))

	if got := fm.cursorScrollTarget(5, 1); got != 7 {
		t.Fatalf("short viewport down target = %d, want 7", got)
	}
	if got := fm.cursorScrollTarget(2, -1); got != 0 {
		t.Fatalf("short viewport up target = %d, want 0", got)
	}
}

func TestRefreshCursorStartsScrollingAtConfiguredMargin(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := newScrollMarginTestFileManager(40, 3)
	window := test.NewWindow(fm.fileList)
	defer window.Close()
	window.SetPadded(false)

	padding := fm.fileList.Theme().Size(theme.SizeNamePadding)
	rowStride := fm.fileListItemHeight + padding
	window.Resize(fyne.NewSize(300, fm.fileListItemHeight+9*rowStride))

	maxMargin, _, _ := fm.effectiveScrollMargin()
	if maxMargin < 3 {
		t.Fatalf("test viewport effective margin = %d, want at least 3", maxMargin)
	}

	fm.SetCursorByIndex(0)
	fm.RefreshCursor()
	lastFullyVisible := int((fm.fileList.Size().Height - fm.fileListItemHeight) / rowStride)
	lastWithoutScroll := lastFullyVisible - fm.config.UI.ScrollMargin
	for i := 1; i <= lastWithoutScroll; i++ {
		fm.SetCursorByIndex(i)
		fm.RefreshCursor()
	}
	if got := fm.fileList.GetScrollOffset(); got != 0 {
		t.Fatalf("offset before bottom margin = %v, want 0", got)
	}

	fm.SetCursorByIndex(lastWithoutScroll + 1)
	fm.RefreshCursor()
	if got := fm.fileList.GetScrollOffset(); got <= 0 {
		t.Fatalf("offset after entering bottom margin = %v, want positive", got)
	}

	startRow := 10
	fm.fileList.ScrollToOffset(float32(startRow) * rowStride)
	beforeUp := fm.fileList.GetScrollOffset()
	fm.browserModel().SetCursorIndex(startRow + 4)

	// Three complete rows remain above index startRow+3, so reaching it must
	// not scroll yet. The next upward move enters the margin and scrolls.
	fm.SetCursorByIndex(startRow + 3)
	fm.RefreshCursor()
	if got := fm.fileList.GetScrollOffset(); got != beforeUp {
		t.Fatalf("offset before top margin = %v, want %v", got, beforeUp)
	}
	fm.SetCursorByIndex(startRow + 2)
	fm.RefreshCursor()
	if got := fm.fileList.GetScrollOffset(); got >= beforeUp {
		t.Fatalf("offset after entering top margin = %v, want less than %v", got, beforeUp)
	}
}

func TestCursorScrollTargetCorrectsDirectionForOffscreenCursor(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := newScrollMarginTestFileManager(40, 3)
	window := test.NewWindow(fm.fileList)
	defer window.Close()
	window.SetPadded(false)

	padding := fm.fileList.Theme().Size(theme.SizeNamePadding)
	rowStride := fm.fileListItemHeight + padding
	window.Resize(fyne.NewSize(300, fm.fileListItemHeight+9*rowStride))
	fm.fileList.ScrollToOffset(20 * rowStride)

	// The index increased relative to the old cursor, but the new cursor is
	// above the manually scrolled viewport. The viewport position must win so
	// ScrollTo uses an upward look-behind row and keeps the cursor visible.
	if got := fm.cursorScrollTarget(5, 1); got != 2 {
		t.Fatalf("offscreen cursor target = %d, want upward target 2", got)
	}
	if got := fm.cursorScrollTarget(35, 0); got != 38 {
		t.Fatalf("neutral offscreen cursor target = %d, want downward target 38", got)
	}
}

func TestRefreshListAndCursorAppliesMarginToRestoredOffscreenCursor(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := newScrollMarginTestFileManager(40, 3)
	window := test.NewWindow(fm.fileList)
	defer window.Close()
	window.SetPadded(false)

	padding := fm.fileList.Theme().Size(theme.SizeNamePadding)
	rowStride := fm.fileListItemHeight + padding
	window.Resize(fyne.NewSize(300, fm.fileListItemHeight+9*rowStride))

	// Parent navigation restores a cursor whose path was the child list's
	// `..` entry, so SetCursorByIndex cannot infer a movement direction after
	// the parent list replaces the child list.
	fm.browserModel().SetCursorIndex(35)
	fm.cursorMoveDirection = 0
	fm.refreshListAndCursor()

	if got := fm.fileList.GetScrollOffset(); got <= 0 {
		t.Fatalf("restored cursor scroll offset = %v, want positive offset", got)
	}
}

func TestRefreshCursorConsumesMoveDirection(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	fm := newScrollMarginTestFileManager(10, 3)
	fm.fileList.Resize(fyne.NewSize(300, 300))
	fm.SetCursorByIndex(0)
	fm.RefreshCursor()
	fm.SetCursorByIndex(1)
	if fm.cursorMoveDirection != 1 {
		t.Fatalf("pending move direction = %d, want down", fm.cursorMoveDirection)
	}
	fm.RefreshCursor()
	if fm.cursorMoveDirection != 0 {
		t.Fatalf("move direction after refresh = %d, want consumed", fm.cursorMoveDirection)
	}
	fm.refreshListAndCursor()
	if fm.cursorMoveDirection != 0 {
		t.Fatalf("move direction after structural refresh = %d, want none", fm.cursorMoveDirection)
	}
}

func TestWindowsRestoreAndToggleTheirOwnFilter(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	state := &config.State{FileFilter: config.FileFilterState{
		Current: &config.FilterEntry{Pattern: "*.go"}, Enabled: true,
	}}
	a := newParentFallbackTestFileManager(state)
	b := newParentFallbackTestFileManager(state)
	files := []fileinfo.FileInfo{{Name: "x.go", Path: "/x.go"}, {Name: "x.txt", Path: "/x.txt"}}
	for _, fm := range []*FileManager{a, b} {
		fm.restoreWindowFilter()
		if err := fm.browserModel().ReplaceFiles(files, true); err != nil {
			t.Fatal(err)
		}
		if fm.FileCount() != 1 || fm.GetFiles()[0].Name != "x.go" {
			t.Fatalf("restored listing = %v", fm.GetFiles())
		}
	}
	b.ApplyFilter(&config.FilterEntry{Pattern: "*.txt"})
	b.ClearFilter()
	a.ToggleFilter()
	if a.browser.Filter() != nil || a.FileCount() != 2 {
		t.Fatalf("A failed to disable its filter: %v", a.GetFiles())
	}
	a.ToggleFilter()
	if a.browser.Filter() == nil || a.browser.Filter().Pattern != "*.go" || a.FileCount() != 1 {
		t.Fatalf("A recovered wrong filter: %v", a.GetFiles())
	}
	if b.browser.Filter() != nil || b.FileCount() != 2 {
		t.Fatalf("B changed: %v", b.GetFiles())
	}
}

func TestApplyFilterDismissesActiveIncrementalSearch(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	themeProvider := customtheme.NewCustomTheme(config.Default(), nil)
	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{files: []fileinfo.FileInfo{
			{Name: "alpha.go", Path: "/tmp/alpha.go"},
			{Name: "beta.txt", Path: "/tmp/beta.txt"},
		}}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config:        config.Default(),
		state:         &config.State{},
		keyManager:    km,
		searchOverlay: ui.NewIncrementalSearchOverlay(nil, km, themeProvider, func(string, ...interface{}) {}),
	}
	fm.searchHandler = keymanager.NewIncrementalSearchKeyHandler(fm, func(string, ...interface{}) {})

	fm.ApplyFilter(&config.FilterEntry{Pattern: "*.go"})
	fm.ShowIncrementalSearchDialog()
	fm.AddSearchCharacter('a')
	if match := fm.GetCurrentSearchMatch(); match == nil || match.Name != "alpha.go" {
		t.Fatalf("search match before filter change = %+v, want alpha.go", match)
	}

	fm.ApplyFilter(&config.FilterEntry{Pattern: "*.txt"})
	if fm.IsIncrementalSearchVisible() {
		t.Fatal("incremental search should close when ApplyFilter replaces the listing")
	}
	if match := fm.GetCurrentSearchMatch(); match != nil {
		t.Fatalf("stale search match survived filter change: %+v", match)
	}
}

func TestClearAndDisableFilterHideChipOnEmptyRoot(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	themeProvider := customtheme.NewCustomTheme(config.Default(), nil)
	statusLabel := widget.NewLabel("")
	bar := newMainStatusBar(statusLabel, newDirectoryCacheStatusBadge(themeProvider), themeProvider, nil, nil)
	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{files: nil}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config:        config.Default(),
		state:         &config.State{},
		statusLabel:   statusLabel,
		statusBarView: bar,
	}

	fm.ApplyFilter(&config.FilterEntry{Pattern: "*.log"})
	if !bar.filterChip.Visible() || bar.filterChip.Text() != "Filter: *.log" {
		t.Fatalf("filter chip after apply = (visible=%t, text=%q), want visible Filter: *.log", bar.filterChip.Visible(), bar.filterChip.Text())
	}

	fm.ClearFilter()
	if bar.filterChip.Visible() {
		t.Fatal("ClearFilter on an empty root should hide the filter chip")
	}

	fm.ApplyFilter(&config.FilterEntry{Pattern: "*.log"})
	if !bar.filterChip.Visible() {
		t.Fatal("filter chip should reappear before DisableFilter")
	}
	fm.DisableFilter()
	if bar.filterChip.Visible() {
		t.Fatal("DisableFilter on an empty root should hide the filter chip")
	}
}

func TestShowSortDialogInitializesFromCurrentWindowSort(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	savedSort := config.SortConfig{SortBy: "name", SortOrder: "asc", DirectoriesFirst: true}
	tempSort := config.SortConfig{SortBy: "size", SortOrder: "desc", DirectoriesFirst: true}
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	win := app.NewWindow("sort test")
	defer win.Close()

	fm := &FileManager{
		window: win,
		browser: newTestBrowser(testBrowserOptions{
			files: []fileinfo.FileInfo{
				{Name: "small.txt", Path: "/tmp/small.txt", Size: 10},
				{Name: "large.txt", Path: "/tmp/large.txt", Size: 100},
			},
			sort: savedSort,
		}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config:     config.Default(),
		state:      &config.State{Sort: &savedSort},
		keyManager: km,
	}

	fm.ApplyTemporarySort(tempSort)
	if got := fm.CurrentSort(); got != tempSort {
		t.Fatalf("temporary sort = %+v, want %+v", got, tempSort)
	}

	fm.ShowSortDialog()
	km.HandleKeyDown(&fyne.KeyEvent{Name: fyne.KeyReturn})
	km.HandleTypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})

	if got := fm.CurrentSort(); got != tempSort {
		t.Fatalf("sort after confirming ShowSortDialog unchanged = %+v, want %+v", got, tempSort)
	}
}

func TestDirectoryNavigationDismissesActiveIncrementalSearchAndRestoresListInput(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	themeProvider := customtheme.NewCustomTheme(config.Default(), nil)
	sortCfg := config.SortConfig{SortBy: "name", SortOrder: "asc", DirectoriesFirst: true}
	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			path: "/tmp/first",
			files: []fileinfo.FileInfo{
				{Name: "alpha.go", Path: "/tmp/first/alpha.go"},
			},
			sort: sortCfg,
		}),
		fileList: widget.NewList(
			func() int { return 0 },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(widget.ListItemID, fyne.CanvasObject) {},
		),
		config:        config.Default(),
		state:         directoryLoadingTestState(),
		keyManager:    km,
		searchOverlay: ui.NewIncrementalSearchOverlay(nil, km, themeProvider, func(string, ...interface{}) {}),
	}
	mainHandler := keymanager.NewMainScreenKeyHandler(
		newMainScreenDependencies(fm),
		func(string, ...interface{}) {},
		nil,
	)
	mainHandler.SetTransitionGate(km.BeginOwnerTransition)
	km.PushHandler(mainHandler)
	fm.searchHandler = keymanager.NewIncrementalSearchKeyHandler(fm, func(string, ...interface{}) {})
	fm.searchHandler.SetTransitionGate(km.BeginOwnerTransition)

	fm.ShowIncrementalSearchDialog()
	fm.AddSearchCharacter('a')
	fm.AddSearchCharacter('l')
	if match := fm.GetCurrentSearchMatch(); match == nil || match.Name != "alpha.go" {
		t.Fatalf("search match before navigation = %+v, want alpha.go", match)
	}

	fm.applyDirectoryListing(
		"/tmp/second",
		[]fileinfo.FileInfo{
			{Name: "different.bin", Path: "/tmp/second/different.bin"},
			{Name: "second.bin", Path: "/tmp/second/second.bin"},
		},
		fileinfo.StorageInfo{},
		false,
		sortCfg,
		"/tmp/first",
		nil,
		"",
	)

	if fm.IsIncrementalSearchVisible() {
		t.Fatal("incremental search should be dismissed when directory listing is replaced")
	}
	if match := fm.GetCurrentSearchMatch(); match != nil {
		t.Fatalf("stale search match survived directory navigation: %+v", match)
	}
	if got := fm.GetCurrentCursorIndex(); got != 0 {
		t.Fatalf("initial cursor index in new directory = %d, want 0", got)
	}

	km.HandleKeyDown(&fyne.KeyEvent{Name: fyne.KeyDown})
	km.HandleTypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if got := fm.GetCurrentCursorIndex(); got != 1 {
		t.Fatalf("cursor index after Down key = %d, want 1 (file list should own keyboard input)", got)
	}
}
