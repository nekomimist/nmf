package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/browser"
	"nmf/internal/fileinfo"
	"nmf/internal/keymanager"
)

func TestUnavailableDriveClearsListingAndCanRetry(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	dir := t.TempDir()
	drive := strings.ToUpper(filepath.VolumeName(dir))
	if len(drive) != 2 {
		t.Skip("test requires a drive-letter temp directory")
	}
	if err := os.WriteFile(filepath.Join(dir, "before"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	fm := newParentFallbackTestFileManager(directoryLoadingTestState())
	fm.unavailableDriveLabel = widget.NewLabel("")
	sortCfg := fm.browser.Sort()
	fm.loadDirectoryAsync(fm.directoryLoader.Begin(), dir, "", sortCfg, false, nil, directoryLoadPresentation{})
	fm.ToggleFileSelection(filepath.Join(dir, "before"))

	// Simulate the temporary directory's drive being removed after its listing
	// was cached. The directory on disk stands in for the reconnected device.
	disconnected := fileinfo.DriveLetters(1) << ('C' - 'A')
	if drive == "C:" {
		disconnected = 1 << ('D' - 'A')
	}
	refresh := directoryLoadPresentation{navigation: directoryNavigation{kind: directoryNavigationRefresh}}
	fm.handleDirectoryLoadError(dir, dir, refresh, os.ErrNotExist, disconnected)
	if fm.GetCurrentPath() != dir || fm.FileCount() != 0 || len(fm.GetSelectedFiles()) != 0 || fm.browser.CursorPath() != "" {
		t.Fatalf("disconnected path = %q, rows = %d, marks = %v, cursor = %q", fm.GetCurrentPath(), fm.FileCount(), fm.GetSelectedFiles(), fm.browser.CursorPath())
	}
	if _, ok := fm.directoryCache.Get(dir); ok || fm.directoryListingState != directoryListingDriveUnavailable {
		t.Fatalf("disconnected cache hit = %t, listing state = %d", ok, fm.directoryListingState)
	}
	if !fm.unavailableDriveLabel.Visible() || !strings.Contains(fm.unavailableDriveLabel.Text, "Drive "+drive+" is unavailable.") {
		t.Fatalf("missing unavailable-drive message for %s", drive)
	}
	for _, command := range []string{
		keymanager.CommandRefresh,
		keymanager.CommandHome,
		keymanager.CommandHistoryBack,
		keymanager.CommandHistoryShow,
		keymanager.CommandPathEdit,
		keymanager.CommandTreeShow,
		keymanager.CommandDirectoryJumpShow,
	} {
		if !fm.mainScreenCommandAllowed(command) {
			t.Errorf("unavailable drive blocked %s", command)
		}
	}
	for _, command := range []string{
		keymanager.CommandParentDirectory,
		keymanager.CommandRootDirectory,
		keymanager.CommandCopyShow,
	} {
		if fm.mainScreenCommandAllowed(command) {
			t.Errorf("unavailable drive allowed %s", command)
		}
	}

	if err := os.Rename(filepath.Join(dir, "before"), filepath.Join(dir, "after")); err != nil {
		t.Fatal(err)
	}
	fm.loadDirectoryAsync(fm.directoryLoader.Begin(), dir, dir, sortCfg, true, nil, refresh)
	if !slices.Equal(namesOf(fm.GetFiles()), []string{"..", "after"}) || fm.directoryListingState != directoryListingFresh || fm.unavailableDriveLabel.Visible() {
		t.Fatalf("retry rows = %v, listing state = %d, unavailable message visible = %t", namesOf(fm.GetFiles()), fm.directoryListingState, fm.unavailableDriveLabel.Visible())
	}
}

func unassignedDriveRoot(t *testing.T) string {
	t.Helper()
	drives := fileinfo.CurrentDriveLetters()
	for letter := 'Z'; letter >= 'A'; letter-- {
		root := string(letter) + `:\`
		if drives.MissingDrive(root) != "" {
			return root
		}
	}
	t.Skip("no known unassigned drive letter")
	return ""
}

func TestRefreshUnassignedWindowsDrive(t *testing.T) {
	path := filepath.Join(unassignedDriveRoot(t), "folder")
	app := test.NewApp()
	defer app.Quit()
	fm := newParentFallbackTestFileManager(directoryLoadingTestState())
	fm.browser.SetPath(path)
	fm.window = app.NewWindow("unassigned drive")
	refresh := directoryLoadPresentation{navigation: directoryNavigation{kind: directoryNavigationRefresh}}
	fm.loadDirectoryAsync(fm.directoryLoader.Begin(), path, path, fm.browser.Sort(), true, nil, refresh)
	if fm.directoryListingState != directoryListingDriveUnavailable || fm.GetCurrentPath() != path || fm.window.Canvas().Overlays().Top() != nil {
		t.Fatalf("path = %q, state = %d, overlay = %T", fm.GetCurrentPath(), fm.directoryListingState, fm.window.Canvas().Overlays().Top())
	}
}

func TestUnavailableDriveKeepsRetryPathAfterCachedParentFails(t *testing.T) {
	parent := filepath.Join(unassignedDriveRoot(t), "Photos")
	current := filepath.Join(parent, "Trip")
	app := test.NewApp()
	defer app.Quit()
	fm := newParentFallbackTestFileManager(directoryLoadingTestState())
	fm.window = app.NewWindow("unavailable drive")
	fm.browser.SetPath(current)
	fm.setDirectoryListingState(directoryListingDriveUnavailable)
	sortCfg := fm.browser.Sort()
	cache := fm.ensureDirectoryCache()
	cache.Put(browser.DirectorySnapshot{Path: parent, Sort: sortCfg})

	presentation := directoryLoadPresentation{previousListingState: fm.directoryListingState}
	presentation.cacheDisplayed = fm.displayCachedDirectory(parent, current, sortCfg, nil)
	fm.loadDirectoryAsync(fm.directoryLoader.Begin(), parent, current, sortCfg, false, nil, presentation)
	if fm.GetCurrentPath() != current || fm.directoryListingState != directoryListingDriveUnavailable {
		t.Fatalf("failed navigation left retry path %q and state %d, want %q and unavailable", fm.GetCurrentPath(), fm.directoryListingState, current)
	}

	available := t.TempDir()
	cache.Put(browser.DirectorySnapshot{Path: available, Sort: sortCfg})
	if !fm.displayCachedDirectory(available, current, sortCfg, nil) {
		t.Fatal("cache miss for an available destination")
	}
}

func TestHistoryBackSkipsMissingDrivesWhenDriveUnavailable(t *testing.T) {
	const onlyC fileinfo.DriveLetters = 1 << ('C' - 'A')
	normal := directoryNavigation{}

	fm := &FileManager{directoryListingState: directoryListingFresh}
	fm.acceptDirectoryNavigation(`C:\work`, `G:\a`, normal)
	fm.acceptDirectoryNavigation(`G:\a`, `G:\b`, normal)
	fm.acceptDirectoryNavigation(`G:\b`, `G:\c`, normal)

	// While fresh, Back preserves missing-drive entries on the stack.
	target, ok := fm.nextNavigationBackTarget(onlyC)
	if !ok || target != `G:\b` || !slices.Equal(fm.navigationBackStack, []string{`C:\work`, `G:\a`, `G:\b`}) {
		t.Fatalf("fresh back target = (%q, %t), stack = %v", target, ok, fm.navigationBackStack)
	}

	// Once on the unavailable-drive screen, Back skips consecutive entries on
	// unassigned drives until it reaches an available target.
	fm.directoryListingState = directoryListingDriveUnavailable
	target, ok = fm.nextNavigationBackTarget(onlyC)
	if !ok || target != `C:\work` || !slices.Equal(fm.navigationBackStack, []string{`C:\work`}) {
		t.Fatalf("unavailable back target = (%q, %t), stack = %v", target, ok, fm.navigationBackStack)
	}

	// If every remaining entry is on a missing drive, Back empties the stack.
	fm = &FileManager{directoryListingState: directoryListingDriveUnavailable}
	fm.acceptDirectoryNavigation(`G:\only`, `G:\current`, normal)
	target, ok = fm.nextNavigationBackTarget(onlyC)
	if ok || target != "" || len(fm.navigationBackStack) != 0 {
		t.Fatalf("all-missing back target = (%q, %t), stack = %v", target, ok, fm.navigationBackStack)
	}

	// Exercise HistoryBack directly against a real unassigned Windows drive letter.
	drives := fileinfo.CurrentDriveLetters()
	for letter := 'Z'; letter >= 'A'; letter-- {
		missing := string(letter) + `:\folder`
		if drives.MissingDrive(missing) == "" {
			continue
		}
		fm = &FileManager{directoryListingState: directoryListingDriveUnavailable}
		fm.acceptDirectoryNavigation(missing, missing+`\sub`, normal)
		fm.HistoryBack()
		if len(fm.navigationBackStack) != 0 {
			t.Fatalf("HistoryBack left missing-drive entry on stack: %v", fm.navigationBackStack)
		}
		return
	}
}
