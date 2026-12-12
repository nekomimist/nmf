package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/config"
	"nmf/internal/fileinfo"
	"nmf/internal/keymanager"
	customtheme "nmf/internal/theme"
	"nmf/internal/ui"
)

const (
	statusNoticeDuration                   = 5 * time.Second
	directoryCacheStatusBadgeDelay         = 250 * time.Millisecond
	filterChipMaxWidth             float32 = 220
	cacheBadgeHorizPad             float32 = 6
)

// tapShield absorbs pointer taps so an overlaid badge does not forward clicks
// to interactive chips underneath it.
type tapShield struct {
	widget.BaseWidget
	content fyne.CanvasObject
}

func newTapShield(content fyne.CanvasObject) *tapShield {
	s := &tapShield{content: content}
	s.ExtendBaseWidget(s)
	return s
}

func (s *tapShield) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(s.content)
}

func (s *tapShield) Tapped(_ *fyne.PointEvent)          {}
func (s *tapShield) TappedSecondary(_ *fyne.PointEvent) {}

// fixedHeightStackLayout stacks its children like container.NewStack, but
// keeps MinSize().Height equal to the tallest child regardless of visibility so
// switching between stats, notices, and cache overlays never shifts the list.
type fixedHeightStackLayout struct{}

func (fixedHeightStackLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var maxW, maxH float32
	for _, o := range objects {
		minSize := o.MinSize()
		if minSize.Height > maxH {
			maxH = minSize.Height
		}
		if o.Visible() && minSize.Width > maxW {
			maxW = minSize.Width
		}
	}
	return fyne.NewSize(maxW, maxH)
}

func (fixedHeightStackLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	pos := fyne.NewPos(0, 0)
	for _, o := range objects {
		o.Move(pos)
		o.Resize(size)
	}
}

type directoryCacheStatusBadge struct {
	container     *fyne.Container
	content       *fyne.Container
	background    *canvas.Rectangle
	label         *widget.Label
	theme         fyne.Theme
	themeProvider *customtheme.CustomTheme
	stale         bool
	afterFunc     func(time.Duration, func())
}

type directoryCacheStatusBadgeTheme struct {
	fyne.Theme
	foreground color.Color
}

func (t *directoryCacheStatusBadgeTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if name == fynetheme.ColorNameForeground {
		return t.foreground
	}
	return t.Theme.Color(name, variant)
}

func statusThemeVariant() fyne.ThemeVariant {
	if app := fyne.CurrentApp(); app != nil {
		return app.Settings().ThemeVariant()
	}
	return fynetheme.VariantDark
}

func newDirectoryCacheStatusBadge(themeProvider *customtheme.CustomTheme) *directoryCacheStatusBadge {
	variant := statusThemeVariant()
	background := canvas.NewRectangle(themeProvider.GetCustomColor(customtheme.ColorSearchOverlayBackground))
	background.CornerRadius = 4
	background.StrokeWidth = 1
	background.StrokeColor = themeProvider.Color(fynetheme.ColorNameInputBorder, variant)
	label := widget.NewLabel("")
	label.TextStyle = fyne.TextStyle{Monospace: true}
	badgeTheme := &directoryCacheStatusBadgeTheme{
		Theme:      themeProvider,
		foreground: themeProvider.GetCustomColor(customtheme.ColorSearchOverlayForeground),
	}
	paddedLabel := container.New(
		layout.NewCustomPaddedLayout(0, 0, cacheBadgeHorizPad, cacheBadgeHorizPad),
		container.NewThemeOverride(label, badgeTheme),
	)
	content := container.NewStack(background, newTapShield(paddedLabel))
	content.Hide()
	badge := &directoryCacheStatusBadge{
		container:     container.NewBorder(nil, nil, nil, content),
		content:       content,
		background:    background,
		label:         label,
		theme:         badgeTheme,
		themeProvider: themeProvider,
		afterFunc: func(delay time.Duration, callback func()) {
			time.AfterFunc(delay, callback)
		},
	}
	return badge
}

func (b *directoryCacheStatusBadge) setText(text string) {
	b.setState(text, false)
}

func (b *directoryCacheStatusBadge) setState(text string, stale bool) {
	if b == nil || b.container == nil || b.content == nil || b.label == nil {
		return
	}
	if text == "" {
		wasStale := b.stale
		b.stale = false
		if wasStale {
			b.applyStrokeColor()
			b.background.Refresh()
		}
		if b.content.Visible() {
			b.content.Hide()
		}
		return
	}
	changed := false
	wasVisible := b.content.Visible()
	if b.stale != stale || !wasVisible {
		b.stale = stale
		b.applyStrokeColor()
		changed = true
	}
	if b.label.Text != text {
		b.label.SetText(text)
		changed = true
	}
	if !wasVisible {
		b.content.Show()
		changed = true
	}
	if changed {
		// Reposition the badge without refreshing the label's theme override.
		b.background.Refresh()
		b.container.Layout.Layout(b.container.Objects, b.container.Size())
		canvas.Refresh(b.container)
	}
}

func (b *directoryCacheStatusBadge) applyStrokeColor() {
	if b == nil || b.background == nil || b.themeProvider == nil {
		return
	}
	variant := statusThemeVariant()
	if b.stale {
		b.background.StrokeColor = b.themeProvider.Color(fynetheme.ColorNameError, variant)
		return
	}
	b.background.StrokeColor = b.themeProvider.Color(fynetheme.ColorNameInputBorder, variant)
}

type mainStatusBar struct {
	container     *fyne.Container
	statsRow      *fyne.Container
	noticeRow     *fyne.Container
	noticeAccent  *canvas.Rectangle
	markChip      *ui.StatusChip
	entryLabel    *widget.Label
	filterChip    *ui.StatusChip
	storageLabel  *widget.Label
	sortChip      *ui.StatusChip
	themeProvider *customtheme.CustomTheme
}

func newMainStatusBar(
	statusLabel *widget.Label,
	cacheBadge *directoryCacheStatusBadge,
	themeProvider *customtheme.CustomTheme,
	onFilterTap func(),
	onSortTap func(),
) *mainStatusBar {
	markChip := ui.NewStatusChip("Mark: 0", ui.StatusChipPlain, nil)

	entryLabel := widget.NewLabel("Entry: 0/0")
	entryLabel.TextStyle = fyne.TextStyle{Monospace: true}
	entryLabel.Importance = widget.LowImportance

	filterChip := ui.NewStatusChip("", ui.StatusChipAccent, onFilterTap)
	filterChip.SetMaxWidth(filterChipMaxWidth)
	filterChip.Hide()

	storageLabel := widget.NewLabel("")
	storageLabel.TextStyle = fyne.TextStyle{Monospace: true}
	storageLabel.Importance = widget.LowImportance
	storageLabel.Alignment = fyne.TextAlignTrailing
	storageLabel.Truncation = fyne.TextTruncateClip

	sortChip := ui.NewStatusChip("Name ↑", ui.StatusChipNeutral, onSortTap)

	leftGroup := container.NewHBox(
		markChip,
		statusSegmentGap(8),
		entryLabel,
		statusSegmentGap(8),
		filterChip,
	)
	rightGroup := container.NewHBox(
		statusSegmentGap(8),
		sortChip,
	)
	statsRow := container.NewBorder(nil, nil, leftGroup, rightGroup, storageLabel)

	accentColor := color.Color(color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0xff})
	if themeProvider != nil {
		accentColor = themeProvider.Color(fynetheme.ColorNamePrimary, statusThemeVariant())
	}
	noticeAccent := canvas.NewRectangle(accentColor)
	noticeAccent.CornerRadius = 1
	noticeAccent.SetMinSize(fyne.NewSize(3, 0))
	noticeRow := container.New(
		layout.NewCustomPaddedLayout(1, 1, 0, 0),
		container.NewBorder(
			nil,
			nil,
			container.New(layout.NewCustomPaddedLayout(2, 2, 0, 6), noticeAccent),
			nil,
			statusLabel,
		),
	)
	noticeRow.Hide()

	layers := []fyne.CanvasObject{statsRow, noticeRow}
	if cacheBadge != nil && cacheBadge.container != nil {
		layers = append(layers, cacheBadge.container)
	}

	return &mainStatusBar{
		container:     container.New(fixedHeightStackLayout{}, layers...),
		statsRow:      statsRow,
		noticeRow:     noticeRow,
		noticeAccent:  noticeAccent,
		markChip:      markChip,
		entryLabel:    entryLabel,
		filterChip:    filterChip,
		storageLabel:  storageLabel,
		sortChip:      sortChip,
		themeProvider: themeProvider,
	}
}

func statusSegmentGap(width float32) fyne.CanvasObject {
	spacer := canvas.NewRectangle(color.Transparent)
	spacer.SetMinSize(fyne.NewSize(width, 0))
	return spacer
}

func (s *mainStatusBar) update(fm *FileManager) {
	if s == nil || fm == nil {
		return
	}
	if fm.statusNotice != "" {
		if s.themeProvider != nil && s.noticeAccent != nil {
			s.noticeAccent.FillColor = s.themeProvider.Color(fynetheme.ColorNamePrimary, statusThemeVariant())
			s.noticeAccent.Refresh()
		}
		if s.statsRow.Visible() {
			s.statsRow.Hide()
		}
		if !s.noticeRow.Visible() {
			s.noticeRow.Show()
		}
		s.noticeRow.Refresh()
		return
	}

	stats := fm.browserModel().ListingStats()
	markedText := formatMarkedStatus(stats.MarkedEntries, stats.MarkedSize)
	if stats.MarkedEntries > 0 {
		s.markChip.SetState(markedText, ui.StatusChipAccent)
	} else {
		s.markChip.SetState(markedText, ui.StatusChipPlain)
	}

	s.entryLabel.SetText(fmt.Sprintf("Entry: %d/%d", stats.VisibleEntries, stats.TotalEntries))

	filterPattern := activeFilterDisplayPattern(fm.browserModel().Filter())
	if filterPattern != "" {
		s.filterChip.SetState(fmt.Sprintf("Filter: %s", filterPattern), ui.StatusChipAccent)
		if !s.filterChip.Visible() {
			s.filterChip.Show()
		}
	} else if s.filterChip.Visible() {
		s.filterChip.SetState("", ui.StatusChipPlain)
		s.filterChip.Hide()
	}

	free, used, total := formatStorageStatus(stats.Storage, stats.StorageKnown)
	s.storageLabel.SetText(fmt.Sprintf("Free: %s  Used: %s  Total: %s", free, used, total))

	s.sortChip.SetState(formatSortChipText(fm.browserModel().Sort()), ui.StatusChipNeutral)

	if s.noticeRow.Visible() {
		s.noticeRow.Hide()
	}
	if !s.statsRow.Visible() {
		s.statsRow.Show()
	}
	s.statsRow.Refresh()
}

func formatMarkedStatus(count int, size int64) string {
	marked := fmt.Sprintf("Mark: %d", count)
	if count > 0 {
		marked += fmt.Sprintf(" (%s)", fileinfo.FormatFileSize(size))
	}
	return marked
}

func formatStorageStatus(storage fileinfo.StorageInfo, known bool) (free, used, total string) {
	if !known {
		return "-", "-", "-"
	}
	return fileinfo.FormatFileSize(int64(storage.Free)),
		fileinfo.FormatFileSize(int64(storage.Used)),
		fileinfo.FormatFileSize(int64(storage.Total))
}

func activeFilterDisplayPattern(filter *config.FilterEntry) string {
	if filter == nil {
		return ""
	}
	return strings.TrimSpace(config.EffectiveFilterPattern(filter.Pattern))
}

func formatSortChipText(sortConfig config.SortConfig) string {
	var field string
	switch strings.ToLower(strings.TrimSpace(sortConfig.SortBy)) {
	case "size":
		field = "Size"
	case "modified":
		field = "Date"
	case "extension":
		field = "Ext"
	default:
		field = "Name"
	}

	arrow := "↑"
	if strings.EqualFold(strings.TrimSpace(sortConfig.SortOrder), "desc") {
		arrow = "↓"
	}
	return field + " " + arrow
}

func (s *mainStatusBar) setInteractive(enabled bool) {
	if s == nil {
		return
	}
	s.filterChip.SetInteractive(enabled)
	s.sortChip.SetInteractive(enabled)
}

func (fm *FileManager) updateStatusBar() {
	if fm == nil {
		return
	}
	interactive := !fm.directoryListingNavigationOnly()
	if fm.pathDisplay != nil {
		fm.pathDisplay.SetInteractive(fm.mainScreenCommandAllowed(keymanager.CommandPathEdit))
	}
	if fm.statusBarView != nil {
		if fm.statusLabel != nil {
			fm.statusLabel.SetText(fm.statusNotice)
		}
		fm.statusBarView.setInteractive(interactive)
		fm.statusBarView.update(fm)
	} else if fm.statusLabel != nil {
		fm.statusLabel.SetText(fm.statusBarText())
	}
	if fm.cacheStatusBadge != nil {
		text := ""
		stale := false
		if fm.cacheStatusBadgeReady {
			text = fm.directoryCacheStatusText()
			stale = fm.directoryListingState == directoryListingCachedStale
		}
		fm.cacheStatusBadge.setState(text, stale)
	}
}

func (fm *FileManager) onDirectoryListingStateChanged(previous, state directoryListingState) {
	if state == directoryListingFresh || state == directoryListingDriveUnavailable {
		fm.cacheStatusBadgeGen++
		fm.cacheStatusBadgeReady = false
		fm.updateStatusBar()
		return
	}

	// Entering a provisional view starts a new delay. A refreshing-to-stale
	// transition keeps the same delay so a fast failure does not flash either.
	if state == directoryListingCachedRefreshing || previous == directoryListingFresh || previous == directoryListingDriveUnavailable {
		fm.startDirectoryCacheStatusBadgeDelay()
		return
	}
	fm.updateStatusBar()
}

func (fm *FileManager) startDirectoryCacheStatusBadgeDelay() {
	fm.cacheStatusBadgeGen++
	generation := fm.cacheStatusBadgeGen
	fm.cacheStatusBadgeReady = false
	fm.updateStatusBar()

	badge := fm.cacheStatusBadge
	if badge == nil || badge.afterFunc == nil {
		return
	}
	badge.afterFunc(directoryCacheStatusBadgeDelay, func() {
		if fm.isWindowClosed() {
			return
		}
		fyne.Do(func() {
			fm.revealDirectoryCacheStatusBadge(generation)
		})
	})
}

func (fm *FileManager) revealDirectoryCacheStatusBadge(generation uint64) {
	if fm == nil || fm.isWindowClosed() || fm.cacheStatusBadgeGen != generation ||
		fm.directoryListingState == directoryListingFresh {
		return
	}
	fm.cacheStatusBadgeReady = true
	fm.updateStatusBar()
}

func (fm *FileManager) statusBarText() string {
	// While a notice is active it fully replaces the normal status line so
	// the label never grows past one line (see ui_setup.go's Truncation
	// setting on fm.statusLabel, which relies on this invariant).
	if fm.statusNotice != "" {
		return fm.statusNotice
	}

	stats := fm.browserModel().ListingStats()
	free, used, total := formatStorageStatus(stats.Storage, stats.StorageKnown)
	marked := formatMarkedStatus(stats.MarkedEntries, stats.MarkedSize)
	return fmt.Sprintf("%s | Entry: %d/%d | Free: %s | Used: %s | Total: %s",
		marked, stats.VisibleEntries, stats.TotalEntries, free, used, total)
}

func (fm *FileManager) directoryCacheStatusText() string {
	switch fm.directoryListingState {
	case directoryListingCachedRefreshing:
		return "Cached listing — refreshing; navigation only"
	case directoryListingCachedStale:
		return "Cached listing — refresh failed; navigation only"
	default:
		return ""
	}
}

func parentFallbackStatusNotice(requestedPath, openedPath string) string {
	return fmt.Sprintf("Path not found; opened nearest parent: %s → %s", requestedPath, openedPath)
}

// showStatusNotice appends a short-lived, non-modal notice to the status bar.
// The generation token prevents an older timer from clearing a newer message.
func (fm *FileManager) showStatusNotice(notice string) {
	if fm == nil || notice == "" {
		return
	}
	fm.statusNoticeGeneration++
	generation := fm.statusNoticeGeneration
	fm.statusNotice = notice
	fm.updateStatusBar()

	time.AfterFunc(statusNoticeDuration, func() {
		fyne.Do(func() {
			fm.expireStatusNotice(generation)
		})
	})
}

// expireStatusNotice clears the notice if generation still matches the most
// recently shown one, i.e. no newer notice (or clearStatusNotice) has
// superseded it since the timer was scheduled. Split out from showStatusNotice
// so the stale-timer guard can be exercised directly by tests without
// waiting for the real statusNoticeDuration.
func (fm *FileManager) expireStatusNotice(generation uint64) {
	if fm.isWindowClosed() || fm.statusNoticeGeneration != generation {
		return
	}
	fm.statusNotice = ""
	fm.updateStatusBar()
}

// clearStatusNotice removes a previous navigation result when another
// directory load begins. It also invalidates that notice's expiry callback.
func (fm *FileManager) clearStatusNotice() {
	if fm == nil {
		return
	}
	fm.statusNoticeGeneration++
	if fm.statusNotice == "" {
		return
	}
	fm.statusNotice = ""
	fm.updateStatusBar()
}
