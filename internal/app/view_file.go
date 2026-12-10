package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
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

func (a *App) viewFile(c *ui.Context) {
	p := a.palette(c)

	ui.Column(c).Gap(14).Children(func() {
		PageHeader(c, "文件编解码", "本地文件 AES-256 原地加解密与哈希校验值计算", func() {
			if ui.Button(c, "重置本页").Disabled(a.fileIsProcessing).Clicked() {
				a.resetFileState()
				c.Toast("已重置文件编解码状态")
			}
		})

		// 1. Mode Card
		Card(c, "处理模式", IconFile, nil, func() {
			ui.Column(c).Gap(12).Children(func() {
				// Encrypt & Hash
				ui.Column(c).Gap(6).Children(func() {
					SectionLabel(c, "加密与哈希")
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, opt := range fileEncOptions {
							o := opt
							if OptionChip(c, o.Name, a.fileOpt == o.Value, a.fileIsProcessing) {
								a.fileOpt = o.Value
								a.fileOutText = ""
							}
						}
					})
				})

				// Decrypt
				ui.Column(c).Gap(6).Children(func() {
					SectionLabel(c, "解密与还原")
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, opt := range fileDecOptions {
							o := opt
							if OptionChip(c, o.Name, a.fileOpt == o.Value, a.fileIsProcessing) {
								a.fileOpt = o.Value
								a.fileOutText = ""
							}
						}
					})
				})

				// Secret Key field if encrypt or decrypt
				if a.fileOpt == "encrypt" || a.fileOpt == "decrypt" {
					ui.Column(c).
						Padding(10, 12).
						Radius(6).
						Background(p.SubPanel).
						Border(1, p.Border).
						Gap(6).
						Children(func() {
							ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "密钥 (Secret Key)").FontSize(11).Bold().TextColor(p.TextSecondary)
								eyeBtn := ui.ButtonBase(c).Padding(2, 6).Radius(4).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								if eyeBtn.Hovered() {
									eyeBtn.Background(p.SurfaceHover)
								}
								if eyeBtn.Clicked() {
									a.fileSecretVisible = !a.fileSecretVisible
								}
								eyeBtn.Children(func() {
									if a.fileSecretVisible {
										ui.Icon(c, IconEyeOff).Size(13, 13).TextColor(p.TextMuted)
										ui.Text(c, "隐藏").FontSize(11).TextColor(p.TextMuted)
									} else {
										ui.Icon(c, IconEye).Size(13, 13).TextColor(p.TextMuted)
										ui.Text(c, "显示").FontSize(11).TextColor(p.TextMuted)
									}
								})
							})

							input := ui.TextInput(c, &a.fileSecretKey).
								Placeholder("在此输入加解密密钥...").
								Font("monospace")
							if !a.fileSecretVisible {
								input.Password()
							}
						})
				}
			})
		})

		// 2. File Selection Card (Supports Drag and Drop & Browse)
		Card(c, "目标文件", IconFolder, nil, func() {
			dropZone := ui.Row(c).
				Padding(12, 14).
				Radius(6).
				Background(p.SubPanel).
				Border(1, p.Border).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Gap(12)

			if !a.fileIsProcessing {
				if files := dropZone.DroppedFiles(); len(files) > 0 {
					a.filePath = files[0]
					a.fileOutText = ""
					c.Toast("已选择文件: " + filepath.Base(files[0]))
				}
				if dropZone.FileDragOver() {
					dropZone.Border(2, p.Accent).Background(p.AccentSoft)
				}
			}

			dropZone.Children(func() {
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "支持直接将文件拖拽至此，或点击右侧选择").FontSize(11).TextColor(p.TextMuted)
					displayPath := a.filePath
					pathColor := p.Text
					if displayPath == "" {
						displayPath = "未选择任何文件"
						pathColor = p.TextMuted
					}
					ui.Text(c, displayPath).FontSize(12).Bold().Font("monospace").TextColor(pathColor).MaxLines(1)
				})

				if ui.Button(c, "浏览文件").Disabled(a.fileIsProcessing).Clicked() {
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
				}
			})
		})

		// 3. Progress Bar (if processing)
		if a.fileShowProgress {
			Card(c, "处理进度", nil, nil, func() {
				ui.Column(c).Gap(8).Children(func() {
					ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c)
							ui.Text(c, "正在处理中...").FontSize(12).TextColor(p.AccentText)
						})
						ui.Textf(c, "%d%%", a.fileProgress).FontSize(12).Bold().Font("monospace").TextColor(p.AccentText)
					})
					ui.Progress(c, float64(a.fileProgress)/100.0)
				})
			})
		}

		// 4. Output Result (for Hash modes)
		if a.fileOutText != "" {
			Card(c, "计算结果", IconCheck, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					PillBadge(c, fmt.Sprintf("LEN %d", len([]rune(a.fileOutText))))
					CopyButton(c, a.fileOutText)
				})
			}, func() {
				ui.TextArea(c, &a.fileOutText).
					ReadOnly(true).
					Height(80).
					Font("monospace")
			})
		}

		// 5. Execution Button
		ui.Row(c).Justify(ui.End).Padding(4, 0, 0).Children(func() {
			btn := ui.PrimaryButton(c, "开始处理").
				Width(180).
				Height(36).
				Disabled(a.fileIsProcessing || a.filePath == "")

			if btn.Clicked() {
				a.startFileProcessing(c)
			}
		})

		// Modal Confirmation for Encryption
		if a.fileConfirmModal {
			ui.Modal(c, &a.fileConfirmModal, func() {
				ModalShell(c, 420, func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, IconWarn).Size(20, 20).TextColor(p.Danger)
						ui.Text(c, "确认原地加密文件").FontSize(15).Bold().TextColor(p.Text)
					})

					ui.Text(c, "加密操作将直接覆盖原文件。如果密钥丢失，文件内容将无法找回，请确认密钥已妥善保管。").
						FontSize(12).
						TextColor(p.TextSecondary).
						Wrap()

					ui.Row(c).
						Padding(8, 10).
						Radius(6).
						Background(p.SubPanel).
						Border(1, p.Border).
						Children(func() {
							ui.Textf(c, "目标文件: %s", filepath.Base(a.filePath)).
								FontSize(11).
								Font("monospace").
								TextColor(p.Text)
						})

					ui.Row(c).Gap(8).Justify(ui.End).Padding(4, 0, 0).Children(func() {
						if ui.Button(c, "取消").Clicked() {
							a.fileConfirmModal = false
						}
						if DangerButton(c, "确认并加密", false) {
							a.fileConfirmModal = false
							a.executeFileEncrypt()
						}
					})
				})
			})
		}
	})
}

func (a *App) startFileProcessing(c *ui.Context) {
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
			if err != nil {
				a.Toast("文件加密失败: " + err.Error())
			} else {
				a.Toast("文件加密处理完成")
			}
		})
	}()
}

func (a *App) executeFileDecrypt() {
	a.fileIsProcessing = true
	a.fileShowProgress = true
	a.fileProgress = 0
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
			if err != nil {
				a.Toast("文件解密失败: " + err.Error())
			} else {
				a.Toast("文件解密处理完成")
			}
		})
	}()
}

func (a *App) executeFileHash() {
	a.fileIsProcessing = true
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
			if err != nil {
				a.Toast("哈希计算失败: " + err.Error())
			} else {
				a.fileOutText = res
				a.Toast("计算完成")
			}
		})
	}()
}
