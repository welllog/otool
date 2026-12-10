package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// PageHeader renders a compact, restrained module header with clear title,
// optional technical subtitle, and optional right-side controls.
func PageHeader(c *ui.Context, title string, subtitle string, extra func()) {
	p := paletteFor(c.Theme().Dark)
	ui.Row(c).
		Padding(0, 0, 12, 0).
		BorderWidth(0, 0, 1, 0).
		BorderColor(p.Divider).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Gap(12).
		Wrap().
		Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(17).Bold().TextColor(p.Text)
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(11).TextColor(p.TextMuted)
				}
			})
			if extra != nil {
				extra()
			}
		})
}

// Card creates a flat, border-defined surface panel differentiated from the
// workspace canvas by a subtle grayscale lift rather than heavy drop shadows.
func Card(c *ui.Context, title string, icon *ui.SVG, extra func(), body func()) ui.Element {
	p := paletteFor(c.Theme().Dark)
	return ui.Column(c).
		Padding(16).
		Gap(12).
		Radius(8).
		Background(p.Panel).
		Border(1, p.Border).
		Children(func() {
			if title != "" || extra != nil {
				ui.Row(c).
					AlignItems(ui.Center).
					Justify(ui.SpaceBetween).
					Gap(8).
					Children(func() {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
							if icon != nil {
								ui.Icon(c, icon).Size(15, 15).TextColor(p.TextMuted)
							}
							if title != "" {
								ui.Text(c, title).FontSize(13).Bold().TextColor(p.Text)
							}
						})
						if extra != nil {
							extra()
						}
					})
			}
			body()
		})
}

// SectionLabel renders a restrained subsection heading inside a panel.
func SectionLabel(c *ui.Context, label string) {
	p := paletteFor(c.Theme().Dark)
	ui.Text(c, label).FontSize(11).Bold().TextColor(p.TextSecondary)
}

// ModalShell renders a consistent container inside ui.Modal across all pages,
// relying on ui.Modal's native surface chrome to avoid double borders.
func ModalShell(c *ui.Context, width float32, body func()) {
	ui.Column(c).
		Width(width).
		Padding(20).
		Gap(14).
		Children(body)
}

// OptionChip renders a selectable engineering-style toggle chip using the
// single restrained accent color when active and neutral surface when inactive.
func OptionChip(c *ui.Context, label string, selected bool, disabled bool) bool {
	p := paletteFor(c.Theme().Dark)
	btn := ui.ButtonBase(c).
		Padding(5, 10).
		Radius(6).
		AlignItems(ui.Center).
		Border(1, p.Border).
		Disabled(disabled)

	if !disabled {
		btn.Cursor(ui.CursorPointer)
	} else {
		btn.Opacity(0.5)
	}

	switch {
	case selected:
		btn.Background(p.Accent).Border(1, p.Accent)
	case !disabled && btn.Hovered():
		btn.Background(p.SurfaceHover).Border(1, p.BorderStrong)
	default:
		btn.Background(p.SubPanel)
	}

	clicked := !disabled && btn.Clicked()
	btn.Children(func() {
		txtColor := p.Text
		if selected {
			txtColor = p.OnAccent
		} else if disabled {
			txtColor = p.TextMuted
		}
		ui.Text(c, label).FontSize(11).Bold().TextColor(txtColor)
	})
	return clicked
}

// OptionChipDanger renders a selectable option chip for destructive modes.
func OptionChipDanger(c *ui.Context, label string, selected bool, disabled bool) bool {
	p := paletteFor(c.Theme().Dark)
	btn := ui.ButtonBase(c).
		Padding(5, 10).
		Radius(6).
		AlignItems(ui.Center).
		Border(1, p.Border).
		Disabled(disabled)

	if !disabled {
		btn.Cursor(ui.CursorPointer)
	} else {
		btn.Opacity(0.5)
	}

	switch {
	case selected:
		btn.Background(p.Danger).Border(1, p.Danger)
	case !disabled && btn.Hovered():
		btn.Background(p.DangerSoft).Border(1, p.DangerBorder)
	default:
		btn.Background(p.SubPanel)
	}

	clicked := !disabled && btn.Clicked()
	btn.Children(func() {
		txtColor := p.Text
		if selected {
			txtColor = p.OnDanger
		} else if disabled {
			txtColor = p.TextMuted
		}
		ui.Text(c, label).FontSize(11).Bold().TextColor(txtColor)
	})
	return clicked
}

// CopyButton creates a compact button that writes text to clipboard and shows toast.
func CopyButton(c *ui.Context, text string) {
	p := paletteFor(c.Theme().Dark)
	btn := ui.ButtonBase(c).
		Padding(4, 9).
		Radius(6).
		Gap(4).
		AlignItems(ui.Center).
		Background(p.SubPanel).
		Border(1, p.Border).
		Cursor(ui.CursorPointer)

	if btn.Hovered() {
		btn.Background(p.SurfaceHover).Border(1, p.BorderStrong)
	}

	if btn.Clicked() {
		if text != "" {
			mygo.Clipboard.WriteText(text)
			c.Toast("已复制到剪贴板")
		} else {
			c.Toast("没有可复制的内容")
		}
	}

	btn.Children(func() {
		ui.Icon(c, IconCopy).Size(12, 12).TextColor(p.TextSecondary)
		ui.Text(c, "复制").FontSize(11).TextColor(p.TextSecondary)
	})
}

// PillBadge renders a compact monospace technical badge (counts, lengths, formats).
func PillBadge(c *ui.Context, label string) {
	StatusBadge(c, label, BadgeNeutral)
}

// StatusBadge renders a compact semantic status or metric badge adapted to Light/Dark mode.
func StatusBadge(c *ui.Context, label string, tone BadgeTone) {
	p := paletteFor(c.Theme().Dark)
	bg, border, fg := p.SubPanel, p.Border, p.TextSecondary
	switch tone {
	case BadgeAccent:
		bg, border, fg = p.AccentSoft, p.AccentBorder, p.AccentText
	case BadgeSuccess:
		bg, border, fg = p.SuccessSoft, p.SuccessBorder, p.Success
	case BadgeWarning:
		bg, border, fg = p.WarningSoft, p.WarningBorder, p.Warning
	case BadgeDanger:
		bg, border, fg = p.DangerSoft, p.DangerBorder, p.Danger
	}

	ui.Row(c).
		Padding(2, 7).
		Radius(5).
		Background(bg).
		Border(1, border).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, label).FontSize(10).Bold().Font("monospace").TextColor(fg)
		})
}

// DangerButton renders a destructive confirmation action button adapted to both modes.
func DangerButton(c *ui.Context, label string, disabled bool) bool {
	return DangerActionButton(c, label, 0, 0, disabled)
}

// DangerActionButton renders a destructive action button with optional fixed
// dimensions so primary execution rows keep stable geometry across modes.
func DangerActionButton(c *ui.Context, label string, width, height float32, disabled bool) bool {
	p := paletteFor(c.Theme().Dark)
	btn := ui.ButtonBase(c).
		Padding(7, 14).
		Radius(6).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Background(p.Danger).
		Border(1, p.Danger).
		Disabled(disabled)

	if width > 0 {
		btn.Width(width)
	}
	if height > 0 {
		btn.Height(height)
	}

	if !disabled {
		btn.Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(p.DangerHover).Border(1, p.DangerHover)
		}
	} else {
		btn.Opacity(0.5)
	}

	clicked := !disabled && btn.Clicked()
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).Bold().TextColor(p.OnDanger)
	})
	return clicked
}

// AlertBanner renders a restrained inline notice or warning bar adapted to both themes.
func AlertBanner(c *ui.Context, tone BadgeTone, title string, body string, extra func()) {
	p := paletteFor(c.Theme().Dark)
	bg, border, fg := p.SubPanel, p.Border, p.TextSecondary
	icon := IconInfo
	switch tone {
	case BadgeAccent:
		bg, border, fg = p.AccentSoft, p.AccentBorder, p.AccentText
	case BadgeSuccess:
		bg, border, fg = p.SuccessSoft, p.SuccessBorder, p.Success
		icon = IconCheck
	case BadgeWarning:
		bg, border, fg = p.WarningSoft, p.WarningBorder, p.Warning
		icon = IconWarn
	case BadgeDanger:
		bg, border, fg = p.DangerSoft, p.DangerBorder, p.Danger
		icon = IconWarn
	}

	ui.Row(c).
		Padding(10, 12).
		Radius(6).
		Background(bg).
		Border(1, border).
		AlignItems(ui.Start).
		Justify(ui.SpaceBetween).
		Gap(10).
		Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Start).Grow(1).MinWidth(0).Children(func() {
				ui.Icon(c, icon).Size(15, 15).TextColor(fg)
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					if title != "" {
						ui.Text(c, title).FontSize(12).Bold().TextColor(fg)
					}
					if body != "" {
						ui.Text(c, body).FontSize(11).TextColor(p.Text).Wrap()
					}
				})
			})
			if extra != nil {
				extra()
			}
		})
}
