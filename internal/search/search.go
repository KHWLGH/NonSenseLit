// Package search indexes Markdown documents in a project folder (or explicit
// file set) for fast full-text search and project-wide find & replace.
//
// An Index is an immutable snapshot of documents' searchable text; Refresh and
// RefreshToCache build the next snapshot incrementally, re-reading only files
// whose size or modification time changed, so indexing can run in the
// background while the UI queries the previous snapshot.
package search

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/KHWLGH/NonSenseLit/internal/vault"
)

// Root is a project folder (or explicit file collection) to index.
// Space is an optional namespace key and may be "" for single-project indexing.
type Root struct {
	Space string // optional namespace identifier ("" for single-project mode)
	Path  string // project folder path
	// Files, when non-nil, limits indexing to an explicit collection.
	Files vault.Files
}

// Extract turns a Markdown file's raw content into the plain text searched,
// blocks separated by newlines. When nil is passed to Refresh*, raw file
// content is indexed directly.
type Extract func(name, content string) (Extracted, error)

// ExtractFile optionally extracts searchable text directly from an on-disk file
// path without reading the entire file into a Go string first. Returning
// handled=false falls back to reading content via vault.Read and calling Extract.
type ExtractFile func(name, fullPath string, size int64) (ex Extracted, handled bool, err error)

// Extracted is what the index retains for a document.
type Extracted struct {
	Text string
}

type key struct{ space, path string }

type liveEntry struct {
	text string
}

type entry struct {
	file       string
	text       string
	diskBacked bool // when true, text lives at (textOff, textLen) in Index.cachePath
	textOff    int64
	textLen    uint32
	size       int64
	mod        time.Time
	space      string
	path       string
}

// Index is an immutable snapshot of indexed document text. The zero value is empty.
type Index struct {
	entries   map[key]*entry
	order     []key             // roots in the order given, then by path
	overlay   map[key]liveEntry // optional live text overrides sharing immutable entries
	extra     []key             // live keys not present in entries
	cachePath string            // disk cache file backing entries with diskBacked==true
	cacheGen  uint64            // header generation matching cachePath
	totalText int64             // total plain-text bytes across entries
}

type rootDoc struct {
	k        key
	root     string
	rel      string
	fullFile string
	size     int64
	mod      time.Time
}

func (d rootDoc) entryMetadata(ex Extracted) *entry {
	return &entry{
		file:    d.fullFile,
		textLen: uint32(len(ex.Text)),
		size:    d.size,
		mod:     d.mod,
		space:   d.k.space,
		path:    d.k.path,
	}
}

func collectRootDocs(roots []Root) []rootDoc {
	var out []rootDoc
	for _, r := range roots {
		var docs []vault.DocStat
		if r.Files != nil {
			for _, d := range r.Files.List() {
				full, err := r.Files.Resolve(d.Path)
				if err != nil {
					continue
				}
				info, err := os.Stat(full)
				if err != nil {
					continue
				}
				docs = append(docs, vault.DocStat{Doc: d, Size: info.Size(), Modified: info.ModTime()})
			}
		} else {
			docs, _ = vault.ListStat(r.Path)
		}
		for _, d := range docs {
			root, rel := r.Path, d.Path
			if r.Files != nil {
				full, err := r.Files.Resolve(rel)
				if err != nil {
					continue
				}
				root, rel = filepath.Dir(full), filepath.Base(full)
			}
			out = append(out, rootDoc{
				k:        key{r.Space, d.Path},
				root:     root,
				rel:      rel,
				fullFile: filepath.Join(root, filepath.FromSlash(rel)),
				size:     d.Size,
				mod:      d.Modified,
			})
		}
	}
	return out
}

const maxIndexedDocBytes = 32 << 20

func extractDoc(d rootDoc, extract Extract, extractFile ExtractFile) (ex Extracted, ok bool) {
	if d.size > maxIndexedDocBytes {
		return Extracted{}, true
	}
	if extractFile != nil {
		ex, handled, fErr := extractFile(d.k.path, d.fullFile, d.size)
		if handled {
			if fErr != nil {
				return Extracted{}, false
			}
			return ex, true
		}
	}
	content, err := vault.Read(d.root, d.rel)
	if err != nil {
		return Extracted{}, false
	}
	if extract == nil {
		return Extracted{Text: content}, true
	}
	ex, err = extract(d.k.path, content)
	if err != nil {
		return Extracted{}, false
	}
	return ex, true
}

func docsMatchPrev(prev *Index, docs []rootDoc) bool {
	if prev == nil || len(prev.order) != len(docs) {
		return false
	}
	for i, d := range docs {
		if prev.order[i] != d.k {
			return false
		}
		e, ok := prev.entries[d.k]
		if !ok || e == nil || e.file != d.fullFile || e.size != d.size || !e.mod.Equal(d.mod) {
			return false
		}
	}
	return true
}

// Refresh reads the roots' documents into a new Index, reusing what prev
// holds for files whose size and modification time are unchanged. Unreadable
// roots or files are skipped gracefully.
func Refresh(prev *Index, roots []Root, extract Extract) *Index {
	ix, _ := RefreshChanged(prev, roots, extract)
	return ix
}

// RefreshChanged behaves like Refresh and additionally reports whether the
// resulting snapshot differs from prev (new/modified entries or changed order),
// allowing callers to skip unnecessary disk cache writes when nothing changed.
func RefreshChanged(prev *Index, roots []Root, extract Extract) (*Index, bool) {
	return RefreshChangedWithFile(prev, roots, extract, nil)
}

// RefreshChangedWithFile behaves like RefreshChanged, consulting extractFile
// first when non-nil so large files can be indexed directly from disk without
// allocating intermediate whole-file strings.
func RefreshChangedWithFile(prev *Index, roots []Root, extract Extract, extractFile ExtractFile) (*Index, bool) {
	docs := collectRootDocs(roots)
	if docsMatchPrev(prev, docs) {
		return prev, false
	}
	next := &Index{
		entries: make(map[key]*entry, len(docs)),
		order:   make([]key, 0, len(docs)),
	}
	var prevReader *cacheReader
	if prev != nil && prev.cachePath != "" {
		if cr := openCacheReader(prev.cachePath, prev.cacheGen); cr != nil {
			prevReader = cr
			next.cachePath = prev.cachePath
			next.cacheGen = prev.cacheGen
		}
	}
	defer prevReader.close()

	changed := false
	for _, d := range docs {
		if prev != nil {
			if e, ok := prev.entries[d.k]; ok && e != nil && e.file == d.fullFile && e.size == d.size && e.mod.Equal(d.mod) && (!e.diskBacked || prevReader != nil) {
				next.entries[d.k] = e
				next.order = append(next.order, d.k)
				if e.diskBacked {
					next.totalText += int64(e.textLen)
				} else {
					next.totalText += int64(len(e.text))
				}
				continue
			}
		}
		ex, ok := extractDoc(d, extract, extractFile)
		if !ok {
			continue
		}
		changed = true
		e := d.entryMetadata(ex)
		e.text = strings.Clone(ex.Text)
		next.entries[d.k] = e
		next.order = append(next.order, d.k)
		next.totalText += int64(len(ex.Text))
	}
	if !changed && (prev == nil || !slices.Equal(prev.order, next.order)) {
		changed = true
	}
	return next, changed
}

// RefreshToCache refreshes roots incrementally while streaming extracted text
// directly to cachePath. When total extracted text exceeds inlineTextBudget,
// entry texts are spilled to cachePath during indexing so neither cold nor warm
// starts retain large document corpora in RAM.
func RefreshToCache(prev *Index, roots []Root, cachePath string, extract Extract, extractFile ExtractFile) (*Index, bool) {
	if cachePath == "" {
		return RefreshChangedWithFile(prev, roots, extract, extractFile)
	}
	docs := collectRootDocs(roots)
	if docsMatchPrev(prev, docs) {
		cacheValid := false
		if prev.cachePath != "" {
			if filepath.Clean(prev.cachePath) == filepath.Clean(cachePath) {
				if cr := openCacheReader(cachePath, prev.cacheGen); cr != nil {
					cr.close()
					cacheValid = true
				}
			}
		} else if prev.totalText <= inlineTextBudget {
			if cr := openCacheReader(cachePath, 0); cr != nil {
				cr.close()
				cacheValid = true
			}
		}
		if cacheValid {
			return prev, false
		}
	}

	cw, err := newCacheWriter(cachePath)
	if err != nil {
		return RefreshChangedWithFile(prev, roots, extract, extractFile)
	}
	var prevReader *cacheReader
	if prev != nil && prev.cachePath != "" {
		prevReader = openCacheReader(prev.cachePath, prev.cacheGen)
	}

	next := &Index{
		entries: make(map[key]*entry, len(docs)),
		order:   make([]key, 0, len(docs)),
	}
	spilled := false
	spillExisting := func() {
		if spilled {
			return
		}
		spilled = true
		for _, k := range next.order {
			if pe := next.entries[k]; pe != nil {
				pe.text = ""
				pe.diskBacked = true
			}
		}
	}

	for _, d := range docs {
		if prev != nil {
			if old, ok := prev.entries[d.k]; ok && old != nil && old.file == d.fullFile && old.size == d.size && old.mod.Equal(d.mod) && (!old.diskBacked || prevReader != nil) {
				off, n, wErr := cw.writeEntry(old, old.text, prevReader)
				if wErr != nil {
					prevReader.close()
					cw.abort()
					return RefreshChangedWithFile(prev, roots, extract, extractFile)
				}
				e := &entry{
					file:    old.file,
					textOff: off,
					textLen: n,
					size:    old.size,
					mod:     old.mod,
					space:   old.space,
					path:    old.path,
				}
				next.totalText += int64(n)
				if !spilled && next.totalText > inlineTextBudget {
					spillExisting()
				}
				if spilled {
					e.diskBacked = true
				} else if old.diskBacked {
					txt, ok := prevReader.readString(old.textOff, old.textLen)
					if ok {
						e.text = txt
					} else {
						spillExisting()
						e.diskBacked = true
					}
				} else {
					e.text = old.text
				}
				next.entries[d.k] = e
				next.order = append(next.order, d.k)
				continue
			}
		}

		ex, ok := extractDoc(d, extract, extractFile)
		if !ok {
			continue
		}
		e := d.entryMetadata(ex)
		off, n, wErr := cw.writeEntry(e, ex.Text, nil)
		if wErr != nil {
			prevReader.close()
			cw.abort()
			return RefreshChangedWithFile(prev, roots, extract, extractFile)
		}
		e.textOff = off
		e.textLen = n
		next.totalText += int64(n)
		if !spilled && next.totalText > inlineTextBudget {
			spillExisting()
		}
		if spilled {
			e.diskBacked = true
		} else {
			// Clone so a short excerpt never pins a much larger source buffer.
			e.text = strings.Clone(ex.Text)
		}
		next.entries[d.k] = e
		next.order = append(next.order, d.k)
	}

	// Close the previous cache reader before committing the rename on dstPath.
	prevReader.close()
	if err := cw.commit(uint32(len(next.order))); err != nil {
		if spilled {
			return RefreshChangedWithFile(prev, roots, extract, extractFile)
		}
		return next, true
	}
	if spilled {
		next.cachePath = cachePath
		next.cacheGen = cw.gen
	} else {
		for _, k := range next.order {
			if e := next.entries[k]; e != nil {
				e.textOff = 0
			}
		}
	}
	return next, true
}

// Len is how many documents the index holds.
func (ix *Index) Len() int {
	if ix == nil {
		return 0
	}
	return len(ix.entries) + len(ix.extra)
}

// Has reports whether the index contains an entry or live overlay for (space, path)
// without reading any document text from disk.
func (ix *Index) Has(space, path string) bool {
	if ix == nil {
		return false
	}
	k := key{space, path}
	if _, ok := ix.overlay[k]; ok {
		return true
	}
	_, ok := ix.entries[k]
	return ok
}

// Hit is a document whose text holds the query.
type Hit struct {
	Space, Path string
	// Count is how many times the query appears.
	Count int
	// Snippet is the text around the first match on one line, Match the
	// byte range of the match in it.
	Snippet string
	Match   [2]int
	// Term is the matched search term used to generate Snippet/Match.
	Term string
}

// LineHit is a single matching line inside an indexed document, for
// project-wide search & replace views.
type LineHit struct {
	Space, Path string
	Line        int    // 1-based line number
	Text        string // line text with trailing \r/\n removed
	Match       [2]int // byte range [start, end) of first match in Text
	Count       int    // number of non-overlapping matches on this line
}

// Live replaces the indexed text of one document, such as the currently open
// buffer with unsaved edits, during a search.
type Live struct {
	Space, Path, Text string
}

// Worth reports whether a query is long enough to search text for: two
// runes, or one non-ASCII rune (such as a single CJK character).
func Worth(query string) bool {
	q := strings.TrimSpace(query)
	n := utf8.RuneCountInString(q)
	return n >= 2 || n == 1 && q[0] >= utf8.RuneSelf
}

// WorthMulti reports whether a potentially space-separated query has at least
// one searchable term.
func WorthMulti(query string) bool {
	for _, t := range strings.Fields(strings.TrimSpace(query)) {
		if Worth(t) {
			return true
		}
	}
	return false
}

// Search finds the query literally, case-insensitively, in every indexed
// document. Hits are ranked with more matches first, preserving index order on
// ties, capped at limit.
func (ix *Index) Search(query string, live *Live, limit int) []Hit {
	trimmed := strings.TrimSpace(query)
	q := []rune(strings.Map(unicode.ToLower, trimmed))
	if !Worth(query) || limit <= 0 {
		return nil
	}
	var hits []Hit
	ix.eachScan(live,
		func(space, path, text string) {
			count, first := find(text, q)
			if count == 0 {
				return
			}
			snippet, match := snip(text, first, len(q))
			hits = append(hits, Hit{Space: space, Path: path, Count: count, Snippet: snippet, Match: match, Term: trimmed})
		},
		func(space, path string, text []byte) {
			count, first := findBytes(text, q)
			if count == 0 {
				return
			}
			snippet, match := snip(string(text), first, len(q))
			hits = append(hits, Hit{Space: space, Path: path, Count: count, Snippet: snippet, Match: match, Term: trimmed})
		},
	)
	slices.SortStableFunc(hits, func(a, b Hit) int { return b.Count - a.Count })
	if len(hits) > limit {
		// Clone the bounded slice so callers do not retain discarded snippets.
		return slices.Clone(hits[:limit])
	}
	return hits
}

// SearchMulti finds documents containing all whitespace-separated query terms
// (case-insensitively, AND semantics). Single-term queries behave identically
// to Search. Multi-term queries prefer lines where multiple terms co-occur.
func (ix *Index) SearchMulti(query string, live *Live, limit int) []Hit {
	rawTerms := strings.Fields(strings.TrimSpace(query))
	if len(rawTerms) == 0 || limit <= 0 || !WorthMulti(query) {
		return nil
	}
	var terms []string
	var runes [][]rune
	seenTerm := make(map[string]bool, len(rawTerms))
	for _, t := range rawTerms {
		low := strings.Map(unicode.ToLower, t)
		if seenTerm[low] {
			continue
		}
		seenTerm[low] = true
		terms = append(terms, t)
		runes = append(runes, []rune(low))
	}
	if len(terms) == 1 {
		return ix.Search(terms[0], live, limit)
	}

	type ranked struct {
		hit   Hit
		score int
	}
	var results []ranked
	firstHits := make([]int, len(runes))
	recordHit := func(space, path, text string, totalCount int) {
		anchorIdx, anchorRune, distinctLine := bestMultiSnippetAnchor(text, runes, terms, firstHits)
		snippet, match := snip(text, anchorRune, len(runes[anchorIdx]))
		score := totalCount + distinctLine*1000
		results = append(results, ranked{
			hit:   Hit{Space: space, Path: path, Count: totalCount, Snippet: snippet, Match: match, Term: terms[anchorIdx]},
			score: score,
		})
	}
	ix.eachScan(live,
		func(space, path, text string) {
			totalCount := 0
			for i, q := range runes {
				c, first := find(text, q)
				if c == 0 {
					return
				}
				totalCount += c
				firstHits[i] = first
			}
			recordHit(space, path, text, totalCount)
		},
		func(space, path string, text []byte) {
			totalCount := 0
			for i, q := range runes {
				c, first := findBytes(text, q)
				if c == 0 {
					return
				}
				totalCount += c
				firstHits[i] = first
			}
			recordHit(space, path, string(text), totalCount)
		},
	)
	slices.SortStableFunc(results, func(a, b ranked) int { return b.score - a.score })
	n := min(len(results), limit)
	hits := make([]Hit, n)
	for i := 0; i < n; i++ {
		hits[i] = results[i].hit
	}
	return hits
}

// SearchLines finds every matching line across indexed documents (in index
// order), up to limit lines. Unlike Search, single-character queries are
// allowed so project-wide find & replace works for any non-empty pattern.
func (ix *Index) SearchLines(query string, caseSensitive bool, live *Live, limit int) []LineHit {
	if query == "" || limit <= 0 {
		return nil
	}
	var q []rune
	if caseSensitive {
		q = []rune(query)
	} else {
		q = []rune(strings.Map(unicode.ToLower, query))
	}
	if len(q) == 0 {
		return nil
	}

	var hits []LineHit
	scanDoc := func(space, path, text string) {
		if len(hits) >= limit {
			return
		}
		lineNo := 1
		pos := 0
		for pos <= len(text) && len(hits) < limit {
			nl := strings.IndexByte(text[pos:], '\n')
			var line string
			if nl < 0 {
				line = text[pos:]
				pos = len(text) + 1
			} else {
				line = text[pos : pos+nl]
				pos += nl + 1
			}
			line = strings.TrimSuffix(line, "\r")
			if count, match := findLine(line, q, caseSensitive); count > 0 {
				hits = append(hits, LineHit{
					Space: space,
					Path:  path,
					Line:  lineNo,
					Text:  strings.Clone(line),
					Match: match,
					Count: count,
				})
			}
			lineNo++
		}
	}

	ix.eachScan(live,
		scanDoc,
		func(space, path string, text []byte) {
			if len(hits) >= limit {
				return
			}
			if !caseSensitive {
				if c, _ := findBytes(text, q); c == 0 {
					return
				}
			}
			scanDoc(space, path, string(text))
		},
	)
	return hits
}

func findLine(line string, q []rune, caseSensitive bool) (count int, firstRange [2]int) {
	qLen := len(q)
	if qLen == 0 || len(line) < qLen {
		return 0, [2]int{}
	}
	q0 := q[0]
	bytePos := 0
	for bytePos < len(line) {
		r, w := decodeRuneAt(line, bytePos)
		match0 := r == q0
		if !caseSensitive {
			match0 = lowerRune(r) == q0
		}
		if match0 {
			curByte := bytePos + w
			ok := true
			for j := 1; j < qLen; j++ {
				if curByte >= len(line) {
					return count, firstRange
				}
				rj, wj := decodeRuneAt(line, curByte)
				eq := rj == q[j]
				if !caseSensitive {
					eq = lowerRune(rj) == q[j]
				}
				if !eq {
					ok = false
					break
				}
				curByte += wj
			}
			if ok {
				if count == 0 {
					firstRange = [2]int{bytePos, curByte}
				}
				count++
				bytePos = curByte
				continue
			}
		}
		bytePos += w
	}
	return count, firstRange
}

func bestMultiSnippetAnchor(text string, runes [][]rune, terms []string, firstHits []int) (termIdx, runePos, bestDistinct int) {
	termIdx = 0
	for i, t := range terms {
		if Worth(t) {
			termIdx = i
			break
		}
	}
	runePos = firstHits[termIdx]
	bestDistinct = 1

	docRunes := []rune(text)
	lineStart := 0
	for lineStart <= len(docRunes) {
		lineEnd := lineStart
		for lineEnd < len(docRunes) && docRunes[lineEnd] != '\n' {
			lineEnd++
		}
		line := docRunes[lineStart:lineEnd]
		distinct := 0
		earliestIdx := -1
		earliestPos := len(line) + 1
		for i, q := range runes {
			if pos := findRunesFirst(line, q); pos >= 0 {
				distinct++
				if earliestIdx < 0 || pos < earliestPos || (pos == earliestPos && Worth(terms[i]) && !Worth(terms[earliestIdx])) {
					earliestIdx = i
					earliestPos = pos
				}
			}
		}
		if distinct > bestDistinct && earliestIdx >= 0 {
			bestDistinct = distinct
			termIdx = earliestIdx
			runePos = lineStart + earliestPos
			if bestDistinct == len(runes) {
				break
			}
		}
		lineStart = lineEnd + 1
	}
	return termIdx, runePos, bestDistinct
}

func findRunesFirst(hay, needle []rune) int {
	if len(needle) == 0 || len(needle) > len(hay) {
		return -1
	}
	for i := 0; i <= len(hay)-len(needle); i++ {
		ok := true
		for j, r := range needle {
			if unicode.ToLower(hay[i+j]) != r {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func lowerRune(r rune) rune {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	return unicode.ToLower(r)
}

func decodeRuneAt(s string, pos int) (rune, int) {
	b := s[pos]
	if b < utf8.RuneSelf {
		return rune(b), 1
	}
	return utf8.DecodeRuneInString(s[pos:])
}

func decodeRuneBytesAt(b []byte, pos int) (rune, int) {
	c := b[pos]
	if c < utf8.RuneSelf {
		return rune(c), 1
	}
	return utf8.DecodeRune(b[pos:])
}

// find counts the non-overlapping matches of q (lowered) in text and
// returns the rune index of the first without allocating a []rune copy of text.
func find(text string, q []rune) (count, first int) {
	first = -1
	qLen := len(q)
	if qLen == 0 || len(text) < qLen {
		return 0, -1
	}
	q0 := q[0]
	bytePos := 0
	runeIdx := 0
	for bytePos < len(text) {
		r, w := decodeRuneAt(text, bytePos)
		if lowerRune(r) == q0 {
			curByte := bytePos + w
			ok := true
			for j := 1; j < qLen; j++ {
				if curByte >= len(text) {
					return count, first
				}
				rj, wj := decodeRuneAt(text, curByte)
				if lowerRune(rj) != q[j] {
					ok = false
					break
				}
				curByte += wj
			}
			if ok {
				if first < 0 {
					first = runeIdx
				}
				count++
				bytePos = curByte
				runeIdx += qLen
				continue
			}
		}
		bytePos += w
		runeIdx++
	}
	return count, first
}

// findBytes mirrors find on a reusable []byte slice so disk-backed searches
// scan entries without allocating a Go string for non-matching documents.
func findBytes(text []byte, q []rune) (count, first int) {
	first = -1
	qLen := len(q)
	if qLen == 0 || len(text) < qLen {
		return 0, -1
	}
	q0 := q[0]
	bytePos := 0
	runeIdx := 0
	for bytePos < len(text) {
		r, w := decodeRuneBytesAt(text, bytePos)
		if lowerRune(r) == q0 {
			curByte := bytePos + w
			ok := true
			for j := 1; j < qLen; j++ {
				if curByte >= len(text) {
					return count, first
				}
				rj, wj := decodeRuneBytesAt(text, curByte)
				if lowerRune(rj) != q[j] {
					ok = false
					break
				}
				curByte += wj
			}
			if ok {
				if first < 0 {
					first = runeIdx
				}
				count++
				bytePos = curByte
				runeIdx += qLen
				continue
			}
		}
		bytePos += w
		runeIdx++
	}
	return count, first
}

// Context around a match in a snippet, in runes.
const (
	before = 18
	after  = 60
)

// snip cuts the text around the match at rune at, n runes long, onto one
// line, whitespace runs as one space, and returns it with the match's byte
// range in it.
func snip(text string, at, n int) (string, [2]int) {
	wantStart := max(0, at-before)
	prevPos := max(0, wantStart-1)
	wantEnd := at + n + after

	var prevRune rune
	hasPrev := wantStart > 0
	window := make([]rune, 0, before+n+after+4)

	bytePos := 0
	runeIdx := 0
	moreAfter := false
	for bytePos < len(text) {
		r, w := decodeRuneAt(text, bytePos)
		if hasPrev && runeIdx == prevPos {
			prevRune = r
		}
		if runeIdx >= wantStart {
			if runeIdx >= wantEnd {
				moreAfter = true
				break
			}
			window = append(window, r)
		}
		bytePos += w
		runeIdx++
	}

	localAt := min(at-wantStart, len(window))
	localEnd := min(localAt+n, len(window))
	localStart := 0
	// Start at the line the match is on when it begins close by.
	for i := localAt - 1; i >= 0; i-- {
		if window[i] == '\n' {
			localStart = i + 1
			break
		}
	}
	head := strings.TrimLeft(collapse(window[localStart:localAt]), " ")
	if wantStart+localStart > 0 {
		var beforeStart rune
		if localStart > 0 {
			beforeStart = window[localStart-1]
		} else {
			beforeStart = prevRune
		}
		if beforeStart != '\n' {
			head = "…" + head // cut inside a block, not at its start
		}
	}
	match := collapse(window[localAt:localEnd])
	tail := strings.TrimRight(collapse(window[localEnd:]), " ")
	if moreAfter {
		tail += "…"
	}
	return head + match + tail, [2]int{len(head), len(head) + len(match)}
}

// collapse turns each run of whitespace, newlines included, into a space.
func collapse(rs []rune) string {
	var b strings.Builder
	space := false
	for _, r := range rs {
		if unicode.IsSpace(r) {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// eachScan visits every document's text, calling fnStr for inline/overlay/live
// strings and fnBytes for disk-backed entries read into a reusable buffer.
func (ix *Index) eachScan(live *Live, fnStr func(space, path, text string), fnBytes func(space, path string, text []byte)) {
	seenLive := false
	if ix != nil {
		var cr *cacheReader
		if ix.cachePath != "" {
			cr = openCacheReader(ix.cachePath, ix.cacheGen)
			defer cr.close()
		}
		for _, k := range ix.order {
			e := ix.entries[k]
			if e == nil {
				continue
			}
			if live != nil && live.Space == e.space && live.Path == e.path {
				seenLive = true
				fnStr(e.space, e.path, live.Text)
				continue
			}
			if over, ok := ix.overlay[k]; ok {
				fnStr(e.space, e.path, over.text)
				continue
			}
			if e.diskBacked {
				if e.textLen == 0 {
					continue
				}
				if b, ok := cr.readBytes(e.textOff, e.textLen); ok {
					fnBytes(e.space, e.path, b)
				}
				continue
			}
			fnStr(e.space, e.path, e.text)
		}
		for _, k := range ix.extra {
			if live != nil && live.Space == k.space && live.Path == k.path {
				seenLive = true
				fnStr(k.space, k.path, live.Text)
				continue
			}
			fnStr(k.space, k.path, ix.overlay[k].text)
		}
	}
	if live != nil && !seenLive {
		fnStr(live.Space, live.Path, live.Text)
	}
}

// Paths visits indexed documents, including documents present only in the live overlay.
func (ix *Index) Paths(yield func(spaceID, rel string) bool) {
	if ix == nil {
		return
	}
	for _, keys := range [][]key{ix.order, ix.extra} {
		for _, k := range keys {
			if !yield(k.space, k.path) {
				return
			}
		}
	}
}

// TextOf returns the indexed plain text of the document at path in space, if present.
func (ix *Index) TextOf(space, path string) (string, bool) {
	if ix == nil {
		return "", false
	}
	k := key{space, path}
	if over, ok := ix.overlay[k]; ok {
		return over.text, true
	}
	e, ok := ix.entries[k]
	if !ok || e == nil {
		return "", false
	}
	if !e.diskBacked {
		return e.text, true
	}
	if e.textLen == 0 {
		return "", true
	}
	cr := openCacheReader(ix.cachePath, ix.cacheGen)
	if cr == nil {
		return "", false
	}
	defer cr.close()
	return cr.readString(e.textOff, e.textLen)
}

// WithLive overlays open unsaved documents without mutating or copying the
// underlying indexed snapshot.
func (ix *Index) WithLive(live []Live) *Index {
	if len(live) == 0 {
		return ix
	}
	next := &Index{
		overlay: make(map[key]liveEntry, len(live)),
	}
	if ix != nil {
		next.entries = ix.entries
		next.order = ix.order
		next.cachePath = ix.cachePath
		next.cacheGen = ix.cacheGen
		next.totalText = ix.totalText
		for k, v := range ix.overlay {
			next.overlay[k] = v
		}
		if len(ix.extra) > 0 {
			next.extra = slices.Clone(ix.extra)
		}
	}
	for _, d := range live {
		k := key{d.Space, d.Path}
		_, inBase := next.entries[k]
		_, inOver := next.overlay[k]
		if !inBase && !inOver {
			next.extra = append(next.extra, k)
		}
		next.overlay[k] = liveEntry{text: d.Text}
	}
	return next
}
