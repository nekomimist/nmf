package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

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
	for _, command := range []string{keymanager.CommandRefresh, keymanager.CommandHome, keymanager.CommandHistoryBack, keymanager.CommandHistoryShow, keymanager.CommandPathEdit} {
		if !fm.mainScreenCommandAllowed(command) {
			t.Errorf("unavailable drive blocked %s", command)
		}
	}
	if fm.mainScreenCommandAllowed(keymanager.CommandCopyShow) {
		t.Fatal("unavailable drive allowed copy")
	}

	if err := os.Rename(filepath.Join(dir, "before"), filepath.Join(dir, "after")); err != nil {
		t.Fatal(err)
	}
	fm.loadDirectoryAsync(fm.directoryLoader.Begin(), dir, dir, sortCfg, true, nil, refresh)
	if !slices.Equal(namesOf(fm.GetFiles()), []string{"..", "after"}) || fm.directoryListingState != directoryListingFresh || fm.unavailableDriveLabel.Visible() {
		t.Fatalf("retry rows = %v, listing state = %d, unavailable message visible = %t", namesOf(fm.GetFiles()), fm.directoryListingState, fm.unavailableDriveLabel.Visible())
	}
}

func TestRefreshUnassignedWindowsDrive(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	drives := fileinfo.CurrentDriveLetters()
	for letter := 'Z'; letter >= 'A'; letter-- {
		path := string(letter) + `:\folder`
		if drives.MissingDrive(path) == "" {
			continue
		}
		fm := newParentFallbackTestFileManager(directoryLoadingTestState())
		fm.browser.SetPath(path)
		fm.window = app.NewWindow("unassigned drive")
		refresh := directoryLoadPresentation{navigation: directoryNavigation{kind: directoryNavigationRefresh}}
		fm.loadDirectoryAsync(fm.directoryLoader.Begin(), path, path, fm.browser.Sort(), true, nil, refresh)
		if fm.directoryListingState != directoryListingDriveUnavailable || fm.GetCurrentPath() != path || fm.window.Canvas().Overlays().Top() != nil {
			t.Fatalf("path = %q, state = %d, overlay = %T", fm.GetCurrentPath(), fm.directoryListingState, fm.window.Canvas().Overlays().Top())
		}
		return
	}
	t.Skip("no known unassigned drive letter")
}
