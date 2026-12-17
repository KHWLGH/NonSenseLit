package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	topBarHeight    = 40
	statusBarHeight = 28
)

// Shared restrained motion curves (120–180ms paper-settling feel; MyGo
// automatically honors ReduceMotion by snapping pose/size while keeping fades).
var (
	themeColorTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Colors:    true,
	})
	controlTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	})
	pageFadeTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 145 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
	})
	progressBarTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 95 * time.Millisecond, Ease: ui.EaseOut},
		Width:     true,
		Opacity:   true,
		Colors:    true,
	})
	recedeTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
	})
	sidebarTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
		Width:     true,
		Opacity:   true,
		Colors:    true,
	})
	sidebarSlideTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
		Pose:      true,
	})
	statusBarTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Height:    true,
		Opacity:   true,
		Colors:    true,
	})
	modalScrimTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 110 * time.Millisecond,
		Opacity:      true,
		Colors:       true,
	})
	modalCardTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 165 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 110 * time.Millisecond,
		Opacity:      true,
		Pose:         true,
		Colors:       true,
	})
	toastTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 120 * time.Millisecond,
		Opacity:      true,
		Pose:         true,
		Colors:       true,
	})
	switchTrackTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
		Colors:    true,
	})
	switchKnobTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		Pose:      true,
	})
	bannerTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 110 * time.Millisecond,
		Opacity:      true,
		Pose:         true,
	})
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
}

type modalMountKey struct {
	modal modalKind
	lang  string
}

func (a *App) activeScrollProgress() (scrolled bool, frac float32) {
	a.watchModel()
	d := a.doc
	if d == nil {
		return false, 0
	}
	var y, maxY float32
	if a.sourceMode {
		y = d.sourceScroll.Y()
		maxY = d.sourceScroll.MaxY()
	} else if d.ed != nil {
		y = d.ed.Scroll.Y()
		maxY = d.ed.Scroll.MaxY()
	}
	if y <= 8 {
		return false, 0
	}
	if maxY > 40 {
		frac = min(1, max(0, y/maxY))
	}
	return true, frac
}

// View is the root MyGo UI render function for NonSenseLit's book-spine editorial
// shell: a full-height left Contents spine beside a seamless paper sheet with a
// strictly centered running title, scroll-reactive ink rule, and quiet folio footer.
func (a *App) View() {
	c := ui.Current()
	a.uiCtx = c

	// Keep window theme, style.json polling, and active editor options live.
	ui.Watch(func() uint64 {
		if a.modelRev != nil {
			return a.modelRev.Get()
		}
		return 0
	}, func(_, _ uint64) {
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

	root := ui.Box().Key("nonsenselit-root").Style(
		s.Size(s.Fill),
		s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
		s.Overflow(s.Clip),
		themeColorTransition,
	)
	root.OnFileDrop(func(files []string) {
		a.handleWindowDrop(files)
	})

	root.Children(func() {
		// Main book-spine workspace row: full-height left Contents spine + full-bleed paper sheet.
		shell := ui.Row().Key("workspace-body").Style(
			s.Size(s.Fill), s.MinWidth(0), s.MinHeight(0),
		)
		shell.Children(func() {
			// Keep sidebar-wrap mounted so MyGo's Width + Opacity + Pose transitions
			// smoothly push/pull the paper sheet on open and collapse.
			a.sidebarView(c)

			paperSheet := ui.Column().Key("editor-main-pane").Style(
				s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
				s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
				themeColorTransition,
			)
			paperSheet.Children(func() {
				// Seamless editorial running header (strictly centered on the paper axis).
				a.topBarView(c)

				// External disk-conflict notice.
				ui.Show(func() bool {
					a.watchModel()
					return a.doc != nil && (a.doc.conflict || a.doc.missingOnDisk)
				}, func() {
					ui.Dynamic(func() {
						a.watchModel()
						if a.doc != nil && (a.doc.conflict || a.doc.missingOnDisk) {
							a.conflictBannerView(a.doc, a.palette())
						}
					})
				})

				// Primary writing canvas (WYSIWYG or Source mode). Omitting theme from
				// editorPaneKey lets Light/Dark switching crossfade live without remount flash.
				ui.DynamicOn(func() editorPaneKey {
					a.watchModel()
					return editorPaneKey{
						doc:         a.doc,
						sourceMode:  a.sourceMode,
						sourceSplit: a.sourceSplit,
						swapped:     a.sourceSplitSwapped,
					}
				}, func(k editorPaneKey) {
					if k.doc == nil {
						return
					}
					th := a.currentUITheme()
					host := ui.Column().Key("editor-canvas-host").Style(
						s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0),
						pageFadeTransition,
						s.Enter(s.Opacity(0)),
					)
					host.Children(func() {
						if k.sourceMode {
							a.sourceView(k.doc, th)
						} else if k.doc.ed != nil {
							editor.View(k.doc.ed, a.editorOptionsFor(k.doc, th))
						}
					})
				})

				// Quiet folio footer (same paper tone, no harsh divider; stays mounted
				// so Height + Opacity animate smoothly when entering/exiting focus mode).
				a.statusBarView()
			})
		})

		// Stationary top-left sidebar toggle & history controls anchored directly
		// on root so they stay rock-steady under the pointer while the sidebar
		// slides open or closed (zero double-button flicker, zero PaddingLeft snap).
		a.topLeftWindowControls(c)

		// Floating toast / undo feedback bar.
		ui.Show(func() bool {
			a.watchModel()
			return a.toastText != ""
		}, func() {
			a.toastView()
		})

		// Modal dialogs: DynamicOn keyed only by modalKind + language so switching
		// Settings tabs, themes, or Search options never remounts or flashes the card.
		ui.DynamicOn(func() modalMountKey {
			a.watchModel()
			lang := ""
			if a.prefs != nil {
				lang = a.prefs.Language
			}
			return modalMountKey{
				modal: a.modal,
				lang:  lang,
			}
		}, func(k modalMountKey) {
			if k.modal != modalNone {
				a.modalOverlayView(k.modal)
			}
		})
	})
}

func (a *App) registerShortcuts() {
	_ = a.shortcutGeneration()
	a.commandShortcut("sidebar", a.toggleSidebar)
	a.commandShortcut("source", a.toggleSourceMode)
	a.commandShortcut("source-split", a.toggleSourceSplit)
	a.commandShortcut("palette", func() { a.openPalette(false) })
	a.commandShortcut("project-search", a.openProjectSearch)
	a.commandShortcut("new-doc", a.newDocAction)
	a.commandShortcut("new-window", a.newWindowAction)
	a.commandShortcut("close-window", a.closeWindowAction)
	a.commandShortcut("open-file", a.openFileDialog)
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

func (a *App) topLeftWindowControls(c *ui.Context) {
	hovered := ui.NewSignal(false)
	strip := ui.Row().Key("top-left-controls").Style(
		s.Position(s.Absolute),
		s.Top(0),
		s.Left(0),
		s.Height(topBarHeight),
		s.Align(s.Center),
		s.Gap(2),
		s.PaddingLeft(func() float32 {
			leftInset := c.TitleBar().Get().Left
			if leftInset < 10 {
				leftInset = 10
			}
			return leftInset
		}),
		s.Opacity(func() float32 {
			if hovered.Get() || a.topBarHovered.Get() || a.moreMenuOpen.Get() || a.projectSwitcherOpen.Get() {
				return 1
			}
			return 0.55
		}),
		recedeTransition,
	)
	strip.OnHover(hovered.Set)
	strip.Children(func() {
		ui.Dynamic(func() {
			a.watchModel()
			a.zineIconBtn("sidebar-toggle-btn", iconSidebar, "", false, a.withKey("大纲侧边栏", "sidebar"), a.toggleSidebar)
			if a.projectRoot != "" {
				backBtn := a.zineIconBtn("sidebar-back-btn", iconBack, "", false, a.withKey("后退", "back"), func() { a.goHistory(-1) })
				if !a.canGoHistory(-1) {
					backBtn.Style(s.Opacity(0.30))
				}
				fwdBtn := a.zineIconBtn("sidebar-forward-btn", iconForward, "", false, a.withKey("前进", "forward"), func() { a.goHistory(1) })
				if !a.canGoHistory(1) {
					fwdBtn.Style(s.Opacity(0.30))
				}
			}
		})
	})
}

func (a *App) topBarView(c *ui.Context) {
	centerSafePad := float32(116)
	if hasAppWindowControls() {
		centerSafePad = 204
	}

	chromeOpacity := func() float32 {
		if a.topBarHovered.Get() || a.moreMenuOpen.Get() || a.projectSwitcherOpen.Get() {
			return 1
		}
		return 0.52
	}
	winCtrlOpacity := func() float32 {
		if a.topBarHovered.Get() {
			return 1
		}
		return 0.68
	}

	bar := ui.Row().Key("top-bar").Style(
		s.Width(s.Fill),
		s.Height(topBarHeight),
		s.Background(func() s.Color { a.watchModel(); return a.palette().topBarBg }),
		s.Align(s.Center),
		s.PaddingRight(8),
		s.PaddingLeft(10),
		themeColorTransition,
	)
	bar.DragWindow()
	bar.OnHover(a.topBarHovered.Set)

	bar.Children(func() {
		ui.Spacer()

		// Right actions: Quick Switcher, Theme toggle, More menu + breathing space + Window controls.
		rightGrp := ui.Row().Key("topbar-right").Style(s.Align(s.Center), s.Gap(2))
		rightGrp.Children(func() {
			tools := ui.Row().Key("topbar-tools").Style(
				s.Align(s.Center), s.Gap(2),
				s.Opacity(chromeOpacity),
				recedeTransition,
			)
			tools.Children(func() {
				ui.Dynamic(func() {
					a.watchModel()
					th := a.currentUITheme()
					pal := a.palette()
					a.zineIconBtn("topbar-palette", iconSearch, "", false, a.withKey("快速切换 / 搜索", "palette"), func() {
						a.openPalette(false)
					})
					a.lightDarkToggleButton(pal)
					a.moreMenuButton(th, pal)
				})
			})

			if hasAppWindowControls() {
				winWrap := ui.Row().Key("window-controls-wrap").Style(
					s.Align(s.Center), s.PaddingLeft(10),
					s.Opacity(winCtrlOpacity),
					recedeTransition,
				)
				winWrap.Children(func() {
					ui.Dynamic(func() {
						a.watchModel()
						a.windowButtonsView(a.currentUITheme(), a.palette())
					})
				})
			}
		})

		// True geometric center of the paper sheet: never skewed by left/right buttons.
		centerLayer := ui.Row().Key("topbar-center").Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
			s.Justify(s.Center), s.Align(s.Center),
			s.PaddingX(centerSafePad),
		).PassThrough(true)
		centerLayer.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				a.titleSwitcherView(a.currentUITheme(), a.palette())
			})
		})

		// Scroll-reactive bottom hairline + delicate vermilion reading-progress ink rule.
		ui.Box().Key("topbar-scroll-rule").Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1),
			s.Background(func() s.Color { a.watchModel(); return a.palette().hairline }),
			s.Opacity(func() float32 {
				scrolled, _ := a.activeScrollProgress()
				if scrolled {
					return 1
				}
				return 0
			}),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Colors: true}),
		).PassThrough(true)

		ui.Box().Key("topbar-reading-progress").Style(
			s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(1.5),
			s.Background(func() s.Color { a.watchModel(); return a.palette().accent.Alpha(0.82) }),
			s.Width(func() s.Length {
				scrolled, frac := a.activeScrollProgress()
				if !scrolled || frac <= 0 {
					return s.Percent(0)
				}
				return s.Percent(frac * 100)
			}),
			s.Opacity(func() float32 {
				scrolled, frac := a.activeScrollProgress()
				if scrolled && frac > 0 {
					return 1
				}
				return 0
			}),
			progressBarTransition,
		).PassThrough(true)
	})
}

func (a *App) titleSwitcherView(th *ui.Theme, pal zinePalette) {
	parts := ui.MenuBase(a.projectSwitcherOpen)
	trig := parts.Trigger
	trig.Key("topbar-title-switcher")
	trig.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Height(26), s.PaddingX(10), s.Radius(6),
		s.MinWidth(0), s.Shrink(1),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
		s.Pressed(s.Background(pal.surfaceActive), s.Scale(0.98)),
		controlTransition,
	)
	trig.Tooltip(tr("切换或打开文档", "Switch or open document"))
	trig.Children(func() {
		title := a.docDisplayTitle(a.doc)
		ui.Show(func() bool {
			a.watchModel()
			return a.doc != nil && a.doc.isDirty()
		}, func() {
			ui.Box().Key("dirty-dot").Style(
				s.Size(5.5), s.Radius(999), s.Background(pal.accent), s.NoShrink(true),
				ui.Animate(&ui.Transition{
					Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
					ExitDuration: 120 * time.Millisecond,
					Opacity:      true,
					Pose:         true,
				}),
				s.Enter(s.Opacity(0), s.Scale(0.5)),
				s.Exit(s.Opacity(0), s.Scale(0.5)),
			)
		})
		ui.Text(title).Key("topbar-title").Style(
			s.FontSize(13), s.FontWeight(550), s.LetterSpacing(0.25),
			s.TextColor(pal.text), s.MaxLines(1),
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
		iconView(iconChevronDown, 11, pal.textSubtle).Style(
			s.Opacity(func() float32 {
				if a.topBarHovered.Get() || a.projectSwitcherOpen.Get() {
					return 0.9
				}
				return 0.48
			}),
			recedeTransition,
		)
	})

	opts := editor.GlassPopoverMenuButtonOptions(th, a.currentPageStyle(), ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.Center},
		Open:      a.projectSwitcherOpen,
	})
	editor.GlassPopupPage(parts, opts, a.currentPageStyle, func() s.Color { return a.palette().accent }, a.modelChanged, func(m *editor.PopupMenu) {
		if others := a.otherOpenWindows(); len(others) > 0 && a.host != nil {
			allWins := a.host.Windows()
			const maxInlineWins = 8
			shownWins := allWins
			if len(shownWins) > maxInlineWins {
				shownWins = shownWins[:maxInlineWins]
			}
			for _, w := range shownWins {
				winApp := w
				if winApp == nil || winApp.closed {
					continue
				}
				lbl := winApp.docDisplayTitle(winApp.doc)
				if winApp.doc != nil && winApp.doc.isDirty() {
					lbl = "● " + lbl
				}
				editor.GlassChoiceItem(m, lbl, winApp == a).OnClick(func() {
					a.host.FocusWindow(winApp)
				})
			}
			m.Separator()
		}

		if a.projectRoot != "" && len(a.projectDocs) > 1 {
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
					a.switchToProjectDoc(r)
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

		a.menuKey(editor.GlassMenuItem(m, iconFilePlus, tr("新建文档", "New Document")), "new-doc").OnClick(a.newDocAction)
		a.menuKey(editor.GlassMenuItem(m, iconFile, tr("打开文档…", "Open Document…")), "open-file").OnClick(a.openFileDialog)

		if recents := a.recentDocumentPaths(); len(recents) > 0 {
			editor.GlassSubmenuItem(m, iconFolder, tr("最近打开的文档", "Recent Documents"), func(sub *editor.PopupMenu) {
				curPath := a.docDiskPath(a.doc)
				for _, fp := range recents {
					p := fp
					lbl := vault.Title(filepath.Base(p)) + "  ·  " + filepath.Base(filepath.Dir(p))
					editor.GlassChoiceItem(sub, lbl, curPath != "" && sameDiskFile(curPath, p)).OnClick(func() {
						a.openRecentDocument(p)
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
	})
}

func (a *App) lightDarkToggleButton(pal zinePalette) {
	tip := tr("切换到深色模式", "Switch to Dark Mode")
	icon := iconMoon
	iconKey := "theme-icon-moon"
	if pal.dark {
		tip = tr("切换到浅色模式", "Switch to Light Mode")
		icon = iconSun
		iconKey = "theme-icon-sun"
	}
	el := ui.Row().Key("topbar-theme").Style(
		s.Align(s.Center), s.Justify(s.Center), s.MinWidth(28), s.Height(26), s.PaddingX(6), s.Radius(5),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
		s.Pressed(s.Background(pal.surfaceActive), s.Scale(0.95)),
		controlTransition,
	)
	el.Tooltip(tip)
	el.OnClick(a.toggleLightDark)
	el.Children(func() {
		ui.Icon(icon).Key(iconKey).Style(
			s.Size(14.5), s.TextColor(pal.textMuted),
			ui.Animate(&ui.Transition{
				Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
				Opacity:   true,
				Pose:      true,
				Colors:    true,
			}),
			s.Enter(s.Opacity(0), s.Rotate(-35), s.Scale(0.85)),
		)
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
		controlTransition,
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
		a.menuKey(editor.GlassMenuItem(m, iconFile, tr("打开文档…", "Open Document…")), "open-file").OnClick(a.openFileDialog)
		a.menuKey(editor.GlassMenuItem(m, iconCheck, i18n.T("保存")), "save").OnClick(a.saveAction)
		a.menuKey(editor.GlassMenuItem(m, iconDownload, i18n.T("另存为…")), "save-as").OnClick(a.saveAsDialog)
		m.Separator()

		a.menuKey(editor.GlassCheckMenuItem(m, iconCode, i18n.T("源码模式"), a.sourceMode && !a.sourceSplit), "source").OnClick(a.clickSourceChip)
		a.menuKey(editor.GlassCheckMenuItem(m, iconColumns2, i18n.T("分屏实时预览"), a.sourceMode && a.sourceSplit), "source-split").OnClick(a.toggleSourceSplit)
		if a.sourceMode && a.sourceSplit {
			editor.GlassMenuItem(m, iconArrowLeftRight, i18n.T("左右互换")).OnClick(a.swapSourceSplit)
		}
		a.menuKey(editor.GlassCheckMenuItem(m, iconMaximize2, i18n.T("专注模式"), a.focusMode), "focus").OnClick(a.toggleFocusMode)
		a.menuKey(editor.GlassCheckMenuItem(m, iconType, i18n.T("打字机模式"), a.prefs != nil && a.prefs.Typewriter), "typewriter").OnClick(a.toggleTypewriter)
		a.menuKey(editor.GlassCheckMenuItem(m, iconUnfoldHorizontal, i18n.T("全宽页面"), a.prefs != nil && a.prefs.FullWidth()), "full-width").OnClick(a.toggleFullWidth)
		editor.GlassSubmenuItem(m, iconPalette, i18n.T("主题风格"), func(sub *editor.PopupMenu) {
			cur := a.activeThemeID()
			for _, spec := range themeSpecs {
				id := spec.id
				editor.GlassChoiceItem(sub, spec.label+" · "+tr(spec.descZH, spec.descEN), cur == id).OnClick(func() {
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

		if a.doc != nil {
			a.menuKey(editor.GlassMenuItem(m, iconRefresh, i18n.T("重新加载")), "reload").OnClick(a.reloadFromDisk)
			if !a.doc.isUntitled() {
				editor.GlassMenuItem(m, iconExternalLink, i18n.RevealInFileManager()).OnClick(func() {
					a.revealPath(a.docDiskPath(a.doc))
				})
			}
		}
		a.menuKey(editor.GlassMenuItem(m, iconSettings, i18n.T("设置…")), "settings").OnClick(func() {
			a.openSettings(0)
		})
		editor.GlassMenuItem(m, iconInfo, tr("关于 NonSenseLit", "About NonSenseLit")).OnClick(a.openAbout)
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
			s.TextColor(pal.textMuted),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(pal.surfaceHover), s.TextColor(pal.text)),
			controlTransition,
		)
		minBtn.OnClick(func() {
			if a.win != nil {
				a.win.Minimize()
			}
		})
		minBtn.Children(func() {
			ui.Icon(iconMinus).Style(s.Size(13))
		})

		maxBtn := ui.Row().Key("win-maximize").Style(
			s.Align(s.Center), s.Justify(s.Center), s.Width(30), s.Height(26), s.Radius(5),
			s.TextColor(pal.textMuted),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(pal.surfaceHover), s.TextColor(pal.text)),
			controlTransition,
		)
		maxBtn.MaximizeButton()
		maxBtn.OnClick(func() {
			if a.win != nil {
				a.win.ToggleMaximize()
			}
		})
		maxBtn.Children(func() {
			ui.Icon(iconSquare).Style(s.Size(11.5))
		})

		closeBg, closeFg := captionCloseColors(th, false)
		closePressedBg, _ := captionCloseColors(th, true)
		closeBtn := ui.Row().Key("win-close").Style(
			s.Align(s.Center), s.Justify(s.Center), s.Width(30), s.Height(26), s.Radius(5),
			s.TextColor(pal.textMuted),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(closeBg), s.TextColor(closeFg)),
			s.Pressed(s.Background(closePressedBg), s.TextColor(closeFg)),
			controlTransition,
		)
		closeBtn.Role(ui.RoleButton).Label(tr("关闭窗口", "Close Window"))
		closeBtn.OnClick(func() {
			a.closeWindowAction()
		})
		closeBtn.Children(func() {
			ui.Icon(iconX).Style(s.Size(13))
		})
	})
}

func (a *App) statusBarView() {
	visible := func() bool {
		a.watchModel()
		return !a.focusMode && (a.prefs == nil || !a.prefs.StatusBarHidden)
	}
	leftOpacity := func() float32 {
		a.watchModel()
		if a.statusBarHovered.Get() || a.sourceMode {
			return 1
		}
		return 0.48
	}

	bar := ui.Row().Key("status-bar").Style(
		s.Width(s.Fill),
		s.Height(func() float32 {
			if !visible() {
				return 0
			}
			return statusBarHeight
		}),
		s.Opacity(func() float32 {
			if !visible() {
				return 0
			}
			return 1
		}),
		s.NoShrink(true),
		s.Background(func() s.Color { a.watchModel(); return a.palette().statusBarBg }),
		s.Align(s.Center),
		s.PaddingX(14),
		s.Gap(8),
		s.Overflow(s.Clip),
		statusBarTransition,
	).IgnoreInput(func() bool { return !visible() }).AccessHidden(func() bool { return !visible() })
	bar.OnHover(a.statusBarHovered.Set)

	bar.Children(func() {
		// Left: softly recessed view toggles.
		left := ui.Row().Key("status-left").Style(
			s.Align(s.Center), s.Gap(4),
			s.Opacity(leftOpacity),
			recedeTransition,
		)
		left.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				a.statusChip("status-source", iconCode, "", a.sourceMode && !a.sourceSplit, a.withKey("源码模式", "source"), a.clickSourceChip)
				splitLabel := ""
				if a.sourceMode && a.sourceSplit {
					splitLabel = i18n.T("分屏")
				}
				a.statusChip("status-split", iconColumns2, splitLabel, a.sourceMode && a.sourceSplit, a.withKey("分屏实时预览", "source-split"), a.toggleSourceSplit)
				if a.sourceMode && a.sourceSplit {
					a.statusChip("status-split-swap", iconArrowLeftRight, "", false, i18n.T("左右互换"), a.swapSourceSplit)
				}
			})
		})

		ui.Spacer()

		// Right: quiet folio note with tabular numerals (LF/CRLF shown only in source mode).
		right := ui.Row().Key("status-right").Style(s.Align(s.Center), s.Gap(10))
		right.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				pal := a.palette()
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
				ui.Text(saveLabel).Key("status-save-state").Style(
					s.FontSize(11), s.LetterSpacing(0.2), s.TextColor(saveColor),
				)

				words := a.docWordCount(a.doc)
				mins := a.docReadMinutes(words)
				wcLabel := fmt.Sprintf(tr("%d 字", "%d words"), words)
				if mins > 0 {
					wcLabel = fmt.Sprintf(tr("%d 字 · %d 分钟", "%d words · %d min"), words, mins)
				}
				ui.Text(wcLabel).Key("status-word-count").Style(
					s.FontSize(11), s.FontFeatures("tnum"), s.LetterSpacing(0.15), s.TextColor(pal.textSubtle),
				)

				if a.prefs != nil && a.prefs.Zoom() != 1.0 {
					pct := fmt.Sprintf("%d%%", int(a.prefs.Zoom()*100+0.5))
					a.statusChip("status-zoom", nil, pct, false, i18n.T("点击重置缩放 (100%)"), a.resetZoom)
				}

				if a.sourceMode {
					le := a.lineEndingLabel(a.doc)
					a.statusChip("status-line-ending", nil, le, false, i18n.T("切换换行符 (LF / CRLF)"), a.toggleLineEnding)
				}
			})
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
		controlTransition,
	)
	if tip != "" {
		el.Tooltip(tip)
		if label == "" {
			el.Role(ui.RoleButton).Label(tip)
		}
	}
	el.OnClick(onClick)
	el.Children(func() {
		if icon != nil {
			iconView(icon, 12.5, fg)
		}
		if label != "" {
			ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(fg))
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
		s.Padding(7, 16),
		s.Align(s.Center),
		s.Gap(10),
		bannerTransition,
		s.Enter(s.Opacity(0), s.Y(-6)),
		s.Exit(s.Opacity(0), s.Y(-4)),
	)
	bar.Children(func() {
		iconView(iconAlert, 14, pal.accent)
		ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(pal.text), s.Grow(1))
		if !d.missingOnDisk {
			a.zineSmallBtn("conflict-compare", tr("对比与合并…", "Compare & Merge…"), true, func() {
				a.openConflictMergeModal(d)
			})
			a.zineSmallBtn("conflict-reload", i18n.T("重新载入磁盘版本"), false, a.reloadFromDisk)
			a.zineSmallBtn("conflict-keep", i18n.T("保留当前内容并保存"), false, a.keepMineResolveConflict)
		} else {
			a.zineSmallBtn("conflict-keep", i18n.T("保留当前内容并保存"), true, a.keepMineResolveConflict)
		}
	})
}

func (a *App) toastView() {
	wrap := ui.Box().Key("toast-overlay").Style(
		s.Position(s.Absolute), s.Right(18), s.Bottom(statusBarHeight+14), s.ZIndex(50),
	)
	wrap.Children(func() {
		pill := ui.Row().Key("toast-pill").Style(
			s.Align(s.Center), s.Gap(10),
			s.Padding(8, 13),
			s.Radius(8),
			s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				a.watchModel()
				pal := a.palette()
				if a.toastKind == toastError {
					return pal.danger.Alpha(0.42)
				}
				return pal.hairline
			}),
			s.Shadow(func() s.BoxShadow {
				a.watchModel()
				return s.BoxShadow{Y: 8, Blur: 22, Color: a.palette().shadow}
			}),
			toastTransition,
			s.Enter(s.Opacity(0), s.Y(10)),
			s.Exit(s.Opacity(0), s.Y(6)),
		)
		pill.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				pal := a.palette()
				if a.toastKind == toastError {
					iconView(iconAlert, 14, pal.danger)
				}
				ui.Text(a.toastText).Style(s.FontSize(12.5), s.TextColor(pal.text))
				if a.toastUndo != nil {
					undo := a.toastUndo
					actionLabel := a.toastActionLabel
					if actionLabel == "" {
						actionLabel = i18n.T("撤销")
					}
					a.zineSmallBtn("toast-undo", actionLabel, true, func() {
						a.dismissToast()
						undo()
					})
				}
				a.zineIconBtn("toast-close", iconX, "", false, "", a.dismissToast)
			})
		})
	})
}

func (a *App) modalOverlayView(kind modalKind) {
	scrim := ui.Column().Key("modal-scrim").Style(
		s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
		s.ZIndex(80),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalScrim }),
		s.Align(s.Center), s.Justify(s.Center),
		modalScrimTransition,
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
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
		switch kind {
		case modalPalette:
			a.paletteModalView()
		case modalSearch:
			a.searchModalView()
		case modalSettings:
			a.settingsModalView()
		case modalUnsaved:
			a.unsavedModalView()
		case modalRename:
			a.renameModalView()
		case modalConflictMerge:
			a.conflictMergeModalView()
		}
	})
}

func (a *App) closeModal() {
	wasUnsaved := a.modal == modalUnsaved
	a.modal = modalNone
	a.recording = ""
	a.unsavedProceed = nil
	a.conflictMergeDoc = nil
	a.conflictMergeRes = nil
	a.conflictMergeDiskRaw = nil
	if wasUnsaved && a.host != nil {
		a.host.cancelQuitAll()
	}
	a.modelChanged()
}

func (a *App) dismissModalForProceed() func() {
	proceed := a.unsavedProceed
	a.modal = modalNone
	a.recording = ""
	a.unsavedProceed = nil
	a.modelChanged()
	return proceed
}

func (a *App) renameModalView() {
	pal := a.palette()
	card := ui.Column().Key("rename-modal").Style(
		s.Width(380), s.Radius(10),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 38, Color: pal.shadow}),
		s.Padding(20), s.Gap(12),
		modalCardTransition,
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(6)),
		s.Exit(s.Opacity(0), s.Scale(0.98), s.Y(4)),
	)
	card.OnClick(func() {})
	card.Children(func() {
		ui.Text(tr("重命名文档", "Rename Note")).Style(s.FontSize(14.5), s.FontWeight(650), s.TextColor(pal.text))
		inp := uimenu.BoundTextInput(a.renameInput)
		inp.Key("rename-modal-input")
		inp.Style(
			s.Width(s.Fill), s.Height(34), s.Padding(4, 10),
			s.FontSize(13), s.Radius(6),
			s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.accent.Alpha(0.75)),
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

func (a *App) unsavedModalView() {
	pal := a.palette()
	card := ui.Column().Key("unsaved-modal").Style(
		s.Width(400), s.Radius(10),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 38, Color: pal.shadow}),
		s.Padding(20), s.Gap(12),
		modalCardTransition,
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(6)),
		s.Exit(s.Opacity(0), s.Scale(0.98), s.Y(4)),
	)
	card.OnClick(func() {}) // keep clicks inside modal from dismissing scrim
	card.Children(func() {
		ui.Text(a.unsavedTitle).Style(s.FontSize(15), s.FontWeight(650), s.TextColor(pal.text))
		ui.Text(a.unsavedBody).Style(s.FontSize(13), s.TextColor(pal.textMuted), s.LineHeight(1.5))
		row := ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(6))
		row.Children(func() {
			a.zineSmallBtn("unsaved-cancel", i18n.T("取消"), false, a.closeModal)
			a.zineDangerBtn("unsaved-discard", i18n.T("不保存"), func() {
				proceed := a.dismissModalForProceed()
				if proceed != nil {
					proceed()
				}
			})
			primaryLabel := i18n.T("保存")
			if a.doc != nil && a.doc.conflict {
				primaryLabel = tr("对比与合并…", "Compare & Merge…")
			} else if a.doc != nil && a.doc.missingOnDisk {
				primaryLabel = tr("重新保存", "Save Again")
			}
			a.zineSmallBtn("unsaved-save", primaryLabel, true, func() {
				proceed := a.dismissModalForProceed()
				if a.doc != nil && a.doc.conflict {
					if a.host != nil {
						a.host.cancelQuitAll()
					}
					a.openConflictMergeModal(a.doc)
					return
				}
				if a.doc != nil && a.doc.missingOnDisk {
					if err := a.saveCurrentSyncMode(true); err == nil {
						if proceed != nil {
							proceed()
						}
					} else if a.host != nil {
						a.host.cancelQuitAll()
					}
					return
				}
				if a.doc != nil && a.doc.isUntitled() {
					a.saveAsDialogThen(proceed)
					return
				}
				if err := a.saveCurrentSync(); err == nil {
					if proceed != nil {
						proceed()
					}
				} else if a.host != nil {
					a.host.cancelQuitAll()
				}
			})
		})
	})
}

func (a *App) handleWindowDrop(files []string) {
	if len(files) == 0 {
		return
	}
	var docPaths []string
	var otherPaths []string
	for _, p := range files {
		if vault.IsMarkdown(p) {
			docPaths = append(docPaths, p)
			continue
		}
		if len(files) == 1 {
			if err := a.openDroppedFolder(p); err == nil {
				return
			}
		}
		otherPaths = append(otherPaths, p)
	}
	if len(docPaths) > 0 {
		if a.host != nil {
			a.host.OpenPaths(docPaths, a)
			return
		}
		a.confirmUnsaved(func() {
			_ = a.openSystemPath(docPaths[0])
		})
		return
	}
	if a.doc != nil && len(otherPaths) > 0 {
		a.handleDroppedFiles(a.doc, otherPaths, -1)
	}
}

func (a *App) openDroppedFolder(p string) error {
	if a.host != nil {
		_, err := a.host.OpenPath(p, a)
		return err
	}
	return a.openSystemPath(p)
}

// Reusable Zine controls.

func (a *App) zineIconBtn(key string, icon *ui.SVG, label string, active bool, tip string, onClick func()) ui.Element {
	pal := a.palette()
	fg := pal.textMuted
	hoverFg := pal.text
	bg := s.Color{}
	if active {
		fg = pal.accent
		hoverFg = pal.accent
		bg = pal.accentSoft
	}
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.MinWidth(28), s.Height(26), s.PaddingX(6), s.Radius(5),
		s.Background(bg), s.TextColor(fg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover), s.TextColor(hoverFg)),
		s.Pressed(s.Background(pal.surfaceActive), s.TextColor(hoverFg), s.Scale(0.95)),
		controlTransition,
	)
	if tip != "" {
		el.Tooltip(tip)
		if label == "" {
			el.Role(ui.RoleButton).Label(tip)
		}
	}
	el.OnClick(onClick)
	el.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Size(14.5))
		}
		if label != "" {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(550))
		}
	})
	return el
}

func (a *App) zineSmallBtn(key, label string, primary bool, onClick func()) ui.Element {
	pal := a.palette()
	bg := pal.surface
	fg := pal.text
	hoverBg := pal.surfaceActive
	if primary {
		bg = pal.accent
		fg = pal.accentText
		hoverBg = primaryHoverBg(pal)
	}
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.Height(28), s.PaddingX(12), s.Radius(6),
		s.Background(bg), s.TextColor(fg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg), s.TextColor(fg)),
		s.Pressed(s.Scale(0.97)),
		controlTransition,
	)
	el.Role(ui.RoleButton).Label(label)
	el.OnClick(onClick)
	el.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(550))
	})
	return el
}

func (a *App) zineDangerBtn(key, label string, onClick func()) ui.Element {
	pal := a.palette()
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.Height(28), s.PaddingX(12), s.Radius(6),
		s.Background(pal.dangerSoft), s.TextColor(pal.danger),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.dangerFill), s.TextColor(pal.dangerText)),
		s.Pressed(s.Background(pal.dangerFill.Mix(black, 0.12)), s.TextColor(pal.dangerText), s.Scale(0.97)),
		controlTransition,
	)
	el.Role(ui.RoleButton).Label(label)
	el.OnClick(onClick)
	el.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(550))
	})
	return el
}

func (a *App) zineSwitch(key string, on bool, onToggle func()) ui.Element {
	pal := a.palette()
	trackBg := pal.switchOffBg
	knobFg := white
	knobX := float32(0)
	if on {
		trackBg = pal.accent
		knobFg = pal.accentText
		knobX = 16
	}
	track := ui.Row().Key(key).Style(
		s.Width(36), s.Height(20), s.Radius(999), s.Padding(2),
		s.Background(trackBg), s.Align(s.Center), s.Justify(s.Start),
		s.Cursor(s.CursorPointer),
		switchTrackTransition,
	)
	track.OnClick(onToggle)
	track.Children(func() {
		ui.Box().Key(key+"-knob").Style(
			s.Size(16), s.Radius(999), s.Background(knobFg),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: black.Alpha(0.18)}),
			s.X(knobX),
			switchKnobTransition,
		)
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
