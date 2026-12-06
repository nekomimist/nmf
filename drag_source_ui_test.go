package main

import (
	"path/filepath"
	"strings"
	"testing"

	"nmf/internal/fileinfo"
)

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

func TestStartFileDragIgnoresReentrantCallWhileActive(t *testing.T) {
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
		fileDragActive: true,
	}

	fm.StartFileDrag(fileinfo.FileInfo{Name: "dragged.txt", Path: draggedPath})

	if got := fm.GetCurrentCursorIndex(); got != 0 {
		t.Fatalf("cursor index = %d, want unchanged 0 while drag active", got)
	}
	if selected := fm.GetSelectedFiles(); !selected[selectedPath] || len(selected) != 1 {
		t.Fatalf("selected = %#v, want marks untouched while drag active", selected)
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
