package imagecodec

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func makeSolidPNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestDecodeDataURI(t *testing.T) {
	svgSrc := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" fill="#fff"/></svg>`
	b64 := base64.StdEncoding.EncodeToString([]byte(svgSrc))
	rawB64 := base64.RawStdEncoding.EncodeToString([]byte(svgSrc))

	tests := []struct {
		name     string
		uri      string
		wantMIME string
		wantBody string
		wantOK   bool
	}{
		{
			name:     "svg base64 standard",
			uri:      "data:image/svg+xml;base64," + b64,
			wantMIME: "image/svg+xml",
			wantBody: svgSrc,
			wantOK:   true,
		},
		{
			name:     "svg base64 charset and whitespace",
			uri:      "  DATA:IMAGE/SVG+XML;charset=utf-8;BASE64,\n" + rawB64[:12] + " \n\t" + rawB64[12:],
			wantMIME: "image/svg+xml",
			wantBody: svgSrc,
			wantOK:   true,
		},
		{
			name:     "svg percent-encoded utf8",
			uri:      "data:image/svg+xml;utf8,%3Csvg%20viewBox%3D%220%200%2010%2010%22%3E%3Ccircle%20r%3D%225%22/%3E%3C/svg%3E",
			wantMIME: "image/svg+xml",
			wantBody: `<svg viewBox="0 0 10 10"><circle r="5"/></svg>`,
			wantOK:   true,
		},
		{
			name:   "not data uri",
			uri:    "https://example.com/icon.svg",
			wantOK: false,
		},
		{
			name:   "missing comma",
			uri:    "data:image/svg+xml;base64",
			wantOK: false,
		},
		{
			name:   "invalid base64",
			uri:    "data:image/png;base64,!!!not-base64!!!",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mime, data, ok := DecodeDataURI(tc.uri)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (mime=%q, len=%d)", ok, tc.wantOK, mime, len(data))
			}
			if !tc.wantOK {
				return
			}
			if mime != tc.wantMIME {
				t.Fatalf("mime = %q, want %q", mime, tc.wantMIME)
			}
			if string(data) != tc.wantBody {
				t.Fatalf("body = %q, want %q", string(data), tc.wantBody)
			}
		})
	}
}

func TestPrepareSVGFastPathWithoutImageTag(t *testing.T) {
	raw := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="20"><rect width="80" height="20" fill="#555"/></svg>`)
	prep, err := PrepareSVG(raw)
	if err != nil {
		t.Fatalf("PrepareSVG: %v", err)
	}
	if len(prep.Rasters) != 0 {
		t.Fatalf("expected 0 rasters, got %d", len(prep.Rasters))
	}
	if !bytes.Equal(prep.SVG, raw) {
		t.Fatalf("expected fast-path unchanged bytes")
	}
}

func TestPrepareSVGInlinesVectorDataURIAndScopesIDs(t *testing.T) {
	embedded := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` +
		`<style>.cls{fill:url(#s);}</style>` +
		`<defs><linearGradient id="s"><stop offset="0" stop-color="#0f0"/></linearGradient></defs>` +
		`<rect class="cls" width="24" height="24"/>` +
		`</svg>`
	b64 := base64.StdEncoding.EncodeToString([]byte(embedded))
	outer := `<svg xmlns="http://www.w3.org/2000/svg" width="115" height="20">` +
		`<linearGradient id="s"><stop offset="0" stop-color="#bbb"/></linearGradient>` +
		`<g fill="#fff" font-size="110">` +
		`<image x="5" y="3" width="14" height="14" href="data:image/svg+xml;base64,` + b64 + `"/>` +
		`<text x="445" y="140" transform="scale(.1)">Release</text>` +
		`</g></svg>`

	prep, err := PrepareSVG([]byte(outer))
	if err != nil {
		t.Fatalf("PrepareSVG: %v", err)
	}
	if len(prep.Rasters) != 0 {
		t.Fatalf("expected pure vector output (0 rasters), got %d", len(prep.Rasters))
	}
	out := string(prep.SVG)
	if strings.Contains(strings.ToLower(out), "<image") {
		t.Fatalf("expected <image> to be expanded into nested <svg>, got:\n%s", out)
	}
	if !strings.Contains(out, `x="5"`) || !strings.Contains(out, `y="3"`) || !strings.Contains(out, `width="14"`) || !strings.Contains(out, `height="14"`) {
		t.Fatalf("nested <svg> missing placement box:\n%s", out)
	}
	if !strings.Contains(out, `fill="initial"`) {
		t.Fatalf("expected style isolation group resetting inherited fill:\n%s", out)
	}
	if !strings.Contains(out, `id="s"`) || !strings.Contains(out, `id="__nsl_e0_s"`) {
		t.Fatalf("expected outer id=\"s\" preserved and inner id=\"s\" prefixed:\n%s", out)
	}
	if !strings.Contains(out, `#__nsl_e0_root .cls`) || !strings.Contains(out, `url(#__nsl_e0_s)`) {
		t.Fatalf("expected embedded <style> selector scoped and url(#s) rewritten:\n%s", out)
	}
}

func TestPrepareSVGBadgenXLinkHref(t *testing.T) {
	embedded := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24"><path fill="#fff" d="M0 0h24v24H0z"/></svg>`
	b64 := base64.StdEncoding.EncodeToString([]byte(embedded))
	badgen := `<svg width="66.3" height="20" viewBox="0 0 663 200" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">` +
		`<rect width="663" height="200" fill="#555"/>` +
		`<image x="40" y="35" width="130" height="130" xlink:href="data:image/svg+xml;base64,` + b64 + `"/>` +
		`</svg>`

	prep, err := PrepareSVG([]byte(badgen))
	if err != nil {
		t.Fatalf("PrepareSVG badgen: %v", err)
	}
	if len(prep.Rasters) != 0 {
		t.Fatalf("expected 0 rasters, got %d", len(prep.Rasters))
	}
	out := string(prep.SVG)
	if strings.Contains(out, "<image") || strings.Contains(out, "xlink:") {
		t.Fatalf("unexpected <image> or xlink prefix in prepared badgen SVG:\n%s", out)
	}
	// Embedded SVG lacked viewBox; PrepareSVG must synthesize viewBox="0 0 24 24".
	if !strings.Contains(out, `viewBox="0 0 24 24"`) {
		t.Fatalf("expected synthesized viewBox=\"0 0 24 24\" for embedded SVG without viewBox:\n%s", out)
	}
}

func TestPrepareSVGRasterEmbedsAndPaintOrderLayers(t *testing.T) {
	pngBytes := makeSolidPNGBytes(t, 36, 36, color.RGBA{R: 40, G: 200, B: 120, A: 255})
	b64 := base64.StdEncoding.EncodeToString(pngBytes)

	satori := `<svg width="200" height="28" viewBox="0 0 200 28" xmlns="http://www.w3.org/2000/svg">` +
		`<clipPath id="cp"><path d="M9,5 h10 a4,4 0 0 1 4,4 v10 a4,4 0 0 1 -4,4 h-10 a4,4 0 0 1 -4,-4 v-10 a4,4 0 0 1 4,-4"/></clipPath>` +
		`<mask id="m"><rect x="5" y="5" width="18" height="18" fill="#fff"/></mask>` +
		`<rect id="bg" x="0" y="0" width="138" height="28" fill="#0b0d10"/>` +
		`<image x="5" y="5" width="18" height="18" href="data:image/png;base64,` + b64 + `" preserveAspectRatio="none" clip-path="url(#cp)" mask="url(#m)"/>` +
		`<path id="fg" fill="#fff" d="M40 10h20v8H40z"/>` +
		`</svg>`

	prep, err := PrepareSVG([]byte(satori))
	if err != nil {
		t.Fatalf("PrepareSVG satori: %v", err)
	}
	if prep.Width != 200 || prep.Height != 28 {
		t.Fatalf("size = %vx%v, want 200x28", prep.Width, prep.Height)
	}
	if len(prep.Rasters) != 1 {
		t.Fatalf("rasters = %d, want 1", len(prep.Rasters))
	}
	if len(prep.Layers) != 2 {
		t.Fatalf("layers = %d, want 2", len(prep.Layers))
	}
	layer0 := string(prep.Layers[0])
	layer1 := string(prep.Layers[1])
	if !strings.Contains(layer0, `id="bg"`) || strings.Contains(layer0, `<image`) {
		t.Fatalf("layer0 unexpected:\n%s", layer0)
	}
	if !strings.Contains(layer1, `id="fg"`) || strings.Contains(layer1, `<image`) {
		t.Fatalf("layer1 unexpected:\n%s", layer1)
	}
	mask := string(prep.Rasters[0].MaskSVG)
	if !strings.Contains(mask, `clip-path="url(#cp)"`) || !strings.Contains(mask, `mask="url(#m)"`) || !strings.Contains(mask, `fill:#ffffff`) {
		t.Fatalf("mask SVG missing clip/mask/white fill:\n%s", mask)
	}
}

func TestPrepareSVGRasterUseInDefs(t *testing.T) {
	pngBytes := makeSolidPNGBytes(t, 16, 16, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="20">` +
		`<defs><image id="logo" width="14" height="14" href="data:image/png;base64,` + b64 + `"/></defs>` +
		`<rect width="60" height="20" fill="#222"/>` +
		`<use href="#logo" x="4" y="3"/>` +
		`</svg>`

	prep, err := PrepareSVG([]byte(src))
	if err != nil {
		t.Fatalf("PrepareSVG: %v", err)
	}
	if len(prep.Rasters) != 1 {
		t.Fatalf("expected 1 raster from <use href=\"#logo\">, got %d", len(prep.Rasters))
	}
}
