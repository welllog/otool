package app

import (
	"github.com/egoist/mygo/ui"
)

const appVersion = "v0.3.1"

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

func (a *App) sidebar(c *ui.Context) {
	p := a.palette(c)

	ui.Column(c).
		Width(208).
		Shrink(0).
		Background(p.Sidebar).
		BorderWidth(0, 1, 0, 0).
		BorderColor(p.Border).
		Padding(16, 12).
		Justify(ui.SpaceBetween).
		Children(func() {
			// Top: Brand & Module Navigation
			ui.Column(c).Gap(20).Children(func() {
				// Brand Header
				ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(4, 6).Children(func() {
					ui.Box(c).
						Size(28, 28).
						Radius(6).
						Background(p.Accent).
						Center().
						Children(func() {
							ui.Icon(c, IconLogo).Size(15, 15).TextColor(p.OnAccent)
						})

					ui.Column(c).Gap(1).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "OTOOL").FontSize(14).Bold().Font("monospace").TextColor(p.Text)
							ui.Text(c, appVersion).FontSize(10).Font("monospace").TextColor(p.TextMuted)
						})
						ui.Text(c, "工程工具箱").FontSize(10).TextColor(p.TextMuted)
					})
				})

				// Menu Items
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "功能模块").
						FontSize(10).
						Bold().
						TextColor(p.TextMuted).
						Padding(2, 8, 6, 8)

					for _, item := range navItems {
						it := item
						active := a.currentPage == it.ID

						btn := ui.ButtonBase(c).
							Padding(8, 10).
							Radius(6).
							Gap(9).
							AlignItems(ui.Center).
							Justify(ui.Start).
							Cursor(ui.CursorPointer)

						switch {
						case active:
							btn.Background(p.AccentSoft).Border(1, p.AccentBorder)
						case btn.Hovered():
							btn.Background(p.SurfaceHover).Border(1, ui.Transparent)
						default:
							btn.Border(1, ui.Transparent)
						}

						if btn.Clicked() {
							a.currentPage = it.ID
						}

						btn.Children(func() {
							barColor := ui.Transparent
							iconColor := p.TextMuted
							textColor := p.TextSecondary
							if active {
								barColor = p.Accent
								iconColor = p.Accent
								textColor = p.AccentText
							}
							ui.Box(c).Size(2, 14).Radius(1).Background(barColor)
							ui.Icon(c, it.Icon).Size(15, 15).TextColor(iconColor)
							ui.Text(c, it.Title).FontSize(12).Bold().TextColor(textColor)
						})
					}
				})
			})

			// Bottom: Appearance Switcher & Runtime Info
			ui.Column(c).Gap(10).Children(func() {
				// Theme Switcher (System / Light / Dark)
				ui.Column(c).
					Gap(6).
					Padding(10, 0, 0, 0).
					BorderWidth(1, 0, 0, 0).
					BorderColor(p.Divider).
					Children(func() {
						ui.Text(c, "界面外观").FontSize(10).Bold().TextColor(p.TextMuted).Padding(0, 4)

						ui.Row(c).
							Padding(3).
							Radius(7).
							Background(p.Panel).
							Border(1, p.Border).
							Gap(2).
							Children(func() {
								for _, opt := range themeOptions {
									o := opt
									selected := a.themeMode == o.Mode

									seg := ui.ButtonBase(c).
										Grow(1).
										Basis(0).
										Padding(5, 4).
										Radius(5).
										Gap(4).
										AlignItems(ui.Center).
										Justify(ui.Center).
										Cursor(ui.CursorPointer)

									switch {
									case selected:
										seg.Background(p.AccentSoft).Border(1, p.AccentBorder)
									case seg.Hovered():
										seg.Background(p.SurfaceHover).Border(1, ui.Transparent)
									default:
										seg.Border(1, ui.Transparent)
									}

									if seg.Clicked() {
										a.setThemeMode(c, o.Mode)
									}

									seg.Children(func() {
										fg := p.TextMuted
										if selected {
											fg = p.AccentText
										}
										ui.Icon(c, o.Icon).Size(11, 11).TextColor(fg)
										ui.Text(c, o.Label).FontSize(10).Bold().TextColor(fg)
									})
								}
							})
					})

				// Subtle Technical Footer
				fp := a.palette(c)
				ui.Column(c).Gap(2).Padding(2, 4).Children(func() {
					modeLabel := "LIGHT"
					if a.isDark {
						modeLabel = "DARK"
					}
					ui.Text(c, appVersion+" · "+modeLabel).FontSize(10).Font("monospace").TextColor(fp.TextMuted)
					ui.Text(c, "Pure Go · Native GPU").FontSize(10).Font("monospace").TextColor(fp.TextMuted)
				})
			})
		})
}
