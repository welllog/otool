package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/welllog/otool/internal/services"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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

func (a *App) viewImage() {
	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("图片处理", "缩放、可视化裁剪、现代格式转换与文件夹全量批处理", func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Segmented(a.imgTabSig, "精细处理与裁剪", "文件夹批处理").
					OnChange(func() {
						a.imgTab = a.imgTabSig.Peek()
						bumpSig(a.imgStateSig)
					})
				ui.Button("重置本页").
					Disabled(func() bool {
						_ = a.imgStateSig.Get()
						tab := a.imgTabSig.Get()
						return (tab == 0 && a.imgIsProcessing) || (tab == 1 && a.folderIsProcessing)
					}).
					OnClick(func() {
						if a.imgTabSig.Peek() == 0 {
							a.resetImageFineState()
							ui.Current().Toast("已重置精细处理状态与参数")
						} else {
							a.resetImageFolderState()
							ui.Current().Toast("已重置文件夹批处理状态与参数")
						}
					})
			})
		})

		ui.DynamicOn(a.imgTabSig.Get, func(tab int) {
			if tab == 0 {
				a.viewImageFine()
			} else {
				a.viewImageFolder()
			}
		})
	})
}

func (a *App) viewImageFine() {
	dragOverSig := ui.NewSignal(false)

	ui.Column().Style(s.Gap(14)).Children(func() {
		// 1. Image Files Section
		Card(
			func() string {
				_ = a.imgStateSig.Get()
				return fmt.Sprintf("待处理图片列表 (%d 张)", len(a.imgFiles))
			},
			IconImage,
			func() {
				ui.Show(func() bool {
					_ = a.imgStateSig.Get()
					return len(a.imgFiles) > 0
				}, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Button("清空列表").
							Disabled(func() bool {
								_ = a.imgStateSig.Get()
								return a.imgIsProcessing
							}).
							OnClick(func() {
								a.imgListGen.Add(1)
								a.imgFiles = nil
								a.imgInfos = nil
								a.imgThumbs = nil
								a.resetCropSelection()
								bumpSig(a.imgStateSig)
								ui.Current().Toast("已清空图片列表")
							})
					})
				})
			},
			func() {
				// Drop zone & file selector
				dropZone := ui.Row().
					Style(
						s.Padding(12, 14), s.Radius(6),
						s.Align(s.Center), s.Justify(s.SpaceBetween),
						s.Dynamic(func() s.Attr {
							if dragOverSig.Get() {
								return s.Of(s.Background(colAccentSoft), s.BorderWidth(2), s.BorderColor(colAccent))
							}
							return s.Of(s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder))
						}),
					).
					OnFileDrop(func(dropped []string) {
						dragOverSig.Set(false)
						if !a.imgIsProcessing && len(dropped) > 0 {
							a.addImages(dropped)
						}
					}).
					OnFileDragOver(func(over bool) {
						dragOverSig.Set(over && !a.imgIsProcessing)
					})

				dropZone.Children(func() {
					ui.Column().Style(s.Gap(3)).Children(func() {
						ui.Text("支持拖拽单张或多张图片至此处添加").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colText))
						ui.Text("JPG · PNG · GIF · BMP · TIFF · WEBP · AVIF · HEIC · JXL · ICO · ICNS").Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted))
					})

					ui.Button("添加图片文件").
						Disabled(func() bool {
							_ = a.imgStateSig.Get()
							return a.imgIsProcessing
						}).
						OnClick(func() {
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
						})
				})

				// Render thumbnail list
				ui.Dynamic(func() {
					_ = a.imgStateSig.Get()
					if len(a.imgInfos) == 0 {
						return
					}
					ui.Column().Style(s.Padding(4, 0, 0, 0), s.Gap(6)).Children(func() {
						for idx, info := range a.imgInfos {
							i := idx
							item := info
							ui.Row().
								Style(s.Padding(8, 12), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center), s.Justify(s.SpaceBetween)).
								Children(func() {
									// Left: Thumbnail + info
									ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
										if i < len(a.imgThumbs) && a.imgThumbs[i] != nil {
											ui.Image(a.imgThumbs[i]).Style(s.Width(40), s.Height(40), s.Radius(4))
										}
										ui.Column().Style(s.Gap(3)).Children(func() {
											ui.Text(item.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colText), s.MaxLines(1))
											ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
												PillBadge(item.Format)
												ui.Textf("%d × %d", item.Width, item.Height).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
												ui.Text(item.Size).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
												if item.Frames > 1 {
													StatusBadge(fmt.Sprintf("%d 帧动图", item.Frames), BadgeAccent)
												}
											})
										})
									})

									// Right: Delete button
									ui.Button("移除").
										Disabled(func() bool {
											_ = a.imgStateSig.Get()
											return a.imgIsProcessing
										}).
										OnClick(func() {
											a.removeImage(i)
										})
								})
						}
					})
				})
			},
		)

		// 2. Options Grid: Resize & Parameters
		ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
			// Resize Card
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				Card("尺寸调整", nil, func() {
					ui.Show(func() bool {
						_ = a.imgStateSig.Get()
						return len(a.imgInfos) > 0
					}, func() {
						ui.Button("重置原图尺寸").
							Disabled(func() bool {
								_ = a.imgStateSig.Get()
								return a.imgIsProcessing
							}).
							OnClick(func() {
								if len(a.imgInfos) == 0 {
									return
								}
								a.imgOpts.Width = a.imgInfos[0].Width
								a.imgOpts.Height = a.imgInfos[0].Height
								a.imgOpts.Percent = 100
								a.resetCropSelection()
								a.imgOpts.CropWidth = a.imgInfos[0].Width
								a.imgOpts.CropHeight = a.imgInfos[0].Height
								a.syncSignals()
								bumpSig(a.imgStateSig)
								ui.Current().Toast("已重置尺寸参数")
							})
					})
				}, func() {
					ui.Column().Style(s.Gap(12)).Children(func() {
						SectionLabel("缩放与裁剪模式")
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, m := range resizeModes {
								mode := m
								OptionChip(
									mode.Name,
									func() bool {
										_ = a.imgStateSig.Get()
										return a.imgOpts.Op == mode.Value
									},
									nil,
									func() {
										a.imgOpts.Op = mode.Value
										bumpSig(a.imgStateSig)
									},
								)
							}
						})

						// Conditional Inputs based on Op (keyed only on Op so typing doesn't rebuild inputs)
						ui.DynamicOn(func() int {
							_ = a.imgStateSig.Get()
							return a.imgOpts.Op
						}, func(op int) {
							if op == services.OpFixedWidth || op == services.OpMaxWidth ||
								op == services.OpFixedWH || op == services.OpMaxWH {
								ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
									ui.Text("宽度 (PX)").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
									ui.NumberInput(a.imgWidthSig, 1, 10000, 10).OnChange(func() {
										a.imgOpts.Width = int(a.imgWidthSig.Peek())
									})
								})
							}

							if op == services.OpFixedHeight || op == services.OpMaxHeight ||
								op == services.OpFixedWH || op == services.OpMaxWH {
								ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
									ui.Text("高度 (PX)").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
									ui.NumberInput(a.imgHeightSig, 1, 10000, 10).OnChange(func() {
										a.imgOpts.Height = int(a.imgHeightSig.Peek())
									})
								})
							}

							if op == services.OpPercentage {
								ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
									ui.Text("比例 (%)").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
									ui.NumberInput(a.imgPercentSig, 1, 500, 5).OnChange(func() {
										a.imgOpts.Percent = int(a.imgPercentSig.Peek())
									})
									ui.Text(func() string {
										return fmt.Sprintf("%d%%", int(a.imgPercentSig.Get()))
									}).Style(s.FontSize(12), s.Font("monospace"), s.TextColor(colAccentText))
								})
							}

							if op == services.OpCustomCrop {
								ui.Column().Style(s.Gap(10)).Children(func() {
									hasCrop := func() bool {
										return int(a.imgCropWSig.Get()) > 0 && int(a.imgCropHSig.Get()) > 0
									}

									// Visual Crop Selection Trigger
									ui.Row().
										Style(s.Padding(10, 12), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true)).
										Children(func() {
											ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(160)).Children(func() {
												ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
													ui.Icon(IconImage).Style(s.Width(13), s.Height(13), s.TextColor(colAccentText))
													ui.Text("自由选区状态").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colText))
												})
												ui.Show(hasCrop, func() {
													ui.Text(func() string {
														return fmt.Sprintf("%d × %d px (起点 %d, %d)",
															int(a.imgCropWSig.Get()), int(a.imgCropHSig.Get()),
															int(a.imgCropXSig.Get()), int(a.imgCropYSig.Get()))
													}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colSuccess))
												}, func() {
													ui.Text("尚未设定裁剪选区，点击按钮框选").
														Style(s.FontSize(11), s.TextColor(colTextMuted))
												})
											})

											ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
												ui.Show(hasCrop, func() {
													ui.Button("清除选区").
														Disabled(func() bool {
															_ = a.imgStateSig.Get()
															return a.imgIsProcessing
														}).
														OnClick(func() {
															a.resetCropSelection()
															ui.Current().Toast("已清除选区")
														})
												})
												ui.PrimaryButton("可视化裁剪选区").
													Disabled(func() bool {
														_ = a.imgStateSig.Get()
														return a.imgIsProcessing
													}).
													OnClick(func() {
														a.openCropModal()
													})
											})
										})

									// Coordinate fine-tuning inputs (2x2 wrapping grid to prevent overflow)
									ui.Text("像素坐标微调").Style(s.FontSize(11), s.TextColor(colTextMuted))
									ui.Column().Style(s.Gap(8)).Children(func() {
										ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
											ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Basis(165)).Children(func() {
												ui.Text("X").Style(s.Width(14), s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
												ui.NumberInput(a.imgCropXSig, 0, 10000, 1).OnChange(func() {
													a.imgOpts.CropX = int(a.imgCropXSig.Peek())
												})
											})
											ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Basis(165)).Children(func() {
												ui.Text("Y").Style(s.Width(14), s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
												ui.NumberInput(a.imgCropYSig, 0, 10000, 1).OnChange(func() {
													a.imgOpts.CropY = int(a.imgCropYSig.Peek())
												})
											})
										})
										ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
											ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Basis(165)).Children(func() {
												ui.Text("W").Style(s.Width(14), s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
												ui.NumberInput(a.imgCropWSig, 0, 10000, 10).OnChange(func() {
													a.imgOpts.CropWidth = int(a.imgCropWSig.Peek())
												})
											})
											ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Basis(165)).Children(func() {
												ui.Text("H").Style(s.Width(14), s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted))
												ui.NumberInput(a.imgCropHSig, 0, 10000, 10).OnChange(func() {
													a.imgOpts.CropHeight = int(a.imgCropHSig.Peek())
												})
											})
										})
									})
								})
							}
						})
					})
				})
			})

			// Encoder Configuration Card
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				a.renderEncoderSettingsCard()
			})
		})

		// 3. Output Folder & Execution Card
		Card("保存与执行", nil, nil, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// Output Folder
				ui.Row().
					Style(s.Padding(10, 12), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center), s.Justify(s.SpaceBetween)).
					Children(func() {
						ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text("转换后图片保存目录").Style(s.FontSize(11), s.TextColor(colTextMuted))
							ui.Text(func() string {
								_ = a.imgStateSig.Get()
								if a.imgOutPath == "" {
									return "未设置保存目录 (请选择)"
								}
								return a.imgOutPath
							}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colText), s.MaxLines(1))
						})

						ui.Button("更改保存目录").
							Disabled(func() bool {
								_ = a.imgStateSig.Get()
								return a.imgIsProcessing
							}).
							OnClick(func() {
								go func() {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
										Title:     "选择转换后图片保存目录",
										Directory: true,
									})
									if err == nil && len(paths) > 0 {
										a.update(func() {
											a.imgOutPath = paths[0]
										}, a.imgStateSig)
									}
								}()
							})
					})

				// Progress bar if processing
				ui.Show(func() bool {
					_ = a.imgStateSig.Get()
					return a.imgShowProgress
				}, func() {
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Spinner()
								ui.Text(func() string {
									_ = a.imgStateSig.Get()
									return fmt.Sprintf("正在处理: %s", a.imgCurFile)
								}).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colAccentText))
							})
							ui.Text(func() string {
								_ = a.imgStateSig.Get()
								return fmt.Sprintf("%d / %d (%d%%)", a.imgDoneCount, len(a.imgFiles), a.imgProgress)
							}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText))
						})
						ui.ProgressBar(func() float64 {
							_ = a.imgStateSig.Get()
							return float64(a.imgProgress) / 100.0
						})
					})
				})

				// Execute Action Button
				ui.Row().Style(s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.PrimaryButton(func() string {
						_ = a.imgStateSig.Get()
						return fmt.Sprintf("开始批量转换 (%d 张图片)", len(a.imgFiles))
					}).
						Style(s.Width(200), s.Height(36)).
						Disabled(func() bool {
							_ = a.imgStateSig.Get()
							return a.imgIsProcessing || len(a.imgFiles) == 0 || a.imgOutPath == ""
						}).
						OnClick(func() {
							a.startBatchTransform()
						})
				})
			})
		})

		// 4. Render Crop Modal
		a.renderCropModal()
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
			}, a.imgStateSig)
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
		a.syncSignals()
		bumpSig(a.imgStateSig)
	}
}

func (a *App) startBatchTransform() {
	if a.imgIsProcessing {
		return
	}
	c := ui.Current()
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
	bumpSig(a.imgStateSig)

	files := slices.Clone(a.imgFiles)
	opts := a.imgOpts
	opts.OutPath = a.imgOutPath

	go func() {
		success, fail := services.BatchTransform(files, opts, func(done, total int, current string) {
			pct := 0
			if total > 0 {
				pct = done * 100 / total
			}
			a.updateSignals(func() {
				a.imgProgress = pct
				a.imgDoneCount = done
				a.imgCurFile = current
			}, a.imgStateSig)
		})

		a.updateSignals(func() {
			a.imgIsProcessing = false
			a.imgShowProgress = false
		}, a.imgStateSig)
		a.Toast(fmt.Sprintf("批量转换完成: 成功 %d, 失败 %d", success, fail))
	}()
}

func (a *App) renderEncoderSettingsCard() {
	busy := func() bool {
		_ = a.imgStateSig.Get()
		tab := a.imgTabSig.Get()
		return (tab == 0 && a.imgIsProcessing) || (tab == 1 && a.folderIsProcessing)
	}

	Card("格式与编码参数", nil, func() {
		ui.Button("恢复默认参数").Disabled(busy).OnClick(func() {
			a.resetImageEncoderOpts()
			ui.Current().Toast("已恢复默认编码参数")
		})
	}, func() {
		ui.Column().Style(s.Gap(12)).Children(func() {
			SectionLabel("目标保存格式")
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, enc := range imageEncoders {
					e := enc
					OptionChip(
						strings.ToUpper(e),
						func() bool {
							_ = a.imgStateSig.Get()
							return a.imgOpts.Encoder == e
						},
						nil,
						func() {
							a.imgOpts.Encoder = e
							bumpSig(a.imgStateSig)
						},
					)
				}
			})

			ui.DynamicOn(func() string {
				_ = a.imgStateSig.Get()
				return a.imgOpts.Encoder
			}, func(encoder string) {
				// 当前所选格式的简要说明
				introKey := strings.ToLower(encoder)
				switch introKey {
				case "jpeg":
					introKey = "jpg"
				case "tif":
					introKey = "tiff"
				}
				if intro, ok := imageFormatIntros[introKey]; ok {
					introBox := ui.Row().Style(s.Gap(8), s.Align(s.Start), s.Padding(8, 10), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder))
					introBox.Children(func() {
						ui.Icon(IconInfo).Style(s.Width(13), s.Height(13), s.TextColor(colAccentText))
						ui.Column().Style(s.Grow(1)).Children(func() {
							ui.Text(intro).Style(s.FontSize(11), s.TextColor(colTextSecondary))
						})
					})
				}

				// Detailed options per format
				switch encoder {
				case "jpg", "jpeg":
					ui.Column().Style(s.Gap(8)).Children(func() {
						SectionLabel(func() string {
							return fmt.Sprintf("JPEG 压缩质量: %d", int(a.imgJpgQualitySig.Get()))
						})
						ui.Slider(a.imgJpgQualitySig, 1, 100).OnChange(func() {
							a.imgOpts.JpgQuality = int(a.imgJpgQualitySig.Peek())
						})
						ui.Text("质量 95 ≈ 存档级（自动启用全色采样）；85–90 为体积/画质平衡档。").Style(s.FontSize(11), s.TextColor(colTextMuted))
					})

				case "png":
					ui.Column().Style(s.Gap(8)).Children(func() {
						SectionLabel("PNG 压缩策略")
						ui.Text("无损格式：压缩策略只影响速度与体积，不影响画质。").Style(s.FontSize(11), s.TextColor(colTextMuted))
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, pc := range pngCompressOptions {
								opt := pc
								OptionChip(
									opt.Name,
									func() bool {
										_ = a.imgStateSig.Get()
										return a.imgOpts.PngCompression == opt.Value
									},
									nil,
									func() {
										a.imgOpts.PngCompression = opt.Value
										bumpSig(a.imgStateSig)
									},
								)
							}
						})
					})

				case "webp":
					ui.Column().Style(s.Gap(10)).Children(func() {
						SectionLabel(func() string {
							return fmt.Sprintf("WebP 质量: %d", int(a.imgWebpQualitySig.Get()))
						})
						ui.Slider(a.imgWebpQualitySig, 1, 100).OnChange(func() {
							a.imgOpts.WebpQuality = int(a.imgWebpQualitySig.Peek())
						})
						ui.Checkbox(a.imgWebpLosslessSig, "无损压缩 (Lossless)").OnChange(func() {
							a.imgOpts.WebpLossless = a.imgWebpLosslessSig.Peek()
						})
						ui.Text("质量 90 ≈ JPG 95 同档画质、体积更小；无损模式适合截图与图标。").Style(s.FontSize(11), s.TextColor(colTextMuted))
					})

				case "gif":
					ui.Column().Style(s.Gap(10)).Children(func() {
						SectionLabel(func() string {
							return fmt.Sprintf("色彩数量: %d", int(a.imgGifNumColorsSig.Get()))
						})
						ui.Slider(a.imgGifNumColorsSig, 2, 256).OnChange(func() {
							a.imgOpts.GifNumColors = int(a.imgGifNumColorsSig.Peek())
						})
						ui.Text("256 为 GIF 调色板上限；抽帧可缩小动图体积。").Style(s.FontSize(11), s.TextColor(colTextMuted))

						SectionLabel("抽帧处理")
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, gd := range gifDropOptions {
								g := gd
								OptionChip(
									g.Name,
									func() bool {
										_ = a.imgStateSig.Get()
										return a.imgOpts.GifDropRate == g.Value
									},
									nil,
									func() {
										a.imgOpts.GifDropRate = g.Value
										bumpSig(a.imgStateSig)
									},
								)
							}
						})
						ui.Checkbox(a.imgGifDrawOnBeforeSig, "在前一帧上绘制").OnChange(func() {
							a.imgOpts.GifDrawOnBefore = a.imgGifDrawOnBeforeSig.Peek()
						})
					})

				case "avif":
					ui.Column().Style(s.Gap(10)).Children(func() {
						SectionLabel(func() string {
							return fmt.Sprintf("AVIF 图像质量: %d", int(a.imgAvifQualitySig.Get()))
						})
						ui.Slider(a.imgAvifQualitySig, 1, 100).OnChange(func() {
							a.imgOpts.AvifQuality = int(a.imgAvifQualitySig.Peek())
						})

						SectionLabel(func() string {
							return fmt.Sprintf("Alpha 质量: %d", int(a.imgAvifQualityAlphaSig.Get()))
						})
						ui.Slider(a.imgAvifQualityAlphaSig, 1, 100).OnChange(func() {
							a.imgOpts.AvifQualityAlpha = int(a.imgAvifQualityAlphaSig.Peek())
						})

						SectionLabel(func() string {
							return fmt.Sprintf("编码速度: %d (0 最高质量, 10 最快)", int(a.imgAvifSpeedSig.Get()))
						})
						ui.Slider(a.imgAvifSpeedSig, 0, 10).OnChange(func() {
							a.imgOpts.AvifSpeed = int(a.imgAvifSpeedSig.Peek())
						})

						SectionLabel("编码器核心")
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, ae := range avifEncoderOptions {
								enc := ae
								OptionChip(
									enc.Name,
									func() bool {
										_ = a.imgStateSig.Get()
										return a.imgOpts.AvifEncoder == enc.Value
									},
									nil,
									func() {
										a.imgOpts.AvifEncoder = enc.Value
										bumpSig(a.imgStateSig)
									},
								)
							}
						})
						ui.Text("质量 60 为 libavif 官方默认档；速度 10 最快，调低仅省约 5% 体积但慢数倍，批处理建议保持 10。").Style(s.FontSize(11), s.TextColor(colTextMuted))
					})

				case "heic":
					ui.Column().Style(s.Gap(10)).Children(func() {
						SectionLabel(func() string {
							return fmt.Sprintf("HEIC 图像质量: %d", int(a.imgHeicQualitySig.Get()))
						})
						ui.Slider(a.imgHeicQualitySig, 1, 100).OnChange(func() {
							a.imgOpts.HeicQuality = int(a.imgHeicQualitySig.Peek())
						})
						ui.Checkbox(a.imgHeicLosslessSig, "无损压缩 (Lossless)").OnChange(func() {
							a.imgOpts.HeicLossless = a.imgHeicLosslessSig.Peek()
						})
						ui.Text("质量 60 ≈ JPG 95 同档画质、体积约减半。").Style(s.FontSize(11), s.TextColor(colTextMuted))
					})

				case "jxl":
					ui.Column().Style(s.Gap(10)).Children(func() {
						SectionLabel(func() string {
							return fmt.Sprintf("JPEG XL 图像质量: %d", int(a.imgJxlQualitySig.Get()))
						})
						ui.Slider(a.imgJxlQualitySig, 1, 100).OnChange(func() {
							a.imgOpts.JxlQuality = int(a.imgJxlQualitySig.Peek())
						})
						ui.Checkbox(a.imgJxlLosslessSig, "无损压缩 (Lossless)").OnChange(func() {
							a.imgOpts.JxlLossless = a.imgJxlLosslessSig.Peek()
						})
						ui.Text("质量 90 为官方「视觉无损」默认档；无损模式完全还原像素。").Style(s.FontSize(11), s.TextColor(colTextMuted))
					})

				case "ico", "icns":
					ui.Row().Style(s.Padding(8, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("图标条目尺寸自动生成，无需额外配置参数。").
							Style(s.FontSize(11), s.TextColor(colTextMuted))
					})

				default:
					ui.Row().Style(s.Padding(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("此格式采用标准压缩算法，无需额外配置参数。").
							Style(s.FontSize(11), s.TextColor(colTextMuted))
					})
				}
			})
		})
	})
}

func (a *App) viewImageFolder() {
	srcDragSig := ui.NewSignal(false)
	folderBusy := func() bool {
		_ = a.imgStateSig.Get()
		return a.folderIsProcessing
	}

	ui.Column().Style(s.Gap(14)).Children(func() {
		// 1. Source Folder & Save Destination Card
		Card("文件夹与存储策略", IconFolder, nil, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// 源文件夹拖拽与选择
				srcDropZone := ui.Row().
					Style(
						s.Padding(12, 14), s.Radius(6),
						s.Align(s.Center), s.Justify(s.SpaceBetween),
						s.Dynamic(func() s.Attr {
							if srcDragSig.Get() {
								return s.Of(s.Background(colAccentSoft), s.BorderWidth(2), s.BorderColor(colAccent))
							}
							return s.Of(s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder))
						}),
					).
					OnFileDrop(func(dropped []string) {
						srcDragSig.Set(false)
						if a.folderIsProcessing || len(dropped) == 0 {
							return
						}
						path := dropped[0]
						if fi, err := os.Stat(path); err == nil {
							if fi.IsDir() {
								a.setFolderSrc(path)
							} else {
								a.setFolderSrc(filepath.Dir(path))
							}
						}
					}).
					OnFileDragOver(func(over bool) {
						srcDragSig.Set(over && !a.folderIsProcessing)
					})

				srcDropZone.Children(func() {
					ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("源文件夹 (支持拖拽文件夹至此处)").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colText))
						ui.Text(func() string {
							_ = a.imgStateSig.Get()
							if a.folderSrcPath == "" {
								return "尚未选择文件夹 (请点击右侧选择或拖入)"
							}
							return a.folderSrcPath
						}).Style(
							s.FontSize(11), s.Font("monospace"), s.MaxLines(1),
							s.TextColor(func() s.Color {
								_ = a.imgStateSig.Get()
								if a.folderSrcPath != "" {
									return colAccentText()
								}
								return colTextMuted()
							}),
						)
					})

					ui.Button("选择源文件夹").Disabled(folderBusy).OnClick(func() {
						go func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Title:     "选择待转换图片所在的源文件夹",
								Directory: true,
							})
							if err == nil && len(paths) > 0 {
								a.update(func() {
									a.setFolderSrc(paths[0])
								}, a.imgStateSig)
							}
						}()
					})
				})

				// 存储模式切换：另存到新目录 vs 直接替换原文件
				SectionLabel("输出目标与存储模式")
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					OptionChip(
						"另存至指定新目录 (推荐)",
						func() bool {
							_ = a.imgStateSig.Get()
							return !a.folderReplaceOrig
						},
						folderBusy,
						func() {
							a.folderReplaceOrig = false
							bumpSig(a.imgStateSig)
						},
					)
					OptionChipDanger(
						"直接替换原文件 (原图将被删除/覆盖)",
						func() bool {
							_ = a.imgStateSig.Get()
							return a.folderReplaceOrig
						},
						folderBusy,
						func() {
							a.folderReplaceOrig = true
							bumpSig(a.imgStateSig)
						},
					)
				})

				// 针对模式展开的配置项
				ui.Show(func() bool {
					_ = a.imgStateSig.Get()
					return !a.folderReplaceOrig
				}, func() {
					// 另存模式下的目标目录和保持目录树
					ui.Row().
						Style(s.Padding(10, 12), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center), s.Justify(s.SpaceBetween)).
						Children(func() {
							ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Text("转换后图片保存目录").Style(s.FontSize(11), s.TextColor(colTextMuted))
									ui.Show(func() bool {
										_ = a.imgStateSig.Get()
										return a.folderSrcPath != "" && !a.folderOutCustom
									}, func() {
										PillBadge("默认原目录旁")
									})
								})
								ui.Text(func() string {
									_ = a.imgStateSig.Get()
									if a.folderOutPath != "" {
										return a.folderOutPath
									}
									if a.folderSrcPath != "" {
										return a.folderSrcPath + "_converted"
									}
									return "默认存至: 原目录同级 [原文件夹名]_converted"
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colText), s.MaxLines(1))
							})

							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Show(func() bool {
									_ = a.imgStateSig.Get()
									return a.folderOutCustom && a.folderSrcPath != ""
								}, func() {
									ui.Button("恢复默认").Disabled(folderBusy).OnClick(func() {
										a.folderOutPath = a.folderSrcPath + "_converted"
										a.folderOutCustom = false
										bumpSig(a.imgStateSig)
									})
								})

								ui.Button("更改保存目录").Disabled(folderBusy).OnClick(func() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Title:     "选择全量图片保存目录",
											Directory: true,
										})
										if err == nil && len(paths) > 0 {
											a.update(func() {
												a.folderOutPath = paths[0]
												a.folderOutCustom = true
											}, a.imgStateSig)
										}
									}()
								})
							})
						})

					ui.Checkbox(a.folderKeepTreeSig, "保持原有的子目录层级结构 (镜像目录树)").OnChange(func() {
						a.folderKeepTree = a.folderKeepTreeSig.Peek()
					})
				}, func() {
					// 替换模式下的警告提示
					AlertBanner(BadgeDanger, "高风险提示：直接替换原文件模式", "1. 与目标格式同名的文件将被直接覆盖写入。\n2. 格式变更的旧文件（如原 PNG 转 WebP 成功后）原文件将被永久删除。\n3. 此操作不可撤销，请务必确认重要原图已做好备份。", nil)
				})
			})
		})

		// 2. Filter & Skip Strategy Card
		Card("遍历与过滤规则", nil, nil, func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(20), s.Wrap(true)).Children(func() {
					ui.Checkbox(a.folderRecursiveSig, "递归遍历所有子文件夹 (深度扫描)").OnChange(func() {
						a.folderRecursive = a.folderRecursiveSig.Peek()
					})
					ui.Checkbox(a.folderSkipSameSig, "跳过同格式文件的重新压缩 (另存时直接复制，替换时跳过)").OnChange(func() {
						a.folderSkipSame = a.folderSkipSameSig.Peek()
					})
				})
				ui.Text("开启后：另存新目录时对同格式图片直接快速复制（零画质损失）；替换模式下则完全跳过。").
					Style(s.FontSize(11), s.TextColor(colTextMuted))
				ui.Text("遇到不受支持的文件格式或损坏图片时自动跳过，不会中断整体任务。").
					Style(s.FontSize(11), s.TextColor(colTextMuted))
			})
		})

		// 3. Encoder Configuration Card (复用)
		a.renderEncoderSettingsCard()

		// 4. Execution & Progress Card
		Card("执行全量转换", nil, nil, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// 进度条与状态展示
				ui.Show(func() bool {
					_ = a.imgStateSig.Get()
					return a.folderShowProgress
				}, func() {
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Show(folderBusy, func() {
									ui.Spinner()
								})
								ui.Text(func() string {
									_ = a.imgStateSig.Get()
									return fmt.Sprintf("当前状态: %s", a.folderCurFile)
								}).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colAccentText))
							})
							ui.Text(func() string {
								_ = a.imgStateSig.Get()
								return fmt.Sprintf("%d / %d (%d%%)", a.folderDoneCount, a.folderTotalCount, a.folderProgress)
							}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText))
						})
						ui.ProgressBar(func() float64 {
							_ = a.imgStateSig.Get()
							return float64(a.folderProgress) / 100.0
						})

						// 统计数量徽标
						ui.Row().Style(s.Gap(8), s.Wrap(true), s.Padding(4, 0, 0, 0)).Children(func() {
							StatusBadge(func() string {
								_ = a.imgStateSig.Get()
								return fmt.Sprintf("成功 %d", a.folderSuccessCount)
							}, BadgeSuccess)
							ui.Show(func() bool {
								_ = a.imgStateSig.Get()
								return a.folderCopiedCount > 0
							}, func() {
								StatusBadge(func() string {
									_ = a.imgStateSig.Get()
									return fmt.Sprintf("直通复制 %d", a.folderCopiedCount)
								}, BadgeAccent)
							})
							ui.Show(func() bool {
								_ = a.imgStateSig.Get()
								return a.folderSkippedCount > 0
							}, func() {
								StatusBadge(func() string {
									_ = a.imgStateSig.Get()
									return fmt.Sprintf("跳过 %d", a.folderSkippedCount)
								}, BadgeNeutral)
							})
							StatusBadge(func() string {
								_ = a.imgStateSig.Get()
								return fmt.Sprintf("失败 %d", a.folderFailCount)
							}, BadgeDanger)
						})
					})
				})

				// 开始按钮
				ui.Row().Style(s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(func() {
					disabled := func() bool {
						_ = a.imgStateSig.Get()
						return a.folderIsProcessing || a.folderSrcPath == ""
					}
					ui.Show(func() bool {
						_ = a.imgStateSig.Get()
						return a.folderReplaceOrig
					}, func() {
						DangerActionButton("开始全量替换原文件", 200, 36, disabled, func() {
							a.folderConfirmModal = true
							setIfChanged(a.folderConfirmModalSig, true)
						})
					}, func() {
						ui.PrimaryButton("开始全量批量转换").
							Style(s.Width(200), s.Height(36)).
							Disabled(disabled).
							OnClick(func() {
								a.startFolderBatchTransform()
							})
					})
				})
			})
		})

		// 5. 危险操作确认弹窗
		a.renderFolderConfirmModal()
	})
}

func (a *App) renderFolderConfirmModal() {
	ui.Watch(a.folderConfirmModalSig.Get, func(open, _ bool) {
		a.folderConfirmModal = open
	})

	ui.Dialog(a.folderConfirmModalSig, func(panel ui.Element) {
		ModalShell(440, func() {
			// 头部
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(IconWarn).Style(s.Width(18), s.Height(18), s.TextColor(colDanger))
				ui.Text("全量替换原文件确认").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colDanger))
			})

			// 提示正文
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text("您即将以「直接替换原文件」模式批量转换以下目录中的所有图片：").
					Style(s.FontSize(12), s.TextColor(colText))

				ui.Text(func() string {
					_ = a.imgStateSig.Get()
					return a.folderSrcPath
				}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText), s.MaxLines(2))

				ui.Text("重要须知：\n1. 与目标格式扩展名相同的文件将被直接覆盖写入。\n2. 格式变更的旧文件（如原 PNG 转为 WebP 成功后）将被永久删除。\n3. 此操作不可撤销，请务必确认重要数据已做好备份。").
					Style(s.FontSize(11), s.TextColor(colTextMuted))
			})

			// 底部按钮
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button("取消").OnClick(func() {
					a.folderConfirmModal = false
					setIfChanged(a.folderConfirmModalSig, false)
				})
				DangerButton("我已知晓风险，确认替换", nil, func() {
					a.folderConfirmModal = false
					setIfChanged(a.folderConfirmModalSig, false)
					a.startFolderBatchTransform()
				})
			})
		})
	})
}

func (a *App) startFolderBatchTransform() {
	if a.folderIsProcessing {
		return
	}
	c := ui.Current()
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
	bumpSig(a.imgStateSig)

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
			a.updateSignals(func() {
				a.folderProgress = pct
				a.folderDoneCount = done
				a.folderTotalCount = total
				a.folderCurFile = filepath.Base(current)
			}, a.imgStateSig)
		})

		a.updateSignals(func() {
			a.folderIsProcessing = false
			if err != nil {
				return
			}
			a.folderSuccessCount = res.SuccessFiles
			a.folderCopiedCount = res.CopiedFiles
			a.folderFailCount = res.FailedFiles
			a.folderSkippedCount = res.SkippedFiles
			a.folderCurFile = "全量转换完成"
		}, a.imgStateSig)

		if err != nil {
			a.Toast(fmt.Sprintf("批量转换失败: %v", err))
			return
		}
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
	}()
}

func (a *App) syncCropTempSignals() {
	setIfChanged(a.imgCropTempXSig, float64(a.imgCropTempX))
	setIfChanged(a.imgCropTempYSig, float64(a.imgCropTempY))
	setIfChanged(a.imgCropTempWSig, float64(a.imgCropTempW))
	setIfChanged(a.imgCropTempHSig, float64(a.imgCropTempH))
	bumpSig(a.imgCropDragSig)
}

func (a *App) clampCropTemp() {
	if a.imgCropOrigW <= 0 || a.imgCropOrigH <= 0 {
		return
	}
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
		a.imgCropTempX = max(a.imgCropOrigW-a.imgCropTempW, 0)
	}
	if a.imgCropTempY+a.imgCropTempH > a.imgCropOrigH {
		a.imgCropTempY = max(a.imgCropOrigH-a.imgCropTempH, 0)
	}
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
	a.syncSignals()
	bumpSig(a.imgStateSig)
	bumpSig(a.imgCropDragSig)
}

func (a *App) openCropModal() {
	c := ui.Current()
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
	a.clampCropTemp()

	a.imgCropModalOpen = true
	a.syncCropTempSignals()
	setIfChanged(a.imgCropModalOpenSig, true)
	bumpSig(a.imgStateSig)
}

type cropModalKey struct {
	thumb *ui.Bitmap
	origW int
	origH int
}

func (a *App) renderCropModal() {
	ui.Watch(a.imgCropModalOpenSig.Get, func(open, _ bool) {
		a.imgCropModalOpen = open
	})

	ui.Dialog(a.imgCropModalOpenSig, func(panel ui.Element) {
		ui.DynamicOn(func() cropModalKey {
			_ = a.imgStateSig.Get()
			var thumb *ui.Bitmap
			if len(a.imgThumbs) > 0 {
				thumb = a.imgThumbs[0]
			}
			return cropModalKey{thumb: thumb, origW: a.imgCropOrigW, origH: a.imgCropOrigH}
		}, func(key cropModalKey) {
			if key.thumb == nil {
				return
			}

			a.clampCropTemp()
			thumb := key.thumb
			origW := float32(max(key.origW, 1))
			origH := float32(max(key.origH, 1))
			maxW, maxH := float32(480), float32(260)
			scale := min(maxW/origW, maxH/origH)
			dispW := origW * scale
			dispH := origH * scale

			ModalShell(520, func() {
				// 1. Header
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(IconImage).Style(s.Width(18), s.Height(18), s.TextColor(colAccentText))
						ui.Text("自由裁剪可视选区").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText))
					})
					PillBadge(fmt.Sprintf("原图 %d × %d px", a.imgCropOrigW, a.imgCropOrigH))
				})

				// 2. Interactive Preview Canvas
				ui.Row().
					Style(s.Justify(s.Center)).
					Children(func() {
						board := ui.Box().
							Style(
								s.Width(dispW), s.Height(dispH), s.Radius(8),
								s.Background(s.Hex("#0f172a")), s.Overflow(s.Clip),
								s.Dynamic(func() s.Attr {
									_ = a.imgCropDragSig.Get()
									if a.imgCropDragMode == 1 {
										return s.Cursor(s.CursorGrab)
									}
									if a.imgCropDragMode == 2 {
										return s.Cursor(s.CursorResizeNWSE)
									}
									return s.Cursor(s.CursorCrosshair)
								}),
							)

						// 平滑连续拖拽事件处理器 (支持选区平移、右下角手柄缩放、空白处框选)
						board.OnPointer(func(ev ui.PointerEvent) {
							switch ev.Kind {
							case ui.PointerPress:
								if ev.Button != 0 {
									return
								}
								boxX := float32(a.imgCropTempX) * scale
								boxY := float32(a.imgCropTempY) * scale
								boxW := float32(a.imgCropTempW) * scale
								boxH := float32(a.imgCropTempH) * scale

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
									bumpSig(a.imgCropDragSig)
									return
								}

								// 检查是否点在选区框内部 (平移拖动模式)
								if ev.X >= boxX && ev.X <= boxX+boxW && ev.Y >= boxY && ev.Y <= boxY+boxH {
									a.imgCropDragMode = 1 // Move Box
									bumpSig(a.imgCropDragSig)
									return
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
								a.clampCropTemp()
								a.syncCropTempSignals()

							case ui.PointerMove:
								if a.imgCropDragMode == 0 {
									return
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
									a.syncCropTempSignals()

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
									a.syncCropTempSignals()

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
										a.syncCropTempSignals()
									}
								}

							case ui.PointerRelease, ui.PointerCancel:
								a.imgCropDragMode = 0
								bumpSig(a.imgCropDragSig)
							}
						})

						board.Children(func() {
							// 原图底图
							ui.Image(thumb).Style(s.Width(dispW), s.Height(dispH))

							// 半透明暗色蒙层
							ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0.5)))

							// 高亮选区框 (内含微调虚线与九宫格)
							ui.Box().
								Style(
									s.Position(s.Absolute),
									s.Left(func() float32 { return float32(a.imgCropTempXSig.Get()) * scale }),
									s.Top(func() float32 { return float32(a.imgCropTempYSig.Get()) * scale }),
									s.Width(func() float32 { return float32(a.imgCropTempWSig.Get()) * scale }),
									s.Height(func() float32 { return float32(a.imgCropTempHSig.Get()) * scale }),
									s.BorderWidth(2), s.BorderColor(s.Hex("#3b82f6")),
									s.Background(s.RGBA(59, 130, 246, 0.12)), s.Cursor(s.CursorGrab),
								).
								Children(func() {
									// 九宫格参考线
									ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(33.3)), s.Top(0), s.Bottom(0), s.Width(1), s.Background(s.RGBA(255, 255, 255, 0.3)))
									ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(66.6)), s.Top(0), s.Bottom(0), s.Width(1), s.Background(s.RGBA(255, 255, 255, 0.3)))
									ui.Box().Style(s.Position(s.Absolute), s.Top(s.Percent(33.3)), s.Left(0), s.Right(0), s.Height(1), s.Background(s.RGBA(255, 255, 255, 0.3)))
									ui.Box().Style(s.Position(s.Absolute), s.Top(s.Percent(66.6)), s.Left(0), s.Right(0), s.Height(1), s.Background(s.RGBA(255, 255, 255, 0.3)))

									// 右下角拖动手柄 (Resize Handle)
									ui.Box().
										Style(s.Position(s.Absolute), s.Right(-4), s.Bottom(-4), s.Width(12), s.Height(12), s.Radius(3), s.Background(s.Hex("#ffffff")), s.BorderWidth(2), s.BorderColor(colAccent), s.Cursor(s.CursorResizeNWSE))
								})
						})
					})

				// 交互指引提示
				ui.Row().Style(s.Justify(s.Center)).Children(func() {
					ui.Text("选区内拖动可平移，拖拽右下角手柄可缩放，空白处拖拽可重新框选。").
						Style(s.FontSize(11), s.TextColor(colTextMuted))
				})

				// 3. 预设比例快捷按钮
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text("快捷预设:").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextMuted))

					// 1:1
					ui.Button("1:1 正方").OnClick(func() {
						side := min(a.imgCropOrigW, a.imgCropOrigH)
						a.imgCropTempW = side
						a.imgCropTempH = side
						a.imgCropTempX = (a.imgCropOrigW - side) / 2
						a.imgCropTempY = (a.imgCropOrigH - side) / 2
						a.syncCropTempSignals()
					})
					// 4:3
					ui.Button("4:3 标准").OnClick(func() {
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
						a.syncCropTempSignals()
					})
					// 16:9
					ui.Button("16:9 宽屏").OnClick(func() {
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
						a.syncCropTempSignals()
					})
					// 80% 居中
					ui.Button("居中 80%").OnClick(func() {
						w := int(float64(a.imgCropOrigW) * 0.8)
						h := int(float64(a.imgCropOrigH) * 0.8)
						a.imgCropTempW = w
						a.imgCropTempH = h
						a.imgCropTempX = (a.imgCropOrigW - w) / 2
						a.imgCropTempY = (a.imgCropOrigH - h) / 2
						a.syncCropTempSignals()
					})
					// 100% 全图
					ui.Button("全选 100%").OnClick(func() {
						a.imgCropTempX = 0
						a.imgCropTempY = 0
						a.imgCropTempW = a.imgCropOrigW
						a.imgCropTempH = a.imgCropOrigH
						a.syncCropTempSignals()
					})
				})

				// 4. 精细微调滑块 (起点与尺寸)
				maxCropW := max(a.imgCropOrigW, 1)
				minCropW := min(10, maxCropW)
				maxCropH := max(a.imgCropOrigH, 1)
				minCropH := min(10, maxCropH)

				ui.Column().Style(s.Gap(8), s.Padding(4, 0)).Children(func() {
					// X, Y
					ui.Row().Style(s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text("起点 X 偏移").Style(s.FontSize(11), s.TextColor(colTextMuted))
								ui.Text(func() string {
									return fmt.Sprintf("%d px", int(a.imgCropTempXSig.Get()))
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colText))
							})
							ui.Slider(a.imgCropTempXSig, 0, float64(maxCropW)).OnChange(func() {
								x := int(a.imgCropTempXSig.Peek())
								maxX := max(a.imgCropOrigW-a.imgCropTempW, 0)
								if x > maxX {
									x = maxX
								}
								a.imgCropTempX = x
								setIfChanged(a.imgCropTempXSig, float64(x))
							})
						})

						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text("起点 Y 偏移").Style(s.FontSize(11), s.TextColor(colTextMuted))
								ui.Text(func() string {
									return fmt.Sprintf("%d px", int(a.imgCropTempYSig.Get()))
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colText))
							})
							ui.Slider(a.imgCropTempYSig, 0, float64(maxCropH)).OnChange(func() {
								y := int(a.imgCropTempYSig.Peek())
								maxY := max(a.imgCropOrigH-a.imgCropTempH, 0)
								if y > maxY {
									y = maxY
								}
								a.imgCropTempY = y
								setIfChanged(a.imgCropTempYSig, float64(y))
							})
						})
					})

					// Width, Height
					ui.Row().Style(s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text("选区宽度").Style(s.FontSize(11), s.TextColor(colTextMuted))
								ui.Text(func() string {
									return fmt.Sprintf("%d px", int(a.imgCropTempWSig.Get()))
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText))
							})
							ui.Slider(a.imgCropTempWSig, float64(minCropW), float64(maxCropW)).OnChange(func() {
								a.imgCropTempW = int(a.imgCropTempWSig.Peek())
								if a.imgCropTempX+a.imgCropTempW > a.imgCropOrigW {
									a.imgCropTempX = max(a.imgCropOrigW-a.imgCropTempW, 0)
									setIfChanged(a.imgCropTempXSig, float64(a.imgCropTempX))
								}
							})
						})

						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text("选区高度").Style(s.FontSize(11), s.TextColor(colTextMuted))
								ui.Text(func() string {
									return fmt.Sprintf("%d px", int(a.imgCropTempHSig.Get()))
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText))
							})
							ui.Slider(a.imgCropTempHSig, float64(minCropH), float64(maxCropH)).OnChange(func() {
								a.imgCropTempH = int(a.imgCropTempHSig.Peek())
								if a.imgCropTempY+a.imgCropTempH > a.imgCropOrigH {
									a.imgCropTempY = max(a.imgCropOrigH-a.imgCropTempH, 0)
									setIfChanged(a.imgCropTempYSig, float64(a.imgCropTempY))
								}
							})
						})
					})
				})

				// 5. Footer Actions
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("最终选区 %d × %d (起点 %d, %d)",
							int(a.imgCropTempWSig.Get()), int(a.imgCropTempHSig.Get()),
							int(a.imgCropTempXSig.Get()), int(a.imgCropTempYSig.Get()))
					}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colSuccess))

					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button("取消").OnClick(func() {
							a.imgCropModalOpen = false
							setIfChanged(a.imgCropModalOpenSig, false)
						})
						ui.PrimaryButton("确定应用裁剪").OnClick(func() {
							a.imgOpts.CropX = a.imgCropTempX
							a.imgOpts.CropY = a.imgCropTempY
							a.imgOpts.CropWidth = a.imgCropTempW
							a.imgOpts.CropHeight = a.imgCropTempH
							a.imgCropModalOpen = false
							a.syncSignals()
							bumpSig(a.imgStateSig)
							ui.Current().Toast(fmt.Sprintf("已设置裁剪选区: %d × %d", a.imgOpts.CropWidth, a.imgOpts.CropHeight))
						})
					})
				})
			})
		})
	})
}
