package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) sidebarView(th *ui.Theme, pal zinePalette) {
	w := prefs.NormalizeSidebarWidth(a.sidebarWidth)

	wrap := ui.Row().Key("sidebar-wrap").Style(s.Height(s.Fill), s.Width(w), s.NoShrink(true))
	wrap.Children(func() {
		aside := ui.Column().Key("sidebar").Style(
			s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
			s.Background(pal.sidebarBg),
		)
		aside.OnFileDragOver(func(over bool) {
			if a.sidebarFileHover != over {
				a.sidebarFileHover = over
				a.modelChanged()
			}
		})
		aside.OnFileDrop(func(files []string) {
			a.sidebarFileHover = false
			a.handleSidebarFileDrop(files)
		})
		aside.Children(func() {
			// Typora-classic 2-tab switcher: Files | Outline.
			a.sidebarTabsView(pal)

			if a.sidebarTab == prefs.SidebarTabOutline {
				a.outlineTabView(pal)
			} else {
				a.filesTabView(th, pal)
			}
		})

		// Crisp hairline + interactive drag-resize handle on right edge.
		a.sidebarResizeHandle(pal)
	})
}

func (a *App) sidebarTabsView(pal zinePalette) {
	row := ui.Row().Key("sidebar-tabs").Style(
		s.Width(s.Fill), s.Height(34),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.hairline),
		s.PaddingX(8), s.Gap(2),
	)
	row.Children(func() {
		tabBtn := func(key, id, label string, icon *ui.SVG) {
			active := a.sidebarTab == id
			fg := pal.textMuted
			weight := 450
			if active {
				fg = pal.text
				weight = 600
			}
			el := ui.Column().Key(key).Style(
				s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(pal.surfaceHover)),
			)
			el.OnClick(func() {
				a.setSidebarTab(id)
			})
			el.Children(func() {
				ui.Box().Style(s.Height(2))
				inner := ui.Row().Style(s.Align(s.Center), s.Gap(5))
				inner.Children(func() {
					iconView(icon, 12.5, fg)
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(weight), s.TextColor(fg))
				})
				barColor := s.Color{}
				if active {
					barColor = pal.accent
				}
				ui.Box().Style(s.Width(32), s.Height(2), s.Radius(1), s.Background(barColor))
			})
		}
		tabBtn("tab-files", prefs.SidebarTabFiles, tr("文件", "Files"), iconFolder)
		tabBtn("tab-outline", prefs.SidebarTabOutline, tr("大纲", "Outline"), iconOutline)
	})
}

func (a *App) sidebarResizeHandle(pal zinePalette) {
	handle := ui.Box().Key("sidebar-resize-handle").Style(
		s.Width(4), s.Height(s.Fill),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(pal.hairline),
		s.Cursor(s.CursorResizeColumn),
	)
	handle.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			if e.Clicks >= 2 {
				a.sidebarWidth = prefs.DefaultSidebarWidth
				a.sidebarResizing = false
				a.persistSession()
				a.modelChanged()
				return
			}
			a.sidebarResizing = true
			a.sidebarDragStartX = e.Window.X
			a.sidebarDragStartW = a.sidebarWidth
			a.optionsRevision++
			a.modelChanged()
		case ui.PointerMove:
			if !a.sidebarResizing {
				return
			}
			next := prefs.NormalizeSidebarWidth(a.sidebarDragStartW + (e.Window.X - a.sidebarDragStartX))
			if next != a.sidebarWidth {
				a.sidebarWidth = next
				a.modelChanged()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !a.sidebarResizing {
				return
			}
			a.sidebarResizing = false
			a.optionsRevision++
			a.persistSession()
			a.modelChanged()
		}
	})
}

func (a *App) filesTabView(th *ui.Theme, pal zinePalette) {
	a.projectHeaderView(th, pal)

	if a.projectRoot == "" {
		a.emptyProjectSidebarView(pal)
		return
	}

	scroll := ui.ScrollView().Key("files-tree-scroll").Style(
		s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(6),
	)
	scroll.Children(func() {
		if a.inlineEdit != nil && a.inlineEdit.isNew && a.inlineEdit.parentDir == "" {
			a.inlineEditRowView(0, pal)
		}

		if len(a.tree) == 0 && (a.inlineEdit == nil || !a.inlineEdit.isNew) {
			empty := ui.Column().Key("files-empty-project").Style(
				s.Width(s.Fill), s.Padding(24, 12), s.Align(s.Center), s.Gap(8),
			)
			empty.Children(func() {
				ui.Text(i18n.T("此文件夹暂无 Markdown 文档")).Style(
					s.FontSize(12), s.TextColor(pal.textMuted), s.TextAlign(s.Center),
				)
				a.zineSmallBtn("empty-new-doc", i18n.T("新建文档"), true, func() {
					a.startInlineCreate("", false)
				})
			})
			return
		}

		a.renderTreeNodes(a.tree, 0, pal)

		if a.fileDrag != nil && a.fileDrag.active {
			rootDrop := ui.Row().Key("file-drag-root-drop").Style(
				s.Width(s.Fill), s.Height(32), s.MarginTop(6), s.Radius(5),
				s.Align(s.Center), s.Justify(s.Center),
				s.BorderWidth(1), s.BorderColor(pal.accent.Alpha(0.4)),
				s.Background(pal.accentSoft),
			)
			rootDrop.OnPointer(func(e ui.PointerEvent) {
				if e.Kind == ui.PointerMove && a.fileDrag != nil {
					a.fileDrag.hoverDir = ""
					a.fileDrag.hoverOK = true
				}
			})
			rootDrop.Children(func() {
				ui.Text(i18n.T("移动到项目根目录")).Style(s.FontSize(11), s.TextColor(pal.accent))
			})
		}
	})
}

func (a *App) projectHeaderView(th *ui.Theme, pal zinePalette) {
	hdr := ui.Row().Key("project-header").Style(
		s.Width(s.Fill), s.Height(34),
		s.PaddingX(8), s.Align(s.Center), s.Gap(4),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.hairline),
	)
	hdr.Children(func() {
		parts := ui.MenuBase(a.projectSwitcherOpen)
		trig := parts.Trigger
		trig.Key("project-switcher")
		trig.Style(
			s.Grow(1), s.MinWidth(0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			s.Height(24), s.PaddingX(6), s.Radius(4),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(pal.surfaceHover)),
		)
		name := tr("未打开文件夹", "No Folder")
		if a.projectRoot != "" {
			name = filepath.Base(a.projectRoot)
		}
		trig.Children(func() {
			ui.Text(name).Style(
				s.FontSize(12), s.FontWeight(600), s.TextColor(pal.text), s.MaxLines(1), s.Grow(1),
			)
			iconView(iconChevronDown, 12, pal.textMuted)
		})

		opts := editor.GlassPopoverMenuButtonOptions(th, a.currentPageStyle(), ui.PopoverMenuButtonOptions{
			Open: a.projectSwitcherOpen,
		})
		editor.GlassPopupPage(parts, opts, a.currentPageStyle, func() s.Color { return a.palette().accent }, a.modelChanged, func(m *editor.PopupMenu) {
			editor.GlassMenuItem(m, iconFolderOpen, i18n.T("打开项目文件夹…")).OnClick(a.openFolderDialog)
			editor.GlassMenuItem(m, iconFile, i18n.T("打开单个文件…")).OnClick(a.openFileDialog)
			if a.projectRoot != "" {
				editor.GlassMenuItem(m, iconExternalLink, i18n.RevealInFileManager()).OnClick(func() {
					a.revealPath(a.projectRoot)
				})
				editor.GlassMenuItem(m, iconX, i18n.T("关闭当前文件夹")).OnClick(a.closeProject)
			}
			if a.prefs != nil && len(a.prefs.RecentProjects) > 0 {
				m.Separator()
				for _, rp := range a.prefs.RecentProjects {
					dir := rp
					label := filepath.Base(dir)
					editor.GlassChoiceItem(m, label, dir == a.projectRoot).OnClick(func() {
						if err := a.openProject(dir); err != nil {
							a.notifyError("无法打开最近项目：%v", err)
						}
					})
				}
			}
		})

		if a.projectRoot != "" {
			a.zineIconBtn("sidebar-new-file", iconFilePlus, "", false, i18n.T("新建文档"), func() {
				a.startInlineCreate("", false)
			})
			a.zineIconBtn("sidebar-new-folder", iconFolderPlus, "", false, i18n.T("新建文件夹"), func() {
				a.startInlineCreate("", true)
			})
		}
	})
}

func (a *App) emptyProjectSidebarView(pal zinePalette) {
	col := ui.Column().Key("sidebar-no-project").Style(
		s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(12),
	)
	col.Children(func() {
		ui.Text(i18n.T("打开任意本地文件夹作为写作项目，零隐藏配置污染。")).Style(
			s.FontSize(12), s.TextColor(pal.textMuted), s.LineHeight(1.5),
		)
		a.zineSmallBtn("sidebar-open-folder-btn", i18n.T("打开项目文件夹…"), true, a.openFolderDialog)

		if a.prefs != nil && len(a.prefs.RecentProjects) > 0 {
			ui.Text(i18n.T("最近打开")).Style(
				s.FontSize(11), s.FontWeight(600), s.TextColor(pal.textSubtle), s.PaddingTop(6),
			)
			for _, rp := range a.prefs.RecentProjects {
				dir := rp
				row := ui.Row().Key("recent-proj-"+dir).Style(
					s.Width(s.Fill), s.Height(28), s.PaddingX(8), s.Radius(5),
					s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pal.surfaceHover)),
				)
				row.OnClick(func() {
					if err := a.openProject(dir); err != nil {
						a.notifyError("打开项目失败：%v", err)
					}
				})
				row.Children(func() {
					iconView(iconFolder, 13, pal.textMuted)
					ui.Text(filepath.Base(dir)).Style(s.FontSize(12), s.TextColor(pal.text), s.MaxLines(1))
				})
			}
		}
	})
}

func (a *App) renderTreeNodes(nodes []*vault.Node, depth int, pal zinePalette) {
	densityPad := float32(27)
	if a.prefs != nil {
		switch a.prefs.SidebarDensity {
		case "compact":
			densityPad = 24
		case "comfortable":
			densityPad = 31
		}
	}

	for _, n := range nodes {
		if n == nil {
			continue
		}
		node := n
		if a.inlineEdit != nil && !a.inlineEdit.isNew && a.inlineEdit.targetRel == node.Path {
			a.inlineEditRowView(depth, pal)
			if node.Dir && a.expandedDirs[node.Path] {
				a.renderTreeNodes(node.Children, depth+1, pal)
			}
			continue
		}

		if node.Dir {
			a.renderFolderNode(node, depth, densityPad, pal)
			if a.expandedDirs[node.Path] {
				if a.inlineEdit != nil && a.inlineEdit.isNew && a.inlineEdit.parentDir == node.Path {
					a.inlineEditRowView(depth+1, pal)
				}
				a.renderTreeNodes(node.Children, depth+1, pal)
			}
		} else {
			a.renderFileNode(node, depth, densityPad, pal)
		}
	}
}

func (a *App) renderFolderNode(node *vault.Node, depth int, rowH float32, pal zinePalette) {
	expanded := a.expandedDirs[node.Path]
	isDropTarget := a.fileDrag != nil && a.fileDrag.active && a.fileDrag.hoverOK && a.fileDrag.hoverDir == node.Path

	bg := s.Color{}
	if isDropTarget {
		bg = pal.accentSoft
	}

	row := ui.Row().Key("tree-dir-"+node.Path).Style(
		s.Width(s.Fill), s.Height(rowH),
		s.Padding(0, 8, 0, float32(8+depth*14)),
		s.Align(s.Center), s.Gap(5), s.Radius(5),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
	)
	row.OnClick(func() {
		a.expandedDirs[node.Path] = !expanded
		a.persistSession()
		a.modelChanged()
	})
	a.attachFileDrag(row, node.Path, true)
	a.contextMenu(row, func(m *editor.PopupMenu) {
		editor.GlassMenuItem(m, iconFilePlus, i18n.T("在此新建文档")).OnClick(func() {
			a.expandedDirs[node.Path] = true
			a.startInlineCreate(node.Path, false)
		})
		editor.GlassMenuItem(m, iconFolderPlus, i18n.T("在此新建子文件夹")).OnClick(func() {
			a.expandedDirs[node.Path] = true
			a.startInlineCreate(node.Path, true)
		})
		m.Separator()
		editor.GlassMenuItem(m, iconPencil, i18n.T("重命名")).OnClick(func() {
			a.startInlineRename(node.Path, true)
		})
		editor.GlassMenuItem(m, iconExternalLink, i18n.RevealInFileManager()).OnClick(func() {
			if full, err := vault.Resolve(a.projectRoot, node.Path); err == nil {
				a.revealPath(full)
			}
		})
		m.Separator()
		editor.GlassDangerMenuItem(m, iconTrash, i18n.T("移至回收站")).OnClick(func() {
			a.deleteProjectItem(node.Path, true)
		})
	})

	row.Children(func() {
		chev := iconChevronRight
		if expanded {
			chev = iconChevronDown
		}
		iconView(chev, 12, pal.textSubtle)
		fIcon := iconFolder
		if expanded {
			fIcon = iconFolderOpen
		}
		iconView(fIcon, 13.5, pal.textMuted)
		ui.Text(node.Name).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(pal.text), s.MaxLines(1), s.Grow(1))
	})
}

func (a *App) renderFileNode(node *vault.Node, depth int, rowH float32, pal zinePalette) {
	active := a.doc != nil && a.doc.rel == node.Path
	bg := s.Color{}
	fg := pal.textMuted
	weight := 420
	if active {
		bg = pal.surfaceActive
		fg = pal.text
		weight = 580
	}

	row := ui.Row().Key("tree-file-"+node.Path).Style(
		s.Width(s.Fill), s.Height(rowH),
		s.Padding(0, 8, 0, float32(8+depth*14)),
		s.Align(s.Center), s.Gap(6), s.Radius(5),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
	)
	row.OnClick(func() {
		if err := a.openProjectDoc(node.Path, true); err != nil {
			a.notifyError("打开文档失败：%v", err)
		}
	})
	a.attachFileDrag(row, node.Path, false)
	a.contextMenu(row, func(m *editor.PopupMenu) {
		editor.GlassMenuItem(m, iconPencil, i18n.T("重命名")).OnClick(func() {
			a.startInlineRename(node.Path, false)
		})
		editor.GlassMenuItem(m, iconCopy, i18n.T("创建副本")).OnClick(func() {
			a.duplicateProjectFile(node.Path)
		})
		editor.GlassMenuItem(m, iconExternalLink, i18n.RevealInFileManager()).OnClick(func() {
			if full, err := vault.Resolve(a.projectRoot, node.Path); err == nil {
				a.revealPath(full)
			}
		})
		m.Separator()
		editor.GlassDangerMenuItem(m, iconTrash, i18n.T("移至回收站")).OnClick(func() {
			a.deleteProjectItem(node.Path, false)
		})
	})

	row.Children(func() {
		accentBar := s.Color{}
		if active {
			accentBar = pal.accent
		}
		ui.Box().Style(s.Width(2), s.Height(14), s.Radius(1), s.Background(accentBar))
		iconView(iconFile, 13, fg)
		ui.Text(vault.Title(node.Name)).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg), s.MaxLines(1), s.Grow(1))
	})
}

func (a *App) attachFileDrag(el ui.Element, rel string, isDir bool) {
	el.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			a.fileDrag = &fileDragState{
				srcRel:  rel,
				isDir:   isDir,
				startPt: e.Window,
				curPt:   e.Window,
			}
		case ui.PointerMove:
			if a.fileDrag == nil {
				return
			}
			a.fileDrag.curPt = e.Window
			dx := e.Window.X - a.fileDrag.startPt.X
			dy := e.Window.Y - a.fileDrag.startPt.Y
			if !a.fileDrag.active && (dx*dx+dy*dy) > 36 {
				a.fileDrag.active = true
				a.modelChanged()
			}
			if a.fileDrag.active && isDir && a.fileDrag.srcRel != rel {
				if !strings.HasPrefix(rel+"/", a.fileDrag.srcRel+"/") {
					if a.fileDrag.hoverDir != rel || !a.fileDrag.hoverOK {
						a.fileDrag.hoverDir = rel
						a.fileDrag.hoverOK = true
						a.modelChanged()
					}
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			if a.fileDrag == nil {
				return
			}
			drag := a.fileDrag
			a.fileDrag = nil
			if drag.active && drag.hoverOK {
				a.moveProjectItem(drag.srcRel, drag.hoverDir, drag.isDir)
			}
			a.modelChanged()
		}
	})
}

func (a *App) startInlineCreate(parentDir string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	defaultVal := i18n.T("未命名")
	if isDir {
		defaultVal = i18n.T("新建文件夹")
	}
	a.inlineEdit = &inlineEditState{
		isNew:     true,
		isDir:     isDir,
		parentDir: parentDir,
		value:     ui.NewSignal(defaultVal),
		focusReq:  true,
	}
	a.modelChanged()
}

func (a *App) startInlineRename(rel string, isDir bool) {
	base := filepath.Base(rel)
	if !isDir {
		base = vault.Title(base)
	}
	a.inlineEdit = &inlineEditState{
		isNew:     false,
		isDir:     isDir,
		targetRel: rel,
		value:     ui.NewSignal(base),
		focusReq:  true,
	}
	a.modelChanged()
}

func (a *App) inlineEditRowView(depth int, pal zinePalette) {
	ed := a.inlineEdit
	if ed == nil {
		return
	}
	row := ui.Row().Key("sidebar-inline-edit").Style(
		s.Width(s.Fill), s.Height(28),
		s.Padding(0, 8, 0, float32(10+depth*14)),
		s.Align(s.Center), s.Gap(6),
	)
	row.Children(func() {
		ic := iconFile
		if ed.isDir {
			ic = iconFolder
		}
		iconView(ic, 13, pal.accent)

		inp := uimenu.BoundTextInput(ed.value)
		inp.Key("sidebar-inline-input")
		inp.Style(
			s.Grow(1), s.MinWidth(0), s.Height(24), s.Padding(2, 6),
			s.FontSize(12.5), s.Radius(4),
			s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.accent),
			s.TextColor(pal.text),
		)
		if ed.focusReq {
			ed.focusReq = false
			inp.AutoFocus()
		}
		inp.OnSubmit(func() {
			a.commitInlineEdit()
		})
		inp.OnKey(func(e ui.KeyEvent) bool {
			if e.Key == ui.KeyEscape {
				a.inlineEdit = nil
				a.modelChanged()
				return true
			}
			return false
		})
		inp.OnFocusLeave(func() {
			if a.inlineEdit == ed {
				a.commitInlineEdit()
			}
		})
		a.textInputMenu(inp.Element)
	})
}

func (a *App) commitInlineEdit() {
	ed := a.inlineEdit
	if ed == nil {
		return
	}
	a.inlineEdit = nil
	name := strings.TrimSpace(ed.value.Peek())
	if name == "" {
		a.modelChanged()
		return
	}
	if ed.isNew {
		if ed.isDir {
			rel, err := vault.Mkdir(a.projectRoot, ed.parentDir, name)
			if err != nil {
				a.notifyError("创建文件夹失败：%v", err)
			} else {
				a.expandedDirs[rel] = true
				a.refreshTree()
			}
		} else {
			a.createProjectFile(ed.parentDir, name)
		}
		a.modelChanged()
		return
	}
	a.renameProjectItem(ed.targetRel, name, ed.isDir)
}

func (a *App) renameProjectItem(oldRel, newName string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	a.flushPendingSave()
	oldDocs := a.projectMarkdownList()
	newRel, err := vault.Rename(a.projectRoot, oldRel, newName)
	if err != nil {
		a.notifyError("重命名失败：%v", err)
		return
	}
	if newRel == oldRel {
		a.modelChanged()
		return
	}
	a.onProjectPathMoved(oldRel, newRel, isDir, oldDocs)
}

func (a *App) moveProjectItem(srcRel, dstDirRel string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	curParent := filepath.ToSlash(filepath.Dir(srcRel))
	if curParent == "." {
		curParent = ""
	}
	if curParent == dstDirRel {
		return
	}
	a.flushPendingSave()
	oldDocs := a.projectMarkdownList()
	newRel, err := vault.Move(a.projectRoot, srcRel, dstDirRel)
	if err != nil {
		a.notifyError("移动失败：%v", err)
		return
	}
	if dstDirRel != "" {
		a.expandedDirs[dstDirRel] = true
	}
	a.onProjectPathMoved(srcRel, newRel, isDir, oldDocs)
}

func (a *App) onProjectPathMoved(oldRel, newRel string, isDir bool, oldDocs []string) {
	if a.doc != nil && a.doc.rel != "" {
		if updated, ok := remapMovedPath(a.doc.rel, oldRel, newRel, isDir); ok {
			a.doc.rel = updated
		}
	}
	for i := range a.history {
		if updated, ok := remapMovedPath(a.history[i].rel, oldRel, newRel, isDir); ok {
			a.history[i].rel = updated
		}
	}
	if isDir {
		nextExp := make(map[string]bool, len(a.expandedDirs))
		for k, v := range a.expandedDirs {
			if updated, ok := remapMovedPath(k, oldRel, newRel, true); ok {
				nextExp[updated] = v
			} else {
				nextExp[k] = v
			}
		}
		a.expandedDirs = nextExp
	}

	updated := a.rewriteProjectLinksOnMove(oldRel, newRel, isDir, oldDocs)
	a.refreshTree()
	a.persistSession()
	a.scheduleSearchRefresh()
	if updated > 0 {
		a.notify("已更新 %d 篇文档中的相对路径引用", updated)
	} else {
		a.modelChanged()
	}
}

func (a *App) duplicateProjectFile(rel string) {
	if a.projectRoot == "" {
		return
	}
	content, err := vault.Read(a.projectRoot, rel)
	if err != nil {
		a.notifyError("读取文件失败：%v", err)
		return
	}
	dir := filepath.ToSlash(filepath.Dir(rel))
	if dir == "." {
		dir = ""
	}
	base := vault.Title(rel) + " " + i18n.T("副本")
	newRel, err := vault.CreateFile(a.projectRoot, dir, base, ".md", content)
	if err != nil {
		a.notifyError("创建副本失败：%v", err)
		return
	}
	a.refreshTree()
	_ = a.openProjectDoc(newRel, true)
	a.scheduleSearchRefresh()
}

func (a *App) deleteProjectItem(rel string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	full, err := vault.Resolve(a.projectRoot, rel)
	if err != nil {
		return
	}
	if err := a.trashPath(full); err != nil {
		a.notifyError("移至回收站失败：%v", err)
		return
	}
	wasActive := a.doc != nil && (a.doc.rel == rel || (isDir && strings.HasPrefix(a.doc.rel, rel+"/")))
	a.refreshTree()
	if wasActive {
		if first := firstMarkdownRel(a.tree); first != "" {
			_ = a.openProjectDoc(first, false)
		} else {
			a.newUntitledDoc()
		}
	}
	a.scheduleSearchRefresh()
	a.notify("已移至系统回收站：%s", filepath.Base(rel))
}

func (a *App) handleSidebarFileDrop(files []string) {
	if a.projectRoot == "" || len(files) == 0 {
		a.handleWindowDrop(files)
		return
	}
	var lastOpened string
	for _, f := range files {
		if vault.IsMarkdown(f) {
			if rel, err := vault.ImportFile(f, a.projectRoot, ""); err == nil {
				lastOpened = rel
			}
		}
	}
	if lastOpened != "" {
		a.refreshTree()
		_ = a.openProjectDoc(lastOpened, true)
		a.scheduleSearchRefresh()
		return
	}
	a.handleWindowDrop(files)
}

func (a *App) docOutlineItems(d *document) ([]editor.OutlineItem, int) {
	if d == nil || d.ed == nil {
		return nil, -1
	}
	items := d.ed.OutlineItems()
	activeIdx := d.ed.ActiveOutlineIndex()
	// Include the leading # Title block (Kind == "title") as the H1 outline root
	// so Typora-style Outline always starts from the document's H1 title.
	if d.ed.Doc != nil && len(d.ed.Doc.Blocks) > 0 {
		first := d.ed.Doc.Blocks[0]
		if first != nil && first.Kind == "title" {
			if txt := strings.TrimSpace(first.VisibleText()); txt != "" {
				if len(items) == 0 || items[0].ID != first.ID {
					items = append([]editor.OutlineItem{{
						ID:    first.ID,
						Level: 1,
						Text:  txt,
					}}, items...)
					if activeIdx >= 0 {
						activeIdx++
					} else {
						activeIdx = 0
					}
				}
			}
		}
	}
	if len(items) > 0 && activeIdx < 0 {
		activeIdx = 0
	}
	return items, activeIdx
}

func (a *App) outlineTabView(pal zinePalette) {
	items, activeIdx := a.docOutlineItems(a.doc)

	if len(items) == 0 {
		empty := ui.Column().Key("outline-empty").Style(
			s.Grow(1), s.Width(s.Fill), s.Padding(28, 16), s.Align(s.Center), s.Gap(6),
		)
		empty.Children(func() {
			iconView(iconOutline, 20, pal.textSubtle)
			ui.Text(i18n.T("当前文档暂无标题")).Style(s.FontSize(12.5), s.TextColor(pal.textMuted))
			ui.Text(i18n.T("输入 # 加空格创建标题")).Style(s.FontSize(11.5), s.TextColor(pal.textSubtle))
		})
		return
	}

	minLevel := items[0].Level
	for _, it := range items {
		if it.Level < minLevel {
			minLevel = it.Level
		}
	}

	scroll := ui.ScrollView().Key("outline-scroll").Style(
		s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8, 6),
	)
	scroll.Children(func() {
		for idx, it := range items {
			item := it
			isActive := idx == activeIdx
			indent := float32((item.Level - minLevel) * 12)
			if indent < 0 {
				indent = 0
			}

			fg := pal.textMuted
			bg := s.Color{}
			weight := 430
			if isActive {
				fg = pal.text
				bg = pal.surfaceActive
				weight = 580
			}
			isBeforeTarget := a.outlineDrag != nil && a.outlineDrag.active && a.outlineDrag.beforeID == item.ID

			rowStyle := []s.Attr{
				s.Width(s.Fill), s.MinHeight(26),
				s.Padding(4, 8, 4, 8+indent),
				s.Align(s.Center), s.Gap(6), s.Radius(5),
				s.Background(bg),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(pal.surfaceHover)),
			}
			if isBeforeTarget {
				rowStyle = append(rowStyle, s.BorderWidth(2, 0, 0, 0), s.BorderColor(pal.accent))
			}

			row := ui.Row().Key(fmt.Sprintf("outline-%s-%d", item.ID, idx)).Style(rowStyle...)
			row.OnClick(func() {
				if a.doc == nil || a.doc.ed == nil {
					return
				}
				if a.doc.rel != "" {
					a.pushHistory(historyEntry{rel: a.doc.rel, blockID: item.ID})
				}
				if a.sourceMode {
					a.toggleSourceMode()
				}
				a.doc.ed.JumpToBlock(item.ID)
				a.modelChanged()
			})
			a.attachOutlineDrag(row, item.ID)

			row.Children(func() {
				barColor := s.Color{}
				if isActive {
					barColor = pal.accent
				}
				ui.Box().Style(s.Width(2), s.Height(13), s.Radius(1), s.Background(barColor))
				label := strings.TrimSpace(item.Text)
				if label == "" {
					label = i18n.T("无标题")
				}
				if item.Number != "" {
					label = item.Number + " " + label
				}
				ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg), s.MaxLines(1), s.Grow(1))
			})
		}
	})
}

func (a *App) attachOutlineDrag(el ui.Element, blockID string) {
	el.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			a.outlineDrag = &outlineDragState{
				srcID:   blockID,
				startPt: e.Window,
				curPt:   e.Window,
			}
		case ui.PointerMove:
			if a.outlineDrag == nil {
				return
			}
			a.outlineDrag.curPt = e.Window
			dx := e.Window.X - a.outlineDrag.startPt.X
			dy := e.Window.Y - a.outlineDrag.startPt.Y
			if !a.outlineDrag.active && (dx*dx+dy*dy) > 36 {
				a.outlineDrag.active = true
				a.modelChanged()
			}
			if a.outlineDrag.active && a.outlineDrag.srcID != blockID && a.outlineDrag.beforeID != blockID {
				a.outlineDrag.beforeID = blockID
				a.modelChanged()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if a.outlineDrag == nil {
				return
			}
			drag := a.outlineDrag
			a.outlineDrag = nil
			if drag.active && drag.beforeID != "" && drag.beforeID != drag.srcID && a.doc != nil && a.doc.ed != nil {
				a.doc.ed.MoveSection(drag.srcID, drag.beforeID)
				a.scheduleAutosave(a.doc)
			}
			a.modelChanged()
		}
	})
}
