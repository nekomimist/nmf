package ui

import (
	"image/color"
	"strings"
	"testing"

	fynetheme "fyne.io/fyne/v2/theme"

	"nmf/internal/fileinfo"
	"nmf/internal/search"
	customtheme "nmf/internal/theme"
)

type incrementalSearchTheme struct{}

func (incrementalSearchTheme) GetCustomColor(colorType string) color.NRGBA {
	switch colorType {
	case customtheme.ColorSearchOverlayBackground:
		return color.NRGBA{40, 40, 40, 240}
	case customtheme.ColorSearchOverlayForeground:
		return color.NRGBA{255, 255, 255, 255}
	default:
		return color.NRGBA{}
	}
}

func TestIncrementalSearchShowSelectsFirstFileWhenSearchIsEmpty(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{
		{Name: "alpha.txt"},
		{Name: "beta.txt"},
	}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})

	overlay.Show(nil)

	match := overlay.GetCurrentMatch()
	if match == nil {
		t.Fatal("expected empty search to select the first file")
	}
	if match.Name != "alpha.txt" {
		t.Fatalf("current match got %q, want alpha.txt", match.Name)
	}
}

func TestIncrementalSearchTypingUpdatesMatchDisplay(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{
		{Name: "alpha.txt"},
		{Name: "beta.txt"},
	}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})

	overlay.Show(nil)
	overlay.AddCharacter('b')

	text := overlay.searchLabel.Text
	if !strings.Contains(text, "Search: b [1/1]") {
		t.Fatalf("search display got %q, want typed term and match count", text)
	}
	match := overlay.GetCurrentMatch()
	if match == nil || match.Name != "beta.txt" {
		t.Fatalf("current match got %+v, want beta.txt", match)
	}
}

func TestIncrementalSearchMatchesAllQueryTokens(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{
		{Name: "project archive.txt"},
		{Name: "project docs.txt"},
		{Name: "archive logs.txt"},
	}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {}, search.NewPlainProvider())

	overlay.Show(nil)
	for _, r := range "archive project" {
		overlay.AddCharacter(r)
	}

	match := overlay.GetCurrentMatch()
	if match == nil || match.Name != "project archive.txt" {
		t.Fatalf("current match got %+v, want project archive.txt", match)
	}
	if overlay.matchCount() != 1 {
		t.Fatalf("matched files = %#v, want one match", overlay.matches)
	}
}

func TestIncrementalSearchBackspaceRemovesUTF8Rune(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{{Name: "日本語.txt"}}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})

	overlay.Show(nil)
	overlay.AddCharacter('日')
	overlay.AddCharacter('本')
	overlay.AddCharacter('語')
	overlay.RemoveLastCharacter()

	if got := overlay.GetSearchTerm(); got != "日本" {
		t.Fatalf("search term got %q, want %q", got, "日本")
	}
}

func TestIncrementalSearchLongMatchDoesNotExpandOverlayMinSize(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{
		{Name: strings.Repeat("long-name-", 80) + ".txt"},
	}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})

	before := overlay.GetContainer().MinSize().Width
	overlay.Show(nil)
	overlay.AddCharacter('l')
	after := overlay.GetContainer().MinSize().Width

	if after > before {
		t.Fatalf("overlay min width grew from %.2f to %.2f for long match name", before, after)
	}
}

func TestIncrementalSearchTextUsesExplicitContrastColor(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{{Name: "alpha.txt"}}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})

	got := color.NRGBAModel.Convert(overlay.searchLabel.Color).(color.NRGBA)
	want := color.NRGBA{255, 255, 255, 255}
	if got != want {
		t.Fatalf("search text color = %#v, want explicit contrast color %#v", got, want)
	}
}

func TestIncrementalSearchReleasesListingWhenHidden(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{{Name: "old"}}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})
	overlay.Show(nil)
	overlay.AddCharacter('o')
	overlay.HideAccepted()
	if overlay.allFiles != nil || overlay.matches != nil {
		t.Fatal("hidden overlay retained the previous directory listing")
	}
	overlay.UpdateFiles([]fileinfo.FileInfo{{Name: "new"}})
	overlay.Show(nil)
	if got := overlay.GetCurrentMatch(); got == nil || got.Name != "new" {
		t.Fatalf("reopened match = %v", got)
	}
}

func TestIncrementalSearchUsesPrimaryAccentAndErrorBorderOnNoMatch(t *testing.T) {
	overlay := NewIncrementalSearchOverlay([]fileinfo.FileInfo{
		{Name: "alpha.txt"},
	}, nil, incrementalSearchTheme{}, func(string, ...interface{}) {})

	overlay.Show(nil)
	wantPrimary := color.NRGBAModel.Convert(currentAppThemeColor(fynetheme.ColorNamePrimary))
	if got := color.NRGBAModel.Convert(overlay.background.StrokeColor); got != wantPrimary {
		t.Fatalf("border color with matches = %#v, want primary %#v", got, wantPrimary)
	}

	overlay.AddCharacter('z')
	wantError := color.NRGBAModel.Convert(currentAppThemeColor(fynetheme.ColorNameError))
	if got := color.NRGBAModel.Convert(overlay.background.StrokeColor); got != wantError {
		t.Fatalf("border color with no matches = %#v, want error %#v", got, wantError)
	}

	overlay.RemoveLastCharacter()
	if got := color.NRGBAModel.Convert(overlay.background.StrokeColor); got != wantPrimary {
		t.Fatalf("border color after clearing no-match = %#v, want primary %#v", got, wantPrimary)
	}
}
