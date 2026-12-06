package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/config"
)

const (
	backgroundCursorAlphaScale float32 = 0.38
	fileListRowSideInset       float32 = 6
	fileListRowIconGap         float32 = 6
	fileListRowInfoGap         float32 = 8
	fileListRowCornerRadius    float32 = 4
)

// FileList wraps widget.List so primary mouse down/up events in empty list
// space can still cancel a queued outbound drag.
type FileList struct {
	widget.List
	onPrimaryPressChange func(bool)
}

// NewFileList constructs an extended FileList whose embedded widget.List is
// left unextended so the wrapper claims the widget implementation slot.
func NewFileList(
	length func() int,
	createItem func() fyne.CanvasObject,
	updateItem func(widget.ListItemID, fyne.CanvasObject),
) *FileList {
	list := &FileList{
		List: widget.List{
			Length:     length,
			CreateItem: createItem,
			UpdateItem: updateItem,
		},
	}
	list.ExtendBaseWidget(list)
	return list
}

// SetOnPrimaryPressChange sets the callback invoked on primary mouse down/up
// over empty list space.
func (l *FileList) SetOnPrimaryPressChange(onChange func(bool)) {
	l.onPrimaryPressChange = onChange
}

// MouseDown implements desktop.Mouseable for primary presses in empty list space.
func (l *FileList) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if l.onPrimaryPressChange != nil {
		l.onPrimaryPressChange(true)
	}
}

// MouseUp implements desktop.Mouseable for primary releases in empty list space.
func (l *FileList) MouseUp(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if l.onPrimaryPressChange != nil {
		l.onPrimaryPressChange(false)
	}
}

// FileListRow is the reusable visual template for a file list item.
//
// Its renderer owns a fixed set of canvas objects. List UpdateItem callbacks
// update row state and child widgets, but never replace the canvas object tree.
type FileListRow struct {
	widget.BaseWidget

	Icon      *TappableIcon
	NameLabel *FileNameLabel
	InfoLabel *widget.Label

	content              *fyne.Container
	cursorStyle          config.CursorStyleConfig
	onTapped             func()
	onPrimaryPressChange func(bool)
	hasStatus            bool
	statusColor          color.NRGBA
	selected             bool
	selectionColor       color.NRGBA
	cursor               bool
	cursorColor          color.NRGBA
}

// NewFileListRow creates a reusable file-list row with fixed content and
// decoration layers.
func NewFileListRow(cursorStyle config.CursorStyleConfig, nameColor color.NRGBA) *FileListRow {
	icon := NewTappableIcon(theme.FolderIcon(), nil)
	name := NewFileNameLabel("filename", nameColor)
	info := widget.NewLabel("info")
	info.TextStyle = fyne.TextStyle{Monospace: true}
	info.Importance = widget.LowImportance

	row := &FileListRow{
		Icon:        icon,
		NameLabel:   name,
		InfoLabel:   info,
		content:     container.New(&fileListRowContentLayout{}, icon, name, info),
		cursorStyle: cursorStyle,
	}
	row.ExtendBaseWidget(row)
	return row
}

type fileListRowContentLayout struct{}

func (fileListRowContentLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) < 3 {
		return fyne.Size{}
	}
	iconMin := objects[0].MinSize()
	nameMin := objects[1].MinSize()
	infoMin := objects[2].MinSize()
	width := fileListRowSideInset*2 + iconMin.Width + fileListRowIconGap + nameMin.Width + fileListRowInfoGap + infoMin.Width
	height := max(iconMin.Height, max(nameMin.Height, infoMin.Height))
	return fyne.NewSize(width, height)
}

func (fileListRowContentLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 3 {
		return
	}
	icon, name, info := objects[0], objects[1], objects[2]
	iconMin := icon.MinSize()
	infoMin := info.MinSize()

	left := fileListRowSideInset
	right := max(left, size.Width-fileListRowSideInset)
	availWidth := max(0, right-left)

	iconW := min(iconMin.Width, availWidth)
	iconH := min(iconMin.Height, size.Height)
	icon.Move(fyne.NewPos(left, (size.Height-iconH)/2))
	icon.Resize(fyne.NewSize(iconW, iconH))

	afterIcon := min(right, left+iconW+fileListRowIconGap)
	remaining := max(0, right-afterIcon)
	infoW := min(infoMin.Width, remaining)
	infoX := right - infoW
	info.Move(fyne.NewPos(infoX, 0))
	info.Resize(fyne.NewSize(infoW, size.Height))

	nameEnd := max(afterIcon, infoX-fileListRowInfoGap)
	nameW := max(0, nameEnd-afterIcon)
	name.Move(fyne.NewPos(afterIcon, 0))
	name.Resize(fyne.NewSize(nameW, size.Height))
}

// SetOnTapped sets the callback invoked when passive areas of the row (such as
// the size/timestamp column or padding) are tapped.
func (r *FileListRow) SetOnTapped(onTapped func()) {
	r.onTapped = onTapped
}

// SetOnPrimaryPressChange sets the callback invoked on primary mouse down/up
// over passive areas of the row.
func (r *FileListRow) SetOnPrimaryPressChange(onChange func(bool)) {
	r.onPrimaryPressChange = onChange
}

// Tapped implements fyne.Tappable for clicks outside the icon and filename widgets.
func (r *FileListRow) Tapped(_ *fyne.PointEvent) {
	if r.onTapped != nil {
		r.onTapped()
	}
}

// MouseDown implements desktop.Mouseable for primary presses outside child widgets.
func (r *FileListRow) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if r.onPrimaryPressChange != nil {
		r.onPrimaryPressChange(true)
	}
}

// MouseUp implements desktop.Mouseable for primary releases outside child widgets.
func (r *FileListRow) MouseUp(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if r.onPrimaryPressChange != nil {
		r.onPrimaryPressChange(false)
	}
}

// SetDecorations updates the row's status, selection, and cursor state.
// The renderer keeps its CanvasObject identities stable across calls.
func (r *FileListRow) SetDecorations(
	statusColor *color.NRGBA,
	selected bool,
	selectionColor color.NRGBA,
	cursor bool,
	cursorColor color.NRGBA,
) {
	hasStatus := statusColor != nil
	nextStatusColor := color.NRGBA{}
	if hasStatus {
		nextStatusColor = *statusColor
	}
	nextSelectionColor := color.NRGBA{}
	if selected {
		nextSelectionColor = selectionColor
	}
	nextCursorColor := color.NRGBA{}
	if cursor {
		nextCursorColor = cursorColor
	}

	if r.hasStatus == hasStatus &&
		r.statusColor == nextStatusColor &&
		r.selected == selected &&
		r.selectionColor == nextSelectionColor &&
		r.cursor == cursor &&
		r.cursorColor == nextCursorColor {
		return
	}

	r.hasStatus = hasStatus
	r.statusColor = nextStatusColor
	r.selected = selected
	r.selectionColor = nextSelectionColor
	r.cursor = cursor
	r.cursorColor = nextCursorColor
	r.Refresh()
}

// SetCursor updates only the cursor decoration, preserving status and
// selection state already assigned to this reusable row.
func (r *FileListRow) SetCursor(cursor bool, cursorColor color.NRGBA) {
	nextCursorColor := color.NRGBA{}
	if cursor {
		nextCursorColor = cursorColor
	}
	if r.cursor == cursor && r.cursorColor == nextCursorColor {
		return
	}

	r.cursor = cursor
	r.cursorColor = nextCursorColor
	r.Refresh()
}

// CreateRenderer builds the fixed layers used for every update of this row.
func (r *FileListRow) CreateRenderer() fyne.WidgetRenderer {
	r.ExtendBaseWidget(r)

	renderer := &fileListRowRenderer{
		row: r,
	}
	renderer.status = canvas.NewRectangle(&renderer.statusFill)
	renderer.selection = canvas.NewRectangle(&renderer.selectionFill)
	renderer.cursorBackground = canvas.NewRectangle(&renderer.cursorBackgroundFill)
	radius := r.selectionRadius()
	renderer.status.CornerRadius = radius
	renderer.selection.CornerRadius = radius
	renderer.cursorBackground.CornerRadius = radius
	renderer.cursorTop = canvas.NewRectangle(&renderer.cursorTopFill)
	renderer.cursorBottom = canvas.NewRectangle(&renderer.cursorBottomFill)
	renderer.cursorLeft = canvas.NewRectangle(&renderer.cursorLeftFill)
	renderer.cursorRight = canvas.NewRectangle(&renderer.cursorRightFill)
	renderer.objects = []fyne.CanvasObject{
		renderer.status,
		renderer.selection,
		renderer.cursorBackground,
		r.content,
		renderer.cursorTop,
		renderer.cursorBottom,
		renderer.cursorLeft,
		renderer.cursorRight,
	}
	renderer.applyColors(false)
	return renderer
}

func (r *FileListRow) selectionRadius() float32 {
	if th := r.Theme(); th != nil {
		if radius := th.Size(theme.SizeNameSelectionRadius); radius > 0 {
			return radius
		}
	}
	return fileListRowCornerRadius
}

type fileListRowRenderer struct {
	objects          []fyne.CanvasObject
	row              *FileListRow
	status           *canvas.Rectangle
	selection        *canvas.Rectangle
	cursorBackground *canvas.Rectangle
	cursorTop        *canvas.Rectangle
	cursorBottom     *canvas.Rectangle
	cursorLeft       *canvas.Rectangle
	cursorRight      *canvas.Rectangle

	statusFill           color.NRGBA
	selectionFill        color.NRGBA
	cursorBackgroundFill color.NRGBA
	cursorTopFill        color.NRGBA
	cursorBottomFill     color.NRGBA
	cursorLeftFill       color.NRGBA
	cursorRightFill      color.NRGBA
}

func (r *fileListRowRenderer) Destroy() {}

func (r *fileListRowRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *fileListRowRenderer) Layout(size fyne.Size) {
	r.row.content.Resize(size)
	r.status.Resize(size)
	r.selection.Resize(size)
	r.cursorBackground.Resize(size)

	thickness := r.cursorThickness()
	horizontalThickness := min(thickness, size.Height)
	verticalThickness := min(thickness, size.Width)

	r.cursorTop.Move(fyne.NewPos(0, 0))
	r.cursorTop.Resize(fyne.NewSize(size.Width, horizontalThickness))
	r.cursorBottom.Move(fyne.NewPos(0, max(0, size.Height-horizontalThickness)))
	r.cursorBottom.Resize(fyne.NewSize(size.Width, horizontalThickness))
	r.cursorLeft.Move(fyne.NewPos(0, 0))
	r.cursorLeft.Resize(fyne.NewSize(verticalThickness, size.Height))
	r.cursorRight.Move(fyne.NewPos(max(0, size.Width-verticalThickness), 0))
	r.cursorRight.Resize(fyne.NewSize(verticalThickness, size.Height))
}

func (r *fileListRowRenderer) MinSize() fyne.Size {
	return r.row.content.MinSize()
}

func (r *fileListRowRenderer) Refresh() {
	radius := r.row.selectionRadius()
	r.status.CornerRadius = radius
	r.selection.CornerRadius = radius
	r.cursorBackground.CornerRadius = radius
	r.applyColors(true)
}

func (r *fileListRowRenderer) applyColors(refresh bool) {
	transparent := color.NRGBA{}
	statusColor := transparent
	if r.row.hasStatus {
		statusColor = r.row.statusColor
	}
	selectionColor := transparent
	if r.row.selected {
		selectionColor = r.row.selectionColor
	}

	cursorBackgroundColor := transparent
	cursorLineColor := transparent
	if r.row.cursor {
		switch r.cursorStyle() {
		case "background":
			cursorBackgroundColor = scaleAlpha(r.row.cursorColor, backgroundCursorAlphaScale)
		case "border", "underline":
			cursorLineColor = r.row.cursorColor
		}
	}

	cursorTopColor := transparent
	cursorBottomColor := transparent
	cursorLeftColor := transparent
	cursorRightColor := transparent

	switch r.cursorStyle() {
	case "border":
		cursorTopColor = cursorLineColor
		cursorBottomColor = cursorLineColor
		cursorLeftColor = cursorLineColor
		cursorRightColor = cursorLineColor
	case "underline":
		cursorBottomColor = cursorLineColor
	}

	setRectangleColor(&r.statusFill, r.status, statusColor, refresh)
	setRectangleColor(&r.selectionFill, r.selection, selectionColor, refresh)
	setRectangleColor(&r.cursorBackgroundFill, r.cursorBackground, cursorBackgroundColor, refresh)
	setRectangleColor(&r.cursorTopFill, r.cursorTop, cursorTopColor, refresh)
	setRectangleColor(&r.cursorBottomFill, r.cursorBottom, cursorBottomColor, refresh)
	setRectangleColor(&r.cursorLeftFill, r.cursorLeft, cursorLeftColor, refresh)
	setRectangleColor(&r.cursorRightFill, r.cursorRight, cursorRightColor, refresh)
}

func (r *fileListRowRenderer) cursorStyle() string {
	switch r.row.cursorStyle.Type {
	case "border", "background":
		return r.row.cursorStyle.Type
	default:
		return "underline"
	}
}

func (r *fileListRowRenderer) cursorThickness() float32 {
	thickness := float32(r.row.cursorStyle.Thickness)
	if thickness > 0 {
		return thickness
	}
	if r.cursorStyle() == "border" {
		return 1
	}
	return 2
}

func scaleAlpha(c color.NRGBA, scale float32) color.NRGBA {
	c.A = uint8(float32(c.A) * scale)
	return c
}

func setRectangleColor(current *color.NRGBA, rect *canvas.Rectangle, next color.NRGBA, refresh bool) {
	if *current == next {
		return
	}
	*current = next
	if refresh {
		rect.Refresh()
	}
}
