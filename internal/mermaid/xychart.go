package mermaid

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type xySeriesKind uint8

const (
	xyBar xySeriesKind = iota
	xyLine
)

type xySeries struct {
	kind   xySeriesKind
	label  string
	values []float64
}

type xyChartDoc struct {
	horizontal bool
	title      string
	xLabel     string
	xCats      []string
	xHasRange  bool
	xMin, xMax float64
	yLabel     string
	yHasRange  bool
	yMin, yMax float64
	series     []xySeries
}

var xyChartPalette = [][3]uint8{
	{64, 132, 232}, // Editorial Blue
	{36, 168, 136}, // Teal
	{228, 136, 48}, // Warm Amber
	{126, 98, 224}, // Indigo
	{216, 86, 132}, // Rose
	{88, 168, 72},  // Sage Green
}

func layoutXYChart(lines []string, fmTitle string, measure MeasureFunc) (Diagram, error) {
	doc, err := parseXYChart(lines, fmTitle)
	if err != nil {
		return Diagram{}, err
	}
	if doc.horizontal {
		return layoutXYChartHorizontal(doc, measure), nil
	}
	return layoutXYChartVertical(doc, measure), nil
}

func parseXYChart(lines []string, fmTitle string) (xyChartDoc, error) {
	var doc xyChartDoc
	doc.title = strings.TrimSpace(fmTitle)
	if len(lines) == 0 {
		return doc, errors.New("empty xychart")
	}
	headFields := strings.Fields(lines[0])
	for _, f := range headFields[1:] {
		if strings.EqualFold(f, "horizontal") {
			doc.horizontal = true
		}
	}

	for _, raw := range lines[1:] {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			continue
		}
		lower := strings.ToLower(ln)
		switch {
		case strings.HasPrefix(lower, "title ") || strings.HasPrefix(lower, "title\t"):
			doc.title = unquoteXYToken(strings.TrimSpace(ln[5:]))
		case strings.HasPrefix(lower, "x-axis"):
			rest := strings.TrimSpace(ln[len("x-axis"):])
			label, cats, minV, maxV, hasRange, ok := parseXYAxisSpec(rest)
			if ok {
				if label != "" {
					doc.xLabel = label
				}
				if len(cats) > 0 {
					doc.xCats = cats
				}
				if hasRange {
					doc.xHasRange = true
					doc.xMin, doc.xMax = minV, maxV
				}
			}
		case strings.HasPrefix(lower, "y-axis"):
			rest := strings.TrimSpace(ln[len("y-axis"):])
			label, _, minV, maxV, hasRange, ok := parseXYAxisSpec(rest)
			if ok {
				if label != "" {
					doc.yLabel = label
				}
				if hasRange {
					doc.yHasRange = true
					doc.yMin, doc.yMax = minV, maxV
				}
			}
		case strings.HasPrefix(lower, "bar ") || strings.HasPrefix(lower, "bar[") || strings.HasPrefix(lower, "bar\t"):
			if s, ok := parseXYSeries(xyBar, strings.TrimSpace(ln[3:])); ok {
				doc.series = append(doc.series, s)
			}
		case strings.HasPrefix(lower, "line ") || strings.HasPrefix(lower, "line[") || strings.HasPrefix(lower, "line\t"):
			if s, ok := parseXYSeries(xyLine, strings.TrimSpace(ln[4:])); ok {
				doc.series = append(doc.series, s)
			}
		}
	}

	maxN := len(doc.xCats)
	for _, s := range doc.series {
		maxN = max(maxN, len(s.values))
	}
	if len(doc.series) == 0 || maxN == 0 {
		return doc, errors.New("xychart has no data series")
	}
	if len(doc.xCats) == 0 {
		doc.xCats = make([]string, maxN)
		for i := range maxN {
			if doc.xHasRange && maxN > 1 {
				v := doc.xMin + (doc.xMax-doc.xMin)*float64(i)/float64(maxN-1)
				doc.xCats[i] = formatXYNumber(v)
			} else if doc.xHasRange {
				doc.xCats[i] = formatXYNumber(doc.xMin)
			} else {
				doc.xCats[i] = strconv.Itoa(i + 1)
			}
		}
	} else if len(doc.xCats) < maxN {
		for i := len(doc.xCats); i < maxN; i++ {
			doc.xCats = append(doc.xCats, strconv.Itoa(i+1))
		}
	}

	if !doc.yHasRange || doc.yMax <= doc.yMin {
		minVal, maxVal := math.Inf(1), math.Inf(-1)
		for _, s := range doc.series {
			for _, v := range s.values {
				minVal = math.Min(minVal, v)
				maxVal = math.Max(maxVal, v)
			}
		}
		if minVal >= 0 {
			minVal = 0
		}
		if maxVal <= minVal {
			maxVal = minVal + 10
		}
		doc.yMin, doc.yMax = niceAxisRange(minVal, maxVal)
	}
	return doc, nil
}

func parseXYAxisSpec(rest string) (label string, cats []string, minV, maxV float64, hasRange, ok bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", nil, 0, 0, false, false
	}
	// Optional leading quoted title before [...] or `min --> max`.
	if rest[0] == '"' || rest[0] == '\'' {
		q := rest[0]
		end := findXYClosingQuote(rest, 0, q)
		if end > 0 {
			label = unquoteXYToken(rest[:end+1])
			rest = strings.TrimSpace(rest[end+1:])
		}
	}
	if rest == "" {
		return label, nil, 0, 0, false, label != ""
	}
	if lb := strings.IndexByte(rest, '['); lb >= 0 {
		if rb := strings.LastIndexByte(rest, ']'); rb > lb {
			if label == "" {
				label = unquoteXYToken(strings.TrimSpace(rest[:lb]))
			}
			cats = parseXYBracketStrings(rest[lb+1 : rb])
			return label, cats, 0, 0, false, len(cats) > 0 || label != ""
		}
	}
	if arrow := strings.Index(rest, "-->"); arrow >= 0 {
		left := strings.TrimSpace(rest[:arrow])
		right := strings.TrimSpace(rest[arrow+3:])
		// Handle unquoted label preceding min value: e.g. `y-axis Score 0 --> 100`.
		leftFields := strings.Fields(left)
		if len(leftFields) > 1 {
			if label == "" {
				label = strings.Join(leftFields[:len(leftFields)-1], " ")
			}
			left = leftFields[len(leftFields)-1]
		}
		rightFields := strings.Fields(right)
		if len(rightFields) > 0 {
			right = rightFields[0]
		}
		v1, err1 := strconv.ParseFloat(left, 64)
		v2, err2 := strconv.ParseFloat(right, 64)
		if err1 == nil && err2 == nil {
			return label, nil, v1, v2, true, true
		}
	}
	if label == "" {
		label = unquoteXYToken(rest)
	}
	return label, nil, 0, 0, false, label != ""
}

func parseXYSeries(kind xySeriesKind, rest string) (xySeries, bool) {
	lb := strings.IndexByte(rest, '[')
	rb := strings.LastIndexByte(rest, ']')
	if lb < 0 || rb <= lb {
		return xySeries{}, false
	}
	label := unquoteXYToken(strings.TrimSpace(rest[:lb]))
	rawItems := splitXYComma(rest[lb+1 : rb])
	vals := make([]float64, 0, len(rawItems))
	for _, item := range rawItems {
		t := strings.TrimSpace(item)
		if t == "" {
			continue
		}
		v, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		vals = append(vals, v)
	}
	if len(vals) == 0 {
		return xySeries{}, false
	}
	return xySeries{kind: kind, label: label, values: vals}, true
}

func parseXYBracketStrings(inner string) []string {
	parts := splitXYComma(inner)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := unquoteXYToken(strings.TrimSpace(p))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitXYComma(s string) []string {
	var out []string
	start := 0
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			continue
		}
		if c == ',' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

func findXYClosingQuote(s string, open int, q byte) int {
	for i := open + 1; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == q {
			return i
		}
	}
	return -1
}

func unquoteXYToken(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = s[1 : len(s)-1]
	}
	return strings.TrimSpace(s)
}

func niceAxisRange(minV, maxV float64) (float64, float64) {
	span := maxV - minV
	if span <= 0 {
		return minV, minV + 10
	}
	step := niceTickStep(span / 4)
	lo := math.Floor(minV/step) * step
	hi := math.Ceil(maxV/step) * step
	if hi <= lo {
		hi = lo + step
	}
	return lo, hi
}

func niceTickStep(raw float64) float64 {
	if raw <= 0 {
		return 1
	}
	exp := math.Floor(math.Log10(raw))
	base := math.Pow(10, exp)
	frac := raw / base
	switch {
	case frac <= 1:
		return base
	case frac <= 2:
		return 2 * base
	case frac <= 2.5:
		return 2.5 * base
	case frac <= 5:
		return 5 * base
	default:
		return 10 * base
	}
}

func xyTicks(minV, maxV float64, desired int) []float64 {
	span := maxV - minV
	if span <= 0 {
		return []float64{minV}
	}
	step := niceTickStep(span / float64(max(2, desired)))
	var ticks []float64
	start := math.Ceil((minV-step*1e-6)/step) * step
	for v := start; v <= maxV+step*1e-6 && len(ticks) < 12; v += step {
		if math.Abs(v) < step*1e-6 {
			v = 0
		}
		ticks = append(ticks, v)
	}
	if len(ticks) == 0 {
		ticks = []float64{minV, maxV}
	}
	return ticks
}

func formatXYNumber(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func layoutXYChartVertical(doc xyChartDoc, measure MeasureFunc) Diagram {
	const (
		padX        = float32(24)
		padTop      = float32(18)
		padBottom   = float32(18)
		titleSize   = float32(14.5)
		axisLblSize = float32(11.5)
		tickSize    = float32(11)
		catSize     = float32(12)
		valSize     = float32(11)
		plotH       = float32(230)
	)

	nCats := len(doc.xCats)
	barSeries := 0
	for _, s := range doc.series {
		if s.kind == xyBar {
			barSeries++
		}
	}

	ticks := xyTicks(doc.yMin, doc.yMax, 4)
	maxTickW := float32(28)
	tickLabels := make([]string, len(ticks))
	for i, tv := range ticks {
		lbl := formatXYNumber(tv)
		tickLabels[i] = lbl
		w, _ := measure(lbl, tickSize, false)
		maxTickW = max(maxTickW, w)
	}

	maxCatW := float32(56)
	catH := float32(18)
	for _, cat := range doc.xCats {
		w, h := measure(cat, catSize, false)
		maxCatW = max(maxCatW, w)
		catH = max(catH, h)
	}

	slotW := max(float32(72), maxCatW+22)
	if barSeries > 1 {
		slotW = max(slotW, float32(barSeries)*26+24)
	}
	plotW := max(float32(360), float32(nCats)*slotW)
	if plotW > 680 && float32(nCats)*max(float32(56), maxCatW+14) < plotW {
		slotW = max(float32(56), maxCatW+14)
		plotW = max(float32(360), float32(nCats)*slotW)
	} else {
		slotW = plotW / float32(nCats)
	}

	plotX := padX + maxTickW + 14
	curY := padTop

	var diag Diagram
	diag.Kind = "xychart"

	totalW := plotX + plotW + padX
	if doc.title != "" {
		tw, th := measure(doc.title, titleSize, true)
		totalW = max(totalW, tw+2*padX)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  doc.title,
			X:     (totalW - tw) / 2,
			Y:     curY,
			W:     tw + 4,
			H:     th,
			Size:  titleSize,
			Bold:  true,
			Align: 0,
			Role:  RoleNode,
		})
		curY += th + 14
	}
	if doc.yLabel != "" {
		yw, yh := measure(doc.yLabel, axisLblSize, false)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  doc.yLabel,
			X:     padX,
			Y:     curY,
			W:     yw + 4,
			H:     yh,
			Size:  axisLblSize,
			Align: -1,
			Role:  RoleSubgraph,
		})
		curY += yh + 8
	}

	// Reserve headroom above the top bar for value labels.
	plotY := curY + 14
	ySpan := doc.yMax - doc.yMin
	if ySpan <= 0 {
		ySpan = 1
	}
	valToY := func(v float64) float32 {
		frac := (v - doc.yMin) / ySpan
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		return plotY + plotH*(1-float32(frac))
	}
	baseVal := math.Max(doc.yMin, math.Min(doc.yMax, 0))
	baseY := valToY(baseVal)

	// Horizontal gridlines & Y ticks.
	for i, tv := range ticks {
		ty := valToY(tv)
		style := EdgeDashed
		role := RoleFragment
		if math.Abs(tv-doc.yMin) < 1e-6 {
			style = EdgeSolid
			role = RoleEdge
		}
		diag.Paths = append(diag.Paths, PathOp{
			Points: [][2]float32{{plotX, ty}, {plotX + plotW, ty}},
			Style:  style,
			Role:   role,
		})
		_, th := measure(tickLabels[i], tickSize, false)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  tickLabels[i],
			X:     padX,
			Y:     ty - th/2,
			W:     maxTickW + 2,
			H:     th,
			Size:  tickSize,
			Align: 1,
			Role:  RoleSubgraph,
		})
	}
	// Y-axis spine + X-axis spine.
	diag.Paths = append(diag.Paths,
		PathOp{Points: [][2]float32{{plotX, plotY}, {plotX, plotY + plotH}}, Style: EdgeSolid, Role: RoleEdge},
		PathOp{Points: [][2]float32{{plotX, plotY + plotH}, {plotX + plotW, plotY + plotH}}, Style: EdgeSolid, Role: RoleEdge},
	)

	// Bars.
	barGroupW := min(slotW*0.62, float32(max(1, barSeries))*48)
	barIdx := 0
	for si, s := range doc.series {
		if s.kind != xyBar {
			continue
		}
		col := xyChartPalette[si%len(xyChartPalette)]
		fill := [4]uint8{col[0], col[1], col[2], 235}
		singleBarW := barGroupW / float32(max(1, barSeries))
		if barSeries > 1 {
			singleBarW = max(12, singleBarW-3)
		}
		for ci, v := range s.values {
			if ci >= nCats {
				break
			}
			cx := plotX + (float32(ci)+0.5)*slotW
			bx := cx - barGroupW/2 + float32(barIdx)*(barGroupW/float32(max(1, barSeries)))
			if barSeries > 1 {
				bx += 1.5
			}
			vy := valToY(v)
			top := min(vy, baseY)
			h := max(2, float32(math.Abs(float64(baseY-vy))))
			diag.Shapes = append(diag.Shapes, ShapeOp{
				Kind:   ShapeRect,
				Role:   RoleActor,
				X:      bx,
				Y:      top,
				W:      singleBarW,
				H:      h,
				Radius: min(4, singleBarW/4),
				Fill:   fill,
			})
			// Value label above bar when unambiguous (single bar series or sparse bars).
			if barSeries == 1 || singleBarW >= 28 {
				vl := formatXYNumber(v)
				vw, vh := measure(vl, valSize, false)
				ly := top - vh - 4
				if v < baseVal {
					ly = top + h + 3
				}
				diag.Labels = append(diag.Labels, LabelOp{
					Text:  vl,
					X:     bx + (singleBarW-vw)/2,
					Y:     ly,
					W:     vw + 4,
					H:     vh,
					Size:  valSize,
					Align: 0,
					Role:  RoleSubgraph,
				})
			}
		}
		barIdx++
	}

	// Line series (drawn over bars).
	for si, s := range doc.series {
		if s.kind != xyLine {
			continue
		}
		col := xyChartPalette[si%len(xyChartPalette)]
		fill := [4]uint8{col[0], col[1], col[2], 245}
		pts := make([][2]float32, 0, len(s.values))
		for ci, v := range s.values {
			if ci >= nCats {
				break
			}
			cx := plotX + (float32(ci)+0.5)*slotW
			cy := valToY(v)
			pts = append(pts, [2]float32{cx, cy})
			diag.Shapes = append(diag.Shapes, ShapeOp{
				Kind: ShapeCircle,
				Role: RoleActor,
				X:    cx - 3.5,
				Y:    cy - 3.5,
				W:    7,
				H:    7,
				Fill: fill,
			})
		}
		if len(pts) >= 2 {
			diag.Paths = append(diag.Paths, PathOp{
				Points: pts,
				Smooth: false,
				Style:  EdgeThick,
				Role:   RoleEdge,
			})
		}
	}

	// X category labels.
	catY := plotY + plotH + 10
	for ci, cat := range doc.xCats {
		cx := plotX + (float32(ci)+0.5)*slotW
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  cat,
			X:     cx - slotW/2 + 2,
			Y:     catY,
			W:     max(12, slotW-4),
			H:     catH,
			Size:  catSize,
			Align: 0,
			Role:  RoleNode,
		})
	}
	bottomY := catY + catH
	if doc.xLabel != "" {
		xw, xh := measure(doc.xLabel, axisLblSize, false)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  doc.xLabel,
			X:     plotX + (plotW-xw)/2,
			Y:     bottomY + 6,
			W:     xw + 4,
			H:     xh,
			Size:  axisLblSize,
			Align: 0,
			Role:  RoleSubgraph,
		})
		bottomY += 6 + xh
	}

	diag.W = totalW
	diag.H = bottomY + padBottom
	return diag
}

func layoutXYChartHorizontal(doc xyChartDoc, measure MeasureFunc) Diagram {
	const (
		padX        = float32(24)
		padTop      = float32(18)
		padBottom   = float32(18)
		titleSize   = float32(14.5)
		axisLblSize = float32(11.5)
		tickSize    = float32(11)
		catSize     = float32(12)
		valSize     = float32(11)
		plotW       = float32(420)
	)

	nCats := len(doc.xCats)
	barSeries := 0
	for _, s := range doc.series {
		if s.kind == xyBar {
			barSeries++
		}
	}

	maxCatW := float32(56)
	catH := float32(18)
	for _, cat := range doc.xCats {
		w, h := measure(cat, catSize, false)
		maxCatW = max(maxCatW, w)
		catH = max(catH, h)
	}
	rowH := max(float32(34), catH+14)
	if barSeries > 1 {
		rowH = max(rowH, float32(barSeries)*20+12)
	}
	plotH := float32(nCats) * rowH
	plotX := padX + maxCatW + 14

	var diag Diagram
	diag.Kind = "xychart"
	curY := padTop
	totalW := plotX + plotW + 46 + padX

	if doc.title != "" {
		tw, th := measure(doc.title, titleSize, true)
		totalW = max(totalW, tw+2*padX)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  doc.title,
			X:     (totalW - tw) / 2,
			Y:     curY,
			W:     tw + 4,
			H:     th,
			Size:  titleSize,
			Bold:  true,
			Align: 0,
			Role:  RoleNode,
		})
		curY += th + 14
	}
	plotY := curY
	ySpan := doc.yMax - doc.yMin
	if ySpan <= 0 {
		ySpan = 1
	}
	valToX := func(v float64) float32 {
		frac := (v - doc.yMin) / ySpan
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		return plotX + plotW*float32(frac)
	}
	baseX := valToX(math.Max(doc.yMin, math.Min(doc.yMax, 0)))

	ticks := xyTicks(doc.yMin, doc.yMax, 4)
	tickH := float32(16)
	for _, tv := range ticks {
		tx := valToX(tv)
		style := EdgeDashed
		role := RoleFragment
		if math.Abs(tv-doc.yMin) < 1e-6 {
			style = EdgeSolid
			role = RoleEdge
		}
		diag.Paths = append(diag.Paths, PathOp{
			Points: [][2]float32{{tx, plotY}, {tx, plotY + plotH}},
			Style:  style,
			Role:   role,
		})
		lbl := formatXYNumber(tv)
		lw, lh := measure(lbl, tickSize, false)
		tickH = max(tickH, lh)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  lbl,
			X:     tx - lw/2 - 2,
			Y:     plotY + plotH + 8,
			W:     lw + 4,
			H:     lh,
			Size:  tickSize,
			Align: 0,
			Role:  RoleSubgraph,
		})
	}
	diag.Paths = append(diag.Paths,
		PathOp{Points: [][2]float32{{plotX, plotY}, {plotX, plotY + plotH}}, Style: EdgeSolid, Role: RoleEdge},
		PathOp{Points: [][2]float32{{plotX, plotY + plotH}, {plotX + plotW, plotY + plotH}}, Style: EdgeSolid, Role: RoleEdge},
	)

	barGroupH := min(rowH*0.64, float32(max(1, barSeries))*24)
	barIdx := 0
	for si, s := range doc.series {
		if s.kind != xyBar {
			continue
		}
		col := xyChartPalette[si%len(xyChartPalette)]
		fill := [4]uint8{col[0], col[1], col[2], 235}
		singleH := barGroupH / float32(max(1, barSeries))
		for ci, v := range s.values {
			if ci >= nCats {
				break
			}
			cy := plotY + (float32(ci)+0.5)*rowH
			by := cy - barGroupH/2 + float32(barIdx)*singleH
			vx := valToX(v)
			left := min(vx, baseX)
			bw := max(2, float32(math.Abs(float64(vx-baseX))))
			diag.Shapes = append(diag.Shapes, ShapeOp{
				Kind:   ShapeRect,
				Role:   RoleActor,
				X:      left,
				Y:      by,
				W:      bw,
				H:      max(8, singleH-2),
				Radius: 3,
				Fill:   fill,
			})
			vl := formatXYNumber(v)
			vw, vh := measure(vl, valSize, false)
			diag.Labels = append(diag.Labels, LabelOp{
				Text:  vl,
				X:     left + bw + 6,
				Y:     by + (singleH-vh)/2,
				W:     vw + 4,
				H:     vh,
				Size:  valSize,
				Align: -1,
				Role:  RoleSubgraph,
			})
		}
		barIdx++
	}

	for ci, cat := range doc.xCats {
		cy := plotY + (float32(ci)+0.5)*rowH
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  cat,
			X:     padX,
			Y:     cy - catH/2,
			W:     maxCatW + 2,
			H:     catH,
			Size:  catSize,
			Align: 1,
			Role:  RoleNode,
		})
	}

	bottomY := plotY + plotH + 8 + tickH
	if doc.yLabel != "" {
		yw, yh := measure(doc.yLabel, axisLblSize, false)
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  doc.yLabel,
			X:     plotX + (plotW-yw)/2,
			Y:     bottomY + 6,
			W:     yw + 4,
			H:     yh,
			Size:  axisLblSize,
			Align: 0,
			Role:  RoleSubgraph,
		})
		bottomY += 6 + yh
	}
	diag.W = totalW
	diag.H = bottomY + padBottom
	return diag
}

// Keep fmt referenced if needed for future diagnostics.
var _ = fmt.Sprintf
