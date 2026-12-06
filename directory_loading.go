package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"nmf/internal/browser"
	"nmf/internal/config"
	"nmf/internal/fileinfo"
)

// SaveCursorPosition saves the current cursor position for the given directory.
func (fm *FileManager) SaveCursorPosition(dirPath string) {
	_, file, ok := fm.browserModel().CursorFile()
	if !ok {
		return
	}

	fileName := file.Name
	cursorMemory := &fm.state.CursorMemory
	// Save the cursor position and update last used time
	cursorMemory.Entries[dirPath] = fileName
	cursorMemory.LastUsed[dirPath] = time.Now()
	fm.cleanupOldCursorEntries(dirPath)

	// Save state to disk
	if fm.stateManager != nil {
		if err := fm.scheduleStateSave(); err != nil {
			debugPrint("FileManager: Error saving cursor position state: %v", err)
		}
	}
}

// restoreCursorPosition restores the cursor position for the given directory.
func (fm *FileManager) restoreCursorPosition(dirPath string) string {
	cursorMemory := &fm.state.CursorMemory

	fileName, exists := cursorMemory.Entries[dirPath]
	if !exists {
		return ""
	}

	// Update last used time
	cursorMemory.LastUsed[dirPath] = time.Now()

	return fileName
}

// cleanupOldCursorEntries keeps the just-saved path even when timestamps tie.
func (fm *FileManager) cleanupOldCursorEntries(savedPath string) {
	cursorMemory := &fm.state.CursorMemory
	maxEntries := fm.config.UI.CursorMemory.MaxEntries

	if maxEntries <= 0 || len(cursorMemory.Entries) <= maxEntries {
		return
	}

	// Normally there is just one excess entry. Sort only when a reduced
	// configuration limit requires evicting several entries at once.
	if len(cursorMemory.Entries) == maxEntries+1 {
		oldest := savedPath
		for path := range cursorMemory.Entries {
			if path != savedPath && (oldest == savedPath || cursorMemory.LastUsed[path].Before(cursorMemory.LastUsed[oldest])) {
				oldest = path
			}
		}
		delete(cursorMemory.Entries, oldest)
		delete(cursorMemory.LastUsed, oldest)
		return
	}
	paths := slices.SortedFunc(maps.Keys(cursorMemory.Entries), func(a, b string) int {
		return cursorMemory.LastUsed[a].Compare(cursorMemory.LastUsed[b])
	})
	for _, path := range paths {
		if len(cursorMemory.Entries) == maxEntries {
			break
		}
		if path == savedPath {
			continue
		}
		delete(cursorMemory.Entries, path)
		delete(cursorMemory.LastUsed, path)
	}
}

// navigateToPath handles path edit validation and navigation.
func (fm *FileManager) navigateToPath(inputPath string) bool {
	// Trim whitespace from input
	path := strings.TrimSpace(inputPath)

	// Handle empty path - do nothing
	if path == "" {
		fm.setPathDisplay(fm.GetCurrentPath())
		return false
	}

	// Handle tilde expansion for home directory
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			debugPrint("FileManager: Error getting home directory: %v", err)
			fm.setPathDisplay(fm.GetCurrentPath())
			return false
		}
		path = strings.Replace(path, "~", home, 1)
	}

	resolvedPath, parsed, err := fileinfo.CanonicalDisplayPath(path)
	if err != nil {
		debugPrint("FileManager: Invalid path input")
		fm.setPathDisplay(fm.GetCurrentPath())
		return false
	}

	// Seed credential cache if URL contained creds.
	if parsed.Scheme == fileinfo.SchemeSMB && (parsed.User != "" || parsed.Password != "" || parsed.Domain != "") {
		fileinfo.PutCachedCredentials(parsed.Host, parsed.Share, fileinfo.Credentials{
			Domain:   parsed.Domain,
			Username: parsed.User,
			Password: parsed.Password,
		})
	}

	// Accessibility is checked by the asynchronous directory load. Path edits
	// may recover from a missing target by opening its nearest accessible parent.
	fm.loadDirectoryWithParentFallback(resolvedPath)

	// Return focus to file list after successful navigation
	fm.focusFileList("path-edit-navigation")
	return true
}

// FocusFileList sets focus to the file list view.
func (fm *FileManager) FocusFileList() {
	fm.focusFileList("unspecified")
}

func (fm *FileManager) focusFileList(reason string) {
	currentPath := fm.GetCurrentPath()
	busy := fm.busy != nil && fm.busy.Active()
	if fm.fileListView != nil {
		before := focusedObjectLabel(fm.window)
		debugPrint("FileManager: FocusFileList start reason=%s focused=%s active=%t busy=%t path=%s", reason, before, fm.windowActive, busy, currentPath)
		fm.window.Canvas().Focus(fm.fileListView)
		fm.setWindowActive(true)
		debugPrint("FileManager: FocusFileList done reason=%s focused=%s active=%t busy=%t path=%s", reason, focusedObjectLabel(fm.window), fm.windowActive, busy, currentPath)
		return
	}
	debugPrint("FileManager: FocusFileList skipped reason=%s fileListView=nil path=%s", reason, currentPath)
}

// LoadDirectory opens path without recovering from a missing destination. Most
// navigation sources retain this behavior so an unexpected directory failure
// is reported directly to the user.
func (fm *FileManager) LoadDirectory(path string) {
	fm.loadDirectory(path, false)
}

// RefreshDirectory reloads the displayed path and recovers a deleted folder
// at its nearest remaining parent.
func (fm *FileManager) RefreshDirectory() {
	path := fm.GetCurrentPath()
	if path == "" {
		return
	}
	fm.SaveCursorPosition(path)
	fm.loadDirectoryWithNavigation(path, true, directoryNavigation{kind: directoryNavigationRefresh})
}

// loadDirectoryWithParentFallback opens path and, only when it does not exist,
// tries its parents until it finds one that can be listed.
func (fm *FileManager) loadDirectoryWithParentFallback(path string) {
	fm.loadDirectory(path, true)
}

func (fm *FileManager) loadDirectory(path string, allowParentFallback bool) {
	fm.loadDirectoryWithNavigation(path, allowParentFallback, directoryNavigation{})
}

func (fm *FileManager) loadDirectoryWithNavigation(path string, allowParentFallback bool, navigation directoryNavigation) {
	fm.cancelCompare()
	path = canonicalNavigationHistoryPath(path)
	fm.clearStatusNotice()
	currentPath := fm.GetCurrentPath()
	previousListingState := fm.directoryListingStateAfterCanceledRefresh()

	// A refresh replaces the list wholesale. Keep the surrounding entries as
	// a transient fallback before starting the asynchronous read, so a cursor
	// on a file which disappeared since the watcher's last update does not
	// unexpectedly land on the first row. Prefer the following row on a tie:
	// it occupies the deleted row's former screen position after the refresh.
	var refreshCursorNeighbors []string
	if currentPath != "" && currentPath == path {
		refreshCursorNeighbors = fm.cursorNeighborPaths()
	}

	// Save current cursor position before changing directory
	// Skip saving if already saved manually (e.g., during refresh)
	if currentPath != "" && currentPath != path {
		fm.SaveCursorPosition(currentPath)
	}

	// Stop current directory watcher if running
	if fm.dirWatcher != nil {
		fm.dirWatcher.Stop()
	}

	// Store the previous directory for parent navigation logic
	previousPath := currentPath
	debugPrint("FileManager: LoadDirectory start path=%s previous=%s fallback=%t focused=%s active=%t", path, previousPath, allowParentFallback, focusedObjectLabel(fm.window), fm.windowActive)
	if fm.directoryLoader == nil {
		fm.directoryLoader = browser.NewDirectoryLoader()
	}
	handle := fm.directoryLoader.Begin()

	// Capture the sort config on the UI thread: fm.state is mutated by the
	// sort dialog on the UI thread, so the background goroutine below must
	// never read it directly (that would be a data race).
	sortCfg := fm.state.EffectiveSort(fm.config.UI.Sort)
	cacheDisplayed := currentPath != "" && currentPath != path &&
		fm.displayCachedDirectory(path, previousPath, sortCfg, refreshCursorNeighbors)
	if cacheDisplayed {
		fm.acceptDirectoryNavigation(previousPath, path, navigation)
	}

	if !cacheDisplayed {
		// Beginning a newer read cancels any revalidation that owned the current
		// cached view. If this read is canceled or fails, that old view is stale,
		// not still refreshing.
		fm.setDirectoryListingState(previousListingState)
		// Indicate busy and block input while no useful target listing is ready.
		if fm.busy != nil {
			// A repeated navigation reuses the existing busy input guard. Keep its
			// cancel callback generation-independent so Escape always cancels the
			// newest load rather than the handle that first created the guard.
			fm.busy.Begin(fmt.Sprintf("Loading %s...", path), fm.cancelActiveDirectoryLoad)
		}
	}

	// Load directory asynchronously to avoid blocking UI (applies to both local and remote paths)
	go fm.loadDirectoryAsync(handle, path, previousPath, sortCfg, allowParentFallback, refreshCursorNeighbors, directoryLoadPresentation{
		cacheDisplayed:       cacheDisplayed,
		previousListingState: previousListingState,
		navigation:           navigation,
	})
}

func (fm *FileManager) displayCachedDirectory(path string, previousPath string, sortCfg config.SortConfig, cursorNeighbors []string) bool {
	// Keep the original retry path until a real read succeeds when the
	// requested destination is also on an unassigned drive.
	if fm.directoryListingState == directoryListingDriveUnavailable && fileinfo.CurrentDriveLetters().MissingDrive(path) != "" {
		return false
	}
	snapshot, ok := fm.ensureDirectoryCache().Get(path)
	if !ok {
		return false
	}
	files := snapshot.Files
	if snapshot.Sort != sortCfg {
		files = browser.SortFiles(files, sortCfg)
	}
	if fm.busy != nil {
		fm.busy.End()
	}
	fm.setDirectoryListingState(directoryListingCachedRefreshing)
	fm.applyDirectoryListing(path, files, snapshot.Storage, snapshot.StorageKnown, sortCfg, previousPath, cursorNeighbors, "")
	if previousPath != "" && previousPath != path {
		fm.recordNavigationHistory(previousPath)
	}
	fm.focusFileList("directory-cache-hit")
	debugPrint("FileManager: Directory cache hit path=%s files=%d", path, len(files))
	return true
}

type directoryLoadPresentation struct {
	cacheDisplayed       bool
	previousListingState directoryListingState
	navigation           directoryNavigation
}

// loadDirectoryAsync asks the widget-free loader to read a path in a
// background goroutine, then applies an accepted result on the main thread.
// refreshCursorNeighbors is supplied only for a same-directory reload.
func (fm *FileManager) loadDirectoryAsync(handle browser.DirectoryLoadHandle, path string, previousPath string, sortCfg config.SortConfig, allowParentFallback bool, cursorNeighbors []string, presentation directoryLoadPresentation) {
	requestedPath := path
	discarded := func(err error) bool {
		if handle.Context != nil && handle.Context.Err() != nil {
			debugPrint("FileManager: LoadDirectory canceled id=%d err=%v", handle.ID, handle.Context.Err())
			return true
		}
		if err != nil && errors.Is(err, context.Canceled) {
			debugPrint("FileManager: LoadDirectory canceled id=%d err=%v", handle.ID, err)
			return true
		}
		if fm.directoryLoader == nil || !fm.directoryLoader.Active(handle.ID) {
			debugPrint("FileManager: LoadDirectory stale id=%d path=%s", handle.ID, fm.GetCurrentPath())
			return true
		}
		return false
	}

	// Keep the busy overlay naming the ancestor currently being probed as the
	// fallback walk advances, instead of the (already-rejected) requested
	// path. This callback runs on the background goroutine, so the overlay
	// mutation itself must be dispatched through fyne.Do.
	onCandidate := func(candidate string) {
		fyne.Do(func() {
			if discarded(nil) {
				return
			}
			if fm.busy != nil {
				fm.busy.UpdateText(fmt.Sprintf("Loading %s...", candidate))
			}
		})
	}
	result, err := fm.directoryLoader.Load(handle, browser.DirectoryLoadRequest{
		Path:                path,
		AllowParentFallback: allowParentFallback,
		Sort:                sortCfg,
	}, onCandidate)
	if err != nil {
		if discarded(err) {
			return
		}
		log.Printf("Error reading directory: %v", err)
		fyne.Do(func() {
			if !fm.directoryLoader.Finish(handle.ID) {
				return
			}
			fm.handleDirectoryLoadError(requestedPath, previousPath, presentation, err, fileinfo.CurrentDriveLetters())
		})
		return
	}
	if discarded(nil) {
		return
	}

	path = result.Path
	if result.StorageErr != nil {
		debugPrint("FileManager: Storage info unavailable for %s: %v", path, result.StorageErr)
	}

	// Apply UI updates on main thread
	fyne.Do(func() {
		if !fm.directoryLoader.Finish(handle.ID) {
			return
		}
		// Stop existing watcher (if any) before applying
		if fm.dirWatcher != nil {
			fm.dirWatcher.Stop()
		}

		if result.Path != result.RequestedPath {
			fm.ensureDirectoryCache().Delete(result.RequestedPath)
		}
		fm.ensureDirectoryCache().Put(browser.DirectorySnapshot{
			Path:         result.Path,
			Files:        result.Files,
			Storage:      result.Storage,
			StorageKnown: result.StorageErr == nil,
			Sort:         sortCfg,
		})

		preferredCursorPath := ""
		if presentation.cacheDisplayed && requestedPath == path {
			preferredCursorPath = fm.browserModel().CursorPath()
		}
		fm.setDirectoryListingState(directoryListingFresh)
		fm.applyDirectoryListing(path, result.Files, result.Storage, result.StorageErr == nil, sortCfg, previousPath, cursorNeighbors, preferredCursorPath)
		// Cache hits already recorded the move. A refresh that recovered at a
		// parent should not push the deleted folder back onto the Back stack.
		if !presentation.cacheDisplayed && presentation.navigation.kind != directoryNavigationRefresh {
			if previousPath != "" && previousPath != path {
				fm.recordNavigationHistory(previousPath)
			}
			fm.acceptDirectoryNavigation(previousPath, path, presentation.navigation)
		}
		if result.UsedParentFallback {
			fm.showStatusNotice(parentFallbackStatusNotice(result.RequestedPath, path))
			debugPrint("FileManager: LoadDirectory fallback requested=%s opened=%s", result.RequestedPath, path)
		}

		// Hide busy only now that list state and cursor are rendered-ready,
		// so input stays blocked until the new listing is actually usable.
		if fm.busy != nil {
			fm.busy.End()
		}

		// Restart watcher with appropriate interval when the provider can be watched.
		if fm.dirWatcher != nil && fm.shouldWatchPath(path) {
			fm.dirWatcher.SetPollInterval(fm.pollIntervalForPath(path))
			fm.dirWatcher.Start()
		}
		fm.focusFileList("directory-load-success")
		debugPrint("FileManager: LoadDirectory done path=%s previous=%s files=%d cursor=%s index=%d focused=%s active=%t", path, previousPath, fm.FileCount(), fm.browserModel().CursorPath(), fm.GetCurrentCursorIndex(), focusedObjectLabel(fm.window), fm.windowActive)
	})
}

// A failed read of the displayed folder invalidates its rows. A failed move
// to a different, uncached folder leaves the previous listing in place.
func (fm *FileManager) handleDirectoryLoadError(path, previousPath string, presentation directoryLoadPresentation, err error, drives fileinfo.DriveLetters) {
	if fm.busy != nil {
		fm.busy.End()
	}
	if !presentation.cacheDisplayed {
		fm.rejectDirectoryNavigation(presentation.navigation)
	}

	if presentation.cacheDisplayed || path == previousPath {
		if drive := drives.MissingDrive(path); drive != "" {
			fm.ensureDirectoryCache().Delete(path)
			fm.setDirectoryListingState(directoryListingDriveUnavailable)
			fm.applyDirectoryListing(path, nil, fileinfo.StorageInfo{}, false, fm.browserModel().Sort(), previousPath, nil, "")
			if fm.unavailableDriveLabel != nil {
				fm.unavailableDriveLabel.SetText("Drive " + drive + " is unavailable.\nReconnect and refresh, or open another folder.")
				fm.unavailableDriveLabel.Show()
			}
			fm.focusFileList("drive-unavailable")
			return
		}
		if fileinfo.IsNotExist(err) {
			fm.ensureDirectoryCache().Delete(path)
		}
		fm.setDirectoryListingState(directoryListingCachedStale)
		fm.ShowMessageDialog("Could not refresh folder", err.Error())
		return
	}

	fm.setDirectoryListingState(presentation.previousListingState)
	fm.ShowMessageDialog("Could not open folder", err.Error())
	if previousPath != "" {
		fm.setPathDisplay(previousPath)
		if presentation.previousListingState == directoryListingFresh && fm.dirWatcher != nil && fm.shouldWatchPath(previousPath) {
			fm.dirWatcher.SetPollInterval(fm.pollIntervalForPath(previousPath))
			fm.dirWatcher.Start()
		}
	}
}

// applyDirectoryListing replaces one complete listing and restores a useful
// cursor. preferredCursorPath is used when a user moved within a provisional
// cached listing while its real read was running.
func (fm *FileManager) applyDirectoryListing(path string, files []fileinfo.FileInfo, storage fileinfo.StorageInfo, storageKnown bool, sortCfg config.SortConfig, previousPath string, cursorNeighbors []string, preferredCursorPath string) {
	fm.browserModel().ReplaceDirectory(path, files, storage, storageKnown, sortCfg)
	fm.dismissIncrementalSearchIfActive()
	fm.setPathDisplay(path)
	loadedFiles := fm.GetFiles()

	if index := fm.directoryCursorIndex(loadedFiles, path, previousPath, cursorNeighbors, preferredCursorPath); index >= 0 {
		fm.SetCursorByIndex(index)
	} else {
		fm.browserModel().SetCursorPath("")
	}

	// Content was replaced: refresh before the cursor scroll (see
	// refreshListAndCursor) and re-query the list length even when empty.
	fm.refreshListAndCursor()
	fm.updateStatusBar()
}

// directoryCursorIndex chooses a row without changing the list or cursor.
// Cursor memory is touched only when neither a preferred path nor parent
// navigation determines the position, matching normal history restoration.
func (fm *FileManager) directoryCursorIndex(files []fileinfo.FileInfo, path, previousPath string, neighbors []string, preferredPath string) int {
	if len(files) == 0 {
		return -1
	}
	if index := directoryFilePathIndex(files, preferredPath); index >= 0 {
		return index
	}
	if isParentDirectoryNavigation(previousPath, path) {
		if index := directoryFileNameIndex(files, fileinfo.BaseName(previousPath)); index >= 0 {
			return index
		}
		return 0
	}
	if index := directoryFileNameIndex(files, fm.restoreCursorPosition(path)); index >= 0 {
		return index
	}
	// Try the nearest neighbor without allocating. If the directory was
	// replaced since the previous listing, index the remaining candidates once.
	if len(neighbors) > 0 {
		if index := directoryFilePathIndex(files, neighbors[0]); index >= 0 {
			return index
		}
	}
	if len(neighbors) > 1 {
		indices := make(map[string]int, len(files))
		for i := range files {
			indices[files[i].Path] = i
		}
		for _, neighbor := range neighbors[1:] {
			if index, ok := indices[neighbor]; ok {
				return index
			}
		}
	}
	return 0
}

func directoryFilePathIndex(files []fileinfo.FileInfo, path string) int {
	if path == "" {
		return -1
	}
	for i, file := range files {
		if file.Path == path {
			return i
		}
	}
	return -1
}

func directoryFileNameIndex(files []fileinfo.FileInfo, name string) int {
	if name == "" {
		return -1
	}
	for i, file := range files {
		if file.Name == name {
			return i
		}
	}
	return -1
}

func isParentDirectoryNavigation(previousPath, path string) bool {
	return previousPath != "" && previousPath != path && fileinfo.ParentPath(previousPath) == path
}

// cursorNeighborPaths returns the ordinary files nearest to the cursor in
// the current visible order. The row after the cursor is considered before
// the row before it for an equal distance, preserving the on-screen position
// when the cursor's row is removed by a refresh. Deleted rows and the parent
// entry cannot be useful cursor restoration targets after a reload.
func (fm *FileManager) cursorNeighborPaths() []string {
	return fm.browserModel().CursorNeighborPaths()
}

func (fm *FileManager) cancelActiveDirectoryLoad() {
	if fm.directoryLoader == nil || !fm.directoryLoader.CancelActive() {
		return
	}
	if fm.busy != nil {
		fm.busy.End()
	}
	currentPath := fm.GetCurrentPath()
	if fm.directoryListingState == directoryListingFresh && fm.dirWatcher != nil && fm.shouldWatchPath(currentPath) {
		fm.dirWatcher.SetPollInterval(fm.pollIntervalForPath(currentPath))
		fm.dirWatcher.Start()
	}
	fm.focusFileList("directory-load-cancel")
	debugPrint("FileManager: LoadDirectory cancel path=%s", currentPath)
}

// pollIntervalForPath returns the recommended watcher polling interval for a path.
// Remote (SMB) paths get a longer interval to reduce load/latency impact.
func (fm *FileManager) pollIntervalForPath(p string) time.Duration {
	if fileinfo.IsArchivePath(p) {
		return 0
	}
	if strings.HasPrefix(strings.ToLower(p), "smb://") {
		return 4 * time.Second
	}
	return 2 * time.Second
}

func (fm *FileManager) shouldWatchPath(p string) bool {
	if fileinfo.IsArchivePath(p) {
		return false
	}
	vfs, _, err := fileinfo.ResolveRead(p)
	if err != nil {
		return false
	}
	defer fileinfo.CloseVFS(vfs)
	return vfs.Capabilities().Watch
}
