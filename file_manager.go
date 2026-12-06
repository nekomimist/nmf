package main

import (
	"context"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/browser"
	"nmf/internal/config"
	"nmf/internal/fileinfo"
	"nmf/internal/jobs"
	"nmf/internal/keymanager"
	"nmf/internal/search"
	customtheme "nmf/internal/theme"
	"nmf/internal/ui"
	"nmf/internal/watcher"
)

// FileManager is the main file manager struct.
type FileManager struct {
	window                fyne.Window
	browser               *browser.Model
	fileList              *ui.FileList
	unavailableDriveLabel *widget.Label
	listArea              *fyne.Container
	fileListView          *ui.KeySink
	fileListItemHeight    float32
	windowHighlight       *ui.HighlightFrame
	headerBar             *ui.ChromeBar
	footerBar             *ui.ChromeBar
	windowActive          bool
	pathDisplay           *ui.PathBar
	statusLabel           *widget.Label
	statusBarView         *mainStatusBar
	cacheStatusBadge      *directoryCacheStatusBadge
	cacheStatusBadgeReady bool
	cacheStatusBadgeGen   uint64
	cursorRefreshSeq      uint64          // Diagnostic sequence for requested cursor refreshes
	cursorItemUpdateSeq   uint64          // Latest cursor refresh sequence observed by the list UpdateItem callback
	cursorMoveDirection   int             // Pending vertical cursor movement: -1 up, 0 none, +1 down
	cursorAnchor          cursorRowAnchor // Last visible row object for shell menu positioning
	fileDragPending       bool            // UI thread only; true while a native file drag callback is queued
	fileDragRunning       bool            // UI thread only; true while native DoDragDrop is running
	fileDragGeneration    uint64          // UI thread only; invalidated when a queued drag is canceled
	queueFileDragFn       func(func())
	startNativeFileDragFn func(uintptr, []string) error
	config                *config.Config
	lastFilter            *config.FilterEntry // This window's toggle-back pattern.
	state                 *config.State
	stateManager          *config.StateManager
	initialWindowSize     fyne.Size
	customTheme           *customtheme.CustomTheme                // Custom theme for colors
	keyManager            *keymanager.KeyManager                  // Keyboard input manager
	mainKeyHandler        *keymanager.MainScreenKeyHandler        // Main screen key handler (for canvas shortcut registration)
	dirWatcher            *watcher.DirectoryWatcher               // Directory change watcher
	searchOverlay         *ui.IncrementalSearchOverlay            // Incremental search overlay
	searchHandler         *keymanager.IncrementalSearchKeyHandler // Search key handler
	searchToken           keymanager.HandlerToken                 // Token of the pushed search handler
	searchMatchers        *search.Provider                        // Shared search matcher provider
	iconSvc               *fileinfo.IconService                   // Async icon service
	runtime               *ApplicationRuntime                     // Application-scoped services
	promptTargetID        uint64
	promptUnregister      func()
	transferDestSubID     uint64
	transferDestUnsub     func()
	destinationWidths     ui.DestinationWidthCache
	lifecycleMu           sync.Mutex
	closed                bool
	quitConfirmationOpen  bool
	busy                  *ui.BusyController
	commandErrorDialog    *ui.CommandErrorDialog
	bindingHelp           *ui.FileViewerDialog
	compareGeneration     uint64             // UI thread only
	compareCancel         context.CancelFunc // UI thread only
	directoryLoader       *browser.DirectoryLoader
	directoryCache        *browser.DirectoryCache
	directoryListingState directoryListingState
	navigationBackStack   []string
	viewerMu              sync.Mutex
	nextViewerID          uint64
	activeViewer          uint64
	viewerCancel          context.CancelFunc
	fileOperationMu       sync.Mutex
	nextFileOperationID   uint64
	activeFileOperationID uint64
	fileOperationCancel   context.CancelFunc
	shortcutCandidateFn   func(string) bool
	shortcutResolverFn    func(context.Context, string) (string, bool, error)
	shortcutDefaultOpenFn func(string) error

	fileListRows           map[int]*ui.FileListRow
	fileListRowAssignments map[*ui.FileListRow]fileListRowAssignment

	// Jobs indicator
	jobsButton *widget.Button
	jobsUnsub  func()

	// Transient non-modal notice displayed in the status bar.
	statusNotice           string
	statusNoticeGeneration uint64
}

func (fm *FileManager) beginViewerLoad() (uint64, context.Context) {
	fm.viewerMu.Lock()
	defer fm.viewerMu.Unlock()
	if fm.viewerCancel != nil {
		fm.viewerCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	fm.nextViewerID++
	fm.activeViewer = fm.nextViewerID
	fm.viewerCancel = cancel
	return fm.activeViewer, ctx
}

func (fm *FileManager) finishViewerLoad(id uint64) bool {
	fm.viewerMu.Lock()
	defer fm.viewerMu.Unlock()
	if fm.activeViewer != id {
		return false
	}
	fm.activeViewer = 0
	if fm.viewerCancel != nil {
		fm.viewerCancel()
		fm.viewerCancel = nil
	}
	return true
}

func (fm *FileManager) invalidateViewerLoad(id uint64) bool {
	fm.viewerMu.Lock()
	defer fm.viewerMu.Unlock()
	if id != 0 && fm.activeViewer != id {
		return false
	}
	fm.activeViewer = 0
	if fm.viewerCancel != nil {
		fm.viewerCancel()
		fm.viewerCancel = nil
	}
	return true
}

func (fm *FileManager) jobManager() *jobs.Manager {
	if fm != nil && fm.runtime != nil && fm.runtime.jobManager != nil {
		return fm.runtime.jobManager
	}
	return jobs.GetManager()
}

type cursorRowAnchor struct {
	path   string
	object fyne.CanvasObject
}

type fileListRowAssignment struct {
	index int
	path  string
}

// All live runtime-state mutations and scheduled captures run on the Fyne
// call thread. main closes the manager after the event loop returns.
func (fm *FileManager) scheduleStateSave() error {
	return fm.stateManager.ScheduleSave(fm.state, fyne.Do)
}

func (fm *FileManager) browserModel() *browser.Model {
	if fm.browser == nil {
		cfg := fm.config
		if cfg == nil {
			cfg = config.Default()
		}
		fm.browser = browser.New("", fm.state.EffectiveSort(cfg.UI.Sort), cfg.UI.ShowHiddenFiles)
	}
	return fm.browser
}

// Interface implementation for watcher.FileManager.
func (fm *FileManager) GetCurrentPath() string {
	return fm.browserModel().Path()
}

func (fm *FileManager) GetFiles() []fileinfo.FileInfo {
	return fm.browserModel().Files()
}

// GetUnfilteredFiles returns the complete current directory listing. The
// watcher uses this as its baseline so entries hidden by an active filter are
// not mistaken for newly added files.
func (fm *FileManager) GetUnfilteredFiles() []fileinfo.FileInfo {
	return fm.browserModel().WatcherFiles()
}

// ApplyChanges merges watcher-detected added/deleted/modified files into the
// current listing. The watcher marshals this call onto Fyne's main goroutine;
// the browser model itself owns and synchronizes the mutable list state.
func (fm *FileManager) ApplyChanges(added, deleted, modified []fileinfo.FileInfo) {
	if err := fm.browserModel().ApplyChanges(added, deleted, modified); err != nil {
		debugPrint("FileManager: Filter error: %v", err)
	}
	if fm.fileList != nil {
		fm.fileList.Refresh()
	}
	fm.updateStatusBar()
}
