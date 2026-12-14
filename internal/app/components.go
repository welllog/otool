package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PageHeader renders a compact, restrained module header with clear title,
// optional technical subtitle, and optional right-side controls.
func PageHeader(title string, subtitle string, extra func()) {
	ui.Row().
		Style(
			s.Padding(0, 0, 12, 0),
			s.BorderColor(colDivider),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
			s.Wrap(true),
			s.BorderWidth(0, 0, 1, 0),
		).
		Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colText))
				if subtitle != "" {
					ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(colTextMuted))
				}
			})
			if extra != nil {
				extra()
			}
		})
}

// Card creates a flat, border-defined surface panel differentiated from the
// workspace canvas by a subtle grayscale lift rather than heavy drop shadows.
// title may be a string or a func() string for reactive headings.
func Card[T ui.StringValue](title T, icon *ui.SVG, extra func(), body func()) ui.Element {
	hasTitle := true
	if str, ok := any(title).(string); ok && str == "" {
		hasTitle = false
	}
	return ui.Column().
		Style(
			s.Padding(16),
			s.Gap(12),
			s.Radius(8),
			s.Background(colPanel),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
		).
		Children(func() {
			if hasTitle || extra != nil {
				ui.Row().
					Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).
					Children(func() {
						ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
							if icon != nil {
								ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(colTextMuted))
							}
							if hasTitle {
								ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colText))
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
// label may be a string or a func() string for reactive labels.
func SectionLabel[T ui.StringValue](label T) {
	ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
}

// ModalShell renders a consistent container inside ui.Dialog across all pages,
// relying on ui.Dialog's native surface chrome to avoid double borders.
func ModalShell(width float32, body func()) {
	ui.Column().
		Style(s.Width(width), s.Padding(20), s.Gap(14)).
		Children(body)
}

// OptionChip renders a selectable engineering-style toggle chip using the
// single restrained accent color when active and neutral surface when inactive.
func OptionChip(label string, selected func() bool, disabled func() bool, onClick func()) {
	isDisabled := func() bool {
		return disabled != nil && disabled()
	}
	btn := ui.ButtonBase().
		Disabled(isDisabled).
		Style(
			s.Padding(5, 10),
			s.Radius(6),
			s.Align(s.Center),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				p := pal()
				dis := isDisabled()
				sel := selected != nil && selected()
				base := s.Of(s.Cursor(s.CursorPointer))
				if dis {
					base = s.Of(s.Opacity(0.5))
				}
				if sel {
					return s.Of(base, s.Background(p.Accent), s.BorderColor(p.Accent))
				}
				if dis {
					return s.Of(base, s.Background(p.SubPanel), s.BorderColor(p.Border))
				}
				return s.Of(
					base,
					s.Background(p.SubPanel),
					s.BorderColor(p.Border),
					s.Hover(s.Background(p.SurfaceHover), s.BorderColor(p.BorderStrong)),
				)
			}),
		)

	if onClick != nil {
		btn.OnClick(func() {
			if !isDisabled() {
				onClick()
			}
		})
	}

	btn.Children(func() {
		ui.Text(label).Style(
			s.FontSize(11),
			s.FontWeight(s.Bold),
			s.TextColor(func() s.Color {
				p := pal()
				if selected != nil && selected() {
					return p.OnAccent
				}
				if isDisabled() {
					return p.TextMuted
				}
				return p.Text
			}),
		)
	})
}

// OptionChipDanger renders a selectable option chip for destructive modes.
func OptionChipDanger(label string, selected func() bool, disabled func() bool, onClick func()) {
	isDisabled := func() bool {
		return disabled != nil && disabled()
	}
	btn := ui.ButtonBase().
		Disabled(isDisabled).
		Style(
			s.Padding(5, 10),
			s.Radius(6),
			s.Align(s.Center),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				p := pal()
				dis := isDisabled()
				sel := selected != nil && selected()
				base := s.Of(s.Cursor(s.CursorPointer))
				if dis {
					base = s.Of(s.Opacity(0.5))
				}
				if sel {
					return s.Of(base, s.Background(p.Danger), s.BorderColor(p.Danger))
				}
				if dis {
					return s.Of(base, s.Background(p.SubPanel), s.BorderColor(p.Border))
				}
				return s.Of(
					base,
					s.Background(p.SubPanel),
					s.BorderColor(p.Border),
					s.Hover(s.Background(p.DangerSoft), s.BorderColor(p.DangerBorder)),
				)
			}),
		)

	if onClick != nil {
		btn.OnClick(func() {
			if !isDisabled() {
				onClick()
			}
		})
	}

	btn.Children(func() {
		ui.Text(label).Style(
			s.FontSize(11),
			s.FontWeight(s.Bold),
			s.TextColor(func() s.Color {
				p := pal()
				if selected != nil && selected() {
					return p.OnDanger
				}
				if isDisabled() {
					return p.TextMuted
				}
				return p.Text
			}),
		)
	})
}

// CopyButton creates a compact button that writes text to clipboard and shows toast.
func CopyButton(getText func() string) {
	btn := ui.ButtonBase().
		Style(
			s.Padding(4, 9),
			s.Radius(6),
			s.Gap(4),
			s.Align(s.Center),
			s.Background(colSubPanel),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				p := pal()
				return s.Hover(s.Background(p.SurfaceHover), s.BorderColor(p.BorderStrong))
			}),
		)

	btn.OnClick(func() {
		c := ui.Current()
		text := ""
		if getText != nil {
			text = getText()
		}
		if text != "" {
			mygo.Clipboard.WriteText(text)
			c.Toast("已复制到剪贴板")
		} else {
			c.Toast("没有可复制的内容")
		}
	})

	btn.Children(func() {
		ui.Icon(IconCopy).Style(s.Width(12), s.Height(12), s.TextColor(colTextSecondary))
		ui.Text("复制").Style(s.FontSize(11), s.TextColor(colTextSecondary))
	})
}

// PillBadge renders a compact monospace technical badge (counts, lengths, formats).
func PillBadge[T ui.StringValue](label T) {
	StatusBadge(label, BadgeNeutral)
}

func badgeColors(p AppPalette, tone BadgeTone) (bg, border, fg s.Color) {
	switch tone {
	case BadgeAccent:
		return p.AccentSoft, p.AccentBorder, p.AccentText
	case BadgeSuccess:
		return p.SuccessSoft, p.SuccessBorder, p.Success
	case BadgeWarning:
		return p.WarningSoft, p.WarningBorder, p.Warning
	case BadgeDanger:
		return p.DangerSoft, p.DangerBorder, p.Danger
	default:
		return p.SubPanel, p.Border, p.TextSecondary
	}
}

// StatusBadge renders a compact semantic status or metric badge adapted to Light/Dark mode.
func StatusBadge[T ui.StringValue](label T, tone BadgeTone) {
	ui.Row().
		Style(
			s.Padding(2, 7),
			s.Radius(5),
			s.BorderWidth(1),
			s.Align(s.Center),
			s.Background(func() s.Color { bg, _, _ := badgeColors(pal(), tone); return bg }),
			s.BorderColor(func() s.Color { _, border, _ := badgeColors(pal(), tone); return border }),
		).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(10),
				s.FontWeight(s.Bold),
				s.Font("monospace"),
				s.TextColor(func() s.Color { _, _, fg := badgeColors(pal(), tone); return fg }),
			)
		})
}

// DangerButton renders a destructive confirmation action button adapted to both modes.
func DangerButton[T ui.StringValue](label T, disabled func() bool, onClick func()) {
	DangerActionButton(label, 0, 0, disabled, onClick)
}

// DangerActionButton renders a destructive action button with optional fixed
// dimensions so primary execution rows keep stable geometry across modes.
func DangerActionButton[T ui.StringValue](label T, width, height float32, disabled func() bool, onClick func()) {
	isDisabled := func() bool {
		return disabled != nil && disabled()
	}
	attrs := []s.Attr{
		s.Padding(7, 14),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			p := pal()
			if isDisabled() {
				return s.Of(s.Background(p.Danger), s.BorderColor(p.Danger), s.Opacity(0.5))
			}
			return s.Of(
				s.Background(p.Danger),
				s.BorderColor(p.Danger),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(p.DangerHover), s.BorderColor(p.DangerHover)),
			)
		}),
	}
	if width > 0 {
		attrs = append(attrs, s.Width(width))
	}
	if height > 0 {
		attrs = append(attrs, s.Height(height))
	}

	btn := ui.ButtonBase().
		Style(attrs...).
		Disabled(isDisabled)

	if onClick != nil {
		btn.OnClick(func() {
			if !isDisabled() {
				onClick()
			}
		})
	}

	btn.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colOnDanger))
	})
}

// AlertBanner renders a restrained inline notice or warning bar adapted to both themes.
func AlertBanner(tone BadgeTone, title string, body string, extra func()) {
	icon := IconInfo
	switch tone {
	case BadgeSuccess:
		icon = IconCheck
	case BadgeWarning, BadgeDanger:
		icon = IconWarn
	}

	fgColor := func() s.Color { _, _, fg := badgeColors(pal(), tone); return fg }

	ui.Row().
		Style(
			s.Padding(10, 12),
			s.Radius(6),
			s.Background(func() s.Color { bg, _, _ := badgeColors(pal(), tone); return bg }),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color { _, border, _ := badgeColors(pal(), tone); return border }),
			s.Align(s.Start),
			s.Justify(s.SpaceBetween),
			s.Gap(10),
		).
		Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Start), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(fgColor))
				ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
					if title != "" {
						ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fgColor))
					}
					if body != "" {
						ui.Text(body).Style(s.FontSize(11), s.TextColor(colText))
					}
				})
			})
			if extra != nil {
				extra()
			}
		})
}
