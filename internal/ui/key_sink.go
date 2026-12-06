package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"nmf/internal/keymanager"
)

// KeySink is a generic, focusable wrapper around any CanvasObject.
// When focused, it forwards all key events to the provided KeyManager
// and can capture Tab or reclaim taps on passive content.
type KeySink struct {
	widget.BaseWidget
	Content              fyne.CanvasObject
	km                   *keymanager.KeyManager
	acceptTab            bool
	focusOnTap           bool
	onFocus              func(bool)
	onPrimaryPressChange func(bool)
}

// KeySinkOption customizes KeySink behavior.
type KeySinkOption func(*KeySink)

// WithTabCapture toggles Tab key capture for focus traversal suppression.
func WithTabCapture(on bool) KeySinkOption { return func(k *KeySink) { k.acceptTab = on } }

// WithTapFocus makes taps on otherwise passive content focus the sink. Child
// controls keep receiving their own taps because Fyne dispatches to the
// deepest matching object.
func WithTapFocus(on bool) KeySinkOption { return func(k *KeySink) { k.focusOnTap = on } }

// WithFocusChanged sets a callback invoked when the sink gains or loses focus.
func WithFocusChanged(callback func(bool)) KeySinkOption {
	return func(k *KeySink) { k.onFocus = callback }
}

// WithPrimaryPressChange sets a callback invoked on primary mouse down/up over
// passive content owned by the sink.
func WithPrimaryPressChange(callback func(bool)) KeySinkOption {
	return func(k *KeySink) { k.onPrimaryPressChange = callback }
}

// NewKeySink creates a new KeySink wrapping the given content.
// By default, Tab is captured (acceptTab=true).
func NewKeySink(content fyne.CanvasObject, km *keymanager.KeyManager, opts ...KeySinkOption) *KeySink {
	k := &KeySink{
		Content:   content,
		km:        km,
		acceptTab: true,
	}
	for _, o := range opts {
		o(k)
	}
	k.ExtendBaseWidget(k)
	return k
}

// CreateRenderer delegates rendering to the underlying content.
func (k *KeySink) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(k.Content)
}

// FocusGained implements fyne.Focusable. Focus changes (including window
// focus changes, which Fyne forwards to the focused widget) reset transient
// input state so stale modifiers or held keys never leak across owners.
func (k *KeySink) FocusGained() {
	if k.km != nil {
		k.km.ResetTransientState("keysink-focus-gained")
	}
	if k.onFocus != nil {
		k.onFocus(true)
	}
}

// FocusLost implements fyne.Focusable.
func (k *KeySink) FocusLost() {
	if k.km != nil {
		k.km.ResetTransientState("keysink-focus-lost")
	}
	if k.onFocus != nil {
		k.onFocus(false)
	}
}

// TypedKey forwards typed key events to KeyManager.
func (k *KeySink) TypedKey(ev *fyne.KeyEvent) {
	if k.km != nil {
		k.km.HandleTypedKey(ev)
	}
}

// TypedRune forwards typed runes to KeyManager.
func (k *KeySink) TypedRune(r rune) {
	if k.km != nil {
		k.km.HandleTypedRune(r)
	}
}

// TypedShortcut forwards shortcut activations (including key repeats) to
// KeyManager. All shortcut types are forwarded; KeyManager reconstructs the
// underlying key for Fyne's folded standard shortcuts.
func (k *KeySink) TypedShortcut(shortcut fyne.Shortcut) {
	if k.km != nil {
		k.km.HandleShortcut(shortcut)
	}
}

// KeyDown forwards desktop key down events to KeyManager.
func (k *KeySink) KeyDown(ev *fyne.KeyEvent) {
	if k.km != nil {
		k.km.HandleKeyDown(ev)
	}
}

// KeyUp forwards desktop key up events to KeyManager.
func (k *KeySink) KeyUp(ev *fyne.KeyEvent) {
	if k.km != nil {
		k.km.HandleKeyUp(ev)
	}
}

// Tapped optionally restores focus when a tap lands on passive content owned
// by the sink, such as a label or layout padding.
func (k *KeySink) Tapped(_ *fyne.PointEvent) {
	if !k.focusOnTap {
		return
	}
	app := fyne.CurrentApp()
	if app == nil || app.Driver() == nil {
		return
	}
	if c := app.Driver().CanvasForObject(k); c != nil {
		c.Focus(k)
	}
}

// MouseDown implements desktop.Mouseable for passive areas owned by the sink.
func (k *KeySink) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if k.onPrimaryPressChange != nil {
		k.onPrimaryPressChange(true)
	}
}

// MouseUp implements desktop.Mouseable for passive areas owned by the sink.
func (k *KeySink) MouseUp(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	if k.onPrimaryPressChange != nil {
		k.onPrimaryPressChange(false)
	}
}

// AcceptsTab indicates whether to capture Tab, preventing focus traversal.
func (k *KeySink) AcceptsTab() bool { return k.acceptTab }
