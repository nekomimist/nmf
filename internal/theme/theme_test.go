package theme

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"nmf/internal/config"
)

func TestCustomThemeAppliesSurfacePaletteAndDelegatesUnsetColors(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	tests := []struct {
		name    string
		dark    bool
		palette map[fyne.ThemeColorName]color.Color
	}{
		{name: "dark", dark: true, palette: darkPalette},
		{name: "light", dark: false, palette: lightPalette},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{Theme: config.ThemeConfig{Dark: tt.dark}}
			customTheme := &CustomTheme{config: cfg}
			variant := theme.VariantLight
			base := theme.LightTheme()
			if tt.dark {
				variant = theme.VariantDark
				base = theme.DarkTheme()
			}

			for _, name := range []fyne.ThemeColorName{
				theme.ColorNameOverlayBackground,
				theme.ColorNameSeparator,
				theme.ColorNamePrimary,
				theme.ColorNameForegroundOnError,
			} {
				got := color.NRGBAModel.Convert(customTheme.Color(name, variant))
				want := color.NRGBAModel.Convert(tt.palette[name])
				if got != want {
					t.Fatalf("%s = %#v, want palette %#v", name, got, want)
				}
			}

			got := color.NRGBAModel.Convert(customTheme.Color(theme.ColorNameWarning, variant))
			want := color.NRGBAModel.Convert(base.Color(theme.ColorNameWarning, variant))
			if got != want {
				t.Fatalf("warning color = %#v, want base warning %#v", got, want)
			}
		})
	}
}

func TestCustomThemeAppColorOverrides(t *testing.T) {
	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Dark: true,
			Colors: map[string]config.ThemeColorConfig{
				ColorCursor: {
					Value:       &config.ThemeColorValue{RGBA: [4]uint8{1, 2, 3, 4}, IsRGBA: true},
					Light:       &config.ThemeColorValue{Name: "foreground"},
					DarkDefault: true,
				},
			},
		},
	}
	customTheme := &CustomTheme{config: cfg}

	if got, want := customTheme.GetCustomColor(ColorCursor), darkAppColorDefaults[ColorCursor]; got != want {
		t.Fatalf("dark cursor = %#v, want default %#v", got, want)
	}

	got := color.NRGBAModel.Convert(customTheme.GetCustomColorForVariant(ColorCursor, false))
	want := color.NRGBAModel.Convert(lightPalette[theme.ColorNameForeground])
	if got != want {
		t.Fatalf("light cursor = %#v, want light foreground %#v", got, want)
	}
}

func TestCustomThemeFyneBackedAppColorDefaults(t *testing.T) {
	cfg := &config.Config{Theme: config.ThemeConfig{Dark: false}}
	customTheme := &CustomTheme{config: cfg}

	tests := []struct {
		name  string
		color string
		want  color.Color
	}{
		{name: "line edit cursor", color: ColorLineEditCursor, want: customTheme.Color(theme.ColorNamePrimary, theme.VariantLight)},
		{name: "line edit selection", color: ColorLineEditSelection, want: customTheme.Color(theme.ColorNameSelection, theme.VariantLight)},
		{name: "dialog list cursor", color: ColorDialogListCursor, want: customTheme.Color(theme.ColorNameSelection, theme.VariantLight)},
		{name: "menu cursor", color: ColorMenuCursor, want: customTheme.Color(theme.ColorNameFocus, theme.VariantLight)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := color.NRGBAModel.Convert(customTheme.GetCustomColor(tt.color))
			want := color.NRGBAModel.Convert(tt.want)
			if got != want {
				t.Fatalf("%s = %#v, want %#v", tt.color, got, want)
			}
			if !IsAppColorName(tt.color) {
				t.Fatalf("%s should be an app color name", tt.color)
			}
		})
	}
}

func TestDialogOverrideThemeRestoresCompactInnerPaddingWithoutChangingBase(t *testing.T) {
	cfg := &config.Config{
		Theme: config.ThemeConfig{Dark: true, FontSize: 14},
		UI:    config.UIConfig{ItemSpacing: 4},
	}
	base := &CustomTheme{config: cfg}

	if got := base.Size(theme.SizeNameInnerPadding); got != 0 {
		t.Fatalf("base inner padding = %v, want 0 for compact main list", got)
	}
	if got := base.Size(theme.SizeNameButtonRadius); got != 6 {
		t.Fatalf("base button radius = %v, want 6", got)
	}

	dialogTheme := NewDialogOverrideTheme(base)
	if got := dialogTheme.Size(theme.SizeNameInnerPadding); got != dialogInnerPadding {
		t.Fatalf("dialog inner padding = %v, want %v", got, dialogInnerPadding)
	}
	if got := dialogTheme.Size(theme.SizeNamePadding); got != dialogMinPadding {
		t.Fatalf("dialog padding = %v, want %v", got, dialogMinPadding)
	}
	if got := dialogTheme.Size(theme.SizeNameText); got != 14 {
		t.Fatalf("dialog text size = %v, want 14", got)
	}

	wideCfg := &config.Config{UI: config.UIConfig{ItemSpacing: 10}}
	wideDialogTheme := NewDialogOverrideTheme(&CustomTheme{config: wideCfg})
	if got := wideDialogTheme.Size(theme.SizeNamePadding); got != 10 {
		t.Fatalf("wide dialog padding = %v, want base padding 10", got)
	}

	chromeTheme := NewChromeOverrideTheme(base)
	if got := chromeTheme.Size(theme.SizeNameInnerPadding); got != chromeInnerPadding {
		t.Fatalf("chrome inner padding = %v, want %v", got, chromeInnerPadding)
	}
	if got := chromeTheme.Size(theme.SizeNamePadding); got != chromeMinPadding {
		t.Fatalf("chrome padding = %v, want %v", got, chromeMinPadding)
	}
}

func TestCustomThemeMonospaceFontDoesNotFallBackToCustomFont(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	cfg := &config.Config{
		Theme: config.ThemeConfig{
			FontPath: theme.DefaultTextFont().Name(),
		},
	}
	customTheme := &CustomTheme{config: cfg}
	customTheme.customFont = fyne.NewStaticResource("ui.ttf", theme.DefaultTextFont().Content())
	customTheme.monospaceFont = nil

	got := customTheme.Font(fyne.TextStyle{Monospace: true})
	if got == nil {
		t.Fatal("monospace font = nil, want a Fyne built-in monospace fallback")
	}
	if got.Name() == "ui.ttf" {
		t.Fatalf("monospace font = %v, must not fall back to proportional customFont", got)
	}
	want := customTheme.fyneTheme().Font(fyne.TextStyle{Monospace: true})
	if got.Name() != want.Name() {
		t.Fatalf("monospace font = %v, want Fyne built-in monospace font %v", got, want)
	}
}

func TestCustomThemeFyneBackedAppColorOverrides(t *testing.T) {
	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Colors: map[string]config.ThemeColorConfig{
				ColorDialogListCursor: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{9, 8, 7, 6}, IsRGBA: true},
				},
			},
		},
	}
	customTheme := &CustomTheme{config: cfg}

	if got, want := customTheme.GetCustomColor(ColorDialogListCursor), (color.NRGBA{9, 8, 7, 6}); got != want {
		t.Fatalf("dialog list cursor = %#v, want %#v", got, want)
	}
}

func TestCustomThemeTranslucentColorsStayStraightAlpha(t *testing.T) {
	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Dark: true,
			Colors: map[string]config.ThemeColorConfig{
				ColorStatusModified: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{0xf5, 0x9e, 0x0b, 0x40}, IsRGBA: true},
				},
			},
		},
	}
	customTheme := &CustomTheme{config: cfg}

	tests := []struct {
		name      string
		colorName string
		want      color.NRGBA
	}{
		{name: "default added", colorName: ColorStatusAdded, want: color.NRGBA{0x22, 0xc5, 0x5e, 0x40}},
		{name: "default selection", colorName: ColorSelectionBackground, want: color.NRGBA{0x3b, 0x82, 0xf6, 0x52}},
		{name: "configured override", colorName: ColorStatusModified, want: color.NRGBA{0xf5, 0x9e, 0x0b, 0x40}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := customTheme.GetCustomColor(tt.colorName)
			if got != tt.want {
				t.Fatalf("%s = %#v, want %#v", tt.colorName, got, tt.want)
			}
			// Round-tripping through color.NRGBAModel must preserve the hue instead
			// of un-premultiplying and clamping channels that exceed alpha.
			if roundTrip := color.NRGBAModel.Convert(got).(color.NRGBA); roundTrip != tt.want {
				t.Fatalf("%s NRGBAModel round-trip = %#v, want %#v", tt.colorName, roundTrip, tt.want)
			}
			r, g, b, a := got.RGBA()
			if r > a || g > a || b > a {
				t.Fatalf("%s premultiplied RGBA() = (%d,%d,%d,%d), channels must not exceed alpha", tt.colorName, r, g, b, a)
			}
		})
	}
}

func TestScopedOverrideThemes(t *testing.T) {
	cfg := &config.Config{
		Theme: config.ThemeConfig{
			Colors: map[string]config.ThemeColorConfig{
				ColorLineEditCursor: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{1, 2, 3, 4}, IsRGBA: true},
				},
				ColorLineEditSelection: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{5, 6, 7, 8}, IsRGBA: true},
				},
				ColorDialogListCursor: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{9, 10, 11, 12}, IsRGBA: true},
				},
				ColorMenuCursor: {
					Value: &config.ThemeColorValue{RGBA: [4]uint8{13, 14, 15, 16}, IsRGBA: true},
				},
			},
		},
	}
	customTheme := &CustomTheme{config: cfg}

	lineEditTheme := NewLineEditOverrideTheme(theme.LightTheme(), customTheme)
	if got, want := lineEditTheme.Color(theme.ColorNamePrimary, theme.VariantLight), (color.NRGBA{1, 2, 3, 4}); got != want {
		t.Fatalf("line edit primary = %#v, want %#v", got, want)
	}
	if got, want := lineEditTheme.Color(theme.ColorNameSelection, theme.VariantLight), (color.NRGBA{5, 6, 7, 8}); got != want {
		t.Fatalf("line edit selection = %#v, want %#v", got, want)
	}

	listTheme := NewDialogListOverrideTheme(theme.LightTheme(), customTheme)
	if got, want := listTheme.Color(theme.ColorNameSelection, theme.VariantLight), (color.NRGBA{9, 10, 11, 12}); got != want {
		t.Fatalf("dialog list selection = %#v, want %#v", got, want)
	}

	menuTheme := NewMenuOverrideTheme(theme.LightTheme(), customTheme)
	if got, want := menuTheme.Color(theme.ColorNameFocus, theme.VariantLight), (color.NRGBA{13, 14, 15, 16}); got != want {
		t.Fatalf("menu focus = %#v, want %#v", got, want)
	}
}
