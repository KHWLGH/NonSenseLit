package app

import (
	"encoding/base64"
	"image/color"
	"testing"

	"github.com/KHWLGH/NonSenseLit/internal/imagecodec"
)

func TestDecodeSVGShieldsVectorBadgeRendersIconPixels(t *testing.T) {
	// Embedded solid bright-white icon (24x24 viewBox), matching Shields.io SimpleIcons logos.
	iconSVG := `<svg fill="whitesmoke" role="img" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg"><title>Icon</title><path d="M2 2h20v20H2z"/></svg>`
	iconB64 := base64.StdEncoding.EncodeToString([]byte(iconSVG))

	badge := `<svg xmlns="http://www.w3.org/2000/svg" width="115" height="20" role="img" aria-label="Release: v1.1.0">` +
		`<g shape-rendering="crispEdges"><rect width="70" height="20" fill="#555"/><rect x="70" width="45" height="20" fill="#0ea5e9"/></g>` +
		`<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="110">` +
		`<image x="5" y="3" width="14" height="14" href="data:image/svg+xml;base64,` + iconB64 + `"/>` +
		`<text x="445" y="140" textLength="430" transform="scale(.1)">Release</text>` +
		`<text x="915" y="140" textLength="350" transform="scale(.1)">v1.1.0</text>` +
		`</g></svg>`

	res := decodeImageBytes([]byte(badge), ".svg", false)
	if res.SVG == nil {
		t.Fatalf("expected Shields.io vector badge to stay pure vector *ui.SVG, got problem=%v", res.Problem)
	}
	if res.Bitmap != nil {
		t.Fatalf("expected pure vector Shields.io badge not to force raster bitmap")
	}
	for _, u := range res.SVG.Unsupported() {
		if u == "<image>" {
			t.Fatalf("prepared Shields.io badge still reported unsupported <image>: %v", res.SVG.Unsupported())
		}
	}

	// Render at 2x (230x40) and verify the icon center (x=12, y=10 in DIP -> 24, 20 in px)
	// is bright whitesmoke (#f5f5f5), not the #555555 grey badge background!
	img := res.SVG.Image(230, 40, nil)
	iconPx := img.RGBAAt(24, 20)
	if iconPx.R < 230 || iconPx.G < 230 || iconPx.B < 230 || iconPx.A != 255 {
		t.Fatalf("badge icon center pixel = %v, want bright whitesmoke (~245,245,245,255)", iconPx)
	}
	// Check background left margin (x=2 DIP -> 4 px) stays grey #555.
	bgPx := img.RGBAAt(4, 20)
	if bgPx.R > 100 || bgPx.R < 70 || bgPx.A != 255 {
		t.Fatalf("badge left background pixel = %v, want #555 (~85,85,85,255)", bgPx)
	}
}

func TestDecodeSVGEmbeddedStyleIsolation(t *testing.T) {
	// Embedded SVG omits `fill` on <path>, expecting default SVG black (#000)
	// rather than inheriting the outer <g fill="#fff">.
	iconSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M0 0h24v24H0z"/></svg>`
	iconB64 := base64.StdEncoding.EncodeToString([]byte(iconSVG))

	badge := `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="20">` +
		`<rect width="60" height="20" fill="#dddddd"/>` +
		`<g fill="#ffffff" font-size="110">` +
		`<image x="5" y="3" width="14" height="14" href="data:image/svg+xml;base64,` + iconB64 + `"/>` +
		`</g></svg>`

	res := decodeImageBytes([]byte(badge), ".svg", false)
	if res.SVG == nil {
		t.Fatalf("expected vector SVG resource, got problem=%v", res.Problem)
	}
	img := res.SVG.Image(120, 40, nil)
	px := img.RGBAAt(24, 20)
	if px.R > 20 || px.G > 20 || px.B > 20 || px.A != 255 {
		t.Fatalf("unstyled embedded SVG inherited outer white fill: got %v, want black (0,0,0,255)", px)
	}
}

func TestDecodeSVGBadgenXLinkHrefIconPixels(t *testing.T) {
	iconSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" fill="#00ff88"/></svg>`
	iconB64 := base64.StdEncoding.EncodeToString([]byte(iconSVG))

	badgen := `<svg width="66.3" height="20" viewBox="0 0 663 200" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">` +
		`<rect width="663" height="200" fill="#555"/>` +
		`<image x="40" y="35" width="130" height="130" xlink:href="data:image/svg+xml;base64,` + iconB64 + `"/>` +
		`</svg>`

	res := decodeImageBytes([]byte(badgen), ".svg", false)
	if res.SVG == nil {
		t.Fatalf("expected vector SVG for badgen badge, got problem=%v", res.Problem)
	}
	// Icon center is at viewBox (105, 100) -> 10.5, 10 in DIP -> (21, 20) at 2x (133x40).
	img := res.SVG.Image(133, 40, nil)
	px := img.RGBAAt(21, 20)
	if px.G < 230 || px.R > 30 || px.A != 255 {
		t.Fatalf("badgen icon center pixel = %v, want green #00ff88", px)
	}
}

func TestDecodeSVGRasterPNGClippedBadgeRendersIconAndPaintOrder(t *testing.T) {
	// Vibrant orange PNG (16x12 stretched via preserveAspectRatio="none" into 18x18),
	// matching Satori / awesomemygo.dev/badge.svg structure with rounded clipPath and mask.
	pngBytes := makeTestPNG(t, 240, 110, 20)
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)

	satori := `<svg width="200" height="28" viewBox="0 0 200 28" xmlns="http://www.w3.org/2000/svg">` +
		`<clipPath id="satori_cp-id"><path d="M6,0 h188 a6,6 0 0 1 6,6 v16 a6,6 0 0 1 -6,6 h-188 a6,6 0 0 1 -6,-6 v-16 a6,6 0 0 1 6,-6"/></clipPath>` +
		`<mask id="satori_om-id"><rect x="0" y="0" width="200" height="28" fill="#fff"/></mask>` +
		`<rect x="0" y="0" width="138" height="28" fill="#0b0d10" clip-path="url(#satori_cp-id)" mask="url(#satori_om-id)"/>` +
		`<clipPath id="satori_cp-id-0-0" clip-path="url(#satori_cp-id)"><path d="M9,5 h10 a4,4 0 0 1 4,4 v10 a4,4 0 0 1 -4,4 h-10 a4,4 0 0 1 -4,-4 v-10 a4,4 0 0 1 4,-4"/></clipPath>` +
		`<mask id="satori_om-id-0-0"><rect x="5" y="5" width="18" height="18" fill="#fff" mask="url(#satori_om-id)"/></mask>` +
		`<image x="5" y="5" width="18" height="18" href="data:image/png;base64,` + pngB64 + `" preserveAspectRatio="none" clip-path="url(#satori_cp-id-0-0)" mask="url(#satori_om-id-0-0)"/>` +
		// Foreground marker overlapping bottom-right of icon (x=18..22, y=18..22) to verify paint order.
		`<rect x="18" y="18" width="4" height="4" fill="#3fd3f5"/>` +
		`<rect x="138" y="0" width="62" height="28" fill="#3fd3f5" clip-path="url(#satori_cp-id)" mask="url(#satori_om-id)"/>` +
		`</svg>`

	res := decodeImageBytes([]byte(satori), ".svg", false)
	if res.Bitmap == nil {
		t.Fatalf("expected raster-composited bitmap for Satori PNG-embedded badge, got problem=%v", res.Problem)
	}
	iw, ih := res.IntrinsicSize()
	if iw != 200 || ih != 28 {
		t.Fatalf("IntrinsicSize() = (%v, %v), want (200, 28)", iw, ih)
	}

	prep, err := imagecodec.PrepareSVG([]byte(satori))
	if err != nil {
		t.Fatalf("PrepareSVG: %v", err)
	}
	img := compositePreparedSVG(prep, false)
	if img == nil {
		t.Fatal("compositePreparedSVG returned nil")
	}
	// Composited at 3x scale -> 600x84.
	if b := img.Bounds(); b.Dx() != 600 || b.Dy() != 84 {
		t.Fatalf("composited bounds = %v, want 600x84", b)
	}

	// 1. Center of embedded PNG icon at DIP (14, 14) -> pixel (42, 42): must be vibrant orange!
	iconCenter := img.RGBAAt(42, 42)
	if iconCenter.R < 220 || iconCenter.G < 95 || iconCenter.G > 130 || iconCenter.B > 35 || iconCenter.A != 255 {
		t.Fatalf("embedded PNG icon center pixel = %v, want orange (240,110,20,255)", iconCenter)
	}

	// 2. Top-left corner of the 18x18 icon box at DIP (5.2, 5.2) -> pixel (15, 15):
	// outside the 4px rounded corner of clipPath satori_cp-id-0-0, so it must stay dark #0b0d10!
	clippedCorner := img.RGBAAt(15, 15)
	if clippedCorner.R > 30 || clippedCorner.G > 30 || clippedCorner.B > 35 || clippedCorner.A != 255 {
		t.Fatalf("rounded clip-path corner pixel = %v, want clipped dark background #0b0d10", clippedCorner)
	}

	// 3. Foreground rect at DIP (20, 20) -> pixel (60, 60) drawn AFTER <image>: must be cyan #3fd3f5 on top!
	fgPx := img.RGBAAt(60, 60)
	if fgPx.R > 90 || fgPx.G < 190 || fgPx.B < 230 || fgPx.A != 255 {
		t.Fatalf("foreground paint-order pixel = %v, want cyan #3fd3f5 over icon", fgPx)
	}

	// 4. Right badge half at DIP (160, 14) -> pixel (480, 42): must be cyan #3fd3f5!
	rightPx := img.RGBAAt(480, 42)
	if rightPx.R > 90 || rightPx.G < 190 || rightPx.B < 230 || rightPx.A != 255 {
		t.Fatalf("right badge pixel = %v, want cyan #3fd3f5", rightPx)
	}
}

func TestLoadDataImageURIAndDOCXSVGExport(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"index.md": "# Badges\n",
	})

	svgBadge := `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="20"><rect width="80" height="20" fill="#1e293b"/></svg>`
	dataURI := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svgBadge))

	res := a.loadImage(a.doc, dataURI)
	if !res.HasVisual() {
		t.Fatalf("loadImage(data:image/svg+xml) failed: problem=%v", res.Problem)
	}
	if w, h := res.IntrinsicSize(); w != 80 || h != 20 {
		t.Fatalf("data URI SVG size = (%v, %v), want (80, 20)", w, h)
	}

	// Verify DOCX image loader also handles SVG data URIs cleanly.
	media, err := a.loadDOCXImage(a.doc, dataURI)
	if err != nil {
		t.Fatalf("loadDOCXImage(data:image/svg+xml): %v", err)
	}
	if media.Ext != "png" || media.WidthDIP != 80 || media.HeightDIP != 20 || len(media.Data) == 0 {
		t.Fatalf("unexpected DOCX SVG media: ext=%q size=%vx%v len=%d", media.Ext, media.WidthDIP, media.HeightDIP, len(media.Data))
	}

	// Also verify direct PNG data URI.
	pngURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeTestPNG(t, 12, 34, 56))
	pngRes := a.loadImage(a.doc, pngURI)
	if !pngRes.HasVisual() || pngRes.Bitmap == nil {
		t.Fatalf("loadImage(data:image/png) failed: problem=%v", pngRes.Problem)
	}
	_ = color.RGBA{}
}
