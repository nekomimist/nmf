package main

import (
	"image/color"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/config"
	"nmf/internal/fileinfo"
	customtheme "nmf/internal/theme"
	"nmf/internal/ui"
)

type fakeNativeDragWindow struct {
	fyne.Window
	hwnd uintptr
}

func (w *fakeNativeDragWindow) RunNative(fn func(any)) {
	fn(driver.WindowsWindowContext{HWND: w.hwnd})
}

func TestPrepareDragSourceUsesAllSelectedWhenDraggedItemIsSelected(t *testing.T) {
	tmp := t.TempDir()
	firstPath := filepath.Join(tmp, "first.txt")
	secondPath := filepath.Join(tmp, "second.txt")
	unmarkedPath := filepath.Join(tmp, "unmarked.txt")
	for _, p := range []string{firstPath, secondPath, unmarkedPath} {
		if err := writeTestFile(p); err != nil {
			t.Fatal(err)
		}
	}

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			files: []fileinfo.FileInfo{
				{Name: "first.txt", Path: firstPath},
				{Name: "second.txt", Path: secondPath},
				{Name: "unmarked.txt", Path: unmarkedPath},
			},
			cursorPath: unmarkedPath,
			selected: map[string]bool{
				firstPath:  true,
				secondPath: true,
			},
		}),
	}

	dragged := fileinfo.FileInfo{Name: "second.txt", Path: secondPath}
	plan, err := fm.prepareDragSource(dragged)
	if err != nil {
		t.Fatalf("prepareDragSource returned error: %v", err)
	}
	if plan.clearSelection {
		t.Fatalf("plan.clearSelection = true, want false when dragging a marked item")
	}
	if len(plan.paths) != 2 || plan.paths[0] != firstPath || plan.paths[1] != secondPath {
		t.Fatalf("plan.paths = %#v, want [%q, %q]", plan.paths, firstPath, secondPath)
	}

	fm.applyDragSourceSelection(dragged, plan.clearSelection)
	if got := fm.GetCurrentCursorIndex(); got != 1 {
		t.Fatalf("cursor index = %d, want 1", got)
	}
	selected := fm.GetSelectedFiles()
	if !selected[firstPath] || !selected[secondPath] || len(selected) != 2 {
		t.Fatalf("selected = %#v, want marked items preserved", selected)
	}
}

func TestPrepareDragSourceClearsSelectionWhenDraggedItemIsUnmarked(t *testing.T) {
	tmp := t.TempDir()
	selectedPath := filepath.Join(tmp, "selected.txt")
	draggedPath := filepath.Join(tmp, "dragged.txt")
	if err := writeTestFile(selectedPath); err != nil {
		t.Fatal(err)
	}
	if err := writeTestFile(draggedPath); err != nil {
		t.Fatal(err)
	}

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			files: []fileinfo.FileInfo{
				{Name: "selected.txt", Path: selectedPath},
				{Name: "dragged.txt", Path: draggedPath},
			},
			cursorPath: selectedPath,
			selected:   map[string]bool{selectedPath: true},
		}),
	}

	dragged := fileinfo.FileInfo{Name: "dragged.txt", Path: draggedPath}
	plan, err := fm.prepareDragSource(dragged)
	if err != nil {
		t.Fatalf("prepareDragSource returned error: %v", err)
	}
	if !plan.clearSelection {
		t.Fatalf("plan.clearSelection = false, want true when dragging an unmarked item")
	}
	if len(plan.paths) != 1 || plan.paths[0] != draggedPath {
		t.Fatalf("plan.paths = %#v, want dragged path %q", plan.paths, draggedPath)
	}

	fm.applyDragSourceSelection(dragged, plan.clearSelection)
	if got := fm.GetCurrentCursorIndex(); got != 1 {
		t.Fatalf("cursor index = %d, want 1", got)
	}
	if selected := fm.GetSelectedFiles(); len(selected) != 0 {
		t.Fatalf("selected = %#v, want all marks cleared", selected)
	}
}

func TestPrepareDragSourceClearsHiddenSelectionWhenDraggedItemIsUnmarked(t *testing.T) {
	tmp := t.TempDir()
	hiddenSelectedPath := filepath.Join(tmp, "hidden.txt")
	draggedPath := filepath.Join(tmp, "visible.txt")
	if err := writeTestFile(draggedPath); err != nil {
		t.Fatal(err)
	}

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			files: []fileinfo.FileInfo{
				{Name: "visible.txt", Path: draggedPath},
			},
			selected: map[string]bool{hiddenSelectedPath: true},
		}),
	}

	dragged := fileinfo.FileInfo{Name: "visible.txt", Path: draggedPath}
	plan, err := fm.prepareDragSource(dragged)
	if err != nil {
		t.Fatalf("prepareDragSource returned error: %v", err)
	}
	if !plan.clearSelection {
		t.Fatalf("plan.clearSelection = false, want true when hidden marks exist")
	}
	if len(plan.paths) != 1 || plan.paths[0] != draggedPath {
		t.Fatalf("plan.paths = %#v, want dragged path %q", plan.paths, draggedPath)
	}

	fm.applyDragSourceSelection(dragged, plan.clearSelection)
	if selected := fm.GetSelectedFiles(); len(selected) != 0 {
		t.Fatalf("selected = %#v, want hidden marks cleared too", selected)
	}
}

func TestPrepareDragSourceFallsBackToDraggedItemWithoutSelection(t *testing.T) {
	tmp := t.TempDir()
	firstPath := filepath.Join(tmp, "first.txt")
	draggedPath := filepath.Join(tmp, "dragged.txt")
	if err := writeTestFile(firstPath); err != nil {
		t.Fatal(err)
	}
	if err := writeTestFile(draggedPath); err != nil {
		t.Fatal(err)
	}

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			files: []fileinfo.FileInfo{
				{Name: "first.txt", Path: firstPath},
				{Name: "dragged.txt", Path: draggedPath},
			},
			cursorPath: firstPath,
		}),
	}

	dragged := fileinfo.FileInfo{Name: "dragged.txt", Path: draggedPath}
	plan, err := fm.prepareDragSource(dragged)
	if err != nil {
		t.Fatalf("prepareDragSource returned error: %v", err)
	}
	if plan.clearSelection {
		t.Fatalf("plan.clearSelection = true, want false without existing marks")
	}
	if len(plan.paths) != 1 || plan.paths[0] != draggedPath {
		t.Fatalf("plan.paths = %#v, want dragged path %q", plan.paths, draggedPath)
	}

	fm.applyDragSourceSelection(dragged, plan.clearSelection)
	if got := fm.GetCurrentCursorIndex(); got != 1 {
		t.Fatalf("cursor index = %d, want 1", got)
	}
}

func TestPrepareDragSourceRejectsInvalidUnmarkedItemWithoutClearingSelection(t *testing.T) {
	tmp := t.TempDir()
	selectedPath := filepath.Join(tmp, "selected.txt")
	if err := writeTestFile(selectedPath); err != nil {
		t.Fatal(err)
	}

	fm := &FileManager{
		browser: newTestBrowser(testBrowserOptions{
			files: []fileinfo.FileInfo{
				{Name: "..", Path: tmp, IsDir: true},
				{Name: "selected.txt", Path: selectedPath},
				{Name: "gone.txt", Path: filepath.Join(tmp, "gone.txt"), Status: fileinfo.StatusDeleted},
			},
			cursorPath: selectedPath,
			selected:   map[string]bool{selectedPath: true},
		}),
	}

	for _, dragged := range []fileinfo.FileInfo{
		{Name: "..", Path: tmp, IsDir: true},
		{Name: "gone.txt", Path: filepath.Join(tmp, "gone.txt"), Status: fileinfo.StatusDeleted},
	} {
		if _, err := fm.prepareDragSource(dragged); err == nil {
			t.Fatalf("prepareDragSource(%q) returned nil error, want rejection", dragged.Name)
		}
		if got := fm.GetCurrentCursorIndex(); got != 1 {
			t.Fatalf("cursor index = %d, want unchanged 1", got)
		}
		if selected := fm.GetSelectedFiles(); !selected[selectedPath] || len(selected) != 1 {
			t.Fatalf("selected = %#v, want existing mark preserved", selected)
		}
	}
}

func TestStartFileDragIgnoresReentrantCallWhilePendingOrRunning(t *testing.T) {
	tmp := t.TempDir()
	selectedPath := filepath.Join(tmp, "selected.txt")
	draggedPath := filepath.Join(tmp, "dragged.txt")
	if err := writeTestFile(selectedPath); err != nil {
		t.Fatal(err)
	}
	if err := writeTestFile(draggedPath); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		pending bool
		running bool
	}{
		{name: "pending", pending: true},
		{name: "running", running: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fm := &FileManager{
				browser: newTestBrowser(testBrowserOptions{
					files: []fileinfo.FileInfo{
						{Name: "selected.txt", Path: selectedPath},
						{Name: "dragged.txt", Path: draggedPath},
					},
					cursorPath: selectedPath,
					selected:   map[string]bool{selectedPath: true},
				}),
				fileDragPending: tc.pending,
				fileDragRunning: tc.running,
			}

			fm.StartFileDrag(fileinfo.FileInfo{Name: "dragged.txt", Path: draggedPath})

			if got := fm.GetCurrentCursorIndex(); got != 0 {
				t.Fatalf("cursor index = %d, want unchanged 0 while drag active", got)
			}
			if selected := fm.GetSelectedFiles(); !selected[selectedPath] || len(selected) != 1 {
				t.Fatalf("selected = %#v, want marks untouched while drag active", selected)
			}
		})
	}
}

func newQueuedDragTestFixture(t *testing.T) (*FileManager, []fileinfo.FileInfo, *[]func(), *[][]string) {
	t.Helper()

	tmp := t.TempDir()
	pathA := filepath.Join(tmp, "a.txt")
	pathB := filepath.Join(tmp, "b.txt")
	for _, p := range []string{pathA, pathB} {
		if err := writeTestFile(p); err != nil {
			t.Fatal(err)
		}
	}

	files := []fileinfo.FileInfo{
		{Name: "a.txt", Path: pathA},
		{Name: "b.txt", Path: pathB},
	}

	app := test.NewApp()
	t.Cleanup(app.Quit)

	var queued []func()
	var nativeCalls [][]string
	fm := &FileManager{
		window:  &fakeNativeDragWindow{Window: app.NewWindow("drag-test"), hwnd: 1},
		browser: newTestBrowser(testBrowserOptions{files: files, cursorPath: pathA}),
		queueFileDragFn: func(fn func()) {
			queued = append(queued, fn)
		},
		startNativeFileDragFn: func(_ uintptr, paths []string) error {
			copied := append([]string(nil), paths...)
			nativeCalls = append(nativeCalls, copied)
			return nil
		},
	}
	return fm, files, &queued, &nativeCalls
}

func bindTestFileNameLabel(fm *FileManager, index int, fi fileinfo.FileInfo) *ui.FileNameLabel {
	label := ui.NewFileNameLabel(fi.Name, color.NRGBA{})
	label.SetOnTapped(func(mod fyne.KeyModifier) {
		fm.handleFileNameClick(index, fi, mod)
	})
	label.SetOnDragged(func() {
		fm.StartFileDrag(fi)
	})
	label.SetOnPrimaryPressChange(fm.handleFileListPrimaryPressChange)
	return label
}

func TestStartFileDragCancelsQueuedDragOnReleaseAndAllowsNextClick(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native file drag is Windows-only")
	}

	fm, files, queued, nativeCalls := newQueuedDragTestFixture(t)
	labelA := bindTestFileNameLabel(fm, 0, files[0])
	labelB := bindTestFileNameLabel(fm, 1, files[1])

	// Queue drag from A.
	labelA.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelA.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	if len(*queued) != 1 {
		t.Fatalf("queued callbacks = %d, want 1", len(*queued))
	}

	// Release A, then press and click B before A's queued callback runs.
	labelA.MouseUp(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelB.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 30)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelB.MouseUp(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 30)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelB.Tapped(&fyne.PointEvent{})

	// Run A's stale queued callback; it must not reach native drag.
	(*queued)[0]()

	if len(*nativeCalls) != 0 {
		t.Fatalf("native drag calls = %#v, want none after A was released", *nativeCalls)
	}
	if got := fm.GetCurrentCursorIndex(); got != 1 {
		t.Fatalf("cursor index = %d, want 1 after clicking B", got)
	}
	if selected := fm.GetSelectedFiles(); !selected[files[1].Path] || len(selected) != 1 {
		t.Fatalf("selected = %#v, want B marked by click", selected)
	}
}

func TestStartFileDragCancelsQueuedDragOnReleaseAndAllowsNextDrag(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native file drag is Windows-only")
	}

	fm, files, queued, nativeCalls := newQueuedDragTestFixture(t)
	labelA := bindTestFileNameLabel(fm, 0, files[0])
	labelB := bindTestFileNameLabel(fm, 1, files[1])

	// Queue drag from A, release A, then press and drag B before callbacks run.
	labelA.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelA.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelA.MouseUp(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 10)},
		Button:     desktop.MouseButtonPrimary,
	})

	labelB.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 30)},
		Button:     desktop.MouseButtonPrimary,
	})
	labelB.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 30)},
		Button:     desktop.MouseButtonPrimary,
	})
	if len(*queued) != 2 {
		t.Fatalf("queued callbacks = %d, want 2 (A canceled + B queued)", len(*queued))
	}

	// Running A's stale callback must be a no-op; running B's must drag only B.
	(*queued)[0]()
	if len(*nativeCalls) != 0 {
		t.Fatalf("native drag calls after stale A callback = %#v, want none", *nativeCalls)
	}
	(*queued)[1]()
	if len(*nativeCalls) != 1 || len((*nativeCalls)[0]) != 1 || (*nativeCalls)[0][0] != files[1].Path {
		t.Fatalf("native drag calls = %#v, want single drag for B (%q)", *nativeCalls, files[1].Path)
	}
}

func TestStartFileDragCancelsQueuedDragOnNextPressEvenIfReleaseMissedRow(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native file drag is Windows-only")
	}

	fm, files, queued, nativeCalls := newQueuedDragTestFixture(t)
	iconA := ui.NewTappableIcon(nil, nil)
	iconA.SetOnDragged(func() { fm.StartFileDrag(files[0]) })
	iconA.SetOnPrimaryPressChange(fm.handleFileListPrimaryPressChange)

	iconB := ui.NewTappableIcon(nil, nil)
	iconB.SetOnDragged(func() { fm.StartFileDrag(files[1]) })
	iconB.SetOnPrimaryPressChange(fm.handleFileListPrimaryPressChange)

	// Queue drag from A, simulate pointer release off-row (no MouseUp on A),
	// then press B before A's callback runs.
	iconA.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	iconA.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	if len(*queued) != 1 {
		t.Fatalf("queued callbacks = %d, want 1", len(*queued))
	}

	iconB.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 30)},
		Button:     desktop.MouseButtonPrimary,
	})
	(*queued)[0]()
	if len(*nativeCalls) != 0 {
		t.Fatalf("native drag calls after B press = %#v, want stale A canceled", *nativeCalls)
	}

	// B can still drag independently.
	iconB.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 30)},
		Button:     desktop.MouseButtonPrimary,
	})
	if len(*queued) != 2 {
		t.Fatalf("queued callbacks after B drag = %d, want 2", len(*queued))
	}
	(*queued)[1]()
	if len(*nativeCalls) != 1 || len((*nativeCalls)[0]) != 1 || (*nativeCalls)[0][0] != files[1].Path {
		t.Fatalf("native drag calls = %#v, want single drag for B (%q)", *nativeCalls, files[1].Path)
	}
}

func findHitTargetAtPosition(root fyne.CanvasObject, pos fyne.Position, matches func(fyne.CanvasObject) bool) (fyne.CanvasObject, fyne.Position) {
	var found fyne.CanvasObject
	var foundPos fyne.Position

	var walk func(obj fyne.CanvasObject, origin fyne.Position)
	walk = func(obj fyne.CanvasObject, origin fyne.Position) {
		if obj == nil || !obj.Visible() {
			return
		}
		absPos := origin.Add(obj.Position())
		size := obj.Size()
		if pos.X < absPos.X || pos.Y < absPos.Y || pos.X >= absPos.X+size.Width || pos.Y >= absPos.Y+size.Height {
			return
		}
		if matches(obj) {
			found = obj
			foundPos = pos.Subtract(absPos)
		}
		switch node := obj.(type) {
		case *fyne.Container:
			for _, child := range node.Objects {
				walk(child, absPos)
			}
		case fyne.Widget:
			for _, child := range test.WidgetRenderer(node).Objects() {
				walk(child, absPos)
			}
		}
	}

	walk(root, fyne.NewPos(0, 0))
	return found, foundPos
}

func isFynePrimaryClickTarget(obj fyne.CanvasObject) bool {
	switch obj.(type) {
	case fyne.Tappable, fyne.SecondaryTappable, fyne.DoubleTappable, fyne.Focusable, desktop.Mouseable:
		return true
	default:
		return false
	}
}

func objectCenterOnCanvas(obj fyne.CanvasObject) fyne.Position {
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(obj)
	size := obj.Size()
	return fyne.NewPos(pos.X+size.Width/2, pos.Y+size.Height/2)
}

func newRenderedFileListDragTestFixture(t *testing.T) (*FileManager, []fileinfo.FileInfo, *[]func(), *[][]string) {
	t.Helper()

	tmp := t.TempDir()
	pathA := filepath.Join(tmp, "a.txt")
	pathB := filepath.Join(tmp, "b.txt")
	for _, p := range []string{pathA, pathB} {
		if err := writeTestFile(p); err != nil {
			t.Fatal(err)
		}
	}
	files := []fileinfo.FileInfo{
		{Name: "a.txt", Path: pathA, Size: 123, Modified: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)},
		{Name: "b.txt", Path: pathB, Size: 456, Modified: time.Date(2026, 12, 6, 10, 5, 0, 0, time.UTC)},
	}

	app := test.NewApp()
	t.Cleanup(app.Quit)

	cfg := config.Default()
	var queued []func()
	var nativeCalls [][]string
	fm := &FileManager{
		browser:      newTestBrowser(testBrowserOptions{files: files, cursorPath: pathA}),
		config:       cfg,
		customTheme:  customtheme.NewCustomTheme(cfg, nil),
		windowActive: true,
		queueFileDragFn: func(fn func()) {
			queued = append(queued, fn)
		},
		startNativeFileDragFn: func(_ uintptr, paths []string) error {
			copied := append([]string(nil), paths...)
			nativeCalls = append(nativeCalls, copied)
			return nil
		},
	}
	fm.fileListItemHeight = fm.newFileListRow().MinSize().Height
	fm.fileList = ui.NewFileList(fm.FileCount, fm.newFileListRow, fm.updateFileListRow)
	fm.fileList.SetOnPrimaryPressChange(fm.handleFileListPrimaryPressChange)
	fm.fileList.OnSelected = func(id widget.ListItemID) {
		fm.selectFileListRow(int(id))
	}
	fm.fileListView = ui.NewKeySink(
		fm.fileList,
		nil,
		ui.WithTabCapture(true),
		ui.WithTapFocus(true),
		ui.WithPrimaryPressChange(fm.handleFileListPrimaryPressChange),
	)

	win := app.NewWindow("rendered-drag-test")
	win.SetPadded(false)
	win.SetContent(fm.fileListView)
	win.Resize(fyne.NewSize(640, 240))
	fm.window = &fakeNativeDragWindow{Window: win, hwnd: 1}
	fm.fileList.Refresh()

	return fm, files, &queued, &nativeCalls
}

func TestStartFileDragCancelsQueuedDragWhenReleasedAndPressedOnTimestampColumn(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native file drag is Windows-only")
	}

	fm, _, queued, nativeCalls := newRenderedFileListDragTestFixture(t)
	rowA := fm.fileListRows[0]
	rowB := fm.fileListRows[1]
	if rowA == nil || rowB == nil {
		t.Fatalf("rendered rows missing: rowA=%v rowB=%v", rowA, rowB)
	}

	root := fm.window.Canvas().Content()

	// 1. Start dragging A by its filename so its drag callback is queued.
	namePosA := objectCenterOnCanvas(rowA.NameLabel)
	hitNameA, relNameA := findHitTargetAtPosition(root, namePosA, isFynePrimaryClickTarget)
	if hitNameA != rowA.NameLabel {
		t.Fatalf("hit at A filename = %T, want *ui.FileNameLabel", hitNameA)
	}
	hitNameA.(desktop.Mouseable).MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: namePosA, Position: relNameA},
		Button:     desktop.MouseButtonPrimary,
	})
	movedPosA := fyne.NewPos(namePosA.X+10, namePosA.Y)
	rowA.NameLabel.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: movedPosA, Position: fyne.NewPos(relNameA.X+10, relNameA.Y)},
		Button:     desktop.MouseButtonPrimary,
	})
	if len(*queued) != 1 {
		t.Fatalf("queued callbacks = %d, want 1", len(*queued))
	}

	// 2. Release primary button over A's size/modification-time column,
	//    then press and hold over B's size/modification-time column before A's callback runs.
	infoPosA := objectCenterOnCanvas(rowA.InfoLabel)
	hitInfoA, relInfoA := findHitTargetAtPosition(root, infoPosA, isFynePrimaryClickTarget)
	if hitInfoA != rowA {
		t.Fatalf("hit at A timestamp column = %T, want *ui.FileListRow", hitInfoA)
	}
	hitInfoA.(desktop.Mouseable).MouseUp(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: infoPosA, Position: relInfoA},
		Button:     desktop.MouseButtonPrimary,
	})

	infoPosB := objectCenterOnCanvas(rowB.InfoLabel)
	hitInfoB, relInfoB := findHitTargetAtPosition(root, infoPosB, isFynePrimaryClickTarget)
	if hitInfoB != rowB {
		t.Fatalf("hit at B timestamp column = %T, want *ui.FileListRow", hitInfoB)
	}
	hitInfoB.(desktop.Mouseable).MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: infoPosB, Position: relInfoB},
		Button:     desktop.MouseButtonPrimary,
	})

	// 3. Run A's queued callback; native drag entry point must never be called for A.
	(*queued)[0]()
	if len(*nativeCalls) != 0 {
		t.Fatalf("native drag calls = %#v, want 0 after releasing over A timestamp column", *nativeCalls)
	}

	// Finishing B's click on the timestamp column still selects row B (moves cursor without marking).
	hitInfoB.(desktop.Mouseable).MouseUp(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: infoPosB, Position: relInfoB},
		Button:     desktop.MouseButtonPrimary,
	})
	hitInfoB.(fyne.Tappable).Tapped(&fyne.PointEvent{AbsolutePosition: infoPosB, Position: relInfoB})
	if got := fm.GetCurrentCursorIndex(); got != 1 {
		t.Fatalf("cursor index = %d, want 1 after tapping B timestamp column", got)
	}
	if selected := fm.GetSelectedFiles(); len(selected) != 0 {
		t.Fatalf("selected = %#v, want timestamp click to move cursor without marking", selected)
	}

	// Verify hover hit testing on the timestamp column still reaches the parent list item (not FileListRow).
	hoverTarget, _ := findHitTargetAtPosition(root, infoPosB, func(obj fyne.CanvasObject) bool {
		_, ok := obj.(desktop.Hoverable)
		return ok
	})
	if hoverTarget == nil || hoverTarget == rowB {
		t.Fatalf("hover target at timestamp column = %T, want parent list item hoverable", hoverTarget)
	}
}

func TestStartFileDragCancelsQueuedDragWhenReleasedInEmptyListSpace(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native file drag is Windows-only")
	}

	fm, _, queued, nativeCalls := newRenderedFileListDragTestFixture(t)
	rowA := fm.fileListRows[0]
	rowB := fm.fileListRows[1]
	root := fm.window.Canvas().Content()

	namePosA := objectCenterOnCanvas(rowA.NameLabel)
	rowA.NameLabel.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: namePosA},
		Button:     desktop.MouseButtonPrimary,
	})
	rowA.NameLabel.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(namePosA.X+10, namePosA.Y)},
		Button:     desktop.MouseButtonPrimary,
	})
	if len(*queued) != 1 {
		t.Fatalf("queued callbacks = %d, want 1", len(*queued))
	}

	// Release in empty list space below the rows (hits FileList).
	emptyPos := fyne.NewPos(200, 200)
	hitEmpty, relEmpty := findHitTargetAtPosition(root, emptyPos, isFynePrimaryClickTarget)
	if hitEmpty != fm.fileList {
		t.Fatalf("hit in empty list space = %T, want *ui.FileList", hitEmpty)
	}
	hitEmpty.(desktop.Mouseable).MouseUp(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: emptyPos, Position: relEmpty},
		Button:     desktop.MouseButtonPrimary,
	})

	// Press and hold in empty list space (or B's timestamp column), then run A's stale callback.
	hitEmpty.(desktop.Mouseable).MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: emptyPos, Position: relEmpty},
		Button:     desktop.MouseButtonPrimary,
	})
	infoPosB := objectCenterOnCanvas(rowB.InfoLabel)
	hitInfoB, relInfoB := findHitTargetAtPosition(root, infoPosB, isFynePrimaryClickTarget)
	hitInfoB.(desktop.Mouseable).MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: infoPosB, Position: relInfoB},
		Button:     desktop.MouseButtonPrimary,
	})
	(*queued)[0]()

	if len(*nativeCalls) != 0 {
		t.Fatalf("native drag calls = %#v, want 0 after releasing in empty list space", *nativeCalls)
	}
}

func TestDragSourceNativePathRejectsInvalidSources(t *testing.T) {
	cases := []struct {
		name string
		fi   fileinfo.FileInfo
		want string
	}{
		{
			name: "parent",
			fi:   fileinfo.FileInfo{Name: "..", Path: "/tmp"},
			want: "invalid drag source",
		},
		{
			name: "deleted",
			fi:   fileinfo.FileInfo{Name: "gone.txt", Path: "/tmp/gone.txt", Status: fileinfo.StatusDeleted},
			want: "deleted item",
		},
		{
			name: "archive",
			fi:   fileinfo.FileInfo{Name: "readme.txt", Path: "/tmp/archive.zip!/readme.txt"},
			want: "archive item",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := dragSourceNativePath(tc.fi)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}
