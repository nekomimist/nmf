package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// ChromeBarEdge indicates which edge of a ChromeBar displays a 1px divider
// (and optional active accent line).
type ChromeBarEdge int

const (
	ChromeBarDividerBottom ChromeBarEdge = iota
	ChromeBarDividerTop
)

const (
	chromeBarDividerHeight float32 = 1
	chromeBarAccentHeight  float32 = 2
)

// ChromeBar wraps a main-window header or footer row in ColorNameHeaderBackground
// with a 1px hairline separator along the edge facing the main file list.
type ChromeBar struct {
	widget.BaseWidget

	edge         ChromeBarEdge
	accentActive bool
	background   *canvas.Rectangle
	divider      *canvas.Rectangle
	accentLine   *canvas.Rectangle
	content      fyne.CanvasObject
}

// NewChromeBar creates a header or footer surface with explicit padding.
func NewChromeBar(content fyne.CanvasObject, edge ChromeBarEdge, top, bottom, left, right float32) *ChromeBar {
	padded := container.New(layout.NewCustomPaddedLayout(top, bottom, left, right), content)
	bar := &ChromeBar{
		edge:       edge,
		background: canvas.NewRectangle(color.Transparent),
		divider:    canvas.NewRectangle(color.Transparent),
		accentLine: canvas.NewRectangle(color.Transparent),
		content:    padded,
	}
	bar.ExtendBaseWidget(bar)
	return bar
}

// SetAccentActive toggles a thin primary accent line along the bar's divider
// edge (used to distinguish the active window header without changing height).
func (b *ChromeBar) SetAccentActive(active bool) {
	if b == nil || b.accentActive == active {
		return
	}
	b.accentActive = active
	// Refreshing the bar would also rebuild the toolbar's theme scope.
	b.updateAccent()
	b.accentLine.Refresh()
}

func (b *ChromeBar) updateAccent() {
	b.accentLine.FillColor = color.Transparent
	if b.accentActive {
		b.accentLine.FillColor = b.Theme().Color(theme.ColorNamePrimary, currentThemeVariant())
	}
}

// IsAccentActive reports whether the bar's accent line is currently enabled.
func (b *ChromeBar) IsAccentActive() bool {
	return b != nil && b.accentActive
}

func (b *ChromeBar) CreateRenderer() fyne.WidgetRenderer {
	r := &chromeBarRenderer{
		bar:     b,
		objects: []fyne.CanvasObject{b.background, b.content, b.divider, b.accentLine},
	}
	r.applyTheme()
	return r
}

type chromeBarRenderer struct {
	bar     *ChromeBar
	objects []fyne.CanvasObject
}

func (r *chromeBarRenderer) Destroy() {}

func (r *chromeBarRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *chromeBarRenderer) MinSize() fyne.Size {
	minSize := r.bar.content.MinSize()
	return fyne.NewSize(minSize.Width, minSize.Height+chromeBarDividerHeight)
}

func (r *chromeBarRenderer) Layout(size fyne.Size) {
	r.bar.background.Move(fyne.NewPos(0, 0))
	r.bar.background.Resize(size)

	contentH := max(0, size.Height-chromeBarDividerHeight)
	if r.bar.edge == ChromeBarDividerTop {
		r.bar.divider.Move(fyne.NewPos(0, 0))
		r.bar.divider.Resize(fyne.NewSize(size.Width, chromeBarDividerHeight))
		r.bar.accentLine.Move(fyne.NewPos(0, 0))
		r.bar.accentLine.Resize(fyne.NewSize(size.Width, min(chromeBarAccentHeight, size.Height)))
		r.bar.content.Move(fyne.NewPos(0, chromeBarDividerHeight))
		r.bar.content.Resize(fyne.NewSize(size.Width, contentH))
		return
	}

	r.bar.content.Move(fyne.NewPos(0, 0))
	r.bar.content.Resize(fyne.NewSize(size.Width, contentH))
	r.bar.divider.Move(fyne.NewPos(0, contentH))
	r.bar.divider.Resize(fyne.NewSize(size.Width, chromeBarDividerHeight))
	accentH := min(chromeBarAccentHeight, size.Height)
	r.bar.accentLine.Move(fyne.NewPos(0, max(0, size.Height-accentH)))
	r.bar.accentLine.Resize(fyne.NewSize(size.Width, accentH))
}

func (r *chromeBarRenderer) Refresh() {
	r.applyTheme()
	r.bar.background.Refresh()
	r.bar.divider.Refresh()
	r.bar.accentLine.Refresh()
	r.bar.content.Refresh()
}

func (r *chromeBarRenderer) applyTheme() {
	th := r.bar.Theme()
	variant := currentThemeVariant()
	r.bar.background.FillColor = th.Color(theme.ColorNameHeaderBackground, variant)
	r.bar.divider.FillColor = th.Color(theme.ColorNameSeparator, variant)
	r.bar.updateAccent()
}

// StatusChipTone controls the visual weight of a compact status chip.
type StatusChipTone int

const (
	StatusChipPlain StatusChipTone = iota
	StatusChipNeutral
	StatusChipAccent
	StatusChipError
)

const (
	statusChipHorizPad float32 = 6
	statusChipVertPad  float32 = 1
)

// StatusChip renders a compact, single-line pill or muted status token.
// Optional tap handling turns chips like Sort or Filter into direct triggers.
type StatusChip struct {
	widget.BaseWidget

	text        string
	tone        StatusChipTone
	maxWidth    float32
	interactive bool
	hovered     bool
	onTapped    func()
	background  *canvas.Rectangle
	label       *canvas.Text
}

// NewStatusChip creates a compact monospace status chip.
func NewStatusChip(text string, tone StatusChipTone, onTapped func()) *StatusChip {
	c := &StatusChip{
		text:        text,
		tone:        tone,
		interactive: onTapped != nil,
		onTapped:    onTapped,
		background:  canvas.NewRectangle(color.Transparent),
		label:       canvas.NewText(text, color.Transparent),
	}
	c.label.TextStyle = fyne.TextStyle{Monospace: true}
	c.ExtendBaseWidget(c)
	return c
}

// SetMaxWidth caps the chip's reported MinSize width so long labels elide
// cleanly instead of expanding the host window. Pass <= 0 to remove the cap.
func (c *StatusChip) SetMaxWidth(maxWidth float32) {
	if c == nil {
		return
	}
	if maxWidth < 0 {
		maxWidth = 0
	}
	if c.maxWidth == maxWidth {
		return
	}
	c.maxWidth = maxWidth
	c.Refresh()
}

// SetInteractive enables or disables hover affordances for a clickable chip.
func (c *StatusChip) SetInteractive(enabled bool) {
	if c == nil {
		return
	}
	next := enabled && c.onTapped != nil
	if c.interactive == next {
		return
	}
	c.interactive = next
	if !next {
		c.hovered = false
	}
	c.Refresh()
}

// SetState updates text and tone together, refreshing only when changed.
func (c *StatusChip) SetState(text string, tone StatusChipTone) {
	if c == nil {
		return
	}
	if c.text == text && c.tone == tone {
		return
	}
	c.text = text
	c.tone = tone
	c.label.Text = text
	c.Refresh()
}

// Text returns the chip's current text.
func (c *StatusChip) Text() string {
	if c == nil {
		return ""
	}
	return c.text
}

// Tone returns the chip's current visual tone.
func (c *StatusChip) Tone() StatusChipTone {
	if c == nil {
		return StatusChipPlain
	}
	return c.tone
}

func (c *StatusChip) Tapped(_ *fyne.PointEvent) {
	if c.onTapped != nil && c.text != "" {
		c.onTapped()
	}
}

func (c *StatusChip) MouseIn(_ *desktop.MouseEvent) {
	if !c.interactive || c.hovered {
		return
	}
	c.hovered = true
	c.Refresh()
}

func (c *StatusChip) MouseMoved(_ *desktop.MouseEvent) {}

func (c *StatusChip) MouseOut() {
	if !c.hovered {
		return
	}
	c.hovered = false
	c.Refresh()
}

func (c *StatusChip) CreateRenderer() fyne.WidgetRenderer {
	r := &statusChipRenderer{
		chip:    c,
		objects: []fyne.CanvasObject{c.background, c.label},
	}
	r.applyTheme()
	return r
}

type statusChipRenderer struct {
	chip    *StatusChip
	objects []fyne.CanvasObject
}

func (r *statusChipRenderer) Destroy() {}

func (r *statusChipRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *statusChipRenderer) MinSize() fyne.Size {
	if r.chip.text == "" {
		return fyne.Size{}
	}
	textSize := r.chip.label.TextSize
	if textSize <= 0 {
		textSize = r.chip.Theme().Size(theme.SizeNameText)
	}
	measured := fyne.MeasureText(r.chip.text, textSize, r.chip.label.TextStyle)
	horiz := statusChipHorizPad
	if r.chip.tone == StatusChipPlain {
		horiz = 0
	}
	width := measured.Width + horiz*2
	if r.chip.maxWidth > 0 && width > r.chip.maxWidth {
		width = r.chip.maxWidth
	}
	return fyne.NewSize(width, measured.Height+statusChipVertPad*2)
}

func (r *statusChipRenderer) Layout(size fyne.Size) {
	r.chip.background.Move(fyne.NewPos(0, 0))
	r.chip.background.Resize(size)

	horiz := statusChipHorizPad
	if r.chip.tone == StatusChipPlain {
		horiz = 0
	}
	avail := max(0, size.Width-horiz*2)
	display := r.chip.text
	if size.Width > 0 {
		display = truncateBadgeText(r.chip.text, avail, r.chip.label.TextSize, r.chip.label.TextStyle)
	}
	if r.chip.label.Text != display {
		r.chip.label.Text = display
		r.chip.label.Refresh()
	}

	labelMin := r.chip.label.MinSize()
	y := (size.Height - labelMin.Height) / 2
	r.chip.label.Move(fyne.NewPos(horiz, y))
	r.chip.label.Resize(fyne.NewSize(avail, labelMin.Height))
}

func (r *statusChipRenderer) Refresh() {
	r.applyTheme()
	r.Layout(r.chip.Size())
	r.chip.background.Refresh()
	r.chip.label.Refresh()
}

func (r *statusChipRenderer) applyTheme() {
	th := r.chip.Theme()
	variant := currentThemeVariant()
	r.chip.label.TextSize = th.Size(theme.SizeNameText)
	r.chip.label.Text = r.chip.text
	radius := th.Size(theme.SizeNameSelectionRadius)
	if radius <= 0 {
		radius = 4
	}
	r.chip.background.CornerRadius = radius

	if r.chip.text == "" || r.chip.tone == StatusChipPlain {
		r.chip.background.FillColor = color.Transparent
		r.chip.background.StrokeColor = color.Transparent
		r.chip.background.StrokeWidth = 0
		r.chip.label.Color = th.Color(theme.ColorNamePlaceHolder, variant)
		r.chip.label.TextStyle = fyne.TextStyle{Monospace: true}
		return
	}

	switch r.chip.tone {
	case StatusChipAccent:
		if r.chip.hovered {
			r.chip.background.FillColor = th.Color(theme.ColorNamePrimary, variant)
			r.chip.background.StrokeColor = th.Color(theme.ColorNamePrimary, variant)
			r.chip.background.StrokeWidth = 1
			r.chip.label.Color = th.Color(theme.ColorNameForegroundOnPrimary, variant)
		} else {
			r.chip.background.FillColor = th.Color(theme.ColorNameSelection, variant)
			if r.chip.interactive {
				r.chip.background.StrokeColor = th.Color(theme.ColorNamePrimary, variant)
				r.chip.background.StrokeWidth = 1
			} else {
				r.chip.background.StrokeColor = color.Transparent
				r.chip.background.StrokeWidth = 0
			}
			r.chip.label.Color = th.Color(theme.ColorNameForeground, variant)
		}
		r.chip.label.TextStyle = fyne.TextStyle{Monospace: true}
	case StatusChipError:
		r.chip.background.FillColor = th.Color(theme.ColorNameOverlayBackground, variant)
		r.chip.background.StrokeColor = th.Color(theme.ColorNameError, variant)
		r.chip.background.StrokeWidth = 1
		r.chip.label.Color = th.Color(theme.ColorNameForeground, variant)
		r.chip.label.TextStyle = fyne.TextStyle{Monospace: true}
	default: // StatusChipNeutral
		r.chip.background.FillColor = th.Color(theme.ColorNameButton, variant)
		if r.chip.hovered {
			r.chip.background.StrokeColor = th.Color(theme.ColorNamePrimary, variant)
		} else {
			r.chip.background.StrokeColor = th.Color(theme.ColorNameInputBorder, variant)
		}
		r.chip.background.StrokeWidth = 1
		r.chip.label.Color = th.Color(theme.ColorNameForeground, variant)
		r.chip.label.TextStyle = fyne.TextStyle{Monospace: true}
	}
}

func currentThemeVariant() fyne.ThemeVariant {
	if app := fyne.CurrentApp(); app != nil {
		return app.Settings().ThemeVariant()
	}
	return theme.VariantDark
}
