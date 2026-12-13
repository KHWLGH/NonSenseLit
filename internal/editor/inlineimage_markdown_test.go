package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KHWLGH/NonSenseLit/internal/document"
	"github.com/egoist/mygo/ui"
)

func TestTypedMarkdownImage(t *testing.T) {
	const src = "![示意图](assets/图.png)"
	for _, tc := range []struct {
		name, prefix, suffix string
		finish               func(*ui.Tester)
	}{
		{"typed", "", "", func(tt *ui.Tester) { typeKeys(tt, src) }},
		{"inline", "前😀 ", " 后", func(tt *ui.Tester) { typeKeys(tt, src) }},
		{"tab", "", "", func(tt *ui.Tester) {
			typeKeys(tt, strings.TrimSuffix(src, ")"))
			tt.Key(0, ui.KeyTab)
		}},
		{"text-commit", "", "", func(tt *ui.Tester) { tt.Type(src) }},
		{"input-method", "", "", func(tt *ui.Tester) {
			typeKeys(tt, "![")
			tt.Compose("示意图", 3)
			tt.Type("示意图")
			typeKeys(tt, "](assets/")
			tt.Compose("图", 1)
			tt.Type("图")
			typeKeys(tt, ".png)")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, tt := newTester(tc.prefix + tc.suffix)
			focus(e, tt)
			pos := document.Len(tc.prefix)
			e.SetSelection(pos, pos)
			tc.finish(tt)
			want := tc.prefix + src + tc.suffix
			if got := strings.TrimSuffix(ExportMarkdown(e.Committed()), "\n"); got != want {
				t.Fatalf("saved %q, want %q", got, want)
			}
			if err := e.Doc.Validate(); err != nil {
				t.Fatal(err)
			}
			for _, doc := range []*document.Document{e.Doc, ImportMarkdown(want)} {
				b := doc.Blocks[0]
				if b.Kind == "image" && b.URL == "assets/图.png" && b.Text() == "示意图" {
					continue
				}
				found := false
				for _, r := range b.Runs {
					found = found || r.Image.URL == "assets/图.png" && r.Image.Alt == "示意图"
				}
				if !found {
					t.Fatalf("missing image in %+v", b)
				}
			}
		})
	}
}

func TestTypedImagePasteURLAndUndo(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	typeKeys(tt, "![](")
	const url = "https://example.org/a--b.png"
	tt.SetClipboard(url)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Type(")")
	md := "![](" + url + ")"
	if got := ExportMarkdown(e.Doc); got != md+"\n" {
		t.Fatalf("pasted URL: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != md || hasInlineImageRun(e.Doc.Blocks[0].Runs) {
		t.Fatalf("undo conversion: %+v", e.Doc.Blocks[0])
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := ExportMarkdown(e.Doc); got != md+"\n" {
		t.Fatalf("redo conversion: %q", got)
	}
}

func TestTypedImageLiterals(t *testing.T) {
	for _, src := range []string{`\![alt](a.png)`, `!\[alt](a.png)`, "`![alt](a.png)`", "![alt]()", "![alt](javascript:x)"} {
		e, tt := newTester("")
		focus(e, tt)
		typeKeys(tt, src)
		md := ExportMarkdown(e.Doc)
		block := ImportMarkdown(md).Blocks[0]
		if block.Kind == "image" || hasInlineImageRun(block.Runs) || hasInlineImageRun(e.Doc.Blocks[0].Runs) {
			t.Errorf("%q became an image: %q", src, md)
		}
	}
}

func TestMarkdownHTMLPrefixDoesNotReplaceParsing(t *testing.T) {
	const source = "<DiV align='center'>\n\nCentered\n\n</dIv>\n\n" +
		"<IMG\nsrc='icon.png' alt='A &amp; B' />\n\n" +
		"<PICTURE><IMG src='fallback.png'></pIcTuRe>\n\n" +
		"<picture-frame><img src='not-a-picture.png'></picture-frame>\n"
	doc := ImportMarkdown(source)
	if len(doc.Blocks) != 4 {
		t.Fatalf("expected 4 blocks, got %d", len(doc.Blocks))
	}
	if b := doc.Blocks[0]; b.Kind != "paragraph" || b.Align != "center" {
		t.Fatalf("mixed-case wrapper lost alignment: %+v", b)
	}
	if b := doc.Blocks[1]; b.Kind != "image" || b.URL != "icon.png" || b.Text() != "A & B" {
		t.Fatalf("multiline image lost attributes or entity decoding: %+v", b)
	}
	if b := doc.Blocks[2]; b.Kind != "image" || b.URL != "fallback.png" {
		t.Fatalf("mixed-case picture lost its image: %+v", b)
	}
	if b := doc.Blocks[3]; b.Kind != "paragraph" || len(b.Runs) != 3 ||
		b.Runs[0].Text != "<picture-frame>" || b.Runs[1].Image.URL != "not-a-picture.png" || b.Runs[2].Text != "</picture-frame>" {
		t.Fatalf("similarly named custom tag was treated as a picture: %+v", b)
	}
	if got := ExportMarkdown(doc); got != source {
		t.Fatalf("unedited HTML source changed: %q", got)
	}
}

func TestIssue94InlineAndHTMLImageImportExport(t *testing.T) {
	// 1. Floated / aligned image followed by a paragraph (with and without blank line).
	for _, tc := range []struct {
		name  string
		md    string
		align string
	}{
		{
			name:  "right-no-blank-line",
			md:    "<img src=\"a.png\" width=\"360\" align=\"right\">\nLorem ipsum dolor sit amet.\n",
			align: "right",
		},
		{
			name:  "left-same-line",
			md:    "<img src=\"a.png\" width=\"360\" align=\"left\"> Lorem ipsum dolor sit amet.\n",
			align: "left",
		},
		{
			name:  "right-with-blank-line",
			md:    "<img src=\"a.png\" width=\"360\" align=\"right\">\n\nLorem ipsum dolor sit amet.\n",
			align: "right",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := ImportMarkdown(tc.md)
			if len(doc.Blocks) != 2 {
				t.Fatalf("got %d blocks: %+v", len(doc.Blocks), doc.Blocks)
			}
			img := doc.Blocks[0]
			if img.Kind != "image" || img.URL != "a.png" || img.ImageWidth != 360 || img.Align != tc.align {
				t.Fatalf("unexpected image block: %+v", img)
			}
			if doc.Blocks[1].Kind != "paragraph" || doc.Blocks[1].Text() != "Lorem ipsum dolor sit amet." {
				t.Fatalf("unexpected trailing paragraph: %+v", doc.Blocks[1])
			}
			if got := ExportMarkdown(doc); got != tc.md {
				t.Fatalf("unedited round-trip mismatch:\ngot:  %q\nwant: %q", got, tc.md)
			}
			// Editing image width preserves explicit align on export.
			edited := doc.Clone()
			edited.Blocks[0].ImageWidth = 320
			out := ExportMarkdown(edited)
			if !strings.Contains(out, `width="320"`) || !strings.Contains(out, `align="`+tc.align+`"`) {
				t.Fatalf("edited aligned image lost attrs: %q", out)
			}
		})
	}

	// 2. Inline image in a sentence preserving width & height.
	t.Run("inline-in-sentence", func(t *testing.T) {
		md := "文字 <img src=\"icon.png\" width=\"20\" height=\"18\" alt=\"ico\"> 文字\n"
		doc := ImportMarkdown(md)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "paragraph" || len(doc.Blocks[0].Runs) != 3 {
			t.Fatalf("unexpected blocks/runs: %+v", doc.Blocks)
		}
		imgRun := doc.Blocks[0].Runs[1]
		if !imgRun.IsImage() || imgRun.Text != document.InlineImagePlaceholder ||
			imgRun.Image.URL != "icon.png" || imgRun.Image.Alt != "ico" ||
			imgRun.Image.Width != 20 || imgRun.Image.Height != 18 {
			t.Fatalf("unexpected inline image run: %+v", imgRun)
		}
		if got := ExportMarkdown(doc); got != md {
			t.Fatalf("unedited round-trip mismatch: got %q want %q", got, md)
		}
		edited := doc.Clone()
		edited.Blocks[0].Runs[2].Text = " 更多文字"
		exported := ExportMarkdown(edited)
		if !strings.Contains(exported, `<img src="icon.png" alt="ico" width="20" height="18">`) || !strings.Contains(exported, "更多文字") {
			t.Fatalf("edited inline image export failed: %q", exported)
		}
		reimported := ImportMarkdown(exported)
		if len(reimported.Blocks) != 1 || len(reimported.Blocks[0].Runs) != 3 || reimported.Blocks[0].Runs[1].Image != imgRun.Image {
			t.Fatalf("reimport mismatch: %+v", reimported.Blocks)
		}
	})

	// 3. Multiple images on one line + multi-line stacked badges collapsing soft breaks.
	t.Run("multiple-images-one-line", func(t *testing.T) {
		md := "<img src=\"a.png\"> <img src=\"b.png\">\n"
		doc := ImportMarkdown(md)
		if len(doc.Blocks) != 1 || len(doc.Blocks[0].Runs) != 3 ||
			doc.Blocks[0].Runs[0].Image.URL != "a.png" || doc.Blocks[0].Runs[2].Image.URL != "b.png" {
			t.Fatalf("unexpected multi-image paragraph: %+v", doc.Blocks)
		}

		stacked := "<a href=\"https://a.test\"><img src=\"a.svg\" alt=\"A\"></a>\n<a href=\"https://b.test\"><img src=\"b.svg\" alt=\"B\"></a>\n"
		sdoc := ImportMarkdown(stacked)
		if len(sdoc.Blocks) != 1 || len(sdoc.Blocks[0].Runs) != 3 || sdoc.Blocks[0].Runs[1].Text != " " {
			t.Fatalf("stacked badges should join with space, got: %+v", sdoc.Blocks[0].Runs)
		}
		if got := ExportMarkdown(sdoc); got != stacked {
			t.Fatalf("stacked badges round-trip mismatch: got %q want %q", got, stacked)
		}

		// Bare <img> on consecutive lines opens a CommonMark type-7 HTML block.
		bareStacked := "<img src=\"a.png\">\n<img src=\"b.png\">\n"
		bdoc := ImportMarkdown(bareStacked)
		if len(bdoc.Blocks) != 1 || bdoc.Blocks[0].Kind != "paragraph" || len(bdoc.Blocks[0].Runs) != 3 ||
			bdoc.Blocks[0].Runs[0].Image.URL != "a.png" || bdoc.Blocks[0].Runs[1].Text != " " || bdoc.Blocks[0].Runs[2].Image.URL != "b.png" {
			t.Fatalf("consecutive bare <img> lines failed: %+v", bdoc.Blocks)
		}
		if got := ExportMarkdown(bdoc); got != bareStacked {
			t.Fatalf("consecutive bare <img> round-trip mismatch: got %q want %q", got, bareStacked)
		}
	})

	// 4. HTML linked image (single-line, multi-line, and inside <p align="center">).
	t.Run("html-linked-image", func(t *testing.T) {
		md := "<a href=\"https://example.com\"><img src=\"badge.svg\" alt=\"CI\" style=\"width: 120px; height: 24px;\"></a>\n"
		doc := ImportMarkdown(md)
		if len(doc.Blocks) != 1 || len(doc.Blocks[0].Runs) != 1 {
			t.Fatalf("unexpected blocks: %+v", doc.Blocks)
		}
		r := doc.Blocks[0].Runs[0]
		if !r.IsImage() || r.Style.Link != "https://example.com" || r.Image.URL != "badge.svg" ||
			r.Image.Alt != "CI" || r.Image.Width != 120 || r.Image.Height != 24 {
			t.Fatalf("unexpected linked image run: %+v", r)
		}
		htmlOut := ExportHTML(doc)
		if !strings.Contains(htmlOut, `<a href="https://example.com"><img src="badge.svg" alt="CI" width="120" height="24"></a>`) {
			t.Fatalf("ExportHTML unexpected: %s", htmlOut)
		}
	})

	// 5. Markdown linked image [![alt](badge.svg)](https://...).
	t.Run("markdown-linked-image", func(t *testing.T) {
		md := "[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/arcmd)\n"
		doc := ImportMarkdown(md)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "paragraph" || len(doc.Blocks[0].Runs) != 1 {
			t.Fatalf("unexpected blocks: %+v", doc.Blocks)
		}
		r := doc.Blocks[0].Runs[0]
		if !r.IsImage() || r.Style.Link != "https://awesomemygo.dev/apps/arcmd" ||
			r.Image.URL != "https://awesomemygo.dev/badge.svg" || r.Image.Alt != "Listed on Awesome MyGo" {
			t.Fatalf("unexpected markdown linked image run: %+v", r)
		}
		if got := ExportMarkdown(doc); got != md {
			t.Fatalf("unedited round-trip mismatch: got %q want %q", got, md)
		}
		edited := doc.Clone()
		edited.Blocks[0].Runs[0].Style.Link = "https://awesomemygo.dev/apps/arcmd-v2"
		if got := ExportMarkdown(edited); got != "[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/arcmd-v2)\n" {
			t.Fatalf("edited markdown linked image export unexpected: %q", got)
		}
	})

	// 6. <picture> element (standalone, inline, and wrapped in <a>).
	t.Run("picture-element", func(t *testing.T) {
		standalone := "<picture><source srcset=\"a.webp\"><img src=\"a.png\" alt=\"Demo\" width=\"300\"></picture>\n"
		doc := ImportMarkdown(standalone)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "image" || doc.Blocks[0].URL != "a.png" || doc.Blocks[0].ImageWidth != 300 || doc.Blocks[0].Text() != "Demo" {
			t.Fatalf("standalone <picture> unexpected: %+v", doc.Blocks)
		}
		if got := ExportMarkdown(doc); got != standalone {
			t.Fatalf("standalone <picture> round-trip mismatch: got %q", got)
		}

		inline := "Before <picture><source srcset=\"a.webp\"><img src=\"a.png\" width=\"24\"></picture> after\n"
		idoc := ImportMarkdown(inline)
		if len(idoc.Blocks) != 1 || len(idoc.Blocks[0].Runs) != 3 ||
			!idoc.Blocks[0].Runs[1].IsImage() || idoc.Blocks[0].Runs[1].Image.URL != "a.png" || idoc.Blocks[0].Runs[1].Image.Width != 24 {
			t.Fatalf("inline <picture> unexpected: %+v", idoc.Blocks)
		}

		linkedMultiline := "<a href=\"https://www.star-history.com/\">\n <picture>\n   <source media=\"(prefers-color-scheme: dark)\" srcset=\"dark.svg\" />\n   <img alt=\"Star History\" src=\"light.svg\" />\n </picture>\n</a>\n"
		ldoc := ImportMarkdown(linkedMultiline)
		if len(ldoc.Blocks) != 1 || ldoc.Blocks[0].Kind != "paragraph" || len(ldoc.Blocks[0].Runs) != 1 ||
			!ldoc.Blocks[0].Runs[0].IsImage() || ldoc.Blocks[0].Runs[0].Style.Link != "https://www.star-history.com/" ||
			ldoc.Blocks[0].Runs[0].Image.URL != "light.svg" || ldoc.Blocks[0].Runs[0].Image.Alt != "Star History" {
			t.Fatalf("linked multiline <picture> unexpected: %+v", ldoc.Blocks)
		}
		if got := ExportMarkdown(ldoc); got != linkedMultiline {
			t.Fatalf("linked multiline <picture> round-trip mismatch: got %q", got)
		}
	})
}

func TestRepositoryReadmeImportsWithoutRawHTMLBadges(t *testing.T) {
	// 1. Repository README.md must import without raw blocks and round-trip verbatim.
	readmePath := filepath.Join("..", "..", "README.md")
	if data, err := os.ReadFile(readmePath); err == nil {
		src := string(data)
		doc := ImportMarkdown(src)
		if err := doc.Validate(); err != nil {
			t.Fatalf("README.md Validate failed: %v", err)
		}
		for i, b := range doc.Blocks {
			if b.Kind == "raw" {
				t.Errorf("README.md block %d stayed raw: %q", i, b.Text())
			}
		}
		if got := ExportMarkdown(doc); got != src {
			t.Fatalf("README.md unedited round-trip differed (len got=%d want=%d)", len(got), len(src))
		}
		appended := doc.Clone()
		appended.Blocks = append(appended.Blocks, document.NewBlock("paragraph", "Appended verification line."))
		wantAppended := strings.TrimRight(src, "\n") + "\n\nAppended verification line.\n"
		if got := ExportMarkdown(appended); got != wantAppended {
			t.Fatalf("README.md appending paragraph altered unrelated lines (got len=%d want len=%d)", len(got), len(wantAppended))
		}
	}

	// 2. Centered HTML logo + linked inline badge strip + GFM table trailing-pipe preservation.
	const badgeReadme = "<p align=\"center\"><img src=\"logo.png\" alt=\"Logo\" width=\"400\"></p>\n\n" +
		"<p align=\"center\">\n" +
		"<a href=\"https://example.com/1\"><img src=\"b1.svg\" alt=\"B1\"></a>\n" +
		"<a href=\"https://example.com/2\"><img src=\"b2.svg\" alt=\"B2\"></a>\n" +
		"<a href=\"https://example.com/3\"><img src=\"b3.svg\" alt=\"B3\"></a>\n" +
		"</p>\n\n" +
		"| OS | Arch | Package |\n" +
		"| --- | --- | --- |\n" +
		"| Linux | ARM64 | `.deb`、`.tar.gz` |\n\n\n" +
		"## Credits\n\n" +
		"Thank you.\n"

	doc := ImportMarkdown(badgeReadme)
	if err := doc.Validate(); err != nil {
		t.Fatalf("badgeReadme Validate failed: %v", err)
	}
	for i, b := range doc.Blocks {
		if b.Kind == "raw" {
			t.Errorf("badgeReadme block %d stayed raw: %q", i, b.Text())
		}
	}
	if len(doc.Blocks) == 0 || doc.Blocks[0].Kind != "image" || doc.Blocks[0].Align != "center" || doc.Blocks[0].ImageWidth != 400 {
		t.Fatalf("badgeReadme first block should be centered logo image, got %+v", doc.Blocks[0])
	}
	inlineImages, linkedInlineImages := 0, 0
	for _, b := range doc.Blocks {
		for _, r := range b.Runs {
			if r.IsImage() {
				inlineImages++
				if r.Style.Link != "" {
					linkedInlineImages++
				}
			}
		}
	}
	if inlineImages != 3 || linkedInlineImages != 3 {
		t.Fatalf("badgeReadme expected 3 linked inline images, got %d (%d linked)", inlineImages, linkedInlineImages)
	}
	if got := ExportMarkdown(doc); got != badgeReadme {
		t.Fatalf("badgeReadme unedited round-trip differed:\ngot:\n%q\nwant:\n%q", got, badgeReadme)
	}
	edited := doc.Clone()
	last := edited.Blocks[len(edited.Blocks)-1]
	last.Runs = append(last.Runs, document.Run{Text: " X"})
	partial := ExportMarkdown(edited)
	if !strings.Contains(partial, "| Linux | ARM64 | `.deb`、`.tar.gz` |") {
		t.Fatalf("badgeReadme partial edit truncated trailing pipe on unchanged table row")
	}
	appended := doc.Clone()
	appended.Blocks = append(appended.Blocks, document.NewBlock("paragraph", "Appended verification line."))
	wantAppended := strings.TrimRight(badgeReadme, "\n") + "\n\nAppended verification line.\n"
	if got := ExportMarkdown(appended); got != wantAppended {
		t.Fatalf("badgeReadme appending paragraph altered unrelated lines:\ngot:\n%q\nwant:\n%q", got, wantAppended)
	}
}
