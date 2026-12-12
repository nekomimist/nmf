package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestSplitDisplayPath(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantParent string
		wantLeaf   string
	}{
		{name: "windows nested", path: `C:\Users\hiro\src\nmf`, wantParent: `C:\Users\hiro\src\`, wantLeaf: `nmf`},
		{name: "windows root", path: `C:\`, wantParent: ``, wantLeaf: `C:\`},
		{name: "unix nested", path: "/home/neko/projects/nmf", wantParent: "/home/neko/projects/", wantLeaf: "nmf"},
		{name: "unix root", path: "/", wantParent: "", wantLeaf: "/"},
		{name: "smb nested", path: "smb://fileserver/share/docs", wantParent: "smb://fileserver/share/", wantLeaf: "docs"},
		{name: "smb share root", path: "smb://fileserver/share", wantParent: "smb://fileserver/", wantLeaf: "share"},
		{name: "archive root", path: "/tmp/bundle.zip!/", wantParent: "/tmp/", wantLeaf: "bundle.zip!/"},
		{name: "archive nested", path: "/tmp/bundle.zip!/src/ui", wantParent: "/tmp/bundle.zip!/src/", wantLeaf: "ui"},
		{name: "explicit archive root", path: "nmf-archive:%2Ftmp%2Fbundle.bin!/", wantParent: "/tmp/", wantLeaf: "bundle.bin!/"},
		{name: "explicit archive nested", path: "nmf-archive:%2Ftmp%2Fbundle.bin!/src/ui", wantParent: "/tmp/bundle.bin!/src/", wantLeaf: "ui"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotParent, gotLeaf := splitDisplayPath(tt.path)
			if gotParent != tt.wantParent || gotLeaf != tt.wantLeaf {
				t.Fatalf("splitDisplayPath(%q) = (%q, %q), want (%q, %q)",
					tt.path, gotParent, gotLeaf, tt.wantParent, tt.wantLeaf)
			}
		})
	}
}

func TestPathSchemeBadge(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{path: `C:\Users\hiro\src\nmf`, want: ""},
		{path: "/home/neko", want: ""},
		{path: "smb://server/share/dir", want: "SMB"},
		{path: "/tmp/archive.zip!/", want: "ZIP"},
		{path: "/tmp/release.tar.gz!/bin", want: "TAR"},
		{path: "/tmp/book.epub!/META-INF", want: "EPUB"},
	}

	for _, tt := range tests {
		if got := pathSchemeBadge(tt.path); got != tt.want {
			t.Fatalf("pathSchemeBadge(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestPathBarElidesLeadingParentAndPreservesLeaf(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	longPath := `C:\Users\hiro\workspace\very-long-intermediate-directory\another-nested-folder\nmf-target`
	bar := NewPathBar(longPath, nil)
	bar.Resize(fyne.NewSize(220, bar.MinSize().Height))

	if bar.MinSize().Width != 0 {
		t.Fatalf("PathBar min width = %v, want 0 so long paths never expand the window", bar.MinSize().Width)
	}
	if bar.leafText.Text != "nmf-target" {
		t.Fatalf("leafText = %q, want preserved leaf %q", bar.leafText.Text, "nmf-target")
	}
	if !strings.HasPrefix(bar.parentText.Text, "...") {
		t.Fatalf("parentText = %q, want leading ellipsis for narrow width", bar.parentText.Text)
	}
}

func TestPathBarTapInvokesCallback(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	tapped := 0
	bar := NewPathBar("/tmp/demo", func() { tapped++ })
	test.Tap(bar)
	if tapped != 1 {
		t.Fatalf("tap count = %d, want 1", tapped)
	}
}

func TestChromeBarAccentTogglesWithoutChangingMinHeight(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	label := widget.NewLabel("header")
	bar := NewChromeBar(container.NewThemeOverride(label, app.Settings().Theme()), ChromeBarDividerBottom, 2, 2, 6, 6)
	beforeHeight := bar.MinSize().Height
	beforeTheme := label.Theme()

	bar.SetAccentActive(true)
	if !bar.IsAccentActive() {
		t.Fatal("expected chrome bar accent active")
	}
	if _, _, _, alpha := bar.accentLine.FillColor.RGBA(); alpha == 0 {
		t.Fatal("active accent line is transparent")
	}
	if got := bar.MinSize().Height; got != beforeHeight {
		t.Fatalf("min height with accent = %v, want unchanged %v", got, beforeHeight)
	}

	bar.SetAccentActive(false)
	if bar.IsAccentActive() {
		t.Fatal("expected chrome bar accent inactive")
	}
	if _, _, _, alpha := bar.accentLine.FillColor.RGBA(); alpha != 0 {
		t.Fatal("inactive accent line is visible")
	}
	if label.Theme() != beforeTheme {
		t.Fatal("toggling the accent reapplied the toolbar theme")
	}
}

func TestStatusChipTogglesToneAndTap(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	tapped := 0
	chip := NewStatusChip("Name ↑", StatusChipNeutral, func() { tapped++ })
	test.Tap(chip)
	if tapped != 1 {
		t.Fatalf("tap count = %d, want 1", tapped)
	}

	chip.SetState("Mark: 2 (4.0 KB)", StatusChipAccent)
	if chip.Text() != "Mark: 2 (4.0 KB)" || chip.Tone() != StatusChipAccent {
		t.Fatalf("chip state = (%q, %v), want accent mark state", chip.Text(), chip.Tone())
	}

	passive := NewStatusChip("Mark: 1", StatusChipAccent, nil)
	passive.Refresh()
	if passive.background.StrokeWidth != 0 {
		t.Fatalf("passive accent chip stroke width = %v, want 0", passive.background.StrokeWidth)
	}

	capped := NewStatusChip("Filter: **/*.{ts,tsx,js,jsx,mjs,cjs,json,yaml}", StatusChipAccent, func() {})
	capped.SetMaxWidth(140)
	if got := capped.MinSize().Width; got > 140 {
		t.Fatalf("capped chip min width = %v, want <= 140", got)
	}
	capped.Resize(fyne.NewSize(140, capped.MinSize().Height))
	if !strings.HasSuffix(capped.label.Text, "...") {
		t.Fatalf("capped chip rendered text = %q, want ellipsis truncation", capped.label.Text)
	}

	baseFill := capped.background.FillColor
	capped.MouseIn(nil)
	if capped.background.FillColor == baseFill {
		t.Fatal("interactive accent chip should visually respond to hover")
	}
	capped.SetInteractive(false)
	if capped.hovered || capped.background.FillColor != baseFill {
		t.Fatal("disabling interactivity should clear hover state")
	}
}
