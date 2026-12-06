package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"

	"nmf/internal/fileinfo"
	"nmf/internal/shellmenu"
)

type dragSourcePlan struct {
	paths          []string
	clearSelection bool
}

func (fm *FileManager) StartFileDrag(dragged fileinfo.FileInfo) {
	if fm.fileDragActive {
		debugPrint("FileManager: File drag source ignored: already active")
		return
	}
	if fm.directoryListingNavigationOnly() {
		fm.logCachedListingBlocked("drag.start")
		return
	}
	if runtime.GOOS != "windows" {
		debugPrint("FileManager: File drag source unsupported on %s", runtime.GOOS)
		return
	}

	plan, err := fm.prepareDragSource(dragged)
	if err != nil {
		debugPrint("FileManager: File drag source rejected: %v", err)
		return
	}
	if len(plan.paths) == 0 {
		debugPrint("FileManager: File drag source rejected: no paths")
		return
	}
	for i, path := range plan.paths {
		debugPrint("FileManager: File drag source[%d]=%s", i, path)
	}

	nativeWindow, ok := fm.window.(driver.NativeWindow)
	if !ok {
		debugPrint("FileManager: Native window context unavailable for file drag")
		return
	}

	fm.applyDragSourceSelection(dragged, plan.clearSelection)
	fm.fileDragActive = true

	debugPrint("FileManager: File drag source queued sources=%d clearSelection=%t", len(plan.paths), plan.clearSelection)
	// Queue the blocking native DoDragDrop call onto the main loop so the
	// current tick can finish drawSingleFrame() and paint the updated cursor
	// and cleared marks before DoDragDrop takes over the thread.
	fyne.Do(func() {
		fm.runNativeFileDrag(nativeWindow, plan.paths)
	})
}

func (fm *FileManager) runNativeFileDrag(nativeWindow driver.NativeWindow, paths []string) {
	defer func() {
		fm.fileDragActive = false
	}()
	if fm.isWindowClosed() {
		return
	}

	debugPrint("FileManager: File drag source starting sources=%d", len(paths))
	var dragErr error
	nativeWindow.RunNative(func(context any) {
		winCtx, ok := context.(driver.WindowsWindowContext)
		if !ok || winCtx.HWND == 0 {
			debugPrint("FileManager: File drag native context unavailable type=%T", context)
			dragErr = shellmenu.ErrUnsupported
			return
		}
		debugPrint("FileManager: File drag native hwnd=%d", winCtx.HWND)
		dragErr = shellmenu.StartFileDrag(winCtx.HWND, paths)
	})
	resetNativeDragState(fm.window)
	fm.focusFileList("file-drag-finished")
	if dragErr != nil && !errors.Is(dragErr, shellmenu.ErrUnsupported) {
		debugPrint("FileManager: File drag source failed: %v", dragErr)
		return
	}
	if errors.Is(dragErr, shellmenu.ErrUnsupported) {
		debugPrint("FileManager: File drag source unsupported by native window")
		return
	}
	debugPrint("FileManager: File drag source finished sources=%d", len(paths))
}

func (fm *FileManager) prepareDragSource(dragged fileinfo.FileInfo) (dragSourcePlan, error) {
	selected := fm.selectedFileInfos()
	var candidates []fileinfo.FileInfo
	clearSelection := false

	if dragSourceInSelection(selected, dragged) {
		candidates = selected
	} else {
		candidates = []fileinfo.FileInfo{dragged}
		clearSelection = len(fm.GetSelectedFiles()) > 0
	}

	paths := make([]string, 0, len(candidates))
	for _, fi := range candidates {
		path, err := dragSourceNativePath(fi)
		if err != nil {
			return dragSourcePlan{}, err
		}
		paths = append(paths, path)
	}
	return dragSourcePlan{
		paths:          paths,
		clearSelection: clearSelection,
	}, nil
}

func dragSourceInSelection(selected []fileinfo.FileInfo, dragged fileinfo.FileInfo) bool {
	if dragged.Path == "" {
		return false
	}
	for _, fi := range selected {
		if fi.Path == dragged.Path {
			return true
		}
	}
	return false
}

func (fm *FileManager) applyDragSourceSelection(dragged fileinfo.FileInfo, clearSelection bool) {
	cursorChanged := false
	if idx := fm.findFileIndexByPath(dragged.Path); idx >= 0 && idx != fm.GetCurrentCursorIndex() {
		fm.SetCursorByIndex(idx)
		// Avoid look-ahead scrolling when syncing cursor to a row already under the pointer.
		fm.cursorMoveDirection = 0
		cursorChanged = true
	}

	if clearSelection {
		fm.browserModel().ReplaceSelection(nil)
		fm.RefreshFileList()
		return
	}

	if cursorChanged && fm.fileList != nil {
		fm.RefreshCursor()
	}
}

func (fm *FileManager) findFileIndexByPath(path string) int {
	if path == "" {
		return -1
	}
	count := fm.FileCount()
	for i := 0; i < count; i++ {
		if fi, ok := fm.FileAt(i); ok && fi.Path == path {
			return i
		}
	}
	return -1
}

func dragSourceNativePath(fi fileinfo.FileInfo) (string, error) {
	if fi.Name == "" || fi.Name == ".." {
		return "", fmt.Errorf("invalid drag source: %s", fi.Name)
	}
	if fi.Status == fileinfo.StatusDeleted {
		return "", fmt.Errorf("deleted item cannot be dragged: %s", fi.Path)
	}
	if fileinfo.IsArchivePath(fi.Path) {
		return "", fmt.Errorf("archive item cannot be dragged: %s", fi.Path)
	}

	vfs, parsed, err := fileinfo.ResolveRead(fi.Path)
	if err != nil {
		return "", fmt.Errorf("cannot resolve drag source %s: %w", fi.Path, err)
	}
	defer fileinfo.CloseVFS(vfs)
	if parsed.Provider != "local" {
		return "", fmt.Errorf("direct SMB item cannot be dragged: %s", fi.Path)
	}

	path := parsed.Native
	if strings.TrimSpace(path) == "" {
		path = fi.Path
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("cannot access drag source %s: %w", path, err)
	}
	return path, nil
}
