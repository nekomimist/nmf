package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/mattn/go-runewidth"

	"nmf/internal/config"
	"nmf/internal/fileinfo"
	"nmf/internal/keymanager"
	customtheme "nmf/internal/theme"
)

func TestViewerTextDisablesBinaryPreview(t *testing.T) {
	preview := &fileinfo.PreviewFile{
		Data:   []byte{0x00, 0x01, 'a'},
		Text:   "\x00\x01a",
		Binary: true,
	}

	got := viewerText(preview)
	if strings.Contains(got, "\x00") || !strings.Contains(got, "Binary file") {
		t.Fatalf("viewerText() = %q, want binary placeholder without raw NUL", got)
	}
}

func TestViewerTextEscapesNonPrintableText(t *testing.T) {
	preview := &fileinfo.PreviewFile{
		Text: "hello\x1b[31m\t日本語\nzero-width:\u200b\x7f",
	}

	got := viewerText(preview)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\u200b") || strings.Contains(got, "\x7f") {
		t.Fatalf("viewerText() = %q, want raw non-printable characters escaped", got)
	}
	for _, want := range []string{`hello\u001B[31m`, "\t日本語\n", `zero-width:\u200B\u007F`} {
		if !strings.Contains(got, want) {
			t.Fatalf("viewerText() = %q, want fragment %q", got, want)
		}
	}
}

func TestViewerTextKeepsIdeographicSpace(t *testing.T) {
	preview := &fileinfo.PreviewFile{
		Text: "a\u3000b",
	}

	got := viewerText(preview)
	if got != "a\u3000b" {
		t.Fatalf("viewerText() = %q, want ideographic space preserved", got)
	}
}

func TestViewerMarkdownRendersToTextGridText(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Text: "# Title\n\n- one\n- two\n\n```mermaid\ngraph TD\n```\n",
	})

	view := d.markdownView()
	grid, ok := view.(*fileViewerTextGrid)
	if !ok {
		t.Fatalf("markdownView() = %T, want *fileViewerTextGrid", view)
	}
	got := strings.Join(grid.lines, "\n")
	for _, want := range []string{"# Title", "- one", "- two", "```mermaid", "graph TD"} {
		if !strings.Contains(got, want) {
			t.Fatalf("markdownView() = %q, want fragment %q", got, want)
		}
	}
}

func TestViewerMarkdownFormatsPipeTables(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Text: "| Name | Size |\n| --- | ---: |\n| README | 12K |\n| 日本語 | 1K |\n",
	})

	grid := d.markdownView().(*fileViewerTextGrid)
	got := strings.Join(grid.lines, "\n")
	for _, want := range []string{"| Name", "| README", "| 日本語"} {
		if !strings.Contains(got, want) {
			t.Fatalf("markdown table text = %q, want fragment %q", got, want)
		}
	}
	if strings.Contains(got, "---:") {
		t.Fatalf("markdown table text = %q, want rendered separator instead of raw markdown delimiter", got)
	}
}

func TestViewerMarkdownFormatsFrontMatter(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Text: "---\nname: git-commit\ndescription: Handles commits\n---\n# Body\n",
	})

	grid := d.markdownView().(*fileViewerTextGrid)
	got := strings.Join(grid.lines, "\n")
	for _, want := range []string{"| Name", "| name", "| description", "git-commit", "Handles commits", "# Body"} {
		if !strings.Contains(got, want) {
			t.Fatalf("markdown front matter text = %q, want fragment %q", got, want)
		}
	}
	for _, line := range grid.lines {
		if strings.TrimSpace(line) == "---" {
			t.Fatalf("markdown front matter text = %q, want delimiters removed", got)
		}
	}
	if strings.HasPrefix(got, "----------------------------------------") {
		t.Fatalf("markdown front matter text = %q, want delimiters removed", got)
	}
}

func TestViewerMarkdownWrapsLongFrontMatterValues(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Text: "---\nname: git-commit\ndescription: Handles user requests to create git commits such as commit this and commit these changes without touching unrelated files\n---\n",
	})

	grid := d.markdownView().(*fileViewerTextGrid)
	got := strings.Join(grid.lines, "\n")
	if !strings.Contains(got, "| description | Handles user requests") {
		t.Fatalf("markdown front matter text = %q, want first description row", got)
	}
	if !strings.Contains(got, "|             | this and commit these changes") {
		t.Fatalf("markdown front matter text = %q, want wrapped continuation row", got)
	}
	assertViewerLinesWithinWidth(t, grid.lines, markdownTableTargetColumns)
}

func TestViewerMarkdownWrapsLongTableCells(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Text: "| Name | Description |\n| --- | --- |\n| git-commit | Handles user requests to create git commits such as commit this and commit these changes without touching unrelated files |\n",
	})

	grid := d.markdownView().(*fileViewerTextGrid)
	got := strings.Join(grid.lines, "\n")
	if !strings.Contains(got, "| git-commit | Handles user requests") {
		t.Fatalf("markdown table text = %q, want first table row", got)
	}
	if !strings.Contains(got, "|            | and commit these changes") {
		t.Fatalf("markdown table text = %q, want wrapped continuation row", got)
	}
	assertViewerLinesWithinWidth(t, grid.lines, markdownTableTargetColumns)
}

func assertViewerLinesWithinWidth(t *testing.T, lines []string, width int) {
	t.Helper()
	for _, line := range lines {
		if got := viewerTextGridLineWidth(line); got > width {
			t.Fatalf("line width = %d, want <= %d: %q", got, width, line)
		}
	}
}

func TestFileViewerTextGridTreatsEmptyTextAsOneLine(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("", nil, nil, nil)

	if grid.TotalLines() != 1 {
		t.Fatalf("TotalLines() = %d, want 1", grid.TotalLines())
	}
	if grid.CurrentLine() != 1 {
		t.Fatalf("CurrentLine() = %d, want 1", grid.CurrentLine())
	}
}

func TestFileViewerTextGridClampsMovement(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("1\n2\n3\n4\n5", nil, nil, nil)
	grid.visibleRows = 2

	grid.MoveRows(10)
	if grid.CurrentLine() != 5 {
		t.Fatalf("CurrentLine() after MoveRows(10) = %d, want 5", grid.CurrentLine())
	}
	grid.MoveRows(-10)
	if grid.CurrentLine() != 1 {
		t.Fatalf("CurrentLine() after MoveRows(-10) = %d, want 1", grid.CurrentLine())
	}
}

func TestFileViewerTextGridHorizontalScrollClampsAndSlices(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)
	grid.visibleRows = 1
	grid.visibleCols = 3

	grid.MoveColumns(2)
	if grid.CurrentColumn() != 3 {
		t.Fatalf("CurrentColumn() = %d, want 3", grid.CurrentColumn())
	}
	if got := grid.grid.Text(); got != "cde" {
		t.Fatalf("grid text after horizontal scroll = %q, want %q", got, "cde")
	}

	grid.MoveColumns(99)
	if grid.CurrentColumn() != 4 {
		t.Fatalf("CurrentColumn() after clamp = %d, want 4", grid.CurrentColumn())
	}
	if got := grid.grid.Text(); got != "def" {
		t.Fatalf("grid text after clamp = %q, want %q", got, "def")
	}
}

func TestFileViewerTextGridDoesNotDoublePadWideRunes(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	text := "aあ\u3000b"
	grid := newFileViewerTextGrid(text, nil, nil, nil)

	if got := grid.grid.Text(); got != text {
		t.Fatalf("grid text = %q, want wide runes without synthetic spaces %q", got, text)
	}

	row := grid.grid.Row(0)
	want := []rune{'a', 'あ', ' ', '\u3000', ' ', 'b'}
	if len(row.Cells) != len(want) {
		t.Fatalf("TextGrid cells = %d, want %d native display cells", len(row.Cells), len(want))
	}
	for col, r := range want {
		if got := row.Cells[col].Rune; got != r {
			t.Fatalf("TextGrid cell %d = %q, want %q", col, got, r)
		}
	}
}

func TestFileViewerTextGridHorizontalSliceKeepsNativeWideRuneCells(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("a日本b", nil, nil, nil)
	grid.visibleRows = 1
	grid.visibleCols = 4
	grid.MoveColumns(1)

	if got := grid.grid.Text(); got != "日本" {
		t.Fatalf("grid text after horizontal scroll = %q, want %q", got, "日本")
	}
	if got := len(grid.grid.Row(0).Cells); got != 4 {
		t.Fatalf("TextGrid cells after horizontal scroll = %d, want 4", got)
	}
}

func TestFileViewerTextGridToggleWrapResetsColumn(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)
	grid.visibleRows = 2
	grid.visibleCols = 3
	grid.MoveColumns(2)

	if !grid.ToggleWrap() {
		t.Fatal("ToggleWrap() = false, want true")
	}
	if grid.CurrentColumn() != 1 {
		t.Fatalf("CurrentColumn() = %d, want 1 after wrap", grid.CurrentColumn())
	}
	if got := grid.grid.Text(); got != "abc\ndef" {
		t.Fatalf("grid text in wrap mode = %q, want wrapped rows", got)
	}
}

func TestFileViewerTextGridWrapDoesNotSplitWideRune(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("ab日x", nil, nil, nil)
	grid.visibleRows = 2
	grid.visibleCols = 3

	grid.ToggleWrap()

	if got := grid.grid.Text(); got != "ab\n日x" {
		t.Fatalf("grid text in wrap mode = %q, want wide rune moved intact", got)
	}
	if got := len(grid.grid.Row(1).Cells); got != 3 {
		t.Fatalf("second wrapped row cells = %d, want 3", got)
	}
}

func TestFileViewerTextGridMinSizeDoesNotFollowVisibleLineWidth(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("short\n"+strings.Repeat("x", 200), nil, nil, nil)
	renderer := grid.CreateRenderer()
	before := renderer.MinSize()

	grid.MoveRows(1)
	after := renderer.MinSize()

	if before != after {
		t.Fatalf("MinSize() changed after moving visible text: before=%v after=%v", before, after)
	}
	if after.Width != 0 {
		t.Fatalf("MinSize().Width = %v, want stable zero width", after.Width)
	}
}

func TestFileViewerDialogSizeUsesCanvasRatioWithoutCap(t *testing.T) {
	w := test.NewWindow(widget.NewLabel("parent"))
	w.Resize(fyne.NewSize(2000, 1000))

	got := fileViewerDialogSize(w, 0, 0)

	if got.Width != 1920 || got.Height != 880 {
		t.Fatalf("fileViewerDialogSize() = %v, want 1920x880", got)
	}
}

func TestFileViewerDialogSizeAppliesConfiguredCap(t *testing.T) {
	w := test.NewWindow(widget.NewLabel("parent"))
	w.Resize(fyne.NewSize(2000, 1000))

	got := fileViewerDialogSize(w, 1200, 700)

	if got.Width != 1200 || got.Height != 700 {
		t.Fatalf("fileViewerDialogSize() = %v, want 1200x700", got)
	}
}

func TestFileViewerDialogSizeUsesFallbackWithoutParent(t *testing.T) {
	got := fileViewerDialogSize(nil, 800, 600)

	if got.Width != 800 || got.Height != 600 {
		t.Fatalf("fileViewerDialogSize(nil) = %v, want capped fallback 800x600", got)
	}
}

func TestFileViewerDialogMarkdownStartsOnMarkdownTabByDefault(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "README.md",
		Text:     "# title",
		Markdown: true,
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.activeName != "Markdown" {
		t.Fatalf("activeName = %q, want Markdown", d.activeName)
	}
	if d.mdGrid == nil {
		t.Fatal("mdGrid is nil, want Markdown tab loaded")
	}
}

func TestFileViewerDialogDefaultPaneTextKeepsMarkdownOnTextTab(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "README.md",
		Text:     "# title",
		Markdown: true,
	})
	d.SetDefaultPane("text")
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.activeName != "Text" {
		t.Fatalf("activeName = %q, want Text", d.activeName)
	}
}

func TestFileViewerDialogBinaryStartsOnHexTextGrid(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:   "data.bin",
		Data:   []byte{0x00, 0x01, 0xff},
		Text:   "\x00\x01\xff",
		Binary: true,
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.activeName != "Hex" {
		t.Fatalf("activeName = %q, want Hex", d.activeName)
	}
	if d.hexGrid == nil {
		t.Fatal("hexGrid is nil, want TextGrid hex viewer")
	}
	if got := d.hexGrid.lineAt(0); !strings.Contains(got, "00000000") {
		t.Fatalf("hex grid text = %q, want hex dump offset", got)
	}
}

func TestFileViewerDialogImageUsesImageAndHexOnly(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:        "photo.png",
		Data:        []byte("png preview bytes"),
		Binary:      true,
		Image:       image.NewNRGBA(image.Rect(0, 0, 640, 480)),
		ImageFormat: "PNG",
		ImageWidth:  640,
		ImageHeight: 480,
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.activeName != "Image" {
		t.Fatalf("activeName = %q, want Image", d.activeName)
	}
	if len(d.paneOrder) != 2 || d.paneOrder[0] != viewerPaneImage || d.paneOrder[1] != viewerPaneHex {
		t.Fatalf("pane order = %v, want image/hex", d.paneOrder)
	}
	if d.tabBar.Label(viewerPaneImage) != "Image (i)" || d.tabBar.Label(viewerPaneHex) != "Hex (x)" {
		t.Fatalf("image tab labels = %q, %q", d.tabBar.Label(viewerPaneImage), d.tabBar.Label(viewerPaneHex))
	}
	if d.tabBar.Label(viewerPaneText) != "" || d.tabBar.Label(viewerPaneMarkdown) != "" {
		t.Fatal("image viewer should not create text or markdown tabs")
	}
	if d.search != nil || d.jump != nil {
		t.Fatal("image viewer should not create search or line-jump entries")
	}
	if d.hexGrid != nil {
		t.Fatal("hex grid should remain lazy while Image is active")
	}
	if d.zoomFitButton == nil || d.zoomInButton == nil || d.zoomOutButton == nil {
		t.Fatal("image zoom controls were not created")
	}
	if !d.zoomInButton.Disabled() || !d.zoomOutButton.Disabled() {
		t.Fatal("zoom buttons should be disabled in fit mode")
	}

	d.ViewerImageToggleFit()
	if d.imageView.Fit() || d.zoomInButton.Disabled() || d.zoomOutButton.Disabled() {
		t.Fatal("100% mode should enable zoom buttons")
	}
	d.ViewerImageZoomIn()
	if got := d.imageView.Zoom(); math.Abs(got-1.25) > 0.001 {
		t.Fatalf("image zoom = %f, want 1.25", got)
	}
	d.ViewerShowHex()
	if d.activeName != "Hex" || d.hexGrid == nil {
		t.Fatalf("active after hex = %q hexGrid=%v", d.activeName, d.hexGrid != nil)
	}
}

func TestFileViewerDialogReleasesReplacedAndClosedImages(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()

	first := &fileinfo.PreviewFile{Path: "first.png", ImageFormat: "PNG", Image: image.NewRGBA(image.Rect(0, 0, 4, 4))}
	second := &fileinfo.PreviewFile{Path: "second.png", ImageFormat: "PNG", Image: image.NewRGBA(image.Rect(0, 0, 8, 8))}
	d := NewFileViewerDialog(first)
	d.ShowDialog(w)
	defer d.CloseViewer()
	oldView := d.imageView
	d.ViewerShowHex()
	d.ViewerShowImage()
	if oldView.source != first.Image || first.Image == nil {
		t.Fatal("switching panes lost the current image")
	}

	d.ViewerImageToggleFit()
	d.ViewerImageZoomIn()
	d.ShowLoading(second.Path)
	if oldView.source != nil {
		t.Fatal("loading another file retained the previous image")
	}
	d.UpdatePreview(second)
	if d.imageView != oldView || oldView.source != second.Image || !oldView.Fit() || oldView.Zoom() != 1 {
		t.Fatal("expected a reused image view fitted to the new source")
	}
	lastView := d.imageView
	d.CloseViewer()
	if d.preview != nil || lastView.source != nil {
		t.Fatal("closed viewer still references the decoded image")
	}
}

func TestFileViewerDialogImageHonorsExplicitHexDefault(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:        "photo.png",
		Data:        []byte("bytes"),
		Binary:      true,
		Image:       image.NewNRGBA(image.Rect(0, 0, 20, 10)),
		ImageFormat: "PNG",
		ImageWidth:  20,
		ImageHeight: 10,
	})
	d.SetDefaultPane("hex")
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.activeName != "Hex" || d.hexGrid == nil {
		t.Fatalf("activeName = %q hexGrid=%v, want explicit Hex", d.activeName, d.hexGrid != nil)
	}
}

func TestFileViewerDialogRejectedImageFallsBackToHexOnly(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:        "huge.webp",
		Data:        []byte{0, 1, 2},
		Binary:      true,
		ImageFormat: "WebP",
		ImageWidth:  40000,
		ImageHeight: 100,
		ImageError:  "image too large",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.activeName != "Hex" || len(d.paneOrder) != 1 || d.paneOrder[0] != viewerPaneHex {
		t.Fatalf("rejected image active=%q panes=%v, want Hex only", d.activeName, d.paneOrder)
	}
	if d.search != nil || d.jump != nil || d.imageView != nil {
		t.Fatal("rejected image should not create image or search controls")
	}
	if !strings.Contains(d.status.Text, "image=image too large") {
		t.Fatalf("status = %q, want rejection reason", d.status.Text)
	}
}

func TestFileViewerDialogLazyLoadsHexTextGrid(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path: "note.txt",
		Data: []byte("hello"),
		Text: "hello",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.hexGrid != nil {
		t.Fatal("hexGrid loaded before Hex tab selection")
	}
	d.ViewerShowHex()
	if d.hexGrid == nil {
		t.Fatal("hexGrid is nil after Hex tab selection")
	}
}

func TestFileViewerDialogLazyLoadsMarkdownView(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "README.md",
		Data:     []byte("# title"),
		Text:     "# title",
		Markdown: true,
	})
	d.SetDefaultPane("text")
	d.ShowDialog(w)
	defer d.CancelDialog()

	grid := d.paneObjects[viewerPaneMarkdown].(*fileViewerTextGrid)
	if d.mdGrid != nil || len(grid.lines) != 0 {
		t.Fatal("markdown data loaded before Markdown tab selection")
	}
	d.ViewerShowMarkdown()
	if d.mdGrid != grid || len(grid.lines) == 0 {
		t.Fatal("expected the themed Markdown grid to be populated on selection")
	}
}

func TestFileViewerDialogSwitchesViewerTabs(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path: "note.txt",
		Data: []byte("hello"),
		Text: "hello",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.ViewerShowMarkdown()
	if d.activeName != "Markdown" || d.mdGrid == nil {
		t.Fatalf("active after markdown = %q mdGrid=%v, want Markdown loaded", d.activeName, d.mdGrid != nil)
	}
	d.ViewerShowHex()
	if d.activeName != "Hex" || d.hexGrid == nil {
		t.Fatalf("active after hex = %q hexGrid=%v, want Hex loaded", d.activeName, d.hexGrid != nil)
	}
	d.ViewerShowText()
	if d.activeName != "Text" {
		t.Fatalf("active after text = %q, want Text", d.activeName)
	}
}

func TestFileViewerDialogTabBarHighlightsActivePane(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path: "note.txt",
		Text: "hello",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if got := d.tabBar.buttons[viewerPaneText].Importance; got != widget.MediumImportance {
		t.Fatalf("text tab importance = %v, want MediumImportance", got)
	}
	if got := color.NRGBAModel.Convert(d.tabBar.indicators[viewerPaneText].FillColor).(color.NRGBA); got.A == 0 {
		t.Fatal("text tab indicator should be visible when active")
	}
	if got := d.tabBar.buttons[viewerPaneHex].Importance; got != widget.LowImportance {
		t.Fatalf("hex tab importance = %v, want LowImportance", got)
	}
	if got := color.NRGBAModel.Convert(d.tabBar.indicators[viewerPaneHex].FillColor).(color.NRGBA); got.A != 0 {
		t.Fatal("hex tab indicator should be transparent when inactive")
	}

	d.ViewerShowHex()

	if got := d.tabBar.buttons[viewerPaneHex].Importance; got != widget.MediumImportance {
		t.Fatalf("hex tab importance after switch = %v, want MediumImportance", got)
	}
	if got := color.NRGBAModel.Convert(d.tabBar.indicators[viewerPaneHex].FillColor).(color.NRGBA); got.A == 0 {
		t.Fatal("hex tab indicator should be visible after switch")
	}
	if got := d.tabBar.buttons[viewerPaneText].Importance; got != widget.LowImportance {
		t.Fatalf("text tab importance after switch = %v, want LowImportance", got)
	}
	if got := d.tabBar.buttons[viewerPaneMarkdown].Importance; got != widget.LowImportance {
		t.Fatalf("markdown tab importance = %v, want LowImportance", got)
	}
}

func TestFileViewerDialogWrapButtonTracksWrapState(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path: "note.txt",
		Text: "hello",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if got := d.wrapButton.Importance; got != widget.MediumImportance {
		t.Fatalf("wrapButton importance = %v, want MediumImportance before wrap", got)
	}

	d.ViewerToggleWrap()
	if got := d.wrapButton.Importance; got != widget.HighImportance {
		t.Fatalf("wrapButton importance = %v, want HighImportance after wrap", got)
	}

	d.ViewerToggleWrap()
	if got := d.wrapButton.Importance; got != widget.MediumImportance {
		t.Fatalf("wrapButton importance = %v, want MediumImportance after unwrap", got)
	}
}

func TestFileViewerDialogDefaultWrapAppliesToEveryPane(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.md",
		Data:     []byte("# title"),
		Text:     "# title",
		Markdown: true,
	})
	d.SetDefaultPane("text")
	d.SetDefaultWrap(true)
	d.ShowDialog(w)
	defer d.CancelDialog()

	if !d.textGrid.Wrap() {
		t.Fatal("text pane wrap = false, want configured default true")
	}
	if got := d.wrapButton.Importance; got != widget.HighImportance {
		t.Fatalf("wrapButton importance = %v, want HighImportance for default wrap", got)
	}

	d.ViewerShowMarkdown()
	if d.mdGrid == nil || !d.mdGrid.Wrap() {
		t.Fatalf("markdown pane wrap = %v, want configured default true", d.mdGrid != nil && d.mdGrid.Wrap())
	}
	d.ViewerToggleWrap()
	if d.mdGrid.Wrap() {
		t.Fatal("markdown pane wrap = true after toggle, want false")
	}

	d.ViewerShowHex()
	if d.hexGrid == nil || !d.hexGrid.Wrap() {
		t.Fatalf("hex pane wrap = %v, want configured default true", d.hexGrid != nil && d.hexGrid.Wrap())
	}

	d.ViewerShowMarkdown()
	if d.mdGrid.Wrap() {
		t.Fatal("markdown pane wrap did not preserve its toggled state")
	}
	d.ViewerShowText()
	if !d.textGrid.Wrap() {
		t.Fatal("text pane wrap did not preserve its configured state")
	}
}

func TestFileViewerDialogCloseButtonClosesDialog(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path: "note.txt",
		Text: "hello",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	if d.closeButton.Text != "" {
		t.Fatalf("closeButton.Text = %q, want empty", d.closeButton.Text)
	}
	if d.closeButton.Icon.Name() != fynetheme.CancelIcon().Name() {
		t.Fatalf("closeButton.Icon = %q, want %q", d.closeButton.Icon.Name(), fynetheme.CancelIcon().Name())
	}

	test.Tap(d.closeButton)

	if !d.closed {
		t.Fatal("closed = false after tapping close button")
	}
}

func TestFileViewerDialogFileActionsRemainAvailableWithoutPreview(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("hello"),
		Text:     "hello",
		Encoding: "UTF-8",
	}, km)
	var previous, next, marked int
	d.SetFileActions(
		func() { previous++ },
		func() { next++ },
		func() { marked++ },
	)
	d.ShowDialog(w)
	defer d.CancelDialog()

	sink := d.inputSink
	d.ShowUnavailable("folder", "Directory: preview unavailable.")

	if d.inputSink != sink {
		t.Fatal("viewer key sink changed while replacing the content")
	}
	if d.paneStack != nil || d.tabBar != nil || d.toolbarStack != nil {
		t.Fatal("unavailable state should not expose viewer panes or toolbars")
	}
	if d.nameLabel.Text != "folder" {
		t.Fatalf("name label = %q, want folder", d.nameLabel.Text)
	}

	activateShift := func(key fyne.KeyName) {
		sink.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
		sink.KeyDown(&fyne.KeyEvent{Name: key})
		sink.TypedKey(&fyne.KeyEvent{Name: key})
		sink.KeyUp(&fyne.KeyEvent{Name: key})
		sink.KeyUp(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
	}
	activateShift(fyne.KeyUp)
	activateShift(fyne.KeyDown)
	activateShift(fyne.KeySpace)
	if previous != 1 || next != 1 || marked != 1 {
		t.Fatalf("file actions = previous:%d next:%d marked:%d, want each once", previous, next, marked)
	}
}

func TestFileViewerDialogUpdatePreservesCompatiblePaneAndWrap(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "first.txt",
		Data:     []byte("first"),
		Text:     "first",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.ViewerShowHex()
	d.ViewerToggleWrap()
	oldHex := d.hexGrid
	oldHex.SelectAll()
	d.search.SetText("needle")
	d.searchCase.SetChecked(true)
	oldSearch := d.search
	d.jump.SetText("15")
	sink := d.inputSink
	d.ShowLoading("second.txt")
	d.UpdatePreview(&fileinfo.PreviewFile{
		Path:     "second.txt",
		Data:     []byte("second"),
		Text:     "second",
		Encoding: "UTF-8",
	})

	if d.inputSink != sink {
		t.Fatal("viewer key sink changed after preview update")
	}
	if d.activeName != "Hex" {
		t.Fatalf("activeName = %q, want Hex", d.activeName)
	}
	if d.hexGrid != oldHex || string(d.hexGrid.hexData) != "second" {
		t.Fatal("hex grid was not reused with the new file's data")
	}
	if !d.hexGrid.Wrap() {
		t.Fatal("wrap state was not preserved for the replacement preview")
	}
	if d.hexGrid.CurrentLine() != 1 || d.hexGrid.SelectedText() != "" {
		t.Fatal("replacement preview retained per-file position or selection state")
	}
	if d.search != oldSearch || d.search.Text != "needle" || d.jump.Text != "" {
		t.Fatal("expected the same search entry and a cleared line number")
	}
	if d.searchCase == nil || !d.searchCase.Checked {
		t.Fatal("replacement preview did not retain the match-case state")
	}
}

func TestFileViewerDialogUpdateFallsBackWhenPaneIsIncompatible(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("note"),
		Text:     "note",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()
	d.ViewerShowText()

	d.ShowLoading("pixel.png")
	d.UpdatePreview(&fileinfo.PreviewFile{
		Path:        "pixel.png",
		Data:        []byte{0x89, 'P', 'N', 'G'},
		Binary:      true,
		ImageFormat: "png",
		Image:       image.NewRGBA(image.Rect(0, 0, 1, 1)),
	})

	if d.activeName != "Image" {
		t.Fatalf("activeName = %q, want Image fallback", d.activeName)
	}
	if d.imageView == nil || d.imageView.Zoom() != 1 || !d.imageView.Fit() {
		t.Fatal("replacement image did not start with fresh zoom state")
	}
}

func TestFileViewerReusesLayoutsWithoutRetainingPreviewData(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(customtheme.NewCustomTheme(config.Default(), nil))
	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	w.Resize(fyne.NewSize(1000, 700))

	text := &fileinfo.PreviewFile{Path: "note.md", Text: "# title", Markdown: true, Data: []byte("# title")}
	picture := &fileinfo.PreviewFile{Path: "a.png", ImageFormat: "PNG", Image: image.NewRGBA(image.Rect(0, 0, 4, 4))}
	rejected := &fileinfo.PreviewFile{Path: "b.png", ImageFormat: "PNG", ImageError: "invalid", Data: []byte("bad")}
	d := NewFileViewerDialog(text)
	d.ShowDialog(w)
	defer d.CloseViewer()
	d.search.SetText("title")
	d.searchCase.SetChecked(true)
	d.jump.SetText("42")
	d.ViewerShowHex()
	body, search, plain, md, hex := d.body, d.search, d.textGrid, d.mdGrid, d.hexGrid
	d.ShowUnavailable("dir", "Directory")
	if body.Visible() || !d.messageBox.Visible() || d.status.Visible() || d.message.Text != "Directory" {
		t.Fatal("unavailable entry did not replace the viewer controls")
	}
	if plain.lines != nil || md.lines != nil || hex.hexData != nil {
		t.Fatal("inactive text layout retained the previous preview")
	}

	d.UpdatePreview(picture)
	d.ViewerShowImage()
	view := d.imageView
	d.UpdatePreview(rejected)
	rejectedHex := d.hexGrid
	if view.source != nil || rejectedHex == nil || d.activeName != "Hex" {
		t.Fatal("invalid image did not replace the image view with hex")
	}
	d.UpdatePreview(text)
	if d.body != body || !body.Visible() || d.messageBox.Visible() || !d.status.Visible() || rejectedHex.hexData != nil {
		t.Fatal("switching back to text failed to restore the layout or release the rejected image")
	}
	if d.search != search || search.Text != "title" || !d.searchCase.Checked || d.jump.Text != "" {
		t.Fatal("search or line entry state was not restored correctly")
	}
	headerTheme, searchTheme := d.nameLabel.Theme(), d.search.Theme()
	d.UpdatePreview(rejected)
	d.UpdatePreview(picture)
	if d.imageView != view || view.source != picture.Image {
		t.Fatal("switching back to an image did not reuse the image view")
	}
	d.ViewerShowImage()
	d.UpdatePreview(text)
	if d.mdGrid != md || d.textGrid != plain || d.hexGrid != nil || d.activeName != "Markdown" {
		t.Fatal("expected reused text and Markdown grids and lazy hex data")
	}
	if d.nameLabel.Theme() != headerTheme || d.search.Theme() != searchTheme {
		t.Fatal("switching between existing layouts reapplied the theme")
	}
	if w.Canvas().Focused() != d.inputSink {
		t.Fatal("switching layouts lost viewer focus")
	}
	d.CloseViewer()
	if md.lines != nil || plain.lines != nil {
		t.Fatal("closed viewer retained text or Markdown data")
	}
}

func TestFileViewerTextGridPageMovementUsesVisibleRows(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("1\n2\n3\n4\n5\n6", nil, nil, nil)
	grid.visibleRows = 3

	grid.PageDown()
	if grid.CurrentLine() != 3 {
		t.Fatalf("CurrentLine() after PageDown() = %d, want 3", grid.CurrentLine())
	}
	grid.PageUp()
	if grid.CurrentLine() != 1 {
		t.Fatalf("CurrentLine() after PageUp() = %d, want 1", grid.CurrentLine())
	}
}

func TestFileViewerTextGridJumpToLineClampsRange(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("1\n2\n3", nil, nil, nil)

	if got := grid.JumpToLine(99); got != 3 {
		t.Fatalf("JumpToLine(99) = %d, want 3", got)
	}
	if grid.CurrentLine() != 3 {
		t.Fatalf("CurrentLine() = %d, want 3", grid.CurrentLine())
	}
	if got := grid.JumpToLine(-1); got != 1 {
		t.Fatalf("JumpToLine(-1) = %d, want 1", got)
	}
}

func TestFileViewerTextGridSelectedTextSingleLine(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)
	grid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 1},
		end:   viewerTextPosition{line: 0, col: 4},
		set:   true,
	}

	if got := grid.SelectedText(); got != "bcd" {
		t.Fatalf("SelectedText() = %q, want %q", got, "bcd")
	}
}

func TestFileViewerTextGridSelectedTextMultiLine(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abc\ndef\nghi", nil, nil, nil)
	grid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 1},
		end:   viewerTextPosition{line: 2, col: 2},
		set:   true,
	}

	if got := grid.SelectedText(); got != "bc\ndef\ngh" {
		t.Fatalf("SelectedText() = %q, want multi-line logical text", got)
	}
}

func TestFileViewerTextGridSelectedTextSkipsDisplayPadding(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	line := "a\tあb"
	grid := newFileViewerTextGrid(line, nil, nil, nil)
	grid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 0},
		end:   viewerTextPosition{line: 0, col: len([]rune(line))},
		set:   true,
	}

	if got := grid.SelectedText(); got != line {
		t.Fatalf("SelectedText() = %q, want original logical text %q", got, line)
	}
}

func TestFileViewerTextGridSelectAllSingleLine(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)

	if got := grid.SelectAll(); got != 6 {
		t.Fatalf("SelectAll() = %d, want 6", got)
	}
	if got := grid.SelectedText(); got != "abcdef" {
		t.Fatalf("SelectedText() = %q, want full text", got)
	}
}

func TestFileViewerTextGridSelectAllMultiLine(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abc\ndef\nghi", nil, nil, nil)

	if got := grid.SelectAll(); got != len([]rune("abc\ndef\nghi")) {
		t.Fatalf("SelectAll() = %d, want full rune count", got)
	}
	if got := grid.SelectedText(); got != "abc\ndef\nghi" {
		t.Fatalf("SelectedText() = %q, want full multi-line text", got)
	}
}

func TestFileViewerTextGridSelectAllSkipsDisplayPadding(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	text := "a\tあb"
	grid := newFileViewerTextGrid(text, nil, nil, nil)

	grid.SelectAll()

	if got := grid.SelectedText(); got != text {
		t.Fatalf("SelectedText() = %q, want original logical text %q", got, text)
	}
}

func TestFileViewerTextGridClearSelection(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abc\ndef", nil, nil, nil)
	grid.SelectAll()
	grid.selecting = true

	if !grid.ClearSelection() {
		t.Fatal("ClearSelection() = false, want true for an existing selection")
	}
	if got := grid.SelectedText(); got != "" {
		t.Fatalf("SelectedText() = %q, want empty after clear", got)
	}
	if grid.selection.set || grid.selecting {
		t.Fatalf("selection state = %+v selecting=%t, want both cleared", grid.selection, grid.selecting)
	}
	if len(grid.selectionBG.Objects) != 0 {
		t.Fatalf("selection backgrounds = %d, want 0 after clear", len(grid.selectionBG.Objects))
	}
	if grid.ClearSelection() {
		t.Fatal("second ClearSelection() = true, want false without a selection")
	}
}

func TestFileViewerTextGridSelectionUsesLineEditSelectionColor(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Colors: map[string]config.ThemeColorConfig{
				customtheme.ColorLineEditSelection: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{5, 6, 7, 8}, IsRGBA: true},
				},
			},
		},
	}
	app.Settings().SetTheme(customtheme.NewCustomTheme(cfg, func(string, ...interface{}) {}))

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)
	grid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 1},
		end:   viewerTextPosition{line: 0, col: 4},
		set:   true,
	}
	grid.refreshGrid()

	if len(grid.selectionBG.Objects) != 1 {
		t.Fatalf("selection backgrounds = %d, want 1", len(grid.selectionBG.Objects))
	}
	background, ok := grid.selectionBG.Objects[0].(*canvas.Rectangle)
	if !ok {
		t.Fatalf("selection background = %T, want *canvas.Rectangle", grid.selectionBG.Objects[0])
	}
	got := color.NRGBAModel.Convert(background.FillColor)
	want := color.NRGBAModel.Convert(color.NRGBA{5, 6, 7, 8})
	if got != want {
		t.Fatalf("selection color = %#v, want lineEditSelection %#v", got, want)
	}
}

func TestFileViewerTextGridSelectionDoesNotRestyleWideTextCells(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("a日本b", nil, nil, nil)
	grid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 1},
		end:   viewerTextPosition{line: 0, col: 3},
		set:   true,
	}
	grid.refreshGrid()

	row := grid.grid.Row(0)
	for col, cell := range row.Cells {
		if cell.Style != nil {
			t.Fatalf("TextGrid cell %d style = %#v, want nil so selection does not refresh Japanese glyphs", col, cell.Style)
		}
	}
	if len(grid.selectionBG.Objects) != 1 {
		t.Fatalf("selection backgrounds = %d, want 1", len(grid.selectionBG.Objects))
	}
	background, ok := grid.selectionBG.Objects[0].(*canvas.Rectangle)
	if !ok {
		t.Fatalf("selection background = %T, want *canvas.Rectangle", grid.selectionBG.Objects[0])
	}
	cell := grid.textGridCellSize()
	if got, want := background.Position(), fyne.NewPos(cell.Width, 0); got != want {
		t.Fatalf("selection background position = %v, want %v", got, want)
	}
	if got, want := background.Size(), fyne.NewSize(4*cell.Width, cell.Height); got != want {
		t.Fatalf("selection background size = %v, want %v", got, want)
	}
	objects := grid.CreateRenderer().Objects()
	if len(objects) != 2 || objects[0] != grid.selectionBG || objects[1] != grid.grid {
		t.Fatalf("renderer objects = %#v, want selection background behind TextGrid", objects)
	}
}

func TestFileViewerTextGridPositionForHorizontalScroll(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)
	grid.visibleRows = 1
	grid.visibleCols = 3
	grid.cellSize = fyne.NewSize(10, 20)
	grid.MoveColumns(2)

	got := grid.textPositionForCanvasPosition(fyne.NewPos(0, 0))
	want := viewerTextPosition{line: 0, col: 2}
	if got != want {
		t.Fatalf("textPositionForCanvasPosition() = %#v, want %#v", got, want)
	}
}

func TestFileViewerTextGridPositionForWrap(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("abcdef", nil, nil, nil)
	grid.visibleRows = 2
	grid.visibleCols = 3
	grid.cellSize = fyne.NewSize(10, 20)
	grid.ToggleWrap()

	got := grid.textPositionForCanvasPosition(fyne.NewPos(0, 21))
	want := viewerTextPosition{line: 0, col: 3}
	if got != want {
		t.Fatalf("textPositionForCanvasPosition() = %#v, want %#v", got, want)
	}
}

func TestFileViewerDialogCopySelectionUsesClipboard(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("abcdef"),
		Text:     "abcdef",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.textGrid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 1},
		end:   viewerTextPosition{line: 0, col: 4},
		set:   true,
	}
	d.copySelection()

	if got := app.Clipboard().Content(); got != "bcd" {
		t.Fatalf("clipboard = %q, want %q", got, "bcd")
	}
	if !strings.Contains(d.status.Text, "copied=3") {
		t.Fatalf("status = %q, want copied count", d.status.Text)
	}
}

func TestFileViewerDialogTextGridCtrlCCopiesThroughKeyManager(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("abcdef"),
		Text:     "abcdef",
		Encoding: "UTF-8",
	}, km)
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.textGrid.selection = viewerTextSelection{
		start: viewerTextPosition{line: 0, col: 1},
		end:   viewerTextPosition{line: 0, col: 4},
		set:   true,
	}
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: fyne.KeyC})
	d.textGrid.TypedShortcut(&fyne.ShortcutCopy{})

	if got := app.Clipboard().Content(); got != "bcd" {
		t.Fatalf("clipboard = %q, want %q", got, "bcd")
	}
}

func TestFileViewerDialogTextGridCtrlAThenCtrlCCopiesAll(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("abc\ndef"),
		Text:     "abc\ndef",
		Encoding: "UTF-8",
	}, km)
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.textGrid.KeyDown(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: fyne.KeyA})
	d.textGrid.TypedShortcut(&fyne.ShortcutSelectAll{})
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: fyne.KeyC})
	d.textGrid.TypedShortcut(&fyne.ShortcutCopy{})

	if got := app.Clipboard().Content(); got != "abc\ndef" {
		t.Fatalf("clipboard = %q, want full text", got)
	}
	if !strings.Contains(d.status.Text, "copied=7") {
		t.Fatalf("status = %q, want copied count", d.status.Text)
	}
}

func TestFileViewerDialogTextGridCtrlShiftAClearsSelection(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("abc\ndef"),
		Text:     "abc\ndef",
		Encoding: "UTF-8",
	}, km)
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.textGrid.SelectAll()
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: fyne.KeyA})
	d.textGrid.TypedKey(&fyne.KeyEvent{Name: fyne.KeyA})

	if got := d.textGrid.SelectedText(); got != "" {
		t.Fatalf("SelectedText() = %q, want empty after Ctrl+Shift+A", got)
	}
	if !strings.Contains(d.status.Text, "selected=0") {
		t.Fatalf("status = %q, want cleared selection count", d.status.Text)
	}
}

func TestFileViewerTextGridFindForwardAndBackward(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("alpha\nbeta\nalphabet", nil, nil, nil)

	result := grid.Find("alpha", 1)
	if !result.Matched || result.Line != 1 || result.Column != 1 || result.Wrapped {
		t.Fatalf("Find forward = %+v, want first alpha", result)
	}
	result = grid.Find("alpha", 1)
	if !result.Matched || result.Line != 3 || result.Column != 1 || result.Wrapped {
		t.Fatalf("Find next = %+v, want second alpha", result)
	}
	result = grid.Find("alpha", -1)
	if !result.Matched || result.Line != 1 || result.Column != 1 || result.Wrapped {
		t.Fatalf("Find previous = %+v, want first alpha", result)
	}
}

func TestFileViewerTextGridFindDefaultsToCaseInsensitive(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("Alpha\nalpha", nil, nil, nil)

	result := grid.Find("alpha", 1)
	if !result.Matched || result.Line != 1 || result.Column != 1 {
		t.Fatalf("case-insensitive Find = %+v, want Alpha on line 1", result)
	}
	result = grid.FindWithCase("alpha", 1, true)
	if !result.Matched || result.Line != 2 || result.Column != 1 {
		t.Fatalf("case-sensitive FindWithCase = %+v, want alpha on line 2", result)
	}
}

func TestFileViewerTextGridFindWraps(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("one\ntwo\nthree", nil, nil, nil)
	grid.JumpToLine(3)

	result := grid.Find("one", 1)
	if !result.Matched || !result.Wrapped || result.Line != 1 {
		t.Fatalf("Find wrapped = %+v, want wrapped match on line 1", result)
	}
}

func TestFileViewerTextGridFindNotFoundDoesNotMove(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("one\ntwo\nthree", nil, nil, nil)
	grid.JumpToLine(2)

	result := grid.Find("missing", 1)
	if result.Matched {
		t.Fatalf("Find missing = %+v, want no match", result)
	}
	if grid.CurrentLine() != 2 {
		t.Fatalf("CurrentLine() = %d, want unchanged line 2", grid.CurrentLine())
	}
}

func TestFileViewerTextGridFindScrollsHorizontally(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	grid := newFileViewerTextGrid("0123456789abcdef", nil, nil, nil)
	grid.visibleRows = 1
	grid.visibleCols = 4

	result := grid.Find("abc", 1)
	if !result.Matched || result.Column != 11 {
		t.Fatalf("Find = %+v, want match at col 11", result)
	}
	if grid.CurrentColumn() != 11 {
		t.Fatalf("CurrentColumn() = %d, want match column visible", grid.CurrentColumn())
	}
}

func TestFileViewerDialogFindUsesSearchTextLiterally(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("alpha\n beta"),
		Text:     "alpha\n beta",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.search.SetText(" beta")
	d.findNext()

	if d.textGrid.CurrentLine() != 2 {
		t.Fatalf("CurrentLine() = %d, want literal leading-space match on line 2", d.textGrid.CurrentLine())
	}
	if !strings.Contains(d.status.Text, "match line=2 col=1") {
		t.Fatalf("status = %q, want match location", d.status.Text)
	}
}

func TestFileViewerDialogReplacementDefersRestoredSearch(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "first.txt",
		Data:     []byte("needle"),
		Text:     "needle",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.search.SetText("needle")
	d.findNext()
	d.UpdatePreview(&fileinfo.PreviewFile{
		Path:     "second.txt",
		Data:     []byte("first line\nneedle"),
		Text:     "first line\nneedle",
		Encoding: "UTF-8",
	})

	if d.search.Text != "needle" {
		t.Fatalf("search text = %q, want restored query", d.search.Text)
	}
	if d.textGrid.search.set {
		t.Fatal("replacement preview started a search before next/previous search")
	}
	if d.textGrid.CurrentLine() != 1 {
		t.Fatalf("replacement preview line = %d, want initial line 1", d.textGrid.CurrentLine())
	}

	d.ViewerSearchNext()
	if d.textGrid.CurrentLine() != 2 {
		t.Fatalf("next search line = %d, want matched line 2", d.textGrid.CurrentLine())
	}
}

func TestFileViewerDialogMatchCaseToggleDefersSearch(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("NEEDLE"),
		Text:     "NEEDLE",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.search.SetText("needle")
	d.searchCase.SetChecked(true)
	if d.textGrid.search.set {
		t.Fatal("changing match case started a search")
	}
	d.ViewerSearchNext()
	if d.textGrid.search.set {
		t.Fatal("case-sensitive search matched differently cased text")
	}

	d.searchCase.SetChecked(false)
	if d.textGrid.search.set {
		t.Fatal("changing match case started a search")
	}
	d.ViewerSearchNext()
	if !d.textGrid.search.set || d.textGrid.CurrentLine() != 1 {
		t.Fatal("case-insensitive search did not find the text after next search")
	}
}

func TestFileViewerDialogSearchStateSurvivesReopen(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	var searchText string
	matchCase := false
	setSearchState := func(d *FileViewerDialog) {
		d.SetSearchState(searchText, matchCase, func(text string, caseSensitive bool) {
			searchText = text
			matchCase = caseSensitive
		})
	}
	preview := &fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("note"),
		Text:     "note",
		Encoding: "UTF-8",
	}

	first := NewFileViewerDialog(preview)
	setSearchState(first)
	first.ShowDialog(w)
	first.search.SetText("Needle")
	first.searchCase.SetChecked(true)
	first.CancelDialog()

	if searchText != "Needle" || !matchCase {
		t.Fatalf("reported state = text:%q matchCase:%t, want Needle:true", searchText, matchCase)
	}

	second := NewFileViewerDialog(preview)
	setSearchState(second)
	second.ShowDialog(w)
	defer second.CancelDialog()
	if second.search.Text != "Needle" || !second.searchCase.Checked {
		t.Fatalf("restored state = text:%q matchCase:%t, want Needle:true", second.search.Text, second.searchCase.Checked)
	}
}

func TestFileViewerDialogFindSwitchesMarkdownToText(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "README.md",
		Data:     []byte("# title\nbody"),
		Text:     "# title\nbody",
		Markdown: true,
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.ViewerShowMarkdown()
	d.search.SetText("body")
	d.findNext()

	if d.activeName != "Text" {
		t.Fatalf("activeName = %q, want Text", d.activeName)
	}
	if d.textGrid.CurrentLine() != 2 {
		t.Fatalf("CurrentLine() = %d, want body line", d.textGrid.CurrentLine())
	}
}

func TestFileViewerDialogSlashFocusesSearchAfterKeyRelease(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("alpha"),
		Text:     "alpha",
		Encoding: "UTF-8",
	}, km)
	d.ShowDialog(w)
	defer d.CancelDialog()

	// Slash is a rune-path binding (see fileViewerRunePathSpec), so a real
	// press delivers KeyDown, an unhandled TypedKey, and the TypedRune that
	// actually triggers the command -- mirroring what Fyne's GLFW driver
	// sends for one physical "/" press.
	d.search.SetText("old")
	d.textGrid.KeyDown(&fyne.KeyEvent{Name: fyne.KeySlash})
	d.textGrid.TypedKey(&fyne.KeyEvent{Name: fyne.KeySlash})
	d.textGrid.TypedRune('/')

	// The focus transition is queued; under the test driver the queue runs
	// synchronously, standing in for the next main-loop iteration.
	if w.Canvas().Focused() != d.search {
		t.Fatal("search not focused after slash activation")
	}
	if got := d.search.SelectedText(); got != "old" {
		t.Fatalf("selected search text = %q, want old after slash command", got)
	}
	d.search.TypedRune('n')
	if d.search.Text != "n" {
		t.Fatalf("search text after replacing selection = %q, want n", d.search.Text)
	}
	d.search.SetText("old")
	d.search.SelectAll()
	d.search.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	d.search.TypedRune('!')
	if d.search.Text != "old!" {
		t.Fatalf("search text after right and append = %q, want old!", d.search.Text)
	}
}

func TestFileViewerDialogSearchAndLineEntriesUseLineEditColors(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Colors: map[string]config.ThemeColorConfig{
				customtheme.ColorLineEditCursor: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{1, 2, 3, 4}, IsRGBA: true},
				},
				customtheme.ColorLineEditSelection: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{5, 6, 7, 8}, IsRGBA: true},
				},
			},
		},
	}
	app.Settings().SetTheme(customtheme.NewCustomTheme(cfg, func(string, ...interface{}) {}))

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("alpha"),
		Text:     "alpha",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	variant := app.Settings().ThemeVariant()
	wantCursor := color.NRGBAModel.Convert(color.NRGBA{1, 2, 3, 4})
	wantSelection := color.NRGBAModel.Convert(color.NRGBA{5, 6, 7, 8})
	for name, entry := range map[string]*IMEEntry{"search": d.search, "line": d.jump} {
		if got := color.NRGBAModel.Convert(entry.Theme().Color(fynetheme.ColorNamePrimary, variant)); got != wantCursor {
			t.Fatalf("%s entry primary = %#v, want lineEditCursor %#v", name, got, wantCursor)
		}
		if got := color.NRGBAModel.Convert(entry.Theme().Color(fynetheme.ColorNameSelection, variant)); got != wantSelection {
			t.Fatalf("%s entry selection = %#v, want lineEditSelection %#v", name, got, wantSelection)
		}
		w.Canvas().Focus(entry)
		renderer := test.WidgetRenderer(entry).(*lineEditEntryRenderer)
		renderer.Refresh()
		if got := color.NRGBAModel.Convert(renderer.caret.FillColor); got != wantCursor {
			t.Fatalf("%s entry caret = %#v, want lineEditCursor %#v", name, got, wantCursor)
		}
	}
}

func TestFileViewerDialogEscapeFromSearchReturnsToViewer(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("alpha\nbeta"),
		Text:     "alpha\nbeta",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	w.Canvas().Focus(d.search)
	d.search.SetText("beta")
	d.search.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})

	if d.closed {
		t.Fatal("viewer closed after Escape in search entry")
	}
	if w.Canvas().Focused() != d.inputSink {
		t.Fatal("focus did not return to viewer key sink after Escape in search entry")
	}
	if d.search.Text != "beta" {
		t.Fatalf("search text = %q, want preserved", d.search.Text)
	}
	if d.textGrid.CurrentLine() != 1 {
		t.Fatalf("current line = %d, want unchanged", d.textGrid.CurrentLine())
	}
}

func TestFileViewerDialogColonFocusesLineAfterKeyRelease(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	km := keymanager.NewKeyManager(func(string, ...interface{}) {})
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("alpha"),
		Text:     "alpha",
		Encoding: "UTF-8",
	}, km)
	d.ShowDialog(w)
	defer d.CancelDialog()

	d.textGrid.KeyDown(&fyne.KeyEvent{Name: fyne.KeySemicolon})
	d.textGrid.TypedRune(':')

	// The focus transition is queued; under the test driver the queue runs
	// synchronously, standing in for the next main-loop iteration.
	if w.Canvas().Focused() != d.jump {
		t.Fatal("line entry not focused after colon activation")
	}
	if d.jump.Text != "" {
		t.Fatalf("line text = %q, want empty after colon command", d.jump.Text)
	}
}

func TestFileViewerDialogEscapeFromLineReturnsToViewer(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path:     "note.txt",
		Data:     []byte("alpha\nbeta"),
		Text:     "alpha\nbeta",
		Encoding: "UTF-8",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	w.Canvas().Focus(d.jump)
	d.jump.SetText("2")
	d.jump.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})

	if d.closed {
		t.Fatal("viewer closed after Escape in line entry")
	}
	if w.Canvas().Focused() != d.inputSink {
		t.Fatal("focus did not return to viewer key sink after Escape in line entry")
	}
	if d.jump.Text != "2" {
		t.Fatalf("line text = %q, want preserved", d.jump.Text)
	}
	if d.textGrid.CurrentLine() != 1 {
		t.Fatalf("current line = %d, want unchanged", d.textGrid.CurrentLine())
	}
}

func TestViewerGridKeepsTrailingEmptyLine(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	grid := newFileViewerTextGrid("a\n", nil, nil, nil)
	lines := grid.lines
	if len(lines) != 2 || lines[0] != "a" || lines[1] != "" {
		t.Fatalf("viewer lines = %#v, want trailing empty line", lines)
	}
}

// The ambiguous-width convention has to reach go-runewidth itself, because
// that is what Fyne's TextGrid measures with when it paints. Measuring
// ambiguous runes differently from the grid is what misaligns Markdown tables.
func TestSyncAmbiguousWidthPolicyDrivesRuneWidth(t *testing.T) {
	oldWide := runewidth.EastAsianWidth
	oldCondition := runewidth.DefaultCondition.EastAsianWidth
	t.Cleanup(func() {
		runewidth.EastAsianWidth = oldWide
		runewidth.DefaultCondition.EastAsianWidth = oldCondition
	})

	runewidth.DefaultCondition.EastAsianWidth = false
	if got := viewerTextGridRuneWidth('·'); got != 1 {
		t.Fatalf("viewerTextGridRuneWidth('·') = %d, want narrow ambiguous rune", got)
	}
	runewidth.DefaultCondition.EastAsianWidth = true
	if got := viewerTextGridLineWidth("日é·"); got != 5 {
		t.Fatalf("viewerTextGridLineWidth(%q) = %d, want 5 cells", "日é·", got)
	}
	if got := viewerTextGridRuneWidth('·'); got != 2 {
		t.Fatalf("viewerTextGridRuneWidth('·') = %d, want wide ambiguous rune", got)
	}
	if got := runewidth.StringWidth("·"); got != viewerTextGridRuneWidth('·') {
		t.Fatalf("grid width %d disagrees with TextGrid's measurement %d", viewerTextGridRuneWidth('·'), got)
	}
}

// Combining marks occupy a grid cell of their own, so measuring them as zero
// (which golang.org/x/text/width does) would make a table row too wide.
func TestViewerTextGridWidthMatchesTextGridForCombiningMarks(t *testing.T) {
	const decomposed = "é"
	if got, want := viewerTextGridLineWidth(decomposed), 2; got != want {
		t.Fatalf("viewerTextGridLineWidth(%q) = %d, want %d", decomposed, got, want)
	}
}

func TestViewerLocaleUsesWideAmbiguous(t *testing.T) {
	oldLanguage := viewerSystemLanguage
	oldLocales := viewerSystemLocales
	t.Cleanup(func() {
		viewerSystemLanguage = oldLanguage
		viewerSystemLocales = oldLocales
	})

	viewerSystemLanguage = func() (string, error) { return "ja-JP", nil }
	viewerSystemLocales = func() ([]string, error) { return nil, assertError{} }
	if !viewerLocaleUsesWideAmbiguous() {
		t.Fatal("viewerLocaleUsesWideAmbiguous() = false, want true for ja-JP")
	}

	viewerSystemLanguage = func() (string, error) { return "en-US", nil }
	if viewerLocaleUsesWideAmbiguous() {
		t.Fatal("viewerLocaleUsesWideAmbiguous() = true, want false for en-US")
	}
}

func TestViewerLocaleLanguageUsesWideAmbiguous(t *testing.T) {
	tests := []struct {
		locale string
		want   bool
	}{
		{locale: "ja-JP", want: true},
		{locale: "ja_JP.UTF-8", want: true},
		{locale: "ko-KR", want: true},
		{locale: "zh-Hans-CN", want: true},
		{locale: "zh_TW", want: true},
		{locale: "en-US", want: false},
		{locale: "C", want: false},
		{locale: "POSIX", want: false},
		{locale: "", want: false},
	}

	for _, tt := range tests {
		if got := viewerLocaleLanguageUsesWideAmbiguous(tt.locale); got != tt.want {
			t.Fatalf("viewerLocaleLanguageUsesWideAmbiguous(%q) = %t, want %t", tt.locale, got, tt.want)
		}
	}
}

func TestViewerLocaleFallsBackToEnvironment(t *testing.T) {
	oldLanguage := viewerSystemLanguage
	oldLocales := viewerSystemLocales
	t.Cleanup(func() {
		viewerSystemLanguage = oldLanguage
		viewerSystemLocales = oldLocales
	})

	viewerSystemLanguage = func() (string, error) { return "", assertError{} }
	viewerSystemLocales = func() ([]string, error) { return nil, assertError{} }
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	t.Setenv("LC_CTYPE", "")
	t.Setenv("LANG", "")

	if !viewerLocaleUsesWideAmbiguous() {
		t.Fatal("viewerLocaleUsesWideAmbiguous() = false, want environment fallback")
	}
}

func TestFileViewerHeaderAllocatesMetadataWidth(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	w.Resize(fyne.NewSize(1200, 800))

	preview := &fileinfo.PreviewFile{
		Path: "/tmp/example.txt",
		Size: 1234,
		Data: []byte("hello\nworld\n"),
		Text: "hello\nworld\n",
	}
	d := NewFileViewerDialog(preview)
	d.ShowDialog(w)
	defer d.CancelDialog()

	wantWidth := viewerLabelNaturalWidth(d.status)
	if got := d.status.Size().Width; got < wantWidth-1 {
		t.Fatalf("status width = %v, want >= %v for %q", got, wantWidth, d.status.Text)
	}
	if d.nameLabel.Position().X+d.nameLabel.Size().Width > d.status.Position().X {
		t.Fatalf("nameLabel right edge (%v) overlaps status (%v)",
			d.nameLabel.Position().X+d.nameLabel.Size().Width, d.status.Position().X)
	}
	if d.status.Position().X+d.status.Size().Width > d.closeButton.Position().X {
		t.Fatalf("status right edge (%v) overlaps closeButton (%v)",
			d.status.Position().X+d.status.Size().Width, d.closeButton.Position().X)
	}

	d.setStatusSuffix("match line=1 col=1 wrapped")
	wantExpanded := viewerLabelNaturalWidth(d.status)
	if got := d.status.Size().Width; got < wantExpanded-1 {
		t.Fatalf("expanded status width = %v, want >= %v for %q", got, wantExpanded, d.status.Text)
	}

	// Verify tight widths keep both name and metadata readable without overlapping.
	d.nameLabel.SetText("very-long-file-name-for-narrow-header-layout-check.txt")
	d.headerRow.Resize(fyne.NewSize(320, d.headerRow.MinSize().Height))
	if d.nameLabel.Size().Width < 80 {
		t.Fatalf("narrow nameLabel width = %v, want >= 80", d.nameLabel.Size().Width)
	}
	if d.status.Size().Width < 100 {
		t.Fatalf("narrow status width = %v, want >= 100", d.status.Size().Width)
	}
	if d.nameLabel.Position().X+d.nameLabel.Size().Width > d.status.Position().X {
		t.Fatalf("narrow nameLabel (%v) overlaps status (%v)",
			d.nameLabel.Position().X+d.nameLabel.Size().Width, d.status.Position().X)
	}
	if d.status.Position().X+d.status.Size().Width > d.closeButton.Position().X {
		t.Fatalf("narrow status (%v) overlaps closeButton (%v)",
			d.status.Position().X+d.status.Size().Width, d.closeButton.Position().X)
	}
}

func TestFileViewerRetainsDialogAndLineEditThemesAfterUpdatePreview(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Colors: map[string]config.ThemeColorConfig{
				customtheme.ColorLineEditSelection: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{5, 6, 7, 255}, IsRGBA: true},
				},
			},
		},
	}
	baseTheme := customtheme.NewCustomTheme(cfg, func(string, ...interface{}) {})
	app.Settings().SetTheme(baseTheme)

	w := test.NewWindow(widget.NewLabel("parent"))
	defer w.Close()
	w.Resize(fyne.NewSize(1000, 700))

	d := NewFileViewerDialog(&fileinfo.PreviewFile{
		Path: "/tmp/first.txt",
		Size: 5,
		Data: []byte("first"),
		Text: "first",
	})
	d.ShowDialog(w)
	defer d.CancelDialog()

	wantInnerPad := customtheme.NewDialogOverrideTheme(baseTheme).Size(fynetheme.SizeNameInnerPadding)
	if baseInnerPad := baseTheme.Size(fynetheme.SizeNameInnerPadding); baseInnerPad == wantInnerPad {
		t.Fatalf("expected dialog inner padding (%v) to differ from base (%v)", wantInnerPad, baseInnerPad)
	}
	if got := d.wrapButton.Theme().Size(fynetheme.SizeNameInnerPadding); got != wantInnerPad {
		t.Fatalf("initial wrapButton inner padding = %v, want %v", got, wantInnerPad)
	}

	buttonTheme, searchTheme, jumpTheme := d.wrapButton.Theme(), d.search.Theme(), d.jump.Theme()
	d.ShowLoading("/tmp/second.txt")
	d.UpdatePreview(&fileinfo.PreviewFile{
		Path: "/tmp/second.txt",
		Size: 6,
		Data: []byte("second"),
		Text: "second",
	})

	if got := d.wrapButton.Theme().Size(fynetheme.SizeNameInnerPadding); got != wantInnerPad {
		t.Fatalf("post-UpdatePreview wrapButton inner padding = %v, want %v", got, wantInnerPad)
	}
	if d.wrapButton.Theme() != buttonTheme || d.search.Theme() != searchTheme || d.jump.Theme() != jumpTheme {
		t.Fatal("replacing text with text reapplied dialog or line edit themes")
	}

	variant := app.Settings().ThemeVariant()
	wantSearchSel := color.NRGBAModel.Convert(baseTheme.GetCustomColor(customtheme.ColorLineEditSelection))
	gotSearchSel := color.NRGBAModel.Convert(d.search.Theme().Color(fynetheme.ColorNameSelection, variant))
	if gotSearchSel != wantSearchSel {
		t.Fatalf("post-UpdatePreview search selection color = %#v, want %#v", gotSearchSel, wantSearchSel)
	}
}

type assertError struct{}

func (assertError) Error() string { return "assert error" }
