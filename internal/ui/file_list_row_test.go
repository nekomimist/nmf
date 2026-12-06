package ui

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/config"
)

func TestFileListRowKeepsFixedRendererObjectsAcrossUpdates(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := NewFileListRow(
		config.CursorStyleConfig{Type: "underline", Thickness: 2},
		color.NRGBA{R: 20, G: 30, B: 40, A: 255},
	)
	renderer := test.WidgetRenderer(row).(*fileListRowRenderer)
	before := append([]fyne.CanvasObject(nil), renderer.Objects()...)

	status := color.NRGBA{R: 0x22, G: 0xc5, B: 0x5e, A: 0x40}
	row.SetDecorations(
		&status,
		true,
		color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0x52},
		true,
		color.NRGBA{R: 7, G: 8, B: 9, A: 255},
	)
	renderer.Refresh()

	after := renderer.Objects()
	if len(after) != len(before) {
		t.Fatalf("renderer objects = %d, want %d", len(after), len(before))
	}
	for i := range before {
		if after[i] != before[i] {
			t.Fatalf("renderer object %d changed identity: before=%T after=%T", i, before[i], after[i])
		}
	}
	if got := nrgba(renderer.status.FillColor); got != status {
		t.Fatalf("status color = %#v, want %#v", got, status)
	}
	if got, want := nrgba(renderer.selection.FillColor), (color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0x52}); got != want {
		t.Fatalf("selection color = %#v, want %#v", got, want)
	}
	if got, want := nrgba(renderer.cursorBottom.FillColor), (color.NRGBA{R: 7, G: 8, B: 9, A: 255}); got != want {
		t.Fatalf("underline color = %#v, want %#v", got, want)
	}
	if got := nrgba(renderer.cursorTop.FillColor); got.A != 0 {
		t.Fatalf("non-underline cursor color = %#v, want transparent", got)
	}

	row.SetDecorations(nil, false, color.NRGBA{}, false, color.NRGBA{})
	renderer.Refresh()
	for name, objectColor := range map[string]color.Color{
		"status":           renderer.status.FillColor,
		"selection":        renderer.selection.FillColor,
		"cursorBackground": renderer.cursorBackground.FillColor,
		"cursorTop":        renderer.cursorTop.FillColor,
		"cursorBottom":     renderer.cursorBottom.FillColor,
		"cursorLeft":       renderer.cursorLeft.FillColor,
		"cursorRight":      renderer.cursorRight.FillColor,
	} {
		if got := nrgba(objectColor); got.A != 0 {
			t.Fatalf("%s color = %#v, want transparent", name, got)
		}
	}
}

func TestFileListRowRendererLayoutTracksResize(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := NewFileListRow(
		config.CursorStyleConfig{Type: "border", Thickness: 3},
		color.NRGBA{A: 255},
	)
	renderer := test.WidgetRenderer(row).(*fileListRowRenderer)

	for _, size := range []fyne.Size{
		fyne.NewSize(240, 24),
		fyne.NewSize(420, 36),
	} {
		row.Resize(size)

		for name, object := range map[string]fyne.CanvasObject{
			"content":          row.content,
			"status":           renderer.status,
			"selection":        renderer.selection,
			"cursorBackground": renderer.cursorBackground,
		} {
			if got := object.Size(); got != size {
				t.Fatalf("%s size after row resize to %v = %v", name, size, got)
			}
		}
		if got, want := renderer.cursorBottom.Position(), fyne.NewPos(0, size.Height-3); got != want {
			t.Fatalf("bottom cursor position after row resize to %v = %v, want %v", size, got, want)
		}
		if got, want := renderer.cursorRight.Position(), fyne.NewPos(size.Width-3, 0); got != want {
			t.Fatalf("right cursor position after row resize to %v = %v, want %v", size, got, want)
		}
		if got, want := renderer.cursorBottom.Size(), fyne.NewSize(size.Width, 3); got != want {
			t.Fatalf("bottom cursor size after row resize to %v = %v, want %v", size, got, want)
		}
		if got, want := renderer.cursorRight.Size(), fyne.NewSize(3, size.Height); got != want {
			t.Fatalf("right cursor size after row resize to %v = %v, want %v", size, got, want)
		}
	}
}

func TestFileListRowCursorStyles(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	cursorColor := color.NRGBA{R: 100, G: 110, B: 120, A: 200}
	tests := []struct {
		name             string
		style            string
		wantBackground   color.NRGBA
		wantTop          color.NRGBA
		wantBottom       color.NRGBA
		wantLeftAndRight color.NRGBA
	}{
		{
			name:       "underline",
			style:      "underline",
			wantBottom: cursorColor,
		},
		{
			name:             "border",
			style:            "border",
			wantTop:          cursorColor,
			wantBottom:       cursorColor,
			wantLeftAndRight: cursorColor,
		},
		{
			name:           "background",
			style:          "background",
			wantBackground: scaleAlpha(cursorColor, backgroundCursorAlphaScale),
		},
		{
			name:       "unsupported style falls back to underline",
			style:      "unknown",
			wantBottom: cursorColor,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := NewFileListRow(config.CursorStyleConfig{Type: tt.style, Thickness: 2}, color.NRGBA{A: 255})
			renderer := test.WidgetRenderer(row).(*fileListRowRenderer)
			row.SetDecorations(nil, false, color.NRGBA{}, true, cursorColor)
			renderer.Refresh()

			if got := nrgba(renderer.cursorBackground.FillColor); got != tt.wantBackground {
				t.Fatalf("background cursor color = %#v, want %#v", got, tt.wantBackground)
			}
			if got := nrgba(renderer.cursorTop.FillColor); got != tt.wantTop {
				t.Fatalf("top cursor color = %#v, want %#v", got, tt.wantTop)
			}
			if got := nrgba(renderer.cursorBottom.FillColor); got != tt.wantBottom {
				t.Fatalf("bottom cursor color = %#v, want %#v", got, tt.wantBottom)
			}
			if got := nrgba(renderer.cursorLeft.FillColor); got != tt.wantLeftAndRight {
				t.Fatalf("left cursor color = %#v, want %#v", got, tt.wantLeftAndRight)
			}
			if got := nrgba(renderer.cursorRight.FillColor); got != tt.wantLeftAndRight {
				t.Fatalf("right cursor color = %#v, want %#v", got, tt.wantLeftAndRight)
			}
		})
	}
}

func TestFileListRowSetCursorPreservesOtherDecorations(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := NewFileListRow(config.CursorStyleConfig{Type: "underline", Thickness: 2}, color.NRGBA{A: 255})
	renderer := test.WidgetRenderer(row).(*fileListRowRenderer)
	statusColor := color.NRGBA{R: 10, G: 20, B: 30, A: 80}
	selectionColor := color.NRGBA{R: 40, G: 50, B: 60, A: 100}
	cursorColor := color.NRGBA{R: 70, G: 80, B: 90, A: 255}
	row.SetDecorations(&statusColor, true, selectionColor, false, color.NRGBA{})

	row.SetCursor(true, cursorColor)
	renderer.Refresh()
	if got := nrgba(renderer.status.FillColor); got != statusColor {
		t.Fatalf("status after cursor enable = %#v, want %#v", got, statusColor)
	}
	if got := nrgba(renderer.selection.FillColor); got != selectionColor {
		t.Fatalf("selection after cursor enable = %#v, want %#v", got, selectionColor)
	}
	if got := nrgba(renderer.cursorBottom.FillColor); got != cursorColor {
		t.Fatalf("cursor after enable = %#v, want %#v", got, cursorColor)
	}

	row.SetCursor(false, cursorColor)
	renderer.Refresh()
	if got := nrgba(renderer.status.FillColor); got != statusColor {
		t.Fatalf("status after cursor disable = %#v, want %#v", got, statusColor)
	}
	if got := nrgba(renderer.selection.FillColor); got != selectionColor {
		t.Fatalf("selection after cursor disable = %#v, want %#v", got, selectionColor)
	}
	if got := nrgba(renderer.cursorBottom.FillColor); got.A != 0 {
		t.Fatalf("cursor after disable = %#v, want transparent", got)
	}
}

func TestFileListRowDecorationZOrder(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := NewFileListRow(config.CursorStyleConfig{Type: "background"}, color.NRGBA{A: 255})
	renderer := test.WidgetRenderer(row).(*fileListRowRenderer)
	objects := renderer.Objects()

	want := []fyne.CanvasObject{
		renderer.status,
		renderer.selection,
		renderer.cursorBackground,
		row.content,
		renderer.cursorTop,
		renderer.cursorBottom,
		renderer.cursorLeft,
		renderer.cursorRight,
	}
	if len(objects) != len(want) {
		t.Fatalf("renderer objects = %d, want %d", len(objects), len(want))
	}
	for i := range want {
		if objects[i] != want[i] {
			t.Fatalf("z-order object %d = %T, want %T", i, objects[i], want[i])
		}
	}
	if row.InfoLabel.Importance != widget.LowImportance {
		t.Fatalf("InfoLabel.Importance = %v, want LowImportance", row.InfoLabel.Importance)
	}
}

func TestFileListRowContentLayoutAppliesSideInsetsWithoutVerticalOverhead(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := NewFileListRow(config.CursorStyleConfig{Type: "underline", Thickness: 2}, color.NRGBA{A: 255})
	row.Resize(fyne.NewSize(400, 24))

	if got := row.Icon.Position().X; got != fileListRowSideInset {
		t.Fatalf("icon x = %v, want side inset %v", got, fileListRowSideInset)
	}
	infoRight := row.InfoLabel.Position().X + row.InfoLabel.Size().Width
	if want := float32(400) - fileListRowSideInset; infoRight != want {
		t.Fatalf("info right edge = %v, want %v", infoRight, want)
	}
	if row.NameLabel.Position().X < row.Icon.Position().X+row.Icon.Size().Width+fileListRowIconGap {
		t.Fatalf("name x = %v overlaps icon + gap", row.NameLabel.Position().X)
	}
	if got := row.MinSize().Height; got != max(row.Icon.MinSize().Height, max(row.NameLabel.MinSize().Height, row.InfoLabel.MinSize().Height)) {
		t.Fatalf("row min height = %v, want child max height without extra vertical padding", got)
	}
}

func nrgba(c color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

func BenchmarkFileListRowDecorationUpdate(b *testing.B) {
	app := test.NewApp()
	b.Cleanup(app.Quit)

	row := NewFileListRow(
		config.CursorStyleConfig{Type: "underline", Thickness: 2},
		color.NRGBA{A: 255},
	)
	window := app.NewWindow("benchmark")
	window.SetContent(row)
	row.Resize(fyne.NewSize(800, 24))
	cursorColor := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row.SetDecorations(nil, false, color.NRGBA{}, i%2 == 0, cursorColor)
	}
}

var benchmarkFileListMinSize fyne.Size

// BenchmarkFileListRowsMinSize measures the recursive layout work for the
// actual row object tree used by the file list. Keeping several visible rows
// in the tree makes Fyne layout allocation changes visible to the benchmark.
func BenchmarkFileListRowsMinSize(b *testing.B) {
	app := test.NewApp()
	b.Cleanup(app.Quit)

	const visibleRows = 40
	rows := make([]fyne.CanvasObject, visibleRows)
	for i := range rows {
		rows[i] = NewFileListRow(
			config.CursorStyleConfig{Type: "underline", Thickness: 2},
			color.NRGBA{A: 255},
		)
	}
	content := container.NewVBox(rows...)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkFileListMinSize = content.MinSize()
	}
}

// BenchmarkFileListViewportCapture measures a complete software repaint of a
// file-list viewport built from the production row widget.
func BenchmarkFileListViewportCapture(b *testing.B) {
	app := test.NewApp()
	b.Cleanup(app.Quit)

	list := widget.NewList(
		func() int { return 1000 },
		func() fyne.CanvasObject {
			return NewFileListRow(
				config.CursorStyleConfig{Type: "underline", Thickness: 2},
				color.NRGBA{A: 255},
			)
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			row := object.(*FileListRow)
			row.NameLabel.SetFile("representative-file-name.txt", color.NRGBA{A: 255}, false)
			row.InfoLabel.SetText("128 KiB  2026-08-29 12:34")
			row.SetCursor(id == 10, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		},
	)
	window := app.NewWindow("file-list repaint benchmark")
	window.SetContent(list)
	window.Resize(fyne.NewSize(1200, 800))
	window.Canvas().Capture() // warm renderer and text caches

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		window.Canvas().Capture()
	}
}
