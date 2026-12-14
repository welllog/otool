package app

import (
	"sync"

	"github.com/welllog/otool/internal/storage"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ThemeMode controls the application's color appearance.
type ThemeMode int

const (
	ThemeModeSystem ThemeMode = iota // 跟随系统
	ThemeModeLight                   // 浅色模式
	ThemeModeDark                    // 暗黑模式
)

func (m ThemeMode) String() string {
	switch m {
	case ThemeModeLight:
		return "light"
	case ThemeModeDark:
		return "dark"
	default:
		return "system"
	}
}

func parseThemeMode(s string) ThemeMode {
	switch s {
	case "light":
		return ThemeModeLight
	case "dark":
		return ThemeModeDark
	default:
		return ThemeModeSystem
	}
}

func (m ThemeMode) mygoSource() mygo.ThemeSource {
	switch m {
	case ThemeModeLight:
		return mygo.ThemeLight
	case ThemeModeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// BadgeTone identifies semantic emphasis for compact status/stat badges.
type BadgeTone int

const (
	BadgeNeutral BadgeTone = iota
	BadgeAccent
	BadgeSuccess
	BadgeWarning
	BadgeDanger
)

// AppPalette defines the semantic surface, border, typography, and accent tokens
// for the minimalist engineering tool aesthetic across Light and Dark modes.
type AppPalette struct {
	Dark bool

	// Layered neutral surfaces (differentiated by subtle grayscale steps + 1px borders)
	Canvas       style.Color // Main workspace background
	Sidebar      style.Color // Left navigation rail
	Panel        style.Color // Primary content cards / modals
	SubPanel     style.Color // Nested wells, drop zones, unselected chips
	SurfaceHover style.Color // Subtle hover elevation

	// Hairline structural borders
	Border       style.Color
	BorderStrong style.Color
	Divider      style.Color

	// Text hierarchy
	Text          style.Color
	TextSecondary style.Color
	TextMuted     style.Color

	// Single restrained calm-blue accent
	Accent       style.Color
	AccentHover  style.Color
	AccentSoft   style.Color
	AccentBorder style.Color
	AccentText   style.Color
	OnAccent     style.Color

	// Semantic status tokens (used strictly for outcomes, warnings, and destructive actions)
	Success       style.Color
	SuccessSoft   style.Color
	SuccessBorder style.Color

	Warning       style.Color
	WarningSoft   style.Color
	WarningBorder style.Color

	Danger       style.Color
	DangerHover  style.Color
	DangerSoft   style.Color
	DangerBorder style.Color
	OnDanger     style.Color
}

var lightPalette = AppPalette{
	Dark: false,

	Canvas:       style.Hex("#f5f7fa"),
	Sidebar:      style.Hex("#edf0f5"),
	Panel:        style.Hex("#ffffff"),
	SubPanel:     style.Hex("#f7f9fc"),
	SurfaceHover: style.Hex("#e7ecf4"),

	Border:       style.Hex("#dfe4ec"),
	BorderStrong: style.Hex("#c6d0df"),
	Divider:      style.Hex("#e7ebf2"),

	Text:          style.Hex("#141923"),
	TextSecondary: style.Hex("#475467"),
	TextMuted:     style.Hex("#667085"),

	Accent:       style.Hex("#2563eb"),
	AccentHover:  style.Hex("#1d4ed8"),
	AccentSoft:   style.Hex("#e8f0fe"),
	AccentBorder: style.Hex("#b8d0fb"),
	AccentText:   style.Hex("#1d4ed8"),
	OnAccent:     style.Hex("#ffffff"),

	Success:       style.Hex("#15803d"),
	SuccessSoft:   style.Hex("#ebf7ef"),
	SuccessBorder: style.Hex("#b7e2c7"),

	Warning:       style.Hex("#b45309"),
	WarningSoft:   style.Hex("#fef6e7"),
	WarningBorder: style.Hex("#f3d59b"),

	Danger:       style.Hex("#c53030"),
	DangerHover:  style.Hex("#a62424"),
	DangerSoft:   style.Hex("#fdf0f0"),
	DangerBorder: style.Hex("#f1c2c2"),
	OnDanger:     style.Hex("#ffffff"),
}

var darkPalette = AppPalette{
	Dark: true,

	Canvas:       style.Hex("#111419"),
	Sidebar:      style.Hex("#0d1015"),
	Panel:        style.Hex("#171b22"),
	SubPanel:     style.Hex("#1d222b"),
	SurfaceHover: style.Hex("#242b36"),

	Border:       style.Hex("#272f3d"),
	BorderStrong: style.Hex("#394458"),
	Divider:      style.Hex("#212733"),

	Text:          style.Hex("#e6eaf2"),
	TextSecondary: style.Hex("#a7b2c4"),
	TextMuted:     style.Hex("#7d899e"),

	Accent:       style.Hex("#3b82f6"),
	AccentHover:  style.Hex("#60a5fa"),
	AccentSoft:   style.Hex("#16243b"),
	AccentBorder: style.Hex("#294775"),
	AccentText:   style.Hex("#7db4ff"),
	OnAccent:     style.Hex("#ffffff"),

	Success:       style.Hex("#4ade80"),
	SuccessSoft:   style.Hex("#13281d"),
	SuccessBorder: style.Hex("#1f4a33"),

	Warning:       style.Hex("#f59e0b"),
	WarningSoft:   style.Hex("#2c2212"),
	WarningBorder: style.Hex("#543d19"),

	Danger:       style.Hex("#ef5350"),
	DangerHover:  style.Hex("#dc2626"),
	DangerSoft:   style.Hex("#2c1719"),
	DangerBorder: style.Hex("#5c282d"),
	OnDanger:     style.Hex("#ffffff"),
}

func paletteFor(dark bool) AppPalette {
	if dark {
		return darkPalette
	}
	return lightPalette
}

// activeDarkSig tracks the active light/dark appearance reactively without
// requiring ui.Current() during signal flushes outside a window frame.
var activeDarkSig = ui.NewSignal(false)

// pal returns the active semantic palette reactively.
func pal() AppPalette {
	return paletteFor(activeDarkSig.Get())
}

// Reactive semantic color getters for style attributes so theme switches
// update colors in place without rebuilding the view tree.
var (
	colCanvas        = func() style.Color { return pal().Canvas }
	colSidebar       = func() style.Color { return pal().Sidebar }
	colPanel         = func() style.Color { return pal().Panel }
	colSubPanel      = func() style.Color { return pal().SubPanel }
	colSurfaceHover  = func() style.Color { return pal().SurfaceHover }
	colBorder        = func() style.Color { return pal().Border }
	colBorderStrong  = func() style.Color { return pal().BorderStrong }
	colDivider       = func() style.Color { return pal().Divider }
	colText          = func() style.Color { return pal().Text }
	colTextSecondary = func() style.Color { return pal().TextSecondary }
	colTextMuted     = func() style.Color { return pal().TextMuted }
	colAccent        = func() style.Color { return pal().Accent }
	colAccentHover   = func() style.Color { return pal().AccentHover }
	colAccentSoft    = func() style.Color { return pal().AccentSoft }
	colAccentBorder  = func() style.Color { return pal().AccentBorder }
	colAccentText    = func() style.Color { return pal().AccentText }
	colOnAccent      = func() style.Color { return pal().OnAccent }
	colSuccess       = func() style.Color { return pal().Success }
	colSuccessSoft   = func() style.Color { return pal().SuccessSoft }
	colSuccessBorder = func() style.Color { return pal().SuccessBorder }
	colWarning       = func() style.Color { return pal().Warning }
	colWarningSoft   = func() style.Color { return pal().WarningSoft }
	colWarningBorder = func() style.Color { return pal().WarningBorder }
	colDanger        = func() style.Color { return pal().Danger }
	colDangerHover   = func() style.Color { return pal().DangerHover }
	colDangerSoft    = func() style.Color { return pal().DangerSoft }
	colDangerBorder  = func() style.Color { return pal().DangerBorder }
	colOnDanger      = func() style.Color { return pal().OnDanger }
)

// buildAppTheme constructs a mygo ui.Theme aligned with the minimalist
// engineering palette for either Light or Dark mode.
func buildAppTheme(dark bool) *ui.Theme {
	var t ui.Theme
	if dark {
		t = *ui.DarkTheme()
	} else {
		t = *ui.LightTheme()
	}

	p := paletteFor(dark)
	t.Dark = dark
	t.Background = p.Canvas
	t.Surface = p.SubPanel
	t.SurfaceHover = p.SurfaceHover
	t.SurfacePressed = p.Border
	t.Border = p.Border
	t.Text = p.Text
	t.TextMuted = p.TextMuted

	t.Accent = p.Accent
	t.AccentHover = p.AccentHover
	t.AccentPressed = p.AccentHover
	t.AccentText = p.OnAccent
	t.Focus = p.Accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1

	if dark {
		t.Inverse = style.Hex("#252c38")
		t.InverseText = style.Hex("#f1f5f9")
	} else {
		t.Inverse = style.Hex("#1a202c")
		t.InverseText = style.Hex("#f8fafc")
	}

	t.Radius = 6
	t.Spacing = 4
	return &t
}

var (
	appThemeOnce  sync.Once
	appLightTheme *ui.Theme
	appDarkTheme  *ui.Theme
)

func appThemeFor(dark bool) *ui.Theme {
	appThemeOnce.Do(func() {
		appLightTheme = buildAppTheme(false)
		appDarkTheme = buildAppTheme(true)
	})
	if dark {
		return appDarkTheme
	}
	return appLightTheme
}

// applyTheme resolves the active light/dark mode, updates mygo's window theme
// using cached *ui.Theme instances, and returns the matching AppPalette.
func (a *App) applyTheme(c *ui.Context) AppPalette {
	// Capture the OS/framework appearance only when c.Theme() is not one of our
	// own cached themes, so switching System -> Dark -> System never locks onto
	// our previously applied custom theme.
	if c != nil {
		if cur := ui.Untrack(c.Theme); cur != appLightTheme && cur != appDarkTheme {
			a.systemDark = cur.Dark
		}
	}

	isDark := a.systemDark
	switch a.themeMode {
	case ThemeModeLight:
		isDark = false
	case ThemeModeDark:
		isDark = true
	}
	a.isDark = isDark
	setIfChanged(a.isDarkSig, isDark)
	setIfChanged(activeDarkSig, isDark)
	if c != nil {
		c.SetTheme(appThemeFor(isDark))
	}
	return paletteFor(isDark)
}

// setThemeMode updates the active appearance mode, applies it immediately,
// and persists the preference to disk.
func (a *App) setThemeMode(mode ThemeMode) {
	if a.themeMode == mode {
		return
	}
	a.themeMode = mode
	setIfChanged(a.themeModeSig, mode)
	c := a.uiCtx
	if c == nil {
		c = ui.Current()
	}
	a.applyTheme(c)
	_ = storage.SaveThemeMode(mode.String())
	if a.win != nil {
		mygo.Theme.SetSource(mode.mygoSource())
	}
}
