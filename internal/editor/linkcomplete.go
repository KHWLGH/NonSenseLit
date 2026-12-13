package editor

import (
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/canvasinput"
	"github.com/KHWLGH/NonSenseLit/internal/document"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// LinkItem is a relative Markdown file path or heading anchor offered to
// complete a link destination typed after "](".
type LinkItem struct {
	Label, Path, Hint string
}

type linkCompleteState struct {
	open           bool
	start          int // UTF-16 offset of "]("
	typed          string
	index          int
	dismissed      bool
	dismissedStart int
	items          []LinkItem
	reveal         bool
	scroll         scrollPosition
}

// openMarkdownLinkDest locates an open Markdown link destination "[label](typed"
// before the caret (ignoring image syntax "![alt]("). It returns the byte index
// of "](" and the typed destination slice.
func openMarkdownLinkDest(before string) (int, string, bool) {
	lineStart := strings.LastIndexAny(before, "\n\r") + 1
	line := before[lineStart:]
	rel := strings.LastIndex(line, "](")
	if rel < 0 {
		return 0, "", false
	}
	typed := line[rel+2:]
	if strings.ContainsAny(typed, ")\r\n\u2028") {
		return 0, "", false
	}
	// Find matching "[" before "]" on this line and reject image opener "![".
	openBr := -1
	depth := 0
	for i := rel; i >= 0; i-- {
		if i > 0 && line[i-1] == '\\' {
			i--
			continue
		}
		if line[i] == ']' {
			depth++
		} else if line[i] == '[' {
			depth--
			if depth == 0 {
				openBr = i
				break
			}
		}
	}
	if openBr < 0 {
		return 0, "", false
	}
	if openBr > 0 && line[openBr-1] == '!' {
		return 0, "", false
	}
	return lineStart + rel, typed, true
}

func (e *Editor) dismissLinkComplete() {
	if e.linkComp.open {
		e.linkComp.open = false
		e.linkComp.dismissed = true
		e.linkComp.dismissedStart = e.linkComp.start
	}
}

func (e *Editor) watchLinkComplete(suggest func(string) []LinkItem) {
	lc := &e.linkComp
	wasOpen := lc.open
	lc.open = false
	if suggest == nil || e.ReadOnly || !e.focused || e.Anchor != e.Caret || e.mark != nil || e.slashOpen {
		return
	}
	leaf := e.Engine.LeafAt(e.Caret)
	if leaf.Block == nil || literalBlock(leaf.Block.Kind) || e.Engine.CurrentStyle().Code || e.Engine.CurrentStyle().Kbd {
		return
	}
	text := leaf.Block.Text()
	before := text[:document.ByteOffset(text, e.Caret-leaf.Start)]
	atByte, typed, ok := openMarkdownLinkDest(before)
	if !ok {
		return
	}
	start := leaf.Start + document.Len(before[:atByte])
	if lc.dismissed && start == lc.dismissedStart {
		return
	}
	if typed != lc.typed || start != lc.start || lc.items == nil {
		lc.items = suggest(typed)
		lc.index = 0
		lc.reveal = true
		lc.scroll = scrollPosition{}
	}
	lc.start, lc.typed, lc.open = start, typed, len(lc.items) > 0
	if lc.open && !wasOpen {
		lc.reveal = true
		lc.scroll = scrollPosition{}
	}
	lc.index = max(0, min(lc.index, len(lc.items)-1))
}

func (e *Editor) completeLink(it LinkItem) {
	lc := &e.linkComp
	from := lc.start + 2
	leaf := e.Engine.LeafAt(e.Caret)
	text := leaf.Block.Text()
	after := text[document.ByteOffset(text, e.Caret-leaf.Start):]
	end := e.Caret
	partial := strings.HasSuffix(it.Path, "/") || strings.HasSuffix(it.Path, "#")
	insert := it.Path
	if !partial {
		if strings.HasPrefix(after, ")") {
			end++
		}
		insert += ")"
	}
	e.ReplaceText(&ui.TextInputRange{Start: from, End: end}, insert)
	lc.open, lc.items, lc.typed = false, nil, ""
	if !partial {
		lc.dismissed, lc.dismissedStart = true, lc.start
	} else {
		lc.dismissed = false
	}
}

func (e *Editor) linkCompleteKeys(ev canvasinput.Event) bool {
	lc := &e.linkComp
	if !lc.open || e.mark != nil || ev.Mods != 0 {
		return false
	}
	switch ev.Key {
	case ui.KeyEscape:
		lc.open, lc.dismissed, lc.dismissedStart = false, true, lc.start
	case ui.KeyDown:
		if len(lc.items) == 0 {
			return false
		}
		lc.index = min(len(lc.items)-1, lc.index+1)
		lc.reveal = true
	case ui.KeyUp:
		if len(lc.items) == 0 {
			return false
		}
		lc.index = max(0, lc.index-1)
		lc.reveal = true
	case ui.KeyEnter, ui.KeyTab:
		if len(lc.items) == 0 {
			return false
		}
		e.completeLink(lc.items[lc.index])
	default:
		return false
	}
	return true
}

func (e *Editor) linkCompleteMenu(surface ui.Element) {
	c := ui.Current()
	lc := &e.linkComp
	if !lc.open || !e.focused {
		return
	}
	bounds := e.surfaceBounds(surface)
	caret, _, _ := e.BoundsForRange(e.Selection().Range)

	windowW, windowH := c.Size().Peek().Width, c.Size().Peek().Height
	const width, rowH = 300, 36
	height := float32(min(len(lc.items), 8))*(rowH+2) + 44
	anchor := ui.Rect{X: bounds.X + caret.X, Y: bounds.Y + caret.Y, W: caret.W, H: caret.H}
	x, y, maxH := placeMenu(anchor, width, height, 4, windowW, windowH)
	title := i18n.T("链接到文档")
	if strings.Contains(lc.typed, "#") {
		title = i18n.T("选择标题")
	}
	themedOverlay(func() {
		menu := ui.Column().Key("link-complete-menu").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(x), mygostyle.Top(y), mygostyle.Width(width))
		panel, pal := e.glassPopover(menu)
		panel.Children(func() {
			ui.Text(title).Style(mygostyle.FontSize(12), mygostyle.FontWeight(500), mygostyle.TextColor(pal.muted), mygostyle.Padding(8, 12, 5, 12), mygostyle.AlignSelf(mygostyle.Start))
			ui.Box().Style(mygostyle.Height(1), mygostyle.Margin(0, 6), mygostyle.Background(pal.sep), mygostyle.NoShrink(true))
			ui.ScrollView().Key("link-complete-scroll").Style(mygostyle.MaxHeight(min(8*(rowH+2)+10, max(rowH, maxH-34)))).TrackScroll(lc.scroll.Track()).Children(func() {
				topAnchor := ui.Box().Key("link-complete-top").Style(mygostyle.Height(0))
				var selectedEl ui.Element
				var hasSelected bool
				ui.Column().Style(mygostyle.Padding(4, 6, 6, 6), mygostyle.Gap(2)).Children(func() {
					for i, it := range lc.items {
						selected := i == lc.index
						label := it.Label
						if label == "" {
							label = it.Path
						}
						row := ui.ButtonBase().Key("link-complete-row:"+it.Path+it.Hint).Style(mygostyle.Height(rowH), mygostyle.Padding(0, 10), mygostyle.Gap(9), mygostyle.Radius(contextRowRadius), mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Align(mygostyle.Center)).KeepFocus().Label(label)
						fg, ic, mut := pal.text, pal.muted, pal.muted
						if selected {
							row.Style(mygostyle.Background(pal.highlight))
							fg, ic, mut = pal.onHighlight, pal.onHighlight, pal.onHighlightMuted
						} else {
							row.Style(mygostyle.Hover(mygostyle.Background(pal.hoverBg)))
						}
						hover := hoverSignal(row)
						iconInk := func() mygostyle.Color {
							if !selected && hover.Get() {
								return pal.icon
							}
							return ic
						}
						row.Children(func() {
							ui.Icon(iconLink).Style(mygostyle.FontSize(15), mygostyle.TextColor(iconInk), mygostyle.NoShrink(true))
							ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.TextColor(fg), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0))
							if it.Hint != "" {
								ui.Text(it.Hint).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(mut), mygostyle.SingleLine(true), mygostyle.Shrink(1), mygostyle.MinWidth(0))
							}
						})
						if selected {
							selectedEl, hasSelected = row, true
						}
						row.OnClick(func() {
							e.completeLink(it)
							e.Focus()
						})
					}
				})
				bottomAnchor := ui.Box().Key("link-complete-bottom").Style(mygostyle.Height(0))
				if lc.reveal {
					lc.reveal = false
					if len(lc.items) > 0 {
						if lc.index == 0 {
							topAnchor.ScrollIntoView(ui.ScrollIntoViewOptions{})
						} else if lc.index == len(lc.items)-1 {
							bottomAnchor.ScrollIntoView(ui.ScrollIntoViewOptions{})
						}
						if hasSelected {
							selectedEl.ScrollIntoView(ui.ScrollIntoViewOptions{})
						}
					}
				}
			})
		})
	})
}

// linkLabelStart finds an unescaped Markdown link opener "[" (not "![") on the
// current line of prose.
func linkLabelStart(s string) int {
	if !strings.Contains(s, "[") {
		return -1
	}
	start := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			if i+1 < len(s) && s[i+1] == '!' && strings.HasPrefix(s[i+1:], "![") {
				if z, ok := scanMarkdownBracketSpan(s, i+2); ok {
					i = z
					break
				}
			}
			if i+1 < len(s) && isMarkdownASCIIPunct(s[i+1]) {
				i++
			}
		case '`':
			next, ok := scanMarkdownBackticks(s, i)
			if !ok {
				return start
			}
			i = next - 1
		case '\n':
			start = -1
		case '!':
			if strings.HasPrefix(s[i:], "![") {
				if z, ok := scanMarkdownBracketSpan(s, i+1); ok {
					i = z
				}
			}
		case '[':
			if z, ok := scanMarkdownBracketSpan(s, i); ok {
				start = i
				i = z
			}
		case '<':
			if strings.HasPrefix(s[i:], "<!--") {
				z := strings.Index(s[i+4:], "-->")
				if z < 0 {
					return -1
				}
				i += z + 6
			}
		}
	}
	return start
}

// compileTypedLink turns a completed Markdown link "[label](url)" at end into
// a live link run while keeping undo able to restore the typed Markdown.
func (e *Editor) compileTypedLink(end int) bool {
	if e.ReadOnly || e.Composing() || e.inlineMath.blockID != "" {
		return false
	}
	l := e.LeafAt(end)
	if l.Block == nil || !document.AllowsInlineComments(l.Block.Kind) {
		return false
	}
	before := e.slice(l.Start, end)
	if !strings.HasSuffix(before, ")") {
		return false
	}
	i := linkLabelStart(before)
	if i < 0 {
		return false
	}
	src := before[i:]
	if strings.ContainsAny(src, "\n\u2028") {
		return false
	}
	in, ok := reparseBlockInlineSource(src, nil)
	if !ok || len(in) == 0 || in[0].Kind != parser.Link || in[0].Next != len(in) {
		return false
	}
	dest := strings.TrimSpace(in[0].Dest)
	if !safeLinkURL(dest) {
		return false
	}
	label := parser.PlainText(in[1:])
	if label == "" {
		return false
	}
	start := end - document.Len(src)
	a, z := start-l.Start, end-l.Start
	middle := document.SliceRuns(l.Block.Runs, a, z)
	if len(middle) == 0 || hasForbiddenSpan(middle) || hasInlineImageRun(middle) {
		return false
	}
	for _, c := range l.Block.Comments {
		if c.Offset > a && c.Offset < z {
			return false
		}
	}
	linkStyle := middle[0].Style
	linkStyle.Link = dest
	labelU16 := document.Len(label)
	runs := document.SliceRuns(l.Block.Runs, 0, a)
	runs = append(runs, document.Run{Text: label, Style: linkStyle})
	runs = append(runs, document.SliceRuns(l.Block.Runs, z, l.End-l.Start)...)

	baseStyle := middle[0].Style
	baseStyle.Link = ""
	remap := func(at int) int {
		if at <= start {
			return at
		}
		return start + labelU16 + max(0, at-end)
	}
	e.shiftPairs(ui.TextInputRange{Start: start, End: end}, labelU16)
	e.Engine.ReplaceBlockRuns(l.Block.ID, runs, remap(e.Anchor), remap(e.Caret), baseStyle, true)
	e.sync()
	e.pairRevision = e.Revision()
	e.smartBack = smartRollback{}
	return true
}
