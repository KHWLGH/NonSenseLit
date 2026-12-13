package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type sourceMatch struct {
	start int // rune offset
	end   int // rune offset
}

type viewMode int

const (
	viewWYSIWYG viewMode = iota
	viewSplit
	viewSource
)

const (
	defaultSourceSplitRatio float32 = 0.50
	minSourceSplitRatio     float32 = 0.25
	maxSourceSplitRatio     float32 = 0.75
)

func clampSourceSplitRatio(r float32) float32 {
	if r <= 0 {
		return defaultSourceSplitRatio
	}
	if r < minSourceSplitRatio {
		return minSourceSplitRatio
	}
	if r > maxSourceSplitRatio {
		return maxSourceSplitRatio
	}
	return r
}

func (a *App) effectiveSourceSplitRatio() float32 {
	return clampSourceSplitRatio(a.sourceSplitRatio)
}

func (a *App) currentViewMode() viewMode {
	if !a.sourceMode {
		return viewWYSIWYG
	}
	if a.sourceSplit {
		return viewSplit
	}
	return viewSource
}

func (a *App) setViewMode(mode viewMode) {
	wantSource := mode != viewWYSIWYG
	wantSplit := mode == viewSplit
	if a.sourceMode == wantSource && a.sourceSplit == wantSplit {
		return
	}
	d := a.doc
	if d == nil {
		a.sourceMode = wantSource
		a.sourceSplit = wantSplit
		a.modelChanged()
		return
	}

	// Switching between Pure Source and Split keeps the source buffer mounted
	// without round-tripping through WYSIWYG.
	if a.sourceMode && wantSource {
		a.sourceSplit = wantSplit
		a.modelChanged()
		return
	}

	if wantSource {
		var anchor editor.SourceAnchor
		if d.ed != nil {
			anchor = d.ed.CaretSourceAnchor()
		}
		a.syncEditorToSource(d)
		a.sourceMode = true
		a.sourceSplit = wantSplit
		if d.sourceText != nil && d.ed != nil {
			md := d.sourceText.Peek()
			sm := a.sourceMapFor(d, md)
			if sm != nil && d.sourceArea != nil {
				off := sm.SourceOffset(d.ed.Committed(), anchor)
				d.sourceArea.SetTextSelection(off, off)
			}
		}
		a.modelChanged()
		return
	}

	// Exiting Source or Split back to WYSIWYG.
	caretRune := 0
	if d.sourceArea != nil {
		caretRune, _ = d.sourceArea.TextSelection()
	}
	a.syncSourceToEditor(d)
	a.sourceMode = false
	a.sourceSplit = false
	a.sourceSplitResizing = false
	d.sourceFindOpen = false
	if d.ed != nil {
		md := ""
		if d.sourceText != nil {
			md = d.sourceText.Peek()
		}
		if sm := a.sourceMapFor(d, md); sm != nil {
			anchor, _, frac := sm.AnchorAtRuneOffset(d.ed.Committed(), caretRune)
			d.ed.LocateAnchorAt(anchor, frac, 160, false)
		}
		d.ed.RequestFocus = true
	}
	a.modelChanged()
}

func (a *App) toggleSourceMode() {
	if !a.sourceMode {
		a.setViewMode(viewSource)
		return
	}
	a.setViewMode(viewWYSIWYG)
}

func (a *App) clickSourceChip() {
	if a.sourceMode && !a.sourceSplit {
		a.setViewMode(viewWYSIWYG)
		return
	}
	a.setViewMode(viewSource)
}

func (a *App) toggleSourceSplit() {
	if a.sourceMode && a.sourceSplit {
		a.setViewMode(viewWYSIWYG)
		return
	}
	a.setViewMode(viewSplit)
}

func (a *App) swapSourceSplit() {
	if !a.sourceMode || !a.sourceSplit {
		a.setViewMode(viewSplit)
	}
	a.sourceSplitSwapped = !a.sourceSplitSwapped
	a.sourceSplitRatio = clampSourceSplitRatio(1 - a.effectiveSourceSplitRatio())
	a.modelChanged()
}

func (a *App) syncEditorToSource(d *document) {
	if d == nil || d.ed == nil || d.sourceText == nil {
		return
	}
	md := editor.ExportMarkdownWithLineEnding(d.ed.Committed(), d.lineEnding)
	if d.sourceText.Peek() != md {
		d.suppressSourceSync = true
		d.sourceText.Set(md)
		d.suppressSourceSync = false
	}
	d.sourceDirty = false
	d.sourceMap = nil
	d.sourceMapText = ""
}

func (a *App) syncSourceToEditor(d *document) {
	if d == nil || d.ed == nil || d.sourceText == nil {
		return
	}
	md := editor.NormalizeLineEndings(d.sourceText.Peek(), d.lineEnding)
	parsed := editor.ImportMarkdown(md)
	d.suppressEditorSync = true
	d.ed.ReplaceDocument(parsed)
	d.suppressEditorSync = false
	d.sourceDirty = false
	d.sourceMap = nil
	d.sourceMapText = ""
}

func (a *App) sourceMapFor(d *document, md string) *editor.MarkdownSourceMap {
	if d == nil {
		return nil
	}
	if d.sourceMap != nil && d.sourceMapText == md {
		return d.sourceMap
	}
	d.sourceMap = editor.BuildMarkdownSourceMap(md)
	d.sourceMapText = md
	return d.sourceMap
}

func (a *App) openFind(replace bool) {
	d := a.doc
	if d == nil {
		return
	}
	if a.sourceMode {
		d.sourceFindOpen = true
		if replace {
			d.sourceReplaceOpen = true
		}
		a.refreshSourceMatches(d)
		a.modelChanged()
		return
	}
	if d.ed != nil {
		d.ed.OpenFind(replace)
		a.modelChanged()
	}
}

func (a *App) refreshSourceMatches(d *document) {
	if d == nil || d.sourceText == nil || d.sourceFindQuery == nil {
		return
	}
	q := d.sourceFindQuery.Peek()
	d.sourceMatches = nil
	if q == "" {
		d.sourceMatchIdx = 0
		return
	}
	text := d.sourceText.Peek()
	hay := text
	needle := q
	if !d.sourceFindCase {
		hay = strings.ToLower(text)
		needle = strings.ToLower(q)
	}
	qRunes := utf8.RuneCountInString(needle)
	bytePos := 0
	for {
		idx := strings.Index(hay[bytePos:], needle)
		if idx < 0 {
			break
		}
		absByte := bytePos + idx
		runeStart := utf8.RuneCountInString(hay[:absByte])
		d.sourceMatches = append(d.sourceMatches, sourceMatch{start: runeStart, end: runeStart + qRunes})
		bytePos = absByte + len(needle)
	}
	if d.sourceMatchIdx >= len(d.sourceMatches) {
		d.sourceMatchIdx = 0
	}
}

func (a *App) stepSourceMatch(d *document, delta int) {
	a.refreshSourceMatches(d)
	if len(d.sourceMatches) == 0 {
		return
	}
	d.sourceMatchIdx = (d.sourceMatchIdx + delta + len(d.sourceMatches)) % len(d.sourceMatches)
	m := d.sourceMatches[d.sourceMatchIdx]
	if d.sourceArea != nil {
		d.sourceArea.SetTextSelection(m.start, m.end)
	}
	a.modelChanged()
}

func (a *App) replaceSourceMatch(d *document, all bool) {
	if d == nil || d.sourceText == nil || d.sourceFindQuery == nil || d.sourceReplaceQuery == nil {
		return
	}
	a.refreshSourceMatches(d)
	if len(d.sourceMatches) == 0 {
		return
	}
	rep := d.sourceReplaceQuery.Peek()
	runes := []rune(d.sourceText.Peek())
	if all {
		var b strings.Builder
		prev := 0
		for _, m := range d.sourceMatches {
			b.WriteString(string(runes[prev:m.start]))
			b.WriteString(rep)
			prev = m.end
		}
		b.WriteString(string(runes[prev:]))
		d.sourceText.Set(b.String())
	} else {
		m := d.sourceMatches[d.sourceMatchIdx]
		next := string(runes[:m.start]) + rep + string(runes[m.end:])
		d.sourceText.Set(next)
	}
	a.onSourceTextEdited(d)
	a.refreshSourceMatches(d)
	a.modelChanged()
}

func (a *App) onSourceTextEdited(d *document) {
	if d == nil || d.suppressSourceSync {
		return
	}
	d.sourceDirty = true
	a.syncSourceToEditor(d)
	a.scheduleAutosave(d)
	a.modelChanged()
}

func (a *App) sourceView(d *document, th *ui.Theme) {
	if d == nil {
		return
	}
	pal := a.palette()
	pg := a.currentPageStyle()

	pane := ui.Column().Key("source-container").Style(
		s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(pal.paper),
	)
	pane.OnKey(func(e ui.KeyEvent) bool {
		if e.Mods == ui.Cmd && e.Key == ui.KeyF {
			a.openFind(false)
			return true
		}
		if e.Mods == ui.Cmd && e.Key == ui.KeyH {
			a.openFind(true)
			return true
		}
		if e.Key == ui.KeyEscape && d.sourceFindOpen {
			d.sourceFindOpen = false
			a.modelChanged()
			return true
		}
		return false
	})

	pane.Children(func() {
		ui.Dynamic(func() {
			a.watchModel()
			if d.sourceFindOpen {
				a.sourceFindBar(d, a.palette(), a.currentPageStyle())
			}
		})

		body := ui.Row().Key("source-body").Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0))
		body.Children(func() {
			drawSourcePane := func(grow func() float32) {
				wrap := ui.Column().Key("source-pane-wrap").Style(
					s.Grow(grow), s.Basis(0), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
				)
				wrap.Children(func() {
					a.sourceEditorPane(d, pal, pg)
				})
			}
			drawPreviewPane := func(grow func() float32) {
				preview := ui.Column().Key("source-live-preview").Style(
					s.Grow(grow), s.Basis(0), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
					s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
					themeColorTransition,
					pageFadeTransition,
					s.Enter(s.Opacity(0)),
				)
				preview.Children(func() {
					if d.ed != nil {
						editor.View(d.ed, a.editorOptionsFor(d, th))
					}
				})
			}

			if !a.sourceSplit {
				a.sourceEditorPane(d, pal, pg)
				return
			}
			leftGrow := func() float32 {
				a.watchModel()
				return a.effectiveSourceSplitRatio()
			}
			rightGrow := func() float32 {
				a.watchModel()
				return 1 - a.effectiveSourceSplitRatio()
			}
			if a.sourceSplitSwapped {
				drawPreviewPane(leftGrow)
				a.sourceSplitDivider(body)
				drawSourcePane(rightGrow)
			} else {
				drawSourcePane(leftGrow)
				a.sourceSplitDivider(body)
				drawPreviewPane(rightGrow)
			}
		})
	})
}

func (a *App) sourceSplitDivider(body ui.Element) {
	handle := ui.Row().Key("source-split-divider").Style(
		s.Width(7), s.Height(s.Fill), s.NoShrink(true),
		s.Align(s.Stretch), s.Justify(s.Center),
		s.Cursor(s.CursorResizeColumn),
	)
	if a.sourceSplitHovered != nil {
		handle.OnHover(a.sourceSplitHovered.Set)
	}
	handle.Tooltip(tr("拖拽调整分屏比例（双击重置）", "Drag to resize split (double-click to reset)"))
	handle.Children(func() {
		ui.Box().Key("source-split-hairline").Style(
			s.Width(func() float32 {
				a.watchModel()
				if a.sourceSplitResizing || (a.sourceSplitHovered != nil && a.sourceSplitHovered.Get()) {
					return 2
				}
				return 1
			}),
			s.Height(s.Fill),
			s.Background(func() s.Color {
				a.watchModel()
				pal := a.palette()
				if a.sourceSplitResizing {
					return pal.accent.Alpha(0.75)
				}
				if a.sourceSplitHovered != nil && a.sourceSplitHovered.Get() {
					return pal.accent.Alpha(0.45)
				}
				return pal.hairline
			}),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Width: true, Colors: true}),
		).PassThrough(true)
	})
	handle.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			if e.Clicks >= 2 {
				a.sourceSplitRatio = defaultSourceSplitRatio
				a.sourceSplitResizing = false
				a.optionsRevision++
				a.modelChanged()
				return
			}
			w := body.Bounds().W
			if w <= 0 {
				w = 960
			}
			a.sourceSplitResizing = true
			a.sourceSplitDragStartX = e.Window.X
			a.sourceSplitDragStartR = a.effectiveSourceSplitRatio()
			a.sourceSplitDragWidth = w
			a.optionsRevision++
			a.modelChanged()
		case ui.PointerMove:
			if !a.sourceSplitResizing || a.sourceSplitDragWidth <= 0 {
				return
			}
			delta := (e.Window.X - a.sourceSplitDragStartX) / a.sourceSplitDragWidth
			next := clampSourceSplitRatio(a.sourceSplitDragStartR + delta)
			if next != a.sourceSplitRatio {
				a.sourceSplitRatio = next
				a.modelChanged()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !a.sourceSplitResizing {
				return
			}
			a.sourceSplitResizing = false
			a.optionsRevision++
			a.modelChanged()
		}
	})
}

func (a *App) sourceEditorPane(d *document, pal zinePalette, pg editor.Page) {
	fontSize := float32(14)
	if a.prefs != nil {
		fontSize = a.prefs.ReadingSize() * 0.90 * a.prefs.Zoom()
	}
	if fontSize < 11 {
		fontSize = 11
	}
	lineH := fontSize * 1.65

	scroll := ui.ScrollView().Key("source-scroll").Style(
		s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
		s.Background(func() s.Color { a.watchModel(); return a.palette().paper }),
		themeColorTransition,
	)
	scroll.TrackScroll(d.sourceScroll.Track())

	scroll.Children(func() {
		maxW := float32(740)
		if a.sourceSplit || (a.prefs != nil && a.prefs.FullWidth()) {
			maxW = 0
		}

		rowStyle := []s.Attr{
			s.Align(s.Start), s.Width(s.Fill), s.Padding(20), s.Gap(12),
		}
		if maxW > 0 {
			rowStyle = append(rowStyle, s.MaxWidth(maxW+44+52), s.AlignSelf(s.Center))
		}

		wrap := ui.Column().Key("source-inner").Style(s.Width(s.Fill), s.Align(s.Center))
		wrap.Children(func() {
			row := ui.Row().Key("source-editor-row").Style(rowStyle...)
			row.Children(func() {
				gutter := ui.Box().Key("source-gutter").Style(
					s.Width(func() float32 {
						n := strings.Count(d.sourceText.Get(), "\n") + 1
						switch {
						case n >= 10000:
							return 64
						case n >= 1000:
							return 56
						default:
							return 44
						}
					}),
					s.Shrink(0),
					s.AlignSelf(s.Stretch),
					s.Overflow(s.Clip),
				)

				ta := ui.TextAreaBase(d.sourceText)
				ta.Key("source-textarea")
				// Expand to full soft-wrapped height so the outer ScrollView is the
				// single scroller and TextAreaBase never paints an inner scrollbar.
				ta.Lines(1, 1<<20)
				ta.Style(
					s.Grow(1),
					s.MinWidth(0),
					s.MinHeight(460),
					s.Font("monospace"),
					s.FontSize(fontSize),
					s.FixedLineHeight(lineH),
					s.TextColor(func() s.Color { a.watchModel(); return a.palette().text }),
					themeColorTransition,
				)
				ta.Placeholder(i18n.T("在此输入 Markdown 源码…"))
				ta.TextRanges(func() []ui.TextRange {
					cur := d.sourceText.Get()
					totalLines := strings.Count(cur, "\n") + 1
					ranges := d.sourceHighlight.VisibleRanges(cur, pg, 0, totalLines)
					if d.sourceFindOpen && len(d.sourceMatches) > 0 {
						for i, m := range d.sourceMatches {
							bg := pg.FindMatch
							if i == d.sourceMatchIdx {
								bg = pg.FindCurrent
							}
							ranges = append(ranges, ui.TextRange{
								Start:      m.start,
								End:        m.end,
								Background: bg,
								Radius:     2,
							})
						}
					}
					return ranges
				})
				ta.OnChange(func() {
					a.onSourceTextEdited(d)
				})
				ta.OnTextKey(func(k ui.TextKey) bool {
					return a.handleSourceTextKey(d, ta, k)
				})
				a.textInputMenu(ta.Element)
				d.sourceArea = ta

				// Paint line numbers directly from TextAreaBase's live wrapped line
				// geometry so soft-wrapped lines keep exact 1:1 gutter alignment.
				lines := ta.TrackLines()
				numStyle := s.Of(
					s.Font("monospace"),
					s.FontSize(fontSize),
					s.FixedLineHeight(lineH),
					s.FontFeatures("tnum"),
				)
				gutter.Draw(func(p *ui.Painter, r ui.Rect) {
					l := lines.Get()
					count := l.Count()
					if count == 0 {
						return
					}
					vis := p.Visible()
					baseY := r.Y + l.Origin.Y - l.ScrollY
					start := l.At(vis.Y - baseY - lineH)
					maxY := vis.Y + vis.H
					fg := a.palette().textSubtle
					rightEdge := r.X + r.W - 8
					for i := start; i < count; i++ {
						y := baseY + l.Top(i)
						if y > maxY {
							break
						}
						lay := p.ShapeText(strconv.Itoa(i+1), numStyle, 0)
						p.Text(lay, rightEdge-lay.Width, y, fg)
					}
				})
				ui.Effect(func() {
					lines.Get()
					a.watchModel()
					gutter.Repaint()
				})
			})
		})
	})
}

func (a *App) handleSourceTextKey(d *document, ta *ui.TextAreaElement, k ui.TextKey) bool {
	if k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
		start, end := ta.TextSelection()
		if k.Mods == 0 && start == end {
			ta.ReplaceText(start, end, "  ")
			ta.SetTextSelection(start+2, start+2)
			a.onSourceTextEdited(d)
			return true
		}
		text := d.sourceText.Peek()
		next, ns, ne := indentSourceSelection(text, start, end, k.Mods == ui.Shift)
		if next != text {
			d.sourceText.Set(next)
			ta.SetTextSelection(ns, ne)
			a.onSourceTextEdited(d)
		}
		return true
	}
	if k.Mods == ui.Alt && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) {
		delta := -1
		if k.Key == ui.KeyDown {
			delta = 1
		}
		start, end := ta.TextSelection()
		text := d.sourceText.Peek()
		next, ns, ne := moveSourceLines(text, start, end, delta)
		if next != text {
			d.sourceText.Set(next)
			ta.SetTextSelection(ns, ne)
			a.onSourceTextEdited(d)
		}
		return true
	}
	return false
}

func indentSourceSelection(text string, start, end int, outdent bool) (string, int, int) {
	runes := []rune(text)
	if start > end {
		start, end = end, start
	}
	if start < 0 {
		start = 0
	}
	if end > len(runes) {
		end = len(runes)
	}
	lineStart := start
	for lineStart > 0 && runes[lineStart-1] != '\n' {
		lineStart--
	}
	lineEnd := end
	for lineEnd < len(runes) && runes[lineEnd] != '\n' {
		lineEnd++
	}
	block := string(runes[lineStart:lineEnd])
	lines := strings.Split(block, "\n")
	deltaFirst := 0
	deltaTotal := 0
	for i, ln := range lines {
		if outdent {
			if strings.HasPrefix(ln, "  ") {
				lines[i] = ln[2:]
				if i == 0 {
					deltaFirst = -2
				}
				deltaTotal -= 2
			} else if strings.HasPrefix(ln, "\t") || strings.HasPrefix(ln, " ") {
				lines[i] = ln[1:]
				if i == 0 {
					deltaFirst = -1
				}
				deltaTotal--
			}
		} else {
			lines[i] = "  " + ln
			if i == 0 {
				deltaFirst = 2
			}
			deltaTotal += 2
		}
	}
	out := string(runes[:lineStart]) + strings.Join(lines, "\n") + string(runes[lineEnd:])
	ns := max(lineStart, start+deltaFirst)
	ne := max(ns, end+deltaTotal)
	return out, ns, ne
}

func moveSourceLines(text string, start, end, delta int) (string, int, int) {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return text, start, end
	}
	lineAt := func(off int) int {
		pos := 0
		for i, ln := range lines {
			n := utf8.RuneCountInString(ln)
			if off <= pos+n {
				return i
			}
			pos += n + 1
		}
		return len(lines) - 1
	}
	if start > end {
		start, end = end, start
	}
	lo, hi := lineAt(start), lineAt(end)
	if delta < 0 {
		if lo == 0 {
			return text, start, end
		}
		shift := utf8.RuneCountInString(lines[lo-1]) + 1
		above := lines[lo-1]
		copy(lines[lo-1:hi], lines[lo:hi+1])
		lines[hi] = above
		return strings.Join(lines, "\n"), max(0, start-shift), max(0, end-shift)
	}
	if hi >= len(lines)-1 {
		return text, start, end
	}
	shift := utf8.RuneCountInString(lines[hi+1]) + 1
	below := lines[hi+1]
	copy(lines[lo+1:hi+2], lines[lo:hi+1])
	lines[lo] = below
	return strings.Join(lines, "\n"), start + shift, end + shift
}

func (a *App) sourceFindBar(d *document, pal zinePalette, pg editor.Page) {
	bar := ui.Column().Key("source-find-bar").Style(
		s.Width(s.Fill),
		s.Background(pal.sidebarBg),
		s.Padding(7, 16),
		s.Gap(6),
		bannerTransition,
		s.Enter(s.Opacity(0), s.Y(-5)),
		s.Exit(s.Opacity(0), s.Y(-4)),
	)
	bar.Children(func() {
		row1 := ui.Row().Key("source-find-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
		row1.Children(func() {
			toggle := editor.FindReplaceToggle(d.sourceReplaceOpen, a.keyLabel("replace"), pg)
			toggle.OnClick(func() {
				d.sourceReplaceOpen = !d.sourceReplaceOpen
				a.modelChanged()
			})

			inp := uimenu.BoundTextInput(d.sourceFindQuery)
			inp.Key("source-find-input")
			inp.Placeholder(i18n.T("在源码中查找…"))
			inp.Style(
				s.Width(220), s.Height(26), s.Padding(3, 8),
				s.FontSize(12.5), s.Radius(4),
				s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.border),
				s.TextColor(pal.text),
			)
			inp.OnChange(func() {
				a.refreshSourceMatches(d)
				a.modelChanged()
			})
			inp.OnSubmit(func() {
				a.stepSourceMatch(d, 1)
			})
			a.textInputMenu(inp.Element)

			countTxt := "0/0"
			if len(d.sourceMatches) > 0 {
				countTxt = fmt.Sprintf("%d/%d", d.sourceMatchIdx+1, len(d.sourceMatches))
			}
			ui.Text(countTxt).Style(s.FontSize(11.5), s.TextColor(pal.textMuted), s.MinWidth(40))

			a.zineIconBtn("source-find-case", nil, "Aa", d.sourceFindCase, i18n.T("区分大小写"), func() {
				d.sourceFindCase = !d.sourceFindCase
				a.refreshSourceMatches(d)
				a.modelChanged()
			})
			a.zineIconBtn("source-find-prev", iconChevronUp, "", false, i18n.T("上一个"), func() {
				a.stepSourceMatch(d, -1)
			})
			a.zineIconBtn("source-find-next", iconChevronDown, "", false, i18n.T("下一个"), func() {
				a.stepSourceMatch(d, 1)
			})
			ui.Spacer()
			a.zineIconBtn("source-find-close", iconX, "", false, i18n.T("关闭"), func() {
				d.sourceFindOpen = false
				a.modelChanged()
			})
		})

		if d.sourceReplaceOpen {
			row2 := ui.Row().Key("source-replace-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingLeft(26))
			row2.Children(func() {
				rep := uimenu.BoundTextInput(d.sourceReplaceQuery)
				rep.Key("source-replace-input")
				rep.Placeholder(i18n.T("替换为…"))
				rep.Style(
					s.Width(220), s.Height(26), s.Padding(3, 8),
					s.FontSize(12.5), s.Radius(4),
					s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.border),
					s.TextColor(pal.text),
				)
				rep.OnSubmit(func() {
					a.replaceSourceMatch(d, false)
				})
				a.textInputMenu(rep.Element)

				a.zineSmallBtn("source-replace-one", i18n.T("替换"), false, func() {
					a.replaceSourceMatch(d, false)
				})
				a.zineSmallBtn("source-replace-all", i18n.T("全部替换"), false, func() {
					a.replaceSourceMatch(d, true)
				})
			})
		}
	})
}
