package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/welllog/otool/internal/services"

	"github.com/egoist/mygo/ui"
)

type BaseOption struct {
	Name  string
	Value int
}

var commonBases = []BaseOption{
	{Name: "二进制 (2)", Value: 2},
	{Name: "八进制 (8)", Value: 8},
	{Name: "十进制 (10)", Value: 10},
	{Name: "十六进制 (16)", Value: 16},
	{Name: "32进制 (32)", Value: 32},
	{Name: "36进制 (36)", Value: 36},
}

var allBaseNames = func() []string {
	names := make([]string, 35)
	for i := 2; i <= 36; i++ {
		names[i-2] = fmt.Sprintf("%d 进制", i)
	}
	return names
}()

func (a *App) viewConversion(c *ui.Context) {
	p := a.palette(c)

	// Reactive calculation
	res, err := services.ConvertBase(a.convInText, a.convInBase, a.convOutBase)
	if err != nil {
		a.convOutText = "Error"
		a.convHasError = true
	} else {
		a.convOutText = res
		a.convHasError = false
	}

	ui.Column(c).Gap(14).Children(func() {
		PageHeader(c, "进制转换", "支持 2 至 36 进制之间的实时解析与同步转换", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				StatusBadge(c, fmt.Sprintf("BASE %d -> %d", a.convInBase, a.convOutBase), BadgeAccent)
				if ui.Button(c, "重置").Clicked() {
					a.resetConversionState()
					c.Toast("已重置进制转换")
				}
			})
		})

		// Grid of Input and Output Cards
		ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
			// Input Side
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				Card(c, "输入源", IconConversion, func() {
					PillBadge(c, fmt.Sprintf("%d 进制", a.convInBase))
				}, func() {
					ui.Column(c).Gap(12).Children(func() {
						// Quick Buttons
						SectionLabel(c, "常用进制")
						ui.Row(c).Gap(6).Wrap().Children(func() {
							for _, b := range commonBases {
								base := b
								if OptionChip(c, base.Name, a.convInBase == base.Value, false) {
									a.convInBase = base.Value
									a.convInSelectStr = fmt.Sprintf("%d 进制", base.Value)
								}
							}
						})

						// Detailed Select Dropdown (2..36)
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "更多进制:").FontSize(12).TextColor(p.TextMuted)
							if ui.Select(c, &a.convInSelectStr, allBaseNames).Changed() {
								parts := strings.Split(a.convInSelectStr, " ")
								if len(parts) > 0 {
									if v, err := strconv.Atoi(parts[0]); err == nil {
										a.convInBase = v
									}
								}
							}
						})

						// Input value
						SectionLabel(c, "待转换数值")
						ui.TextInput(c, &a.convInText).
							Placeholder("输入数值，例如 255 或 FF...").
							Font("monospace").
							FontSize(15).
							Bold()
					})
				})
			})

			// Output Side
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				Card(c, "目标结果", IconCheck, func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						PillBadge(c, fmt.Sprintf("%d 进制", a.convOutBase))
						if !a.convHasError && a.convOutText != "" {
							CopyButton(c, a.convOutText)
						}
					})
				}, func() {
					ui.Column(c).Gap(12).Children(func() {
						// Quick Buttons
						SectionLabel(c, "常用进制")
						ui.Row(c).Gap(6).Wrap().Children(func() {
							for _, b := range commonBases {
								base := b
								if OptionChip(c, base.Name, a.convOutBase == base.Value, false) {
									a.convOutBase = base.Value
									a.convOutSelectStr = fmt.Sprintf("%d 进制", base.Value)
								}
							}
						})

						// Detailed Select Dropdown (2..36)
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "更多进制:").FontSize(12).TextColor(p.TextMuted)
							if ui.Select(c, &a.convOutSelectStr, allBaseNames).Changed() {
								parts := strings.Split(a.convOutSelectStr, " ")
								if len(parts) > 0 {
									if v, err := strconv.Atoi(parts[0]); err == nil {
										a.convOutBase = v
									}
								}
							}
						})

						// Output value
						SectionLabel(c, "转换结果")
						outDisplay := a.convOutText
						resInput := ui.TextInput(c, &outDisplay).
							ReadOnly(true).
							Font("monospace").
							FontSize(15).
							Bold()

						if a.convHasError {
							resInput.TextColor(p.Danger)
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, IconWarn).Size(13, 13).TextColor(p.Danger)
								ui.Text(c, "输入数值包含当前进制非法字符").FontSize(11).TextColor(p.Danger)
							})
						} else {
							resInput.TextColor(p.AccentText)
						}
					})
				})
			})
		})
	})
}
