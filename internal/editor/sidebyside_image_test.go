package editor

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func assertImagesSideBySide(t *testing.T, label string, objs []inlineObject) {
	t.Helper()
	if len(objs) < 2 {
		t.Fatalf("%s: expected >= 2 inline image objects, got %d", label, len(objs))
	}
	baseY := objs[0].rect.Y
	for i := 1; i < len(objs); i++ {
		prev, cur := objs[i-1], objs[i]
		if math.Abs(float64(cur.rect.Y-baseY)) > 4 {
			t.Fatalf("%s: image %d stacked vertically (img0.rect=%+v, img%d.rect=%+v)", label, i, objs[0].rect, i, cur.rect)
		}
		if cur.rect.X < prev.rect.X+prev.rect.W-1 {
			t.Fatalf("%s: image %d did not sit to the right of image %d (prev=%+v, cur=%+v)", label, i, i-1, prev.rect, cur.rect)
		}
	}
}

func TestSideBySideMarkdownAndHTMLImagesStayHorizontal(t *testing.T) {
	bmp1 := testSolidBitmap(1200, 800, color.RGBA{R: 30, G: 110, B: 210, A: 255})
	bmp2 := testSolidBitmap(2400, 1600, color.RGBA{R: 210, G: 90, B: 40, A: 255})
	bmpWide := testSolidBitmap(1600, 900, color.RGBA{R: 40, G: 160, B: 100, A: 255})

	load := func(src string) ImageResource {
		switch src {
		case "b.png", "right.png", "2.png":
			return ImageResource{Bitmap: bmp2, Width: 2400, Height: 1600, Local: true}
		case "wide.png":
			return ImageResource{Bitmap: bmpWide, Width: 1600, Height: 900, Local: true}
		default:
			return ImageResource{Bitmap: bmp1, Width: 1200, Height: 800, Local: true}
		}
	}

	cases := []struct {
		name string
		md   string
		want int
	}{
		{
			name: "markdown-same-line-large-photos",
			md:   "![Left](a.png) ![Right](b.png)\n",
			want: 2,
		},
		{
			name: "markdown-consecutive-lines-large-photos",
			md:   "![Left](a.png)\n![Right](b.png)\n",
			want: 2,
		},
		{
			name: "markdown-three-photos-same-line",
			md:   "![One](a.png) ![Two](b.png) ![Three](wide.png)\n",
			want: 3,
		},
		{
			name: "html-percent-48-48-in-centered-p",
			md:   "<p align=\"center\">\n  <img src=\"a.png\" width=\"48%\" />\n  <img src=\"b.png\" width=\"48%\" />\n</p>\n",
			want: 2,
		},
		{
			name: "html-percent-50-50-with-space",
			md:   "<img src=\"a.png\" width=\"50%\"> <img src=\"b.png\" width=\"50%\">\n",
			want: 2,
		},
		{
			name: "html-style-percent-49-49",
			md:   "<img src=\"a.png\" style=\"width: 49%\"> <img src=\"b.png\" style=\"width: 49%\">\n",
			want: 2,
		},
		{
			name: "html-pixel-widths-exceeding-column",
			md:   "<img src=\"a.png\" width=\"420\"> <img src=\"b.png\" width=\"420\">\n",
			want: 2,
		},
		{
			name: "html-left-right-aligned-pair",
			md:   "<img src=\"a.png\" align=\"left\" width=\"48%\"> <img src=\"b.png\" align=\"right\" width=\"48%\">\n",
			want: 2,
		},
		{
			name: "html-flex-div-direct-imgs",
			md:   "<div style=\"display: flex; gap: 12px;\"><img src=\"a.png\"><img src=\"b.png\"></div>\n",
			want: 2,
		},
		{
			name: "html-flex-div-markdown-images-with-blank-lines",
			md:   "<div style=\"display: flex; gap: 12px;\">\n\n![Left](a.png)\n\n![Right](b.png)\n\n</div>\n",
			want: 2,
		},
		{
			name: "html-flex-div-unbalanced-imgs-with-blank-line",
			md:   "<div style=\"display: flex; gap: 12px;\">\n  <img src=\"a.png\">\n\n  <img src=\"b.png\">\n</div>\n",
			want: 2,
		},
		{
			name: "html-plain-div-images",
			md:   "<div><img src=\"a.png\" width=\"48%\"> <img src=\"b.png\" width=\"48%\"></div>\n",
			want: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := ImportMarkdown(tc.md)
			if err := doc.Validate(); err != nil {
				t.Fatalf("Validate failed: %v", err)
			}
			if got := ExportMarkdown(doc); got != tc.md {
				t.Fatalf("unedited round-trip mismatch:\ngot:  %q\nwant: %q", got, tc.md)
			}
			if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "paragraph" {
				t.Fatalf("expected 1 paragraph block, got %d: %+v", len(doc.Blocks), doc.Blocks)
			}

			e := FromDocument(doc)
			tt := ui.NewTester(func() {
				View(e, Options{
					Width:     860,
					Column:    680,
					Theme:     ui.LightTheme(),
					LoadImage: load,
				})
			}, 860, 600)
			defer tt.Close()
			tt.Frame()

			if len(e.rows) != 1 || e.rows[0].layout == nil {
				t.Fatalf("expected 1 laid-out row, got %d", len(e.rows))
			}
			var imgs []inlineObject
			for _, o := range e.rows[0].layout.objects {
				if o.hasImage {
					imgs = append(imgs, o)
				}
			}
			if len(imgs) != tc.want {
				t.Fatalf("expected %d image objects, got %d", tc.want, len(imgs))
			}
			assertImagesSideBySide(t, tc.name, imgs)

			// Verify equal-height alignment for auto-sized 1x vs 2x HiDPI photos.
			if tc.name == "markdown-same-line-large-photos" {
				if math.Abs(float64(imgs[0].imgH-imgs[1].imgH)) > 2 {
					t.Fatalf("1x and 2x photos of same aspect did not align to equal height: h0=%.1f h1=%.1f", imgs[0].imgH, imgs[1].imgH)
				}
			}
			if u := tt.Untracked(); len(u) != 0 {
				t.Fatalf("untracked signal reads: %v", u)
			}
		})
	}
}

func TestSideBySideTwoByTwoGridFlexColumnsTableAndBadgeWrapping(t *testing.T) {
	bmp := testSolidBitmap(900, 600, color.RGBA{R: 50, G: 130, B: 200, A: 255})
	badgeSVG := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="24" viewBox="0 0 120 24"><rect width="120" height="24" rx="4" fill="#2563eb"/></svg>`))

	// 1. 2x2 grid using <p align="center"> + <br> stays 2x2 (row 1: img 0,1; row 2: img 2,3).
	t.Run("2x2-image-grid", func(t *testing.T) {
		md := "<p align=\"center\">\n  <img src=\"1.png\" width=\"45%\"> <img src=\"2.png\" width=\"45%\">\n  <br>\n  <img src=\"3.png\" width=\"45%\"> <img src=\"4.png\" width=\"45%\">\n</p>\n"
		e := New(md)
		tt := ui.NewTester(func() {
			View(e, Options{
				Width:     860,
				Column:    680,
				Theme:     ui.LightTheme(),
				LoadImage: func(string) ImageResource { return ImageResource{Bitmap: bmp, Width: 900, Height: 600, Local: true} },
			})
		}, 860, 700)
		defer tt.Close()
		tt.Frame()

		objs := e.rows[0].layout.objects
		if len(objs) != 4 {
			t.Fatalf("expected 4 images, got %d", len(objs))
		}
		assertImagesSideBySide(t, "2x2 row 1", objs[0:2])
		assertImagesSideBySide(t, "2x2 row 2", objs[2:4])
		if objs[2].rect.Y <= objs[0].rect.Y+objs[0].rect.H-5 {
			t.Fatalf("2x2 row 2 did not sit below row 1: row1=%+v row2=%+v", objs[0].rect, objs[2].rect)
		}
	})

	// 2. Flex div with nested <div>/<figure> image cards imports as native side-by-side columns.
	t.Run("flex-div-nested-cards-become-columns", func(t *testing.T) {
		md := "<div style=\"display: flex; gap: 16px;\">\n  <div><img src=\"a.png\"><p>Left caption</p></div>\n  <div><img src=\"b.png\"><p>Right caption</p></div>\n</div>\n"
		doc := ImportMarkdown(md)
		if err := doc.Validate(); err != nil {
			t.Fatalf("Validate failed: %v", err)
		}
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "columns" || len(doc.Blocks[0].Children) != 2 {
			t.Fatalf("expected 2-column block, got %+v", doc.Blocks)
		}
		if got := ExportMarkdown(doc); got != md {
			t.Fatalf("unedited flex columns round-trip mismatch:\ngot:  %q\nwant: %q", got, md)
		}
		e := FromDocument(doc)
		tt := ui.NewTester(func() {
			View(e, Options{
				Width:     900,
				Column:    680,
				Theme:     ui.LightTheme(),
				LoadImage: func(string) ImageResource { return ImageResource{Bitmap: bmp, Width: 900, Height: 600, Local: true} },
			})
		}, 900, 600)
		defer tt.Close()
		tt.Frame()

		var pics []*row
		for i := range e.rows {
			if e.rows[i].picture != nil {
				r := e.rows[i]
				pics = append(pics, &r)
			}
		}
		if len(pics) != 2 {
			t.Fatalf("expected 2 block pictures in columns, got %d", len(pics))
		}
		if math.Abs(float64(pics[0].picture.bounds.Y-pics[1].picture.bounds.Y)) > 4 || pics[1].picture.bounds.X <= pics[0].picture.bounds.X+pics[0].picture.bounds.W {
			t.Fatalf("column pictures not side-by-side: p0=%+v p1=%+v", pics[0].picture.bounds, pics[1].picture.bounds)
		}
	})

	// 3. Side-by-side images inside a Markdown table cell stay horizontal.
	t.Run("side-by-side-inside-table-cell", func(t *testing.T) {
		md := "| Compare | Notes |\n| --- | --- |\n| ![Before](a.png) ![After](b.png) | Side-by-side comparison inside a table cell. |\n"
		e := New(md)
		tt := ui.NewTester(func() {
			View(e, Options{
				Width:     900,
				Column:    680,
				Theme:     ui.LightTheme(),
				LoadImage: func(string) ImageResource { return ImageResource{Bitmap: bmp, Width: 900, Height: 600, Local: true} },
			})
		}, 900, 600)
		defer tt.Close()
		tt.Frame()

		rCell, _ := findTableCellImageRow(t, e, "a.png")
		var imgs []inlineObject
		for _, o := range rCell.layout.objects {
			if o.hasImage {
				imgs = append(imgs, o)
			}
		}
		assertImagesSideBySide(t, "table cell pair", imgs)
	})

	// 4. Small inline badge strips (8 x 120x24) stay crisp at 120px and wrap naturally without shrinking.
	t.Run("small-badge-strip-wraps-without-shrinking", func(t *testing.T) {
		var parts []string
		for i := 0; i < 8; i++ {
			parts = append(parts, `[![CI](badge.svg)](https://example.com)`)
		}
		md := strings.Join(parts, " ") + "\n"
		e := New(md)
		tt := ui.NewTester(func() {
			View(e, Options{
				Width:     800,
				Column:    560,
				Theme:     ui.LightTheme(),
				LoadImage: func(string) ImageResource { return SVGImageResource(badgeSVG, true) },
			})
		}, 800, 500)
		defer tt.Close()
		tt.Frame()

		objs := e.rows[0].layout.objects
		if len(objs) != 8 {
			t.Fatalf("expected 8 badge objects, got %d", len(objs))
		}
		for i, o := range objs {
			if o.rect.W < 118 || o.rect.W > 122 {
				t.Fatalf("badge %d was unexpectedly shrunk: rect=%+v", i, o.rect)
			}
		}
		if objs[7].rect.Y <= objs[0].rect.Y+10 {
			t.Fatalf("expected 8x120px badges in 560px column to wrap naturally onto >= 2 lines, got y0=%.1f y7=%.1f", objs[0].rect.Y, objs[7].rect.Y)
		}
	})

	// 5. Editing a percentage-width inline image paragraph preserves width="48%" in Markdown export.
	t.Run("edited-percent-width-export", func(t *testing.T) {
		doc := ImportMarkdown(`<img src="a.png" width="48%"> <img src="b.png" width="48%">` + "\n")
		if doc.Blocks[0].Runs[0].Image.WidthPercent != 48 {
			t.Fatalf("expected WidthPercent=48, got %+v", doc.Blocks[0].Runs[0].Image)
		}
		edited := doc.Clone()
		edited.Blocks[0].Runs[0].Image.Alt = "Left"
		out := ExportMarkdown(edited)
		if !strings.Contains(out, `<img src="a.png" alt="Left" width="48%">`) {
			t.Fatalf("edited export lost width=48%%: %q", out)
		}
	})
}
