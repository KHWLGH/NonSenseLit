package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	stdcolor "image/color"
	"math"
	"strings"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/imagecodec"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

const (
	svgCompositeScale   = 3.0
	svgCompositeMaxSide = 2048.0
)

func isDataImageURL(raw string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "data:image/")
}

func dataImageCacheKey(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return "data:" + hex.EncodeToString(sum[:16])
}

func isSVGPayload(raw []byte, ext string) bool {
	if ext == ".svg" {
		return true
	}
	head := bytes.ToLower(raw[:min(2048, len(raw))])
	return bytes.Contains(head, []byte("<svg"))
}

func mimeToImageExt(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/svg+xml":
		return ".svg"
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp", "image/x-ms-bmp":
		return ".bmp"
	default:
		return ""
	}
}

func decodeDataImageURL(rawURL string) editor.ImageResource {
	mime, data, ok := imagecodec.DecodeDataURI(rawURL)
	if !ok || len(data) == 0 {
		return editor.ImageResource{Problem: editor.ImageInvalid}
	}
	return decodeImageBytes(data, mimeToImageExt(mime), false)
}

// decodeSVGBytes decodes SVG bytes into an editor.ImageResource.
//
// Embedded <image href="data:image/svg+xml;..."> elements (such as Shields.io
// and Badgen icons) are expanded into isolated nested <svg> elements and kept
// purely vector. SVGs containing embedded raster <image> elements (such as
// Satori / Awesome MyGo badges with data:image/png;base64,...) are composited
// in exact paint order with full clip-path, mask, and opacity support into a
// high-DPI bitmap while preserving the SVG's logical DIP dimensions.
func decodeSVGBytes(raw []byte, local bool) editor.ImageResource {
	prep, err := imagecodec.PrepareSVG(raw)
	if err != nil {
		// Fall back to direct MyGo SVG parsing so quirky XML never regresses.
		svg, parseErr := ui.ParseSVG(raw)
		if parseErr != nil {
			return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}
		}
		res := editor.SVGImageResource(svg, local)
		res.LoadedAt = time.Now()
		return res
	}

	if len(prep.Rasters) > 0 {
		if lightImg := compositePreparedSVG(prep, false); lightImg != nil {
			res := editor.ImageResource{
				Bitmap:   ui.NewBitmap(lightImg),
				Width:    max(1, int(math.Ceil(prep.Width))),
				Height:   max(1, int(math.Ceil(prep.Height))),
				LoadedAt: time.Now(),
				Local:    local,
			}
			if prep.HasColorScheme {
				if darkImg := compositePreparedSVG(prep, true); darkImg != nil {
					res.BitmapDark = ui.NewBitmap(darkImg)
				}
			}
			return res
		}
	}

	svg, parseErr := ui.ParseSVG(prep.SVG)
	if parseErr != nil {
		svg, parseErr = ui.ParseSVG(raw)
		if parseErr != nil {
			return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}
		}
	}
	res := editor.SVGImageResource(svg, local)
	res.LoadedAt = time.Now()
	return res
}

// rasterizeSVGBytes renders raw SVG bytes (including embedded vector and raster
// <image> data URIs) to an RGBA image with logical DIP dimensions.
func rasterizeSVGBytes(raw []byte, dark bool) (*image.RGBA, float32, float32) {
	prep, err := imagecodec.PrepareSVG(raw)
	if err == nil && len(prep.Rasters) > 0 {
		if img := compositePreparedSVG(prep, dark); img != nil {
			return img, float32(prep.Width), float32(prep.Height)
		}
	}
	src := raw
	if err == nil && len(prep.SVG) > 0 {
		src = prep.SVG
	}
	svg, parseErr := ui.ParseSVG(src)
	if parseErr != nil && !bytes.Equal(src, raw) {
		svg, parseErr = ui.ParseSVG(raw)
	}
	if parseErr != nil || svg == nil {
		return nil, 0, 0
	}
	w, h := svg.Size()
	if !(w > 0 && h > 0) || math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) || math.IsNaN(float64(h)) || math.IsInf(float64(h), 0) {
		return nil, 0, 0
	}
	scale := svgCompositeScale
	if maxSide := max(float64(w), float64(h)); maxSide*scale > svgCompositeMaxSide {
		scale = svgCompositeMaxSide / maxSide
	}
	pw := max(1, int(math.Round(float64(w)*scale)))
	ph := max(1, int(math.Round(float64(h)*scale)))
	ink := svgCompositeInk(dark)
	return svg.WithDark(dark).Image(pw, ph, ink), w, h
}

func svgCompositeInk(dark bool) stdcolor.NRGBA {
	if dark {
		return stdcolor.NRGBA{R: 0xE3, G: 0xE4, B: 0xE7, A: 0xFF}
	}
	return stdcolor.NRGBA{R: 0x1F, G: 0x20, B: 0x23, A: 0xFF}
}

func compositePreparedSVG(prep imagecodec.PreparedSVG, dark bool) *image.RGBA {
	vw, vh := prep.Width, prep.Height
	if !(vw > 0 && vh > 0) || math.IsNaN(vw) || math.IsInf(vw, 0) || math.IsNaN(vh) || math.IsInf(vh, 0) {
		return nil
	}
	scale := svgCompositeScale
	if maxSide := max(vw, vh); maxSide*scale > svgCompositeMaxSide {
		scale = svgCompositeMaxSide / maxSide
	}
	pw := max(1, int(math.Round(vw*scale)))
	ph := max(1, int(math.Round(vh*scale)))

	dst := image.NewRGBA(image.Rect(0, 0, pw, ph))
	ink := svgCompositeInk(dark)
	vbToCanvas := imagecodec.ViewBoxTransform(prep.ViewBox, prep.Aspect, float64(pw), float64(ph))

	for i := 0; i <= len(prep.Rasters); i++ {
		if i < len(prep.Layers) && len(prep.Layers[i]) > 0 {
			if layerSVG, err := ui.ParseSVG(prep.Layers[i]); err == nil {
				layerImg := layerSVG.WithDark(dark).Image(pw, ph, ink)
				blendPremulOver(dst, layerImg, nil)
			}
		}
		if i >= len(prep.Rasters) {
			continue
		}
		emb := prep.Rasters[i]
		if emb.Image == nil {
			continue
		}
		srcToCanvas := vbToCanvas.Mul(emb.SrcToViewBox)
		aff3 := f64.Aff3{
			srcToCanvas[0], srcToCanvas[2], srcToCanvas[4],
			srcToCanvas[1], srcToCanvas[3], srcToCanvas[5],
		}
		tmp := image.NewRGBA(image.Rect(0, 0, pw, ph))
		xdraw.CatmullRom.Transform(tmp, aff3, emb.Image, emb.Image.Bounds(), xdraw.Src, nil)

		var maskImg *image.RGBA
		if len(emb.MaskSVG) > 0 {
			if maskSVG, err := ui.ParseSVG(emb.MaskSVG); err == nil {
				maskImg = maskSVG.WithDark(dark).Image(pw, ph, stdcolor.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
			}
		}
		blendPremulOver(dst, tmp, maskImg)
	}
	return dst
}

func blendPremulOver(dst, src, mask *image.RGBA) {
	if dst == nil || src == nil {
		return
	}
	b := dst.Bounds().Intersect(src.Bounds())
	if mask != nil {
		b = b.Intersect(mask.Bounds())
	}
	if b.Empty() {
		return
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		dRow := dst.Pix[dst.PixOffset(b.Min.X, y):]
		sRow := src.Pix[src.PixOffset(b.Min.X, y):]
		var mRow []byte
		if mask != nil {
			mRow = mask.Pix[mask.PixOffset(b.Min.X, y):]
		}
		n := b.Dx() * 4
		for i := 0; i < n; i += 4 {
			sr := uint32(sRow[i])
			sg := uint32(sRow[i+1])
			sb := uint32(sRow[i+2])
			sa := uint32(sRow[i+3])
			if sa == 0 {
				continue
			}
			if mRow != nil {
				ma := uint32(mRow[i+3])
				if ma == 0 {
					continue
				}
				if ma < 255 {
					sr = (sr*ma + 127) / 255
					sg = (sg*ma + 127) / 255
					sb = (sb*ma + 127) / 255
					sa = (sa*ma + 127) / 255
				}
			}
			if sa == 255 {
				dRow[i] = uint8(sr)
				dRow[i+1] = uint8(sg)
				dRow[i+2] = uint8(sb)
				dRow[i+3] = 255
				continue
			}
			inv := 255 - sa
			dRow[i] = clampU8(sr + (uint32(dRow[i])*inv+127)/255)
			dRow[i+1] = clampU8(sg + (uint32(dRow[i+1])*inv+127)/255)
			dRow[i+2] = clampU8(sb + (uint32(dRow[i+2])*inv+127)/255)
			dRow[i+3] = clampU8(sa + (uint32(dRow[i+3])*inv+127)/255)
		}
	}
}

func clampU8(v uint32) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}
