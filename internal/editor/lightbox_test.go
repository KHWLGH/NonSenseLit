package editor

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func saveLightboxDebugPNG(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	dir := os.Getenv("NONSENSELIT_SNAPSHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
}

func makeCheckerBitmap(w, h int) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8(40 + (x*180)/max(1, w))
			g := uint8(95 + (y*120)/max(1, h))
			b := uint8(165)
			if ((x/32)+(y/32))%2 == 0 {
				r, g, b = min(255, r+26), min(255, g+24), min(255, b+24)
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

func TestLightboxExtremeZoomSVGAndBitmapNeverDisappearAndClipCleanly(t *testing.T) {
	// 1. Large SVG (1000x600): at 8x zoom its target size is 8000x4800 DIPs
	// (16000x9600 px at 2x HiDPI), far beyond MyGo's 4096px direct-SVG limit.
	// It must remain visible and crisp instead of vanishing.
	t.Run("large SVG at 800 percent stays visible", func(t *testing.T) {
		svgSrc := `<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="600" viewBox="0 0 1000 600">
			<rect width="1000" height="600" fill="#1E40AF"/>
			<circle cx="500" cy="300" r="220" fill="#EF4444"/>
		</svg>`
		svg := ui.MustParseSVG([]byte(svgSrc))
		e, tt := imageTester("![star-chart](chart.svg)", 1000, ImageResource{SVG: svg, Width: 1000, Height: 600}, nil, nil)
		if err := tt.Click("查看图片：chart.svg"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		if !e.imageViewer.open {
			t.Fatal("SVG lightbox did not open")
		}
		saveLightboxDebugPNG(t, "lightbox-svg-fit.png", tt.Image())

		// Zoom all the way to max zoom (800%) via real zoom button clicks so the
		// canvas actually repaints at 800% (8000x4800 DIPs > 4096px SVG ceiling).
		for i := 0; i < 16; i++ {
			if err := tt.Click("放大图片"); err != nil {
				t.Fatal(err)
			}
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if e.imageViewer.zoom < lightboxMaxZoom-0.01 {
			t.Fatalf("expected SVG zoom to reach max %.1f, got %.2f", lightboxMaxZoom, e.imageViewer.zoom)
		}
		img := tt.Image()
		saveLightboxDebugPNG(t, "lightbox-svg-800.png", img)

		// Center pixel must show the red circle (#EF4444), NOT blank paper or scrim!
		cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
		got := img.RGBAAt(cx, cy)
		if got.R < 200 || got.G > 100 || got.B > 100 {
			t.Fatalf("SVG vanished or rendered wrong color at 800%% zoom: center pixel=%v, want red circle", got)
		}
		if !tt.HasText("800%") {
			t.Fatalf("expected 800%% zoom readout in floating dock")
		}
	})

	// 2. Large Bitmap (1200x800): floating fit view, extreme 800% zoom, double-click toggle,
	// and click-outside backdrop dismissal.
	t.Run("bitmap floating lightbox 800 percent zoom and backdrop click dismiss", func(t *testing.T) {
		bmp := makeCheckerBitmap(1200, 800)
		e, tt := imageTester("![screenshot](shot.png)", 1000, ImageResource{Bitmap: bmp, Width: 1200, Height: 800}, nil, nil)
		if err := tt.Click("查看图片：shot.png"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		if !e.imageViewer.open {
			t.Fatal("bitmap lightbox did not open")
		}
		saveLightboxDebugPNG(t, "lightbox-bitmap-fit.png", tt.Image())

		// Real double-click (click 1 + click 2 on canvas) inside floating image zooms in.
		dst := e.imageViewer.lastDst
		centerPt := ui.Point{X: dst.X + dst.W/2, Y: dst.Y + dst.H/2}
		tt.ClickCount(centerPt, 1)
		tt.ClickCount(centerPt, 2)
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if e.imageViewer.zoom <= 0 {
			t.Fatalf("double-click inside image should zoom in; zoom=%v", e.imageViewer.zoom)
		}

		// Zoom to extreme 800% via real button clicks: center pixel must still show
		// bitmap content (blue-tinted checker) and HUD readout must show 800%.
		for i := 0; i < 16; i++ {
			if err := tt.Click("放大图片"); err != nil {
				t.Fatal(err)
			}
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if e.imageViewer.zoom < lightboxMaxZoom-0.01 {
			t.Fatalf("expected bitmap zoom to reach max %.1f, got %.2f", lightboxMaxZoom, e.imageViewer.zoom)
		}
		img := tt.Image()
		saveLightboxDebugPNG(t, "lightbox-bitmap-800.png", img)

		cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
		got := img.RGBAAt(cx, cy)
		if got.B < 140 {
			t.Fatalf("bitmap vanished at 800%% zoom: center pixel=%v", got)
		}

		// Reset zoom back to fit via clicking the zoom percentage pill, then single-click
		// empty backdrop outside the floating image -> must dismiss.
		if err := tt.Click("800%"); err != nil {
			t.Fatalf("click zoom percentage reset pill: %v", err)
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		if e.imageViewer.zoom != 0 {
			t.Fatalf("clicking zoom percentage pill should reset zoom to fit; got %.2f", e.imageViewer.zoom)
		}
		tt.ClickAt(ui.Point{X: 12, Y: float32(img.Bounds().Dy()) / 2})
		tt.Frame()
		if e.imageViewer.open {
			t.Fatal("clicking empty backdrop outside floating image did not dismiss lightbox")
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Fatalf("bitmap lightbox triggered untracked signal reads: %v", u)
		}
	})

	// 3. Mermaid floating lightbox: clips cleanly and dismisses on empty backdrop click.
	t.Run("mermaid floating lightbox snapshot and backdrop dismiss", func(t *testing.T) {
		e, tt := newTester("```mermaid\nflowchart LR\n  A[Markdown] --> B[Floating Lightbox]\n  B --> C[Crisp Vector]\n```\n")
		tt.Frame()
		if !e.openMermaidPreview(e.rows[0].leaf.Block.ID) {
			t.Fatal("openMermaidPreview failed")
		}
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		if !e.mermaidViewer.open {
			t.Fatal("mermaid lightbox did not open")
		}
		saveLightboxDebugPNG(t, "lightbox-mermaid-fit.png", tt.Image())

		// Click empty backdrop outside floating Mermaid card -> dismiss.
		tt.ClickAt(ui.Point{X: 12, Y: 12})
		tt.Frame()
		if e.mermaidViewer.open {
			t.Fatal("clicking empty backdrop outside floating mermaid card did not dismiss lightbox")
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Fatalf("mermaid lightbox triggered untracked signal reads: %v", u)
		}
	})

	// 4. Midnight dark theme floating lightbox verifies dark sumi vellum palette.
	t.Run("dark theme floating lightbox renders sumi vellum chrome", func(t *testing.T) {
		bmp := makeCheckerBitmap(1200, 800)
		e := New("![night](night.png)")
		darkTheme := ui.DarkTheme()
		darkTheme.Dark = true
		darkTheme.Background = s.Hex("#16161A")
		darkTheme.Border = s.Hex("#2A2A32")
		darkTheme.Text = s.Hex("#ECEAE4")
		darkTheme.TextMuted = s.Hex("#95928A")
		darkTheme.Accent = s.Hex("#E85645")
		tt := ui.NewTester(func() {
			ui.Current().SetTheme(darkTheme)
			View(e, Options{
				Width: 1000,
				Theme: darkTheme,
				Page: Page{
					Popover: s.Hex("#1B1B20"),
					Marker:  s.Hex("#E85645"),
					Caption: s.Hex("#95928A"),
				},
				LoadImage: func(string) ImageResource {
					return ImageResource{Bitmap: bmp, Width: 1200, Height: 800}
				},
			})
		}, 1000, 900)
		defer tt.Close()
		tt.Frame()
		if err := tt.Click("查看图片：night.png"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		if !e.imageViewer.open {
			t.Fatal("dark lightbox did not open")
		}
		saveLightboxDebugPNG(t, "lightbox-midnight-fit.png", tt.Image())
		// Backdrop corner should be dark sumi charcoal, not bright light paper.
		corner := tt.Image().RGBAAt(8, 8)
		if corner.R > 60 || corner.G > 60 || corner.B > 65 {
			t.Fatalf("expected dark sumi backdrop in dark theme, got %v", corner)
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Fatalf("dark lightbox triggered untracked signal reads: %v", u)
		}
	})
}
