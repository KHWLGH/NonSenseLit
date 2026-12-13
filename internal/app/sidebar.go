package app

import (
	"fmt"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebarView renders NonSenseLit's pure Outline-only collapsible left sidebar
// with a drag-resizable right hairline (no file tree or folder-management UI).
func (a *App) sidebarView(_ *ui.Theme, pal zinePalette) {
	w := prefs.NormalizeSidebarWidth(a.sidebarWidth)

	wrap := ui.Row().Key("sidebar-wrap").Style(s.Height(s.Fill), s.Width(w), s.NoShrink(true))
	wrap.Children(func() {
		aside := ui.Column().Key("sidebar").Style(
			s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
			s.Background(pal.sidebarBg),
		)
		aside.Children(func() {
			a.outlineHeaderView(pal)
			a.outlineListView(pal)
		})

		// Crisp hairline + interactive drag-resize handle on right edge.
		a.sidebarResizeHandle(pal)
	})
}

func (a *App) outlineHeaderView(pal zinePalette) {
	hdr := ui.Row().Key("outline-header").Style(
		s.Width(s.Fill), s.Height(34),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.hairline),
		s.PaddingX(12), s.Align(s.Center), s.Gap(6),
	)
	hdr.Children(func() {
		iconView(iconOutline, 12.5, pal.accent)
		ui.Text(tr("大纲", "Outline")).Key("outline-header-label").Style(
			s.FontSize(12), s.FontWeight(600), s.TextColor(pal.text), s.Grow(1),
		)
		items, _ := a.docOutlineItems(a.doc)
		if len(items) > 0 {
			ui.Text(fmt.Sprintf("%d", len(items))).Style(
				s.FontSize(11), s.TextColor(pal.textSubtle),
			)
		}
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

func (a *App) docOutlineItems(d *document) ([]editor.OutlineItem, int) {
	if d == nil || d.ed == nil {
		return nil, -1
	}
	items := d.ed.OutlineItems()
	activeIdx := d.ed.ActiveOutlineIndex()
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

func (a *App) outlineListView(pal zinePalette) {
	items, activeIdx := a.docOutlineItems(a.doc)

	if len(items) == 0 {
		empty := ui.Column().Key("outline-empty").Style(
			s.Grow(1), s.Width(s.Fill), s.Padding(28, 16), s.Align(s.Center), s.Gap(6),
		)
		empty.Children(func() {
			iconView(iconOutline, 20, pal.textSubtle)
			ui.Text(tr("当前文档暂无标题", "No Headings Yet")).Style(
				s.FontSize(12.5), s.TextColor(pal.textMuted),
			)
			ui.Text(tr("输入 # 加空格创建标题", "Type # followed by space")).Style(
				s.FontSize(11.5), s.TextColor(pal.textSubtle),
			)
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
					label = tr("无标题", "Untitled")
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
