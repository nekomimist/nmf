package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/fileinfo"
	"nmf/internal/keymanager"
	"nmf/internal/search"
	customtheme "nmf/internal/theme"
)

// IncrementalSearchOverlay represents a lightweight search overlay
type IncrementalSearchOverlay struct {
	searchTerm     string              // Current search term
	matches        []int               // Indexes into allFiles when searchTerm is nonempty
	currentMatch   int                 // Index within the active result set
	container      *fyne.Container     // Main container for the overlay
	background     *canvas.Rectangle   // Surface background with active/error accent border
	searchIcon     *widget.Icon        // Accent search icon
	searchLabel    *canvas.Text        // Shows current search term and match info
	searchText     *shrinkingTextLabel // Keeps long match names from expanding the window
	visible        bool                // Whether the overlay is currently visible
	debugPrint     func(format string, args ...interface{})
	keyManager     *keymanager.KeyManager // Keyboard input manager
	cancelCallback func()                 // Callback for cancellation
	allFiles       []fileinfo.FileInfo    // All files in current directory
	parent         fyne.Window            // Parent window for positioning
	closed         bool                   // Prevent double-close
	themeProvider  ThemeColorProvider
	matchers       *search.Provider
}

// NewIncrementalSearchOverlay creates a new incremental search overlay
func NewIncrementalSearchOverlay(
	files []fileinfo.FileInfo,
	keyManager *keymanager.KeyManager,
	themeProvider ThemeColorProvider,
	debugPrint func(format string, args ...interface{}),
	matchers ...*search.Provider,
) *IncrementalSearchOverlay {
	overlay := &IncrementalSearchOverlay{
		searchTerm:    "",
		allFiles:      files,
		currentMatch:  -1,
		debugPrint:    debugPrint,
		keyManager:    keyManager,
		visible:       false,
		themeProvider: themeProvider,
	}
	if len(matchers) > 0 {
		overlay.matchers = matchers[0]
	}

	overlay.createWidgets()
	return overlay
}

// createWidgets creates the UI widgets for the overlay
func (iso *IncrementalSearchOverlay) createWidgets() {
	backgroundColor := iso.overlayColor(customtheme.ColorSearchOverlayBackground)
	textColor := iso.overlayColor(customtheme.ColorSearchOverlayForeground)
	iso.background = canvas.NewRectangle(backgroundColor)
	iso.background.CornerRadius = 6
	iso.background.StrokeWidth = 2
	iso.background.StrokeColor = currentAppThemeColor(fynetheme.ColorNamePrimary)

	// Create search text with explicit contrast so theme primary/cursor colors cannot leak in.
	iso.searchLabel = canvas.NewText("", textColor)
	iso.searchLabel.TextStyle.Bold = true
	iso.searchText = newShrinkingTextLabel(iso.searchLabel)

	iso.searchIcon = widget.NewIcon(fynetheme.NewPrimaryThemedResource(fynetheme.SearchIcon()))
	row := container.NewBorder(nil, nil, iso.searchIcon, nil, iso.searchText)
	paddedRow := container.New(layout.NewCustomPaddedLayout(6, 6, 10, 10), row)

	bar := container.NewMax(iso.background, paddedRow)
	// Slight outer inset so the rounded 2px focus border stays cleanly separated
	// from both the header divider above and the first list row below.
	iso.container = container.New(layout.NewCustomPaddedLayout(4, 4, 4, 4), bar)
	iso.container.Hide() // Initially hidden
}

func (iso *IncrementalSearchOverlay) overlayColor(name string) color.NRGBA {
	if iso.themeProvider == nil {
		return color.NRGBA{}
	}
	return iso.themeProvider.GetCustomColor(name)
}

// GetContainer returns the container widget for the overlay
func (iso *IncrementalSearchOverlay) GetContainer() *fyne.Container {
	return iso.container
}

// SetCancelCallback sets the callback function for cancellation
func (iso *IncrementalSearchOverlay) SetCancelCallback(callback func()) {
	iso.cancelCallback = callback
}

// Show displays the overlay and enters search mode
func (iso *IncrementalSearchOverlay) Show(parent fyne.Window) {
	if iso.visible {
		return
	}

	iso.parent = parent
	iso.visible = true
	iso.closed = false
	iso.searchTerm = ""
	iso.currentMatch = -1

	// Update files list
	iso.updateSearch()

	// Show container
	iso.container.Show()

	// Refresh the parent window canvas to ensure layout is updated
	if parent != nil && parent.Canvas() != nil {
		parent.Canvas().Refresh(iso.container)
	}

	iso.debugPrint("IncrementalSearchOverlay: Showing overlay")
	iso.updateIMEAnchor()
}

// Hide hides the overlay and exits search mode
func (iso *IncrementalSearchOverlay) Hide() {
	iso.hide(true)
}

// HideAccepted hides the overlay after a successful search selection.
func (iso *IncrementalSearchOverlay) HideAccepted() {
	iso.hide(false)
}

func (iso *IncrementalSearchOverlay) hide(cancel bool) {
	if !iso.visible || iso.closed {
		return
	}

	iso.visible = false
	iso.closed = true
	iso.allFiles = nil
	iso.matches = nil
	iso.container.Hide()

	// Call cancel callback if this was an explicit cancellation.
	if cancel && iso.cancelCallback != nil {
		iso.cancelCallback()
	}

	iso.debugPrint("IncrementalSearchOverlay: Hiding overlay")
}

// UpdateFiles updates the file list for searching
func (iso *IncrementalSearchOverlay) UpdateFiles(files []fileinfo.FileInfo) {
	iso.allFiles = files
	if iso.visible {
		iso.updateSearch()
	}
}

// AddCharacter adds a character to the search term
func (iso *IncrementalSearchOverlay) AddCharacter(char rune) {
	if !iso.visible {
		return
	}

	iso.searchTerm += string(char)
	iso.updateSearch()
	iso.debugPrint("IncrementalSearchOverlay: Added char '%c', term: '%s'", char, iso.searchTerm)
}

// RemoveLastCharacter removes the last character from the search term
func (iso *IncrementalSearchOverlay) RemoveLastCharacter() {
	if !iso.visible || len(iso.searchTerm) == 0 {
		return
	}

	iso.searchTerm = trimLastRune(iso.searchTerm)
	iso.updateSearch()
	iso.debugPrint("IncrementalSearchOverlay: Removed last char, term: '%s'", iso.searchTerm)
}

// NextMatch moves to the next matching file
func (iso *IncrementalSearchOverlay) NextMatch() {
	if !iso.visible || iso.matchCount() == 0 {
		return
	}

	iso.currentMatch = (iso.currentMatch + 1) % iso.matchCount()
	iso.updateDisplay()
	iso.debugPrint("IncrementalSearchOverlay: Next match, index: %d", iso.currentMatch)
}

// PreviousMatch moves to the previous matching file
func (iso *IncrementalSearchOverlay) PreviousMatch() {
	if !iso.visible || iso.matchCount() == 0 {
		return
	}

	iso.currentMatch = (iso.currentMatch - 1 + iso.matchCount()) % iso.matchCount()
	iso.updateDisplay()
	iso.debugPrint("IncrementalSearchOverlay: Previous match, index: %d", iso.currentMatch)
}

// GetCurrentMatch returns the currently selected file, or nil if none
func (iso *IncrementalSearchOverlay) GetCurrentMatch() *fileinfo.FileInfo {
	if !iso.visible || iso.currentMatch < 0 || iso.currentMatch >= iso.matchCount() {
		return nil
	}
	index := iso.currentMatch
	if iso.searchTerm != "" {
		index = iso.matches[index]
	}
	return &iso.allFiles[index]
}

// GetSearchTerm returns the current search term
func (iso *IncrementalSearchOverlay) GetSearchTerm() string {
	return iso.searchTerm
}

// IsVisible returns whether the overlay is currently visible
func (iso *IncrementalSearchOverlay) IsVisible() bool {
	return iso.visible && !iso.closed
}

// updateSearch updates the matched files based on current search term
func (iso *IncrementalSearchOverlay) updateSearch() {
	iso.matches = iso.matches[:0]
	if iso.searchTerm != "" {
		matcher := iso.matchers.Build(iso.searchTerm)
		for i := range iso.allFiles {
			if matcher.Match(iso.allFiles[i].Name) {
				iso.matches = append(iso.matches, i)
			}
		}
	}
	iso.currentMatch = -1
	if iso.matchCount() > 0 {
		iso.currentMatch = 0
	}
	iso.updateDisplay()
}

func (iso *IncrementalSearchOverlay) matchCount() int {
	if iso.searchTerm == "" {
		return len(iso.allFiles)
	}
	return len(iso.matches)
}

// updateDisplay updates the overlay display with current search state
func (iso *IncrementalSearchOverlay) updateDisplay() {
	noMatch := iso.searchTerm != "" && iso.matchCount() == 0
	iso.updateAccentState(noMatch)
	if iso.matchCount() == 0 {
		if iso.searchTerm == "" {
			iso.setSearchText("Type to narrow down")
		} else {
			iso.setSearchText(fmt.Sprintf("Search: %s (no matches found)", iso.searchTerm))
		}
	} else {
		matchInfo := fmt.Sprintf("[%d/%d]", iso.currentMatch+1, iso.matchCount())
		if iso.searchTerm == "" {
			iso.setSearchText(fmt.Sprintf("Type to narrow down %s", matchInfo))
		} else {
			currentFileName := ""
			if file := iso.GetCurrentMatch(); file != nil {
				currentFileName = fmt.Sprintf(" → %s", file.Name)
			}
			iso.setSearchText(fmt.Sprintf("Search: %s %s%s", iso.searchTerm, matchInfo, currentFileName))
		}
	}
}

func (iso *IncrementalSearchOverlay) updateAccentState(noMatch bool) {
	if iso.background != nil {
		if noMatch {
			iso.background.StrokeColor = currentAppThemeColor(fynetheme.ColorNameError)
		} else {
			iso.background.StrokeColor = currentAppThemeColor(fynetheme.ColorNamePrimary)
		}
		iso.background.Refresh()
	}
	if iso.searchIcon != nil {
		if noMatch {
			iso.searchIcon.SetResource(fynetheme.NewErrorThemedResource(fynetheme.SearchIcon()))
		} else {
			iso.searchIcon.SetResource(fynetheme.NewPrimaryThemedResource(fynetheme.SearchIcon()))
		}
	}
}

func (iso *IncrementalSearchOverlay) setSearchText(text string) {
	iso.searchText.SetText(text)
	iso.updateIMEAnchor()
}

func (iso *IncrementalSearchOverlay) updateIMEAnchor() {
	if !iso.visible || iso.parent == nil || iso.searchText == nil {
		return
	}
	setIMEAnchorAtTextEnd(iso.parent, iso.searchText, iso.searchText.fullText, iso.searchLabel.TextStyle)
}

type shrinkingTextLabel struct {
	widget.BaseWidget
	text     *canvas.Text
	fullText string
}

func newShrinkingTextLabel(text *canvas.Text) *shrinkingTextLabel {
	label := &shrinkingTextLabel{
		text:     text,
		fullText: text.Text,
	}
	label.ExtendBaseWidget(label)
	return label
}

func (l *shrinkingTextLabel) SetText(text string) {
	l.fullText = text
	l.text.Text = text
	l.Refresh()
}

func (l *shrinkingTextLabel) displayText(width float32) string {
	if width <= 0 {
		return l.fullText
	}
	if textWidth(l.fullText, l.text.TextSize, l.text.TextStyle) <= width {
		return l.fullText
	}

	const ellipsis = "..."
	if textWidth(ellipsis, l.text.TextSize, l.text.TextStyle) > width {
		return ""
	}

	runes := []rune(l.fullText)
	for keep := len(runes) - 1; keep > 0; keep-- {
		prefix := keep / 2
		suffix := keep - prefix
		candidate := string(runes[:prefix]) + ellipsis + string(runes[len(runes)-suffix:])
		if textWidth(candidate, l.text.TextSize, l.text.TextStyle) <= width {
			return candidate
		}
	}
	return ellipsis
}

func (l *shrinkingTextLabel) CreateRenderer() fyne.WidgetRenderer {
	return &shrinkingTextLabelRenderer{label: l}
}

type shrinkingTextLabelRenderer struct {
	label *shrinkingTextLabel
}

func (r *shrinkingTextLabelRenderer) Layout(size fyne.Size) {
	r.label.text.Text = r.label.displayText(size.Width)
	textSize := r.label.text.MinSize()
	r.label.text.Move(fyne.NewPos(0, (size.Height-textSize.Height)/2))
	r.label.text.Resize(fyne.NewSize(size.Width, textSize.Height))
}

func (r *shrinkingTextLabelRenderer) MinSize() fyne.Size {
	textSize := fyne.MeasureText("M", r.label.text.TextSize, r.label.text.TextStyle)
	return fyne.NewSize(0, textSize.Height)
}

func (r *shrinkingTextLabelRenderer) Refresh() {
	r.Layout(r.label.Size())
	canvas.Refresh(r.label)
}

func (r *shrinkingTextLabelRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.label.text}
}

func (r *shrinkingTextLabelRenderer) Destroy() {}
