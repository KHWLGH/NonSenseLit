package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHostOutlineAPIAndBuiltInDisabled(t *testing.T) {
	filler := strings.Repeat("Paragraph text to create scrollable vertical height.\n\n", 18)
	md := "# Title\n\n" + filler +
		"## Setup Guide\n\n" + filler +
		"## Notes\n\n" + filler +
		"## Notes\n\n" + filler +
		"## 结论\n\n" + filler + "Done.\n"

	e := New(md)

	// OutlineItems works before the first layout pass.
	pre := e.OutlineItems()
	if len(pre) != 5 {
		t.Fatalf("pre-layout OutlineItems len = %d, want 5: %+v", len(pre), pre)
	}
	if pre[0].Text != "Title" || pre[0].Level != 1 || pre[1].Text != "Setup Guide" || pre[1].Level != 2 || pre[4].Text != "结论" {
		t.Fatalf("unexpected pre-layout outline items: %+v", pre)
	}

	// Render with SetOutline == nil so the built-in outline stays disabled.
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: c.Size().Get().Width, Theme: c.Theme()})
	}, 900, 480)
	tt.Frame()

	if e.OutlineOpen() || e.outlineState.mode != outlineOff {
		t.Fatalf("expected built-in outline off when SetOutline==nil, open=%v mode=%v", e.OutlineOpen(), e.outlineState.mode)
	}

	items := e.OutlineItems()
	if len(items) != 5 {
		t.Fatalf("post-layout OutlineItems len = %d, want 5", len(items))
	}
	if items[4].Y <= items[1].Y {
		t.Fatalf("expected increasing layout Y positions: %+v", items)
	}
	if idx := e.ActiveOutlineIndex(); idx != 0 {
		t.Fatalf("initial ActiveOutlineIndex = %d, want 0", idx)
	}

	// JumpToBlock is safe outside a UI callback and smoothly scrolls to the target heading.
	e.JumpToBlock(items[4].ID)
	if idx := e.ActiveOutlineIndex(); idx != 4 {
		t.Fatalf("ActiveOutlineIndex during jump = %d, want 4", idx)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if e.Scroll.Y() <= 0 || e.ActiveOutlineIndex() != 4 {
		t.Fatalf("JumpToBlock did not reach last heading: scrollY=%v active=%d", e.Scroll.Y(), e.ActiveOutlineIndex())
	}

	// HeadingAnchorSlug & JumpToAnchor support standard slugs, duplicate suffixes, and CJK.
	if got := HeadingAnchorSlug("Setup Guide!"); got != "setup-guide" {
		t.Fatalf("HeadingAnchorSlug = %q, want setup-guide", got)
	}
	if !e.JumpToAnchor("#setup-guide") {
		t.Fatal("JumpToAnchor(#setup-guide) returned false")
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if idx := e.ActiveOutlineIndex(); idx != 1 {
		t.Fatalf("ActiveOutlineIndex after #setup-guide = %d, want 1", idx)
	}

	if !e.JumpToAnchor("#notes-1") {
		t.Fatal("JumpToAnchor(#notes-1) returned false")
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if idx := e.ActiveOutlineIndex(); idx != 3 {
		t.Fatalf("ActiveOutlineIndex after duplicate #notes-1 = %d, want 3", idx)
	}

	if !e.JumpToAnchor("结论") {
		t.Fatal("JumpToAnchor(结论) returned false")
	}
	if e.JumpToAnchor("#does-not-exist") {
		t.Fatal("JumpToAnchor should return false for unknown anchor")
	}

	// MoveSection reorders chapters as a single undoable edit and OutlineItems updates immediately.
	e.MoveSection(items[4].ID, items[1].ID)
	reordered := e.OutlineItems()
	if len(reordered) != 5 || reordered[1].Text != "结论" || reordered[2].Text != "Setup Guide" {
		t.Fatalf("OutlineItems after MoveSection = %+v", reordered)
	}
	e.Undo()
	restored := e.OutlineItems()
	if len(restored) != 5 || restored[1].Text != "Setup Guide" || restored[4].Text != "结论" {
		t.Fatalf("OutlineItems after Undo MoveSection = %+v", restored)
	}
}

func TestExportedWordCount(t *testing.T) {
	e := New("# 标题\n\nHello world 你好")
	if got := e.WordCount(); got != 6 {
		t.Fatalf("WordCount = %d, want 6", got)
	}
	e.ReplaceText(&ui.TextInputRange{Start: e.Len(), End: e.Len()}, " extra")
	if got := e.WordCount(); got != 7 {
		t.Fatalf("WordCount after edit = %d, want 7", got)
	}
}

func TestLinkCompletionRelativeLinksAndAnchorClick(t *testing.T) {
	var opened []string
	e := New("")
	suggest := func(typed string) []LinkItem {
		switch {
		case strings.HasPrefix(typed, "./docs/guide.md#"):
			return []LinkItem{
				{Label: "Intro", Path: "./docs/guide.md#intro", Hint: "H2"},
			}
		case strings.HasPrefix(typed, "./docs/"):
			return []LinkItem{
				{Label: "Guide (headings)", Path: "./docs/guide.md#", Hint: "docs"},
				{Label: "Guide", Path: "./docs/guide.md", Hint: "docs"},
			}
		default:
			return []LinkItem{
				{Label: "docs/", Path: "./docs/", Hint: "folder"},
				{Label: "README", Path: "./README.md", Hint: "root"},
			}
		}
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Width:       c.Size().Get().Width,
			Theme:       c.Theme(),
			LinkSuggest: suggest,
			OpenLink:    func(url string) { opened = append(opened, url) },
		})
	}, 900, 650)
	tt.Frame()
	focus(e, tt)

	// Image syntax "![alt](" must NOT open link completion.
	tt.Type("![pic](")
	tt.Frame()
	if e.linkComp.open {
		t.Fatal("image opener ![alt]( should not trigger LinkSuggest")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)

	// Relative link completion supports partial folder ("/") -> heading ("#") -> final link compilation.
	tt.Type("See [Guide](")
	tt.Frame()
	if !e.linkComp.open || len(e.linkComp.items) != 2 {
		t.Fatalf("expected LinkSuggest open with 2 items, open=%v len=%d", e.linkComp.open, len(e.linkComp.items))
	}
	// Select partial "./docs/" -> menu stays open with updated suggestions.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !e.linkComp.open || !strings.HasSuffix(e.Text(), "[Guide](./docs/") {
		t.Fatalf("partial folder selection: open=%v text=%q", e.linkComp.open, e.Text())
	}
	// Select partial "./docs/guide.md#" -> menu stays open with heading suggestions.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !e.linkComp.open || len(e.linkComp.items) != 1 || e.linkComp.items[0].Path != "./docs/guide.md#intro" {
		t.Fatalf("partial anchor selection: open=%v items=%+v", e.linkComp.open, e.linkComp.items)
	}
	// Select final "./docs/guide.md#intro" -> closes menu and compiles into a live Markdown link run.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.linkComp.open {
		t.Fatal("expected link completion menu to close after final pick")
	}
	if got := ExportMarkdown(e.Doc); got != "See [Guide](./docs/guide.md#intro)\n" {
		t.Fatalf("compiled link markdown = %q", got)
	}
	// Cmd+Z undoes live compilation back to typed Markdown source.
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != "See [Guide](./docs/guide.md#intro)" {
		t.Fatalf("undo compiled link got %q", e.Text())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)

	// RelocateLinks updates the live link without adding an undo entry.
	e.RelocateLinks(func(url string) string {
		if url == "./docs/guide.md#intro" {
			return "./handbook/guide.md#intro"
		}
		return url
	})
	tt.Frame()
	if got := ExportMarkdown(e.Doc); got != "See [Guide](./handbook/guide.md#intro)\n" {
		t.Fatalf("RelocateLinks markdown = %q", got)
	}

	// Cmd-clicking the link invokes Options.OpenLink with the relative URL.
	r, _, _ := e.BoundsForRange(ui.TextInputRange{Start: 5, End: 5})
	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	pt := ui.Point{X: b.X + r.X + 2, Y: b.Y + r.Y + r.H/2}
	tt.Press(pt, ui.Cmd)
	tt.Release(pt)
	tt.Frame()
	if len(opened) != 1 || opened[0] != "./handbook/guide.md#intro" {
		t.Fatalf("OpenLink calls = %v, want [./handbook/guide.md#intro]", opened)
	}
}

func TestInDocumentHashLinkFallbackWithoutOpenLink(t *testing.T) {
	filler := strings.Repeat("Filler paragraph text.\n\n", 24)
	md := "Jump to [Target](#target-section).\n\n" + filler + "## Target Section\n\nArrived.\n"
	e, tt := newTester(md)
	if e.Scroll.Y() != 0 {
		t.Fatalf("initial scrollY = %v", e.Scroll.Y())
	}
	// Cmd-click "#target-section" with Options.OpenLink == nil -> falls back to JumpToAnchor.
	r, _, _ := e.BoundsForRange(ui.TextInputRange{Start: 10, End: 10})
	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	pt := ui.Point{X: b.X + r.X + 2, Y: b.Y + r.Y + r.H/2}
	tt.Press(pt, ui.Cmd)
	tt.Release(pt)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if e.Scroll.Y() <= 0 {
		t.Fatalf("expected in-document #anchor click to scroll, scrollY=%v", e.Scroll.Y())
	}
}
