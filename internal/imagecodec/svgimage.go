package imagecodec

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
)

const (
	maxDataURIDecodedBytes = 16 << 20 // 16 MiB
	maxSVGEmbedDepth       = 4
	maxSVGPrepElems        = 1 << 17
	maxSVGPrepDepth        = 128
	maxSVGRasterEmbeds     = 32
)

// SVGBox is a rectangle in SVG user coordinates.
type SVGBox struct {
	X, Y, W, H float64
}

// SVGAspect represents an SVG preserveAspectRatio value.
type SVGAspect struct {
	None  bool
	AX    float64
	AY    float64
	Slice bool
}

// SVGMatrix is a 2D affine transform [a, b, c, d, e, f] mapping
// (x, y) -> (a*x + c*y + e, b*x + d*y + f), matching SVG matrix(a b c d e f).
type SVGMatrix [6]float64

var svgIdentity = SVGMatrix{1, 0, 0, 1, 0, 0}

// Mul returns the transform that applies n, then m.
func (m SVGMatrix) Mul(n SVGMatrix) SVGMatrix {
	return SVGMatrix{
		m[0]*n[0] + m[2]*n[1],
		m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3],
		m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4],
		m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

// ViewBoxTransform returns the SVG affine transform mapping vb into a w×h
// viewport according to aspect.
func ViewBoxTransform(vb SVGBox, a SVGAspect, w, h float64) SVGMatrix {
	if vb.W <= 0 || vb.H <= 0 || w <= 0 || h <= 0 {
		return svgIdentity
	}
	sx, sy := w/vb.W, h/vb.H
	if a.None {
		return SVGMatrix{sx, 0, 0, sy, -vb.X * sx, -vb.Y * sy}
	}
	s := math.Min(sx, sy)
	if a.Slice {
		s = math.Max(sx, sy)
	}
	return SVGMatrix{s, 0, 0, s, -vb.X*s + (w-vb.W*s)*a.AX, -vb.Y*s + (h-vb.H*s)*a.AY}
}

// SVGRasterEmbed describes a raster <image> (e.g. embedded PNG/JPEG/WebP/GIF)
// extracted from an SVG so the renderer can composite it with full clipping,
// masking, opacity, and paint order.
type SVGRasterEmbed struct {
	Image image.Image
	// SrcToViewBox maps source image pixel coordinates (including Bounds().Min)
	// into the root SVG's viewBox coordinate system.
	SrcToViewBox SVGMatrix
	// MaskSVG is a standalone SVG document that renders only this <image>'s
	// bounding rect in opaque white under its exact ancestor/local transforms,
	// clip-path, mask, and opacity, yielding the alpha mask for compositing.
	MaskSVG []byte
}

// PreparedSVG is the output of PrepareSVG.
//
// When len(Rasters) == 0, SVG can be handed directly to ui.ParseSVG as a pure
// vector graphic (with any embedded data:image/svg+xml <image> elements already
// expanded into isolated nested <svg> elements).
//
// When len(Rasters) > 0, Layers has length len(Rasters)+1: Layers[0] is painted
// before Rasters[0], Layers[i] between Rasters[i-1] and Rasters[i], and
// Layers[len(Rasters)] after the last raster embed. Nil entries in Layers have
// no drawable content and can be skipped.
type PreparedSVG struct {
	SVG            []byte
	Width, Height  float64
	ViewBox        SVGBox
	Aspect         SVGAspect
	HasColorScheme bool
	Rasters        []SVGRasterEmbed
	Layers         [][]byte
}

// DecodeDataURI decodes an RFC 2397 data: URI (e.g. data:image/svg+xml;base64,...
// or data:image/png;base64,...), returning the normalized lowercase MIME type
// and decoded payload bytes.
func DecodeDataURI(raw string) (mime string, data []byte, ok bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 5 || !strings.EqualFold(s[:5], "data:") {
		return "", nil, false
	}
	rest := s[5:]
	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return "", nil, false
	}
	meta := rest[:comma]
	payload := rest[comma+1:]

	isBase64 := false
	parts := strings.Split(meta, ";")
	if len(parts) > 0 {
		mime = strings.ToLower(strings.TrimSpace(parts[0]))
	}
	for _, p := range parts[1:] {
		if strings.EqualFold(strings.TrimSpace(p), "base64") {
			isBase64 = true
		}
	}
	if mime == "" {
		mime = "text/plain"
	}

	if isBase64 {
		// Unescape percent-encoded base64 characters (%2B, %2F, %3D) without
		// rewriting '+' into space.
		if strings.ContainsRune(payload, '%') {
			if unesc, err := url.PathUnescape(payload); err == nil {
				payload = unesc
			}
		}
		clean := stripASCIIWhitespace(payload)
		if len(clean) == 0 || (len(clean)/4)*3 > maxDataURIDecodedBytes+3 {
			return "", nil, false
		}
		var err error
		for _, enc := range []*base64.Encoding{
			base64.StdEncoding,
			base64.RawStdEncoding,
			base64.URLEncoding,
			base64.RawURLEncoding,
		} {
			data, err = enc.DecodeString(clean)
			if err == nil {
				break
			}
		}
		if err != nil || len(data) == 0 || len(data) > maxDataURIDecodedBytes {
			return "", nil, false
		}
		return mime, data, true
	}

	// Non-base64 data URI (e.g. data:image/svg+xml;utf8,<svg...> or percent-encoded).
	if len(payload) > maxDataURIDecodedBytes*3 {
		return "", nil, false
	}
	decoded := payload
	if strings.ContainsRune(decoded, '%') {
		if unesc, err := url.PathUnescape(decoded); err == nil {
			decoded = unesc
		}
	}
	if len(decoded) == 0 || len(decoded) > maxDataURIDecodedBytes {
		return "", nil, false
	}
	return mime, []byte(decoded), true
}

func stripASCIIWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n', '\f':
			continue
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// PrepareSVG preprocesses raw SVG bytes so embedded <image> data URIs render
// reliably with SVG renderers that do not support <image>:
//   - data:image/svg+xml <image> elements (e.g. Shields.io / Badgen icons) are
//     inlined as isolated nested <svg> elements with scoped IDs and reset
//     inherited styles, keeping the result 100% vector.
//   - Raster <image> elements (PNG/JPEG/WebP/GIF/BMP, e.g. Satori / Awesome
//     MyGo badges) are extracted with their exact viewBox transform, alpha
//     clip/mask SVG, and paint-order vector slices for high-DPI compositing.
func PrepareSVG(raw []byte) (PreparedSVG, error) {
	if !containsImageTag(raw) {
		return PreparedSVG{SVG: raw}, nil
	}

	root, err := parseSVGDOM(raw)
	if err != nil {
		return PreparedSVG{SVG: raw}, err
	}

	counter := 0
	expandedAny := inlineSVGImages(root, 0, &counter)

	// Inline <use href="#imgId"/> pointing at a raster <image> inside <defs>
	// so raster extraction captures it in paint order.
	inlineRasterUseRefs(root)

	w, h, vb, aspect := computeSVGRootMetrics(root)
	hasScheme := hasColorSchemeRule(root)

	rasterNodes := collectVisibleRasterImages(root, vb, svgIdentity)
	if len(rasterNodes) == 0 {
		if !expandedAny {
			return PreparedSVG{
				SVG:            raw,
				Width:          w,
				Height:         h,
				ViewBox:        vb,
				Aspect:         aspect,
				HasColorScheme: hasScheme,
			}, nil
		}
		return PreparedSVG{
			SVG:            serializeSVGDOM(root),
			Width:          w,
			Height:         h,
			ViewBox:        vb,
			Aspect:         aspect,
			HasColorScheme: hasScheme,
		}, nil
	}

	// Build paint-order vector layers and per-raster alpha mask SVGs.
	rasterIndex := make(map[*svgElem]int, len(rasterNodes))
	rasters := make([]SVGRasterEmbed, len(rasterNodes))
	for i, rn := range rasterNodes {
		rasterIndex[rn.node] = i
		rasters[i] = SVGRasterEmbed{
			Image:        rn.img,
			SrcToViewBox: rn.srcToVB,
			MaskSVG:      serializeMaskSVG(root, rn.node, rn.x, rn.y, rn.w, rn.h),
		}
	}

	// Assign each drawable leaf a paint-order slot (0..len(rasters)).
	leafSlot := make(map[*svgElem]int)
	slotHasDrawables := make([]bool, len(rasters)+1)
	curSlot := 0
	assignPaintSlots(root, rasterIndex, leafSlot, slotHasDrawables, &curSlot, false)

	layers := make([][]byte, len(rasters)+1)
	for slot := 0; slot <= len(rasters); slot++ {
		if !slotHasDrawables[slot] {
			continue
		}
		layers[slot] = serializeLayerSVG(root, slot, rasterIndex, leafSlot)
	}

	return PreparedSVG{
		SVG:            serializeSVGDOM(root),
		Width:          w,
		Height:         h,
		ViewBox:        vb,
		Aspect:         aspect,
		HasColorScheme: hasScheme,
		Rasters:        rasters,
		Layers:         layers,
	}, nil
}

func containsImageTag(raw []byte) bool {
	// Quick case-insensitive scan for "<image" followed by whitespace, '/' or '>'.
	for i := 0; i+6 <= len(raw); i++ {
		if raw[i] != '<' {
			continue
		}
		if (raw[i+1] == 'i' || raw[i+1] == 'I') &&
			(raw[i+2] == 'm' || raw[i+2] == 'M') &&
			(raw[i+3] == 'a' || raw[i+3] == 'A') &&
			(raw[i+4] == 'g' || raw[i+4] == 'G') &&
			(raw[i+5] == 'e' || raw[i+5] == 'E') {
			if i+6 == len(raw) {
				return true
			}
			c := raw[i+6]
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' || c == '>' {
				return true
			}
		}
	}
	return false
}

// --- Lightweight SVG XML DOM ---

type svgAttr struct {
	name  string
	value string
}

type svgElem struct {
	name  string // "#text" for character data
	attrs []svgAttr
	kids  []*svgElem
	text  string
}

func (e *svgElem) getAttr(name string) (string, bool) {
	for _, a := range e.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

func (e *svgElem) setAttr(name, value string) {
	for i := range e.attrs {
		if e.attrs[i].name == name {
			e.attrs[i].value = value
			return
		}
	}
	e.attrs = append(e.attrs, svgAttr{name: name, value: value})
}

func (e *svgElem) delAttr(name string) {
	for i := 0; i < len(e.attrs); i++ {
		if e.attrs[i].name == name {
			e.attrs = append(e.attrs[:i], e.attrs[i+1:]...)
			return
		}
	}
}

func (e *svgElem) clone() *svgElem {
	cp := &svgElem{
		name:  e.name,
		attrs: append([]svgAttr(nil), e.attrs...),
		text:  e.text,
	}
	if len(e.kids) > 0 {
		cp.kids = make([]*svgElem, len(e.kids))
		for i, k := range e.kids {
			cp.kids[i] = k.clone()
		}
	}
	return cp
}

func parseSVGDOM(data []byte) (*svgElem, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = svgCharsetReader

	var root *svgElem
	var stack []*svgElem
	count, skip := 0, 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("svg: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if skip > 0 || len(stack) >= maxSVGPrepDepth {
				skip++
				continue
			}
			count++
			if count > maxSVGPrepElems {
				return nil, errors.New("svg: too many elements")
			}
			e := &svgElem{name: t.Name.Local}
			// Preserve bare attributes, normalize xlink:href -> href (with bare
			// href winning per SVG2), and keep xml:space.
			hasBareHref := false
			for _, a := range t.Attr {
				if a.Name.Space == "" && a.Name.Local == "href" {
					hasBareHref = true
					break
				}
			}
			for _, a := range t.Attr {
				if a.Name.Local == "xmlns" || a.Name.Space == "xmlns" {
					continue
				}
				if a.Name.Space == "xml" || a.Name.Space == "http://www.w3.org/XML/1998/namespace" {
					if a.Name.Local == "space" {
						e.setAttr("xml:space", a.Value)
					}
					continue
				}
				if a.Name.Space != "" {
					if a.Name.Local == "href" && !hasBareHref {
						e.setAttr("href", a.Value)
					}
					continue
				}
				e.setAttr(a.Name.Local, a.Value)
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, e)
			} else {
				root = e
			}
			stack = append(stack, e)
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 && root != nil {
				goto done
			}
		case xml.CharData:
			if skip > 0 || len(stack) == 0 {
				continue
			}
			p := stack[len(stack)-1]
			if p.name == "style" || p.name == "text" || p.name == "tspan" || p.name == "title" || p.name == "desc" || hasAncestorName(stack, "text") {
				count++
				if count > maxSVGPrepElems {
					return nil, errors.New("svg: too many elements")
				}
				p.kids = append(p.kids, &svgElem{name: "#text", text: string(t)})
			}
		}
	}
done:
	if root == nil || root.name != "svg" {
		return nil, errors.New("svg: no svg element")
	}
	return root, nil
}

func hasAncestorName(stack []*svgElem, name string) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i].name == name {
			return true
		}
	}
	return false
}

func svgCharsetReader(label string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "iso-8859-1", "latin1", "latin-1", "windows-1252", "cp1252":
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		b.Grow(len(data))
		for _, c := range data {
			b.WriteRune(rune(c))
		}
		return strings.NewReader(b.String()), nil
	}
	return r, nil
}

func serializeSVGDOM(root *svgElem) []byte {
	var b bytes.Buffer
	writeSVGElem(&b, root, true)
	return b.Bytes()
}

func writeSVGElem(b *bytes.Buffer, e *svgElem, isRoot bool) {
	if e.name == "#text" {
		_ = xml.EscapeText(b, []byte(e.text))
		return
	}
	b.WriteByte('<')
	b.WriteString(e.name)
	if isRoot {
		b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
	}
	for _, a := range e.attrs {
		if !isValidXMLAttrName(a.name) {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.name)
		b.WriteString(`="`)
		_ = xml.EscapeText(b, []byte(a.value))
		b.WriteByte('"')
	}
	if len(e.kids) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for _, k := range e.kids {
		writeSVGElem(b, k, false)
	}
	b.WriteString("</")
	b.WriteString(e.name)
	b.WriteByte('>')
}

func isValidXMLAttrName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == ':' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// --- Step 1: Inline data:image/svg+xml <image> elements into nested <svg> ---

func inlineSVGImages(e *svgElem, depth int, counter *int) bool {
	if depth >= maxSVGEmbedDepth {
		return false
	}
	changed := false
	for i, k := range e.kids {
		if k.name == "#text" {
			continue
		}
		if k.name == "image" {
			if replacement, ok := expandSVGImageElem(k, depth+1, counter); ok {
				e.kids[i] = replacement
				changed = true
				continue
			}
		}
		if inlineSVGImages(k, depth, counter) {
			changed = true
		}
	}
	return changed
}

func expandSVGImageElem(imgEl *svgElem, depth int, counter *int) (*svgElem, bool) {
	href, ok := imgEl.getAttr("href")
	if !ok || strings.TrimSpace(href) == "" {
		return nil, false
	}
	mime, payload, ok := DecodeDataURI(href)
	if !ok || mime != "image/svg+xml" {
		return nil, false
	}
	subRoot, err := parseSVGDOM(payload)
	if err != nil {
		return nil, false
	}

	// Recursively inline any nested SVG <image> inside this embedded SVG.
	inlineSVGImages(subRoot, depth, counter)

	idx := *counter
	*counter++
	prefix := fmt.Sprintf("__nsl_e%d_", idx)

	// Synthesize viewBox from embedded root width/height when absent so
	// scaling into <image>'s width/height matches browser behavior.
	subW, subWOK := parseSVGAbsLength(attrVal(subRoot, "width"))
	subH, subHOK := parseSVGAbsLength(attrVal(subRoot, "height"))
	subVB, hasSubVB := parseSVGViewBox(attrVal(subRoot, "viewBox"))
	if !hasSubVB && subWOK && subHOK && subW > 0 && subH > 0 {
		subRoot.setAttr("viewBox", fmt.Sprintf("0 0 %s %s", formatSVGNum(subW), formatSVGNum(subH)))
		subVB = SVGBox{0, 0, subW, subH}
		hasSubVB = true
	}

	// Scope all IDs and <style> rules inside the embedded SVG so they never
	// collide with the outer document (e.g. Shields.io's id="s" / id="r").
	scopeEmbeddedSVG(subRoot, prefix)

	// Apply <image>'s placement box onto the nested <svg>.
	if x, ok := imgEl.getAttr("x"); ok {
		subRoot.setAttr("x", x)
	} else {
		subRoot.delAttr("x")
	}
	if y, ok := imgEl.getAttr("y"); ok {
		subRoot.setAttr("y", y)
	} else {
		subRoot.delAttr("y")
	}
	if w, ok := imgEl.getAttr("width"); ok {
		subRoot.setAttr("width", w)
	} else if subWOK && subW > 0 {
		subRoot.setAttr("width", formatSVGNum(subW))
	} else if hasSubVB {
		subRoot.setAttr("width", formatSVGNum(subVB.W))
	}
	if h, ok := imgEl.getAttr("height"); ok {
		subRoot.setAttr("height", h)
	} else if subHOK && subH > 0 {
		subRoot.setAttr("height", formatSVGNum(subH))
	} else if hasSubVB {
		subRoot.setAttr("height", formatSVGNum(subVB.H))
	}
	if par, ok := imgEl.getAttr("preserveAspectRatio"); ok && strings.TrimSpace(par) != "" {
		subRoot.setAttr("preserveAspectRatio", par)
	} else {
		subRoot.setAttr("preserveAspectRatio", "xMidYMid meet")
	}

	// Inner <g> resets inherited SVG presentation properties (such as Shields.io's
	// outer <g fill="#fff" font-size="110" text-anchor="middle">) to initial
	// defaults so the embedded SVG behaves as an isolated document.
	isoGroup := &svgElem{
		name: "g",
		attrs: []svgAttr{
			{name: "fill", value: "initial"},
			{name: "stroke", value: "initial"},
			{name: "fill-opacity", value: "initial"},
			{name: "stroke-opacity", value: "initial"},
			{name: "fill-rule", value: "initial"},
			{name: "clip-rule", value: "initial"},
			{name: "stroke-width", value: "initial"},
			{name: "stroke-miterlimit", value: "initial"},
			{name: "stroke-linecap", value: "initial"},
			{name: "stroke-linejoin", value: "initial"},
			{name: "stroke-dasharray", value: "initial"},
			{name: "stroke-dashoffset", value: "initial"},
			{name: "color", value: "#000"},
			{name: "paint-order", value: "initial"},
			{name: "font-family", value: "initial"},
			{name: "font-size", value: "initial"},
			{name: "font-weight", value: "initial"},
			{name: "font-style", value: "initial"},
			{name: "letter-spacing", value: "initial"},
			{name: "text-anchor", value: "initial"},
			{name: "dominant-baseline", value: "initial"},
			{name: "white-space", value: "initial"},
			{name: "marker-start", value: "initial"},
			{name: "marker-mid", value: "initial"},
			{name: "marker-end", value: "initial"},
		},
		kids: []*svgElem{subRoot},
	}

	// Outer <g> preserves <image>'s container/presentation attributes.
	outer := &svgElem{
		name: "g",
		kids: []*svgElem{isoGroup},
	}
	for _, a := range imgEl.attrs {
		switch a.name {
		case "href", "x", "y", "width", "height", "preserveAspectRatio":
			continue
		default:
			outer.setAttr(a.name, a.value)
		}
	}
	return outer, true
}

func scopeEmbeddedSVG(subRoot *svgElem, prefix string) {
	idSet := make(map[string]bool)
	walkSVGElem(subRoot, func(e *svgElem) {
		if id, ok := e.getAttr("id"); ok && id != "" {
			idSet[id] = true
		}
	})

	rootID := prefix + "root"
	if existing, ok := subRoot.getAttr("id"); ok && existing != "" {
		rootID = prefix + existing
	}

	walkSVGElem(subRoot, func(e *svgElem) {
		if e.name == "#text" {
			return
		}
		for i := range e.attrs {
			a := &e.attrs[i]
			switch a.name {
			case "id":
				if a.value != "" {
					a.value = prefix + a.value
				}
			case "href":
				if strings.HasPrefix(a.value, "#") && idSet[a.value[1:]] {
					a.value = "#" + prefix + a.value[1:]
				}
			default:
				if len(idSet) > 0 && strings.Contains(a.value, "url(") {
					a.value = rewriteURLRefs(a.value, idSet, prefix)
				}
			}
		}
		if e.name == "style" {
			for _, k := range e.kids {
				if k.name == "#text" && k.text != "" {
					k.text = scopeEmbeddedCSS(k.text, rootID, idSet, prefix)
				}
			}
		}
	})
	subRoot.setAttr("id", rootID)
}

func rewriteURLRefs(s string, idSet map[string]bool, prefix string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		idx := strings.Index(s[i:], "url(")
		if idx < 0 {
			out.WriteString(s[i:])
			break
		}
		out.WriteString(s[i : i+idx])
		end := strings.IndexByte(s[i+idx+4:], ')')
		if end < 0 {
			out.WriteString(s[i+idx:])
			break
		}
		inner := s[i+idx+4 : i+idx+4+end]
		trimmed := strings.TrimSpace(inner)
		quote := byte(0)
		if len(trimmed) >= 2 && (trimmed[0] == '"' || trimmed[0] == '\'') && trimmed[len(trimmed)-1] == trimmed[0] {
			quote = trimmed[0]
			trimmed = trimmed[1 : len(trimmed)-1]
		}
		if strings.HasPrefix(trimmed, "#") && idSet[trimmed[1:]] {
			out.WriteString("url(")
			if quote != 0 {
				out.WriteByte(quote)
			}
			out.WriteByte('#')
			out.WriteString(prefix)
			out.WriteString(trimmed[1:])
			if quote != 0 {
				out.WriteByte(quote)
			}
			out.WriteByte(')')
		} else {
			out.WriteString(s[i+idx : i+idx+4+end+1])
		}
		i += idx + 4 + end + 1
	}
	return out.String()
}

func scopeEmbeddedCSS(css, rootID string, idSet map[string]bool, prefix string) string {
	if len(idSet) > 0 && strings.Contains(css, "url(") {
		css = rewriteURLRefs(css, idSet, prefix)
	}
	return scopeCSSBlock(css, "#"+rootID, idSet, prefix)
}

func scopeCSSBlock(css, rootSel string, idSet map[string]bool, prefix string) string {
	var out strings.Builder
	i := 0
	for i < len(css) {
		// Copy whitespace & comments verbatim.
		if css[i] == ' ' || css[i] == '\t' || css[i] == '\n' || css[i] == '\r' || css[i] == '\f' {
			out.WriteByte(css[i])
			i++
			continue
		}
		if i+1 < len(css) && css[i] == '/' && css[i+1] == '*' {
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				out.WriteString(css[i:])
				break
			}
			out.WriteString(css[i : i+2+end+2])
			i += 2 + end + 2
			continue
		}
		// Find next '{' or ';'.
		open := findCSSChar(css, i, '{')
		semi := findCSSChar(css, i, ';')
		if semi >= 0 && (open < 0 || semi < open) {
			out.WriteString(css[i : semi+1])
			i = semi + 1
			continue
		}
		if open < 0 {
			out.WriteString(css[i:])
			break
		}
		prelude := strings.TrimSpace(css[i:open])
		close := findMatchingBrace(css, open)
		if close < 0 {
			out.WriteString(css[i:])
			break
		}
		body := css[open+1 : close]
		if strings.HasPrefix(prelude, "@") {
			low := strings.ToLower(prelude)
			if strings.HasPrefix(low, "@media") || strings.HasPrefix(low, "@supports") {
				out.WriteString(prelude)
				out.WriteByte('{')
				out.WriteString(scopeCSSBlock(body, rootSel, idSet, prefix))
				out.WriteByte('}')
			} else {
				out.WriteString(css[i : close+1])
			}
		} else {
			out.WriteString(scopeCSSSelectorList(prelude, rootSel, idSet, prefix))
			out.WriteByte('{')
			out.WriteString(body)
			out.WriteByte('}')
		}
		i = close + 1
	}
	return out.String()
}

func scopeCSSSelectorList(list, rootSel string, idSet map[string]bool, prefix string) string {
	parts := strings.Split(list, ",")
	for idx, raw := range parts {
		sel := strings.TrimSpace(raw)
		if sel == "" {
			continue
		}
		if len(idSet) > 0 {
			sel = rewriteCSSIDSelectors(sel, idSet, prefix)
		}
		switch {
		case sel == ":root" || sel == "svg":
			sel = rootSel
		case strings.HasPrefix(sel, ":root") && len(sel) > 5 && isCSSBoundary(sel[5]):
			sel = rootSel + sel[5:]
		case strings.HasPrefix(sel, "svg") && len(sel) > 3 && isCSSBoundary(sel[3]):
			sel = rootSel + sel[3:]
		default:
			sel = rootSel + " " + sel
		}
		parts[idx] = sel
	}
	return strings.Join(parts, ", ")
}

func rewriteCSSIDSelectors(sel string, idSet map[string]bool, prefix string) string {
	var b strings.Builder
	for i := 0; i < len(sel); {
		if sel[i] != '#' {
			b.WriteByte(sel[i])
			i++
			continue
		}
		j := i + 1
		for j < len(sel) && isCSSIdentChar(sel[j]) {
			j++
		}
		id := sel[i+1 : j]
		b.WriteByte('#')
		if idSet[id] {
			b.WriteString(prefix)
		}
		b.WriteString(id)
		i = j
	}
	return b.String()
}

func isCSSIdentChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c >= 0x80
}

func isCSSBoundary(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>' || c == '+' || c == '~' || c == '.' || c == '#' || c == '[' || c == ':'
}

func findCSSChar(s string, start int, target byte) int {
	inStr := byte(0)
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr != 0 {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == inStr {
				inStr = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inStr = c
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return -1
			}
			i += 2 + end + 1
			continue
		}
		if c == target {
			return i
		}
	}
	return -1
}

func findMatchingBrace(s string, open int) int {
	depth := 0
	inStr := byte(0)
	for i := open; i < len(s); i++ {
		c := s[i]
		if inStr != 0 {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == inStr {
				inStr = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inStr = c
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return -1
			}
			i += 2 + end + 1
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// --- Step 2: Inline <use> references to raster <image> in <defs> ---

func inlineRasterUseRefs(root *svgElem) {
	imgByID := make(map[string]*svgElem)
	walkSVGElem(root, func(e *svgElem) {
		if e.name != "image" {
			return
		}
		if id, ok := e.getAttr("id"); ok && id != "" {
			if _, exists := imgByID[id]; !exists {
				imgByID[id] = e
			}
		}
	})
	if len(imgByID) == 0 {
		return
	}
	var walk func(e *svgElem, inDef bool)
	walk = func(e *svgElem, inDef bool) {
		if isSVGDefContainer(e.name) {
			inDef = true
		}
		for i, k := range e.kids {
			if k.name == "#text" {
				continue
			}
			if !inDef && k.name == "use" {
				href := strings.TrimSpace(attrVal(k, "href"))
				if strings.HasPrefix(href, "#") {
					if target := imgByID[href[1:]]; target != nil {
						cloned := target.clone()
						cloned.delAttr("id")
						if w, ok := k.getAttr("width"); ok {
							cloned.setAttr("width", w)
						}
						if h, ok := k.getAttr("height"); ok {
							cloned.setAttr("height", h)
						}
						wrap := &svgElem{name: "g", kids: []*svgElem{cloned}}
						tx, _ := parseSVGAbsLength(attrVal(k, "x"))
						ty, _ := parseSVGAbsLength(attrVal(k, "y"))
						tr := strings.TrimSpace(attrVal(k, "transform"))
						if tx != 0 || ty != 0 {
							shift := fmt.Sprintf("translate(%s %s)", formatSVGNum(tx), formatSVGNum(ty))
							if tr != "" {
								tr = tr + " " + shift
							} else {
								tr = shift
							}
						}
						if tr != "" {
							wrap.setAttr("transform", tr)
						}
						for _, a := range k.attrs {
							switch a.name {
							case "href", "x", "y", "width", "height", "transform":
								continue
							default:
								wrap.setAttr(a.name, a.value)
							}
						}
						e.kids[i] = wrap
						continue
					}
				}
			}
			walk(k, inDef)
		}
	}
	walk(root, false)
}

// --- Step 3: Extract raster <image> embeds with exact transforms & masks ---

type collectedRaster struct {
	node    *svgElem
	img     image.Image
	x, y    float64
	w, h    float64
	srcToVB SVGMatrix
}

func collectVisibleRasterImages(root *svgElem, rootVB SVGBox, rootM SVGMatrix) []collectedRaster {
	var out []collectedRaster
	var walk func(e *svgElem, m SVGMatrix, vw, vh float64, visible bool)
	walk = func(e *svgElem, m SVGMatrix, vw, vh float64, visible bool) {
		if len(out) >= maxSVGRasterEmbeds {
			return
		}
		for _, k := range e.kids {
			if k.name == "#text" || isSVGDefContainer(k.name) {
				continue
			}
			if isSVGDisplayNone(k) {
				continue
			}
			kVis := visible
			if v, ok := svgVisibility(k); ok {
				kVis = v
			}
			km := m
			if tr, ok := k.getAttr("transform"); ok && strings.TrimSpace(tr) != "" {
				km = km.Mul(parseSVGTransform(tr))
			}
			switch k.name {
			case "svg":
				nx, _ := parseSVGLength(attrVal(k, "x"), vw)
				ny, _ := parseSVGLength(attrVal(k, "y"), vh)
				nw, nwOK := parseSVGLength(attrVal(k, "width"), vw)
				if !nwOK {
					nw = vw
				}
				nh, nhOK := parseSVGLength(attrVal(k, "height"), vh)
				if !nhOK {
					nh = vh
				}
				if nw <= 0 || nh <= 0 {
					continue
				}
				subM := km.Mul(svgTranslate(nx, ny))
				subVW, subVH := nw, nh
				if vb, ok := parseSVGViewBox(attrVal(k, "viewBox")); ok {
					subM = subM.Mul(ViewBoxTransform(vb, ParseSVGAspect(attrVal(k, "preserveAspectRatio")), nw, nh))
					subVW, subVH = vb.W, vb.H
				}
				walk(k, subM, subVW, subVH, kVis)
			case "g", "a":
				walk(k, km, vw, vh, kVis)
			case "switch":
				for _, sk := range k.kids {
					if sk.name == "#text" || sk.name == "foreignObject" || sk.name == "title" || sk.name == "desc" || sk.name == "metadata" {
						continue
					}
					if strings.TrimSpace(attrVal(sk, "requiredExtensions")) != "" {
						continue
					}
					tmp := &svgElem{name: "g", kids: []*svgElem{sk}}
					walk(tmp, km, vw, vh, kVis)
					break
				}
			case "image":
				if !kVis {
					continue
				}
				href := strings.TrimSpace(attrVal(k, "href"))
				mime, payload, ok := DecodeDataURI(href)
				if !ok || !isRasterImageMIME(mime) {
					continue
				}
				img, _, err := Decode(bytes.NewReader(payload))
				if err != nil || img == nil {
					continue
				}
				b := img.Bounds()
				srcW, srcH := float64(b.Dx()), float64(b.Dy())
				if srcW <= 0 || srcH <= 0 {
					continue
				}
				ix, _ := parseSVGLength(attrVal(k, "x"), vw)
				iy, _ := parseSVGLength(attrVal(k, "y"), vh)
				iw, iwOK := parseSVGLength(attrVal(k, "width"), vw)
				ih, ihOK := parseSVGLength(attrVal(k, "height"), vh)
				switch {
				case iwOK && ihOK:
				case iwOK:
					ih = iw * srcH / srcW
				case ihOK:
					iw = ih * srcW / srcH
				default:
					iw, ih = srcW, srcH
				}
				if iw <= 0 || ih <= 0 {
					continue
				}
				par := ParseSVGAspect(attrVal(k, "preserveAspectRatio"))
				imgToLocal := svgTranslate(ix, iy).
					Mul(ViewBoxTransform(SVGBox{0, 0, srcW, srcH}, par, iw, ih)).
					Mul(svgTranslate(-float64(b.Min.X), -float64(b.Min.Y)))
				out = append(out, collectedRaster{
					node:    k,
					img:     img,
					x:       ix,
					y:       iy,
					w:       iw,
					h:       ih,
					srcToVB: km.Mul(imgToLocal),
				})
			}
		}
	}
	walk(root, rootM, rootVB.W, rootVB.H, true)
	return out
}

func isRasterImageMIME(mime string) bool {
	switch mime {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp", "image/x-ms-bmp":
		return true
	}
	return false
}

func isSVGDefContainer(name string) bool {
	switch name {
	case "defs", "style", "clipPath", "mask", "linearGradient", "radialGradient", "symbol", "marker", "pattern", "filter", "title", "desc", "metadata":
		return true
	}
	return false
}

func isSVGDrawableLeaf(name string) bool {
	switch name {
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "text", "use":
		return true
	}
	return false
}

func assignPaintSlots(e *svgElem, rasterIndex map[*svgElem]int, leafSlot map[*svgElem]int, slotHasDrawables []bool, curSlot *int, inDef bool) {
	if isSVGDefContainer(e.name) {
		inDef = true
	}
	for _, k := range e.kids {
		if k.name == "#text" {
			continue
		}
		if inDef || isSVGDefContainer(k.name) {
			continue
		}
		if idx, isRaster := rasterIndex[k]; isRaster {
			*curSlot = idx + 1
			continue
		}
		if isSVGDrawableLeaf(k.name) {
			leafSlot[k] = *curSlot
			slotHasDrawables[*curSlot] = true
			continue
		}
		assignPaintSlots(k, rasterIndex, leafSlot, slotHasDrawables, curSlot, false)
	}
}

func serializeLayerSVG(root *svgElem, slot int, rasterIndex map[*svgElem]int, leafSlot map[*svgElem]int) []byte {
	var b bytes.Buffer
	writeLayerElem(&b, root, true, slot, rasterIndex, leafSlot)
	return b.Bytes()
}

func writeLayerElem(b *bytes.Buffer, e *svgElem, isRoot bool, slot int, rasterIndex map[*svgElem]int, leafSlot map[*svgElem]int) {
	if e.name == "#text" {
		_ = xml.EscapeText(b, []byte(e.text))
		return
	}
	if !isRoot && isSVGDefContainer(e.name) {
		writeSVGElem(b, e, false)
		return
	}
	if _, isRaster := rasterIndex[e]; isRaster {
		return
	}
	if isSVGDrawableLeaf(e.name) {
		if leafSlot[e] == slot {
			writeSVGElem(b, e, false)
			return
		}
		// Keep skipped elements that declare an ID inside <defs> so any <use>
		// in another layer can still resolve the ID without drawing it here.
		if elemHasAnyID(e) {
			b.WriteString("<defs>")
			writeSVGElem(b, e, false)
			b.WriteString("</defs>")
		}
		return
	}
	// Container (<svg>, <g>, <a>, <switch>).
	b.WriteByte('<')
	b.WriteString(e.name)
	if isRoot {
		b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
	}
	for _, a := range e.attrs {
		if !isValidXMLAttrName(a.name) {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.name)
		b.WriteString(`="`)
		_ = xml.EscapeText(b, []byte(a.value))
		b.WriteByte('"')
	}
	if len(e.kids) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for _, k := range e.kids {
		writeLayerElem(b, k, false, slot, rasterIndex, leafSlot)
	}
	b.WriteString("</")
	b.WriteString(e.name)
	b.WriteByte('>')
}

func serializeMaskSVG(root, target *svgElem, x, y, w, h float64) []byte {
	var b bytes.Buffer
	writeMaskElem(&b, root, true, target, x, y, w, h)
	return b.Bytes()
}

func writeMaskElem(b *bytes.Buffer, e *svgElem, isRoot bool, target *svgElem, x, y, w, h float64) {
	if e.name == "#text" {
		return
	}
	if !isRoot && isSVGDefContainer(e.name) {
		writeSVGElem(b, e, false)
		return
	}
	if e == target {
		b.WriteString(`<rect x="`)
		b.WriteString(formatSVGNum(x))
		b.WriteString(`" y="`)
		b.WriteString(formatSVGNum(y))
		b.WriteString(`" width="`)
		b.WriteString(formatSVGNum(w))
		b.WriteString(`" height="`)
		b.WriteString(formatSVGNum(h))
		b.WriteString(`"`)
		styleExtra := ""
		for _, a := range e.attrs {
			switch a.name {
			case "href", "x", "y", "width", "height", "preserveAspectRatio",
				"fill", "fill-opacity", "stroke", "stroke-width", "stroke-opacity", "visibility":
				continue
			case "style":
				styleExtra = stripPaintDeclsFromStyle(a.value)
			default:
				if !isValidXMLAttrName(a.name) {
					continue
				}
				b.WriteByte(' ')
				b.WriteString(a.name)
				b.WriteString(`="`)
				_ = xml.EscapeText(b, []byte(a.value))
				b.WriteByte('"')
			}
		}
		maskStyle := "fill:#ffffff;fill-opacity:1;stroke:none;visibility:visible"
		if styleExtra != "" {
			maskStyle = styleExtra + ";" + maskStyle
		}
		b.WriteString(` style="`)
		_ = xml.EscapeText(b, []byte(maskStyle))
		b.WriteString(`"/>`)
		return
	}
	if isSVGDrawableLeaf(e.name) || e.name == "image" {
		if elemHasAnyID(e) {
			b.WriteString("<defs>")
			writeSVGElem(b, e, false)
			b.WriteString("</defs>")
		}
		return
	}
	// Container (<svg>, <g>, <a>, <switch>).
	b.WriteByte('<')
	b.WriteString(e.name)
	if isRoot {
		b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
	}
	for _, a := range e.attrs {
		if !isValidXMLAttrName(a.name) {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.name)
		b.WriteString(`="`)
		_ = xml.EscapeText(b, []byte(a.value))
		b.WriteByte('"')
	}
	if len(e.kids) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for _, k := range e.kids {
		writeMaskElem(b, k, false, target, x, y, w, h)
	}
	b.WriteString("</")
	b.WriteString(e.name)
	b.WriteByte('>')
}

func stripPaintDeclsFromStyle(styleStr string) string {
	var kept []string
	for _, part := range strings.Split(styleStr, ";") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		name, _, ok := strings.Cut(p, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "fill", "fill-opacity", "stroke", "stroke-width", "stroke-opacity":
			continue
		default:
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, ";")
}

func elemHasAnyID(e *svgElem) bool {
	if _, ok := e.getAttr("id"); ok {
		return true
	}
	for _, k := range e.kids {
		if k.name != "#text" && elemHasAnyID(k) {
			return true
		}
	}
	return false
}

func hasColorSchemeRule(root *svgElem) bool {
	found := false
	walkSVGElem(root, func(e *svgElem) {
		if found || e.name != "style" {
			return
		}
		for _, k := range e.kids {
			if k.name == "#text" && strings.Contains(strings.ToLower(k.text), "prefers-color-scheme") {
				found = true
				return
			}
		}
	})
	return found
}

func walkSVGElem(e *svgElem, fn func(*svgElem)) {
	fn(e)
	for _, k := range e.kids {
		walkSVGElem(k, fn)
	}
}

func attrVal(e *svgElem, name string) string {
	v, _ := e.getAttr(name)
	return v
}

func isSVGDisplayNone(e *svgElem) bool {
	if strings.EqualFold(strings.TrimSpace(attrVal(e, "display")), "none") {
		return true
	}
	if st := attrVal(e, "style"); st != "" {
		for _, part := range strings.Split(st, ";") {
			k, v, ok := strings.Cut(part, ":")
			if ok && strings.EqualFold(strings.TrimSpace(k), "display") && strings.EqualFold(strings.TrimSpace(v), "none") {
				return true
			}
		}
	}
	return false
}

func svgVisibility(e *svgElem) (bool, bool) {
	res, set := false, false
	if v := strings.ToLower(strings.TrimSpace(attrVal(e, "visibility"))); v == "visible" || v == "hidden" || v == "collapse" {
		res, set = v == "visible", true
	}
	if st := attrVal(e, "style"); st != "" {
		for _, part := range strings.Split(st, ";") {
			k, v, ok := strings.Cut(part, ":")
			if ok && strings.EqualFold(strings.TrimSpace(k), "visibility") {
				lv := strings.ToLower(strings.TrimSpace(v))
				if lv == "visible" || lv == "hidden" || lv == "collapse" {
					res, set = lv == "visible", true
				}
			}
		}
	}
	return res, set
}

// --- SVG Metrics, Lengths, Aspect Ratio, and Transform Parsing ---

func computeSVGRootMetrics(root *svgElem) (w, h float64, vb SVGBox, aspect SVGAspect) {
	vb, hasVB := parseSVGViewBox(attrVal(root, "viewBox"))
	w, wok := parseSVGAbsLength(attrVal(root, "width"))
	h, hok := parseSVGAbsLength(attrVal(root, "height"))
	switch {
	case wok && hok:
	case hasVB && wok:
		h = w * vb.H / vb.W
	case hasVB && hok:
		w = h * vb.W / vb.H
	case hasVB:
		w, h = vb.W, vb.H
	default:
		if !wok {
			w = 300
		}
		if !hok {
			h = 150
		}
	}
	if !hasVB {
		vb = SVGBox{0, 0, w, h}
	}
	return math.Max(w, 0), math.Max(h, 0), vb, ParseSVGAspect(attrVal(root, "preserveAspectRatio"))
}

// ParseSVGAspect parses an SVG preserveAspectRatio attribute value.
func ParseSVGAspect(v string) SVGAspect {
	a := SVGAspect{AX: 0.5, AY: 0.5}
	f := strings.Fields(v)
	if len(f) > 0 && f[0] == "defer" {
		f = f[1:]
	}
	if len(f) == 0 {
		return a
	}
	if f[0] == "none" {
		a.None = true
		return a
	}
	al := f[0]
	if len(al) != 8 || al[0] != 'x' || al[4] != 'Y' {
		return a
	}
	ax, okX := svgAlignPos(al[1:4])
	ay, okY := svgAlignPos(al[5:8])
	if !okX || !okY {
		return a
	}
	a.AX, a.AY = ax, ay
	a.Slice = len(f) > 1 && f[1] == "slice"
	return a
}

func svgAlignPos(tok string) (float64, bool) {
	switch tok {
	case "Min":
		return 0, true
	case "Mid":
		return 0.5, true
	case "Max":
		return 1, true
	default:
		return 0, false
	}
}

func parseSVGAbsLength(v string) (float64, bool) {
	if strings.HasSuffix(strings.TrimSpace(v), "%") {
		return 0, false
	}
	return parseSVGLength(v, 0)
}

func parseSVGLength(v string, base float64) (float64, bool) {
	p := svgScanner{s: strings.TrimSpace(v)}
	n, ok := p.number()
	if !ok {
		return 0, false
	}
	switch strings.ToLower(p.s[p.i:]) {
	case "", "px":
		return n, true
	case "%":
		return n * base / 100, true
	case "pt":
		return n * 4 / 3, true
	case "pc":
		return n * 16, true
	case "in":
		return n * 96, true
	case "cm":
		return n * 96 / 2.54, true
	case "mm":
		return n * 96 / 25.4, true
	case "q":
		return n * 96 / 101.6, true
	case "em", "rem":
		return n * 16, true
	case "ex":
		return n * 8, true
	}
	return 0, false
}

func parseSVGViewBox(v string) (SVGBox, bool) {
	nums := parseSVGNumbers(v)
	if len(nums) != 4 || nums[2] <= 0 || nums[3] <= 0 {
		return SVGBox{}, false
	}
	return SVGBox{nums[0], nums[1], nums[2], nums[3]}, true
}

func svgTranslate(x, y float64) SVGMatrix { return SVGMatrix{1, 0, 0, 1, x, y} }
func svgScale(x, y float64) SVGMatrix     { return SVGMatrix{x, 0, 0, y, 0, 0} }
func svgRotate(deg float64) SVGMatrix {
	s, c := math.Sincos(deg * math.Pi / 180)
	return SVGMatrix{c, s, -s, c, 0, 0}
}

func parseSVGTransform(s string) SVGMatrix {
	m := svgIdentity
	p := svgScanner{s: s}
	for {
		p.skipSep()
		if p.done() {
			return m
		}
		name := p.ident()
		p.skipSpace()
		if !p.eat('(') {
			return svgIdentity
		}
		var a [6]float64
		n := 0
		for {
			p.skipSep()
			if p.eat(')') {
				break
			}
			v, ok := p.number()
			if !ok || n == len(a) {
				return svgIdentity
			}
			a[n] = v
			n++
		}
		var t SVGMatrix
		switch {
		case name == "matrix" && n == 6:
			t = SVGMatrix(a)
		case name == "translate" && (n == 1 || n == 2):
			t = svgTranslate(a[0], a[1])
		case name == "scale" && n == 1:
			t = svgScale(a[0], a[0])
		case name == "scale" && n == 2:
			t = svgScale(a[0], a[1])
		case name == "rotate" && n == 1:
			t = svgRotate(a[0])
		case name == "rotate" && n == 3:
			t = svgTranslate(a[1], a[2]).Mul(svgRotate(a[0])).Mul(svgTranslate(-a[1], -a[2]))
		case name == "skewX" && n == 1:
			t = SVGMatrix{1, 0, math.Tan(a[0] * math.Pi / 180), 1, 0, 0}
		case name == "skewY" && n == 1:
			t = SVGMatrix{1, math.Tan(a[0] * math.Pi / 180), 0, 1, 0, 0}
		default:
			return svgIdentity
		}
		m = m.Mul(t)
	}
}

type svgScanner struct {
	s string
	i int
}

func (p *svgScanner) done() bool { return p.i >= len(p.s) }

func (p *svgScanner) eat(c byte) bool {
	if p.i < len(p.s) && p.s[p.i] == c {
		p.i++
		return true
	}
	return false
}

func isSVGSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func (p *svgScanner) skipSpace() {
	for p.i < len(p.s) && isSVGSpace(p.s[p.i]) {
		p.i++
	}
}

func (p *svgScanner) skipSep() {
	p.skipSpace()
	if p.eat(',') {
		p.skipSpace()
	}
}

func (p *svgScanner) ident() string {
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == '-' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80 {
			p.i++
			continue
		}
		break
	}
	return p.s[start:p.i]
}

func (p *svgScanner) number() (float64, bool) {
	s, start := p.s, p.i
	i := start
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0, false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if j < len(s) && s[j] >= '0' && s[j] <= '9' {
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			i = j
		}
	}
	v, err := strconv.ParseFloat(s[start:i], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	p.i = i
	return v, true
}

func parseSVGNumbers(s string) []float64 {
	var out []float64
	p := svgScanner{s: s}
	for {
		p.skipSep()
		v, ok := p.number()
		if !ok {
			return out
		}
		out = append(out, v)
	}
}

func formatSVGNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
