package main

import (
	"fyne.io/fyne/v2"

	"nmf/internal/fileinfo"
)

func (fm *FileManager) selectFileListRow(index int) {
	debugPrint("FileManager: List selected id=%d active=%t focused=%s path=%q",
		index, fm.windowActive, focusedObjectLabel(fm.window), fm.GetCurrentPath())
	fm.SetCursorByIndex(index)
	// Clear list selection to avoid double cursor effect when switching back to keyboard
	if fm.fileList != nil {
		fm.fileList.UnselectAll()
	}
	// Keep focus on the KeySink so Tab does not move focus
	fm.FocusFileList()
	if fm.fileList != nil {
		fm.RefreshCursor()
	}
}

func (fm *FileManager) handleFileNameClick(index int, clicked fileinfo.FileInfo, modifier fyne.KeyModifier) {
	anchor := fm.GetCurrentCursorIndex()
	fm.SetCursorByIndex(index)

	if fm.directoryListingNavigationOnly() {
		fm.logCachedListingBlocked("selection.pointer")
	} else if modifier&fyne.KeyModifierShift != 0 {
		fm.markFileRange(anchor, index)
	} else if fileinfo.IsFileOperationTarget(clicked) {
		fm.browserModel().ToggleSelected(clicked.Path)
		fm.updateStatusBar()
	}

	if fm.fileList != nil {
		fm.fileList.UnselectAll()
	}
	fm.FocusFileList()
	if fm.fileList != nil {
		fm.RefreshCursor()
	}
}

func (fm *FileManager) markFileRange(anchor, target int) {
	if fm.directoryListingNavigationOnly() {
		fm.logCachedListingBlocked("selection.range")
		return
	}
	count := fm.FileCount()
	if count == 0 {
		return
	}
	if anchor < 0 || anchor >= count {
		anchor = target
	}
	if target < 0 || target >= count {
		return
	}
	if fm.browserModel().MarkRange(anchor, target) {
		fm.updateStatusBar()
	}
}
