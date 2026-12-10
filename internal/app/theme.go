package app

import (
	"sync"

	"github.com/welllog/otool/internal/storage"

	"github.com/egoist/mygo"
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
	Canvas       ui.Color // Main workspace background
	Sidebar      ui.Color // Left navigation rail
	Panel        ui.Color // Primary content cards / modals
	SubPanel     ui.Color // Nested wells, drop zones, unselected chips
	SurfaceHover ui.Color // Subtle hover elevation

	// Hairline structural borders
	Border       ui.Color
	BorderStrong ui.Color
	Divider      ui.Color

	// Text hierarchy
	Text          ui.Color
	TextSecondary ui.Color
	TextMuted     ui.Color

	// Single restrained calm-blue accent
	Accent       ui.Color
	AccentHover  ui.Color
	AccentSoft   ui.Color
	AccentBorder ui.Color
	AccentText   ui.Color
	OnAccent     ui.Color

	// Semantic status tokens (used strictly for outcomes, warnings, and destructive actions)
	Success       ui.Color
	SuccessSoft   ui.Color
	SuccessBorder ui.Color

	Warning       ui.Color
	WarningSoft   ui.Color
	WarningBorder ui.Color

	Danger       ui.Color
	DangerHover  ui.Color
	DangerSoft   ui.Color
	DangerBorder ui.Color
	OnDanger     ui.Color
}

var lightPalette = AppPalette{
	Dark: false,

	Canvas:       ui.Hex("#f5f7fa"),
	Sidebar:      ui.Hex("#edf0f5"),
	Panel:        ui.Hex("#ffffff"),
	SubPanel:     ui.Hex("#f7f9fc"),
	SurfaceHover: ui.Hex("#e7ecf4"),

	Border:       ui.Hex("#dfe4ec"),
	BorderStrong: ui.Hex("#c6d0df"),
	Divider:      ui.Hex("#e7ebf2"),

	Text:          ui.Hex("#141923"),
	TextSecondary: ui.Hex("#475467"),
	TextMuted:     ui.Hex("#667085"),

	Accent:       ui.Hex("#2563eb"),
	AccentHover:  ui.Hex("#1d4ed8"),
	AccentSoft:   ui.Hex("#e8f0fe"),
	AccentBorder: ui.Hex("#b8d0fb"),
	AccentText:   ui.Hex("#1d4ed8"),
	OnAccent:     ui.Hex("#ffffff"),

	Success:       ui.Hex("#15803d"),
	SuccessSoft:   ui.Hex("#ebf7ef"),
	SuccessBorder: ui.Hex("#b7e2c7"),

	Warning:       ui.Hex("#b45309"),
	WarningSoft:   ui.Hex("#fef6e7"),
	WarningBorder: ui.Hex("#f3d59b"),

	Danger:       ui.Hex("#c53030"),
	DangerHover:  ui.Hex("#a62424"),
	DangerSoft:   ui.Hex("#fdf0f0"),
	DangerBorder: ui.Hex("#f1c2c2"),
	OnDanger:     ui.Hex("#ffffff"),
}

var darkPalette = AppPalette{
	Dark: true,

	Canvas:       ui.Hex("#111419"),
	Sidebar:      ui.Hex("#0d1015"),
	Panel:        ui.Hex("#171b22"),
	SubPanel:     ui.Hex("#1d222b"),
	SurfaceHover: ui.Hex("#242b36"),

	Border:       ui.Hex("#272f3d"),
	BorderStrong: ui.Hex("#394458"),
	Divider:      ui.Hex("#212733"),

	Text:          ui.Hex("#e6eaf2"),
	TextSecondary: ui.Hex("#a7b2c4"),
	TextMuted:     ui.Hex("#7d899e"),

	Accent:       ui.Hex("#3b82f6"),
	AccentHover:  ui.Hex("#60a5fa"),
	AccentSoft:   ui.Hex("#16243b"),
	AccentBorder: ui.Hex("#294775"),
	AccentText:   ui.Hex("#7db4ff"),
	OnAccent:     ui.Hex("#ffffff"),

	Success:       ui.Hex("#4ade80"),
	SuccessSoft:   ui.Hex("#13281d"),
	SuccessBorder: ui.Hex("#1f4a33"),

	Warning:       ui.Hex("#f59e0b"),
	WarningSoft:   ui.Hex("#2c2212"),
	WarningBorder: ui.Hex("#543d19"),

	Danger:       ui.Hex("#ef5350"),
	DangerHover:  ui.Hex("#dc2626"),
	DangerSoft:   ui.Hex("#2c1719"),
	DangerBorder: ui.Hex("#5c282d"),
	OnDanger:     ui.Hex("#ffffff"),
}

func paletteFor(dark bool) AppPalette {
	if dark {
		return darkPalette
	}
	return lightPalette
}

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
		t.Inverse = ui.Hex("#252c38")
		t.InverseText = ui.Hex("#f1f5f9")
	} else {
		t.Inverse = ui.Hex("#1a202c")
		t.InverseText = ui.Hex("#f8fafc")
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

// applyTheme resolves the active light/dark mode for the current frame,
// updates mygo's window theme using cached *ui.Theme instances, and returns
// the matching AppPalette.
func (a *App) applyTheme(c *ui.Context) AppPalette {
	// Capture the OS/framework appearance only when c.Theme() is not one of our
	// own cached themes, so switching System -> Dark -> System never locks onto
	// our previously applied custom theme.
	if cur := c.Theme(); cur != appLightTheme && cur != appDarkTheme {
		a.systemDark = cur.Dark
	}

	isDark := a.systemDark
	switch a.themeMode {
	case ThemeModeLight:
		isDark = false
	case ThemeModeDark:
		isDark = true
	}
	a.isDark = isDark
	c.SetTheme(appThemeFor(isDark))
	return paletteFor(isDark)
}

// setThemeMode updates the active appearance mode, applies it immediately for
// the rest of the current frame, triggers a full-window repaint when attached
// to a native window, and persists the preference to disk.
func (a *App) setThemeMode(c *ui.Context, mode ThemeMode) {
	if a.themeMode == mode {
		return
	}
	a.themeMode = mode
	a.applyTheme(c)
	_ = storage.SaveThemeMode(mode.String())
	if a.win != nil {
		mygo.Theme.SetSource(mode.mygoSource())
		a.win.Invalidate()
	}
}

// palette returns the semantic palette for the current frame.
func (a *App) palette(c *ui.Context) AppPalette {
	return paletteFor(c.Theme().Dark)
}
