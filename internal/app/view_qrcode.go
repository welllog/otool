package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/welllog/otool/internal/services"

	"github.com/egoist/mygo"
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

func validHexColor(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 6 {
		s = "#" + s
	}
	if len(s) != 7 || s[0] != '#' {
		return "", false
	}
	for i := 1; i < 7; i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return "", false
		}
	}
	return s, true
}

func (a *App) viewQRCode(c *ui.Context) {
	p := a.palette(c)

	ui.Column(c).Gap(14).Children(func() {
		qrEncodeReset := false
		PageHeader(c, "二维码工具", "本地离线解析与自定义样式二维码生成", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Segmented(c, &a.qrTab, "解析二维码", "生成二维码").
					Label("QR Code Mode")
				if a.qrTab == 0 {
					disabled := a.qrIsDecoding || (a.qrDecodeFile == "" && a.qrDecodeText == "")
					if ui.Button(c, "清空结果").Disabled(disabled).Clicked() {
						a.resetQRDecodeState()
						c.Toast("已清空解析结果")
					}
				} else {
					if ui.Button(c, "重置参数").Clicked() {
						a.resetQREncodeState()
						qrEncodeReset = true
						c.Toast("已重置二维码生成参数")
					}
				}
			})
		})

		if a.qrTab == 0 {
			// ================== DECODE TAB ==================
			ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
				// Left: Upload & Drop Area
				ui.Column(c).Grow(1).Basis(0).Children(func() {
					Card(c, "二维码图片输入", IconUpload, nil, func() {
						dropZone := ui.Column(c).
							Padding(20).
							Radius(6).
							Background(p.SubPanel).
							Border(1, p.Border).
							Center().
							Gap(10).
							Cursor(ui.CursorPointer)

						if files := dropZone.DroppedFiles(); len(files) > 0 {
							a.qrDecodeFile = files[0]
							a.triggerQrDecode(files[0])
						}
						if dropZone.FileDragOver() {
							dropZone.Border(2, p.Accent).Background(p.AccentSoft)
						}

						dropZone.Children(func() {
							ui.Icon(c, IconQRCode).Size(32, 32).TextColor(p.Accent)
							ui.Text(c, "拖拽二维码图片至此，或点击下方选择").FontSize(12).Bold().TextColor(p.Text)
							ui.Text(c, "基于 gozxing 离线引擎，支持倾斜、反色与模糊识别").FontSize(11).TextColor(p.TextMuted)

							if a.qrDecodeFile != "" {
								ui.Row(c).
									Gap(8).
									AlignItems(ui.Center).
									Padding(6, 10).
									Radius(6).
									Background(p.Panel).
									Border(1, p.Border).
									Children(func() {
										if a.qrDecodeThumb != nil {
											ui.Image(c, a.qrDecodeThumb).Size(36, 36).Radius(4)
										}
										ui.Column(c).Gap(2).Children(func() {
											ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
												ui.Icon(c, IconCheck).Size(11, 11).TextColor(p.Success)
												ui.Text(c, "已载入目标").FontSize(10).Bold().TextColor(p.Success)
											})
											ui.Text(c, filepath.Base(a.qrDecodeFile)).
												FontSize(11).
												Font("monospace").
												TextColor(p.Text).
												MaxLines(1)
										})
									})
							}

							ui.Row(c).Padding(4, 0, 0).Children(func() {
								if ui.Button(c, "选择图片文件").Clicked() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Title: "选择二维码图片",
											Filters: []mygo.FileFilter{
												{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "bmp"}},
											},
										})
										if err == nil && len(paths) > 0 {
											a.update(func() {
												a.qrDecodeFile = paths[0]
												a.triggerQrDecode(paths[0])
											})
										}
									}()
								}
							})
						})
					})
				})

				// Right: Decode Result
				ui.Column(c).Grow(1).Basis(0).Children(func() {
					Card(c, "解析内容", IconText, func() {
						if a.qrDecodeText != "" {
							CopyButton(c, a.qrDecodeText)
						}
					}, func() {
						if a.qrIsDecoding {
							ui.Row(c).Center().Padding(36).Gap(8).Children(func() {
								ui.Spinner(c)
								ui.Text(c, "正在解析二维码...").FontSize(12).TextColor(p.AccentText)
							})
						} else {
							ui.TextArea(c, &a.qrDecodeText).
								ReadOnly(true).
								Placeholder("解析出的二维码文本内容将在此显示...").
								Height(160).
								Font("monospace")
						}
					})
				})
			})
		} else {
			// ================== ENCODE TAB ==================
			ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
				// LEFT COLUMN: Controls & Options (Grow 3)
				ui.Column(c).Grow(3).Basis(0).Gap(14).Children(func() {
					Card(c, "生成参数配置", IconQRCode, nil, func() {
						ui.Column(c).Gap(12).Children(func() {
							// 1. Text input
							ui.Column(c).Gap(6).Children(func() {
								SectionLabel(c, "内容文本 / 链接")
								ui.TextArea(c, &a.qrEncodeText).
									Placeholder("在此输入要生成二维码的文本、网址链接或任意字符串...").
									Height(70).
									Font("monospace")
							})

							// 2. Row: Shape Style & Export Format
							ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
								// Visual Style
								ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
									SectionLabel(c, "码点样式")
									ui.Row(c).Gap(5).Wrap().Children(func() {
										for _, opt := range qrStyleOptions {
											o := opt
											if OptionChip(c, o.Name, a.qrStyle == o.Value, false) {
												a.qrStyle = o.Value
											}
										}
									})
								})

								// Export Format
								ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
									SectionLabel(c, "导出格式")
									ui.Row(c).Gap(5).Wrap().Children(func() {
										for _, opt := range qrFormatOptions {
											o := opt
											if OptionChip(c, o.Name, a.qrFormat == o.Value, false) {
												a.qrFormat = o.Value
											}
										}
									})
								})
							})

							// 3. Foreground Theme Color Selector
							ui.Column(c).Gap(6).Children(func() {
								SectionLabel(c, "前景色")
								normFg, fgValid := validHexColor(a.qrFgColor)
								ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
									for _, col := range qrThemeColors {
										cl := col
										isSelected := fgValid && strings.EqualFold(normFg, cl.Hex)
										pill := ui.ButtonBase(c).
											Radius(6).
											Gap(6).
											AlignItems(ui.Center).
											Cursor(ui.CursorPointer)

										switch {
										case isSelected:
											pill.Padding(3, 8).Background(p.AccentSoft).Border(2, p.Accent)
										case pill.Hovered():
											pill.Padding(4, 9).Background(p.SurfaceHover).Border(1, p.BorderStrong)
										default:
											pill.Padding(4, 9).Background(p.SubPanel).Border(1, p.BorderStrong)
										}

										if pill.Clicked() {
											a.qrFgColor = cl.Hex
										}

										pill.Children(func() {
											// White circular ring around the swatch keeps dark QR colors
											// clearly separated from both Light and Dark pill surfaces.
											ui.Box(c).
												Padding(2).
												Radius(9).
												Background(ui.Hex("#ffffff")).
												Border(1, p.BorderStrong).
												Children(func() {
													ui.Box(c).
														Size(12, 12).
														Radius(6).
														Background(ui.Hex(cl.Hex))
												})

											txtColor := p.Text
											if isSelected {
												txtColor = p.AccentText
											}
											ui.Text(c, cl.Name).FontSize(11).Bold().TextColor(txtColor)
										})
									}

									// Custom Hex input with live foreground swatch
									ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
										ui.Text(c, "HEX:").FontSize(11).Font("monospace").TextColor(p.TextMuted)
										previewColor := p.SubPanel
										if fgValid {
											previewColor = ui.Hex(normFg)
										}
										ui.Box(c).
											Padding(2).
											Radius(9).
											Background(ui.Hex("#ffffff")).
											Border(1, p.BorderStrong).
											Children(func() {
												ui.Box(c).
													Size(12, 12).
													Radius(6).
													Background(previewColor)
											})
										hexInput := ui.TextInput(c, &a.qrFgColor).Width(84).Placeholder("#000000").Font("monospace")
										if strings.TrimSpace(a.qrFgColor) != "" && !fgValid {
											hexInput.Border(1, p.Danger).TextColor(p.Danger)
										}
									})
								})
							})

							// 4. Row: Error Correction Level & Center Logo
							ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
								// Error Correction
								ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
									SectionLabel(c, "容错等级")
									hasLogo := a.qrLogoPath != ""
									ui.Row(c).Gap(4).Wrap().Children(func() {
										for _, opt := range qrRecoverOptions {
											o := opt
											selected := a.qrRecover == o.Value
											if hasLogo {
												selected = (o.Value == 3)
											}
											if OptionChip(c, o.Name, selected, hasLogo) {
												a.qrRecover = o.Value
											}
										}
									})
									if hasLogo {
										ui.Row(c).Gap(4).AlignItems(ui.Center).Padding(2, 0, 0).Children(func() {
											ui.Icon(c, IconCheck).Size(11, 11).TextColor(p.Success)
											ui.Text(c, "已自动锁定最高容错 H(30%)").
												FontSize(10).
												TextColor(p.Success)
										})
									}
								})

								// Center Logo
								ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
									SectionLabel(c, "中心 Logo (可选)")
									if a.qrLogoPath == "" {
										btn := ui.ButtonBase(c).
											Padding(7, 12).
											Radius(6).
											Background(p.SubPanel).
											Border(1, p.Border).
											AlignItems(ui.Center).
											Justify(ui.Center).
											Gap(6).
											Cursor(ui.CursorPointer)

										if files := btn.DroppedFiles(); len(files) > 0 {
											a.setQRLogo(files[0])
										}
										if btn.FileDragOver() {
											btn.Border(2, p.Accent).Background(p.AccentSoft)
										} else if btn.Hovered() {
											btn.Border(1, p.BorderStrong).Background(p.SurfaceHover)
										}

										if btn.Clicked() {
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
										}

										btn.Children(func() {
											ui.Icon(c, IconUpload).Size(13, 13).TextColor(p.TextSecondary)
											ui.Text(c, "点击或拖拽 Logo 图片").FontSize(11).TextColor(p.Text)
										})
									} else {
										card := ui.Row(c).
											Padding(5, 10).
											Radius(6).
											Background(p.SubPanel).
											Border(1, p.Border).
											AlignItems(ui.Center).
											Gap(8)

										if files := card.DroppedFiles(); len(files) > 0 {
											a.setQRLogo(files[0])
										}
										if card.FileDragOver() {
											card.Border(2, p.Accent).Background(p.AccentSoft)
										}

										card.Children(func() {
											ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Shrink(1).MinWidth(0).Children(func() {
												if a.qrLogoThumb != nil {
													ui.Image(c, a.qrLogoThumb).Size(22, 22).Radius(4).Shrink(0)
												}
												ui.Text(c, filepath.Base(a.qrLogoPath)).
													FontSize(11).
													Font("monospace").
													TextColor(p.Text).
													MaxLines(1).
													SingleLine().
													Grow(1).
													Shrink(1)
											})

											rmBtn := ui.ButtonBase(c).
												Padding(3, 7).
												Radius(4).
												Background(p.DangerSoft).
												Border(1, p.DangerBorder).
												Cursor(ui.CursorPointer).
												Shrink(0)

											if rmBtn.Hovered() {
												rmBtn.Border(1, p.Danger)
											}
											if rmBtn.Clicked() {
												a.qrLogoPath = ""
												a.qrLogoThumb = nil
											}
											rmBtn.Children(func() {
												ui.Text(c, "移除").FontSize(10).Bold().TextColor(p.Danger)
											})
										})
									}
								})
							})

							// 5. Output Size
							ui.Column(c).Gap(6).Children(func() {
								SectionLabel(c, "输出尺寸")
								ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
									szVal := a.qrSize
									if ui.NumberInput(c, &szVal, 64, 1024, 32).Width(124).Changed() && !qrEncodeReset {
										a.qrSize = szVal
									}

									ui.Text(c, "常用:").FontSize(11).TextColor(p.TextMuted)
									for _, sz := range []float64{256, 512, 1024} {
										s := sz
										if OptionChip(c, fmt.Sprintf("%.0f px", s), a.qrSize == s, false) {
											a.qrSize = s
										}
									}
								})
							})

							// 6. Save Path & Generate Action
							ui.Column(c).Gap(6).Children(func() {
								SectionLabel(c, "保存目录")
								ui.Row(c).
									Padding(7, 12).
									Radius(6).
									Background(p.SubPanel).
									Border(1, p.Border).
									AlignItems(ui.Center).
									Justify(ui.SpaceBetween).
									Gap(8).
									Children(func() {
										displayPath := a.qrSavePath
										if displayPath == "" {
											displayPath = "未设置保存目录 (仅在界面中预览)"
										}
										ui.Text(c, displayPath).FontSize(11).Font("monospace").TextColor(p.Text).MaxLines(1).Grow(1).MinWidth(0)

										if ui.Button(c, "更改目录").Clicked() {
											go func() {
												paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
													Title:     "选择二维码图片保存目录",
													Directory: true,
												})
												if err == nil && len(paths) > 0 {
													a.update(func() {
														a.qrSavePath = paths[0]
													})
												}
											}()
										}
									})
							})

							ui.Row(c).Justify(ui.End).Padding(4, 0, 0).Children(func() {
								btn := ui.PrimaryButton(c, "生成二维码").
									Width(160).
									Height(34).
									Disabled(strings.TrimSpace(a.qrEncodeText) == "")

								if btn.Clicked() {
									a.triggerQrEncode(c)
								}
							})
						})
					})
				})

				// RIGHT COLUMN: Preview Card (Grow 2)
				ui.Column(c).Grow(2).Basis(0).Children(func() {
					Card(c, "实时预览", IconQRCode, func() {
						if a.qrLastSavedName != "" {
							StatusBadge(c, strings.ToUpper(a.qrFormat), BadgeAccent)
						}
					}, func() {
						ui.Column(c).
							Center().
							Padding(12).
							Gap(12).
							Children(func() {
								if a.qrPreviewBitmap != nil {
									// Keep a crisp light quiet zone behind the QR bitmap so
									// dark foreground codes remain cleanly scannable in Dark mode.
									ui.Box(c).
										Padding(10).
										Radius(6).
										Background(ui.Hex("#ffffff")).
										Border(1, p.Border).
										Children(func() {
											ui.Image(c, a.qrPreviewBitmap).Size(188, 188).Radius(4)
										})

									if a.qrLastSavedName != "" && a.qrSavePath != "" {
										ui.Column(c).Center().Gap(4).Children(func() {
											ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
												ui.Icon(c, IconCheck).Size(12, 12).TextColor(p.Success)
												ui.Text(c, "已保存到本地").FontSize(11).Bold().TextColor(p.Success)
											})
											ui.Text(c, filepath.Join(a.qrSavePath, a.qrLastSavedName)).
												FontSize(10).
												Font("monospace").
												TextColor(p.TextMuted).
												MaxLines(2)
										})
									}
								} else {
									ui.Column(c).Center().Padding(40, 16).Gap(8).Children(func() {
										ui.Icon(c, IconQRCode).Size(40, 40).TextColor(p.TextMuted)
										ui.Text(c, "输入内容后点击“生成二维码”").FontSize(12).Bold().TextColor(p.TextSecondary)
										ui.Text(c, "支持圆点、圆角、自定义色值、中心 Logo 与 SVG 导出").FontSize(11).TextColor(p.TextMuted)
									})
								}
							})
					})
				})
			})
		}
	})
}

func (a *App) triggerQrDecode(filePath string) {
	a.update(func() {
		a.qrIsDecoding = true
		a.qrDecodeText = ""
	})

	go func() {
		content, err := services.QrDecodeFile(filePath)
		info, _ := services.DecodeImageInfo(filePath)

		a.update(func() {
			a.qrIsDecoding = false
			if info != nil && info.Thumbnail != nil {
				a.qrDecodeThumb = ui.NewBitmap(info.Thumbnail)
			}
			if err != nil {
				a.qrDecodeText = ""
				a.Toast("二维码识别失败: " + err.Error())
			} else {
				a.qrDecodeText = content
				a.Toast("二维码识别成功")
			}
		})
	}()
}

func (a *App) triggerQrEncode(c *ui.Context) {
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
	})
	a.Toast("Logo 图标已加载")
}
