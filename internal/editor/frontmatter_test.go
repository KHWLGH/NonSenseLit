package editor

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFrontmatterYAMLHighlightURLNotKey(t *testing.T) {
	pg := pageOf(Page{}, ui.LightTheme())
	src := "name: demo\nlinks:\n  - https://example.com/a:b\n"
	spans := codeSpansFor("fm-url", "yaml", src, pg, nil)

	var got strings.Builder
	hasKey := func(sub string, want s.Color) bool {
		for _, sp := range spans {
			if strings.Contains(sp.Text, sub) && s.Resolve(sp.Style).TextColor() == want {
				return true
			}
		}
		return false
	}
	for _, sp := range spans {
		got.WriteString(sp.Text)
	}
	if got.String() != src {
		t.Fatalf("spans altered text: got %q want %q", got.String(), src)
	}
	if !hasKey("name", pg.Tokens.Type) {
		t.Fatalf("expected 'name' highlighted as key: %+v", spans)
	}
	if hasKey("https", pg.Tokens.Type) {
		t.Fatalf("URL scheme 'https' was misclassified as YAML key: %+v", spans)
	}
}

func TestHeaderlessCanvasAndPassiveFrontmatterPreservation(t *testing.T) {
	md := "---\n" +
		"title: NonSenseLit Draft\n" +
		"icon: \"📘\"\n" +
		"cover: gradient:dawn\n" +
		"tags:\n" +
		"  - zine\n" +
		"  - writing\n" +
		"---\n\n" +
		"# First Heading\n\n" +
		"Body paragraph.\n"

	e, tt := newTester(md)

	// 1. YAML frontmatter must NOT become horizontal rules or render a Notion header/card.
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[0].Kind != "heading" || e.Doc.Blocks[0].Text() != "First Heading" {
		t.Fatalf("frontmatter leaked into blocks: %+v", e.Doc.Blocks)
	}
	if _, _, ok := e.FrontmatterBand(); ok {
		t.Fatal("FrontmatterBand should be false on headerless canvas")
	}
	if len(e.handles) == 0 || e.handles[0].top != float32(pageTop) {
		t.Fatalf("first block top = %v, want pageTop=%v", e.handles[0].top, float32(pageTop))
	}

	// 2. Hovering the top of the page must never reveal Add Icon / Add Cover / Add Metadata UI.
	surf, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	tt.MoveTo(ui.Point{X: surf.X + e.padding + 20, Y: surf.Y + 12})
	tt.Frame()
	for _, forbidden := range []string{"添加图标", "添加封面", "添加元数据", "更换图标", "更换封面", "移除封面", "元数据"} {
		if tt.HasText(forbidden) {
			t.Fatalf("headerless canvas rendered Notion header control %q; texts=%v", forbidden, tt.Texts())
		}
	}

	// 3. Editing body text and saving preserves original YAML frontmatter verbatim.
	focus(e, tt)
	e.SetSelection(e.Len(), e.Len())
	tt.Type(" Edited.")
	tt.Frame()
	exported := ExportMarkdown(e.Doc)
	wantPrefix := "---\n" +
		"title: NonSenseLit Draft\n" +
		"icon: \"📘\"\n" +
		"cover: gradient:dawn\n" +
		"tags:\n" +
		"  - zine\n" +
		"  - writing\n" +
		"---\n\n"
	if !strings.HasPrefix(exported, wantPrefix) {
		t.Fatalf("YAML frontmatter was not preserved verbatim:\n%s", exported)
	}
	if !strings.HasSuffix(exported, "Body paragraph. Edited.\n") {
		t.Fatalf("body edit missing in exported markdown:\n%s", exported)
	}
}
