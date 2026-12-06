package main

import (
	"slices"
	"testing"

	"fyne.io/fyne/v2/test"

	"nmf/internal/fileinfo"
)

func TestNavigationCandidatesSurviveDriveDisconnect(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	const connected fileinfo.DriveLetters = 1<<('C'-'A') | 1<<('G'-'A')
	const disconnected fileinfo.DriveLetters = 1 << ('C' - 'A')
	current, other, pinned := "g:/current", "G:/open", "g:/pin"
	entries := []string{"c:/kept", "g:/visited", "smb://server/share"}
	state := directoryLoadingTestState()
	state.NavigationHistory.Entries = slices.Clone(entries)
	state.NavigationHistory.Pinned = []string{pinned}
	fm := &FileManager{window: app.NewWindow("current"), browser: newTestBrowser(testBrowserOptions{path: current}), state: state}
	otherWindow := &FileManager{window: app.NewWindow("other"), browser: newTestBrowser(testBrowserOptions{path: other})}
	fm.runtime = &ApplicationRuntime{windows: &fileManagerWindowRegistry{windows: []*FileManager{fm, otherWindow}}}

	for _, drives := range []fileinfo.DriveLetters{connected, disconnected, connected} {
		open, _ := fm.openPathsInWindows()
		history, _ := buildEnhancedNavigationHistoryPaths(current, open, state.NavigationHistory.Pinned, entries, drives)
		wantHistory := []string{current, other, pinned, entries[0], entries[1], entries[2]}
		if drives == disconnected {
			wantHistory = []string{entries[0], entries[2]}
		}
		if !slices.Equal(history, wantHistory) {
			t.Fatalf("history = %v, want %v", history, wantHistory)
		}
		var destinations []string
		for _, c := range fm.buildDestinationCandidates(drives) {
			destinations = append(destinations, c.Path)
		}
		wantDestinations := append([]string{other, current}, state.GetNavigationHistory()...)
		if drives == disconnected {
			wantDestinations = slices.DeleteFunc(wantDestinations, func(p string) bool { return disconnected.MissingDrive(p) != "" })
		}
		if !slices.Equal(destinations, wantDestinations) {
			t.Fatalf("destinations = %v, want %v", destinations, wantDestinations)
		}
	}
	if !slices.Equal(state.NavigationHistory.Entries, entries) || !slices.Equal(state.NavigationHistory.Pinned, []string{pinned}) {
		t.Fatal("building candidates changed persisted history")
	}
}

func TestBuildEnhancedNavigationHistoryPathsPlacesPinnedBeforeHistory(t *testing.T) {
	got, unpinRemoves := buildEnhancedNavigationHistoryPaths(
		"/current",
		[]string{"/open"},
		[]string{"/pinned", "/also-history"},
		[]string{"/history", "/also-history"},
		0,
	)
	want := []string{"/current", "/open", "/pinned", "/also-history", "/history"}
	if len(got) != len(want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("paths = %#v, want %#v", got, want)
		}
	}
	if !unpinRemoves["/pinned"] {
		t.Fatalf("unpinRemoves = %#v, want pinned-only path removable", unpinRemoves)
	}
	if unpinRemoves["/also-history"] {
		t.Fatalf("unpinRemoves = %#v, history-backed pinned path should remain visible", unpinRemoves)
	}
}

func TestBuildEnhancedNavigationHistoryPathsDeduplicatesEarlierSources(t *testing.T) {
	got, unpinRemoves := buildEnhancedNavigationHistoryPaths(
		"/same",
		[]string{"/same", "/open"},
		[]string{"/open", "/pinned"},
		[]string{"/same", "/pinned", "/history"},
		0,
	)
	want := []string{"/same", "/open", "/pinned", "/history"}
	if len(got) != len(want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("paths = %#v, want %#v", got, want)
		}
	}
	if len(unpinRemoves) != 0 {
		t.Fatalf("unpinRemoves = %#v, want none removable", unpinRemoves)
	}
}
