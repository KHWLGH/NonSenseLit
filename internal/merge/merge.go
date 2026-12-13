// Package merge provides pure-Go line-level diff and three-way merge (diff3)
// for reconciling concurrent local and external Markdown edits without any UI
// dependency.
package merge

import "strings"

// Choice selects how a conflicted chunk is resolved.
type Choice int

const (
	ChoiceUnresolved Choice = iota
	ChoiceOurs
	ChoiceTheirs
	ChoiceBothOursFirst
	ChoiceBothTheirsFirst
)

// ChunkKind classifies one contiguous region in a three-way merge result.
type ChunkKind int

const (
	ChunkEqual ChunkKind = iota
	ChunkOurs
	ChunkTheirs
	ChunkConflict
)

// Chunk represents one contiguous region of the three-way merge.
// Lines retain their trailing "\n" (except possibly the final line of a file
// lacking a trailing newline) so joining lines reconstructs text losslessly.
type Chunk struct {
	Kind   ChunkKind
	Base   []string
	Ours   []string
	Theirs []string
	Choice Choice
}

// Result holds the complete chunk sequence produced by ThreeWay.
type Result struct {
	Chunks        []Chunk
	HasConflicts  bool
	ConflictCount int
	ChangedCount  int
}

// ThreeWay computes a line-level diff3 merge of ours and theirs against their
// common ancestor base. Line endings are normalized to LF ("\n") during diffing
// so CRLF vs LF differences never cause false full-file conflicts.
func ThreeWay(base, ours, theirs string) *Result {
	bNorm := normalizeLF(base)
	oNorm := normalizeLF(ours)
	tNorm := normalizeLF(theirs)

	bLines := splitLinesExact(bNorm)
	oLines := splitLinesExact(oNorm)
	tLines := splitLinesExact(tNorm)

	// Fast paths for identical sides.
	if oNorm == tNorm {
		if oNorm == bNorm {
			return makeSingleChunkResult(ChunkEqual, bLines, oLines, tLines)
		}
		return makeSingleChunkResult(ChunkOurs, bLines, oLines, tLines)
	}
	if oNorm == bNorm {
		return makeSingleChunkResult(ChunkTheirs, bLines, oLines, tLines)
	}
	if tNorm == bNorm {
		return makeSingleChunkResult(ChunkOurs, bLines, oLines, tLines)
	}

	oursSpans := diffSpans(bLines, oLines)
	theirsSpans := diffSpans(bLines, tLines)

	res := &Result{}
	basePos := 0
	oi, ti := 0, 0

	emitEqual := func(lo, hi int) {
		if hi <= lo {
			return
		}
		seg := cloneLines(bLines[lo:hi])
		res.Chunks = append(res.Chunks, Chunk{
			Kind:   ChunkEqual,
			Base:   seg,
			Ours:   seg,
			Theirs: seg,
		})
	}

	for oi < len(oursSpans) || ti < len(theirsSpans) {
		hasO := oi < len(oursSpans)
		hasT := ti < len(theirsSpans)

		if hasO && (!hasT || oursSpans[oi].baseEnd < theirsSpans[ti].baseStart) {
			o := oursSpans[oi]
			emitEqual(basePos, o.baseStart)
			res.Chunks = append(res.Chunks, Chunk{
				Kind:   ChunkOurs,
				Base:   cloneLines(bLines[o.baseStart:o.baseEnd]),
				Ours:   cloneLines(oLines[o.newStart:o.newEnd]),
				Theirs: cloneLines(bLines[o.baseStart:o.baseEnd]),
			})
			res.ChangedCount++
			basePos = o.baseEnd
			oi++
			continue
		}

		if hasT && (!hasO || theirsSpans[ti].baseEnd < oursSpans[oi].baseStart) {
			t := theirsSpans[ti]
			emitEqual(basePos, t.baseStart)
			res.Chunks = append(res.Chunks, Chunk{
				Kind:   ChunkTheirs,
				Base:   cloneLines(bLines[t.baseStart:t.baseEnd]),
				Ours:   cloneLines(bLines[t.baseStart:t.baseEnd]),
				Theirs: cloneLines(tLines[t.newStart:t.newEnd]),
			})
			res.ChangedCount++
			basePos = t.baseEnd
			ti++
			continue
		}

		// Overlapping or touching spans: expand into a single minimal conflict cluster.
		bStart := min(oursSpans[oi].baseStart, theirsSpans[ti].baseStart)
		bEnd := max(oursSpans[oi].baseEnd, theirsSpans[ti].baseEnd)
		oEnd, tEnd := oi+1, ti+1
		for {
			grew := false
			for oEnd < len(oursSpans) && oursSpans[oEnd].baseStart <= bEnd {
				if oursSpans[oEnd].baseEnd > bEnd {
					bEnd = oursSpans[oEnd].baseEnd
				}
				oEnd++
				grew = true
			}
			for tEnd < len(theirsSpans) && theirsSpans[tEnd].baseStart <= bEnd {
				if theirsSpans[tEnd].baseEnd > bEnd {
					bEnd = theirsSpans[tEnd].baseEnd
				}
				tEnd++
				grew = true
			}
			if !grew {
				break
			}
		}

		emitEqual(basePos, bStart)

		bSeg := cloneLines(bLines[bStart:bEnd])
		oSeg := reconstructSide(bLines, oLines, oursSpans[oi:oEnd], bStart, bEnd)
		tSeg := reconstructSide(bLines, tLines, theirsSpans[ti:tEnd], bStart, bEnd)

		switch {
		case linesEqual(oSeg, tSeg):
			// Identical edit on both sides -> clean deduplication (no conflict).
			res.Chunks = append(res.Chunks, Chunk{
				Kind:   ChunkOurs,
				Base:   bSeg,
				Ours:   oSeg,
				Theirs: tSeg,
			})
			res.ChangedCount++
		case linesEqual(oSeg, bSeg):
			res.Chunks = append(res.Chunks, Chunk{
				Kind:   ChunkTheirs,
				Base:   bSeg,
				Ours:   oSeg,
				Theirs: tSeg,
			})
			res.ChangedCount++
		case linesEqual(tSeg, bSeg):
			res.Chunks = append(res.Chunks, Chunk{
				Kind:   ChunkOurs,
				Base:   bSeg,
				Ours:   oSeg,
				Theirs: tSeg,
			})
			res.ChangedCount++
		default:
			res.Chunks = append(res.Chunks, Chunk{
				Kind:   ChunkConflict,
				Base:   bSeg,
				Ours:   oSeg,
				Theirs: tSeg,
				Choice: ChoiceUnresolved,
			})
			res.HasConflicts = true
			res.ConflictCount++
			res.ChangedCount++
		}

		basePos = bEnd
		oi = oEnd
		ti = tEnd
	}

	emitEqual(basePos, len(bLines))
	return res
}

func makeSingleChunkResult(kind ChunkKind, bLines, oLines, tLines []string) *Result {
	res := &Result{}
	if len(bLines) == 0 && len(oLines) == 0 && len(tLines) == 0 {
		return res
	}
	res.Chunks = []Chunk{{
		Kind:   kind,
		Base:   cloneLines(bLines),
		Ours:   cloneLines(oLines),
		Theirs: cloneLines(tLines),
	}}
	if kind != ChunkEqual {
		res.ChangedCount = 1
	}
	return res
}

// Resolve sets the resolution choice for chunk idx if it is a conflict chunk.
func (r *Result) Resolve(idx int, choice Choice) {
	if r == nil || idx < 0 || idx >= len(r.Chunks) {
		return
	}
	if r.Chunks[idx].Kind != ChunkConflict {
		return
	}
	r.Chunks[idx].Choice = choice
}

// ResolveAll sets the same choice on every conflict chunk.
func (r *Result) ResolveAll(choice Choice) {
	if r == nil {
		return
	}
	for i := range r.Chunks {
		if r.Chunks[i].Kind == ChunkConflict {
			r.Chunks[i].Choice = choice
		}
	}
}

// UnresolvedCount returns how many conflict chunks still lack a chosen resolution.
func (r *Result) UnresolvedCount() int {
	if r == nil {
		return 0
	}
	n := 0
	for _, ch := range r.Chunks {
		if ch.Kind == ChunkConflict && ch.Choice == ChoiceUnresolved {
			n++
		}
	}
	return n
}

// MergedText returns the assembled LF-normalized text and true when there are
// no unresolved conflicts.
func (r *Result) MergedText() (string, bool) {
	if r == nil {
		return "", true
	}
	if r.UnresolvedCount() > 0 {
		return "", false
	}
	return r.Assemble(), true
}

// Assemble joins all chunks into the final LF-normalized text. Any unresolved
// conflict falls back to Ours so output never contains raw conflict markers.
func (r *Result) Assemble() string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	writeLines := func(lines []string) {
		for _, ln := range lines {
			b.WriteString(ln)
		}
	}
	writeJoined := func(first, second []string) {
		writeLines(first)
		if len(first) > 0 && len(second) > 0 && !strings.HasSuffix(first[len(first)-1], "\n") {
			b.WriteByte('\n')
		}
		writeLines(second)
	}
	for _, ch := range r.Chunks {
		switch ch.Kind {
		case ChunkEqual:
			writeLines(ch.Base)
		case ChunkOurs:
			writeLines(ch.Ours)
		case ChunkTheirs:
			writeLines(ch.Theirs)
		case ChunkConflict:
			switch ch.Choice {
			case ChoiceTheirs:
				writeLines(ch.Theirs)
			case ChoiceBothOursFirst:
				writeJoined(ch.Ours, ch.Theirs)
			case ChoiceBothTheirsFirst:
				writeJoined(ch.Theirs, ch.Ours)
			default:
				writeLines(ch.Ours)
			}
		}
	}
	return b.String()
}

// FormatDisplayLine strips a single trailing "\n" for UI rendering.
func FormatDisplayLine(line string) string {
	return strings.TrimSuffix(line, "\n")
}

// NormalizeLF converts CRLF and bare CR line endings to LF.
func NormalizeLF(s string) string {
	return normalizeLF(s)
}

func normalizeLF(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func splitLinesExact(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func cloneLines(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func linesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type editSpan struct {
	baseStart, baseEnd int
	newStart, newEnd   int
}

func reconstructSide(base, side []string, spans []editSpan, bStart, bEnd int) []string {
	var out []string
	pos := bStart
	for _, sp := range spans {
		if sp.baseStart > pos {
			out = append(out, base[pos:sp.baseStart]...)
		}
		out = append(out, side[sp.newStart:sp.newEnd]...)
		pos = sp.baseEnd
	}
	if pos < bEnd {
		out = append(out, base[pos:bEnd]...)
	}
	return out
}

// diffSpans computes minimal non-overlapping change spans from a to b using
// prefix/suffix trimming plus Myers O((N+M)D) diff (capped for bounded memory).
func diffSpans(a, b []string) []editSpan {
	prefix := 0
	minLen := min(len(a), len(b))
	for prefix < minLen && a[prefix] == b[prefix] {
		prefix++
	}
	aEnd, bEnd := len(a), len(b)
	for aEnd > prefix && bEnd > prefix && a[aEnd-1] == b[bEnd-1] {
		aEnd--
		bEnd--
	}

	aMid := a[prefix:aEnd]
	bMid := b[prefix:bEnd]
	n, m := len(aMid), len(bMid)
	if n == 0 && m == 0 {
		return nil
	}
	if n == 0 || m == 0 {
		return []editSpan{{
			baseStart: prefix,
			baseEnd:   prefix + n,
			newStart:  prefix,
			newEnd:    prefix + m,
		}}
	}

	const maxD = 2048
	limit := min(n+m, maxD)
	offset := limit
	v := make([]int, 2*limit+1)
	trace := make([][]int, 0, min(limit+1, 256))

	foundD := -1
	for d := 0; d <= limit; d++ {
		snap := make([]int, 2*d+1)
		copy(snap, v[offset-d:offset+d+1])
		trace = append(trace, snap)

		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1] // downward (insert from b)
			} else {
				x = v[offset+k-1] + 1 // rightward (delete from a)
			}
			y := x - k
			for x < n && y < m && aMid[x] == bMid[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				foundD = d
				break
			}
		}
		if foundD >= 0 {
			break
		}
	}

	if foundD < 0 {
		// Pathological divergence exceeding maxD: safe single replacement span.
		return []editSpan{{
			baseStart: prefix,
			baseEnd:   prefix + n,
			newStart:  prefix,
			newEnd:    prefix + m,
		}}
	}

	// Backtrack to collect equal diagonals (in reverse order).
	type diag struct {
		x, y, length int
	}
	var eqs []diag
	x, y := n, m
	for d := foundD; d > 0; d-- {
		snap := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && snap[(k-1)+d] < snap[(k+1)+d]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := snap[prevK+d]
		prevY := prevX - prevK

		snakeX, snakeY := prevX, prevY
		if prevK == k+1 {
			snakeY++
		} else {
			snakeX++
		}
		if x > snakeX {
			eqs = append(eqs, diag{x: snakeX, y: snakeY, length: x - snakeX})
		}
		x, y = prevX, prevY
	}
	if x > 0 {
		eqs = append(eqs, diag{x: 0, y: 0, length: x})
	}

	// Reverse equal diagonals and emit change spans between them.
	var spans []editSpan
	curX, curY := 0, 0
	for i := len(eqs) - 1; i >= 0; i-- {
		eq := eqs[i]
		if eq.x > curX || eq.y > curY {
			spans = append(spans, editSpan{
				baseStart: prefix + curX,
				baseEnd:   prefix + eq.x,
				newStart:  prefix + curY,
				newEnd:    prefix + eq.y,
			})
		}
		curX = eq.x + eq.length
		curY = eq.y + eq.length
	}
	if curX < n || curY < m {
		spans = append(spans, editSpan{
			baseStart: prefix + curX,
			baseEnd:   prefix + n,
			newStart:  prefix + curY,
			newEnd:    prefix + m,
		})
	}
	return spans
}
