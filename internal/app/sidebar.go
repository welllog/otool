package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type NavItem struct {
	ID    int
	Title string
	Icon  *ui.SVG
}

var navItems = []NavItem{
	{ID: PageText, Title: "文本编解码", Icon: IconText},
	{ID: PageFile, Title: "文件编解码", Icon: IconFile},
	{ID: PageConversion, Title: "进制转换", Icon: IconConversion},
	{ID: PageImage, Title: "图片转换", Icon: IconImage},
	{ID: PageQRCode, Title: "二维码工具", Icon: IconQRCode},
	{ID: PageDedup, Title: "照片去重", Icon: IconDedup},
	{ID: PageMount, Title: "远程挂载", Icon: IconMount},
}

var themeOptions = []struct {
	Mode  ThemeMode
	Label string
	Icon  *ui.SVG
}{
	{Mode: ThemeModeSystem, Label: "自动", Icon: IconMonitor},
	{Mode: ThemeModeLight, Label: "浅色", Icon: IconSun},
	{Mode: ThemeModeDark, Label: "暗黑", Icon: IconMoon},
}

func (a *App) sidebar() {
	ui.Column().
		Style(
			s.Width(208),
			s.NoShrink(true),
			s.Background(colSidebar),
			s.BorderColor(colBorder),
			s.Padding(16, 12),
			s.Justify(s.SpaceBetween),
			s.BorderWidth(0, 1, 0, 0),
		).
		Children(func() {
			// Top: Brand & Module Navigation
			ui.Column().Style(s.Gap(20)).Children(func() {
				// Brand Header
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(4, 6)).Children(func() {
					ui.Box().
						Style(s.Width(28), s.Height(28), s.Radius(6), s.Background(colAccent), s.Align(s.Center), s.Justify(s.Center)).
						Children(func() {
							ui.Icon(IconLogo).Style(s.Width(15), s.Height(15), s.TextColor(colOnAccent))
						})

					ui.Column().Style(s.Gap(1)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text("OTOOL").Style(s.FontSize(14), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colText))
							ui.Text(AppVersion).Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted))
						})
						ui.Text("工程工具箱").Style(s.FontSize(10), s.TextColor(colTextMuted))
					})
				})

				// Menu Items
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("功能模块").
						Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colTextMuted), s.Padding(2, 8, 6, 8))

					for _, item := range navItems {
						it := item
						isActive := func() bool { return a.pageSig.Get() == it.ID }

						btn := ui.ButtonBase().
							Style(
								s.Padding(8, 10),
								s.Radius(6),
								s.Gap(9),
								s.Align(s.Center),
								s.Justify(s.Start),
								s.Cursor(s.CursorPointer),
								s.BorderWidth(1),
								s.Dynamic(func() s.Attr {
									p := pal()
									if isActive() {
										return s.Of(s.Background(p.AccentSoft), s.BorderColor(p.AccentBorder))
									}
									return s.Of(
										s.BorderColor(s.Transparent),
										s.Hover(s.Background(p.SurfaceHover), s.BorderColor(s.Transparent)),
									)
								}),
							)

						btn.OnClick(func() {
							a.setCurrentPage(it.ID)
						})

						btn.Children(func() {
							ui.Box().Style(
								s.Width(2),
								s.Height(14),
								s.Radius(1),
								s.Background(func() s.Color {
									if isActive() {
										return pal().Accent
									}
									return s.Transparent
								}),
							)
							ui.Icon(it.Icon).Style(
								s.Width(15),
								s.Height(15),
								s.TextColor(func() s.Color {
									p := pal()
									if isActive() {
										return p.Accent
									}
									return p.TextMuted
								}),
							)
							ui.Text(it.Title).Style(
								s.FontSize(12),
								s.FontWeight(s.Bold),
								s.TextColor(func() s.Color {
									p := pal()
									if isActive() {
										return p.AccentText
									}
									return p.TextSecondary
								}),
							)
						})
					}
				})
			})

			// Bottom: Appearance Switcher & Runtime Info
			ui.Column().Style(s.Gap(10)).Children(func() {
				// Theme Switcher (System / Light / Dark)
				ui.Column().
					Style(s.Gap(6), s.Padding(10, 0, 0, 0), s.BorderColor(colDivider), s.BorderWidth(1, 0, 0, 0)).
					Children(func() {
						ui.Text("界面外观").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colTextMuted), s.Padding(0, 4))

						ui.Row().
							Style(s.Padding(3), s.Radius(7), s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(2)).
							Children(func() {
								for _, opt := range themeOptions {
									o := opt
									isSelected := func() bool { return a.themeModeSig.Get() == o.Mode }

									seg := ui.ButtonBase().
										Style(
											s.Grow(1),
											s.Basis(0),
											s.Padding(5, 4),
											s.Radius(5),
											s.Gap(4),
											s.Align(s.Center),
											s.Justify(s.Center),
											s.Cursor(s.CursorPointer),
											s.BorderWidth(1),
											s.Dynamic(func() s.Attr {
												p := pal()
												if isSelected() {
													return s.Of(s.Background(p.AccentSoft), s.BorderColor(p.AccentBorder))
												}
												return s.Of(
													s.BorderColor(s.Transparent),
													s.Hover(s.Background(p.SurfaceHover), s.BorderColor(s.Transparent)),
												)
											}),
										)

									seg.OnClick(func() {
										a.setThemeMode(o.Mode)
									})

									seg.Children(func() {
										fg := func() s.Color {
											p := pal()
											if isSelected() {
												return p.AccentText
											}
											return p.TextMuted
										}
										ui.Icon(o.Icon).Style(s.Width(11), s.Height(11), s.TextColor(fg))
										ui.Text(o.Label).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg))
									})
								}
							})
					})

				// Subtle Technical Footer
				ui.Column().Style(s.Gap(2), s.Padding(2, 4)).Children(func() {
					ui.Text(func() string {
						if a.isDarkSig.Get() {
							return AppVersion + " · DARK"
						}
						return AppVersion + " · LIGHT"
					}).Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted))
					ui.Text("Pure Go · Native GPU").Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted))
				})
			})
		})
}
