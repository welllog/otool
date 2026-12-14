package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type FileOption struct {
	Name  string
	Value string
}

var fileEncOptions = []FileOption{
	{Name: "AES-256 加密", Value: "encrypt"},
	{Name: "MD5", Value: "md5"},
	{Name: "SHA-1", Value: "sha1"},
	{Name: "SHA-224", Value: "sha224"},
	{Name: "SHA-256", Value: "sha256"},
	{Name: "SHA-384", Value: "sha384"},
	{Name: "SHA-512", Value: "sha512"},
}

var fileDecOptions = []FileOption{
	{Name: "AES-256 解密", Value: "decrypt"},
}

func (a *App) viewFile() {
	fileDragOver := ui.NewSignal(false)

	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("文件编解码", "本地文件 AES-256 原地加解密与哈希校验值计算", func() {
			ui.Button("重置本页").Disabled(a.fileIsProcessingSig).OnClick(func() {
				a.resetFileState()
				ui.Current().Toast("已重置文件编解码状态")
			})
		})

		// 1. Mode Card
		Card("处理模式", IconFile, nil, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// Encrypt & Hash
				ui.Column().Style(s.Gap(6)).Children(func() {
					SectionLabel("加密与哈希")
					ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
						for _, opt := range fileEncOptions {
							o := opt
							OptionChip(
								o.Name,
								func() bool { return a.fileOptSig.Get() == o.Value },
								a.fileIsProcessingSig.Get,
								func() {
									a.fileOpt = o.Value
									a.fileOutText = ""
									a.fileOptSig.Set(o.Value)
									a.fileOutTextSig.Set("")
								},
							)
						}
					})
				})

				// Decrypt
				ui.Column().Style(s.Gap(6)).Children(func() {
					SectionLabel("解密与还原")
					ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
						for _, opt := range fileDecOptions {
							o := opt
							OptionChip(
								o.Name,
								func() bool { return a.fileOptSig.Get() == o.Value },
								a.fileIsProcessingSig.Get,
								func() {
									a.fileOpt = o.Value
									a.fileOutText = ""
									a.fileOptSig.Set(o.Value)
									a.fileOutTextSig.Set("")
								},
							)
						}
					})
				})

				// Secret Key field if encrypt or decrypt
				ui.Show(func() bool {
					op := a.fileOptSig.Get()
					return op == "encrypt" || op == "decrypt"
				}, func() {
					ui.Column().
						Style(
							s.Padding(10, 12),
							s.Radius(6),
							s.Background(colSubPanel),
							s.BorderWidth(1),
							s.BorderColor(colBorder),
							s.Gap(6),
						).
						Children(func() {
							ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
								ui.Text("密钥 (Secret Key)").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
								eyeBtn := ui.ButtonBase().Style(
									s.Padding(2, 6),
									s.Radius(4),
									s.Gap(4),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
									s.Dynamic(func() s.Attr {
										return s.Hover(s.Background(pal().SurfaceHover))
									}),
								)
								eyeBtn.OnClick(func() {
									next := !a.fileSecretVisSig.Peek()
									a.fileSecretVisible = next
									a.fileSecretVisSig.Set(next)
								})
								eyeBtn.Children(func() {
									ui.Show(a.fileSecretVisSig, func() {
										ui.Icon(IconEyeOff).Style(s.Width(13), s.Height(13), s.TextColor(colTextMuted))
										ui.Text("隐藏").Style(s.FontSize(11), s.TextColor(colTextMuted))
									}, func() {
										ui.Icon(IconEye).Style(s.Width(13), s.Height(13), s.TextColor(colTextMuted))
										ui.Text("显示").Style(s.FontSize(11), s.TextColor(colTextMuted))
									})
								})
							})

							ui.TextInput(a.fileSecretKeySig).
								Placeholder("在此输入加解密密钥...").
								Password(func() bool { return !a.fileSecretVisSig.Get() }).
								Style(s.Font("monospace")).
								OnChange(func() { a.fileSecretKey = a.fileSecretKeySig.Peek() })
						})
				})
			})
		})

		// 2. File Selection Card (Supports Drag and Drop & Browse)
		Card("目标文件", IconFolder, nil, func() {
			dropZone := ui.Row().
				Style(
					s.Padding(12, 14),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(12),
					s.Dynamic(func() s.Attr {
						p := pal()
						if !a.fileIsProcessingSig.Get() && fileDragOver.Get() {
							return s.Of(s.BorderWidth(2), s.BorderColor(p.Accent), s.Background(p.AccentSoft))
						}
						return s.Of(s.BorderWidth(1), s.BorderColor(p.Border), s.Background(p.SubPanel))
					}),
				)

			dropZone.OnFileDragOver(func(over bool) {
				fileDragOver.Set(over && !a.fileIsProcessingSig.Peek())
			})
			dropZone.OnFileDrop(func(files []string) {
				fileDragOver.Set(false)
				if a.fileIsProcessingSig.Peek() || len(files) == 0 {
					return
				}
				a.filePath = files[0]
				a.fileOutText = ""
				a.filePathSig.Set(files[0])
				a.fileOutTextSig.Set("")
				ui.Current().Toast("已选择文件: " + filepath.Base(files[0]))
			})

			dropZone.Children(func() {
				ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("支持直接将文件拖拽至此，或点击右侧选择").Style(s.FontSize(11), s.TextColor(colTextMuted))
					ui.Text(func() string {
						if p := a.filePathSig.Get(); p != "" {
							return p
						}
						return "未选择任何文件"
					}).Style(
						s.FontSize(12),
						s.FontWeight(s.Bold),
						s.Font("monospace"),
						s.TextColor(func() s.Color {
							if a.filePathSig.Get() == "" {
								return pal().TextMuted
							}
							return pal().Text
						}),
						s.MaxLines(1),
					)
				})

				ui.Button("浏览文件").Disabled(a.fileIsProcessingSig).OnClick(func() {
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Title: "选择需要处理的文件",
						})
						if err == nil && len(paths) > 0 {
							a.update(func() {
								a.filePath = paths[0]
								a.fileOutText = ""
							})
						}
					}()
				})
			})
		})

		// 3. Progress Bar (if processing)
		ui.Show(a.fileShowProgressSig, func() {
			Card("处理进度", nil, nil, func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Spinner()
							ui.Text("正在处理中...").Style(s.FontSize(12), s.TextColor(colAccentText))
						})
						ui.Text(func() string {
							return fmt.Sprintf("%d%%", a.fileProgressSig.Get())
						}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText))
					})
					ui.ProgressBar(func() float64 { return float64(a.fileProgressSig.Get()) / 100.0 })
				})
			})
		})

		// 4. Output Result (for Hash modes)
		ui.Show(func() bool { return a.fileOutTextSig.Get() != "" }, func() {
			Card("计算结果", IconCheck, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					PillBadge(func() string { return fmt.Sprintf("LEN %d", len([]rune(a.fileOutTextSig.Get()))) })
					CopyButton(func() string { return a.fileOutTextSig.Peek() })
				})
			}, func() {
				ui.TextArea(a.fileOutTextSig).
					ReadOnly(true).
					Style(s.Height(80), s.Font("monospace"))
			})
		})

		// 5. Execution Button
		ui.Row().Style(s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(func() {
			ui.PrimaryButton("开始处理").
				Style(s.Width(180), s.Height(36)).
				Disabled(func() bool { return a.fileIsProcessingSig.Get() || a.filePathSig.Get() == "" }).
				OnClick(func() {
					a.startFileProcessing()
				})
		})

		// Modal Confirmation for Encryption
		ui.Watch(a.fileConfirmModalSig.Get, func(open, _ bool) {
			a.fileConfirmModal = open
		})
		ui.Dialog(a.fileConfirmModalSig, func(panel ui.Element) {
			ModalShell(420, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(IconWarn).Style(s.Width(20), s.Height(20), s.TextColor(colDanger))
					ui.Text("确认原地加密文件").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText))
				})

				ui.Text("加密操作将直接覆盖原文件。如果密钥丢失，文件内容将无法找回，请确认密钥已妥善保管。").
					Style(s.FontSize(12), s.TextColor(colTextSecondary))

				ui.Row().
					Style(s.Padding(8, 10), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder)).
					Children(func() {
						ui.Text(func() string {
							return fmt.Sprintf("目标文件: %s", filepath.Base(a.filePathSig.Get()))
						}).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colText))
					})

				ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Button("取消").OnClick(func() {
						a.fileConfirmModal = false
						a.fileConfirmModalSig.Set(false)
					})
					DangerButton("确认并加密", nil, func() {
						a.fileConfirmModal = false
						a.fileConfirmModalSig.Set(false)
						a.executeFileEncrypt()
					})
				})
			})
		})
	})
}

func (a *App) startFileProcessing() {
	if a.fileIsProcessing {
		return
	}
	c := ui.Current()
	if a.filePath == "" {
		c.Toast("请先选择需要处理的文件")
		return
	}

	if a.fileOpt == "encrypt" {
		if a.fileSecretKey == "" {
			c.Toast("请填写文件加密密钥")
			return
		}
		a.fileConfirmModal = true
		a.fileConfirmModalSig.Set(true)
		return
	}

	if a.fileOpt == "decrypt" {
		if a.fileSecretKey == "" {
			c.Toast("请填写文件解密密钥")
			return
		}
		a.executeFileDecrypt()
		return
	}

	// Hash calculation
	a.executeFileHash()
}

func (a *App) executeFileEncrypt() {
	a.fileIsProcessing = true
	a.fileShowProgress = true
	a.fileProgress = 0
	a.syncSignals()
	filePath := a.filePath
	secret := a.fileSecretKey

	go func() {
		err := a.cryptoSrv.EncryptFile(filePath, secret, func(pct int64) {
			a.update(func() {
				a.fileProgress = pct
			})
		})

		a.update(func() {
			a.fileIsProcessing = false
			a.fileShowProgress = false
		})
		if err != nil {
			a.Toast("文件加密失败: " + err.Error())
		} else {
			a.Toast("文件加密处理完成")
		}
	}()
}

func (a *App) executeFileDecrypt() {
	a.fileIsProcessing = true
	a.fileShowProgress = true
	a.fileProgress = 0
	a.syncSignals()
	filePath := a.filePath
	secret := a.fileSecretKey

	go func() {
		err := a.cryptoSrv.DecryptFile(filePath, secret, func(pct int64) {
			a.update(func() {
				a.fileProgress = pct
			})
		})

		a.update(func() {
			a.fileIsProcessing = false
			a.fileShowProgress = false
		})
		if err != nil {
			a.Toast("文件解密失败: " + err.Error())
		} else {
			a.Toast("文件解密处理完成")
		}
	}()
}

func (a *App) executeFileHash() {
	a.fileIsProcessing = true
	a.syncSignals()
	filePath := a.filePath
	op := a.fileOpt

	go func() {
		var res string
		var err error

		switch op {
		case "md5":
			res, err = a.cryptoSrv.Md5File(filePath)
		case "sha1":
			res, err = a.cryptoSrv.Sha1File(filePath)
		case "sha224":
			res, err = a.cryptoSrv.Sha224File(filePath)
		case "sha256":
			res, err = a.cryptoSrv.Sha256File(filePath)
		case "sha384":
			res, err = a.cryptoSrv.Sha384File(filePath)
		case "sha512":
			res, err = a.cryptoSrv.Sha512File(filePath)
		default:
			err = fmt.Errorf("未知哈希操作: %s", op)
		}

		a.update(func() {
			a.fileIsProcessing = false
			if err == nil {
				a.fileOutText = res
			}
		})
		if err != nil {
			a.Toast("哈希计算失败: " + err.Error())
		} else {
			a.Toast("计算完成")
		}
	}()
}
