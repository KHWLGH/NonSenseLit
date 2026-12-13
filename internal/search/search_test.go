package search

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/KHWLGH/NonSenseLit/internal/vault"
)

// plain treats a file's content as its text, counting reads.
type plain struct{ reads int }

func (p *plain) extract(name, content string) (Extracted, error) {
	p.reads++
	if strings.Contains(content, "BROKEN") {
		return Extracted{}, errors.New("broken")
	}
	return Extracted{Text: content}, nil
}

func TestExplicitFilesDoNotScanTheirParents(t *testing.T) {
	root := t.TempDir()
	write(t, root, "chosen.md", "allowed text")
	write(t, root, "sibling.md", "private text")
	p := &plain{}
	files := vault.Files{"chosen.md": filepath.Join(root, "chosen.md")}
	ix := Refresh(nil, []Root{{Space: "external", Path: root, Files: files}}, p.extract)
	if ix.Len() != 1 || len(ix.Search("private", nil, 10)) != 0 || len(ix.Search("allowed", nil, 10)) != 1 {
		t.Fatal("collection included an unopened file")
	}
	ix = Refresh(ix, []Root{{Space: "external", Path: root, Files: vault.Files{}}}, p.extract)
	if ix.Len() != 0 {
		t.Fatal("empty collection scanned a directory")
	}
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshAndSearch(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, a, "Notes.md", "Quiet writing\nA calm place to write.")
	write(t, a, "Journal/Day.md", "Nothing here")
	write(t, a, ".hidden/Secret.md", "calm")
	write(t, a, "assets/ignore.md", "calm")
	write(t, a, "image.png", "calm")
	write(t, a, "Bad.markdown", "calm BROKEN")
	write(t, b, "Plan.mdx", "Calm, calm, CALM.")
	p := &plain{}
	roots := []Root{{Space: "a", Path: a}, {Space: "b", Path: b}}
	ix := Refresh(nil, roots, p.extract)
	if ix.Len() != 3 || p.reads != 4 {
		t.Fatalf("indexed %d documents with %d reads, want 3 and 4", ix.Len(), p.reads)
	}
	hits := ix.Search("calm", nil, 10)
	if len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
	// More matches first.
	if hits[0].Path != "Plan.mdx" || hits[0].Space != "b" || hits[0].Count != 3 {
		t.Errorf("first hit = %+v", hits[0])
	}
	if top := ix.Search("calm", nil, 1); len(top) != 1 || top[0] != hits[0] || cap(top) != 1 {
		t.Errorf("limited results retain extra hits or lost their ranking: %+v (cap %d)", top, cap(top))
	}
	h := hits[1]
	if h.Path != "Notes.md" || h.Snippet != "A calm place to write." || h.Snippet[h.Match[0]:h.Match[1]] != "calm" {
		t.Errorf("second hit = %+v, match %q", h, h.Snippet[h.Match[0]:h.Match[1]])
	}

	// Unchanged files are not read again; a changed one is.
	p.reads = 0
	later := time.Now().Add(time.Minute)
	write(t, a, "Journal/Day.md", "Calm now")
	os.Chtimes(filepath.Join(a, "Journal/Day.md"), later, later)
	os.Remove(filepath.Join(b, "Plan.mdx"))
	ix = Refresh(ix, roots, p.extract)
	if p.reads != 2 { // Day.md, and Bad.markdown, which never made it in
		t.Errorf("reads = %d, want 2", p.reads)
	}
	hits = ix.Search("calm", nil, 10)
	if len(hits) != 2 || hits[0].Path != "Notes.md" || hits[1].Path != "Journal/Day.md" {
		t.Errorf("after refresh: %+v", hits)
	}
}

func TestSingleProjectEmptySpaceAndNilExtract(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "README.md", "# Nonsense Bungaku\nInk on paper.\n")
	write(t, dir, "chapters/one.md", "Chapter one mentions ink twice: Ink!")
	cachePath := filepath.Join(t.TempDir(), "search-cache.bin")

	roots := []Root{{Path: dir}} // Space == ""
	ix, changed := RefreshToCache(nil, roots, cachePath, nil, nil)
	if !changed || ix.Len() != 2 {
		t.Fatalf("single-project RefreshToCache: changed=%v len=%d", changed, ix.Len())
	}
	if hits := ix.Search("ink", nil, 10); len(hits) != 2 || hits[0].Path != "chapters/one.md" || hits[0].Space != "" {
		t.Fatalf("single-project Search = %+v", hits)
	}

	loaded, err := LoadCache(cachePath)
	if err != nil {
		t.Fatalf("LoadCache with empty Space failed: %v", err)
	}
	if loaded.Len() != 2 || !loaded.Has("", "README.md") {
		t.Fatalf("loaded empty-Space index mismatch: len=%d has=%v", loaded.Len(), loaded.Has("", "README.md"))
	}
	if txt, ok := loaded.TextOf("", "README.md"); !ok || !strings.Contains(txt, "Nonsense Bungaku") {
		t.Fatalf("TextOf after LoadCache = %q, %v", txt, ok)
	}
}

func TestSearchLiveAndLimits(t *testing.T) {
	a := t.TempDir()
	write(t, a, "Notes.md", "saved words")
	p := &plain{}
	ix := Refresh(nil, []Root{{Space: "a", Path: a}}, p.extract)
	live := &Live{Space: "a", Path: "Notes.md", Text: "unsaved words"}
	if hits := ix.Search("unsaved", live, 10); len(hits) != 1 {
		t.Errorf("live text not searched: %+v", hits)
	}
	if hits := ix.Search("saved words", live, 10); len(hits) != 1 || hits[0].Snippet != "unsaved words" {
		t.Errorf("indexed text searched in place of the live: %+v", hits)
	}
	// A document not yet indexed is searched too.
	fresh := &Live{Space: "a", Path: "New.md", Text: "brand new"}
	if hits := ix.Search("brand", fresh, 10); len(hits) != 1 || hits[0].Path != "New.md" {
		t.Errorf("new live document: %+v", hits)
	}
	if hits := ix.Search("w", nil, 10); hits != nil {
		t.Error("one ASCII letter searched")
	}
	if !Worth("字") || Worth(" a ") || !Worth("ab") {
		t.Error("Worth")
	}
	var empty *Index
	if empty.Search("words", nil, 10) != nil || empty.Len() != 0 {
		t.Error("nil index")
	}
}

func TestSearchLines(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "A.md", "First Line\r\nSecond foo and FOO\r\nThird line\n")
	write(t, dir, "B.md", "中文 Foo 测试\nNothing here")
	ix := Refresh(nil, []Root{{Path: dir}}, nil)

	ciHits := ix.SearchLines("foo", false, nil, 10)
	if len(ciHits) != 2 {
		t.Fatalf("SearchLines case-insensitive = %+v, want 2 hits", ciHits)
	}
	if ciHits[0].Path != "A.md" || ciHits[0].Line != 2 || ciHits[0].Count != 2 || ciHits[0].Text != "Second foo and FOO" {
		t.Fatalf("first LineHit = %+v", ciHits[0])
	}
	if got := ciHits[0].Text[ciHits[0].Match[0]:ciHits[0].Match[1]]; got != "foo" {
		t.Fatalf("first LineHit match slice = %q, want foo", got)
	}
	if ciHits[1].Path != "B.md" || ciHits[1].Line != 1 || ciHits[1].Text[ciHits[1].Match[0]:ciHits[1].Match[1]] != "Foo" {
		t.Fatalf("second LineHit = %+v", ciHits[1])
	}

	csHits := ix.SearchLines("FOO", true, nil, 10)
	if len(csHits) != 1 || csHits[0].Path != "A.md" || csHits[0].Count != 1 {
		t.Fatalf("SearchLines case-sensitive = %+v", csHits)
	}
	if got := csHits[0].Text[csHits[0].Match[0]:csHits[0].Match[1]]; got != "FOO" {
		t.Fatalf("case-sensitive match slice = %q, want FOO", got)
	}

	limited := ix.SearchLines("foo", false, nil, 1)
	if len(limited) != 1 {
		t.Fatalf("SearchLines limit=1 returned %d hits", len(limited))
	}
}

func TestSnippet(t *testing.T) {
	long := strings.Repeat("前文", 30) + "\n第二行 关键词 在这里" + strings.Repeat("后", 80)
	q := []rune("关键词")
	count, first := find(long, q)
	if count != 1 {
		t.Fatal(count)
	}
	s, m := snip(long, first, len(q))
	if !strings.HasPrefix(s, "第二行 ") || !strings.HasSuffix(s, "…") || s[m[0]:m[1]] != "关键词" {
		t.Errorf("snippet %q, match %q", s, s[m[0]:m[1]])
	}
	s, m = snip(strings.Repeat("x", 40)+"hit", 40, 3)
	if !strings.HasPrefix(s, "…") || s[m[0]:m[1]] != "hit" {
		t.Errorf("cut start: %q", s)
	}
}

func TestSearchMultiAndDiskCache(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "A.md", "Alpha topic\nLater unrelated line\nBeta outcome")
	write(t, dir, "B.md", "First line\nAlpha and Beta together here")
	write(t, dir, "C.md", "Only Alpha here")

	p := &plain{}
	roots := []Root{{Space: "s", Path: dir}}
	ix, changed := RefreshChanged(nil, roots, p.extract)
	if !changed || ix.Len() != 3 || p.reads != 3 {
		t.Fatalf("initial RefreshChanged: changed=%v len=%d reads=%d", changed, ix.Len(), p.reads)
	}

	if !WorthMulti("a 发布") || WorthMulti("a b") {
		t.Fatal("WorthMulti failed")
	}
	hits := ix.SearchMulti("Beta Alpha", nil, 10)
	if len(hits) != 2 || hits[0].Path != "B.md" {
		t.Fatalf("expected co-occurring B.md first, got %+v", hits)
	}
	for _, h := range hits {
		sub := h.Snippet[h.Match[0]:h.Match[1]]
		if !strings.EqualFold(sub, h.Term) {
			t.Fatalf("invalid snippet match %q for term %q", sub, h.Term)
		}
	}
	// Literal Search must still reject out-of-order multi-keyword queries.
	if lit := ix.Search("Beta Alpha", nil, 10); len(lit) != 0 {
		t.Fatalf("literal Search unexpectedly matched out-of-order terms: %+v", lit)
	}

	// Save & reload disk cache; second RefreshChanged should perform zero disk reads.
	cachePath := filepath.Join(t.TempDir(), "search-cache.bin")
	if err := SaveCache(cachePath, ix); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("cache permissions = %o, want 0600", mode)
		}
	}
	loaded, err := LoadCache(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	p.reads = 0
	ix2, changed2 := RefreshChanged(loaded, roots, p.extract)
	if changed2 || p.reads != 0 || ix2.Len() != 3 {
		t.Fatalf("cached RefreshChanged: changed=%v reads=%d len=%d", changed2, p.reads, ix2.Len())
	}

	// Corrupt cache fails gracefully without erroring caller assumptions.
	if err := os.WriteFile(cachePath, []byte("BAD_DATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCache(cachePath); err == nil {
		t.Fatal("expected LoadCache to reject corrupt data")
	}
}

func TestCacheStreamsLargeTextAndRejectsTrailingBytes(t *testing.T) {
	dir := t.TempDir()
	text := strings.Repeat("chapter text\n", 100_000)
	k := key{"s", "Big.md"}
	ix := &Index{
		entries: map[key]*entry{
			k: {
				file:  filepath.Join(dir, "Big.md"),
				text:  text,
				size:  int64(len(text)),
				mod:   time.Unix(1, 0),
				space: "s",
				path:  "Big.md",
			},
		},
		order: []key{k},
	}
	cachePath := filepath.Join(dir, "search-cache.bin")
	if err := SaveCache(cachePath, ix); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadCache(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	got := loaded.entries[k]
	if got == nil {
		t.Fatal("large text entry missing from the cache")
	}
	if got.text != text {
		t.Fatalf("large text did not survive the cache: %d bytes", len(got.text))
	}

	data, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, 0)
	if err := os.WriteFile(cachePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCache(cachePath); err == nil {
		t.Fatal("expected LoadCache to reject trailing bytes")
	}
}

func TestSearchUTF8ZeroCopyAndLiveOverlay(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "A.md", "第一行标题\n第二行包含 Windows Direct3D 11 纹理说明\n第三行结尾")
	write(t, dir, "B.md", "普通笔记内容")
	roots := []Root{{Space: "s", Path: dir}}
	base := Refresh(nil, roots, func(_, s string) (Extracted, error) { return Extracted{Text: s}, nil })

	hits := base.SearchMulti("direct3d 纹理", nil, 5)
	if len(hits) != 1 || hits[0].Path != "A.md" {
		t.Fatalf("SearchMulti hits = %+v", hits)
	}
	gotMatch := hits[0].Snippet[hits[0].Match[0]:hits[0].Match[1]]
	if !strings.EqualFold(gotMatch, "Direct3D") && gotMatch != "纹理" {
		t.Fatalf("unexpected snippet match %q in %q", gotMatch, hits[0].Snippet)
	}

	over := base.WithLive([]Live{
		{Space: "s", Path: "B.md", Text: "未保存修改包含 Direct3D 纹理"},
		{Space: "s", Path: "NewUnsaved.md", Text: "新建未落盘 Direct3D 纹理"},
	})
	if over.Len() != 3 {
		t.Fatalf("expected overlay Len() == 3, got %d", over.Len())
	}
	if txt, ok := over.TextOf("s", "B.md"); !ok || !strings.Contains(txt, "未保存修改") {
		t.Fatalf("expected overlay TextOf B.md, got %q (%v)", txt, ok)
	}
	if txt, _ := base.TextOf("s", "B.md"); txt != "普通笔记内容" {
		t.Fatalf("base index mutated by WithLive: %q", txt)
	}
	liveHits := over.SearchMulti("direct3d 纹理", nil, 10)
	if len(liveHits) != 3 {
		t.Fatalf("expected 3 hits across base + modified + unsaved live docs, got %+v", liveHits)
	}
}

func TestIndexReleasesExtractionBuffers(t *testing.T) {
	const caption = "caption"
	dir := t.TempDir()
	write(t, dir, "Note.md", "lead "+caption+strings.Repeat(" ", 64<<10))
	roots := []Root{{Space: "sp", Path: dir}}
	for _, mode := range []string{"memory", "inline", "spilled"} {
		t.Run(mode, func(t *testing.T) {
			var srcText string
			extract := func(_, source string) (Extracted, error) {
				srcText = source[len("lead "):][:len(caption)]
				return Extracted{Text: srcText}, nil
			}
			if mode == "spilled" {
				budget := inlineTextBudget
				inlineTextBudget = 1
				t.Cleanup(func() { inlineTextBudget = budget })
			}
			var path string
			if mode != "memory" {
				path = filepath.Join(t.TempDir(), "search-cache.bin")
			}
			ix, _ := RefreshToCache(nil, roots, path, extract, nil)
			gotText, ok := ix.TextOf("sp", "Note.md")
			if !ok || gotText != caption {
				t.Fatalf("indexed text %q, found %t", gotText, ok)
			}
			if unsafe.StringData(gotText) == unsafe.StringData(srcText) {
				t.Error("indexed text retains its source buffer")
			}
		})
	}
}

func TestDiskBackedCacheSearchAndIncrementalRefresh(t *testing.T) {
	prevBudget := inlineTextBudget
	inlineTextBudget = 2048
	t.Cleanup(func() { inlineTextBudget = prevBudget })

	dir := t.TempDir()
	cachePath := filepath.Join(t.TempDir(), "search-cache.bin")
	pad := strings.Repeat("普通文档段落用于触发磁盘外置缓存路径。\n", 40)

	write(t, dir, "Alpha.md", pad+"这里提到关键特性 QuantumCache 以及相对链接说明")
	write(t, dir, "Beta.md", pad+"关于 Beta 的详细说明")
	write(t, dir, "Gamma.md", pad+"第三篇文档包含别名与关键字 QuantumCache")

	reads := 0
	extract := func(_, content string) (Extracted, error) {
		reads++
		return Extracted{Text: content}, nil
	}
	roots := []Root{{Space: "sp", Path: dir}}

	ix, changed := RefreshToCache(nil, roots, cachePath, extract, nil)
	if !changed || ix.Len() != 3 || reads != 3 {
		t.Fatalf("cold RefreshToCache: changed=%v len=%d reads=%d", changed, ix.Len(), reads)
	}
	if ix.cachePath != cachePath || ix.cacheGen == 0 {
		t.Fatalf("expected disk-backed index for >2KiB corpus, got cachePath=%q gen=%d", ix.cachePath, ix.cacheGen)
	}
	for _, k := range ix.order {
		e := ix.entries[k]
		if !e.diskBacked || e.text != "" {
			t.Fatalf("expected entry %v text spilled to disk, diskBacked=%v textLen=%d", k, e.diskBacked, len(e.text))
		}
	}

	verify := func(label string, idx *Index) {
		t.Helper()
		if !idx.Has("sp", "Alpha.md") || idx.Has("sp", "Missing.md") {
			t.Fatalf("%s: Has mismatch", label)
		}
		if txt, ok := idx.TextOf("sp", "Beta.md"); !ok || !strings.Contains(txt, "Beta 的详细说明") {
			t.Fatalf("%s: TextOf(Beta) = %q, %v", label, txt, ok)
		}
		if hits := idx.Search("QuantumCache", nil, 10); len(hits) != 2 {
			t.Fatalf("%s: Search(QuantumCache) = %+v, want 2 hits", label, hits)
		}
		if hits := idx.SearchMulti("QuantumCache 别名", nil, 10); len(hits) != 1 || hits[0].Path != "Gamma.md" {
			t.Fatalf("%s: SearchMulti = %+v, want Gamma.md", label, hits)
		}
		if lines := idx.SearchLines("QuantumCache", true, nil, 10); len(lines) != 2 {
			t.Fatalf("%s: SearchLines = %+v, want 2 hits", label, lines)
		}
	}

	verify("cold-RefreshToCache", ix)

	// Unchanged RefreshToCache reuses the exact snapshot with zero file reads.
	reads = 0
	ixSame, changedSame := RefreshToCache(ix, roots, cachePath, extract, nil)
	if changedSame || ixSame != ix || reads != 0 {
		t.Fatalf("unchanged RefreshToCache: changed=%v samePtr=%v reads=%d", changedSame, ixSame == ix, reads)
	}

	// Reloading from disk keeps text off-heap and preserves all query features.
	loaded, err := LoadCache(cachePath)
	if err != nil {
		t.Fatalf("LoadCache: %v", err)
	}
	for _, k := range loaded.order {
		e := loaded.entries[k]
		if !e.diskBacked || e.text != "" {
			t.Fatalf("LoadCache did not keep %v disk-backed: diskBacked=%v textLen=%d", k, e.diskBacked, len(e.text))
		}
	}
	verify("LoadCache", loaded)

	// WithLive overlays unsaved edits over a disk-backed snapshot without loading disk text.
	over := loaded.WithLive([]Live{{Space: "sp", Path: "Beta.md", Text: "实时未保存编辑 QuantumCache"}})
	if hits := over.Search("QuantumCache", nil, 10); len(hits) != 3 {
		t.Fatalf("WithLive Search = %+v, want 3 hits", hits)
	}

	// Incremental update: editing 1 file reads only that file and streams unchanged texts from disk cache.
	reads = 0
	write(t, dir, "Beta.md", pad+"更新后的 Beta 文档，新增 UpdatedNeedle 关键词")
	if err := os.Chtimes(filepath.Join(dir, "Beta.md"), time.Now().Add(2*time.Second), time.Now().Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	ixNext, changedNext := RefreshToCache(loaded, roots, cachePath, extract, nil)
	if !changedNext || reads != 1 || ixNext.cacheGen == loaded.cacheGen {
		t.Fatalf("incremental RefreshToCache: changed=%v reads=%d sameGen=%v", changedNext, reads, ixNext.cacheGen == loaded.cacheGen)
	}
	if hits := ixNext.Search("UpdatedNeedle", nil, 10); len(hits) != 1 || hits[0].Path != "Beta.md" {
		t.Fatalf("incremental Search(UpdatedNeedle) = %+v", hits)
	}

	// Missing cache file triggers clean self-healing rebuild on next RefreshToCache.
	if err := os.Remove(cachePath); err != nil {
		t.Fatal(err)
	}
	reads = 0
	healed, changedHealed := RefreshToCache(ixNext, roots, cachePath, extract, nil)
	if !changedHealed || reads != 3 {
		t.Fatalf("self-heal RefreshToCache: changed=%v reads=%d", changedHealed, reads)
	}
	if hits := healed.Search("UpdatedNeedle", nil, 10); len(hits) != 1 {
		t.Fatalf("healed Search = %+v", hits)
	}
}
