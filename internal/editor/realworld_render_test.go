package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestImportREADMEHeroUnbalancedDivAndPlainHTML(t *testing.T) {
	md := `<div align="center">
  <img src="resources/icon.png" width="84" alt="App Logo" />

  <h1>SampleApp</h1>

  <p>
    <strong>Tagline</strong> · <code>/sæm.pəl/</code><br />
    Editorial native reader
  </p>

  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong>
  </p>
</div>
`
	doc := ImportMarkdown(md)
	if len(doc.Blocks) != 4 {
		t.Fatalf("expected 4 blocks (image, h1, p, p), got %d: %+v", len(doc.Blocks), doc.Blocks)
	}
	for i, b := range doc.Blocks {
		if b.Kind == "raw" {
			t.Fatalf("block %d unexpectedly stayed raw: %q", i, b.Text())
		}
		if b.Align != "center" {
			t.Fatalf("block %d (%s) Align = %q, want center", i, b.Kind, b.Align)
		}
	}
	if doc.Blocks[0].Kind != "image" || doc.Blocks[0].URL != "resources/icon.png" || doc.Blocks[0].ImageWidth != 84 {
		t.Fatalf("block 0 = %+v", doc.Blocks[0])
	}
	if doc.Blocks[1].Kind != "heading" || doc.Blocks[1].Level != 1 || doc.Blocks[1].Text() != "SampleApp" {
		t.Fatalf("block 1 = %+v", doc.Blocks[1])
	}
}

func TestImportPictureDarkSourceAndSwitch(t *testing.T) {
	md := `<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/banner-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/banner-light.png" />
  <img src="docs/banner-light.png" width="100%" alt="Banner" />
</picture>

</div>
`
	doc := ImportMarkdown(md)
	if len(doc.Blocks) != 1 {
		t.Fatalf("expected 1 image block, got %d", len(doc.Blocks))
	}
	b := doc.Blocks[0]
	if b.Kind != "image" || b.URL != "docs/banner-light.png" || b.DarkURL != "docs/banner-dark.png" {
		t.Fatalf("picture block = {Kind:%q URL:%q DarkURL:%q}", b.Kind, b.URL, b.DarkURL)
	}

	lightBM := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 200, 80)))
	darkBM := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 200, 80)))
	e := FromDocument(doc)
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Width: 800,
			Theme: c.Theme(),
			LoadImage: func(src string) ImageResource {
				if src == "docs/banner-dark.png" {
					return ImageResource{Bitmap: darkBM, Width: 200, Height: 80, Local: true}
				}
				return ImageResource{Bitmap: lightBM, Width: 200, Height: 80, Local: true}
			},
		})
	}, 800, 500)
	defer tt.Close()
	tt.Frame()

	if len(e.rows) == 0 || e.rows[0].picture == nil {
		t.Fatalf("expected laid out picture row")
	}
	res := e.rows[0].picture.resource
	if res.BitmapFor(false) != lightBM {
		t.Fatalf("light mode BitmapFor(false) mismatch")
	}
	if res.BitmapFor(true) != darkBM {
		t.Fatalf("dark mode BitmapFor(true) did not pick <picture> dark source")
	}
}

func TestImportParagraphBlockImageWithCaption(t *testing.T) {
	md := `<p align="center">
  <img src="docs/shot.webp" alt="Main Window" width="100%" />
  <br />
  <sub><strong>Darkroom Studio</strong> — native GPU viewer.</sub>
</p>
`
	doc := ImportMarkdown(md)
	if len(doc.Blocks) != 2 {
		t.Fatalf("expected 2 blocks (image + caption paragraph), got %d", len(doc.Blocks))
	}
	if doc.Blocks[0].Kind != "image" || doc.Blocks[0].URL != "docs/shot.webp" || doc.Blocks[0].Align != "center" {
		t.Fatalf("block 0 = %+v", doc.Blocks[0])
	}
	if doc.Blocks[1].Kind != "paragraph" || doc.Blocks[1].Align != "center" || !strings.Contains(doc.Blocks[1].Text(), "Darkroom Studio") {
		t.Fatalf("block 1 = %+v", doc.Blocks[1])
	}
}

func TestImportPrettyPrintedHTMLTableCells(t *testing.T) {
	md := `<table width="100%">
  <tr>
    <td width="50%" align="center">
      <h3>12.70 MiB</h3>
      <sub>Single binary · no WebView</sub>
    </td>
    <td width="50%" align="center">
      <strong>Feature</strong><br />
      <sub><code>GRID · LIST</code></sub><br /><br />
      Clean body text.
    </td>
  </tr>
</table>
`
	doc := ImportMarkdown(md)
	if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "table" {
		t.Fatalf("expected 1 table block, got %+v", doc.Blocks)
	}
	row := doc.Blocks[0].Children[0]
	c0 := row.Children[0]
	if strings.HasPrefix(c0.Text(), "\n") || strings.HasPrefix(c0.Text(), " ") {
		t.Fatalf("cell 0 retained raw indentation whitespace: %q", c0.Text())
	}
	if !strings.Contains(c0.Text(), "12.70 MiB\nSingle binary") {
		t.Fatalf("cell 0 did not separate <h3> and <sub> cleanly: %q", c0.Text())
	}
	if len(c0.Runs) == 0 || !c0.Runs[0].Style.Bold {
		t.Fatalf("expected <h3> inside <td> to style as bold: %+v", c0.Runs)
	}
	c1 := row.Children[1]
	if strings.HasPrefix(c1.Text(), "\n") || strings.HasPrefix(c1.Text(), " ") {
		t.Fatalf("cell 1 retained raw indentation whitespace: %q", c1.Text())
	}
}

func TestDeferredInlineImageLoadsInViewportAndHandlesTrackResize(t *testing.T) {
	bm := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 120, 120)))
	loaded := 0
	e := New("![logo](logo.png)\n\nInline ![badge](badge.png) text.\n")
	width := ui.NewSignal(float32(520))

	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Width:            width.Get(),
			SymmetricMargins: true,
			Theme:            c.Theme(),
			ProbeImage: func(src string) ImageResource {
				return ImageResource{Loading: true, Deferred: true, Width: 120, Height: 120, Local: true}
			},
			LoadImage: func(src string) ImageResource {
				loaded++
				return ImageResource{Bitmap: bm, Width: 120, Height: 120, Local: true}
			},
		})
	}, 1000, 700)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Verify deferred inline image was triggered by syncViewportImages and decoded.
	if loaded < 2 {
		t.Fatalf("expected both block and inline deferred images to load, loaded=%d", loaded)
	}
	if len(e.rows) < 2 || e.rows[1].layout == nil || len(e.rows[1].layout.objects) == 0 || !e.rows[1].layout.objects[0].imageRes.HasVisual() {
		t.Fatalf("expected inline image object to resolve visual bitmap")
	}

	// Resize viewport width and verify image resize handle moves with centered picture bounds!
	width.Set(980)
	tt.Frame()
	tt.Frame()
	picBounds := e.rows[0].picture.bounds
	handleBox, ok := tt.Find("调整图片宽度")
	if !ok {
		t.Fatalf("could not find resize handle after width resize")
	}
	if diff := handleBox.X - (picBounds.X - 4); diff < -4 || diff > 4 {
		t.Fatalf("resize handle X (%.1f) detached from picture left edge (%.1f)", handleBox.X, picBounds.X)
	}
}
