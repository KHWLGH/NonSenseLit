package app

import (
	"fmt"
	"os"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openSettings(tab int) {
	if tab < 0 || tab > 3 {
		tab = 0
	}
	a.settingsTab = tab
	a.recording = ""
	a.modal = modalSettings
	a.modelChanged()
}

func (a *App) settingsModalView(_ *ui.Theme, pal zinePalette) {
	card := ui.Row().Key("settings-modal").Style(
		s.Width(720), s.Height(540), s.Radius(10),
		s.Background(pal.modalBg), s.BorderWidth(1), s.BorderColor(pal.border),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Color: pal.shadow}), s.Overflow(s.Clip),
	)
	card.OnClick(func() {})
	if a.recording != "" {
		card.Focusable()
		card.AutoFocus()
		card.OnKey(func(e ui.KeyEvent) bool {
			if a.recording == "" {
				return false
			}
			if e.Key == ui.KeyEscape {
				a.recording = ""
				a.modelChanged()
				return true
			}
			if e.Key == ui.KeyUnknown {
				return true
			}
			id := a.recording
			a.recording = ""
			a.setKeyBinding(id, editor.Combo{Mods: e.Mods, Key: e.Key})
			return true
		})
	}

	card.Children(func() {
		nav := ui.Column().Key("settings-nav").Style(
			s.Width(172), s.Height(s.Fill), s.Background(pal.modalShellBg),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(pal.hairline),
			s.Padding(14, 10), s.Gap(4),
		)
		nav.Children(func() {
			ui.Text(i18n.T("设置")).Style(
				s.FontSize(14), s.FontWeight(650), s.TextColor(pal.text),
				s.Padding(2, 8, 10, 8),
			)

			tabs := []struct {
				idx   int
				label string
				icon  *ui.SVG
			}{
				{0, i18n.T("通用"), iconSettings},
				{1, i18n.T("外观与主题"), iconPalette},
				{2, i18n.T("图片管理"), iconImage},
				{3, i18n.T("快捷键与关于"), iconKeyboard},
			}
			for _, t := range tabs {
				tab := t
				active := a.settingsTab == tab.idx
				bg := s.Color{}
				fg := pal.textMuted
				ic := pal.textMuted
				weight := 450
				if active {
					bg = pal.accentSoft
					fg = pal.text
					ic = pal.accent
					weight = 600
				}
				el := ui.Row().Key(fmt.Sprintf("settings-tab-%d", tab.idx)).Style(
					s.Width(s.Fill), s.Height(32), s.PaddingX(10),
					s.Radius(6), s.Align(s.Center), s.Gap(8),
					s.Background(bg), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pal.surfaceHover)),
				)
				el.OnClick(func() {
					a.settingsTab = tab.idx
					a.recording = ""
					a.modelChanged()
				})
				el.Children(func() {
					iconView(tab.icon, 14, ic)
					ui.Text(tab.label).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg))
				})
			}

			ui.Spacer()
			ui.Text("NonSenseLit v"+Version).Style(
				s.FontSize(11), s.TextColor(pal.textSubtle), s.Padding(4, 8),
			)
		})

		content := ui.Column().Key("settings-content").Style(
			s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
		)
		content.Children(func() {
			hdr := ui.Row().Style(
				s.Width(s.Fill), s.Height(46), s.PaddingX(20),
				s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.hairline),
			)
			hdr.Children(func() {
				titles := []string{i18n.T("通用"), i18n.T("外观与主题"), i18n.T("图片管理"), i18n.T("快捷键与关于")}
				ui.Text(titles[a.settingsTab]).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.text))
				ui.Spacer()
				a.zineIconBtn("settings-close", iconX, "", false, i18n.T("关闭"), a.closeModal)
			})

			scroll := ui.ScrollView().Key("settings-scroll").Style(
				s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(16, 20),
			)
			scroll.Children(func() {
				ui.Dynamic(func() {
					a.watchModel()
					curPal := a.palette()
					col := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(16))
					col.Children(func() {
						switch a.settingsTab {
						case 0:
							a.settingsGeneralTab(curPal)
						case 1:
							a.settingsAppearanceTab(curPal)
						case 2:
							a.settingsImagesTab(curPal)
						case 3:
							a.settingsShortcutsAboutTab(curPal)
						}
					})
				})
			})
		})
	})
}

func (a *App) settingsRow(title, desc string, pal zinePalette, right func()) {
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(14), s.PaddingY(4))
	row.Children(func() {
		left := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2))
		left.Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(550), s.TextColor(pal.text))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(pal.textMuted), s.LineHeight(1.42), s.BreakAll(true))
			}
		})
		right()
	})
}

func (a *App) settingsSegment(key string, options [][2]string, active string, pal zinePalette, onPick func(string)) {
	row := ui.Row().Key(key).Style(
		s.Background(pal.surface), s.Radius(6), s.Padding(2), s.Gap(2),
		s.BorderWidth(1), s.BorderColor(pal.border),
	)
	row.Children(func() {
		for _, opt := range options {
			id, lbl := opt[0], opt[1]
			sel := id == active
			bg := s.Color{}
			fg := pal.textMuted
			weight := 450
			if sel {
				bg = pal.paper
				fg = pal.text
				weight = 600
			}
			btn := ui.Row().Key(key+"-"+id).Style(
				s.Height(24), s.PaddingX(9), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Background(bg), s.Cursor(s.CursorPointer),
			)
			btn.OnClick(func() { onPick(id) })
			btn.Children(func() {
				ui.Text(lbl).Style(s.FontSize(11.5), s.FontWeight(weight), s.TextColor(fg))
			})
		}
	})
}

func (a *App) settingsGeneralTab(pal zinePalette) {
	p := a.prefs
	if p == nil {
		return
	}
	a.settingsRow(i18n.T("界面语言"), i18n.T("切换界面显示语言"), pal, func() {
		opts := [][2]string{
			{"", i18n.T("跟随系统")},
			{"zh-CN", "简体中文"},
			{"zh-TW", "繁體中文"},
			{"en", "English"},
		}
		a.settingsSegment("set-lang", opts, p.Language, pal, func(v string) {
			a.setLanguage(v)
		})
	})

	a.settingsRow(i18n.T("自动保存"), i18n.T("编辑已有文件时自动写入磁盘，无需频繁手动保存"), pal, func() {
		a.zineSwitch("set-autosave", !p.NoAutosave, func() {
			p.NoAutosave = !p.NoAutosave
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("默认换行符"), i18n.T("新建或保存 Markdown 文档时使用的行尾格式"), pal, func() {
		opts := [][2]string{
			{"", i18n.T("自动")},
			{"lf", "LF"},
			{"crlf", "CRLF"},
		}
		a.settingsSegment("set-line-ending", opts, p.LineEnding, pal, func(v string) {
			p.LineEnding = v
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("中英文自动加空格"), i18n.T("输入时在汉字与拉丁字母/数字之间自动插入空格"), pal, func() {
		a.zineSwitch("set-autospace", p.AutoSpace, func() {
			p.AutoSpace = !p.AutoSpace
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("括号与引号自动配对"), i18n.T("输入 ( [ \" ` 等符号时自动补全闭合字符"), pal, func() {
		a.zineSwitch("set-autopair", !p.NoAutoPair, func() {
			p.NoAutoPair = !p.NoAutoPair
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("显示底部状态栏"), i18n.T("显示源码切换、保存状态、字数统计与换行符指示"), pal, func() {
		a.zineSwitch("set-statusbar", !p.StatusBarHidden, func() {
			p.StatusBarHidden = !p.StatusBarHidden
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("复制为纯文本"), i18n.T("向外部应用复制时去除 Markdown 标记"), pal, func() {
		a.zineSwitch("set-copyplain", p.CopyPlainText, func() {
			p.CopyPlainText = !p.CopyPlainText
			a.savePrefs()
		})
	})
}

func (a *App) settingsAppearanceTab(pal zinePalette) {
	p := a.prefs
	if p == nil {
		return
	}

	ui.Text(i18n.T("杂志纸墨主题")).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
	curTheme := a.activeThemeID()
	grid := ui.Row().Key("theme-cards").Style(s.Width(s.Fill), s.Gap(10))
	grid.Children(func() {
		for _, spec := range themeSpecs {
			sp := spec
			selected := curTheme == sp.id
			bdr := pal.border
			bdrW := float32(1)
			if selected {
				bdr = pal.accent
				bdrW = 2
			}
			card := ui.Column().Key("theme-card-"+sp.id).Style(
				s.Grow(1), s.MinWidth(0), s.Radius(8), s.Padding(10), s.Gap(6),
				s.Background(sp.pal.paper),
				s.BorderWidth(bdrW), s.BorderColor(bdr),
				s.Cursor(s.CursorPointer),
			)
			card.OnClick(func() {
				a.setTheme(sp.id)
			})
			card.Children(func() {
				preview := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6))
				preview.Children(func() {
					ui.Box().Style(s.Size(10), s.Radius(999), s.Background(sp.pal.accent))
					ui.Box().Style(s.Grow(1), s.Height(5), s.Radius(2), s.Background(sp.pal.text.Alpha(0.75)))
				})
				ui.Box().Style(s.Width(64), s.Height(4), s.Radius(2), s.Background(sp.pal.textMuted.Alpha(0.45)))
				ui.Text(sp.label).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(sp.pal.text), s.PaddingTop(4))
				ui.Text(i18n.T(sp.desc)).Style(s.FontSize(10.5), s.TextColor(sp.pal.textMuted), s.MaxLines(1))
			})
		}
	})

	a.settingsRow(i18n.T("正文字体"), i18n.T("文档编辑区使用的字体族"), pal, func() {
		opts := [][2]string{
			{"sans", i18n.T("无衬线")},
			{"serif", i18n.T("衬线")},
			{"mono", i18n.T("等宽")},
		}
		cur := p.Font
		if cur == "" {
			cur = "sans"
		}
		a.settingsSegment("set-font", opts, cur, pal, func(v string) {
			p.Font = v
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("页面宽度"), i18n.T("正文栏宽，可随时在视图菜单切换全宽"), pal, func() {
		opts := [][2]string{
			{"narrow", i18n.T("窄")},
			{"medium", i18n.T("适中")},
			{"wide", i18n.T("宽")},
			{"full", i18n.T("全宽")},
		}
		cur := p.Page
		if cur == "" {
			cur = "medium"
		}
		a.settingsSegment("set-pagewidth", opts, cur, pal, func(v string) {
			p.Page = v
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("字号"), fmt.Sprintf("%.0f px", p.ReadingSize()), pal, func() {
		row := ui.Row().Style(s.Align(s.Center), s.Gap(6))
		row.Children(func() {
			a.zineSmallBtn("font-minus", "A-", false, func() {
				next := p.ReadingSize() - 1
				if next < 12 {
					next = 12
				}
				p.FontSize = next
				a.savePrefs()
			})
			a.zineSmallBtn("font-plus", "A+", false, func() {
				next := p.ReadingSize() + 1
				if next > 26 {
					next = 26
				}
				p.FontSize = next
				a.savePrefs()
			})
		})
	})

	a.settingsRow(i18n.T("手绘批注动画"), i18n.T("打开含手绘标注（波浪线、圆圈、荧光笔等）的文档时绘制笔触"), pal, func() {
		a.zineSwitch("set-draw-annot", p.DrawAnnotations, func() {
			p.DrawAnnotations = !p.DrawAnnotations
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("代码块自动换行"), i18n.T("长代码行自动折行显示而非横向滚动"), pal, func() {
		a.zineSwitch("set-code-wrap", !p.CodeNoWrap, func() {
			p.CodeNoWrap = !p.CodeNoWrap
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("高级样式覆盖 (style.json)"), i18n.T("在配置目录编辑 style.json 精细定制纸张、标题、代码与表格配色"), pal, func() {
		row := ui.Row().Style(s.Align(s.Center), s.Gap(6))
		row.Children(func() {
			a.zineSmallBtn("style-open", i18n.T("打开文件"), false, func() {
				p := a.styleConfigPath()
				if p == "" {
					return
				}
				if _, err := os.Stat(p); os.IsNotExist(err) {
					_ = fsutil.WriteFileAtomic(p, []byte("{\n  \"light\": {},\n  \"dark\": {}\n}\n"), 0o644)
				}
				a.revealPath(p)
			})
			a.zineSmallBtn("style-reload", i18n.T("重载"), false, func() {
				a.checkStyleConfig(true)
				a.optionsRevision++
				a.modelChanged()
				a.notify("已重新加载 style.json")
			})
		})
	})
}

func (a *App) settingsImagesTab(pal zinePalette) {
	p := a.prefs
	if p == nil {
		return
	}

	mode := p.EffectiveImageInsertMode()
	a.settingsRow(
		i18n.T("图片插入策略"),
		i18n.T("“原位引用”直接引用项目内已有图片，不产生多余副本；“集中管理”统一复制到资源文件夹并自动去重。"),
		pal,
		func() {
			opts := [][2]string{
				{prefs.ImageInsertInPlace, i18n.T("原位引用")},
				{prefs.ImageInsertAssets, i18n.T("集中管理")},
			}
			a.settingsSegment("set-img-mode", opts, mode, pal, func(v string) {
				p.ImageInsertMode = v
				a.savePrefs()
			})
		},
	)

	if mode == prefs.ImageInsertInPlace {
		a.settingsRow(
			i18n.T("项目外图片自动复制"),
			i18n.T("当拖入或选择的图片位于当前项目文件夹之外时，自动复制到下方资源目录，避免断链"),
			pal,
			func() {
				a.zineSwitch("set-img-copy-ext", p.ImageCopyExternal, func() {
					p.ImageCopyExternal = !p.ImageCopyExternal
					a.savePrefs()
				})
			},
		)

		a.settingsRow(
			i18n.T("剪贴板截图保存位置"),
			i18n.T("原位引用模式下，粘贴剪贴板截图（无源文件路径）时的落盘位置"),
			pal,
			func() {
				opts := [][2]string{
					{prefs.ImageClipboardAssets, i18n.T("资源目录")},
					{prefs.ImageClipboardSameDir, i18n.T("文档同级目录")},
				}
				a.settingsSegment("set-img-clip", opts, p.EffectiveImageClipboardFallback(), pal, func(v string) {
					p.ImageClipboardFallback = v
					a.savePrefs()
				})
			},
		)
	}

	a.settingsRow(
		i18n.T("资源文件夹位置"),
		i18n.T("集中管理模式、项目外图片复制及剪贴板截图使用的相对目录"),
		pal,
		func() {
			opts := [][2]string{
				{prefs.ImageAssetsSubdir, "./assets"},
				{prefs.ImageAssetsFilename, "${name}.assets"},
				{prefs.ImageAssetsRoot, "/assets"},
			}
			a.settingsSegment("set-img-assets-style", opts, p.EffectiveImageAssetsStyle(), pal, func(v string) {
				p.ImageAssetsStyle = v
				a.savePrefs()
			})
		},
	)

	box := ui.Column().Style(
		s.Width(s.Fill), s.Padding(12), s.Radius(7),
		s.Background(pal.surface), s.BorderWidth(1), s.BorderColor(pal.border), s.Gap(4),
	)
	box.Children(func() {
		ui.Text(i18n.T("智能去重与路径重算")).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
		ui.Text(i18n.T("· 图片已在目标资源目录或存在内容完全一致的文件时自动复用，不重复拷贝。\n· 在侧边栏移动或重命名 Markdown 文档时，会自动重算原位图片的相对路径，绝不擅自搬动你的原始图片文件。\n· 远程图片缓存始终存于应用配置目录，绝不污染项目文件夹。")).Style(
			s.FontSize(11.5), s.TextColor(pal.textMuted), s.LineHeight(1.55),
		)
	})
}

func (a *App) settingsShortcutsAboutTab(pal zinePalette) {
	hdr := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center))
	hdr.Children(func() {
		ui.Text(i18n.T("快捷键（点击右侧按键以重新录制）")).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
		ui.Spacer()
		a.zineSmallBtn("keys-reset-all", i18n.T("恢复全部默认"), false, func() {
			a.resetKeyBinding("")
		})
	})

	list := ui.Column().Style(s.Width(s.Fill), s.Gap(4))
	list.Children(func() {
		for _, b := range bindings {
			bind := b
			isRec := a.recording == bind.id
			row := ui.Row().Key("keybind-"+bind.id).Style(
				s.Width(s.Fill), s.Height(30), s.PaddingX(8), s.Radius(5),
				s.Align(s.Center), s.Gap(8),
				s.Hover(s.Background(pal.surfaceHover)),
			)
			row.Children(func() {
				ui.Text(i18n.T(bind.label)).Style(s.FontSize(12.5), s.TextColor(pal.text), s.Grow(1))
				lbl := a.keyLabel(bind.id)
				if lbl == "" {
					lbl = i18n.T("未绑定")
				}
				if isRec {
					lbl = i18n.T("按下快捷键… (Esc 取消)")
				}
				btnBg := pal.kbdBg
				btnFg := pal.textMuted
				btnBdr := pal.kbdBorder
				if isRec {
					btnBg = pal.accentSoft
					btnFg = pal.accent
					btnBdr = pal.accent
				}
				keyBtn := ui.Row().Key("rec-"+bind.id).Style(
					s.Height(22), s.PaddingX(8), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
					s.Background(btnBg), s.BorderWidth(1), s.BorderColor(btnBdr),
					s.Cursor(s.CursorPointer),
				)
				keyBtn.OnClick(func() {
					if a.recording == bind.id {
						a.recording = ""
					} else {
						a.recording = bind.id
					}
					a.modelChanged()
				})
				keyBtn.Children(func() {
					ui.Text(lbl).Style(s.FontSize(11), s.TextColor(btnFg))
				})
			})
		}
	})

	about := ui.Column().Style(
		s.Width(s.Fill), s.MarginTop(10), s.Padding(14), s.Radius(8),
		s.Background(pal.surface), s.BorderWidth(1), s.BorderColor(pal.border), s.Gap(6),
	)
	about.Children(func() {
		ui.Text("NonSenseLit v"+Version).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.text))
		ui.Text(i18n.T("纯 Go 原生、零项目污染的 Typora 风格 Markdown 编辑器。灵感源自 Eve《ナンセンス文学》。")).Style(
			s.FontSize(12), s.TextColor(pal.textMuted), s.LineHeight(1.5),
		)
		ui.Text("MIT License · Attribution: NonSenseLit, ArcMD, MyGo Native UI, KaTeX (OFL/MIT), Lucide Icons (ISC), Textus & Opensource UI.").Style(
			s.FontSize(11), s.TextColor(pal.textSubtle), s.LineHeight(1.45),
		)
	})
}
