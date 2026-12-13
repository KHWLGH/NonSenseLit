package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	topBarHeight    = 38
	statusBarHeight = 28
)

func iconView(svg *ui.SVG, size float32, color s.Color) ui.Element {
	return ui.Icon(svg).Style(s.Size(size), s.TextColor(color))
}

// tr translates NonSenseLit-specific labels cleanly when English is selected,
// falling back to i18n.T for zh-CN / zh-TW.
func tr(zh, en string) string {
	if i18n.English() {
		return en
	}
	return i18n.T(zh)
}

type editorPaneKey struct {
	doc         *document
	sourceMode  bool
	sourceSplit bool
	swapped     bool
	theme       string
}

type modalMountKey struct {
	modal       modalKind
	settingsTab int
	recording   string
	theme       string
	lang        string
	searchRep   bool
	searchCase  bool
}

// View is the root MyGo UI render function for NonSenseLit's flat Typora shell.
// Per MyGo's reactive model, View runs once per window and uses ui.Effect,
// ui.Dynamic, and ui.DynamicOn so state changes update only the affected subtrees
// without unmounting live text inputs or the WYSIWYG editor.
func (a *App) View() {
	c := ui.Current()
	a.uiCtx = c

	// Keep window theme, style.json polling, and active editor options live.
	ui.Effect(func() {
		a.watchModel()
		th := a.currentUITheme()
		c.SetTheme(th)
		a.styleConfigTick()
		if a.doc != nil && a.doc.ed != nil {
			a.doc.ed.SetOptions(a.editorOptionsFor(a.doc, th))
		}
	})

	// Re-register global shortcuts whenever user bindings change.
	ui.Dynamic(func() {
		a.registerShortcuts()
	})

	root := ui.Column().Key("nonsenselit-root").Style(
		s.Size(s.Fill),
		s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
		s.Overflow(s.Clip),
	)
	root.OnFileDrop(func(files []string) {
		a.handleWindowDrop(files)
	})

	root.Children(func() {
		// Top bar.
		ui.Dynamic(func() {
			a.watchModel()
			a.topBarView(c, a.currentUITheme(), a.palette())
		})

		// Main workspace row: collapsible left sidebar + full-bleed editor.
		body := ui.Row().Key("workspace-body").Style(
			s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0),
			s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
		)
		body.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				if a.sidebarOpen && !a.focusMode {
					a.sidebarView(a.currentUITheme(), a.palette())
				}
			})

			mainPane := ui.Column().Key("editor-main-pane").Style(
				s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
				s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
			)
			mainPane.Children(func() {
				ui.Dynamic(func() {
					a.watchModel()
					if a.doc != nil && (a.doc.conflict || a.doc.missingOnDisk) {
						a.conflictBannerView(a.doc, a.palette())
					}
				})

				ui.DynamicOn(func() editorPaneKey {
					a.watchModel()
					return editorPaneKey{
						doc:         a.doc,
						sourceMode:  a.sourceMode,
						sourceSplit: a.sourceSplit,
						swapped:     a.sourceSplitSwapped,
						theme:       a.activeThemeID(),
					}
				}, func(k editorPaneKey) {
					if k.doc == nil {
						return
					}
					th := a.currentUITheme()
					if k.sourceMode {
						a.sourceView(k.doc, th)
					} else if k.doc.ed != nil {
						editor.View(k.doc.ed, a.editorOptionsFor(k.doc, th))
					}
				})
			})
		})

		// Minimal Typora-style bottom status bar (auto-hidden in focus mode).
		ui.Dynamic(func() {
			a.watchModel()
			if !a.focusMode && (a.prefs == nil || !a.prefs.StatusBarHidden) {
				a.statusBarView(a.palette())
			}
		})

		// Floating toast / undo feedback bar.
		ui.Dynamic(func() {
			a.watchModel()
			if a.toastText != "" {
				a.toastView(a.palette())
			}
		})

		// Modal dialogs: DynamicOn keeps TextInputs mounted while typing inside Palette/Search!
		ui.DynamicOn(func() modalMountKey {
			a.watchModel()
			lang := ""
			if a.prefs != nil {
				lang = a.prefs.Language
			}
			return modalMountKey{
				modal:       a.modal,
				settingsTab: a.settingsTab,
				recording:   a.recording,
				theme:       a.activeThemeID(),
				lang:        lang,
				searchRep:   a.searchReplaceOpen,
				searchCase:  a.searchCase,
			}
		}, func(k modalMountKey) {
			if k.modal != modalNone {
				a.modalOverlayView(a.currentUITheme(), a.palette())
			}
		})
	})
}

func (a *App) registerShortcuts() {
	_ = a.shortcutGeneration()
	a.commandShortcut("sidebar", a.toggleSidebar)
	a.commandShortcut("source", a.toggleSourceMode)
	a.commandShortcut("palette", func() { a.openPalette(false) })
	a.commandShortcut("project-search", a.openProjectSearch)
	a.commandShortcut("new-doc", a.newDocAction)
	a.commandShortcut("open-file", a.openFileDialog)
	a.commandShortcut("open-folder", a.openFolderDialog)
	a.commandShortcut("save", a.saveAction)
	a.commandShortcut("save-as", a.saveAsDialog)
	a.commandShortcut("back", func() { a.goHistory(-1) })
	a.commandShortcut("forward", func() { a.goHistory(1) })
	a.commandShortcut("reload", a.reloadFromDisk)
	a.commandShortcut("focus", a.toggleFocusMode)
	a.commandShortcut("typewriter", a.toggleTypewriter)
	a.commandShortcut("status-bar", a.toggleStatusBar)
	a.commandShortcut("full-width", a.toggleFullWidth)
	a.commandShortcut("zoom-in", func() { a.stepZoom(1) })
	a.commandShortcut("zoom-out", func() { a.stepZoom(-1) })
	a.commandShortcut("zoom-reset", a.resetZoom)
	a.commandShortcut("export-pdf", a.exportPDFDialog)
	a.commandShortcut("settings", func() { a.openSettings(0) })
}

func (a *App) topBarView(c *ui.Context, th *ui.Theme, pal zinePalette) {
	tb := c.TitleBar().Get()
	leftInset := tb.Left
	if leftInset < 10 {
		leftInset = 10
	}

	bar := ui.Row().Key("top-bar").Style(
		s.Width(s.Fill),
		s.Height(topBarHeight),
		s.Background(pal.topBarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(pal.hairline),
		s.Align(s.Center),
		s.Padding(0, 8, 0, leftInset),
		s.Gap(4),
	)
	bar.DragWindow()

	bar.Children(func() {
		// Left actions: Sidebar toggle + Navigation history (when in project).
		leftGrp := ui.Row().Key("topbar-left").Style(s.Align(s.Center), s.Gap(2))
		leftGrp.Children(func() {
			a.zineIconBtn("topbar-sidebar", iconSidebar, "", a.sidebarOpen && !a.focusMode, a.withKey("大纲侧边栏", "sidebar"), a.toggleSidebar)
			if a.projectRoot != "" {
				backBtn := a.zineIconBtn("topbar-back", iconBack, "", false, a.withKey("后退", "back"), func() { a.goHistory(-1) })
				if !a.canGoHistory(-1) {
					backBtn.Style(s.Opacity(0.35))
				}
				fwdBtn := a.zineIconBtn("topbar-forward", iconForward, "", false, a.withKey("前进", "forward"), func() { a.goHistory(1) })
				if !a.canGoHistory(1) {
					fwdBtn.Style(s.Opacity(0.35))
				}
			}
		})

		// Center: Clickable document title pill -> Project Notes Switcher popover.
		center := ui.Row().Key("topbar-center").Style(
			s.Grow(1), s.MinWidth(0), s.Justify(s.Center), s.Align(s.Center), s.PaddingX(12),
		)
		center.Children(func() {
			a.titleSwitcherView(th, pal)
		})

		// Right actions: Quick Switcher, Theme toggle, More menu, Window controls.
		rightGrp := ui.Row().Key("topbar-right").Style(s.Align(s.Center), s.Gap(2))
		rightGrp.Children(func() {
			a.zineIconBtn("topbar-palette", iconSearch, "", false, a.withKey("快速切换 / 搜索", "palette"), func() {
				a.openPalette(false)
			})
			themeIcon := iconMoon
			if pal.dark {
				themeIcon = iconSun
			}
			a.zineIconBtn("topbar-theme", themeIcon, "", false, i18n.T("切换主题"), a.cycleTheme)
			a.moreMenuButton(th, pal)

			if hasAppWindowControls() {
				ui.Box().Style(s.Width(1), s.Height(14), s.Background(pal.hairline), s.MarginX(4))
				a.windowButtonsView(th, pal)
			}
		})
	})
}

func (a *App) titleSwitcherView(th *ui.Theme, pal zinePalette) {
	parts := ui.MenuBase(a.projectSwitcherOpen)
	trig := parts.Trigger
	trig.Key("topbar-title-switcher")
	trig.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Height(26), s.PaddingX(10), s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
		s.Pressed(s.Background(pal.surfaceActive)),
	)
	if a.projectRoot != "" {
		trig.Tooltip(filepath.Base(a.projectRoot) + " — " + tr("点击切换文档", "Switch note"))
	} else {
		trig.Tooltip(tr("文档操作", "Document actions"))
	}
	trig.Children(func() {
		title := a.docDisplayTitle(a.doc)
		if a.doc != nil && a.doc.isDirty() {
			ui.Box().Key("dirty-dot").Style(
				s.Size(6), s.Radius(999), s.Background(pal.accent),
			)
		}
		ui.Text(title).Key("topbar-title").Style(
			s.FontSize(13), s.FontWeight(550), s.TextColor(pal.text), s.MaxLines(1),
		)
		if a.doc != nil && a.doc.rel != "" {
			dir := filepath.ToSlash(filepath.Dir(a.doc.rel))
			if dir != "" && dir != "." {
				ui.Text("· "+dir).Key("topbar-rel-dir").Style(
					s.FontSize(11.5), s.TextColor(pal.textSubtle), s.MaxLines(1),
				)
			}
		} else if a.doc != nil && a.doc.standalonePath != "" {
			ui.Text("· "+filepath.Base(filepath.Dir(a.doc.standalonePath))).Style(
				s.FontSize(11.5), s.TextColor(pal.textSubtle), s.MaxLines(1),
			)
		}
		iconView(iconChevronDown, 11.5, pal.textSubtle)
	})

	opts := editor.GlassPopoverMenuButtonOptions(th, a.currentPageStyle(), ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.Center},
		Open:      a.projectSwitcherOpen,
	})
	editor.GlassPopupPage(parts, opts, a.currentPageStyle, func() s.Color { return a.palette().accent }, a.modelChanged, func(m *editor.PopupMenu) {
		if a.projectRoot != "" {
			const maxInlineNotes = 24
			shown := a.projectDocs
			more := false
			if len(shown) > maxInlineNotes {
				shown = shown[:maxInlineNotes]
				more = true
			}
			for _, rel := range shown {
				r := rel
				label := vault.Title(r)
				dir := filepath.ToSlash(filepath.Dir(r))
				if dir != "" && dir != "." {
					label = label + "  ·  " + dir
				}
				active := a.doc != nil && a.doc.rel == r
				editor.GlassChoiceItem(m, label, active).OnClick(func() {
					if err := a.openProjectDoc(r, true); err != nil {
						a.notifyError("打开文档失败：%v", err)
					}
				})
			}
			if more {
				a.menuKey(editor.GlassMenuItem(m, iconSearch, tr("更多文档…", "More Notes…")), "palette").OnClick(func() {
					a.openPalette(false)
				})
			}
			if len(shown) > 0 {
				m.Separator()
			}
		}

		a.menuKey(editor.GlassMenuItem(m, iconFilePlus, tr("新建文档", "New Note")), "new-doc").OnClick(a.newDocAction)
		a.menuKey(editor.GlassMenuItem(m, iconFolderOpen, tr("打开项目文件夹…", "Open Folder…")), "open-folder").OnClick(a.openFolderDialog)
		a.menuKey(editor.GlassMenuItem(m, iconFile, tr("打开文件…", "Open File…")), "open-file").OnClick(a.openFileDialog)

		if a.prefs != nil && len(a.prefs.RecentProjects) > 0 {
			editor.GlassSubmenuItem(m, iconFolder, tr("最近项目", "Recent Projects"), func(sub *editor.PopupMenu) {
				for _, rp := range a.prefs.RecentProjects {
					dir := rp
					editor.GlassChoiceItem(sub, filepath.Base(dir), dir == a.projectRoot).OnClick(func() {
						if err := a.openProject(dir); err != nil {
							a.notifyError("打开项目失败：%v", err)
						}
					})
				}
			})
		}

		if a.doc != nil && !a.doc.isUntitled() {
			m.Separator()
			editor.GlassMenuItem(m, iconPencil, tr("重命名当前文档…", "Rename Current Note…")).OnClick(a.openRenameModal)
			editor.GlassMenuItem(m, iconExternalLink, i18n.RevealInFileManager()).OnClick(func() {
				a.revealPath(a.docDiskPath(a.doc))
			})
			editor.GlassDangerMenuItem(m, iconTrash, tr("移至回收站", "Move to Trash")).OnClick(a.trashCurrentNote)
		}

		if a.projectRoot != "" {
			m.Separator()
			editor.GlassMenuItem(m, iconX, tr("关闭项目文件夹", "Close Folder")).OnClick(a.closeProject)
		}
	})
}

func (a *App) moreMenuButton(th *ui.Theme, pal zinePalette) {
	parts := ui.MenuBase(a.moreMenuOpen)
	trigger := parts.Trigger
	trigger.Key("topbar-more")
	trigger.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Width(28), s.Height(26), s.Radius(5),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
	)
	trigger.Tooltip(i18n.T("更多操作"))
	trigger.Children(func() {
		iconView(iconEllipsis, 15, pal.textMuted)
	})

	opts := editor.GlassPopoverMenuButtonOptions(th, a.currentPageStyle(), ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.End},
		Open:      a.moreMenuOpen,
	})
	editor.GlassPopupPage(parts, opts, a.currentPageStyle, func() s.Color { return a.palette().accent }, a.modelChanged, func(m *editor.PopupMenu) {
		a.menuKey(editor.GlassMenuItem(m, iconFilePlus, i18n.T("新建文档")), "new-doc").OnClick(a.newDocAction)
		a.menuKey(editor.GlassMenuItem(m, iconFolderOpen, i18n.T("打开项目文件夹…")), "open-folder").OnClick(a.openFolderDialog)
		a.menuKey(editor.GlassMenuItem(m, iconFile, i18n.T("打开单个文件…")), "open-file").OnClick(a.openFileDialog)
		m.Separator()

		a.menuKey(editor.GlassCheckMenuItem(m, iconCode, i18n.T("源码模式"), a.sourceMode), "source").OnClick(a.toggleSourceMode)
		if a.sourceMode {
			editor.GlassCheckMenuItem(m, iconColumns2, i18n.T("分屏实时预览"), a.sourceSplit).OnClick(a.toggleSourceSplit)
		}
		a.menuKey(editor.GlassCheckMenuItem(m, iconMaximize2, i18n.T("专注模式"), a.focusMode), "focus").OnClick(a.toggleFocusMode)
		a.menuKey(editor.GlassCheckMenuItem(m, iconType, i18n.T("打字机模式"), a.prefs != nil && a.prefs.Typewriter), "typewriter").OnClick(a.toggleTypewriter)
		a.menuKey(editor.GlassCheckMenuItem(m, iconUnfoldHorizontal, i18n.T("全宽页面"), a.prefs != nil && a.prefs.FullWidth()), "full-width").OnClick(a.toggleFullWidth)
		m.Separator()

		editor.GlassSubmenuItem(m, iconPalette, i18n.T("主题风格"), func(sub *editor.PopupMenu) {
			cur := a.activeThemeID()
			for _, spec := range themeSpecs {
				id := spec.id
				editor.GlassChoiceItem(sub, spec.label+" — "+i18n.T(spec.desc), cur == id).OnClick(func() {
					a.setTheme(id)
				})
			}
		})
		editor.GlassSubmenuItem(m, iconDownload, i18n.T("导出文档"), func(sub *editor.PopupMenu) {
			a.menuKey(editor.GlassMenuItem(sub, iconPrinter, i18n.T("导出 PDF…")), "export-pdf").OnClick(a.exportPDFDialog)
			editor.GlassMenuItem(sub, iconCode, i18n.T("导出 HTML…")).OnClick(a.exportHTMLDialog)
			editor.GlassMenuItem(sub, iconFileType, i18n.T("导出 Word (.docx)…")).OnClick(a.exportDOCXDialog)
		})
		m.Separator()

		if a.doc != nil && !a.doc.isUntitled() {
			editor.GlassMenuItem(m, iconRefresh, i18n.T("从磁盘重新载入")).OnClick(a.reloadFromDisk)
			editor.GlassMenuItem(m, iconExternalLink, i18n.RevealInFileManager()).OnClick(func() {
				a.revealPath(a.docDiskPath(a.doc))
			})
			m.Separator()
		}
		a.menuKey(editor.GlassMenuItem(m, iconSettings, i18n.T("设置…")), "settings").OnClick(func() {
			a.openSettings(0)
		})
	})
}

func (a *App) windowButtonsView(th *ui.Theme, pal zinePalette) {
	if a.win == nil && runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		return
	}
	ctrl := ui.Row().Key("window-controls").Style(s.Align(s.Center), s.Gap(2))
	ctrl.Children(func() {
		minBtn := ui.Row().Key("win-minimize").Style(
			s.Align(s.Center), s.Justify(s.Center), s.Width(30), s.Height(26), s.Radius(5),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover)),
		)
		minBtn.OnClick(func() {
			if a.win != nil {
				a.win.Minimize()
			}
		})
		minBtn.Children(func() {
			iconView(iconMinus, 13, pal.textMuted)
		})

		maxBtn := ui.Row().Key("win-maximize").Style(
			s.Align(s.Center), s.Justify(s.Center), s.Width(30), s.Height(26), s.Radius(5),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover)),
		)
		maxBtn.MaximizeButton()
		maxBtn.OnClick(func() {
			if a.win != nil {
				a.win.ToggleMaximize()
			}
		})
		maxBtn.Children(func() {
			iconView(iconSquare, 11.5, pal.textMuted)
		})

		closeBg, closeFg := captionCloseColors(th, false)
		closePressedBg, _ := captionCloseColors(th, true)
		closeBtn := ui.Row().Key("win-close").Style(
			s.Align(s.Center), s.Justify(s.Center), s.Width(30), s.Height(26), s.Radius(5),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(closeBg), s.TextColor(closeFg)),
			s.Pressed(s.Background(closePressedBg), s.TextColor(closeFg)),
		)
		closeBtn.OnClick(func() {
			if a.win != nil {
				a.win.Close()
			}
		})
		closeBtn.Children(func() {
			iconView(iconX, 13, pal.textMuted)
		})
	})
}

func (a *App) statusBarView(pal zinePalette) {
	bar := ui.Row().Key("status-bar").Style(
		s.Width(s.Fill),
		s.Height(statusBarHeight),
		s.Background(pal.statusBarBg),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(pal.hairline),
		s.Align(s.Center),
		s.PaddingX(10),
		s.Gap(8),
	)
	bar.Children(func() {
		// Left: Sidebar toggle + Source mode </> toggle + optional Split toggle.
		left := ui.Row().Key("status-left").Style(s.Align(s.Center), s.Gap(4))
		left.Children(func() {
			a.statusChip("status-sidebar", iconSidebar, "", a.sidebarOpen, a.withKey("侧边栏", "sidebar"), a.toggleSidebar)
			a.statusChip("status-source", iconCode, "", a.sourceMode, a.withKey("源码模式", "source"), a.toggleSourceMode)
			if a.sourceMode {
				a.statusChip("status-split", iconColumns2, i18n.T("分屏"), a.sourceSplit, i18n.T("分屏实时预览"), a.toggleSourceSplit)
				if a.sourceSplit {
					a.statusChip("status-split-swap", iconArrowLeftRight, "", false, i18n.T("左右互换"), a.swapSourceSplit)
				}
			}
		})

		ui.Spacer()

		// Right: Save state + Word count / reading time + Zoom + LF/CRLF toggle.
		right := ui.Row().Key("status-right").Style(s.Align(s.Center), s.Gap(10))
		right.Children(func() {
			saveLabel := tr("已保存", "Saved")
			saveColor := pal.textSubtle
			if a.doc != nil {
				if a.doc.saving {
					saveLabel = tr("正在保存…", "Saving…")
				} else if a.doc.isUntitled() && a.doc.isDirty() {
					saveLabel = tr("未保存", "Unsaved")
					saveColor = pal.accent
				} else if a.doc.isDirty() {
					saveLabel = tr("已修改", "Modified")
					saveColor = pal.accent
				} else if a.doc.isUntitled() {
					saveLabel = tr("草稿", "Draft")
				}
			}
			ui.Text(saveLabel).Key("status-save-state").Style(s.FontSize(11), s.TextColor(saveColor))

			words := a.docWordCount(a.doc)
			mins := a.docReadMinutes(words)
			wcLabel := fmt.Sprintf(tr("%d 字", "%d words"), words)
			if mins > 0 {
				wcLabel = fmt.Sprintf(tr("%d 字 · %d 分钟", "%d words · %d min"), words, mins)
			}
			ui.Text(wcLabel).Key("status-word-count").Style(s.FontSize(11), s.TextColor(pal.textMuted))

			if a.prefs != nil && a.prefs.Zoom() != 1.0 {
				pct := fmt.Sprintf("%d%%", int(a.prefs.Zoom()*100+0.5))
				a.statusChip("status-zoom", nil, pct, false, i18n.T("点击重置缩放 (100%)"), a.resetZoom)
			}

			le := a.lineEndingLabel(a.doc)
			a.statusChip("status-line-ending", nil, le, false, i18n.T("切换换行符 (LF / CRLF)"), a.toggleLineEnding)
		})
	})
}

func (a *App) statusChip(key string, icon *ui.SVG, label string, active bool, tip string, onClick func()) ui.Element {
	pal := a.palette()
	fg := pal.textMuted
	bg := s.Color{}
	if active {
		fg = pal.accent
		bg = pal.accentSoft
	}
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Gap(4), s.Height(20), s.PaddingX(6), s.Radius(4),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
	)
	if tip != "" {
		el.Tooltip(tip)
	}
	el.OnClick(onClick)
	el.Children(func() {
		if icon != nil {
			iconView(icon, 12.5, fg)
		}
		if label != "" {
			ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(fg))
		}
	})
	return el
}

func (a *App) conflictBannerView(d *document, pal zinePalette) {
	msg := i18n.T("该文件已在外部被修改。")
	if d.missingOnDisk {
		msg = i18n.T("该文件已在磁盘上被移动或删除。")
	}
	bar := ui.Row().Key("conflict-banner").Style(
		s.Width(s.Fill),
		s.Background(pal.accentSoft),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(pal.accent.Alpha(0.28)),
		s.Padding(7, 16),
		s.Align(s.Center),
		s.Gap(10),
	)
	bar.Children(func() {
		iconView(iconAlert, 14, pal.accent)
		ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(pal.text), s.Grow(1))
		if !d.missingOnDisk {
			a.zineSmallBtn("conflict-reload", i18n.T("重新载入磁盘版本"), false, a.reloadFromDisk)
		}
		a.zineSmallBtn("conflict-keep", i18n.T("保留当前内容并保存"), true, a.keepMineResolveConflict)
	})
}

func (a *App) toastView(pal zinePalette) {
	bg := pal.modalBg
	border := pal.border
	fg := pal.text
	if a.toastKind == toastError {
		border = pal.danger.Alpha(0.45)
	}
	wrap := ui.Box().Key("toast-overlay").Style(
		s.Position(s.Absolute), s.Right(18), s.Bottom(statusBarHeight+14), s.ZIndex(50),
	)
	wrap.Children(func() {
		pill := ui.Row().Key("toast-pill").Style(
			s.Align(s.Center), s.Gap(10),
			s.Padding(8, 13),
			s.Radius(7),
			s.Background(bg),
			s.BorderWidth(1), s.BorderColor(border),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: pal.shadow}),
		)
		pill.Children(func() {
			if a.toastKind == toastError {
				iconView(iconAlert, 14, pal.danger)
			}
			ui.Text(a.toastText).Style(s.FontSize(12.5), s.TextColor(fg))
			if a.toastUndo != nil {
				undo := a.toastUndo
				a.zineSmallBtn("toast-undo", i18n.T("撤销"), true, func() {
					a.dismissToast()
					undo()
				})
			}
			a.zineIconBtn("toast-close", iconX, "", false, "", a.dismissToast)
		})
	})
}

func (a *App) modalOverlayView(th *ui.Theme, pal zinePalette) {
	scrim := ui.Column().Key("modal-scrim").Style(
		s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
		s.ZIndex(80),
		s.Background(pal.modalScrim),
		s.Align(s.Center), s.Justify(s.Center),
	)
	scrim.OnClick(func() {
		a.closeModal()
	})
	scrim.OnKey(func(e ui.KeyEvent) bool {
		if e.Key == ui.KeyEscape {
			if a.recording != "" {
				a.recording = ""
				a.modelChanged()
				return true
			}
			a.closeModal()
			return true
		}
		return false
	})
	scrim.Children(func() {
		switch a.modal {
		case modalPalette:
			a.paletteModalView(pal)
		case modalSearch:
			a.searchModalView(pal)
		case modalSettings:
			a.settingsModalView(th, pal)
		case modalUnsaved:
			a.unsavedModalView(pal)
		case modalRename:
			a.renameModalView(pal)
		}
	})
}

func (a *App) closeModal() {
	a.modal = modalNone
	a.recording = ""
	a.unsavedProceed = nil
	a.modelChanged()
}

func (a *App) renameModalView(pal zinePalette) {
	card := ui.Column().Key("rename-modal").Style(
		s.Width(380), s.Radius(10), s.Background(pal.modalBg),
		s.BorderWidth(1), s.BorderColor(pal.border),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 34, Color: pal.shadow}),
		s.Padding(20), s.Gap(12),
	)
	card.OnClick(func() {})
	card.Children(func() {
		ui.Text(tr("重命名文档", "Rename Note")).Style(s.FontSize(14.5), s.FontWeight(650), s.TextColor(pal.text))
		inp := uimenu.BoundTextInput(a.renameInput)
		inp.Key("rename-modal-input")
		inp.Style(
			s.Width(s.Fill), s.Height(32), s.Padding(4, 10),
			s.FontSize(13), s.Radius(5),
			s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.accent),
			s.TextColor(pal.text),
		)
		if a.renameFocusReq {
			a.renameFocusReq = false
			inp.AutoFocus()
		}
		commit := func() {
			name := strings.TrimSpace(a.renameInput.Peek())
			a.closeModal()
			if name != "" {
				a.renameCurrentNote(name)
			}
		}
		inp.OnSubmit(commit)
		inp.OnKey(func(e ui.KeyEvent) bool {
			if e.Key == ui.KeyEscape {
				a.closeModal()
				return true
			}
			return false
		})
		a.textInputMenu(inp.Element)

		row := ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(4))
		row.Children(func() {
			a.zineSmallBtn("rename-cancel", i18n.T("取消"), false, a.closeModal)
			a.zineSmallBtn("rename-confirm", tr("确定", "Rename"), true, commit)
		})
	})
}

func (a *App) unsavedModalView(pal zinePalette) {
	card := ui.Column().Key("unsaved-modal").Style(
		s.Width(400), s.Radius(10), s.Background(pal.modalBg),
		s.BorderWidth(1), s.BorderColor(pal.border),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 34, Color: pal.shadow}),
		s.Padding(20), s.Gap(12),
	)
	card.OnClick(func() {}) // keep clicks inside modal from dismissing scrim
	card.Children(func() {
		ui.Text(a.unsavedTitle).Style(s.FontSize(15), s.FontWeight(650), s.TextColor(pal.text))
		ui.Text(a.unsavedBody).Style(s.FontSize(13), s.TextColor(pal.textMuted), s.LineHeight(1.5))
		row := ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(6))
		row.Children(func() {
			a.zineSmallBtn("unsaved-cancel", i18n.T("取消"), false, a.closeModal)
			a.zineDangerBtn("unsaved-discard", i18n.T("不保存"), func() {
				proceed := a.unsavedProceed
				a.closeModal()
				if proceed != nil {
					proceed()
				}
			})
			a.zineSmallBtn("unsaved-save", i18n.T("保存"), true, func() {
				proceed := a.unsavedProceed
				a.closeModal()
				if a.doc != nil && a.doc.isUntitled() {
					a.saveAsDialog()
					return
				}
				if err := a.saveCurrentSync(); err == nil && proceed != nil {
					proceed()
				}
			})
		})
	})
}

func (a *App) handleWindowDrop(files []string) {
	if len(files) == 0 {
		return
	}
	if len(files) == 1 {
		p := files[0]
		if strings.HasSuffix(strings.ToLower(p), ".md") || strings.HasSuffix(strings.ToLower(p), ".markdown") {
			_ = a.openSystemPath(p)
			return
		}
		if err := a.openSystemPath(p); err == nil {
			return
		}
	}
	if a.doc != nil {
		a.handleDroppedFiles(a.doc, files, -1)
	}
}

// Reusable Zine controls.

func (a *App) zineIconBtn(key string, icon *ui.SVG, label string, active bool, tip string, onClick func()) ui.Element {
	pal := a.palette()
	fg := pal.textMuted
	bg := s.Color{}
	if active {
		fg = pal.accent
		bg = pal.accentSoft
	}
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.MinWidth(28), s.Height(26), s.PaddingX(6), s.Radius(5),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
		s.Pressed(s.Background(pal.surfaceActive)),
	)
	if tip != "" {
		el.Tooltip(tip)
	}
	el.OnClick(onClick)
	el.Children(func() {
		if icon != nil {
			iconView(icon, 14.5, fg)
		}
		if label != "" {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(fg))
		}
	})
	return el
}

func (a *App) zineSmallBtn(key, label string, primary bool, onClick func()) ui.Element {
	pal := a.palette()
	bg := pal.surface
	fg := pal.text
	border := pal.border
	hoverBg := pal.surfaceHover
	if primary {
		bg = pal.accent
		fg = pal.accentText
		border = pal.accent
		hoverBg = pal.accent.Mix(white, 0.12)
	}
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.Height(28), s.PaddingX(11), s.Radius(5),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg)),
	)
	el.OnClick(onClick)
	el.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(fg))
	})
	return el
}

func (a *App) zineDangerBtn(key, label string, onClick func()) ui.Element {
	pal := a.palette()
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.Height(28), s.PaddingX(11), s.Radius(5),
		s.Background(pal.dangerSoft), s.BorderWidth(1), s.BorderColor(pal.danger.Alpha(0.35)),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.danger), s.TextColor(white)),
	)
	el.OnClick(onClick)
	el.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(pal.danger))
	})
	return el
}

func (a *App) zineSwitch(key string, on bool, onToggle func()) ui.Element {
	pal := a.palette()
	trackBg := pal.switchOffBg
	justify := s.Start
	if on {
		trackBg = pal.accent
		justify = s.End
	}
	track := ui.Row().Key(key).Style(
		s.Width(36), s.Height(20), s.Radius(999), s.Padding(2),
		s.Background(trackBg), s.Align(s.Center), s.Justify(justify),
		s.Cursor(s.CursorPointer),
	)
	track.OnClick(onToggle)
	track.Children(func() {
		ui.Box().Style(s.Size(16), s.Radius(999), s.Background(white))
	})
	return track
}

func (a *App) contextMenu(target ui.Element, build func(*editor.PopupMenu)) ui.Element {
	return editor.GlassContextMenuPage(
		target,
		s.Attr{},
		a.currentPageStyle,
		func() s.Color { return a.palette().accent },
		a.modelChanged,
		build,
	)
}

func (a *App) textInputMenu(el ui.Element) ui.Element {
	return editor.GlassTextInputPage(el, a.currentPageStyle)
}
