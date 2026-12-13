package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type outlineActiveBarMatch struct{}

// sidebarView renders NonSenseLit's full-height left book-spine Contents sidebar.
// It uses a soft cover-tinted surface (no permanent 1px frame border or double
// header rules), quiet editorial TOC typography, and a sliding vermilion indicator.
func (a *App) sidebarView(c *ui.Context) {
	visible := func() bool {
		a.watchSidebar()
		return a.sidebarOpen && !a.focusMode
	}
	wrap := ui.Row().Key("sidebar-wrap").Style(
		s.Height(s.Fill),
		s.Width(func() float32 {
			if !visible() {
				return 0
			}
			return prefs.NormalizeSidebarWidth(a.sidebarWidth)
		}),
		s.Opacity(func() float32 {
			if !visible() {
				return 0
			}
			return 1
		}),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		s.Background(func() s.Color { a.watchModel(); return a.palette().sidebarBg }),
		sidebarTransition,
		s.When(func() bool { a.watchSidebar(); return a.sidebarResizing }, ui.Animate(nil)),
	).IgnoreInput(func() bool { return !visible() }).AccessHidden(func() bool { return !visible() })
	ui.Watch(wrap.Transitioning().Get, func(active, _ bool) {
		if active != a.sidebarTransitioning {
			a.sidebarTransitioning = active
			a.syncEditorResizing()
		}
	})
	wrap.Children(func() {
		aside := ui.Column().Key("sidebar").Style(
			s.Width(func() float32 { a.watchSidebar(); return prefs.NormalizeSidebarWidth(a.sidebarWidth) }),
			s.Height(s.Fill),
			s.NoShrink(true),
			s.MinWidth(0),
			s.X(func() float32 {
				if !visible() {
					return -18
				}
				return 0
			}),
			sidebarSlideTransition,
			s.When(func() bool { a.watchSidebar(); return a.sidebarResizing }, ui.Animate(nil)),
		)
		aside.Children(func() {
			a.sidebarTopStrip(c)
			ui.Dynamic(func() {
				a.watchModel()
				a.outlineHeadingLabel(a.palette())
			})
			scroll := ui.ScrollView().Key("outline-scroll").Style(
				s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(2, 10, 16, 10),
			)
			// Memoize the active heading index so scrolling within the same section
			// does not tear down & recreate outline rows on every scroll pixel.
			activeOutline := ui.NewMemo(func() int {
				a.watchModel()
				_, idx := a.docOutlineItems(a.doc)
				return idx
			})
			scroll.Children(func() {
				ui.Dynamic(func() {
					a.watchModel()
					activeIdx := activeOutline.Get()
					a.outlineListItemsView(a.palette(), activeIdx)
				})
			})
		})

		// Invisible drag-resize hit zone along the spine's right edge; reveals a
		// subtle hairline only while hovered or actively dragging.
		a.sidebarResizeHandle()
	})
}

func (a *App) sidebarTopStrip(c *ui.Context) {
	// Window-drag spacer matching topBarHeight; the actual sidebar toggle and
	// history controls stay anchored in a single stationary overlay on root so
	// they never jump or double-mount while the sidebar opens and closes.
	_ = c
	strip := ui.Box().Key("sidebar-top-strip").Style(
		s.Width(s.Fill),
		s.Height(topBarHeight),
		s.NoShrink(true),
	)
	strip.DragWindow()
}

func (a *App) outlineHeadingLabel(pal zinePalette) {
	items := a.docOutlineItemsOnly(a.doc)
	row := ui.Row().Key("outline-header").Style(
		s.Width(s.Fill),
		s.Padding(12, 16, 6, 16),
		s.Align(s.Center),
		s.Gap(6),
	)
	row.Children(func() {
		ui.Text(tr("目次", "Outline")).Key("outline-header-label").Style(
			s.FontSize(10.5),
			s.FontWeight(600),
			s.LetterSpacing(1.5),
			s.TextColor(pal.textSubtle),
			s.Grow(1),
		)
		if len(items) > 0 {
			ui.Text(fmt.Sprintf("%d", len(items))).Style(
				s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(pal.textSubtle.Alpha(0.75)),
			)
		}
	})
}

func (a *App) sidebarResizeHandle() {
	handle := ui.Box().Key("sidebar-resize-handle").Style(
		s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Width(5),
		s.Cursor(s.CursorResizeColumn),
	)
	handle.OnHover(a.sidebarEdgeHovered.Set)
	handle.Children(func() {
		ui.Box().Key("sidebar-resize-indicator").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Width(1.5),
			s.Background(func() s.Color {
				a.watchModel()
				a.watchSidebar()
				pal := a.palette()
				if a.sidebarResizing {
					return pal.accent.Alpha(0.55)
				}
				return pal.hairline
			}),
			s.Opacity(func() float32 {
				a.watchSidebar()
				if a.sidebarResizing || a.sidebarEdgeHovered.Get() {
					return 1
				}
				return 0
			}),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 130 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Colors: true}),
		).PassThrough(true)
	})
	handle.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			if e.Clicks >= 2 {
				a.sidebarWidth = prefs.DefaultSidebarWidth
				a.sidebarResizing = false
				a.syncEditorResizing()
				a.schedulePersistSession()
				a.sidebarChanged()
				return
			}
			a.sidebarResizing = true
			a.sidebarDragStartX = e.Window.X
			a.sidebarDragStartW = a.sidebarWidth
			a.syncEditorResizing()
			a.sidebarChanged()
		case ui.PointerMove:
			if !a.sidebarResizing {
				return
			}
			next := prefs.NormalizeSidebarWidth(a.sidebarDragStartW + (e.Window.X - a.sidebarDragStartX))
			if next != a.sidebarWidth {
				a.sidebarWidth = next
				a.sidebarChanged()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !a.sidebarResizing {
				return
			}
			a.sidebarResizing = false
			a.syncEditorResizing()
			a.schedulePersistSession()
			a.sidebarChanged()
		}
	})
}

// docOutlineItemsOnly returns the outline heading list without reading the
// reactive editor scroll offset, preventing ui.Dynamic containers from
// rebuilding outline rows on every scroll pixel.
func (a *App) docOutlineItemsOnly(d *document) []editor.OutlineItem {
	if d == nil || d.ed == nil {
		return nil
	}
	items := d.ed.OutlineItems()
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
				}
			}
		}
	}
	return items
}

func (a *App) docOutlineItems(d *document) ([]editor.OutlineItem, int) {
	if d == nil || d.ed == nil {
		return nil, -1
	}
	items := a.docOutlineItemsOnly(d)
	activeIdx := d.ed.ActiveOutlineIndex()
	if d.ed.Doc != nil && len(d.ed.Doc.Blocks) > 0 {
		first := d.ed.Doc.Blocks[0]
		if first != nil && first.Kind == "title" && len(items) > 0 && items[0].ID == first.ID {
			if activeIdx >= 0 {
				activeIdx++
			} else {
				activeIdx = 0
			}
		}
	}
	if len(items) > 0 && activeIdx < 0 {
		activeIdx = 0
	}
	return items, activeIdx
}

func (a *App) outlineListItemsView(pal zinePalette, activeIdx int) {
	items := a.docOutlineItemsOnly(a.doc)

	if len(items) == 0 {
		empty := ui.Column().Key("outline-empty").Style(
			s.Width(s.Fill), s.Padding(10, 6),
		)
		empty.Children(func() {
			ui.Text(tr("暂无章节", "No sections")).Style(
				s.FontSize(12), s.TextColor(pal.textSubtle),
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

	for idx, it := range items {
		item := it
		isActive := idx == activeIdx
		depth := item.Level - minLevel
		if depth < 0 {
			depth = 0
		}
		indent := float32(depth * 12)

		fg := pal.textMuted
		fontSize := float32(12.5)
		weight := 430
		if depth == 0 {
			fontSize = 12.8
			weight = 480
		} else if depth >= 2 {
			fg = pal.textSubtle
			fontSize = 12
		}
		if isActive {
			fg = pal.text
			weight = 580
		}
		isBeforeTarget := a.outlineDrag != nil && a.outlineDrag.active && a.outlineDrag.beforeID == item.ID

		rowStyle := []s.Attr{
			s.Width(s.Fill), s.MinHeight(27),
			s.Padding(4, 8, 4, 12+indent),
			s.Align(s.Center), s.Gap(6), s.Radius(5),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(pal.surfaceHover)),
			controlTransition,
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
			if a.sourceMode && !a.sourceSplit {
				a.setViewMode(viewWYSIWYG)
			}
			a.doc.ed.JumpToBlock(item.ID)
			a.modelChanged()
		})
		a.attachOutlineDrag(row, item.ID)

		row.Children(func() {
			if isActive {
				ui.Box().Key("outline-active-bar").Style(
					s.Position(s.Absolute), s.Left(3), s.Top(6), s.Bottom(6),
					s.Width(2), s.Radius(1), s.Background(pal.accent),
					ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
						Position:  true,
						Size:      true,
						Colors:    true,
						Match:     outlineActiveBarMatch{},
					}),
				).PassThrough(true)
			}
			label := strings.TrimSpace(item.Text)
			if label == "" {
				label = tr("无标题", "Untitled")
			}
			if item.Number != "" {
				label = item.Number + " " + label
			}
			ui.Text(label).Style(
				s.FontSize(fontSize), s.FontWeight(weight), s.TextColor(fg),
				s.MaxLines(1), s.Grow(1),
				controlTransition,
			)
		})
	}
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
			// Only rebuild the outline list if a real drag-reorder took place.
			// Calling a.modelChanged() on a plain click release destroys the clicked
			// row node inside ui.Dynamic BEFORE MyGo dispatches row.OnClick!
			if drag.active {
				if e.Kind == ui.PointerRelease && drag.beforeID != "" && drag.beforeID != drag.srcID && a.doc != nil && a.doc.ed != nil {
					a.doc.ed.MoveSection(drag.srcID, drag.beforeID)
					a.scheduleAutosave(a.doc)
				}
				a.modelChanged()
			}
		}
	})
}
