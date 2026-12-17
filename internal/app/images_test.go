package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/KHWLGH/NonSenseLit/internal/prefs"
)

func makeTestPNG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	c := color.RGBA{R: r, G: g, B: b, A: 255}
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func newTestAppWithProject(t *testing.T, files map[string]string) (*App, string) {
	t.Helper()
	cfgDir := t.TempDir()
	projDir := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(projDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	a, err := New(Config{ConfigDir: cfgDir, OpenPath: projDir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	a.disableWatch = true
	a.stopWatcher()
	a.disableNativeDialog = true
	t.Cleanup(a.stopWatcher)
	return a, projDir
}

func assertZeroProjectPollution(t *testing.T, projDir string) {
	t.Helper()
	entries, err := os.ReadDir(projDir)
	if err != nil {
		t.Fatalf("readdir %s: %v", projDir, err)
	}
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			t.Fatalf("project folder polluted with hidden entry %q", name)
		}
	}
}

func TestImagesInPlacePolicy(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"chapters/ch1.md": "# Chapter 1\n\nBody text.\n",
	})
	a.prefs.ImageInsertMode = prefs.ImageInsertInPlace
	a.prefs.ImageCopyExternal = true
	a.prefs.ImageAssetsStyle = prefs.ImageAssetsSubdir

	// 1. Project-internal image: referenced directly by relative path, NO copy created.
	internalImg := filepath.Join(projDir, "photos", "cover.png")
	if err := os.MkdirAll(filepath.Dir(internalImg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(internalImg, makeTestPNG(t, 200, 50, 40), 0o644); err != nil {
		t.Fatal(err)
	}

	gotURL, err := a.InsertImageFromDisk(a.doc, internalImg)
	if err != nil {
		t.Fatalf("InsertImageFromDisk internal: %v", err)
	}
	if gotURL != "../photos/cover.png" {
		t.Fatalf("in-place internal URL = %q, want %q", gotURL, "../photos/cover.png")
	}
	if _, err := os.Stat(filepath.Join(projDir, "chapters", "assets")); !os.IsNotExist(err) {
		t.Fatalf("in-place mode unexpectedly created chapters/assets for project-internal image")
	}

	// 2. External image with ImageCopyExternal=true: auto-copies into ./assets beside doc.
	extDir := t.TempDir()
	extImg := filepath.Join(extDir, "diagram.png")
	if err := os.WriteFile(extImg, makeTestPNG(t, 30, 110, 210), 0o644); err != nil {
		t.Fatal(err)
	}
	extURL, err := a.InsertImageFromDisk(a.doc, extImg)
	if err != nil {
		t.Fatalf("InsertImageFromDisk external (copy=true): %v", err)
	}
	if !strings.HasPrefix(extURL, "./assets/") && !strings.HasPrefix(extURL, "assets/") {
		t.Fatalf("external copied URL = %q, want under assets/", extURL)
	}
	copiedPath, ok := a.resolveImageDiskPath(a.doc, extURL)
	if !ok {
		t.Fatalf("resolve copied path failed for %q", extURL)
	}
	if _, err := os.Stat(copiedPath); err != nil {
		t.Fatalf("copied external image missing at %s: %v", copiedPath, err)
	}

	// 3. External image with ImageCopyExternal=false: referenced without copying.
	a.prefs.ImageCopyExternal = false
	extImg2 := filepath.Join(extDir, "raw.png")
	if err := os.WriteFile(extImg2, makeTestPNG(t, 10, 20, 30), 0o644); err != nil {
		t.Fatal(err)
	}
	noCopyURL, err := a.InsertImageFromDisk(a.doc, extImg2)
	if err != nil {
		t.Fatalf("InsertImageFromDisk external (copy=false): %v", err)
	}
	if strings.Contains(noCopyURL, "assets/raw.png") {
		t.Fatalf("expected no copy when ImageCopyExternal=false, got %q", noCopyURL)
	}

	// 4. Pasted clipboard PNG fallback: "assets" vs "same-dir".
	a.prefs.ImageClipboardFallback = prefs.ImageClipboardAssets
	clipAssetsURL, err := a.InsertPastedImage(a.doc, makeTestPNG(t, 90, 90, 90))
	if err != nil {
		t.Fatalf("InsertPastedImage assets: %v", err)
	}
	if !strings.Contains(clipAssetsURL, "assets/paste-") {
		t.Fatalf("clipboard assets fallback URL = %q, want under assets/", clipAssetsURL)
	}

	a.prefs.ImageClipboardFallback = prefs.ImageClipboardSameDir
	clipSameURL, err := a.InsertPastedImage(a.doc, makeTestPNG(t, 15, 160, 80))
	if err != nil {
		t.Fatalf("InsertPastedImage same-dir: %v", err)
	}
	if strings.Contains(clipSameURL, "assets/") {
		t.Fatalf("clipboard same-dir fallback URL = %q, should sit next to doc", clipSameURL)
	}
	sameDisk, _ := a.resolveImageDiskPath(a.doc, clipSameURL)
	if filepath.Dir(sameDisk) != filepath.Join(projDir, "chapters") {
		t.Fatalf("clipboard same-dir wrote to %s, want %s", filepath.Dir(sameDisk), filepath.Join(projDir, "chapters"))
	}

	assertZeroProjectPollution(t, projDir)
}

func TestImagesAssetsModeAndSmartDedup(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"sub/article.md": "# Article\n",
	})
	a.prefs.ImageInsertMode = prefs.ImageInsertAssets

	extDir := t.TempDir()
	pngBytes := makeTestPNG(t, 220, 120, 40)
	srcA := filepath.Join(extDir, "shot.png")
	srcCopy := filepath.Join(extDir, "shot-duplicate.png")
	if err := os.WriteFile(srcA, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcCopy, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Style 1: ./assets + smart SHA-256 & already-in-target dedup.
	a.prefs.ImageAssetsStyle = prefs.ImageAssetsSubdir
	url1, err := a.InsertImageFromDisk(a.doc, srcA)
	if err != nil {
		t.Fatalf("insert assets #1: %v", err)
	}
	// Inserting identical content under a different filename must dedup!
	url2, err := a.InsertImageFromDisk(a.doc, srcCopy)
	if err != nil {
		t.Fatalf("insert assets #2: %v", err)
	}
	if url1 != url2 {
		t.Fatalf("SHA-256 dedup failed: first=%q, second=%q", url1, url2)
	}
	// Inserting the file ALREADY inside target dir must also return same URL without copying!
	disk1, _ := a.resolveImageDiskPath(a.doc, url1)
	url3, err := a.InsertImageFromDisk(a.doc, disk1)
	if err != nil {
		t.Fatalf("insert assets already-in-target: %v", err)
	}
	if url3 != url1 {
		t.Fatalf("already-in-target dedup failed: got %q, want %q", url3, url1)
	}
	entries, _ := os.ReadDir(filepath.Join(projDir, "sub", "assets"))
	if len(entries) != 1 {
		t.Fatalf("expected exactly 1 deduped file in sub/assets, got %d", len(entries))
	}

	// Style 2: ${filename}.assets
	a.prefs.ImageAssetsStyle = prefs.ImageAssetsFilename
	urlFn, err := a.InsertImageFromDisk(a.doc, srcA)
	if err != nil {
		t.Fatalf("insert filename.assets: %v", err)
	}
	if !strings.Contains(urlFn, "article.assets/") {
		t.Fatalf("filename.assets URL = %q, want article.assets/", urlFn)
	}

	// Style 3: project-root /assets
	a.prefs.ImageAssetsStyle = prefs.ImageAssetsRoot
	urlRoot, err := a.InsertImageFromDisk(a.doc, srcA)
	if err != nil {
		t.Fatalf("insert root-assets: %v", err)
	}
	if !strings.HasPrefix(urlRoot, "../assets/") {
		t.Fatalf("root-assets URL from sub/article.md = %q, want ../assets/...", urlRoot)
	}
	if _, err := os.Stat(filepath.Join(projDir, "assets", "shot.png")); err != nil {
		t.Fatalf("expected file at project-root assets/shot.png: %v", err)
	}

	assertZeroProjectPollution(t, projDir)
}

func TestMoveMarkdownRebasesInPlaceImagesWithoutMovingOriginal(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"chapters/ch1.md": "# Chapter 1\n\n![Hero](../photos/hero.png)\n",
		"archive/keep.md": "# Keep\n",
	})
	heroPath := filepath.Join(projDir, "photos", "hero.png")
	if err := os.MkdirAll(filepath.Dir(heroPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(heroPath, makeTestPNG(t, 180, 30, 30), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := a.openProjectDoc("chapters/ch1.md", false); err != nil {
		t.Fatal(err)
	}
	// Move chapters/ch1.md -> root (ch1.md)
	a.moveProjectItem("chapters/ch1.md", "", false)

	if a.doc.rel != "ch1.md" {
		t.Fatalf("active doc rel = %q, want ch1.md", a.doc.rel)
	}
	mdBytes, err := os.ReadFile(filepath.Join(projDir, "ch1.md"))
	if err != nil {
		t.Fatalf("read moved ch1.md: %v", err)
	}
	md := string(mdBytes)
	if !strings.Contains(md, "photos/hero.png") || strings.Contains(md, "../photos/hero.png") {
		t.Fatalf("moved ch1.md did not rebase in-place image path properly:\n%s", md)
	}
	// Verify original user image stayed untouched in photos/hero.png!
	if _, err := os.Stat(heroPath); err != nil {
		t.Fatalf("original image was unexpectedly moved/removed from %s: %v", heroPath, err)
	}
	assertZeroProjectPollution(t, projDir)
}

func TestManualReloadRefreshesRemoteBadgesAndKeepsFallbackWhenOffline(t *testing.T) {
	var stage atomic.Int32
	stage.Store(1)

	var reqMu sync.Mutex
	var noCachePaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Cache-Control"), "no-cache") {
			reqMu.Lock()
			noCachePaths = append(noCachePaths, r.URL.Path)
			reqMu.Unlock()
		}
		switch stage.Load() {
		case 1:
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="90" height="20"><rect width="90" height="20" fill="#555"/></svg>`)
		case 2:
			w.Header().Set("Content-Type", "image/svg+xml")
			wpx := 110
			if r.URL.Path == "/badge-dark.svg" {
				wpx = 112
			}
			_, _ = fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20"><rect width="%d" height="20" fill="#0ea5e9"/></svg>`, wpx, wpx)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()

	badgeURL := srv.URL + "/badge.svg"
	darkURL := srv.URL + "/badge-dark.svg"
	md := fmt.Sprintf("# README\n\n<picture><source media=\"(prefers-color-scheme: dark)\" srcset=\"%s\"><img src=\"%s\" alt=\"Stars\"></picture>\n", darkURL, badgeURL)

	a, _ := newTestAppWithProject(t, map[string]string{
		"README.md": md,
	})
	a.remoteImageClient = srv.Client()

	mainQ := make(chan func(), 64)
	a.mainThread = func(fn func()) { mainQ <- fn }
	drain := func() {
		for {
			select {
			case fn := <-mainQ:
				fn()
			default:
				return
			}
		}
	}

	if err := a.openProjectDoc("README.md", false); err != nil {
		t.Fatal(err)
	}

	// 1. Initial load populates memory and disk cache with v1 (90x20).
	_ = a.loadImage(a.doc, badgeURL)
	_ = a.loadImage(a.doc, darkURL)
	waitMainEvent(t, mainQ, drain, func() bool {
		r1 := a.loadImage(a.doc, badgeURL)
		r2 := a.loadImage(a.doc, darkURL)
		return r1.HasVisual() && r2.HasVisual() && r1.Width == 90 && r2.Width == 90
	})

	// 2. Upstream badges change to v2 (110x20 and 112x20). Manual reloadFromDisk must
	// bypass cache with Cache-Control: no-cache and refresh both light and dark URLs.
	stage.Store(2)
	a.reloadFromDisk()
	waitMainEvent(t, mainQ, drain, func() bool {
		r1 := a.loadImage(a.doc, badgeURL)
		r2 := a.loadImage(a.doc, darkURL)
		return r1.HasVisual() && r2.HasVisual() && r1.Width == 110 && r2.Width == 112
	})

	reqMu.Lock()
	gotNoCache := append([]string(nil), noCachePaths...)
	reqMu.Unlock()
	if len(gotNoCache) < 2 {
		t.Fatalf("expected no-cache requests for both badge URLs, got %v", gotNoCache)
	}
	cachedRaw, err := os.ReadFile(a.remoteCachePath(badgeURL))
	if err != nil || !strings.Contains(string(cachedRaw), `width="110"`) {
		t.Fatalf("remote disk cache was not updated to v2: raw=%q err=%v", string(cachedRaw), err)
	}

	// 3. If network is temporarily unavailable (503) during a manual reload, keep
	// the previously rendered v2 badge instead of degrading into an error card.
	stage.Store(3)
	a.reloadFromDisk()
	waitMainEvent(t, mainQ, drain, func() bool {
		a.imagesMu.Lock()
		ent := a.images[a.remoteCachePath(badgeURL)]
		loading := ent != nil && ent.loading
		a.imagesMu.Unlock()
		return !loading
	})
	resAfterFail := a.loadImage(a.doc, badgeURL)
	if !resAfterFail.HasVisual() || resAfterFail.Width != 110 {
		t.Fatalf("expected cached v2 badge preserved on 503 failure, got %+v", resAfterFail)
	}
}

func TestManualReloadRefreshesRemoteImagesInUntitledDraft(t *testing.T) {
	var width atomic.Int32
	width.Store(80)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		wpx := width.Load()
		_, _ = fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20"><rect width="%d" height="20" fill="#22c55e"/></svg>`, wpx, wpx)
	}))
	defer srv.Close()

	badgeURL := srv.URL + "/ci.svg"
	a, err := New(Config{ConfigDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	a.disableWatch = true
	a.disableNativeDialog = true
	a.remoteImageClient = srv.Client()

	mainQ := make(chan func(), 64)
	a.mainThread = func(fn func()) { mainQ <- fn }
	drain := func() {
		for {
			select {
			case fn := <-mainQ:
				fn()
			default:
				return
			}
		}
	}

	if !a.doc.isUntitled() {
		t.Fatal("expected fresh App to start on an untitled draft")
	}
	a.applyDiskReload(a.doc, []byte(fmt.Sprintf("![CI](%s)\n", badgeURL)), nil)

	_ = a.loadImage(a.doc, badgeURL)
	waitMainEvent(t, mainQ, drain, func() bool {
		r := a.loadImage(a.doc, badgeURL)
		return r.HasVisual() && r.Width == 80
	})

	width.Store(120)
	a.reloadFromDisk()
	waitMainEvent(t, mainQ, drain, func() bool {
		r := a.loadImage(a.doc, badgeURL)
		return r.HasVisual() && r.Width == 120
	})
}
