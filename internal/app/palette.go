package app

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/fuzzy"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
		{id: "open-folder", label: i18n.T("打开项目文件夹…"), shortcut: a.keyLabel("open-folder"), icon: iconFolderOpen, isCmd: true, run: a.openFolderDialog},
		{id: "open-file", label: i18n.T("打开单个文件…"), shortcut: a.keyLabel("open-file"), icon: iconFile, isCmd: true, run: a.openFileDialog},
		{id: "save", label: i18n.T("保存文档"), shortcut: a.keyLabel("save"), icon: iconCheck, isCmd: true, run: a.saveAction},
		{id: "source", label: i18n.T("切换源码模式"), shortcut: a.keyLabel("source"), icon: iconCode, isCmd: true, run: a.toggleSourceMode},
		{id: "source-split", label: i18n.T("切换分屏实时预览"), icon: iconColumns2, isCmd: true, run: a.toggleSourceSplit},
		{id: "sidebar", label: i18n.T("收起/展开侧边栏"), shortcut: a.keyLabel("sidebar"), icon: iconSidebar, isCmd: true, run: a.toggleSidebar},
		{id: "outline", label: i18n.T("切换到大纲视图"), icon: iconOutline, isCmd: true, run: func() { a.setSidebarTab(prefs.SidebarTabOutline) }},
		{id: "files", label: i18n.T("切换到文件树视图"), icon: iconFolder, isCmd: true, run: func() { a.setSidebarTab(prefs.SidebarTabFiles) }},
		{id: "project-search", label: i18n.T("项目内搜索和替换"), shortcut: a.keyLabel("project-search"), icon: iconSearch, isCmd: true, run: a.openProjectSearch},
		{id: "focus", label: i18n.T("切换专注模式"), shortcut: a.keyLabel("focus"), icon: iconMaximize2, isCmd: true, run: a.toggleFocusMode},
		{id: "typewriter", label: i18n.T("切换打字机模式"), shortcut: a.keyLabel("typewriter"), icon: iconType, isCmd: true, run: a.toggleTypewriter},
		{id: "status-bar", label: i18n.T("显示/隐藏状态栏"), shortcut: a.keyLabel("status-bar"), icon: iconMinimize, isCmd: true, run: a.toggleStatusBar},
		{id: "full-width", label: i18n.T("切换全宽页面"), shortcut: a.keyLabel("full-width"), icon: iconUnfoldHorizontal, isCmd: true, run: a.toggleFullWidth},
		{id: "theme-bungaku", label: i18n.T("主题：Bungaku（暖纸墨韵）"), icon: iconPalette, isCmd: true, run: func() { a.setTheme(prefs.ThemeBungaku) }},
		{id: "theme-midnight", label: i18n.T("主题：Midnight（深夜墨黑）"), icon: iconMoon, isCmd: true, run: func() { a.setTheme(prefs.ThemeMidnight) }},
		{id: "theme-sepia", label: i18n.T("主题：Sepia（复古宣纸）"), icon: iconPalette, isCmd: true, run: func() { a.setTheme(prefs.ThemeSepia) }},
		{id: "theme-mono", label: i18n.T("主题：Mono（极简纯白）"), icon: iconSun, isCmd: true, run: func() { a.setTheme(prefs.ThemeMono) }},
		{id: "export-pdf", label: i18n.T("导出为 PDF…"), shortcut: a.keyLabel("export-pdf"), icon: iconPrinter, isCmd: true, run: a.exportPDFDialog},
		{id: "export-html", label: i18n.T("导出为 HTML…"), icon: iconDownload, isCmd: true, run: a.exportHTMLDialog},
		{id: "export-docx", label: i18n.T("导出为 Word (.docx)…"), icon: iconFileType, isCmd: true, run: a.exportDOCXDialog},
		{id: "settings", label: i18n.T("打开设置"), shortcut: a.keyLabel("settings"), icon: iconSettings, isCmd: true, run: func() { a.openSettings(0) }},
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
						_ = a.openProjectDoc(r, true)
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

func (a *App) paletteModalView(pal zinePalette) {
	card := ui.Column().Key("palette-modal").Style(
		s.Width(540), s.MaxHeight(460), s.Radius(10),
		s.Background(pal.modalBg), s.BorderWidth(1), s.BorderColor(pal.border),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Color: pal.shadow}),
		s.Overflow(s.Clip),
	)
	card.OnClick(func() {})
	card.Children(func() {
		top := ui.Row().Key("palette-input-row").Style(
			s.Width(s.Fill), s.Height(46), s.PaddingX(14),
			s.Align(s.Center), s.Gap(10),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.hairline),
		)
		top.Children(func() {
			iconView(iconSearch, 16, pal.textMuted)
			inp := uimenu.BoundTextInput(a.paletteQuery)
			inp.Key("palette-input")
			inp.Placeholder(i18n.T("搜索项目文档（支持拼音）或输入 > 执行命令…"))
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
		})

		list := ui.ScrollView().Key("palette-list").Style(
			s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.MaxHeight(360), s.Padding(6),
		)
		list.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				items := a.paletteResults(a.paletteQuery.Get())
				if a.paletteSel >= len(items) {
					a.paletteSel = max(0, len(items)-1)
				}
				if len(items) == 0 {
					ui.Row().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(i18n.T("无匹配结果")).Style(s.FontSize(13), s.TextColor(pal.textMuted))
					})
					return
				}
				for i, it := range items {
					idx := i
					item := it
					sel := idx == a.paletteSel
					bg := s.Color{}
					fg := pal.text
					if sel {
						bg = pal.accentSoft
					}
					row := ui.Row().Key("palette-item-"+item.id).Style(
						s.Width(s.Fill), s.Height(34), s.PaddingX(10),
						s.Radius(6), s.Align(s.Center), s.Gap(8),
						s.Background(bg),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pal.surfaceHover)),
					)
					row.OnClick(func() {
						a.closeModal()
						if item.run != nil {
							item.run()
						}
					})
					row.Children(func() {
						icColor := pal.textMuted
						if sel {
							icColor = pal.accent
						}
						if item.icon != nil {
							iconView(item.icon, 14, icColor)
						}
						ui.Text(item.label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.MaxLines(1))
						if item.hint != "" {
							ui.Text(item.hint).Style(s.FontSize(11.5), s.TextColor(pal.textSubtle), s.MaxLines(1))
						}
						ui.Spacer()
						if item.shortcut != "" {
							first, _, _ := strings.Cut(item.shortcut, " / ")
							ui.Box().Style(
								s.Padding(2, 6), s.Radius(4),
								s.Background(pal.kbdBg), s.BorderWidth(1), s.BorderColor(pal.kbdBorder),
							).Children(func() {
								ui.Text(first).Style(s.FontSize(10.5), s.TextColor(pal.textMuted))
							})
						}
					})
				}
			})
		})

		foot := ui.Row().Style(
			s.Width(s.Fill), s.Height(28), s.PaddingX(12),
			s.Background(pal.modalShellBg), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.hairline),
			s.Align(s.Center), s.Gap(12),
		)
		foot.Children(func() {
			ui.Text(i18n.T("↑↓ 选择 · Enter 打开 · > 命令模式 · Esc 关闭")).Style(
				s.FontSize(11), s.TextColor(pal.textSubtle),
			)
		})
	})
}
