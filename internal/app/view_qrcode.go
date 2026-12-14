package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/welllog/otool/internal/services"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var qrRecoverOptions = []struct {
	Name  string
	Desc  string
	Value int
}{
	{Name: "L (7%)", Desc: "低", Value: 0},
	{Name: "M (15%)", Desc: "中", Value: 1},
	{Name: "Q (25%)", Desc: "高", Value: 2},
	{Name: "H (30%)", Desc: "最高 (Logo必选)", Value: 3},
}

var qrStyleOptions = []struct {
	Name  string
	Value int
}{
	{Name: "标准方块", Value: int(services.QrShapeSquare)},
	{Name: "精致圆点", Value: int(services.QrShapeDots)},
	{Name: "圆角流动", Value: int(services.QrShapeRounded)},
}

var qrFormatOptions = []struct {
	Name  string
	Value string
}{
	{Name: "PNG (推荐)", Value: "png"},
	{Name: "JPEG", Value: "jpeg"},
	{Name: "SVG 矢量", Value: "svg"},
}

// 预设高对比度扫码安全前景色主题
var qrThemeColors = []struct {
	Name string
	Hex  string
}{
	{Name: "曜石黑", Hex: "#000000"},
	{Name: "商务蓝", Hex: "#1e40af"},
	{Name: "深邃青", Hex: "#0e7490"},
	{Name: "森林绿", Hex: "#166534"},
	{Name: "典雅紫", Hex: "#6b21a8"},
	{Name: "中国红", Hex: "#991b1b"},
	{Name: "极简炭", Hex: "#334155"},
}

func validHexColor(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) == 6 {
		raw = "#" + raw
	}
	if len(raw) != 7 || raw[0] != '#' {
		return "", false
	}
	for i := 1; i < 7; i++ {
		ch := raw[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return "", false
		}
	}
	return raw, true
}

func (a *App) viewQRCode() {
	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("二维码工具", "本地离线解析与自定义样式二维码生成", func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Segmented(a.qrTabSig, "解析二维码", "生成二维码").
					Label("QR Code Mode").
					OnChange(func() {
						a.qrTab = a.qrTabSig.Peek()
					})

				ui.Show(func() bool { return a.qrTabSig.Get() == 0 }, func() {
					ui.Button("清空结果").
						Disabled(func() bool {
							_ = a.qrStateSig.Get()
							return a.qrIsDecoding || (a.qrDecodeFile == "" && a.qrDecodeTextSig.Get() == "")
						}).
						OnClick(func() {
							a.resetQRDecodeState()
							ui.Current().Toast("已清空解析结果")
						})
				}, func() {
					ui.Button("重置参数").OnClick(func() {
						a.resetQREncodeState()
						ui.Current().Toast("已重置二维码生成参数")
					})
				})
			})
		})

		ui.DynamicOn(a.qrTabSig.Get, func(tab int) {
			if tab == 0 {
				a.viewQRDecodeTab()
			} else {
				a.viewQREncodeTab()
			}
		})
	})
}

func (a *App) viewQRDecodeTab() {
	dragOverSig := ui.NewSignal(false)

	ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
		// Left: Upload & Drop Area
		ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
			Card("二维码图片输入", IconUpload, nil, func() {
				dropZone := ui.Column().
					Style(
						s.Padding(20), s.Radius(6),
						s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Cursor(s.CursorPointer),
						s.Dynamic(func() s.Attr {
							if dragOverSig.Get() {
								return s.Of(s.Background(colAccentSoft), s.BorderWidth(2), s.BorderColor(colAccent))
							}
							return s.Of(s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder))
						}),
					).
					OnFileDrop(func(files []string) {
						dragOverSig.Set(false)
						if len(files) > 0 {
							a.triggerQrDecode(files[0])
						}
					}).
					OnFileDragOver(func(over bool) {
						dragOverSig.Set(over)
					})

				dropZone.Children(func() {
					ui.Icon(IconQRCode).Style(s.Width(32), s.Height(32), s.TextColor(colAccent))
					ui.Text("拖拽二维码图片至此，或点击下方选择").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colText))
					ui.Text("基于 gozxing 离线引擎，支持倾斜、反色与模糊识别").Style(s.FontSize(11), s.TextColor(colTextMuted))

					ui.Dynamic(func() {
						_ = a.qrStateSig.Get()
						if a.qrDecodeFile == "" {
							return
						}
						ui.Row().
							Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 10), s.Radius(6), s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colBorder)).
							Children(func() {
								if a.qrDecodeThumb != nil {
									ui.Image(a.qrDecodeThumb).Style(s.Width(36), s.Height(36), s.Radius(4))
								}
								ui.Column().Style(s.Gap(2)).Children(func() {
									ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
										ui.Icon(IconCheck).Style(s.Width(11), s.Height(11), s.TextColor(colSuccess))
										ui.Text("已载入目标").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colSuccess))
									})
									ui.Text(filepath.Base(a.qrDecodeFile)).
										Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colText), s.MaxLines(1))
								})
							})
					})

					ui.Row().Style(s.Padding(4, 0, 0, 0)).Children(func() {
						ui.Button("选择图片文件").OnClick(func() {
							go func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Title: "选择二维码图片",
									Filters: []mygo.FileFilter{
										{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "bmp"}},
									},
								})
								if err == nil && len(paths) > 0 {
									a.triggerQrDecode(paths[0])
								}
							}()
						})
					})
				})
			})
		})

		// Right: Decode Result
		ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
			Card("解析内容", IconText, func() {
				ui.Show(func() bool { return a.qrDecodeTextSig.Get() != "" }, func() {
					CopyButton(func() string { return a.qrDecodeTextSig.Peek() })
				})
			}, func() {
				ui.Show(func() bool {
					_ = a.qrStateSig.Get()
					return a.qrIsDecoding
				}, func() {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(36), s.Gap(8)).Children(func() {
						ui.Spinner()
						ui.Text("正在解析二维码...").Style(s.FontSize(12), s.TextColor(colAccentText))
					})
				}, func() {
					ui.TextArea(a.qrDecodeTextSig).
						Placeholder("解析出的二维码文本内容将在此显示...").ReadOnly(true).
						Style(s.Height(160), s.Font("monospace"))
				})
			})
		})
	})
}

func (a *App) viewQREncodeTab() {
	ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
		// LEFT COLUMN: Controls & Options (Grow 3)
		ui.Column().Style(s.Grow(3), s.Basis(0), s.Gap(14)).Children(func() {
			Card("生成参数配置", IconQRCode, nil, func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					// 1. Text input
					ui.Column().Style(s.Gap(6)).Children(func() {
						SectionLabel("内容文本 / 链接")
						ui.TextArea(a.qrEncodeTextSig).
							Placeholder("在此输入要生成二维码的文本、网址链接或任意字符串...").
							Style(s.Height(70), s.Font("monospace")).
							OnChange(func() {
								a.qrEncodeText = a.qrEncodeTextSig.Peek()
							})
					})

					// 2. Row: Shape Style & Export Format
					ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
						// Visual Style
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(6)).Children(func() {
							SectionLabel("码点样式")
							ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
								for _, opt := range qrStyleOptions {
									o := opt
									OptionChip(
										o.Name,
										func() bool {
											_ = a.qrStateSig.Get()
											return a.qrStyle == o.Value
										},
										nil,
										func() {
											a.qrStyle = o.Value
											bumpSig(a.qrStateSig)
										},
									)
								}
							})
						})

						// Export Format
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(6)).Children(func() {
							SectionLabel("导出格式")
							ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
								for _, opt := range qrFormatOptions {
									o := opt
									OptionChip(
										o.Name,
										func() bool {
											_ = a.qrStateSig.Get()
											return a.qrFormat == o.Value
										},
										nil,
										func() {
											a.qrFormat = o.Value
											bumpSig(a.qrStateSig)
										},
									)
								}
							})
						})
					})

					// 3. Foreground Theme Color Selector
					ui.Column().Style(s.Gap(6)).Children(func() {
						SectionLabel("前景色")
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							for _, col := range qrThemeColors {
								cl := col
								isSelected := func() bool {
									normFg, fgValid := validHexColor(a.qrFgColorSig.Get())
									return fgValid && strings.EqualFold(normFg, cl.Hex)
								}
								pill := ui.ButtonBase().
									Style(
										s.Radius(6), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer),
										s.Dynamic(func() s.Attr {
											p := pal()
											if isSelected() {
												return s.Of(s.Padding(3, 8), s.Background(p.AccentSoft), s.BorderWidth(2), s.BorderColor(p.Accent))
											}
											return s.Of(
												s.Padding(4, 9), s.Background(p.SubPanel), s.BorderWidth(1), s.BorderColor(p.BorderStrong),
												s.Hover(s.Background(p.SurfaceHover), s.BorderColor(p.BorderStrong)),
											)
										}),
									).
									OnClick(func() {
										a.qrFgColor = cl.Hex
										setIfChanged(a.qrFgColorSig, cl.Hex)
									})

								pill.Children(func() {
									// White circular ring around the swatch keeps dark QR colors
									// clearly separated from both Light and Dark pill surfaces.
									ui.Box().
										Style(s.Padding(2), s.Radius(9), s.Background(s.Hex("#ffffff")), s.BorderWidth(1), s.BorderColor(colBorderStrong)).
										Children(func() {
											ui.Box().
												Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(s.Hex(cl.Hex)))
										})

									ui.Text(cl.Name).Style(
										s.FontSize(11), s.FontWeight(s.Bold),
										s.TextColor(func() s.Color {
											if isSelected() {
												return colAccentText()
											}
											return colText()
										}),
									)
								})
							}

							// Custom Hex input with live foreground swatch
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text("HEX:").Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
								ui.Box().
									Style(s.Padding(2), s.Radius(9), s.Background(s.Hex("#ffffff")), s.BorderWidth(1), s.BorderColor(colBorderStrong)).
									Children(func() {
										ui.Box().
											Style(
												s.Width(12), s.Height(12), s.Radius(6),
												s.Background(func() s.Color {
													if normFg, ok := validHexColor(a.qrFgColorSig.Get()); ok {
														return s.Hex(normFg)
													}
													return colSubPanel()
												}),
											)
									})
								ui.TextInput(a.qrFgColorSig).
									Placeholder("#000000").
									Style(
										s.Width(84), s.Font("monospace"),
										s.Dynamic(func() s.Attr {
											raw := a.qrFgColorSig.Get()
											_, ok := validHexColor(raw)
											if strings.TrimSpace(raw) != "" && !ok {
												return s.Of(s.BorderWidth(1), s.BorderColor(colDanger), s.TextColor(colDanger))
											}
											return s.Of()
										}),
									).
									OnChange(func() {
										a.qrFgColor = a.qrFgColorSig.Peek()
									})
							})
						})
					})

					// 4. Row: Error Correction Level & Center Logo
					ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
						// Error Correction
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(6)).Children(func() {
							SectionLabel("容错等级")
							hasLogo := func() bool {
								_ = a.qrStateSig.Get()
								return a.qrLogoPath != ""
							}
							ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
								for _, opt := range qrRecoverOptions {
									o := opt
									OptionChip(
										o.Name,
										func() bool {
											_ = a.qrStateSig.Get()
											if a.qrLogoPath != "" {
												return o.Value == 3
											}
											return a.qrRecover == o.Value
										},
										hasLogo,
										func() {
											a.qrRecover = o.Value
											bumpSig(a.qrStateSig)
										},
									)
								}
							})
							ui.Show(hasLogo, func() {
								ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(2, 0, 0, 0)).Children(func() {
									ui.Icon(IconCheck).Style(s.Width(11), s.Height(11), s.TextColor(colSuccess))
									ui.Text("已自动锁定最高容错 H(30%)").
										Style(s.FontSize(10), s.TextColor(colSuccess))
								})
							})
						})

						// Center Logo
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(6)).Children(func() {
							SectionLabel("中心 Logo (可选)")
							ui.Show(func() bool {
								_ = a.qrStateSig.Get()
								return a.qrLogoPath == ""
							}, func() {
								logoDragSig := ui.NewSignal(false)
								btn := ui.ButtonBase().
									Style(
										s.Padding(7, 12), s.Radius(6),
										s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Cursor(s.CursorPointer),
										s.Dynamic(func() s.Attr {
											p := pal()
											if logoDragSig.Get() {
												return s.Of(s.Background(p.AccentSoft), s.BorderWidth(2), s.BorderColor(p.Accent))
											}
											return s.Of(
												s.Background(p.SubPanel), s.BorderWidth(1), s.BorderColor(p.Border),
												s.Hover(s.Background(p.SurfaceHover), s.BorderColor(p.BorderStrong)),
											)
										}),
									).
									OnFileDrop(func(files []string) {
										logoDragSig.Set(false)
										if len(files) > 0 {
											go a.setQRLogo(files[0])
										}
									}).
									OnFileDragOver(func(over bool) {
										logoDragSig.Set(over)
									}).
									OnClick(func() {
										go func() {
											paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
												Title: "选择 Logo 图片",
												Filters: []mygo.FileFilter{
													{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "webp"}},
												},
											})
											if err == nil && len(paths) > 0 {
												a.setQRLogo(paths[0])
											}
										}()
									})

								btn.Children(func() {
									ui.Icon(IconUpload).Style(s.Width(13), s.Height(13), s.TextColor(colTextSecondary))
									ui.Text("点击或拖拽 Logo 图片").Style(s.FontSize(11), s.TextColor(colText))
								})
							}, func() {
								cardDragSig := ui.NewSignal(false)
								card := ui.Row().
									Style(
										s.Padding(5, 10), s.Radius(6),
										s.Align(s.Center), s.Gap(8),
										s.Dynamic(func() s.Attr {
											if cardDragSig.Get() {
												return s.Of(s.Background(colAccentSoft), s.BorderWidth(2), s.BorderColor(colAccent))
											}
											return s.Of(s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder))
										}),
									).
									OnFileDrop(func(files []string) {
										cardDragSig.Set(false)
										if len(files) > 0 {
											go a.setQRLogo(files[0])
										}
									}).
									OnFileDragOver(func(over bool) {
										cardDragSig.Set(over)
									})

								card.Children(func() {
									ui.Dynamic(func() {
										_ = a.qrStateSig.Get()
										ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
											if a.qrLogoThumb != nil {
												ui.Image(a.qrLogoThumb).Style(s.Width(22), s.Height(22), s.Radius(4), s.NoShrink(true))
											}
											ui.Text(filepath.Base(a.qrLogoPath)).
												Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colText), s.MaxLines(1), s.SingleLine(true), s.Grow(1), s.Shrink(1))
										})
									})

									rmBtn := ui.ButtonBase().
										Style(
											s.Padding(3, 7), s.Radius(4),
											s.Background(colDangerSoft), s.BorderWidth(1), s.BorderColor(colDangerBorder),
											s.Cursor(s.CursorPointer), s.NoShrink(true),
											s.Dynamic(func() s.Attr {
												return s.Hover(s.BorderColor(pal().Danger))
											}),
										).
										OnClick(func() {
											a.qrLogoPath = ""
											a.qrLogoThumb = nil
											bumpSig(a.qrStateSig)
										})
									rmBtn.Children(func() {
										ui.Text("移除").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colDanger))
									})
								})
							})
						})
					})

					// 5. Output Size
					ui.Column().Style(s.Gap(6)).Children(func() {
						SectionLabel("输出尺寸")
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.NumberInput(a.qrSizeSig, 64, 1024, 32).
								Style(s.Width(124)).
								OnChange(func() {
									a.qrSize = a.qrSizeSig.Peek()
								})

							ui.Text("常用:").Style(s.FontSize(11), s.TextColor(colTextMuted))
							for _, sz := range []float64{256, 512, 1024} {
								sizeOpt := sz
								OptionChip(
									fmt.Sprintf("%.0f px", sizeOpt),
									func() bool { return a.qrSizeSig.Get() == sizeOpt },
									nil,
									func() {
										a.qrSize = sizeOpt
										setIfChanged(a.qrSizeSig, sizeOpt)
									},
								)
							}
						})
					})

					// 6. Save Path & Generate Action
					ui.Column().Style(s.Gap(6)).Children(func() {
						SectionLabel("保存目录")
						ui.Row().
							Style(s.Padding(7, 12), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).
							Children(func() {
								ui.Text(func() string {
									_ = a.qrStateSig.Get()
									if a.qrSavePath == "" {
										return "未设置保存目录 (仅在界面中预览)"
									}
									return a.qrSavePath
								}).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colText), s.MaxLines(1), s.Grow(1), s.MinWidth(0))

								ui.Button("更改目录").OnClick(func() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Title:     "选择二维码图片保存目录",
											Directory: true,
										})
										if err == nil && len(paths) > 0 {
											a.update(func() {
												a.qrSavePath = paths[0]
											}, a.qrStateSig)
										}
									}()
								})
							})
					})

					ui.Row().Style(s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(func() {
						ui.PrimaryButton("生成二维码").
							Style(s.Width(160), s.Height(34)).
							Disabled(func() bool { return strings.TrimSpace(a.qrEncodeTextSig.Get()) == "" }).
							OnClick(func() {
								a.triggerQrEncode()
							})
					})
				})
			})
		})

		// RIGHT COLUMN: Preview Card (Grow 2)
		ui.Column().Style(s.Grow(2), s.Basis(0)).Children(func() {
			Card("实时预览", IconQRCode, func() {
				ui.Show(func() bool {
					_ = a.qrStateSig.Get()
					return a.qrLastSavedName != ""
				}, func() {
					StatusBadge(func() string {
						_ = a.qrStateSig.Get()
						return strings.ToUpper(a.qrFormat)
					}, BadgeAccent)
				})
			}, func() {
				ui.Dynamic(func() {
					_ = a.qrStateSig.Get()
					ui.Column().
						Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(12), s.Gap(12)).
						Children(func() {
							if a.qrPreviewBitmap != nil {
								// Keep a crisp light quiet zone behind the QR bitmap so
								// dark foreground codes remain cleanly scannable in Dark mode.
								ui.Box().
									Style(s.Padding(10), s.Radius(6), s.Background(s.Hex("#ffffff")), s.BorderWidth(1), s.BorderColor(colBorder)).
									Children(func() {
										ui.Image(a.qrPreviewBitmap).Style(s.Width(188), s.Height(188), s.Radius(4))
									})

								if a.qrLastSavedName != "" && a.qrSavePath != "" {
									ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
										ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
											ui.Icon(IconCheck).Style(s.Width(12), s.Height(12), s.TextColor(colSuccess))
											ui.Text("已保存到本地").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colSuccess))
										})
										ui.Text(filepath.Join(a.qrSavePath, a.qrLastSavedName)).
											Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted), s.MaxLines(2))
									})
								}
							} else {
								ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(40, 16), s.Gap(8)).Children(func() {
									ui.Icon(IconQRCode).Style(s.Width(40), s.Height(40), s.TextColor(colTextMuted))
									ui.Text("输入内容后点击“生成二维码”").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
									ui.Text("支持圆点、圆角、自定义色值、中心 Logo 与 SVG 导出").Style(s.FontSize(11), s.TextColor(colTextMuted))
								})
							}
						})
				})
			})
		})
	})
}

func (a *App) triggerQrDecode(filePath string) {
	gen := a.qrDecodeGen.Add(1)
	a.update(func() {
		a.qrDecodeFile = filePath
		a.qrDecodeThumb = nil
		a.qrIsDecoding = true
		a.qrDecodeText = ""
	}, a.qrStateSig)

	go func() {
		content, err := services.QrDecodeFile(filePath)
		info, _ := services.DecodeImageInfo(filePath)
		if a.qrDecodeGen.Load() != gen {
			return
		}

		applied := false
		a.update(func() {
			if a.qrDecodeGen.Load() != gen {
				return
			}
			applied = true
			a.qrIsDecoding = false
			if info != nil && info.Thumbnail != nil {
				a.qrDecodeThumb = ui.NewBitmap(info.Thumbnail)
			}
			if err != nil {
				a.qrDecodeText = ""
			} else {
				a.qrDecodeText = content
			}
		}, a.qrStateSig)
		if !applied {
			return
		}
		if err != nil {
			a.Toast("二维码识别失败: " + err.Error())
		} else {
			a.Toast("二维码识别成功")
		}
	}()
}

func (a *App) triggerQrEncode() {
	c := ui.Current()
	text := strings.TrimSpace(a.qrEncodeText)
	if text == "" {
		c.Toast("请输入二维码内容")
		return
	}

	size := int(a.qrSize)
	if size <= 0 {
		size = 256
	}

	format := services.QrExportFormat(a.qrFormat)
	if format == "" {
		format = services.QrFormatPNG
	}

	opts := services.QrGenerateOptions{
		Text:     text,
		Style:    services.QrShapeStyle(a.qrStyle),
		Recover:  a.qrRecover,
		Size:     size,
		Format:   format,
		FgColor:  a.qrFgColor,
		LogoPath: a.qrLogoPath,
		SaveDir:  a.qrSavePath,
	}

	res, err := services.QrGenerate(opts)
	if err != nil {
		c.Toast("生成二维码失败: " + err.Error())
		return
	}

	bitmap, err := ui.DecodeBitmap(res.PreviewPNG)
	if err != nil {
		c.Toast("解析二维码预览失败: " + err.Error())
		return
	}

	a.qrPreviewBitmap = bitmap
	a.qrLastSavedName = res.SaveName
	bumpSig(a.qrStateSig)

	if a.qrSavePath != "" && res.SavedPath != "" {
		c.Toast("二维码已成功保存: " + res.SaveName)
	} else {
		c.Toast("二维码生成成功")
	}
}

func (a *App) setQRLogo(filePath string) {
	ext := strings.ToLower(filepath.Ext(filePath))
	validExts := map[string]bool{
		".png":  true,
		".jpg":  true,
		".jpeg": true,
		".webp": true,
		".bmp":  true,
		".gif":  true,
	}
	if !validExts[ext] {
		a.Toast("请选择有效的图片文件 (PNG, JPG, WEBP 等)")
		return
	}

	info, err := services.DecodeImageInfo(filePath)
	if err != nil {
		a.Toast("加载 Logo 失败: " + err.Error())
		return
	}

	a.update(func() {
		a.qrLogoPath = filePath
		if info != nil && info.Thumbnail != nil {
			a.qrLogoThumb = ui.NewBitmap(info.Thumbnail)
		}
		a.qrRecover = 3 // 自动锁定最高容错率 H(30%)
	}, a.qrStateSig)
	a.Toast("Logo 图标已加载")
}
