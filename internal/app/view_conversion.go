package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/welllog/otool/internal/services"

	s "github.com/egoist/mygo/style"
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

func (a *App) recomputeConversion() {
	inText := a.convInTextSig.Peek()
	inBase := a.convInBaseSig.Peek()
	outBase := a.convOutBaseSig.Peek()
	a.convInText = inText
	a.convInBase = inBase
	a.convOutBase = outBase

	res, err := services.ConvertBase(inText, inBase, outBase)
	if err != nil {
		a.convOutText = "Error"
		a.convHasError = true
	} else {
		a.convOutText = res
		a.convHasError = false
	}
	setIfChanged(a.convOutTextSig, a.convOutText)
	setIfChanged(a.convHasErrorSig, a.convHasError)
}

type convWatchKey struct {
	inBase  int
	outBase int
	text    string
}

func (a *App) viewConversion() {
	a.recomputeConversion()

	// Recompute whenever input text or either base changes.
	ui.Watch(func() convWatchKey {
		return convWatchKey{
			inBase:  a.convInBaseSig.Get(),
			outBase: a.convOutBaseSig.Get(),
			text:    a.convInTextSig.Get(),
		}
	}, func(_, _ convWatchKey) {
		a.recomputeConversion()
	})

	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("进制转换", "支持 2 至 36 进制之间的实时解析与同步转换", func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				StatusBadge(func() string {
					return fmt.Sprintf("BASE %d -> %d", a.convInBaseSig.Get(), a.convOutBaseSig.Get())
				}, BadgeAccent)
				ui.Button("重置").OnClick(func() {
					a.resetConversionState()
					ui.Current().Toast("已重置进制转换")
				})
			})
		})

		// Grid of Input and Output Cards
		ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
			// Input Side
			ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
				Card("输入源", IconConversion, func() {
					PillBadge(func() string { return fmt.Sprintf("%d 进制", a.convInBaseSig.Get()) })
				}, func() {
					ui.Column().Style(s.Gap(12)).Children(func() {
						// Quick Buttons
						SectionLabel("常用进制")
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, b := range commonBases {
								base := b
								OptionChip(
									base.Name,
									func() bool { return a.convInBaseSig.Get() == base.Value },
									nil,
									func() {
										a.convInBase = base.Value
										a.convInSelectStr = fmt.Sprintf("%d 进制", base.Value)
										a.convInBaseSig.Set(base.Value)
										a.convInSelectSig.Set(a.convInSelectStr)
									},
								)
							}
						})

						// Detailed Select Dropdown (2..36)
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text("更多进制:").Style(s.FontSize(12), s.TextColor(colTextMuted))
							ui.Select(a.convInSelectSig, allBaseNames).OnChange(func() {
								sel := a.convInSelectSig.Peek()
								a.convInSelectStr = sel
								parts := strings.Split(sel, " ")
								if len(parts) > 0 {
									if v, err := strconv.Atoi(parts[0]); err == nil {
										a.convInBase = v
										a.convInBaseSig.Set(v)
									}
								}
							})
						})

						// Input value
						SectionLabel("待转换数值")
						ui.TextInput(a.convInTextSig).
							Placeholder("输入数值，例如 255 或 FF...").
							Style(s.Font("monospace"), s.FontSize(15), s.FontWeight(s.Bold))
					})
				})
			})

			// Output Side
			ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
				Card("目标结果", IconCheck, func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						PillBadge(func() string { return fmt.Sprintf("%d 进制", a.convOutBaseSig.Get()) })
						ui.Show(func() bool {
							return !a.convHasErrorSig.Get() && a.convOutTextSig.Get() != ""
						}, func() {
							CopyButton(func() string { return a.convOutTextSig.Peek() })
						})
					})
				}, func() {
					ui.Column().Style(s.Gap(12)).Children(func() {
						// Quick Buttons
						SectionLabel("常用进制")
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, b := range commonBases {
								base := b
								OptionChip(
									base.Name,
									func() bool { return a.convOutBaseSig.Get() == base.Value },
									nil,
									func() {
										a.convOutBase = base.Value
										a.convOutSelectStr = fmt.Sprintf("%d 进制", base.Value)
										a.convOutBaseSig.Set(base.Value)
										a.convOutSelectSig.Set(a.convOutSelectStr)
									},
								)
							}
						})

						// Detailed Select Dropdown (2..36)
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text("更多进制:").Style(s.FontSize(12), s.TextColor(colTextMuted))
							ui.Select(a.convOutSelectSig, allBaseNames).OnChange(func() {
								sel := a.convOutSelectSig.Peek()
								a.convOutSelectStr = sel
								parts := strings.Split(sel, " ")
								if len(parts) > 0 {
									if v, err := strconv.Atoi(parts[0]); err == nil {
										a.convOutBase = v
										a.convOutBaseSig.Set(v)
									}
								}
							})
						})

						// Output value
						SectionLabel("转换结果")
						ui.TextInput(a.convOutTextSig).
							ReadOnly(true).
							Style(
								s.Font("monospace"),
								s.FontSize(15),
								s.FontWeight(s.Bold),
								s.TextColor(func() s.Color {
									if a.convHasErrorSig.Get() {
										return pal().Danger
									}
									return pal().AccentText
								}),
							)

						ui.Show(a.convHasErrorSig, func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Icon(IconWarn).Style(s.Width(13), s.Height(13), s.TextColor(colDanger))
								ui.Text("输入数值包含当前进制非法字符").Style(s.FontSize(11), s.TextColor(colDanger))
							})
						})
					})
				})
			})
		})
	})
}
