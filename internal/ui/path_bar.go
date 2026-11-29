package ui

import (
	"image/color"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/fileinfo"
)

const (
	pathBarVertPad     float32 = 2
	pathBarSidePad     float32 = 6
	pathBarBadgeGap    float32 = 6
	pathBarBadgeHPad   float32 = 5
	pathBarBorderWidth float32 = 1
)

// PathBar renders the current directory path inside a compact inset surface,
// emphasizing the leaf directory segment and preserving it when eliding long paths.
type PathBar struct {
	widget.BaseWidget

	path        string
	badge       string
	parentPart  string
	leafPart    string
	interactive bool
	hovered     bool
	onTapped    func()

	background *canvas.Rectangle
	badgeBg    *canvas.Rectangle
	badgeText  *canvas.Text
	parentText *canvas.Text
	leafText   *canvas.Text
}

// NewPathBar creates an inset path display bar.
func NewPathBar(initialPath string, onTapped func()) *PathBar {
	p := &PathBar{
		interactive: onTapped != nil,
		onTapped:    onTapped,
		background:  canvas.NewRectangle(color.Transparent),
		badgeBg:     canvas.NewRectangle(color.Transparent),
		badgeText:   canvas.NewText("", color.Transparent),
		parentText:  canvas.NewText("", color.Transparent),
		leafText:    canvas.NewText("", color.Transparent),
	}
	p.badgeText.TextStyle = fyne.TextStyle{Monospace: true}
	p.badgeText.Alignment = fyne.TextAlignCenter
	p.parentText.TextStyle = fyne.TextStyle{Monospace: true}
	p.leafText.TextStyle = fyne.TextStyle{Monospace: true}
	p.applyPathParts(initialPath)
	p.ExtendBaseWidget(p)
	return p
}

// SetPath updates the displayed path.
func (p *PathBar) SetPath(path string) {
	if p == nil || p.path == path {
		return
	}
	p.applyPathParts(path)
	p.Refresh()
}

// Path returns the full untruncated path string.
func (p *PathBar) Path() string {
	if p == nil {
		return ""
	}
	return p.path
}

// SetOnTapped updates the tap callback.
func (p *PathBar) SetOnTapped(onTapped func()) {
	if p == nil {
		return
	}
	p.onTapped = onTapped
	p.interactive = onTapped != nil
	if !p.interactive && p.hovered {
		p.hovered = false
		p.Refresh()
	}
}

// SetInteractive enables or disables hover affordances (for example while a
// cached directory listing restricts navigation-only mode).
func (p *PathBar) SetInteractive(enabled bool) {
	if p == nil {
		return
	}
	next := enabled && p.onTapped != nil
	if p.interactive == next {
		return
	}
	p.interactive = next
	if !next && p.hovered {
		p.hovered = false
		p.Refresh()
	}
}

func (p *PathBar) applyPathParts(path string) {
	p.path = path
	p.badge = pathSchemeBadge(path)
	p.parentPart, p.leafPart = splitDisplayPath(path)
	p.badgeText.Text = p.badge
}

func (p *PathBar) Tapped(_ *fyne.PointEvent) {
	if p.onTapped != nil {
		p.onTapped()
	}
}

func (p *PathBar) MouseIn(_ *desktop.MouseEvent) {
	if !p.interactive || p.hovered {
		return
	}
	p.hovered = true
	p.Refresh()
}

func (p *PathBar) MouseMoved(_ *desktop.MouseEvent) {}

func (p *PathBar) MouseOut() {
	if !p.hovered {
		return
	}
	p.hovered = false
	p.Refresh()
}

func (p *PathBar) CreateRenderer() fyne.WidgetRenderer {
	r := &pathBarRenderer{
		bar:     p,
		objects: []fyne.CanvasObject{p.background, p.badgeBg, p.badgeText, p.parentText, p.leafText},
	}
	r.applyTheme()
	return r
}

type pathBarRenderer struct {
	bar     *PathBar
	objects []fyne.CanvasObject
}

func (r *pathBarRenderer) Destroy() {}

func (r *pathBarRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *pathBarRenderer) MinSize() fyne.Size {
	textSize := r.bar.Theme().Size(theme.SizeNameText)
	sample := fyne.MeasureText("M", textSize, r.bar.leafText.TextStyle)
	return fyne.NewSize(0, sample.Height+pathBarVertPad*2+pathBarBorderWidth*2)
}

func (r *pathBarRenderer) Layout(size fyne.Size) {
	r.bar.background.Move(fyne.NewPos(0, 0))
	r.bar.background.Resize(size)

	left := pathBarSidePad
	right := max(left, size.Width-pathBarSidePad)

	if r.bar.badge != "" {
		badgeTextMin := fyne.MeasureText(r.bar.badge, r.bar.badgeText.TextSize, r.bar.badgeText.TextStyle)
		badgeW := badgeTextMin.Width + pathBarBadgeHPad*2
		badgeH := min(max(0, size.Height-pathBarVertPad*2), badgeTextMin.Height+2)
		badgeY := (size.Height - badgeH) / 2
		r.bar.badgeBg.Move(fyne.NewPos(left, badgeY))
		r.bar.badgeBg.Resize(fyne.NewSize(badgeW, badgeH))
		r.bar.badgeText.Move(fyne.NewPos(left, (size.Height-badgeTextMin.Height)/2))
		r.bar.badgeText.Resize(fyne.NewSize(badgeW, badgeTextMin.Height))
		left = min(right, left+badgeW+pathBarBadgeGap)
	} else {
		r.bar.badgeBg.Move(fyne.NewPos(0, 0))
		r.bar.badgeBg.Resize(fyne.Size{})
		r.bar.badgeText.Move(fyne.NewPos(0, 0))
		r.bar.badgeText.Resize(fyne.Size{})
	}

	avail := max(0, right-left)
	parentDisp, leafDisp := fitPathParts(
		r.bar.parentPart,
		r.bar.leafPart,
		avail,
		r.bar.parentText.TextSize,
		r.bar.parentText.TextStyle,
		r.bar.leafText.TextStyle,
	)

	r.bar.parentText.Text = parentDisp
	r.bar.leafText.Text = leafDisp

	parentSize := fyne.Size{}
	if parentDisp != "" {
		parentSize = fyne.MeasureText(parentDisp, r.bar.parentText.TextSize, r.bar.parentText.TextStyle)
	}
	leafSize := fyne.Size{}
	if leafDisp != "" {
		leafSize = fyne.MeasureText(leafDisp, r.bar.leafText.TextSize, r.bar.leafText.TextStyle)
	}

	r.bar.parentText.Move(fyne.NewPos(left, (size.Height-parentSize.Height)/2))
	r.bar.parentText.Resize(fyne.NewSize(parentSize.Width, parentSize.Height))

	leafX := left + parentSize.Width
	r.bar.leafText.Move(fyne.NewPos(leafX, (size.Height-leafSize.Height)/2))
	r.bar.leafText.Resize(fyne.NewSize(max(0, right-leafX), leafSize.Height))
}

func (r *pathBarRenderer) Refresh() {
	r.applyTheme()
	r.Layout(r.bar.Size())
	r.bar.background.Refresh()
	r.bar.badgeBg.Refresh()
	r.bar.badgeText.Refresh()
	r.bar.parentText.Refresh()
	r.bar.leafText.Refresh()
}

func (r *pathBarRenderer) applyTheme() {
	th := r.bar.Theme()
	variant := currentThemeVariant()
	textSize := th.Size(theme.SizeNameText)
	captionSize := th.Size(theme.SizeNameCaptionText)
	if captionSize <= 0 {
		captionSize = max(10, textSize-2)
	}
	radius := th.Size(theme.SizeNameSelectionRadius)
	if radius <= 0 {
		radius = 4
	}

	r.bar.background.FillColor = th.Color(theme.ColorNameInputBackground, variant)
	if r.bar.hovered {
		r.bar.background.StrokeColor = th.Color(theme.ColorNamePrimary, variant)
	} else {
		r.bar.background.StrokeColor = th.Color(theme.ColorNameInputBorder, variant)
	}
	r.bar.background.StrokeWidth = pathBarBorderWidth
	r.bar.background.CornerRadius = radius

	r.bar.parentText.TextSize = textSize
	r.bar.parentText.Color = th.Color(theme.ColorNamePlaceHolder, variant)
	r.bar.leafText.TextSize = textSize
	r.bar.leafText.Color = th.Color(theme.ColorNameForeground, variant)

	r.bar.badgeText.Text = r.bar.badge
	r.bar.badgeText.TextSize = captionSize
	r.bar.badgeBg.CornerRadius = 3
	if r.bar.badge == "" {
		r.bar.badgeBg.FillColor = color.Transparent
		r.bar.badgeBg.StrokeColor = color.Transparent
		r.bar.badgeBg.StrokeWidth = 0
		r.bar.badgeText.Color = color.Transparent
		return
	}
	r.bar.badgeBg.FillColor = th.Color(theme.ColorNameSelection, variant)
	r.bar.badgeBg.StrokeColor = th.Color(theme.ColorNamePrimary, variant)
	r.bar.badgeBg.StrokeWidth = 1
	r.bar.badgeText.Color = th.Color(theme.ColorNameForeground, variant)
}

func pathSchemeBadge(path string) string {
	if archiveFile, _, ok := fileinfo.SplitArchivePath(path); ok {
		lower := strings.ToLower(archiveFile)
		switch {
		case strings.HasSuffix(lower, ".zip"):
			return "ZIP"
		case strings.HasSuffix(lower, ".tar"),
			strings.HasSuffix(lower, ".tar.gz"),
			strings.HasSuffix(lower, ".tgz"),
			strings.HasSuffix(lower, ".tar.bz2"),
			strings.HasSuffix(lower, ".tbz2"),
			strings.HasSuffix(lower, ".tar.xz"),
			strings.HasSuffix(lower, ".txz"),
			strings.HasSuffix(lower, ".tar.zst"):
			return "TAR"
		default:
			ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(lower)), ".")
			if ext != "" && len(ext) <= 4 {
				return ext
			}
			return "ARC"
		}
	}
	if fileinfo.IsSMBDisplay(path) {
		return "SMB"
	}
	return ""
}

// splitDisplayPath divides path into a dimmed parent prefix (including trailing
// separator) and a highlighted leaf segment so the current directory stands out.
func splitDisplayPath(path string) (parent, leaf string) {
	if path == "" {
		return "", ""
	}

	if archiveFile, inner, ok := fileinfo.SplitArchivePath(path); ok {
		if inner == "." {
			// Highlight the decoded archive filename plus "!/" at the archive root.
			outerParent, outerLeaf := splitStandardPath(archiveFile)
			return outerParent, outerLeaf + "!/"
		}
		trimmedInner := strings.TrimRight(inner, "/\\")
		lastSep := strings.LastIndexAny(trimmedInner, "/\\")
		if lastSep < 0 {
			return archiveFile + "!/", trimmedInner
		}
		return archiveFile + "!/" + trimmedInner[:lastSep+1], trimmedInner[lastSep+1:]
	}

	// SMB root like smb://server/share or smb://server/share/
	if fileinfo.IsSMBDisplay(path) {
		const scheme = "smb://"
		rest := path[len(scheme):]
		trimmed := strings.TrimRight(rest, "/")
		lastSlash := strings.LastIndex(trimmed, "/")
		if lastSlash < 0 {
			return scheme, rest
		}
		splitAt := len(scheme) + lastSlash + 1
		return path[:splitAt], path[splitAt:]
	}

	return splitStandardPath(path)
}

func splitStandardPath(path string) (parent, leaf string) {
	trimmed := strings.TrimRight(path, "/\\")
	// Root paths ("/", "C:\", "C:") stay completely highlighted as the leaf.
	if trimmed == "" || (len(trimmed) == 2 && trimmed[1] == ':') {
		return "", path
	}
	lastSep := strings.LastIndexAny(trimmed, "/\\")
	if lastSep < 0 {
		return "", path
	}
	return path[:lastSep+1], path[lastSep+1:]
}

func fitPathParts(parent, leaf string, maxWidth, textSize float32, parentStyle, leafStyle fyne.TextStyle) (string, string) {
	if maxWidth <= 0 {
		return "", ""
	}
	leafW := float32(0)
	if leaf != "" {
		leafW = textWidth(leaf, textSize, leafStyle)
	}
	parentW := float32(0)
	if parent != "" {
		parentW = textWidth(parent, textSize, parentStyle)
	}
	if parentW+leafW <= maxWidth {
		return parent, leaf
	}

	const ellipsis = "..."
	if leafW >= maxWidth {
		return "", middleElideText(leaf, maxWidth, textSize, leafStyle)
	}

	if parent == "" {
		return "", middleElideText(leaf, maxWidth, textSize, leafStyle)
	}

	parentBudget := maxWidth - leafW
	ellipsisW := textWidth(ellipsis, textSize, parentStyle)
	if ellipsisW > parentBudget {
		return "", leaf
	}

	runes := []rune(parent)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		candidate := ellipsis + string(runes[len(runes)-mid:])
		if textWidth(candidate, textSize, parentStyle) <= parentBudget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ellipsis, leaf
	}
	return ellipsis + string(runes[len(runes)-lo:]), leaf
}

func middleElideText(text string, maxWidth, textSize float32, style fyne.TextStyle) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	if textWidth(text, textSize, style) <= maxWidth {
		return text
	}
	const ellipsis = "..."
	if textWidth(ellipsis, textSize, style) > maxWidth {
		return ""
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		prefix := mid / 2
		suffix := mid - prefix
		candidate := string(runes[:prefix]) + ellipsis + string(runes[len(runes)-suffix:])
		if textWidth(candidate, textSize, style) <= maxWidth {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ellipsis
	}
	prefix := lo / 2
	suffix := lo - prefix
	return string(runes[:prefix]) + ellipsis + string(runes[len(runes)-suffix:])
}
