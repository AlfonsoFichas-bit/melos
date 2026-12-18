package ui

import (
	"image/color"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// ThemeMode selects automatic OS theme detection or an explicit light/dark override.
type ThemeMode string

const (
	ThemeAuto  ThemeMode = "auto"
	ThemeLight ThemeMode = "light"
	ThemeDark  ThemeMode = "dark"
)

// Palette defines every surface, text, border, and accent color for a theme variant.
type Palette struct {
	IsDark              bool
	PerPixelTranslucent bool
	SurfaceAlpha        uint8
	ListBG              color.NRGBA
	PlayerBG            color.NRGBA
	ToolbarBG           color.NRGBA
	OverlayBG           color.NRGBA
	Divider             color.NRGBA
	RowActive           color.NRGBA
	RowHover            color.NRGBA
	BtnHover            color.NRGBA
	TextPrimary         color.NRGBA
	TextSecondary       color.NRGBA
	TextMuted           color.NRGBA
	Accent              color.NRGBA
	AccentBorder        color.NRGBA
	TrackBG             color.NRGBA
	TrackBorder         color.NRGBA
	SearchBG            color.NRGBA
	SearchBorder        color.NRGBA
	SearchFocus         color.NRGBA
	ScrollBar           color.NRGBA
	ToastBG             color.NRGBA
	ToastFG             color.NRGBA
}

// LightPalette matches docs/screenshot.png 1:1.
var LightPalette = Palette{
	IsDark:        false,
	SurfaceAlpha:  0xFF,
	ListBG:        color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	PlayerBG:      color.NRGBA{R: 0xF7, G: 0xF7, B: 0xF8, A: 0xFF},
	ToolbarBG:     color.NRGBA{R: 0xFA, G: 0xFA, B: 0xFB, A: 0xFF},
	OverlayBG:     color.NRGBA{R: 0xFA, G: 0xFA, B: 0xFB, A: 0xFF},
	Divider:       color.NRGBA{R: 0xD6, G: 0xD6, B: 0xDB, A: 0xFF},
	RowActive:     color.NRGBA{R: 0xE2, G: 0xE2, B: 0xE5, A: 0xFF},
	RowHover:      color.NRGBA{R: 0xF3, G: 0xF3, B: 0xF6, A: 0xFF},
	BtnHover:      color.NRGBA{R: 0xE8, G: 0xE8, B: 0xEC, A: 0xFF},
	TextPrimary:   color.NRGBA{R: 0x24, G: 0x24, B: 0x27, A: 0xFF},
	TextSecondary: color.NRGBA{R: 0x6D, G: 0x6D, B: 0x72, A: 0xFF},
	TextMuted:     color.NRGBA{R: 0x8E, G: 0x8E, B: 0x95, A: 0xFF},
	Accent:        color.NRGBA{R: 0xE8, G: 0x7A, B: 0x2B, A: 0xFF},
	AccentBorder:  color.NRGBA{R: 0xC4, G: 0x5E, B: 0x16, A: 0xFF},
	TrackBG:       color.NRGBA{R: 0xE2, G: 0xE2, B: 0xE6, A: 0xFF},
	TrackBorder:   color.NRGBA{R: 0xC4, G: 0xC4, B: 0xCA, A: 0xFF},
	SearchBG:      color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	SearchBorder:  color.NRGBA{R: 0xCA, G: 0xCA, B: 0xD0, A: 0xFF},
	SearchFocus:   color.NRGBA{R: 0xE8, G: 0x7A, B: 0x2B, A: 0xFF},
	ScrollBar:     color.NRGBA{R: 0xB4, G: 0xB4, B: 0xBC, A: 0x99},
	ToastBG:       color.NRGBA{R: 0x24, G: 0x24, B: 0x27, A: 0xDE},
	ToastFG:       color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
}

// DarkPalette is the refined dark counterpart preserving the exact visual hierarchy.
var DarkPalette = Palette{
	IsDark:        true,
	SurfaceAlpha:  0xFF,
	ListBG:        color.NRGBA{R: 0x1E, G: 0x1E, B: 0x22, A: 0xFF},
	PlayerBG:      color.NRGBA{R: 0x18, G: 0x18, B: 0x1B, A: 0xFF},
	ToolbarBG:     color.NRGBA{R: 0x24, G: 0x24, B: 0x29, A: 0xFF},
	OverlayBG:     color.NRGBA{R: 0x24, G: 0x24, B: 0x29, A: 0xFF},
	Divider:       color.NRGBA{R: 0x32, G: 0x32, B: 0x39, A: 0xFF},
	RowActive:     color.NRGBA{R: 0x33, G: 0x33, B: 0x3B, A: 0xFF},
	RowHover:      color.NRGBA{R: 0x28, G: 0x28, B: 0x2F, A: 0xFF},
	BtnHover:      color.NRGBA{R: 0x35, G: 0x35, B: 0x3E, A: 0xFF},
	TextPrimary:   color.NRGBA{R: 0xF0, G: 0xF0, B: 0xF4, A: 0xFF},
	TextSecondary: color.NRGBA{R: 0x9E, G: 0x9E, B: 0xA8, A: 0xFF},
	TextMuted:     color.NRGBA{R: 0x76, G: 0x76, B: 0x82, A: 0xFF},
	Accent:        color.NRGBA{R: 0xF0, G: 0x82, B: 0x32, A: 0xFF},
	AccentBorder:  color.NRGBA{R: 0xC9, G: 0x64, B: 0x1A, A: 0xFF},
	TrackBG:       color.NRGBA{R: 0x2E, G: 0x2E, B: 0x35, A: 0xFF},
	TrackBorder:   color.NRGBA{R: 0x44, G: 0x44, B: 0x4E, A: 0xFF},
	SearchBG:      color.NRGBA{R: 0x19, G: 0x19, B: 0x1D, A: 0xFF},
	SearchBorder:  color.NRGBA{R: 0x3E, G: 0x3E, B: 0x48, A: 0xFF},
	SearchFocus:   color.NRGBA{R: 0xF0, G: 0x82, B: 0x32, A: 0xFF},
	ScrollBar:     color.NRGBA{R: 0x5A, G: 0x5A, B: 0x66, A: 0x99},
	ToastBG:       color.NRGBA{R: 0xEC, G: 0xEC, B: 0xF2, A: 0xE6},
	ToastFG:       color.NRGBA{R: 0x18, G: 0x18, B: 0x1B, A: 0xFF},
}

// MelosTheme implements fyne.Theme with Light, Dark, System-auto, adaptive album-cover colors,
// and per-pixel frosted glass surface translucency.
type MelosTheme struct {
	mu                  sync.RWMutex
	base                fyne.Theme
	mode                ThemeMode
	dynamicEnabled      bool
	hasCoverAccent      bool
	coverAccent         color.NRGBA
	perPixelTranslucent bool
	surfaceAlpha        uint8
}

// NewMelosTheme constructs the theme initialized with mode and optional cover accent state.
func NewMelosTheme(mode ThemeMode, dynamicEnabled bool, coverAccent color.NRGBA, hasCoverAccent bool) *MelosTheme {
	if mode != ThemeLight && mode != ThemeDark {
		mode = ThemeAuto
	}
	return &MelosTheme{
		base:           theme.DefaultTheme(),
		mode:           mode,
		dynamicEnabled: dynamicEnabled,
		coverAccent:    coverAccent,
		hasCoverAccent: hasCoverAccent,
		surfaceAlpha:   0xFF,
	}
}

// Mode returns the configured theme mode (auto, light, or dark).
func (m *MelosTheme) Mode() ThemeMode {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.mode
}

// DynamicColorsEnabled reports whether album-cover adaptive colors are enabled.
func (m *MelosTheme) DynamicColorsEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.dynamicEnabled
}

// CoverAccent returns the currently active raw cover accent and whether one is set.
func (m *MelosTheme) CoverAccent() (color.NRGBA, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.coverAccent, m.hasCoverAccent
}

// SurfaceAlpha returns whether per-pixel framebuffer translucency is active and its surface alpha.
func (m *MelosTheme) SurfaceAlpha() (bool, uint8) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.perPixelTranslucent, m.surfaceAlpha
}

// SetSurfaceAlpha updates per-pixel frosted surface alpha in-place without triggering a global
// SetTheme broadcast (keeping active slider drags inside modals smooth and uninterrupted).
func (m *MelosTheme) SetSurfaceAlpha(perPixel bool, alpha uint8) bool {
	if !perPixel {
		alpha = 0xFF
	}
	m.mu.Lock()
	changed := m.perPixelTranslucent != perPixel || m.surfaceAlpha != alpha
	m.perPixelTranslucent = perPixel
	m.surfaceAlpha = alpha
	m.mu.Unlock()
	return changed
}

// EffectiveVariant resolves the active light/dark variant for the given OS variant.
func (m *MelosTheme) EffectiveVariant(systemVariant fyne.ThemeVariant) fyne.ThemeVariant {
	m.mu.RLock()
	mode := m.mode
	m.mu.RUnlock()

	switch mode {
	case ThemeLight:
		return theme.VariantLight
	case ThemeDark:
		return theme.VariantDark
	default:
		return systemVariant
	}
}

// PaletteFor returns the resolved Palette (including album cover adaptation and frosted surface alpha).
func (m *MelosTheme) PaletteFor(systemVariant fyne.ThemeVariant) Palette {
	m.mu.RLock()
	dyn := m.dynamicEnabled
	hasAcc := m.hasCoverAccent
	acc := m.coverAccent
	perPixel := m.perPixelTranslucent
	surfAlpha := m.surfaceAlpha
	m.mu.RUnlock()

	base := LightPalette
	if m.EffectiveVariant(systemVariant) == theme.VariantDark {
		base = DarkPalette
	}
	p := DeriveDynamicPalette(base, acc, dyn && hasAcc)
	return ApplyPaletteTranslucency(p, perPixel, surfAlpha)
}

func (m *MelosTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	eff := m.EffectiveVariant(variant)
	p := m.PaletteFor(variant)

	switch name {
	case theme.ColorNameBackground:
		if p.PerPixelTranslucent && p.SurfaceAlpha < 0xFF {
			// Clear OpenGL backbuffer to alpha 0 so translucent panes composite once over OS blur.
			return color.NRGBA{R: 0, G: 0, B: 0, A: 0}
		}
		return p.PlayerBG
	case theme.ColorNameForeground:
		return p.TextPrimary
	case theme.ColorNamePrimary:
		return p.Accent
	case theme.ColorNameFocus:
		return color.NRGBA{R: p.Accent.R, G: p.Accent.G, B: p.Accent.B, A: 0x44}
	case theme.ColorNameHover:
		return p.RowHover
	case theme.ColorNameSelection:
		return p.RowActive
	case theme.ColorNameInputBackground:
		return p.SearchBG
	case theme.ColorNameInputBorder:
		return p.SearchBorder
	case theme.ColorNamePlaceHolder:
		return p.TextMuted
	case theme.ColorNameSeparator:
		return p.Divider
	case theme.ColorNameButton:
		return p.BtnHover
	case theme.ColorNameScrollBar:
		return p.ScrollBar
	case theme.ColorNameMenuBackground:
		return p.OverlayBG
	case theme.ColorNameOverlayBackground:
		return p.OverlayBG
	case theme.ColorNameShadow:
		if p.PerPixelTranslucent && p.SurfaceAlpha < 0xFF {
			// Subtle modal scrim so live frosted glass behind Settings remains clearly visible.
			return color.NRGBA{R: 0, G: 0, B: 0, A: 0x1E}
		}
		return m.base.Color(name, eff)
	default:
		return m.base.Color(name, eff)
	}
}

func (m *MelosTheme) Font(style fyne.TextStyle) fyne.Resource {
	return m.base.Font(style)
}

func (m *MelosTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return m.base.Icon(name)
}

func (m *MelosTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 4
	case theme.SizeNameInnerPadding:
		return 6
	case theme.SizeNameText:
		return 14
	case theme.SizeNameInputBorder:
		return 1
	case theme.SizeNameInputRadius:
		return 5
	case theme.SizeNameScrollBar:
		return 8
	case theme.SizeNameScrollBarSmall:
		return 4
	default:
		return m.base.Size(name)
	}
}

// ActivePalette returns the live Palette for the current Fyne application theme.
func ActivePalette() Palette {
	a := fyne.CurrentApp()
	if a == nil {
		return LightPalette
	}
	s := a.Settings()
	if mt, ok := s.Theme().(*MelosTheme); ok {
		return mt.PaletteFor(s.ThemeVariant())
	}
	if s.ThemeVariant() == theme.VariantDark {
		return DarkPalette
	}
	return LightPalette
}

// CurrentTheme returns the active MelosTheme or a fallback default.
func CurrentTheme() fyne.Theme {
	if a := fyne.CurrentApp(); a != nil && a.Settings().Theme() != nil {
		return a.Settings().Theme()
	}
	return NewMelosTheme(ThemeAuto, true, color.NRGBA{}, false)
}
