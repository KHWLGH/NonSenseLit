package editor

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func findTableCellImageRow(t *testing.T, e *Editor, url string) (row, inlineObject) {
	t.Helper()
	for i := range e.rows {
		r := *e.indexedRow(i)
		if r.leaf.Block == nil || r.leaf.Block.Kind != "cell" || r.layout == nil {
			continue
		}
		for _, o := range r.layout.objects {
			if o.hasImage && o.image.URL == url {
				return r, o
			}
		}
	}
	t.Fatalf("could not find table cell image with URL %q", url)
	return row{}, inlineObject{}
}

func TestTableImagesColumnWidthAsyncLoadAndLightboxInteractions(t *testing.T) {
	bmp := testSolidBitmap(800, 600, color.RGBA{R: 35, G: 115, B: 215, A: 255})
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="240" viewBox="0 0 400 240"><rect width="400" height="240" fill="#0f766e"/></svg>`))

	md := strings.Join([]string{
		`| Preview | Description | Notes |`,
		`| --- | --- | --- |`,
		`| ![Architecture](arch.png) | This is a long prose description explaining the system architecture shown in the preview column so it tests column width fairness. | ![Badge](badge.svg) |`,
		`| <img src="html-shot.png" alt="HTML Shot"> | Another lengthy prose explanation inside a table cell next to an HTML img tag. | ![[obsidian-shot.png\|200]] |`,
	}, "\n") + "\n"

	loaded := false
	e := New(md)
	tt := ui.NewTester(func() {
		View(e, Options{
			Width: 1000,
			Theme: ui.LightTheme(),
			ProbeImage: func(src string) ImageResource {
				switch src {
				case "arch.png":
					if !loaded {
						return ImageResource{Loading: true, Deferred: true, Local: true}
					}
					return ImageResource{Bitmap: bmp, Width: 800, Height: 600, Local: true}
				case "html-shot.png", "obsidian-shot.png":
					return ImageResource{Bitmap: bmp, Width: 800, Height: 600, Local: true}
				case "badge.svg":
					return SVGImageResource(svg, true)
				default:
					return ImageResource{Problem: ImageMissing, Local: true}
				}
			},
			LoadImage: func(src string) ImageResource {
				switch src {
				case "arch.png":
					if !loaded {
						return ImageResource{Loading: true, Local: true}
					}
					return ImageResource{Bitmap: bmp, Width: 800, Height: 600, Local: true}
				case "html-shot.png", "obsidian-shot.png":
					return ImageResource{Bitmap: bmp, Width: 800, Height: 600, Local: true}
				case "badge.svg":
					return SVGImageResource(svg, true)
				default:
					return ImageResource{Problem: ImageMissing, Local: true}
				}
			},
		})
	}, 1000, 700)
	defer tt.Close()
	focus(e, tt)

	// 1. Verify all 4 table cell image syntaxes (Markdown, HTML <img>, SVG, Obsidian ![[...|200]]) parsed into cell inline images.
	rArch, objArchLoading := findTableCellImageRow(t, e, "arch.png")
	if !objArchLoading.imageRes.Loading {
		t.Fatalf("expected arch.png initially loading, got %+v", objArchLoading.imageRes)
	}
	if rArch.rect.W < 150 {
		t.Fatalf("expected image column width >= 150px even while loading, got %.1f", rArch.rect.W)
	}
	_, objHTML := findTableCellImageRow(t, e, "html-shot.png")
	if !objHTML.imageRes.HasVisual() || objHTML.rect.W < 120 {
		t.Fatalf("HTML <img> in table cell rendered too narrow or without visual: rect=%+v res=%+v", objHTML.rect, objHTML.imageRes)
	}
	_, objObs := findTableCellImageRow(t, e, "obsidian-shot.png")
	if !objObs.imageRes.HasVisual() || objObs.image.Width != 200 || objObs.rect.W < 120 {
		t.Fatalf("Obsidian ![[...|200]] in table cell unexpected: img=%+v rect=%+v", objObs.image, objObs.rect)
	}
	_, objSVG := findTableCellImageRow(t, e, "badge.svg")
	if !objSVG.imageRes.HasVisual() || objSVG.rect.W < 120 {
		t.Fatalf("SVG in table cell rendered too narrow or without visual: rect=%+v", objSVG.rect)
	}

	// 2. Async image completion clears cached tableWidths and reshapes column + image cleanly.
	loaded = true
	e.InvalidateImage("arch.png")
	tt.Frame()
	tt.Frame()

	rArch, objArch := findTableCellImageRow(t, e, "arch.png")
	if !objArch.imageRes.HasVisual() {
		t.Fatalf("expected arch.png visual after InvalidateImage, got %+v", objArch.imageRes)
	}
	if rArch.rect.W < 160 || objArch.rect.W < 130 || objArch.rect.H < 90 {
		t.Fatalf("table image column/image too small after async load: cellW=%.1f imgRect=%+v", rArch.rect.W, objArch.rect)
	}

	docB, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	vis := inlineImageVisualRect(rArch, objArch)
	center := ui.Point{X: docB.X + vis.X + vis.W/2, Y: docB.Y + vis.Y + vis.H/2}

	// 3. Hovering table image shows hover zoom badge without owned-scope writes; clicking zoom badge opens lightbox.
	zoomRect, hasZoom := inlineImageZoomRect(vis)
	if !hasZoom {
		t.Fatalf("expected hover zoom rect for table image vis=%+v", vis)
	}
	zoomPt := ui.Point{X: docB.X + zoomRect.X + zoomRect.W/2, Y: docB.Y + zoomRect.Y + zoomRect.H/2}
	tt.MoveTo(zoomPt)
	tt.Frame()
	tt.ClickAt(zoomPt)
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !e.imageViewer.open || e.imageViewer.name != "Architecture" {
		t.Fatalf("clicking hover zoom badge on table image did not open lightbox: open=%v name=%q", e.imageViewer.open, e.imageViewer.name)
	}
	if !tt.HasText("原始大小") {
		t.Fatal("lightbox dock did not mount after hover zoom click")
	}
	lbImg := tt.Image()
	centerPx := lbImg.RGBAAt(lbImg.Bounds().Dx()/2, lbImg.Bounds().Dy()/2)
	if centerPx.B < 180 || centerPx.R > 80 {
		t.Fatalf("lightbox center pixel did not render blue table image: got %v", centerPx)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.imageViewer.open {
		t.Fatal("Escape did not close table image lightbox")
	}

	// 4. Double-clicking anywhere on a table image opens the lightbox immediately.
	tt.ClickCount(center, 1)
	tt.ClickCount(center, 2)
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !e.imageViewer.open || e.imageViewer.name != "Architecture" {
		t.Fatalf("double-clicking table image did not open lightbox: open=%v name=%q", e.imageViewer.open, e.imageViewer.name)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.imageViewer.open {
		t.Fatal("Escape did not close lightbox after double-click")
	}

	// 5. Right-click -> "放大查看" opens the lightbox (previously failed because e.invalidate() was missing).
	tt.MoveTo(center)
	tt.Frame()
	tt.RightClickAt(center)
	tt.Frame()
	if err := tt.Click("放大查看"); err != nil {
		t.Fatalf("click 放大查看 in table image context menu: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !e.imageViewer.open || !tt.HasText("原始大小") {
		t.Fatalf("right-click 放大查看 did not open lightbox: open=%v", e.imageViewer.open)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 6. Evicting bitmaps preserves deferred table image geometry (does not collapse to chip) and re-hydrates on next frame.
	e.EvictBitmaps()
	tt.Frame()
	tt.Frame()
	_, objAfterEvict := findTableCellImageRow(t, e, "arch.png")
	if !objAfterEvict.imageRes.HasVisual() || objAfterEvict.rect.W < 130 {
		t.Fatalf("table image did not recover cleanly after EvictBitmaps: rect=%+v res=%+v", objAfterEvict.rect, objAfterEvict.imageRes)
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("table image interactions triggered untracked signal reads: %v", u)
	}
	if writes := tt.OwnedWrites(); len(writes) != 0 {
		t.Fatalf("table image interactions triggered owned-scope signal writes: %v", writes)
	}
}

func TestScrolledTableImageLightboxOriginAndReadOnlyClick(t *testing.T) {
	bmp := testSolidBitmap(600, 400, color.RGBA{R: 200, G: 70, B: 60, A: 255})
	var sb strings.Builder
	for i := 0; i < 25; i++ {
		sb.WriteString("Filler paragraph line to push the table well below the initial viewport fold.\n\n")
	}
	sb.WriteString("<table><tr><th>Item</th><th>Figure</th></tr><tr><td>Diagram</td><td><img src=\"fig.png\" alt=\"Scrolled Figure\" width=\"240\"></td></tr></table>\n")

	e := New(sb.String())
	e.ReadOnly = true
	tt := ui.NewTester(func() {
		View(e, Options{
			Width: 900,
			Theme: ui.LightTheme(),
			LoadImage: func(src string) ImageResource {
				return ImageResource{Bitmap: bmp, Width: 600, Height: 400, Local: true}
			},
		})
	}, 900, 500)
	defer tt.Close()
	tt.Frame()

	rFig, objFig := findTableCellImageRow(t, e, "fig.png")
	vis := inlineImageVisualRect(rFig, objFig)
	if vis.Y < 600 {
		t.Fatalf("expected table image below fold, got vis.Y=%.1f", vis.Y)
	}

	// Scroll down so the HTML table image sits visibly inside the viewport.
	scrollTarget := max(float32(0), vis.Y-140)
	ui.Untrack(func() int {
		e.Scroll.SetY(scrollTarget)
		return 0
	})
	tt.Frame()
	tt.Frame()
	gotScrollY := ui.Untrack(func() float32 { return e.Scroll.Y() })
	if gotScrollY < 300 {
		t.Fatalf("expected scrolled viewport, got Scroll.Y=%.1f", gotScrollY)
	}

	surfB := ui.Untrack(func() ui.Rect { return e.surfaceBounds(e.mount.surface) })
	winRect := e.inlineImageWindowRect(e.mount.surface, rFig, objFig)
	if winRect.Y < 0 || winRect.Y > 450 {
		t.Fatalf("scrolled inlineImageWindowRect out of visible window: winRect=%+v surfB=%+v scrollY=%.1f", winRect, surfB, gotScrollY)
	}

	// Single-click on non-linked image inside an HTML table in ReadOnly mode opens lightbox with correct window origin.
	clickPt := ui.Point{X: winRect.X + winRect.W/2, Y: winRect.Y + winRect.H/2}
	tt.ClickAt(clickPt)
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !e.imageViewer.open || e.imageViewer.name != "Scrolled Figure" {
		t.Fatalf("read-only single-click on scrolled HTML table image did not open lightbox: open=%v name=%q", e.imageViewer.open, e.imageViewer.name)
	}
	if diff := e.imageViewer.origin.Y - winRect.Y; diff < -2 || diff > 2 {
		t.Fatalf("scrolled lightbox origin.Y = %.1f, want %.1f (double-subtracted scroll regression)", e.imageViewer.origin.Y, winRect.Y)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Right-click -> 放大查看 on scrolled table image also computes non-negative window origin.
	tt.MoveTo(clickPt)
	tt.Frame()
	tt.RightClickAt(clickPt)
	tt.Frame()
	if err := tt.Click("放大查看"); err != nil {
		t.Fatalf("right-click 放大查看 on scrolled HTML table image: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !e.imageViewer.open {
		t.Fatal("right-click 放大查看 on scrolled HTML table image did not open lightbox")
	}
	if diff := e.imageViewer.origin.Y - winRect.Y; diff < -2 || diff > 2 {
		t.Fatalf("context menu lightbox origin.Y = %.1f, want %.1f", e.imageViewer.origin.Y, winRect.Y)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("scrolled table image test triggered untracked signal reads: %v", u)
	}
}
