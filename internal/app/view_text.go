package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type TextOption struct {
	Name  string
	Value string
	Group string
}

var textEncOptions = []TextOption{
	{Name: "AES-256", Value: "opensslAesEnc", Group: "加密"},
	{Name: "Base64", Value: "base64Enc", Group: "编码"},
	{Name: "URL", Value: "urlEnc", Group: "编码"},
	{Name: "Hex", Value: "hexEnc", Group: "编码"},
	{Name: "Octal", Value: "octEnc", Group: "编码"},
	{Name: "Unicode", Value: "unicodeEnc", Group: "编码"},
	{Name: "UTF-16", Value: "utf16Enc", Group: "编码"},
	{Name: "UPPER", Value: "upper", Group: "转换"},
	{Name: "MD5", Value: "md5", Group: "哈希"},
	{Name: "SHA-1", Value: "sha1", Group: "哈希"},
	{Name: "SHA-224", Value: "sha224", Group: "哈希"},
	{Name: "SHA-256", Value: "sha256", Group: "哈希"},
	{Name: "SHA-384", Value: "sha384", Group: "哈希"},
	{Name: "SHA-512", Value: "sha512", Group: "哈希"},
	{Name: "SHA-512/224", Value: "sha512_224", Group: "哈希"},
	{Name: "SHA-512/256", Value: "sha512_256", Group: "哈希"},
}

var textDecOptions = []TextOption{
	{Name: "AES-256", Value: "opensslAesDec", Group: "解密"},
	{Name: "Base64", Value: "base64Dec", Group: "解码"},
	{Name: "URL", Value: "urlDec", Group: "解码"},
	{Name: "Hex", Value: "hexDec", Group: "解码"},
	{Name: "Octal", Value: "octDec", Group: "解码"},
	{Name: "Unicode", Value: "unicodeDec", Group: "解码"},
	{Name: "UTF-16", Value: "utf16Dec", Group: "解码"},
	{Name: "lower", Value: "lower", Group: "转换"},
}

func isHashOpt(op string) bool {
	switch op {
	case "md5", "sha1", "sha224", "sha256", "sha384", "sha512", "sha512_224", "sha512_256":
		return true
	default:
		return false
	}
}

func textOptDisplayName(op string) string {
	for _, opt := range textEncOptions {
		if opt.Value == op {
			return opt.Name
		}
	}
	for _, opt := range textDecOptions {
		if opt.Value == op {
			return opt.Name
		}
	}
	return op
}

func (a *App) viewText() {
	curOptName := func() string {
		return textOptDisplayName(a.textOptSig.Get())
	}

	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("文本编解码", "对称加密、编码转换、大小写处理与消息摘要", func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				StatusBadge(curOptName, BadgeAccent)
				ui.Button("重置本页").OnClick(func() {
					a.resetTextState()
					ui.Current().Toast("已重置文本编解码状态")
				})
			})
		})

		// 1. Top Split: Input (Left) & Output (Right)
		ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
			// Left: Input Card (50% width)
			ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
				Card("输入源文本", IconText, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						PillBadge(func() string { return fmt.Sprintf("LEN %d", len([]rune(a.textInSig.Get()))) })
						ui.Button("清空").Disabled(func() bool { return a.textInSig.Get() == "" }).OnClick(func() {
							a.textIn = ""
							a.textInSig.Set("")
							ui.Current().Toast("已清空输入内容")
						})
					})
				}, func() {
					ui.TextArea(a.textInSig).
						Placeholder("在此粘贴或输入需要处理的文本内容...").
						Style(s.Height(160), s.Font("monospace")).
						OnChange(func() { a.textIn = a.textInSig.Peek() })
				})
			})

			// Right: Output Card (50% width)
			ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
				Card("处理结果", IconCheck, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						PillBadge(func() string { return fmt.Sprintf("LEN %d", len([]rune(a.textOutSig.Get()))) })
						ui.Button("回填到输入").Disabled(func() bool { return a.textOutSig.Get() == "" }).OnClick(func() {
							val := a.textOutSig.Peek()
							a.textIn = val
							a.textInSig.Set(val)
							ui.Current().Toast("结果已回填到输入框")
						})
						CopyButton(func() string { return a.textOutSig.Peek() })
					})
				}, func() {
					ui.TextArea(a.textOutSig).
						Placeholder("处理结果将在此显示...").ReadOnly(true).
						Style(s.Height(160), s.Font("monospace"))
				})
			})
		})

		// 2. Bottom: Operation & Configuration Card
		Card("转换算法与配置", nil, func() {
			StatusBadge(func() string { return "当前算法: " + curOptName() }, BadgeNeutral)
		}, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// Operation Buttons Grid
				ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
					// Encoder column
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(6)).Children(func() {
						SectionLabel("编码 / 加密 / 哈希")
						ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
							for _, opt := range textEncOptions {
								o := opt
								OptionChip(
									o.Name,
									func() bool { return a.textOptSig.Get() == o.Value },
									nil,
									func() {
										a.textOpt = o.Value
										a.textOptSig.Set(o.Value)
									},
								)
							}
						})
					})

					// Decoder column
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(6)).Children(func() {
						SectionLabel("解码 / 解密 / 转换")
						ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
							for _, opt := range textDecOptions {
								o := opt
								OptionChip(
									o.Name,
									func() bool { return a.textOptSig.Get() == o.Value },
									nil,
									func() {
										a.textOpt = o.Value
										a.textOptSig.Set(o.Value)
									},
								)
							}
						})
					})
				})

				// Hash HMAC Option
				ui.Show(func() bool { return isHashOpt(a.textOptSig.Get()) }, func() {
					ui.Row().
						Style(
							s.Padding(8, 12),
							s.Radius(6),
							s.Background(colSubPanel),
							s.BorderWidth(1),
							s.BorderColor(colBorder),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
						).
						Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text("附加 HMAC 签名").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colText))
								ui.Text("使用密钥对摘要进行消息认证").Style(s.FontSize(11), s.TextColor(colTextMuted))
							})
							ui.Checkbox(a.textCheckHmacSig, "启用").OnChange(func() {
								a.textCheckHmac = a.textCheckHmacSig.Peek()
							})
						})
				})

				// Secret Key Field (for AES or Hash+HMAC)
				ui.Show(func() bool {
					op := a.textOptSig.Get()
					return op == "opensslAesEnc" || op == "opensslAesDec" || (isHashOpt(op) && a.textCheckHmacSig.Get())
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
									next := !a.textSecretVisSig.Peek()
									a.textSecretVisible = next
									a.textSecretVisSig.Set(next)
								})
								eyeBtn.Children(func() {
									ui.Show(a.textSecretVisSig, func() {
										ui.Icon(IconEyeOff).Style(s.Width(13), s.Height(13), s.TextColor(colTextMuted))
										ui.Text("隐藏").Style(s.FontSize(11), s.TextColor(colTextMuted))
									}, func() {
										ui.Icon(IconEye).Style(s.Width(13), s.Height(13), s.TextColor(colTextMuted))
										ui.Text("显示").Style(s.FontSize(11), s.TextColor(colTextMuted))
									})
								})
							})

							ui.TextInput(a.textSecretKeySig).
								Placeholder("在此输入加解密或 HMAC 密钥...").
								Password(func() bool { return !a.textSecretVisSig.Get() }).
								Style(s.Font("monospace")).
								OnChange(func() { a.textSecretKey = a.textSecretKeySig.Peek() })
						})
				})

				// Actions Row
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Button("清空全部").OnClick(func() {
						a.textIn = ""
						a.textOut = ""
						a.textSecretKey = ""
						a.textInSig.Set("")
						a.textOutSig.Set("")
						a.textSecretKeySig.Set("")
						ui.Current().Toast("已重置所有文本与密钥")
					})

					ui.PrimaryButton("执行处理").Style(s.Width(148), s.Height(34)).OnClick(func() {
						a.executeTextTransform()
					})
				})
			})
		})
	})
}

func (a *App) executeTextTransform() {
	c := ui.Current()
	if strings.TrimSpace(a.textIn) == "" {
		c.Toast("请输入需要处理的文本")
		return
	}
	if a.textOpt == "" {
		c.Toast("请先选择一个操作")
		return
	}

	cs := a.cryptoSrv
	var res string
	var err error

	if isHashOpt(a.textOpt) && a.textCheckHmac {
		if a.textSecretKey == "" {
			c.Toast("使用 HMAC 请输入密钥")
			return
		}
		res, err = cs.Hmac(a.textIn, a.textSecretKey, a.textOpt)
	} else {
		switch a.textOpt {
		case "opensslAesEnc":
			if a.textSecretKey == "" {
				c.Toast("AES-256 加密需要输入密钥")
				return
			}
			res, err = cs.OpenSSLAesEnc(a.textIn, a.textSecretKey)
		case "opensslAesDec":
			if a.textSecretKey == "" {
				c.Toast("AES-256 解密需要输入密钥")
				return
			}
			res, err = cs.OpenSSLAesDec(a.textIn, a.textSecretKey)
		case "base64Enc":
			res = cs.Base64Enc(a.textIn)
		case "base64Dec":
			res = cs.Base64Dec(a.textIn)
		case "urlEnc":
			res = cs.UrlEnc(a.textIn)
		case "urlDec":
			res, err = cs.UrlDec(a.textIn)
		case "octEnc":
			res = cs.OctEnc(a.textIn)
		case "octDec":
			res = cs.OctDec(a.textIn)
		case "hexEnc":
			res = cs.HexEnc(a.textIn)
		case "hexDec":
			res = cs.HexDec(a.textIn)
		case "unicodeEnc":
			res = cs.UnicodeEnc(a.textIn)
		case "unicodeDec":
			res = cs.UnicodeDec(a.textIn)
		case "utf16Enc":
			res = cs.Utf16Enc(a.textIn)
		case "utf16Dec":
			res = cs.Utf16Dec(a.textIn)
		case "upper":
			res = cs.Upper(a.textIn)
		case "lower":
			res = cs.Lower(a.textIn)
		case "md5":
			res = cs.Md5(a.textIn)
		case "sha1":
			res = cs.Sha1(a.textIn)
		case "sha224":
			res = cs.Sha224(a.textIn)
		case "sha256":
			res = cs.Sha256(a.textIn)
		case "sha384":
			res = cs.Sha384(a.textIn)
		case "sha512":
			res = cs.Sha512(a.textIn)
		case "sha512_224":
			res = cs.Sha512_224(a.textIn)
		case "sha512_256":
			res = cs.Sha512_256(a.textIn)
		default:
			c.Toast("未知的操作选项")
			return
		}
	}

	if err != nil {
		c.Toast("处理失败: " + err.Error())
		return
	}

	a.textOut = res
	setIfChanged(a.textOutSig, res)
	c.Toast("处理完成")
}
