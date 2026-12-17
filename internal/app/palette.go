package app

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/fuzzy"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type paletteSelPillMatch struct{}

type paletteItem struct {
	id       string
	label    string
	hint     string
	shortcut string
	icon     *ui.SVG
	isCmd    bool
	run      func()
}

func (a *App) openPalette(commandsOnly bool) {
	a.modal = modalPalette
	a.paletteCommands = commandsOnly
	a.paletteSel = 0
	a.paletteFocusReq = true
	if commandsOnly {
		a.paletteQuery.Set(">")
	} else {
		a.paletteQuery.Set("")
	}
	a.modelChanged()
}

func (a *App) paletteCommandsList() []paletteItem {
	return []paletteItem{
		{id: "new-doc", label: i18n.T("新建文档"), shortcut: a.keyLabel("new-doc"), icon: iconFilePlus, isCmd: true, run: a.newDocAction},
		{id: "new-window", label: tr("新建窗口", "New Window"), shortcut: a.keyLabel("new-window"), icon: iconSquare, isCmd: true, run: a.newWindowAction},
		{id: "open-file", label: tr("打开文档…", "Open Document…"), shortcut: a.keyLabel("open-file"), icon: iconFile, isCmd: true, run: a.openFileDialog},
		{id: "save", label: i18n.T("保存文档"), shortcut: a.keyLabel("save"), icon: iconCheck, isCmd: true, run: a.saveAction},
		{id: "reload", label: i18n.T("重新加载"), shortcut: a.keyLabel("reload"), icon: iconRefresh, isCmd: true, run: a.reloadFromDisk},
		{id: "close-window", label: tr("关闭窗口", "Close Window"), shortcut: a.keyLabel("close-window"), icon: iconX, isCmd: true, run: a.closeWindowAction},
		{id: "source", label: i18n.T("切换源码模式"), shortcut: a.keyLabel("source"), icon: iconCode, isCmd: true, run: a.toggleSourceMode},
		{id: "source-split", label: i18n.T("切换分屏实时预览"), shortcut: a.keyLabel("source-split"), icon: iconColumns2, isCmd: true, run: a.toggleSourceSplit},
		{id: "source-split-swap", label: tr("左右互换分屏", "Swap Split Panes"), icon: iconArrowLeftRight, isCmd: true, run: a.swapSourceSplit},
		{id: "sidebar", label: i18n.T("收起/展开大纲侧边栏"), shortcut: a.keyLabel("sidebar"), icon: iconSidebar, isCmd: true, run: a.toggleSidebar},
		{id: "rename-doc", label: tr("重命名当前文档…", "Rename Current Note…"), icon: iconPencil, isCmd: true, run: a.openRenameModal},
		{id: "project-search", label: tr("同目录搜索和替换", "Search & Replace in Folder"), shortcut: a.keyLabel("project-search"), icon: iconSearch, isCmd: true, run: a.openProjectSearch},
		{id: "focus", label: i18n.T("切换专注模式"), shortcut: a.keyLabel("focus"), icon: iconMaximize2, isCmd: true, run: a.toggleFocusMode},
		{id: "typewriter", label: i18n.T("切换打字机模式"), shortcut: a.keyLabel("typewriter"), icon: iconType, isCmd: true, run: a.toggleTypewriter},
		{id: "status-bar", label: i18n.T("显示/隐藏状态栏"), shortcut: a.keyLabel("status-bar"), icon: iconMinimize, isCmd: true, run: a.toggleStatusBar},
		{id: "full-width", label: i18n.T("切换全宽页面"), shortcut: a.keyLabel("full-width"), icon: iconUnfoldHorizontal, isCmd: true, run: a.toggleFullWidth},
		{id: "toggle-dark", label: tr("切换深色 / 浅色模式", "Toggle Light / Dark Mode"), icon: iconMoon, isCmd: true, run: a.toggleLightDark},
		{id: "theme-bungaku", label: tr("主题：Bungaku（冷白纸墨）", "Theme: Bungaku (Cool White)"), icon: iconSun, isCmd: true, run: func() { a.setTheme(prefs.ThemeBungaku) }},
		{id: "theme-midnight", label: tr("主题：Midnight（反色暗幕）", "Theme: Midnight (Ink Black)"), icon: iconMoon, isCmd: true, run: func() { a.setTheme(prefs.ThemeMidnight) }},
		{id: "theme-newsprint", label: tr("主题：Newsprint（旧刊新闻纸）", "Theme: Newsprint (Ash Paper)"), icon: iconPalette, isCmd: true, run: func() { a.setTheme(prefs.ThemeNewsprint) }},
		{id: "theme-graphite", label: tr("主题：Graphite（石墨铅灰）", "Theme: Graphite (Matte Monochrome)"), icon: iconMoon, isCmd: true, run: func() { a.setTheme(prefs.ThemeGraphite) }},
		{id: "export-pdf", label: i18n.T("导出为 PDF…"), shortcut: a.keyLabel("export-pdf"), icon: iconPrinter, isCmd: true, run: a.exportPDFDialog},
		{id: "export-html", label: i18n.T("导出为 HTML…"), icon: iconDownload, isCmd: true, run: a.exportHTMLDialog},
		{id: "export-docx", label: i18n.T("导出为 Word (.docx)…"), icon: iconFileType, isCmd: true, run: a.exportDOCXDialog},
		{id: "settings", label: i18n.T("打开设置"), shortcut: a.keyLabel("settings"), icon: iconSettings, isCmd: true, run: func() { a.openSettings(0) }},
		{id: "about", label: tr("关于 NonSenseLit", "About NonSenseLit"), icon: iconInfo, isCmd: true, run: a.openAbout},
	}
}

func (a *App) paletteResults(rawQuery string) []paletteItem {
	const limit = 24
	q := strings.TrimSpace(rawQuery)
	cmdsOnly := false
	if strings.HasPrefix(q, ">") {
		cmdsOnly = true
		q = strings.TrimSpace(strings.TrimPrefix(q, ">"))
	}

	type scored struct {
		item  paletteItem
		score int
	}
	var results []scored

	if !cmdsOnly {
		if others := a.otherOpenWindows(); len(others) > 0 && a.host != nil {
			for i, w := range others {
				winApp := w
				if winApp == nil || winApp.closed {
					continue
				}
				title := winApp.docDisplayTitle(winApp.doc)
				hint := tr("已打开窗口", "Open Window")
				sc := 150
				if q != "" {
					s1, ok := fuzzy.ScoreWithHint(q, title, winApp.docDiskPath(winApp.doc))
					if !ok {
						continue
					}
					sc = s1 + 35
				}
				results = append(results, scored{
					item: paletteItem{
						id:    "win:" + title + ":" + string(rune('a'+i%26)),
						label: title,
						hint:  hint,
						icon:  iconSquare,
						run: func() {
							a.host.FocusWindow(winApp)
						},
					},
					score: sc,
				})
			}
		}
	}

	if !cmdsOnly && a.projectRoot != "" {
		for _, rel := range a.projectMarkdownList() {
			r := rel
			title := vault.Title(r)
			dir := filepath.ToSlash(filepath.Dir(r))
			if dir == "." {
				dir = ""
			}
			sc := 120
			if q != "" {
				s1, ok := fuzzy.ScoreWithHint(q, title, r)
				if !ok {
					continue
				}
				sc = s1 + 20
			}
			results = append(results, scored{
				item: paletteItem{
					id:    "file:" + r,
					label: title,
					hint:  dir,
					icon:  iconFile,
					run: func() {
						a.switchToProjectDoc(r)
					},
				},
				score: sc,
			})
		}
	}

	if cmdsOnly || q != "" || a.projectRoot == "" {
		for _, cmd := range a.paletteCommandsList() {
			sc := 80
			if q != "" {
				s1, ok := fuzzy.ScoreWithHint(q, cmd.label, cmd.id)
				if !ok {
					continue
				}
				sc = s1
			}
			results = append(results, scored{item: cmd, score: sc})
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		return results[i].item.label < results[j].item.label
	})
	if len(results) > limit {
		results = results[:limit]
	}
	out := make([]paletteItem, len(results))
	for i := range results {
		out[i] = results[i].item
	}
	return out
}

func (a *App) paletteModalView() {
	pal := a.palette()
	card := ui.Column().Key("palette-modal").Style(
		s.Width(530), s.MaxHeight(440), s.Radius(10),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Color: pal.shadow}),
		s.Overflow(s.Clip),
		modalCardTransition,
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(6)),
		s.Exit(s.Opacity(0), s.Scale(0.98), s.Y(4)),
	)
	card.OnClick(func() {})
	card.Children(func() {
		top := ui.Row().Key("palette-input-row").Style(
			s.Width(s.Fill), s.Height(46), s.PaddingX(16),
			s.Align(s.Center), s.Gap(10),
			s.Background(func() s.Color { a.watchModel(); return a.palette().modalShellBg }),
		)
		top.Children(func() {
			iconView(iconSearch, 15, pal.textSubtle)
			inp := uimenu.BoundTextInput(a.paletteQuery)
			inp.Key("palette-input")
			inp.Placeholder(tr("搜索文档或键入 > 执行命令…", "Search notes or type > for commands…"))
			inp.Style(
				s.Grow(1), s.MinWidth(0), s.FontSize(14), s.TextColor(pal.text),
			)
			if a.paletteFocusReq {
				a.paletteFocusReq = false
				inp.AutoFocus()
			}
			inp.OnChange(func() {
				a.paletteSel = 0
				a.modelChanged()
			})
			inp.OnKey(func(e ui.KeyEvent) bool {
				items := a.paletteResults(a.paletteQuery.Peek())
				switch e.Key {
				case ui.KeyDown:
					if len(items) > 0 {
						a.paletteSel = (a.paletteSel + 1) % len(items)
						a.modelChanged()
					}
					return true
				case ui.KeyUp:
					if len(items) > 0 {
						a.paletteSel = (a.paletteSel - 1 + len(items)) % len(items)
						a.modelChanged()
					}
					return true
				case ui.KeyEscape:
					a.closeModal()
					return true
				}
				return false
			})
			inp.OnSubmit(func() {
				items := a.paletteResults(a.paletteQuery.Peek())
				if a.paletteSel >= 0 && a.paletteSel < len(items) {
					run := items[a.paletteSel].run
					a.closeModal()
					if run != nil {
						run()
					}
				}
			})
			a.textInputMenu(inp.Element)

			// Compact mode switch chip replacing the old bordered bottom hint bar.
			ui.Dynamic(func() {
				a.watchModel()
				curPal := a.palette()
				inCmd := strings.HasPrefix(strings.TrimSpace(a.paletteQuery.Get()), ">")
				bg := curPal.surfaceHover
				fg := curPal.textMuted
				if inCmd {
					bg = curPal.accentSoft
					fg = curPal.accent
				}
				chip := ui.Row().Key("palette-mode-chip").Style(
					s.Height(22), s.PaddingX(8), s.Radius(4),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(bg), s.Cursor(s.CursorPointer),
					controlTransition,
				)
				chip.OnClick(func() {
					raw := strings.TrimSpace(a.paletteQuery.Peek())
					if strings.HasPrefix(raw, ">") {
						a.paletteQuery.Set(strings.TrimSpace(strings.TrimPrefix(raw, ">")))
					} else {
						a.paletteQuery.Set("> " + raw)
					}
					a.paletteSel = 0
					a.modelChanged()
				})
				chip.Children(func() {
					ui.Text(tr("> 命令", "> Cmd")).Style(s.FontSize(11), s.FontWeight(550), s.TextColor(fg))
				})
			})
		})

		list := ui.ScrollView().Key("palette-list").Style(
			s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.MaxHeight(380), s.Padding(8, 8),
		)
		list.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				curPal := a.palette()
				items := a.paletteResults(a.paletteQuery.Get())
				if a.paletteSel >= len(items) {
					a.paletteSel = max(0, len(items)-1)
				}
				if len(items) == 0 {
					ui.Row().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(i18n.T("无匹配结果")).Style(s.FontSize(13), s.TextColor(curPal.textSubtle))
					})
					return
				}
				for i, it := range items {
					idx := i
					item := it
					sel := idx == a.paletteSel
					fg := curPal.text
					row := ui.Row().Key("palette-item-"+item.id).Style(
						s.Width(s.Fill), s.Height(34), s.PaddingX(10),
						s.Radius(6), s.Align(s.Center), s.Gap(8),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(curPal.surfaceHover)),
						controlTransition,
					)
					row.OnClick(func() {
						a.closeModal()
						if item.run != nil {
							item.run()
						}
					})
					row.Children(func() {
						if sel {
							ui.Box().Key("palette-sel-pill").Style(
								s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
								s.Radius(6), s.Background(curPal.accentSoft),
								ui.Animate(&ui.Transition{
									Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
									Position:  true,
									Size:      true,
									Colors:    true,
									Match:     paletteSelPillMatch{},
								}),
							).PassThrough(true)
						}
						icColor := curPal.textSubtle
						if sel {
							icColor = curPal.accent
						}
						if item.icon != nil {
							iconView(item.icon, 14, icColor)
						}
						ui.Text(item.label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.MaxLines(1))
						if item.hint != "" {
							ui.Text(item.hint).Style(s.FontSize(11.5), s.TextColor(curPal.textSubtle), s.MaxLines(1))
						}
						ui.Spacer()
						if item.shortcut != "" {
							first, _, _ := strings.Cut(item.shortcut, " / ")
							ui.Box().Style(
								s.Padding(2, 6), s.Radius(4),
								s.Background(curPal.kbdBg),
							).Children(func() {
								ui.Text(first).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(curPal.textMuted))
							})
						}
					})
				}
			})
		})
	})
}
