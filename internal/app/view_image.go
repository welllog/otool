package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/welllog/otool/internal/services"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var resizeModes = []struct {
	Name  string
	Value int
}{
	{Name: "保持原尺寸", Value: services.OpOriginal},
	{Name: "固定宽度缩放", Value: services.OpFixedWidth},
	{Name: "最大宽度缩放", Value: services.OpMaxWidth},
	{Name: "固定宽高裁剪", Value: services.OpFixedWH},
	{Name: "最大宽高缩放", Value: services.OpMaxWH},
	{Name: "固定高度缩放", Value: services.OpFixedHeight},
	{Name: "最大高度缩放", Value: services.OpMaxHeight},
	{Name: "按百分比缩放", Value: services.OpPercentage},
	{Name: "自定义裁剪", Value: services.OpCustomCrop},
}

var imageEncoders = []string{"png", "jpg", "webp", "gif", "avif", "bmp", "tiff", "heic", "jxl", "ico", "icns"}

// imageFormatIntros 为每种目标格式提供一段简要说明，随所选格式展示，
// 帮助使用者在不了解编码器生态的情况下做出选择。现代格式突出其在
// 当前格式系列中的优势（压缩率 / 特性 / 兼容性），数据来源为官方研究
// 与本工具实测。
var imageFormatIntros = map[string]string{
	"png":  "无损格式，完整保留透明通道。适合截图、图表、设计稿等需要无损或透明的场景；体积通常明显大于有损格式。",
	"jpg":  "兼容性最好的照片格式：所有设备与软件均可打开，不支持透明。质量 95 接近原始观感，是本工具全格式的画质基准档。",
	"webp": "现代网页通用格式：官方研究同画质较 JPG 小约 25–35%，且支持透明与动画，主流浏览器全面支持——网页图片首选。",
	"gif":  "最多 256 色的调色板格式，支持动图。适合表情包与简单动画；照片类内容色彩损失明显、体积偏大。GIF 转 GIF 保留动画并支持抽帧。",
	"avif": "最新一代网页格式（AV1 编码）：同画质体积约为 JPG 的一半并支持透明，Chrome 85+ / Firefox 93+ / Safari 16.4+ 均已支持。编码明显慢于其它格式，批量大图请耐心等待。",
	"bmp":  "无压缩位图：零解码依赖、兼容老旧软件，但体积巨大，仅在目标软件不支持其它格式时选用。",
	"tiff": "无损并支持高色深，印刷、扫描、出版行业通用格式；浏览器不支持，不适合网页场景。",
	"heic": "iPhone 默认拍照格式：实测与 JPG 95 同画质时体积约减半，支持透明与无损。Apple 生态原生支持，Windows 通常需安装 HEVC 扩展——适合相册瘦身与苹果生态归档。",
	"jxl":  "JPEG 官方后继格式：较 JPG 小 30–50%，有损、真无损、透明、动画一体支持。新版 Chrome / Firefox / Safari 已默认支持，旧版浏览器无法打开——适合高质量归档与新版网页。",
	"ico":  "Windows 图标 / 网站 favicon 容器：自动写入 16–256 全部标准尺寸（不超过原图边长），非正方形原图将居中裁剪为正方形。",
	"icns": "macOS 应用图标容器：自动写入 16–1024 全尺寸槽位（不超过原图边长），非正方形原图将居中裁剪；建议使用 1024×1024 正方形原图。",
}

var pngCompressOptions = []struct {
	Name  string
	Value int
}{
	{Name: "默认级别", Value: 0},
	{Name: "不压缩", Value: -1},
	{Name: "速度优先", Value: -2},
	{Name: "压缩优先", Value: -3},
}

var gifDropOptions = []struct {
	Name  string
	Value int
}{
	{Name: "不处理", Value: 0},
	{Name: "抽取 1/2", Value: 2},
	{Name: "抽取 1/3", Value: 3},
	{Name: "抽取 1/4", Value: 4},
	{Name: "抽取 1/5", Value: 5},
	{Name: "抽取 1/6", Value: 6},
	{Name: "抽取 1/7", Value: 7},
	{Name: "抽取 1/8", Value: 8},
}

var avifEncoderOptions = []struct {
	Name  string
	Value string
}{
	{Name: "自动 (推荐)", Value: "auto"},
	{Name: "快速 (gav1d)", Value: "gav1d"},
	{Name: "高质量 (libavif)", Value: "libavif"},
}

func (a *App) viewImage(c *ui.Context) {
	ui.Column(c).Gap(14).Children(func() {
		PageHeader(c, "图片处理", "缩放、可视化裁剪、现代格式转换与文件夹全量批处理", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Segmented(c, &a.imgTab, "精细处理与裁剪", "文件夹批处理")
				busy := (a.imgTab == 0 && a.imgIsProcessing) || (a.imgTab == 1 && a.folderIsProcessing)
				if ui.Button(c, "重置本页").Disabled(busy).Clicked() {
					if a.imgTab == 0 {
						a.resetImageFineState()
						c.Toast("已重置精细处理状态与参数")
					} else {
						a.resetImageFolderState()
						c.Toast("已重置文件夹批处理状态与参数")
					}
				}
			})
		})

		if a.imgTab == 0 {
			a.viewImageFine(c)
		} else {
			a.viewImageFolder(c)
		}
	})
}

func (a *App) viewImageFine(c *ui.Context) {
	p := a.palette(c)

	ui.Column(c).Gap(14).Children(func() {
		// 1. Image Files Section
		Card(c, fmt.Sprintf("待处理图片列表 (%d 张)", len(a.imgFiles)), IconImage, func() {
			if len(a.imgFiles) > 0 {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, "清空列表").Disabled(a.imgIsProcessing).Clicked() {
						a.imgListGen.Add(1)
						a.imgFiles = nil
						a.imgInfos = nil
						a.imgThumbs = nil
						a.resetCropSelection()
						c.Toast("已清空图片列表")
					}
				})
			}
		}, func() {
			// Drop zone & file selector
			dropZone := ui.Row(c).
				Padding(12, 14).
				Radius(6).
				Background(p.SubPanel).
				Border(1, p.Border).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween)

			if !a.imgIsProcessing {
				if dropped := dropZone.DroppedFiles(); len(dropped) > 0 {
					a.addImages(dropped)
				}
				if dropZone.FileDragOver() {
					dropZone.Border(2, p.Accent).Background(p.AccentSoft)
				}
			}

			dropZone.Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "支持拖拽单张或多张图片至此处添加").FontSize(12).Bold().TextColor(p.Text)
					ui.Text(c, "JPG · PNG · GIF · BMP · TIFF · WEBP · AVIF · HEIC · JXL · ICO · ICNS").FontSize(10).Font("monospace").TextColor(p.TextMuted)
				})

				if ui.Button(c, "添加图片文件").Disabled(a.imgIsProcessing).Clicked() {
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Title:    "选择图片文件",
							Multiple: true,
							Filters: []mygo.FileFilter{
								{Name: "图片文件", Extensions: []string{"jpg", "jpeg", "png", "gif", "bmp", "tiff", "tif", "webp", "avif", "heic", "heif", "jxl", "ico", "icns"}},
							},
						})
						if err == nil && len(paths) > 0 {
							a.addImages(paths)
						}
					}()
				}
			})

			// Render thumbnail list
			if len(a.imgInfos) > 0 {
				ui.Column(c).Padding(4, 0, 0).Gap(6).Children(func() {
					for idx, info := range a.imgInfos {
						i := idx
						item := info
						ui.Row(c).
							Padding(8, 12).
							Radius(6).
							Background(p.SubPanel).
							Border(1, p.Border).
							AlignItems(ui.Center).
							Justify(ui.SpaceBetween).
							Children(func() {
								// Left: Thumbnail + info
								ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
									if i < len(a.imgThumbs) && a.imgThumbs[i] != nil {
										ui.Image(c, a.imgThumbs[i]).Size(40, 40).Radius(4)
									}
									ui.Column(c).Gap(3).Children(func() {
										ui.Text(c, item.Name).FontSize(12).Bold().TextColor(p.Text).MaxLines(1)
										ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
											PillBadge(c, item.Format)
											ui.Textf(c, "%d × %d", item.Width, item.Height).FontSize(11).Font("monospace").TextColor(p.TextMuted)
											ui.Text(c, item.Size).FontSize(11).Font("monospace").TextColor(p.TextMuted)
											if item.Frames > 1 {
												StatusBadge(c, fmt.Sprintf("%d 帧动图", item.Frames), BadgeAccent)
											}
										})
									})
								})

								// Right: Delete button
								if ui.Button(c, "移除").Disabled(a.imgIsProcessing).Clicked() {
									a.removeImage(i)
								}
							})
					}
				})
			}
		})

		// 2. Options Grid: Resize & Parameters
		ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
			// Resize Card
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				sizeReset := false
				Card(c, "尺寸调整", nil, func() {
					if len(a.imgInfos) > 0 {
						if ui.Button(c, "重置原图尺寸").Disabled(a.imgIsProcessing).Clicked() {
							a.imgOpts.Width = a.imgInfos[0].Width
							a.imgOpts.Height = a.imgInfos[0].Height
							a.imgOpts.Percent = 100
							a.resetCropSelection()
							a.imgOpts.CropWidth = a.imgInfos[0].Width
							a.imgOpts.CropHeight = a.imgInfos[0].Height
							sizeReset = true
							c.Toast("已重置尺寸参数")
						}
					}
				}, func() {
					ui.Column(c).Gap(12).Children(func() {
						SectionLabel(c, "缩放与裁剪模式")
						ui.Row(c).Gap(6).Wrap().Children(func() {
							for _, m := range resizeModes {
								mode := m
								if OptionChip(c, mode.Name, a.imgOpts.Op == mode.Value, false) {
									a.imgOpts.Op = mode.Value
								}
							}
						})

						// Conditional Inputs based on Op
						if a.imgOpts.Op == services.OpFixedWidth || a.imgOpts.Op == services.OpMaxWidth ||
							a.imgOpts.Op == services.OpFixedWH || a.imgOpts.Op == services.OpMaxWH {
							ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "宽度 (PX)").FontSize(12).Bold().TextColor(p.TextSecondary)
								wVal := float64(a.imgOpts.Width)
								if ui.NumberInput(c, &wVal, 1, 10000, 10).Changed() && !sizeReset {
									a.imgOpts.Width = int(wVal)
								}
							})
						}

						if a.imgOpts.Op == services.OpFixedHeight || a.imgOpts.Op == services.OpMaxHeight ||
							a.imgOpts.Op == services.OpFixedWH || a.imgOpts.Op == services.OpMaxWH {
							ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "高度 (PX)").FontSize(12).Bold().TextColor(p.TextSecondary)
								hVal := float64(a.imgOpts.Height)
								if ui.NumberInput(c, &hVal, 1, 10000, 10).Changed() && !sizeReset {
									a.imgOpts.Height = int(hVal)
								}
							})
						}

						if a.imgOpts.Op == services.OpPercentage {
							ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "比例 (%)").FontSize(12).Bold().TextColor(p.TextSecondary)
								pVal := float64(a.imgOpts.Percent)
								if ui.NumberInput(c, &pVal, 1, 500, 5).Changed() && !sizeReset {
									a.imgOpts.Percent = int(pVal)
								}
								ui.Textf(c, "%d%%", a.imgOpts.Percent).FontSize(12).Font("monospace").TextColor(p.AccentText)
							})
						}

						if a.imgOpts.Op == services.OpCustomCrop {
							ui.Column(c).Gap(10).Children(func() {
								cropCleared := false
								// Visual Crop Selection Trigger
								ui.Row(c).
									Padding(10, 12).
									Radius(6).
									Background(p.SubPanel).
									Border(1, p.Border).
									AlignItems(ui.Center).
									Justify(ui.SpaceBetween).
									Gap(8).
									Wrap().
									Children(func() {
										ui.Column(c).Gap(3).Grow(1).MinWidth(160).Children(func() {
											ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
												ui.Icon(c, IconImage).Size(13, 13).TextColor(p.AccentText)
												ui.Text(c, "自由选区状态").FontSize(11).Bold().TextColor(p.Text)
											})
											if a.imgOpts.CropWidth > 0 && a.imgOpts.CropHeight > 0 {
												ui.Textf(c, "%d × %d px (起点 %d, %d)", a.imgOpts.CropWidth, a.imgOpts.CropHeight, a.imgOpts.CropX, a.imgOpts.CropY).
													FontSize(11).
													Bold().
													Font("monospace").
													TextColor(p.Success).
													Wrap()
											} else {
												ui.Text(c, "尚未设定裁剪选区，点击按钮框选").
													FontSize(11).
													TextColor(p.TextMuted).
													Wrap()
											}
										})

										ui.Row(c).Gap(6).Wrap().Children(func() {
											if a.imgOpts.CropWidth > 0 && a.imgOpts.CropHeight > 0 {
												if ui.Button(c, "清除选区").Disabled(a.imgIsProcessing).Clicked() {
													a.resetCropSelection()
													cropCleared = true
													c.Toast("已清除选区")
												}
											}
											if ui.PrimaryButton(c, "可视化裁剪选区").Disabled(a.imgIsProcessing).Clicked() {
												a.openCropModal(c)
											}
										})
									})

								// Coordinate fine-tuning inputs (2x2 wrapping grid to prevent overflow)
								ui.Text(c, "像素坐标微调").FontSize(11).TextColor(p.TextMuted)
								ui.Column(c).Gap(8).Children(func() {
									ignoreCropEdit := cropCleared || sizeReset
									ui.Row(c).Gap(10).Wrap().Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Basis(165).Children(func() {
											ui.Text(c, "X").Width(14).FontSize(11).Font("monospace").TextColor(p.TextMuted)
											xVal := float64(a.imgOpts.CropX)
											if ui.NumberInput(c, &xVal, 0, 10000, 1).Changed() && !ignoreCropEdit {
												a.imgOpts.CropX = int(xVal)
											}
										})
										ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Basis(165).Children(func() {
											ui.Text(c, "Y").Width(14).FontSize(11).Font("monospace").TextColor(p.TextMuted)
											yVal := float64(a.imgOpts.CropY)
											if ui.NumberInput(c, &yVal, 0, 10000, 1).Changed() && !ignoreCropEdit {
												a.imgOpts.CropY = int(yVal)
											}
										})
									})
									ui.Row(c).Gap(10).Wrap().Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Basis(165).Children(func() {
											ui.Text(c, "W").Width(14).FontSize(11).Font("monospace").TextColor(p.TextMuted)
											cwVal := float64(a.imgOpts.CropWidth)
											if ui.NumberInput(c, &cwVal, 0, 10000, 10).Changed() && !ignoreCropEdit {
												a.imgOpts.CropWidth = int(cwVal)
											}
										})
										ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Basis(165).Children(func() {
											ui.Text(c, "H").Width(14).FontSize(11).Font("monospace").TextColor(p.TextMuted)
											chVal := float64(a.imgOpts.CropHeight)
											if ui.NumberInput(c, &chVal, 0, 10000, 10).Changed() && !ignoreCropEdit {
												a.imgOpts.CropHeight = int(chVal)
											}
										})
									})
								})
							})
						}
					})
				})
			})

			// Encoder Configuration Card
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				a.renderEncoderSettingsCard(c)
			})
		})

		// 3. Output Folder & Execution Card
		Card(c, "保存与执行", nil, nil, func() {
			ui.Column(c).Gap(12).Children(func() {
				// Output Folder
				ui.Row(c).
					Padding(10, 12).
					Radius(6).
					Background(p.SubPanel).
					Border(1, p.Border).
					AlignItems(ui.Center).
					Justify(ui.SpaceBetween).
					Children(func() {
						displayPath := a.imgOutPath
						if displayPath == "" {
							displayPath = "未设置保存目录 (请选择)"
						}
						ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, "转换后图片保存目录").FontSize(11).TextColor(p.TextMuted)
							ui.Text(c, displayPath).FontSize(11).Bold().Font("monospace").TextColor(p.Text).MaxLines(1)
						})

						if ui.Button(c, "更改保存目录").Disabled(a.imgIsProcessing).Clicked() {
							go func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Title:     "选择转换后图片保存目录",
									Directory: true,
								})
								if err == nil && len(paths) > 0 {
									a.update(func() {
										a.imgOutPath = paths[0]
									})
								}
							}()
						}
					})

				// Progress bar if processing
				if a.imgShowProgress {
					ui.Column(c).Gap(6).Children(func() {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Spinner(c)
								ui.Textf(c, "正在处理: %s", a.imgCurFile).FontSize(11).Font("monospace").TextColor(p.AccentText)
							})
							ui.Textf(c, "%d / %d (%d%%)", a.imgDoneCount, len(a.imgFiles), a.imgProgress).
								FontSize(11).
								Bold().
								Font("monospace").
								TextColor(p.AccentText)
						})
						ui.Progress(c, float64(a.imgProgress)/100.0)
					})
				}

				// Execute Action Button
				ui.Row(c).Justify(ui.End).Padding(4, 0, 0).Children(func() {
					btn := ui.PrimaryButton(c, fmt.Sprintf("开始批量转换 (%d 张图片)", len(a.imgFiles))).
						Width(200).
						Height(36).
						Disabled(a.imgIsProcessing || len(a.imgFiles) == 0 || a.imgOutPath == "")

					if btn.Clicked() {
						a.startBatchTransform(c)
					}
				})
			})
		})

		// 4. Render Crop Modal if open
		a.renderCropModal(c)
	})
}

func (a *App) addImages(paths []string) {
	seen := make(map[string]struct{}, len(paths))
	unique := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		unique = append(unique, p)
	}

	gen := a.imgListGen.Load()

	go func() {
		for _, p := range unique {
			info, err := services.DecodeImageInfo(p)
			if err != nil {
				continue
			}
			path := p
			a.update(func() {
				if a.imgListGen.Load() != gen || slices.Contains(a.imgFiles, path) {
					return
				}
				a.imgFiles = append(a.imgFiles, path)
				a.imgInfos = append(a.imgInfos, info)
				if info.Thumbnail != nil {
					a.imgThumbs = append(a.imgThumbs, ui.NewBitmap(info.Thumbnail))
				} else {
					a.imgThumbs = append(a.imgThumbs, nil)
				}
				if len(a.imgFiles) == 1 {
					a.imgOpts.Width = info.Width
					a.imgOpts.Height = info.Height
					a.resetCropSelection()
					a.imgOpts.CropWidth = info.Width
					a.imgOpts.CropHeight = info.Height
				}
			})
		}
	}()
}

func (a *App) removeImage(index int) {
	if index >= 0 && index < len(a.imgFiles) {
		a.imgFiles = append(a.imgFiles[:index], a.imgFiles[index+1:]...)
		a.imgInfos = append(a.imgInfos[:index], a.imgInfos[index+1:]...)
		a.imgThumbs = append(a.imgThumbs[:index], a.imgThumbs[index+1:]...)
		if len(a.imgFiles) == 0 {
			a.resetCropSelection()
		} else if index == 0 && len(a.imgInfos) > 0 {
			a.imgOpts.Width = a.imgInfos[0].Width
			a.imgOpts.Height = a.imgInfos[0].Height
			a.resetCropSelection()
			a.imgOpts.CropWidth = a.imgInfos[0].Width
			a.imgOpts.CropHeight = a.imgInfos[0].Height
		}
	}
}

func (a *App) startBatchTransform(c *ui.Context) {
	if len(a.imgFiles) == 0 {
		c.Toast("请先添加图片文件")
		return
	}
	if a.imgOutPath == "" {
		c.Toast("请选择转换保存目录")
		return
	}

	a.imgIsProcessing = true
	a.imgShowProgress = true
	a.imgProgress = 0
	a.imgDoneCount = 0

	files := slices.Clone(a.imgFiles)
	opts := a.imgOpts
	opts.OutPath = a.imgOutPath

	go func() {
		success, fail := services.BatchTransform(files, opts, func(done, total int, current string) {
			pct := done * 100 / total
			a.update(func() {
				a.imgProgress = pct
				a.imgDoneCount = done
				a.imgCurFile = current
			})
		})

		a.update(func() {
			a.imgIsProcessing = false
			a.imgShowProgress = false
			msg := fmt.Sprintf("批量转换完成: 成功 %d, 失败 %d", success, fail)
			a.Toast(msg)
		})
	}()
}

func (a *App) renderEncoderSettingsCard(c *ui.Context) {
	p := a.palette(c)
	busy := (a.imgTab == 0 && a.imgIsProcessing) || (a.imgTab == 1 && a.folderIsProcessing)
	Card(c, "格式与编码参数", nil, func() {
		if ui.Button(c, "恢复默认参数").Disabled(busy).Clicked() {
			a.resetImageEncoderOpts()
			c.Toast("已恢复默认编码参数")
		}
	}, func() {
		ui.Column(c).Gap(12).Children(func() {
			SectionLabel(c, "目标保存格式")
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, enc := range imageEncoders {
					e := enc
					if OptionChip(c, strings.ToUpper(e), a.imgOpts.Encoder == e, false) {
						a.imgOpts.Encoder = e
					}
				}
			})

			// 当前所选格式的简要说明
			introKey := strings.ToLower(a.imgOpts.Encoder)
			switch introKey {
			case "jpeg":
				introKey = "jpg"
			case "tif":
				introKey = "tiff"
			}
			if intro, ok := imageFormatIntros[introKey]; ok {
				introBox := ui.Row(c).Gap(8).AlignItems(ui.Start).Padding(8, 10).Radius(6).Background(p.SubPanel).Border(1, p.Border)
				introBox.Children(func() {
					ui.Icon(c, IconInfo).Size(13, 13).TextColor(p.AccentText)
					ui.Column(c).Grow(1).Children(func() {
						ui.Text(c, intro).FontSize(11).TextColor(p.TextSecondary).Wrap()
					})
				})
			}

			// Detailed options per format
			switch a.imgOpts.Encoder {
			case "jpg", "jpeg":
				ui.Column(c).Gap(8).Children(func() {
					SectionLabel(c, fmt.Sprintf("JPEG 压缩质量: %d", a.imgOpts.JpgQuality))
					qVal := float64(a.imgOpts.JpgQuality)
					if ui.Slider(c, &qVal, 1, 100).Changed() {
						a.imgOpts.JpgQuality = int(qVal)
					}
					ui.Text(c, "质量 95 ≈ 存档级（自动启用全色采样）；85–90 为体积/画质平衡档。").FontSize(11).TextColor(p.TextMuted)
				})

			case "png":
				ui.Column(c).Gap(8).Children(func() {
					SectionLabel(c, "PNG 压缩策略")
					ui.Text(c, "无损格式：压缩策略只影响速度与体积，不影响画质。").FontSize(11).TextColor(p.TextMuted)
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, pc := range pngCompressOptions {
							opt := pc
							if OptionChip(c, opt.Name, a.imgOpts.PngCompression == opt.Value, false) {
								a.imgOpts.PngCompression = opt.Value
							}
						}
					})
				})

			case "webp":
				ui.Column(c).Gap(10).Children(func() {
					SectionLabel(c, fmt.Sprintf("WebP 质量: %d", a.imgOpts.WebpQuality))
					qVal := float64(a.imgOpts.WebpQuality)
					if ui.Slider(c, &qVal, 1, 100).Changed() {
						a.imgOpts.WebpQuality = int(qVal)
					}
					ui.Checkbox(c, &a.imgOpts.WebpLossless, "无损压缩 (Lossless)")
					ui.Text(c, "质量 90 ≈ JPG 95 同档画质、体积更小；无损模式适合截图与图标。").FontSize(11).TextColor(p.TextMuted)
				})

			case "gif":
				ui.Column(c).Gap(10).Children(func() {
					SectionLabel(c, fmt.Sprintf("色彩数量: %d", a.imgOpts.GifNumColors))
					cVal := float64(a.imgOpts.GifNumColors)
					if ui.Slider(c, &cVal, 2, 256).Changed() {
						a.imgOpts.GifNumColors = int(cVal)
					}
					ui.Text(c, "256 为 GIF 调色板上限；抽帧可缩小动图体积。").FontSize(11).TextColor(p.TextMuted)

					SectionLabel(c, "抽帧处理")
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, gd := range gifDropOptions {
							g := gd
							if OptionChip(c, g.Name, a.imgOpts.GifDropRate == g.Value, false) {
								a.imgOpts.GifDropRate = g.Value
							}
						}
					})
					ui.Checkbox(c, &a.imgOpts.GifDrawOnBefore, "在前一帧上绘制")
				})

			case "avif":
				ui.Column(c).Gap(10).Children(func() {
					SectionLabel(c, fmt.Sprintf("AVIF 图像质量: %d", a.imgOpts.AvifQuality))
					qVal := float64(a.imgOpts.AvifQuality)
					if ui.Slider(c, &qVal, 1, 100).Changed() {
						a.imgOpts.AvifQuality = int(qVal)
					}

					SectionLabel(c, fmt.Sprintf("Alpha 质量: %d", a.imgOpts.AvifQualityAlpha))
					aqVal := float64(a.imgOpts.AvifQualityAlpha)
					if ui.Slider(c, &aqVal, 1, 100).Changed() {
						a.imgOpts.AvifQualityAlpha = int(aqVal)
					}

					SectionLabel(c, fmt.Sprintf("编码速度: %d (0 最高质量, 10 最快)", a.imgOpts.AvifSpeed))
					spVal := float64(a.imgOpts.AvifSpeed)
					if ui.Slider(c, &spVal, 0, 10).Changed() {
						a.imgOpts.AvifSpeed = int(spVal)
					}

					SectionLabel(c, "编码器核心")
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, ae := range avifEncoderOptions {
							enc := ae
							if OptionChip(c, enc.Name, a.imgOpts.AvifEncoder == enc.Value, false) {
								a.imgOpts.AvifEncoder = enc.Value
							}
						}
					})
					ui.Text(c, "质量 60 为 libavif 官方默认档；速度 10 最快，调低仅省约 5% 体积但慢数倍，批处理建议保持 10。").FontSize(11).TextColor(p.TextMuted)
				})

			case "heic":
				ui.Column(c).Gap(10).Children(func() {
					SectionLabel(c, fmt.Sprintf("HEIC 图像质量: %d", a.imgOpts.HeicQuality))
					hqVal := float64(a.imgOpts.HeicQuality)
					if ui.Slider(c, &hqVal, 1, 100).Changed() {
						a.imgOpts.HeicQuality = int(hqVal)
					}
					ui.Checkbox(c, &a.imgOpts.HeicLossless, "无损压缩 (Lossless)")
					ui.Text(c, "质量 60 ≈ JPG 95 同档画质、体积约减半。").FontSize(11).TextColor(p.TextMuted)
				})

			case "jxl":
				ui.Column(c).Gap(10).Children(func() {
					SectionLabel(c, fmt.Sprintf("JPEG XL 图像质量: %d", a.imgOpts.JxlQuality))
					jqVal := float64(a.imgOpts.JxlQuality)
					if ui.Slider(c, &jqVal, 1, 100).Changed() {
						a.imgOpts.JxlQuality = int(jqVal)
					}
					ui.Checkbox(c, &a.imgOpts.JxlLossless, "无损压缩 (Lossless)")
					ui.Text(c, "质量 90 为官方「视觉无损」默认档；无损模式完全还原像素。").FontSize(11).TextColor(p.TextMuted)
				})

			case "ico", "icns":
				ui.Row(c).Padding(8, 0).Center().Children(func() {
					ui.Text(c, "图标条目尺寸自动生成，无需额外配置参数。").
						FontSize(11).
						TextColor(p.TextMuted)
				})

			default:
				ui.Row(c).Padding(10).Center().Children(func() {
					ui.Text(c, "此格式采用标准压缩算法，无需额外配置参数。").
						FontSize(11).
						TextColor(p.TextMuted)
				})
			}
		})
	})
}

func (a *App) viewImageFolder(c *ui.Context) {
	p := a.palette(c)

	ui.Column(c).Gap(14).Children(func() {
		// 1. Source Folder & Save Destination Card
		Card(c, "文件夹与存储策略", IconFolder, nil, func() {
			ui.Column(c).Gap(12).Children(func() {
				// 源文件夹拖拽与选择
				srcDropZone := ui.Row(c).
					Padding(12, 14).
					Radius(6).
					Background(p.SubPanel).
					Border(1, p.Border).
					AlignItems(ui.Center).
					Justify(ui.SpaceBetween)

				if !a.folderIsProcessing {
					if dropped := srcDropZone.DroppedFiles(); len(dropped) > 0 {
						path := dropped[0]
						if fi, err := os.Stat(path); err == nil {
							if fi.IsDir() {
								a.setFolderSrc(path)
							} else {
								a.setFolderSrc(filepath.Dir(path))
							}
						}
					}
					if srcDropZone.FileDragOver() {
						srcDropZone.Border(2, p.Accent).Background(p.AccentSoft)
					}
				}

				srcDropZone.Children(func() {
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, "源文件夹 (支持拖拽文件夹至此处)").FontSize(12).Bold().TextColor(p.Text)
						srcDisplay := a.folderSrcPath
						if srcDisplay == "" {
							srcDisplay = "尚未选择文件夹 (请点击右侧选择或拖入)"
						}
						col := p.TextMuted
						if a.folderSrcPath != "" {
							col = p.AccentText
						}
						ui.Text(c, srcDisplay).FontSize(11).Font("monospace").TextColor(col).MaxLines(1)
					})

					if ui.Button(c, "选择源文件夹").Disabled(a.folderIsProcessing).Clicked() {
						go func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Title:     "选择待转换图片所在的源文件夹",
								Directory: true,
							})
							if err == nil && len(paths) > 0 {
								a.update(func() {
									a.setFolderSrc(paths[0])
								})
							}
						}()
					}
				})

				// 存储模式切换：另存到新目录 vs 直接替换原文件
				SectionLabel(c, "输出目标与存储模式")
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if OptionChip(c, "另存至指定新目录 (推荐)", !a.folderReplaceOrig, a.folderIsProcessing) {
						a.folderReplaceOrig = false
					}
					if OptionChipDanger(c, "直接替换原文件 (原图将被删除/覆盖)", a.folderReplaceOrig, a.folderIsProcessing) {
						a.folderReplaceOrig = true
					}
				})

				// 针对模式展开的配置项
				if !a.folderReplaceOrig {
					// 另存模式下的目标目录和保持目录树
					ui.Row(c).
						Padding(10, 12).
						Radius(6).
						Background(p.SubPanel).
						Border(1, p.Border).
						AlignItems(ui.Center).
						Justify(ui.SpaceBetween).
						Children(func() {
							displayOut := a.folderOutPath
							if displayOut == "" {
								if a.folderSrcPath != "" {
									displayOut = a.folderSrcPath + "_converted"
								} else {
									displayOut = "默认存至: 原目录同级 [原文件夹名]_converted"
								}
							}
							ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, "转换后图片保存目录").FontSize(11).TextColor(p.TextMuted)
									if a.folderSrcPath != "" && !a.folderOutCustom {
										PillBadge(c, "默认原目录旁")
									}
								})
								ui.Text(c, displayOut).FontSize(11).Bold().Font("monospace").TextColor(p.Text).MaxLines(1)
							})

							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								if a.folderOutCustom && a.folderSrcPath != "" {
									if ui.Button(c, "恢复默认").Disabled(a.folderIsProcessing).Clicked() {
										a.folderOutPath = a.folderSrcPath + "_converted"
										a.folderOutCustom = false
									}
								}

								if ui.Button(c, "更改保存目录").Disabled(a.folderIsProcessing).Clicked() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Title:     "选择全量图片保存目录",
											Directory: true,
										})
										if err == nil && len(paths) > 0 {
											a.update(func() {
												a.folderOutPath = paths[0]
												a.folderOutCustom = true
											})
										}
									}()
								}
							})
						})

					ui.Checkbox(c, &a.folderKeepTree, "保持原有的子目录层级结构 (镜像目录树)")
				} else {
					// 替换模式下的警告提示
					AlertBanner(c, BadgeDanger, "高风险提示：直接替换原文件模式", "1. 与目标格式同名的文件将被直接覆盖写入。\n2. 格式变更的旧文件（如原 PNG 转 WebP 成功后）原文件将被永久删除。\n3. 此操作不可撤销，请务必确认重要原图已做好备份。", nil)
				}
			})
		})

		// 2. Filter & Skip Strategy Card
		Card(c, "遍历与过滤规则", nil, nil, func() {
			ui.Column(c).Gap(8).Children(func() {
				ui.Row(c).Gap(20).Wrap().Children(func() {
					ui.Checkbox(c, &a.folderRecursive, "递归遍历所有子文件夹 (深度扫描)")
					ui.Checkbox(c, &a.folderSkipSame, "跳过同格式文件的重新压缩 (另存时直接复制，替换时跳过)")
				})
				ui.Text(c, "开启后：另存新目录时对同格式图片直接快速复制（零画质损失）；替换模式下则完全跳过。").
					FontSize(11).
					TextColor(p.TextMuted)
				ui.Text(c, "遇到不受支持的文件格式或损坏图片时自动跳过，不会中断整体任务。").
					FontSize(11).
					TextColor(p.TextMuted)
			})
		})

		// 3. Encoder Configuration Card (复用)
		a.renderEncoderSettingsCard(c)

		// 4. Execution & Progress Card
		Card(c, "执行全量转换", nil, nil, func() {
			ui.Column(c).Gap(12).Children(func() {
				// 进度条与状态展示
				if a.folderShowProgress {
					ui.Column(c).Gap(6).Children(func() {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								if a.folderIsProcessing {
									ui.Spinner(c)
								}
								ui.Textf(c, "当前状态: %s", a.folderCurFile).FontSize(11).Font("monospace").TextColor(p.AccentText)
							})
							ui.Textf(c, "%d / %d (%d%%)", a.folderDoneCount, a.folderTotalCount, a.folderProgress).
								FontSize(11).
								Bold().
								Font("monospace").
								TextColor(p.AccentText)
						})
						ui.Progress(c, float64(a.folderProgress)/100.0)

						// 统计数量徽标
						ui.Row(c).Gap(8).Padding(4, 0, 0).Wrap().Children(func() {
							StatusBadge(c, fmt.Sprintf("成功 %d", a.folderSuccessCount), BadgeSuccess)
							if a.folderCopiedCount > 0 {
								StatusBadge(c, fmt.Sprintf("直通复制 %d", a.folderCopiedCount), BadgeAccent)
							}
							if a.folderSkippedCount > 0 {
								StatusBadge(c, fmt.Sprintf("跳过 %d", a.folderSkippedCount), BadgeNeutral)
							}
							StatusBadge(c, fmt.Sprintf("失败 %d", a.folderFailCount), BadgeDanger)
						})
					})
				}

				// 开始按钮
				ui.Row(c).Justify(ui.End).Padding(4, 0, 0).Children(func() {
					disabled := a.folderIsProcessing || a.folderSrcPath == ""
					if a.folderReplaceOrig {
						if DangerActionButton(c, "开始全量替换原文件", 200, 36, disabled) {
							a.folderConfirmModal = true
						}
					} else {
						btn := ui.PrimaryButton(c, "开始全量批量转换").
							Width(200).
							Height(36).
							Disabled(disabled)
						if btn.Clicked() {
							a.startFolderBatchTransform(c)
						}
					}
				})
			})
		})

		// 5. 危险操作确认弹窗
		a.renderFolderConfirmModal(c)
	})
}

func (a *App) renderFolderConfirmModal(c *ui.Context) {
	if !a.folderConfirmModal {
		return
	}
	p := a.palette(c)

	ui.Modal(c, &a.folderConfirmModal, func() {
		ModalShell(c, 440, func() {
			// 头部
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconWarn).Size(18, 18).TextColor(p.Danger)
				ui.Text(c, "全量替换原文件确认").FontSize(15).Bold().TextColor(p.Danger)
			})

			// 提示正文
			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, "您即将以「直接替换原文件」模式批量转换以下目录中的所有图片：").
					FontSize(12).
					TextColor(p.Text).
					Wrap()
				ui.Text(c, a.folderSrcPath).
					FontSize(11).
					Bold().
					Font("monospace").
					TextColor(p.AccentText).
					MaxLines(2)
				ui.Text(c, "重要须知：\n1. 与目标格式扩展名相同的文件将被直接覆盖写入。\n2. 格式变更的旧文件（如原 PNG 转为 WebP 成功后）将被永久删除。\n3. 此操作不可撤销，请务必确认重要数据已做好备份。").
					FontSize(11).
					TextColor(p.TextMuted).
					Wrap()
			})

			// 底部按钮
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.folderConfirmModal = false
				}
				if DangerButton(c, "我已知晓风险，确认替换", false) {
					a.folderConfirmModal = false
					a.startFolderBatchTransform(c)
				}
			})
		})
	})
}

func (a *App) startFolderBatchTransform(c *ui.Context) {
	if a.folderSrcPath == "" {
		c.Toast("请先选择源文件夹")
		return
	}
	finfo, err := os.Stat(a.folderSrcPath)
	if err != nil || !finfo.IsDir() {
		c.Toast("源文件夹路径无效或不存在")
		return
	}
	targetOut := a.folderOutPath
	if targetOut == "" && a.folderSrcPath != "" {
		targetOut = a.folderSrcPath + "_converted"
	}
	if !a.folderReplaceOrig && targetOut == "" {
		c.Toast("请设置保存目标目录")
		return
	}
	if !a.folderReplaceOrig && filepath.Clean(targetOut) == filepath.Clean(a.folderSrcPath) {
		c.Toast("另存目标目录不能与源文件夹相同，若要原地替换请选择【直接替换原文件】模式")
		return
	}

	a.folderIsProcessing = true
	a.folderShowProgress = true
	a.folderProgress = 0
	a.folderDoneCount = 0
	a.folderTotalCount = 0
	a.folderSuccessCount = 0
	a.folderCopiedCount = 0
	a.folderFailCount = 0
	a.folderSkippedCount = 0
	a.folderCurFile = "正在扫描文件夹..."

	folderImgOpts := a.imgOpts
	// 文件夹全量格式转换必须保留原图原始尺寸，绝不执行单图模式下残留的缩放或裁剪
	folderImgOpts.Op = services.OpOriginal
	folderImgOpts.Width = 0
	folderImgOpts.Height = 0
	folderImgOpts.CropX = 0
	folderImgOpts.CropY = 0
	folderImgOpts.CropWidth = 0
	folderImgOpts.CropHeight = 0
	folderImgOpts.Percent = 100

	opts := services.FolderBatchOptions{
		SrcDir:          a.folderSrcPath,
		OutDir:          targetOut,
		ReplaceOriginal: a.folderReplaceOrig,
		Recursive:       a.folderRecursive,
		KeepDirTree:     a.folderKeepTree,
		SkipSameFormat:  a.folderSkipSame,
		ImageOpts:       folderImgOpts,
	}

	go func() {
		res, err := services.BatchConvertFolder(opts, func(done, total int, current string) {
			pct := 0
			if total > 0 {
				pct = done * 100 / total
			}
			a.update(func() {
				a.folderProgress = pct
				a.folderDoneCount = done
				a.folderTotalCount = total
				a.folderCurFile = filepath.Base(current)
			})
		})

		a.update(func() {
			a.folderIsProcessing = false
			if err != nil {
				a.Toast(fmt.Sprintf("批量转换失败: %v", err))
				return
			}
			a.folderSuccessCount = res.SuccessFiles
			a.folderCopiedCount = res.CopiedFiles
			a.folderFailCount = res.FailedFiles
			a.folderSkippedCount = res.SkippedFiles
			a.folderCurFile = "全量转换完成"

			toastMsg := fmt.Sprintf("全量转换完成! 成功 %d", res.SuccessFiles)
			if res.CopiedFiles > 0 {
				toastMsg += fmt.Sprintf(" (含直通复制 %d)", res.CopiedFiles)
			}
			if res.SkippedFiles > 0 {
				toastMsg += fmt.Sprintf(", 跳过 %d", res.SkippedFiles)
			}
			if res.FailedFiles > 0 {
				toastMsg += fmt.Sprintf(", 失败 %d", res.FailedFiles)
			}
			a.Toast(toastMsg)
		})
	}()
}

func (a *App) resetCropSelection() {
	a.imgOpts.CropX = 0
	a.imgOpts.CropY = 0
	a.imgOpts.CropWidth = 0
	a.imgOpts.CropHeight = 0
	a.imgCropTempX = 0
	a.imgCropTempY = 0
	a.imgCropTempW = 0
	a.imgCropTempH = 0
	a.imgCropDragMode = 0
	a.imgCropInitX = 0
	a.imgCropInitY = 0
	a.imgCropInitW = 0
	a.imgCropInitH = 0
	a.imgCropModalOpen = false
}

func (a *App) openCropModal(c *ui.Context) {
	if len(a.imgFiles) == 0 {
		c.Toast("请先添加一张图片文件")
		return
	}
	if len(a.imgFiles) > 1 {
		c.Toast("自由裁剪仅支持单张图片，请保留一张")
		return
	}

	info := a.imgInfos[0]
	a.imgCropOrigW = info.Width
	a.imgCropOrigH = info.Height
	a.imgCropTarget = info.Path
	a.imgCropDragMode = 0
	a.imgCropInitX = 0
	a.imgCropInitY = 0
	a.imgCropInitW = 0
	a.imgCropInitH = 0

	// 未设定或已清除选区时，恢复为全图初始状态
	if a.imgOpts.CropWidth <= 0 || a.imgOpts.CropHeight <= 0 {
		a.imgCropTempX = 0
		a.imgCropTempY = 0
		a.imgCropTempW = info.Width
		a.imgCropTempH = info.Height
	} else {
		a.imgCropTempW = a.imgOpts.CropWidth
		a.imgCropTempH = a.imgOpts.CropHeight
		a.imgCropTempX = a.imgOpts.CropX
		a.imgCropTempY = a.imgOpts.CropY
	}

	a.imgCropModalOpen = true
}

func (a *App) renderCropModal(c *ui.Context) {
	if !a.imgCropModalOpen || len(a.imgThumbs) == 0 || a.imgThumbs[0] == nil {
		return
	}
	p := a.palette(c)

	ui.Modal(c, &a.imgCropModalOpen, func() {
		ModalShell(c, 520, func() {
			// 1. Header
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconImage).Size(18, 18).TextColor(p.AccentText)
					ui.Text(c, "自由裁剪可视选区").FontSize(15).Bold().TextColor(p.Text)
				})
				PillBadge(c, fmt.Sprintf("原图 %d × %d px", a.imgCropOrigW, a.imgCropOrigH))
			})

			// 2. Interactive Preview Canvas
			origW := float32(max(a.imgCropOrigW, 1))
			origH := float32(max(a.imgCropOrigH, 1))
			maxW, maxH := float32(480), float32(260)
			scale := min(maxW/origW, maxH/origH)
			dispW := origW * scale
			dispH := origH * scale

			// Clamp crop coords
			if a.imgCropTempW > a.imgCropOrigW {
				a.imgCropTempW = a.imgCropOrigW
			}
			if a.imgCropTempH > a.imgCropOrigH {
				a.imgCropTempH = a.imgCropOrigH
			}
			if a.imgCropTempX < 0 {
				a.imgCropTempX = 0
			}
			if a.imgCropTempY < 0 {
				a.imgCropTempY = 0
			}
			if a.imgCropTempX+a.imgCropTempW > a.imgCropOrigW {
				a.imgCropTempX = a.imgCropOrigW - a.imgCropTempW
			}
			if a.imgCropTempY+a.imgCropTempH > a.imgCropOrigH {
				a.imgCropTempY = a.imgCropOrigH - a.imgCropTempH
			}

			boxX := float32(a.imgCropTempX) * scale
			boxY := float32(a.imgCropTempY) * scale
			boxW := float32(a.imgCropTempW) * scale
			boxH := float32(a.imgCropTempH) * scale

			ui.Row(c).
				Justify(ui.Center).
				Children(func() {
					cursor := ui.CursorCrosshair
					if a.imgCropDragMode == 1 {
						cursor = ui.CursorGrab
					} else if a.imgCropDragMode == 2 {
						cursor = ui.CursorResizeNWSE
					}

					board := ui.Box(c).
						Size(dispW, dispH).
						Radius(8).
						Background(ui.Hex("#0f172a")).
						Clip().
						Cursor(cursor)

					// 平滑连续拖拽事件处理器 (支持选区平移、右下角手柄缩放、空白处框选)
					board.HandleInput(func(ev ui.InputEvent) bool {
						switch ev.Kind {
						case ui.InputPointerDown:
							if ev.Button != 0 {
								return false
							}
							a.imgCropDragStartX = ev.X
							a.imgCropDragStartY = ev.Y
							a.imgCropInitX = a.imgCropTempX
							a.imgCropInitY = a.imgCropTempY
							a.imgCropInitW = a.imgCropTempW
							a.imgCropInitH = a.imgCropTempH

							// 检查是否点在右下角手柄区域 (选区右下角 22x22 像素热区)
							handleSize := float32(22)
							handleX := boxX + boxW - handleSize
							handleY := boxY + boxH - handleSize
							if ev.X >= handleX && ev.X <= boxX+boxW+6 && ev.Y >= handleY && ev.Y <= boxY+boxH+6 {
								a.imgCropDragMode = 2 // Resize SE Corner
								return true
							}

							// 检查是否点在选区框内部 (平移拖动模式)
							if ev.X >= boxX && ev.X <= boxX+boxW && ev.Y >= boxY && ev.Y <= boxY+boxH {
								a.imgCropDragMode = 1 // Move Box
								return true
							}

							// 点在外部空白处：开始拖拽划出新选区
							a.imgCropDragMode = 3 // Draw New Box
							origX := int(ev.X / scale)
							origY := int(ev.Y / scale)
							if origX < 0 {
								origX = 0
							}
							if origY < 0 {
								origY = 0
							}
							if origX > a.imgCropOrigW {
								origX = a.imgCropOrigW
							}
							if origY > a.imgCropOrigH {
								origY = a.imgCropOrigH
							}
							a.imgCropTempX = origX
							a.imgCropTempY = origY
							a.imgCropTempW = 10
							a.imgCropTempH = 10
							return true

						case ui.InputPointerMove:
							if a.imgCropDragMode == 0 {
								return false
							}
							dx := ev.X - a.imgCropDragStartX
							dy := ev.Y - a.imgCropDragStartY
							origDx := int(dx / scale)
							origDy := int(dy / scale)

							switch a.imgCropDragMode {
							case 1: // 选区整体平移，绝对平滑连续跟踪
								newX := a.imgCropInitX + origDx
								newY := a.imgCropInitY + origDy
								if newX < 0 {
									newX = 0
								}
								if newY < 0 {
									newY = 0
								}
								if newX+a.imgCropInitW > a.imgCropOrigW {
									newX = a.imgCropOrigW - a.imgCropInitW
								}
								if newY+a.imgCropInitH > a.imgCropOrigH {
									newY = a.imgCropOrigH - a.imgCropInitH
								}
								if newX < 0 {
									newX = 0
								}
								if newY < 0 {
									newY = 0
								}
								a.imgCropTempX = newX
								a.imgCropTempY = newY
								return true

							case 2: // 右下角缩放手柄拖拽
								newW := a.imgCropInitW + origDx
								newH := a.imgCropInitH + origDy
								if newW < 20 {
									newW = 20
								}
								if newH < 20 {
									newH = 20
								}
								if a.imgCropInitX+newW > a.imgCropOrigW {
									newW = a.imgCropOrigW - a.imgCropInitX
								}
								if a.imgCropInitY+newH > a.imgCropOrigH {
									newH = a.imgCropOrigH - a.imgCropInitY
								}
								a.imgCropTempW = newW
								a.imgCropTempH = newH
								return true

							case 3: // 画布直接拖拽划定新选区矩形
								startX := int(a.imgCropDragStartX / scale)
								startY := int(a.imgCropDragStartY / scale)
								curX := int(ev.X / scale)
								curY := int(ev.Y / scale)

								minX := min(startX, curX)
								minY := min(startY, curY)
								maxX := max(startX, curX)
								maxY := max(startY, curY)

								if minX < 0 {
									minX = 0
								}
								if minY < 0 {
									minY = 0
								}
								if maxX > a.imgCropOrigW {
									maxX = a.imgCropOrigW
								}
								if maxY > a.imgCropOrigH {
									maxY = a.imgCropOrigH
								}

								w := maxX - minX
								h := maxY - minY
								if w >= 10 && h >= 10 {
									a.imgCropTempX = minX
									a.imgCropTempY = minY
									a.imgCropTempW = w
									a.imgCropTempH = h
								}
								return true
							}

						case ui.InputPointerUp:
							a.imgCropDragMode = 0
							return true
						}
						return false
					})

					board.Children(func() {
						// 原图底图
						ui.Image(c, a.imgThumbs[0]).Size(dispW, dispH)

						// 半透明暗色蒙层
						ui.Box(c).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.5))

						// 高亮选区框 (内含微调虚线与九宫格)
						ui.Box(c).
							Absolute().
							Left(boxX).
							Top(boxY).
							Size(boxW, boxH).
							Border(2, ui.Hex("#3b82f6")).
							Background(ui.RGBA(59, 130, 246, 0.12)).
							Cursor(ui.CursorGrab).
							Children(func() {
								// 九宫格参考线
								ui.Box(c).Absolute().LeftPercent(33.3).Top(0).Bottom(0).Width(1).Background(ui.RGBA(255, 255, 255, 0.3))
								ui.Box(c).Absolute().LeftPercent(66.6).Top(0).Bottom(0).Width(1).Background(ui.RGBA(255, 255, 255, 0.3))
								ui.Box(c).Absolute().TopPercent(33.3).Left(0).Right(0).Height(1).Background(ui.RGBA(255, 255, 255, 0.3))
								ui.Box(c).Absolute().TopPercent(66.6).Left(0).Right(0).Height(1).Background(ui.RGBA(255, 255, 255, 0.3))

								// 右下角拖动手柄 (Resize Handle)
								ui.Box(c).
									Absolute().
									Right(-4).
									Bottom(-4).
									Size(12, 12).
									Radius(3).
									Background(ui.Hex("#ffffff")).
									Border(2, p.Accent).
									Cursor(ui.CursorResizeNWSE)
							})
					})
				})

			// 交互指引提示
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Text(c, "选区内拖动可平移，拖拽右下角手柄可缩放，空白处拖拽可重新框选。").
					FontSize(11).
					TextColor(p.TextMuted)
			})

			// 3. 预设比例快捷按钮
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "快捷预设:").FontSize(11).Bold().TextColor(p.TextMuted)

				// 1:1
				if ui.Button(c, "1:1 正方").Clicked() {
					side := min(a.imgCropOrigW, a.imgCropOrigH)
					a.imgCropTempW = side
					a.imgCropTempH = side
					a.imgCropTempX = (a.imgCropOrigW - side) / 2
					a.imgCropTempY = (a.imgCropOrigH - side) / 2
				}
				// 4:3
				if ui.Button(c, "4:3 标准").Clicked() {
					w := a.imgCropOrigW
					h := w * 3 / 4
					if h > a.imgCropOrigH {
						h = a.imgCropOrigH
						w = h * 4 / 3
					}
					a.imgCropTempW = w
					a.imgCropTempH = h
					a.imgCropTempX = (a.imgCropOrigW - w) / 2
					a.imgCropTempY = (a.imgCropOrigH - h) / 2
				}
				// 16:9
				if ui.Button(c, "16:9 宽屏").Clicked() {
					w := a.imgCropOrigW
					h := w * 9 / 16
					if h > a.imgCropOrigH {
						h = a.imgCropOrigH
						w = h * 16 / 9
					}
					a.imgCropTempW = w
					a.imgCropTempH = h
					a.imgCropTempX = (a.imgCropOrigW - w) / 2
					a.imgCropTempY = (a.imgCropOrigH - h) / 2
				}
				// 80% 居中
				if ui.Button(c, "居中 80%").Clicked() {
					w := int(float64(a.imgCropOrigW) * 0.8)
					h := int(float64(a.imgCropOrigH) * 0.8)
					a.imgCropTempW = w
					a.imgCropTempH = h
					a.imgCropTempX = (a.imgCropOrigW - w) / 2
					a.imgCropTempY = (a.imgCropOrigH - h) / 2
				}
				// 100% 全图
				if ui.Button(c, "全选 100%").Clicked() {
					a.imgCropTempX = 0
					a.imgCropTempY = 0
					a.imgCropTempW = a.imgCropOrigW
					a.imgCropTempH = a.imgCropOrigH
				}
			})

			// 4. 精细微调滑块 (起点与尺寸)
			ui.Column(c).Gap(8).Padding(4, 0).Children(func() {
				// X, Y
				ui.Row(c).Gap(16).Children(func() {
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, "起点 X 偏移").FontSize(11).TextColor(p.TextMuted)
							ui.Textf(c, "%d px", a.imgCropTempX).FontSize(11).Bold().Font("monospace").TextColor(p.Text)
						})
						xSlider := float64(a.imgCropTempX)
						maxX := float64(max(a.imgCropOrigW-a.imgCropTempW, 0))
						if ui.Slider(c, &xSlider, 0, maxX).Changed() {
							a.imgCropTempX = int(xSlider)
						}
					})

					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, "起点 Y 偏移").FontSize(11).TextColor(p.TextMuted)
							ui.Textf(c, "%d px", a.imgCropTempY).FontSize(11).Bold().Font("monospace").TextColor(p.Text)
						})
						ySlider := float64(a.imgCropTempY)
						maxY := float64(max(a.imgCropOrigH-a.imgCropTempH, 0))
						if ui.Slider(c, &ySlider, 0, maxY).Changed() {
							a.imgCropTempY = int(ySlider)
						}
					})
				})

				// Width, Height
				ui.Row(c).Gap(16).Children(func() {
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, "选区宽度").FontSize(11).TextColor(p.TextMuted)
							ui.Textf(c, "%d px", a.imgCropTempW).FontSize(11).Bold().Font("monospace").TextColor(p.AccentText)
						})
						wSlider := float64(a.imgCropTempW)
						maxCropW := max(a.imgCropOrigW, 1)
						minCropW := min(10, maxCropW)
						if ui.Slider(c, &wSlider, float64(minCropW), float64(maxCropW)).Changed() {
							a.imgCropTempW = int(wSlider)
							if a.imgCropTempX+a.imgCropTempW > a.imgCropOrigW {
								a.imgCropTempX = a.imgCropOrigW - a.imgCropTempW
							}
						}
					})

					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, "选区高度").FontSize(11).TextColor(p.TextMuted)
							ui.Textf(c, "%d px", a.imgCropTempH).FontSize(11).Bold().Font("monospace").TextColor(p.AccentText)
						})
						hSlider := float64(a.imgCropTempH)
						maxCropH := max(a.imgCropOrigH, 1)
						minCropH := min(10, maxCropH)
						if ui.Slider(c, &hSlider, float64(minCropH), float64(maxCropH)).Changed() {
							a.imgCropTempH = int(hSlider)
							if a.imgCropTempY+a.imgCropTempH > a.imgCropOrigH {
								a.imgCropTempY = a.imgCropOrigH - a.imgCropTempH
							}
						}
					})
				})
			})

			// 5. Footer Actions
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Padding(4, 0, 0).Children(func() {
				ui.Textf(c, "最终选区 %d × %d (起点 %d, %d)", a.imgCropTempW, a.imgCropTempH, a.imgCropTempX, a.imgCropTempY).
					FontSize(11).
					Bold().
					Font("monospace").
					TextColor(p.Success)

				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.imgCropModalOpen = false
					}
					applyBtn := ui.PrimaryButton(c, "确定应用裁剪")
					if applyBtn.Clicked() {
						a.imgOpts.CropX = a.imgCropTempX
						a.imgOpts.CropY = a.imgCropTempY
						a.imgOpts.CropWidth = a.imgCropTempW
						a.imgOpts.CropHeight = a.imgCropTempH
						a.imgCropModalOpen = false
						c.Toast(fmt.Sprintf("已设置裁剪选区: %d × %d", a.imgOpts.CropWidth, a.imgOpts.CropHeight))
					}
				})
			})
		})
	})
}
