package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	customtheme "nmf/internal/theme"
)

// busyBlocker is a full-window widget that:
// - shows a semi-transparent backdrop + centered spinner+label
// - returns a Wait cursor
// - swallows taps so underlying UI cannot be interacted with
type busyBlocker struct {
	widget.BaseWidget
	content *fyne.Container
}

func newBusyBlocker(content *fyne.Container) *busyBlocker {
	b := &busyBlocker{content: content}
	b.ExtendBaseWidget(b)
	return b
}

// Implement a simple renderer wrapping content
func (b *busyBlocker) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(b.content)
}

// Swallow taps to block interactions underneath
func (b *busyBlocker) Tapped(_ *fyne.PointEvent)          {}
func (b *busyBlocker) TappedSecondary(_ *fyne.PointEvent) {}

// Provide a busy cursor when hovering over the overlay
// Note: We don't set a special cursor here to keep compatibility
// across older Fyne versions. The overlay visuals are sufficient.
// func (b *busyBlocker) Cursor() desktop.Cursor { return desktop.DefaultCursor }

// BusyOverlay provides an indeterminate progress indication overlay. It is
// confined to the Fyne UI thread and must not be called concurrently.
type BusyOverlay struct {
	blocker *busyBlocker
	spinner *widget.ProgressBarInfinite
	label   *shrinkingTextLabel
	root    *fyne.Container
	visible bool
}

func NewBusyOverlay(themeProvider ThemeColorProvider) *BusyOverlay {
	spinner := widget.NewProgressBarInfinite()

	text := canvas.NewText("Working...", currentAppThemeColor(fynetheme.ColorNameForeground))
	text.Alignment = fyne.TextAlignCenter
	lbl := newShrinkingTextLabel(text)

	// Semi-transparent backdrop
	bg := canvas.NewRectangle(themeProvider.GetCustomColor(customtheme.ColorBusyOverlayBackground))

	content := newBusyOverlayContent(spinner, lbl)

	// Stack background + center content
	max := container.NewMax(bg, content)
	blk := newBusyBlocker(max)

	// Root container holds the blocker (easy to Hide/Show)
	root := container.NewMax(blk)
	root.Hide()

	return &BusyOverlay{
		blocker: blk,
		spinner: spinner,
		label:   lbl,
		root:    root,
		visible: false,
	}
}

func (bo *BusyOverlay) GetContainer() *fyne.Container { return bo.root }

func (bo *BusyOverlay) Show(parent fyne.Window, text string) {
	if text != "" {
		bo.label.SetText(text)
	}
	bo.spinner.Start()
	bo.spinner.Refresh()
	if bo.visible {
		bo.refresh(parent)
		return
	}
	bo.visible = true
	bo.root.Show()
	bo.refresh(parent)
}

func (bo *BusyOverlay) Hide() {
	if !bo.visible {
		return
	}
	bo.visible = false
	bo.spinner.Stop()
	bo.root.Hide()
	canvas.Refresh(bo.root)
}

func (bo *BusyOverlay) IsVisible() bool { return bo.visible }

func (bo *BusyOverlay) refresh(parent fyne.Window) {
	canvas.Refresh(bo.root)
	if parent != nil && parent.Canvas() != nil {
		parent.Canvas().Refresh(bo.root)
	}
}

const (
	busyCardMaxWidth    float32 = 380
	busyCardMinWidth    float32 = 220
	busyCardSidePad     float32 = 18
	busyCardVertPad     float32 = 14
	busyCardElementGap  float32 = 10
	busyCardBorderWidth float32 = 1
)

type busyOverlayContent struct {
	widget.BaseWidget
	card    *canvas.Rectangle
	spinner *widget.ProgressBarInfinite
	label   *shrinkingTextLabel
}

func newBusyOverlayContent(spinner *widget.ProgressBarInfinite, label *shrinkingTextLabel) *busyOverlayContent {
	content := &busyOverlayContent{
		card:    canvas.NewRectangle(color.Transparent),
		spinner: spinner,
		label:   label,
	}
	content.ExtendBaseWidget(content)
	return content
}

func (c *busyOverlayContent) CreateRenderer() fyne.WidgetRenderer {
	r := &busyOverlayContentRenderer{content: c}
	r.applyTheme()
	return r
}

type busyOverlayContentRenderer struct {
	content *busyOverlayContent
}

func (r *busyOverlayContentRenderer) applyTheme() {
	th := r.content.Theme()
	variant := currentThemeVariant()
	radius := th.Size(fynetheme.SizeNamePopupRadius)
	if radius <= 0 {
		radius = th.Size(fynetheme.SizeNameDialogRadius)
	}
	if radius <= 0 {
		radius = 8
	}
	r.content.card.FillColor = th.Color(fynetheme.ColorNameOverlayBackground, variant)
	r.content.card.StrokeColor = th.Color(fynetheme.ColorNameInputBorder, variant)
	r.content.card.StrokeWidth = busyCardBorderWidth
	r.content.card.CornerRadius = radius
	r.content.label.text.Color = th.Color(fynetheme.ColorNameForeground, variant)
}

func (r *busyOverlayContentRenderer) Layout(size fyne.Size) {
	outerMargin := fynetheme.Padding() * 2
	availableWidth := max(0, size.Width-outerMargin*2)

	cardWidth := min(availableWidth, busyCardMaxWidth)
	spinnerMin := r.content.spinner.MinSize()
	minCardWidth := max(busyCardMinWidth, spinnerMin.Width+busyCardSidePad*2)
	if cardWidth < minCardWidth {
		cardWidth = min(availableWidth, minCardWidth)
	}

	innerWidth := max(0, cardWidth-busyCardSidePad*2)
	spinnerHeight := spinnerMin.Height
	labelHeight := r.content.label.MinSize().Height
	cardHeight := busyCardVertPad*2 + spinnerHeight + busyCardElementGap + labelHeight

	cardX := (size.Width - cardWidth) / 2
	cardY := (size.Height - cardHeight) / 2

	r.content.card.Move(fyne.NewPos(cardX, cardY))
	r.content.card.Resize(fyne.NewSize(cardWidth, cardHeight))

	innerX := cardX + busyCardSidePad
	spinnerY := cardY + busyCardVertPad
	r.content.spinner.Move(fyne.NewPos(innerX, spinnerY))
	r.content.spinner.Resize(fyne.NewSize(innerWidth, spinnerHeight))
	r.content.label.Move(fyne.NewPos(innerX, spinnerY+spinnerHeight+busyCardElementGap))
	r.content.label.Resize(fyne.NewSize(innerWidth, labelHeight))
}

func (r *busyOverlayContentRenderer) MinSize() fyne.Size {
	spinnerMin := r.content.spinner.MinSize()
	labelMin := r.content.label.MinSize()
	return fyne.NewSize(
		spinnerMin.Width+busyCardSidePad*2,
		busyCardVertPad*2+spinnerMin.Height+busyCardElementGap+labelMin.Height,
	)
}

func (r *busyOverlayContentRenderer) Refresh() {
	r.applyTheme()
	r.Layout(r.content.Size())
	r.content.card.Refresh()
	canvas.Refresh(r.content)
}

func (r *busyOverlayContentRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.content.card, r.content.spinner, r.content.label}
}

func (r *busyOverlayContentRenderer) Destroy() {}
