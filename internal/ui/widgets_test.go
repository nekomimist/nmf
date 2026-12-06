package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestFileNameLabelMinSizeDoesNotUseFullNameWidth(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	label := NewFileNameLabel(strings.Repeat("a", 200)+".txt", color.NRGBA{})

	if got := label.MinSize().Width; got != 0 {
		t.Fatalf("MinSize().Width = %v, want 0", got)
	}
}

func TestFileNameLabelDisplayTextFitsAssignedWidth(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	label := NewFileNameLabel(strings.Repeat("a", 80)+".txt", color.NRGBA{})
	width := fyne.MeasureText("aaaaaaaa...aaaa.txt", label.text.TextSize, label.text.TextStyle).Width

	got := label.displayText(width)
	if !strings.Contains(got, "...") {
		t.Fatalf("displayText() = %q, want ellipsis", got)
	}
	if textWidth(got, label.text.TextSize, label.text.TextStyle) > width {
		t.Fatalf("displayText() width = %v, want <= %v", textWidth(got, label.text.TextSize, label.text.TextStyle), width)
	}
	if !strings.HasSuffix(got, ".txt") {
		t.Fatalf("displayText() = %q, want suffix preserved", got)
	}
}

func TestFileNameLabelDisplayTextReturnsEmptyForNoWidth(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	label := NewFileNameLabel("file.txt", color.NRGBA{})

	if got := label.displayText(0); got != "" {
		t.Fatalf("displayText(0) = %q, want empty string", got)
	}
}

func TestFileNameLabelTapForwardsMouseDownModifier(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	var got fyne.KeyModifier
	calls := 0
	label := NewFileNameLabel("file.txt", color.NRGBA{})
	label.SetOnTapped(func(modifier fyne.KeyModifier) {
		got = modifier
		calls++
	})

	label.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
		Modifier:   fyne.KeyModifierShift,
	})
	label.Tapped(&fyne.PointEvent{})

	if calls != 1 {
		t.Fatalf("tap calls = %d, want 1", calls)
	}
	if got != fyne.KeyModifierShift {
		t.Fatalf("modifier = %d, want shift", got)
	}
}

func TestFileNameLabelDragSuppressesTap(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	taps := 0
	drags := 0
	label := NewFileNameLabel("file.txt", color.NRGBA{})
	label.SetOnTapped(func(fyne.KeyModifier) { taps++ })
	label.SetOnDragged(func() { drags++ })

	label.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	label.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(16, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	label.Tapped(&fyne.PointEvent{})

	if drags != 1 {
		t.Fatalf("drag calls = %d, want 1", drags)
	}
	if taps != 0 {
		t.Fatalf("tap calls = %d, want 0 after drag", taps)
	}
}

func TestFileNameLabelDragSuppressesTapWhenOnDraggedRefreshesCallbacks(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	taps := 0
	drags := 0
	label := NewFileNameLabel("file.txt", color.NRGBA{})
	bind := func() {
		label.SetOnTapped(func(fyne.KeyModifier) { taps++ })
		label.SetOnDragged(func() {
			drags++
			// Simulate RefreshFileList -> updateFileListRow rebinding callbacks mid-drag.
			label.SetOnTapped(func(fyne.KeyModifier) { taps++ })
			label.SetOnDragged(func() { drags++ })
		})
	}
	bind()

	label.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	label.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(16, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	label.Tapped(&fyne.PointEvent{})

	if drags != 1 {
		t.Fatalf("drag calls = %d, want 1", drags)
	}
	if taps != 0 {
		t.Fatalf("tap calls = %d, want 0 even when callbacks are rebound during drag", taps)
	}

	// Next ordinary click must still fire Tapped.
	label.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	label.Tapped(&fyne.PointEvent{})
	if taps != 1 {
		t.Fatalf("tap calls after next click = %d, want 1", taps)
	}
}

func TestTappableIconDragSuppressesTapAndRecoversOnNextPress(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	taps := 0
	drags := 0
	icon := NewTappableIcon(nil, nil)
	icon.SetOnTapped(func() { taps++ })
	icon.SetOnDragged(func() {
		drags++
		icon.SetOnTapped(func() { taps++ })
		icon.SetOnDragged(func() { drags++ })
	})

	icon.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	icon.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(16, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	icon.Tapped(&fyne.PointEvent{})

	if drags != 1 {
		t.Fatalf("drag calls = %d, want 1", drags)
	}
	if taps != 0 {
		t.Fatalf("tap calls = %d, want 0 after drag", taps)
	}

	icon.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	icon.Tapped(&fyne.PointEvent{})
	if taps != 1 {
		t.Fatalf("tap calls after next click = %d, want 1", taps)
	}
}

func TestTappableIconMouseMovedStartsDragAfterThreshold(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	calls := 0
	icon := NewTappableIcon(nil, nil)
	icon.SetOnDragged(func() { calls++ })

	icon.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	icon.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(12, 12)},
		Button:     desktop.MouseButtonPrimary,
	})
	if calls != 0 {
		t.Fatalf("drag calls = %d, want 0 before threshold", calls)
	}

	icon.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(13, 13)},
		Button:     desktop.MouseButtonPrimary,
	})
	if calls != 1 {
		t.Fatalf("drag calls = %d, want 1 after diagonal threshold", calls)
	}
	icon.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 20)},
		Button:     desktop.MouseButtonPrimary,
	})
	if calls != 1 {
		t.Fatalf("drag calls = %d, want 1 until next press", calls)
	}

	icon.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(10, 10)},
		Button:     desktop.MouseButtonPrimary,
	})
	icon.MouseMoved(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(16, 12)},
		Button:     desktop.MouseButtonPrimary,
	})
	if calls != 2 {
		t.Fatalf("drag calls = %d, want 2 after axis threshold", calls)
	}
}

func TestTappableIconSwitchesBetweenSharedImageAndResource(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	initial := theme.FileIcon()
	next := theme.FolderIcon()
	icon := NewTappableIcon(initial, nil)
	renderer := icon.CreateRenderer()
	objects := renderer.Objects()
	if len(objects) != 2 || objects[0] != icon.icon || objects[1] != icon.raster {
		t.Fatalf("renderer objects = %#v, want resource and raster layers", objects)
	}
	if icon.raster.ScaleMode != canvas.ImageScaleFastest {
		t.Fatalf("raster scale mode = %v, want ImageScaleFastest", icon.raster.ScaleMode)
	}

	shared := image.NewRGBA(image.Rect(0, 0, 16, 16))
	icon.SetImage(shared)
	if !icon.usingRaster || icon.raster.Image != shared {
		t.Fatal("SetImage should display the shared decoded image directly")
	}
	if icon.icon.Visible() || !icon.raster.Visible() {
		t.Fatal("resource layer should be hidden while displaying a native image")
	}

	icon.SetResource(next)
	if icon.usingRaster || icon.raster.Image != nil {
		t.Fatal("SetResource should release the row's decoded image reference")
	}
	if !icon.icon.Visible() || icon.raster.Visible() {
		t.Fatal("resource layer should be visible after switching back")
	}
	if icon.icon.Resource != next {
		t.Fatalf("resource after switch = %v, want folder icon", icon.icon.Resource)
	}
}

func TestFileRowWidgetsReportPrimaryPressChangesOnly(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	var labelEvents []bool
	label := NewFileNameLabel("a.txt", color.NRGBA{})
	label.SetOnPrimaryPressChange(func(pressed bool) {
		labelEvents = append(labelEvents, pressed)
	})
	label.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	label.MouseUp(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	label.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	label.MouseUp(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	if len(labelEvents) != 2 || !labelEvents[0] || labelEvents[1] {
		t.Fatalf("label primary press events = %#v, want [true false]", labelEvents)
	}

	var iconEvents []bool
	icon := NewTappableIcon(nil, nil)
	icon.SetOnPrimaryPressChange(func(pressed bool) {
		iconEvents = append(iconEvents, pressed)
	})
	icon.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	icon.MouseUp(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	icon.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	icon.MouseUp(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	if len(iconEvents) != 2 || !iconEvents[0] || iconEvents[1] {
		t.Fatalf("icon primary press events = %#v, want [true false]", iconEvents)
	}
}
