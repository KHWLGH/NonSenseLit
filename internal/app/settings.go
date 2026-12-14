package app

import (
	"fmt"
	"os"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsTabPillMatch struct{}
type segmentPillMatch struct{ key string }

var (
	tabBodyTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 145 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
	})
	conditionalRowTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 110 * time.Millisecond,
		Height:       true,
		Opacity:      true,
	})
)

const (
	settingsTabGeneral    = 0
	settingsTabAppearance = 1
	settingsTabImages     = 2
	settingsTabShortcuts  = 3
	settingsTabAbout      = 4
)

type openSourceCredit struct {
	key     string
	name    string
	license string
	descZH  string
	descEN  string
	url     string
}

var openSourceCredits = []openSourceCredit{
	{
		key:     "arcmd",
		name:    "ArcMD",
		license: "MIT",
		descZH:  "上游项目基础与编辑器架构 · ArcMD contributors",
		descEN:  "Upstream foundation & editor architecture · ArcMD contributors",
		url:     "https://github.com/Ciao1019/ArcMD",
	},
	{
		key:     "mygo",
		name:    "MyGo",
		license: "MIT",
		descZH:  "纯 Go 原生窗口、GPU 界面与文本运行时 · MyGo contributors",
		descEN:  "Pure-Go native window, GPU UI & text runtime · MyGo contributors",
		url:     "https://github.com/egoist/mygo",
	},
	{
		key:     "katex",
		name:    "KaTeX",
		license: "SIL OFL 1.1 · MIT",
		descZH:  "内置数学公式字体（Main / Math / AMS / Size1）· Khan Academy & Design Science",
		descEN:  "Embedded math fonts (Main / Math / AMS / Size1) · Khan Academy & Design Science",
		url:     "https://github.com/KaTeX/KaTeX",
	},
	{
		key:     "textus",
		name:    "Textus",
		license: "MIT",
		descZH:  "图片卡片、公式呈现与编辑交互参考 · CatVinci Studio",
		descEN:  "Image figures, math & editing interaction reference · CatVinci Studio",
		url:     "https://github.com/CatVinci-Studio/Textus",
	},
	{
		key:     "opensourceui",
		name:    "Opensource UI",
		license: "MIT",
		descZH:  "手绘文字批注路径与动效参考（AnnotatedText）· Bidyut Kundu",
		descEN:  "Hand-drawn annotations port (AnnotatedText) · Bidyut Kundu",
		url:     "https://github.com/bidyut10/opensourceui",
	},
	{
		key:     "lucide",
		name:    "Lucide",
		license: "ISC · MIT",
		descZH:  "界面矢量图标（部分源自 Cole Bemis / Feather）· Lucide Contributors",
		descEN:  "Interface SVG icons (portions from Cole Bemis / Feather) · Lucide Contributors",
		url:     "https://lucide.dev",
	},
	{
		key:     "purego",
		name:    "PureGo",
		license: "Apache-2.0",
		descZH:  "无 cgo 原生系统库与 Objective-C 绑定 · ebitengine",
		descEN:  "CGO-free native OS & Objective-C bindings · ebitengine",
		url:     "https://github.com/ebitengine/purego",
	},
	{
		key:     "typesetting",
		name:    "go-text/typesetting",
		license: "Unlicense · BSD-3",
		descZH:  "跨平台字形塑形与字体解析引擎 · go-text contributors",
		descEN:  "Cross-platform text shaping & font engine · go-text contributors",
		url:     "https://github.com/go-text/typesetting",
	},
	{
		key:     "golang",
		name:    "Go & golang.org/x",
		license: "BSD-3-Clause",
		descZH:  "Go 标准库及 x/image、x/net、x/sys、x/text · The Go Authors",
		descEN:  "Go standard library & x/image, x/net, x/sys, x/text · The Go Authors",
		url:     "https://go.dev",
	},
}

func (a *App) openSettings(tab int) {
	if tab < settingsTabGeneral || tab > settingsTabAbout {
		tab = settingsTabGeneral
	}
	a.settingsTab = tab
	a.recording = ""
	a.modal = modalSettings
	a.modelChanged()
}

func (a *App) settingsModalView() {
	card := ui.Row().Key("settings-modal").Style(
		s.Width(700), s.Height(520), s.Radius(10),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		s.Shadow(func() s.BoxShadow {
			a.watchModel()
			return s.BoxShadow{Y: 20, Blur: 48, Color: a.palette().shadow}
		}),
		s.Overflow(s.Clip),
		modalCardTransition,
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(6)),
		s.Exit(s.Opacity(0), s.Scale(0.98), s.Y(4)),
	)
	card.OnClick(func() {})
	card.Focusable()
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
	ui.Effect(func() {
		a.watchModel()
		if a.recording != "" {
			card.Focus(ui.FocusOptions{PreventScroll: true})
		}
	})

	card.Children(func() {
		// Left cover-toned nav spine (separated by surface tone, matching native window softness).
		nav := ui.Column().Key("settings-nav").Style(
			s.Width(170), s.Height(s.Fill),
			s.Background(func() s.Color { a.watchModel(); return a.palette().modalShellBg }),
			s.Padding(18, 10, 12, 10), s.Gap(4),
			themeColorTransition,
		)
		nav.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				pal := a.palette()
				ui.Text(i18n.T("设置")).Style(
					s.FontSize(13.5), s.FontWeight(650), s.LetterSpacing(0.4),
					s.TextColor(pal.text), s.Padding(2, 10, 12, 10),
				)

				tabs := []struct {
					idx   int
					label string
					icon  *ui.SVG
				}{
					{settingsTabGeneral, tr("通用", "General"), iconSettings},
					{settingsTabAppearance, tr("外观与主题", "Appearance"), iconPalette},
					{settingsTabImages, tr("图片管理", "Images"), iconImage},
					{settingsTabShortcuts, tr("快捷键", "Shortcuts"), iconKeyboard},
					{settingsTabAbout, i18n.T("关于"), iconInfo},
				}
				for _, t := range tabs {
					tab := t
					active := a.settingsTab == tab.idx
					fg := pal.textMuted
					ic := pal.textMuted
					weight := 450
					if active {
						fg = pal.text
						ic = pal.accent
						weight = 600
					}
					el := ui.Row().Key(fmt.Sprintf("settings-tab-%d", tab.idx)).Style(
						s.Width(s.Fill), s.Height(32), s.PaddingX(10),
						s.Radius(6), s.Align(s.Center), s.Gap(8),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pal.surfaceHover)),
						s.Pressed(s.Scale(0.98)),
						controlTransition,
					)
					el.OnClick(func() {
						a.settingsTab = tab.idx
						a.recording = ""
						a.modelChanged()
					})
					el.Children(func() {
						if active {
							ui.Box().Key("settings-tab-pill").Style(
								s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
								s.Radius(6), s.Background(pal.accentSoft),
								ui.Animate(&ui.Transition{
									Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
									Position:  true,
									Size:      true,
									Colors:    true,
									Match:     settingsTabPillMatch{},
								}),
							).PassThrough(true)
						}
						iconView(tab.icon, 14, ic)
						ui.Text(tab.label).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg))
					})
				}
			})
		})

		// Right editorial content page (no horizontal header rule — separated by breathing room).
		content := ui.Column().Key("settings-content").Style(
			s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
		)
		content.Children(func() {
			hdr := ui.Row().Style(
				s.Width(s.Fill), s.Height(48), s.Padding(12, 18, 4, 24),
				s.Align(s.Center),
			)
			hdr.Children(func() {
				ui.Dynamic(func() {
					a.watchModel()
					pal := a.palette()
					titles := []string{
						tr("通用", "General"),
						tr("外观与主题", "Appearance"),
						tr("图片管理", "Images"),
						tr("快捷键", "Shortcuts"),
						i18n.T("关于"),
					}
					idx := a.settingsTab
					if idx < 0 || idx >= len(titles) {
						idx = 0
					}
					ui.Text(titles[idx]).Style(
						s.FontSize(14.5), s.FontWeight(650), s.LetterSpacing(0.2), s.TextColor(pal.text),
					)
					ui.Spacer()
					a.zineIconBtn("settings-close", iconX, "", false, i18n.T("关闭"), a.closeModal)
				})
			})

			scroll := ui.ScrollView().Key("settings-scroll").Style(
				s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(10, 24, 22, 24),
			)
			scroll.Children(func() {
				ui.DynamicOn(func() int {
					a.watchModel()
					return a.settingsTab
				}, func(tab int) {
					body := ui.Column().Key(fmt.Sprintf("settings-tab-body-%d", tab)).Style(
						s.Width(s.Fill), s.MinWidth(0), s.Gap(14),
						tabBodyTransition,
						s.Enter(s.Opacity(0), s.Y(4)),
					)
					body.Children(func() {
						ui.Dynamic(func() {
							a.watchModel()
							curPal := a.palette()
							switch tab {
							case settingsTabGeneral:
								a.settingsGeneralTab(curPal)
							case settingsTabAppearance:
								a.settingsAppearanceTab(curPal)
							case settingsTabImages:
								a.settingsImagesTab(curPal)
							case settingsTabShortcuts:
								a.settingsShortcutsTab(curPal)
							case settingsTabAbout:
								a.settingsAboutTab(curPal)
							}
						})
					})
				})
			})
		})
	})
}

// settingsAboutTab renders the concise editorial colophon and complete open-source acknowledgments.
func (a *App) settingsAboutTab(pal zinePalette) {
	// Concise colophon header.
	hero := ui.Row().Key("about-colophon").Style(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.PaddingBottom(4),
	)
	hero.Children(func() {
		// Minimal 3-stroke geometric 'N' badge matching resources/icon.png directly.
		badgeBg := s.Hex("#101218")
		pillarFg := s.Hex("#FAFBFD")
		slashFg := pal.accent
		if pal.id == prefs.ThemeBungaku {
			slashFg = s.Hex("#4B74FF")
		}
		emblem := ui.Box().Key("about-emblem").Style(
			s.Size(42), s.Shrink(0), s.Radius(10), s.Background(badgeBg),
			s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
			s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: pal.shadow.Alpha(0.32)}),
		)
		emblem.Children(func() {
			ui.Icon(iconBrandPillars).Style(s.Position(s.Absolute), s.Left(7), s.Top(7), s.Size(26), s.TextColor(pillarFg))
			ui.Icon(iconBrandSlash).Style(s.Position(s.Absolute), s.Left(7), s.Top(7), s.Size(26), s.TextColor(slashFg))
		})

		info := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3))
		info.Children(func() {
			titleRow := ui.Row().Style(s.Align(s.Center), s.Gap(7))
			titleRow.Children(func() {
				ui.Text("NonSenseLit").Style(
					s.FontSize(17), s.FontWeight(650), s.LetterSpacing(0.2), s.TextColor(pal.text),
				)
				ui.Box().Style(
					s.Padding(2, 7), s.Radius(4), s.Background(pal.surface),
				).Children(func() {
					ui.Text("v"+Version).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(pal.textMuted))
				})
				ui.Box().Style(
					s.Padding(2, 7), s.Radius(4), s.Background(pal.surface),
				).Children(func() {
					ui.Text("MIT").Style(s.FontSize(11), s.TextColor(pal.textMuted))
				})
			})
			ui.Text(tr("纯 Go 原生 Markdown 编辑器", "Pure-Go native Markdown editor")).Style(
				s.FontSize(12.5), s.TextColor(pal.textMuted),
			)
			ui.Text("Copyright © 2026 NonSenseLit & ArcMD contributors").Style(
				s.FontSize(11), s.TextColor(pal.textSubtle),
			)
		})
	})

	// Open-source acknowledgments.
	creditsSec := ui.Column().Key("about-credits").Style(s.Width(s.Fill), s.Gap(8), s.PaddingTop(2))
	creditsSec.Children(func() {
		ui.Text(tr("开源致谢", "Open-Source Acknowledgments")).Style(
			s.FontSize(12), s.FontWeight(600), s.LetterSpacing(0.3), s.TextColor(pal.textMuted),
		)

		badgeBg := pal.modalBg
		if pal.dark {
			badgeBg = pal.kbdBg
		}
		list := ui.Column().Style(
			s.Width(s.Fill), s.Radius(8), s.Background(pal.surface), s.Padding(4), s.Gap(1),
		)
		list.Children(func() {
			for _, item := range openSourceCredits {
				credit := item
				row := ui.Row().Key("about-credit-"+credit.key).Style(
					s.Width(s.Fill), s.MinWidth(0), s.Padding(7, 10), s.Radius(6),
					s.Align(s.Center), s.Gap(10),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pal.surfaceHover)),
					s.Pressed(s.Scale(0.99)),
					controlTransition,
				)
				row.OnClick(func() {
					a.openExternalURL(credit.url)
				})
				row.Children(func() {
					left := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2))
					left.Children(func() {
						ui.Text(credit.name).Style(
							s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text),
						)
						ui.Text(tr(credit.descZH, credit.descEN)).Style(
							s.FontSize(11), s.TextColor(pal.textMuted), s.LineHeight(1.35),
						)
					})

					right := ui.Row().Style(s.Shrink(0), s.Align(s.Center), s.Gap(6))
					right.Children(func() {
						ui.Box().Style(
							s.Padding(2, 6), s.Radius(4), s.Background(badgeBg),
						).Children(func() {
							ui.Text(credit.license).Style(s.FontSize(10.5), s.TextColor(pal.textMuted))
						})
						iconView(iconExternalLink, 11.5, pal.textSubtle)
					})
				})
			}
		})

		ui.Text(tr(
			"完整许可证随应用附于 LICENSE 与 third_party/ 目录（含 KaTeX 字体 SIL OFL 1.1 保留字体名声明）。",
			"Full license notices are bundled in LICENSE and third_party/ (including SIL OFL 1.1 Reserved Font Names for KaTeX fonts).",
		)).Style(
			s.FontSize(11), s.TextColor(pal.textSubtle), s.LineHeight(1.45), s.PaddingTop(2),
		)
	})
}

func (a *App) settingsRow(title, desc string, pal zinePalette, right func()) {
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(16), s.PaddingY(3))
	row.Children(func() {
		left := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2))
		left.Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(pal.text))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(pal.textSubtle), s.LineHeight(1.4), s.BreakAll(true))
			}
		})
		right()
	})
}

func (a *App) settingsSegment(key string, options [][2]string, active string, pal zinePalette, onPick func(string)) {
	row := ui.Row().Key(key).Style(
		s.Background(pal.surface), s.Radius(7), s.Padding(2.5), s.Gap(2),
	)
	row.Children(func() {
		for _, opt := range options {
			id, lbl := opt[0], opt[1]
			sel := id == active
			fg := pal.textMuted
			weight := 450
			if sel {
				fg = pal.text
				weight = 600
			}
			btn := ui.Row().Key(key+"-"+id).Style(
				s.Height(24), s.PaddingX(9), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Pressed(s.Scale(0.97)),
				controlTransition,
			)
			btn.OnClick(func() { onPick(id) })
			btn.Children(func() {
				if sel {
					ui.Box().Key(key+"-pill").Style(
						s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
						s.Radius(5), s.Background(pal.paper),
						s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: pal.shadow.Alpha(0.55)}),
						ui.Animate(&ui.Transition{
							Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
							Position:  true,
							Size:      true,
							Colors:    true,
							Match:     segmentPillMatch{key: key},
						}),
					).PassThrough(true)
				}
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
	a.settingsRow(i18n.T("界面语言"), "", pal, func() {
		opts := [][2]string{
			{"", i18n.T("跟随系统")},
			{"zh-Hans", "简体中文"},
			{"zh-Hant", "繁體中文"},
			{"en", "English"},
		}
		a.settingsSegment("set-lang", opts, p.Language, pal, func(v string) {
			a.setLanguage(v)
		})
	})

	a.settingsRow(tr("启动行为", "On Launch"), "", pal, func() {
		opts := [][2]string{
			{prefs.StartupNewFile, tr("新建空白文档", "New Blank File")},
			{prefs.StartupReopenLast, tr("恢复上次文档", "Reopen Last File")},
		}
		a.settingsSegment("set-startup", opts, p.EffectiveStartupAction(), pal, func(v string) {
			p.StartupAction = v
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("自动保存"), "", pal, func() {
		a.zineSwitch("set-autosave", !p.NoAutosave, func() {
			p.NoAutosave = !p.NoAutosave
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("默认换行符"), "", pal, func() {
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

	a.settingsRow(i18n.T("中英文自动加空格"), "", pal, func() {
		a.zineSwitch("set-autospace", p.AutoSpace, func() {
			p.AutoSpace = !p.AutoSpace
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("括号与引号自动配对"), "", pal, func() {
		a.zineSwitch("set-autopair", !p.NoAutoPair, func() {
			p.NoAutoPair = !p.NoAutoPair
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("显示底部状态栏"), "", pal, func() {
		a.zineSwitch("set-statusbar", !p.StatusBarHidden, func() {
			p.StatusBarHidden = !p.StatusBarHidden
			a.savePrefs()
		})
	})

	a.settingsRow(i18n.T("复制为纯文本"), "", pal, func() {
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

	curTheme := a.activeThemeID()
	grid := ui.Row().Key("theme-cards").Style(s.Width(s.Fill), s.Gap(10), s.PaddingBottom(4))
	grid.Children(func() {
		for _, spec := range themeSpecs {
			sp := spec
			selected := curTheme == sp.id
			bdr := sp.pal.hairline
			bdrW := float32(1)
			shadow := s.BoxShadow{Y: 2, Blur: 6, Color: pal.shadow.Alpha(0.32)}
			if selected {
				bdr = sp.pal.accent.Alpha(0.75)
				bdrW = 1.5
				shadow = s.BoxShadow{Y: 6, Blur: 16, Color: pal.shadow.Alpha(0.62)}
			}
			card := ui.Column().Key("theme-card-"+sp.id).Style(
				s.Grow(1), s.MinWidth(0), s.Radius(8), s.Padding(11, 11, 10, 11), s.Gap(5),
				s.Background(sp.pal.paper),
				s.BorderWidth(bdrW), s.BorderColor(bdr),
				s.Shadow(shadow),
				s.Cursor(s.CursorPointer),
				ui.Animate(&ui.Transition{
					Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
					Colors:    true,
					Shadow:    true,
					Pose:      true,
				}),
				s.Hover(s.Y(-1.5)),
				s.Pressed(s.Scale(0.98)),
			)
			card.OnClick(func() {
				a.setTheme(sp.id)
			})
			card.Children(func() {
				// Miniature editorial page specimen: centered title bar + prose lines + accent dot.
				topRow := ui.Row().Style(s.Width(s.Fill), s.Height(8), s.Align(s.Center), s.Justify(s.Center), s.PaddingBottom(2))
				topRow.Children(func() {
					ui.Box().Style(s.Width(28), s.Height(3), s.Radius(1.5), s.Background(sp.pal.textMuted.Alpha(0.38)))
					if selected {
						ui.Box().Style(
							s.Position(s.Absolute), s.Right(0), s.Top(0),
							s.Size(6), s.Radius(999), s.Background(sp.pal.accent),
						)
					}
				})
				ui.Box().Style(s.Width(s.Percent(62)), s.Height(5), s.Radius(2), s.Background(sp.pal.text.Alpha(0.80)))
				ui.Box().Style(s.Width(s.Percent(88)), s.Height(3.5), s.Radius(1.5), s.Background(sp.pal.textMuted.Alpha(0.34)))
				ui.Box().Style(s.Width(s.Percent(70)), s.Height(3.5), s.Radius(1.5), s.Background(sp.pal.accent.Alpha(0.65)))
				ui.Text(sp.label).Style(s.FontSize(12), s.FontWeight(650), s.LetterSpacing(0.2), s.TextColor(sp.pal.text), s.PaddingTop(4))
			})
		}
	})

	a.settingsRow(tr("正文字体", "Body Font"), "", pal, func() {
		opts := [][2]string{
			{"", tr("无衬线", "Sans")},
			{"serif", tr("衬线", "Serif")},
			{"kai", tr("楷体", "Kai")},
			{"mono", tr("等宽", "Mono")},
		}
		a.settingsSegment("set-font", opts, p.Font, pal, func(v string) {
			p.Font = v
			a.savePrefs()
		})
	})

	a.settingsRow(tr("页面宽度", "Page Width"), "", pal, func() {
		opts := [][2]string{
			{"narrow", tr("窄", "Narrow")},
			{"", tr("适中", "Medium")},
			{"wide", tr("宽", "Wide")},
			{"full", tr("全宽", "Full")},
		}
		a.settingsSegment("set-pagewidth", opts, p.Page, pal, func(v string) {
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

	a.settingsRow(tr("手绘批注动画", "Animate Hand-drawn Marks"), "", pal, func() {
		a.zineSwitch("set-draw-annot", p.DrawAnnotations, func() {
			p.DrawAnnotations = !p.DrawAnnotations
			a.savePrefs()
		})
	})

	a.settingsRow(tr("代码块自动换行", "Wrap Code Lines"), "", pal, func() {
		a.zineSwitch("set-code-wrap", !p.CodeNoWrap, func() {
			p.CodeNoWrap = !p.CodeNoWrap
			a.savePrefs()
		})
	})

	a.settingsRow("style.json", tr("自定义配色覆盖", "Custom color overrides"), pal, func() {
		row := ui.Row().Style(s.Align(s.Center), s.Gap(6))
		row.Children(func() {
			a.zineSmallBtn("style-open", tr("打开", "Open"), false, func() {
				p := a.styleConfigPath()
				if p == "" {
					return
				}
				if _, err := os.Stat(p); os.IsNotExist(err) {
					_ = fsutil.WriteFileAtomic(p, []byte("{\n  \"light\": {},\n  \"dark\": {}\n}\n"), 0o644)
				}
				a.revealPath(p)
			})
			a.zineSmallBtn("style-reload", tr("重载", "Reload"), false, func() {
				a.checkStyleConfig(true)
				a.optionsRevision++
				if a.host != nil {
					a.host.broadcastStyleReloaded(a)
				}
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
		tr("原位直接引用同目录图片；集中管理则复制到资源目录", "In-place links nearby files directly; Assets copies them into an assets folder"),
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
		group := ui.Column().Key("img-inplace-options").Style(
			s.Width(s.Fill), s.Gap(14), s.Overflow(s.Clip),
			conditionalRowTransition,
			s.Enter(s.Height(0), s.Opacity(0)),
			s.Exit(s.Height(0), s.Opacity(0)),
		)
		group.Children(func() {
			a.settingsRow(
				tr("外部图片自动复制", "Copy External Images"),
				tr("拖入当前文档目录之外的图片时复制到资源目录", "Copy images dragged from outside the document folder"),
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
				"",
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
		})
	}

	a.settingsRow(
		i18n.T("资源文件夹位置"),
		"",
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
}

func (a *App) settingsShortcutsTab(pal zinePalette) {
	hdr := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.PaddingBottom(2))
	hdr.Children(func() {
		ui.Text(tr("点击按键录制", "Click a keycap to rebind")).Style(s.FontSize(11.5), s.TextColor(pal.textSubtle))
		ui.Spacer()
		a.zineSmallBtn("keys-reset-all", tr("恢复默认", "Reset"), false, func() {
			a.resetKeyBinding("")
		})
	})

	list := ui.Column().Style(s.Width(s.Fill), s.Gap(2))
	list.Children(func() {
		for _, b := range bindings {
			bind := b
			isRec := a.recording == bind.id
			row := ui.Row().Key("keybind-"+bind.id).Style(
				s.Width(s.Fill), s.Height(30), s.PaddingX(8), s.Radius(6),
				s.Align(s.Center), s.Gap(8),
				s.Hover(s.Background(pal.surfaceHover)),
				controlTransition,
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
				if isRec {
					btnBg = pal.accentSoft
					btnFg = pal.accent
				}
				keyBtn := ui.Row().Key("rec-"+bind.id).Style(
					s.Height(22), s.PaddingX(8), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
					s.Background(btnBg),
					s.Cursor(s.CursorPointer),
					s.Pressed(s.Scale(0.96)),
					controlTransition,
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
					ui.Text(lbl).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(btnFg))
				})
			})
		}
	})
}
