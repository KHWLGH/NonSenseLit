package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	docmodel "github.com/KHWLGH/NonSenseLit/internal/document"
	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/imagecodec"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/ui"
)

type imageEntry struct {
	key     string
	modNano int64
	size    int64
	res     editor.ImageResource
	loading bool
	gen     uint64
}

var defaultRemoteImageClient struct {
	once   sync.Once
	client *http.Client
}

func (a *App) remoteHTTPClient() *http.Client {
	if a.remoteImageClient != nil {
		return a.remoteImageClient
	}
	defaultRemoteImageClient.once.Do(func() {
		defaultRemoteImageClient.client = &http.Client{
			Transport: netproxy.Transport().Clone(),
			Timeout:   12 * time.Second,
		}
	})
	return defaultRemoteImageClient.client
}

func isImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp":
		return true
	}
	return false
}

func isRemoteImageURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

// resolveImageDiskPath resolves a Markdown image URL relative to d (or project
// root) into a local disk path. Returns (path, true) for local images, or
// ("", false) for remote/data URIs.
func (a *App) resolveImageDiskPath(d *document, src string) (string, bool) {
	s := strings.TrimSpace(src)
	if s == "" || isRemoteImageURL(s) || strings.HasPrefix(strings.ToLower(s), "data:") {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		if u, err := url.Parse(s); err == nil {
			p := u.Path
			if unesc, err := url.PathUnescape(p); err == nil {
				p = unesc
			}
			// Trim leading slash before Windows drive letter ("/C:/...").
			if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
				p = p[1:]
			}
			return filepath.FromSlash(p), true
		}
	}
	if unesc, err := url.PathUnescape(s); err == nil {
		s = unesc
	}
	if filepath.IsAbs(s) {
		return filepath.Clean(s), true
	}
	if d != nil && d.rel != "" && a.projectRoot != "" {
		if _, full, err := vault.ResolveRelative(a.projectRoot, d.rel, s); err == nil {
			return full, true
		}
		// Fallback for images that traverse above projectRoot.
		docDir := filepath.Dir(filepath.Join(a.projectRoot, filepath.FromSlash(d.rel)))
		return filepath.Clean(filepath.Join(docDir, filepath.FromSlash(s))), true
	}
	if d != nil && d.standalonePath != "" {
		return filepath.Clean(filepath.Join(filepath.Dir(d.standalonePath), filepath.FromSlash(s))), true
	}
	// Untitled fallback image cache inside ConfigDir.
	return filepath.Clean(filepath.Join(a.untitledImagesDir(), filepath.FromSlash(s))), true
}

func (a *App) untitledImagesDir() string {
	return filepath.Join(a.cfg.ConfigDir, "cache", "untitled-images")
}

// migrateUntitledImages copies any images staged under untitledImagesDir while
// the document was an unsaved draft into its newly saved local assets directory
// and rewrites their Markdown URLs to clean relative paths.
func (a *App) migrateUntitledImages(d *document) {
	if d == nil || d.ed == nil || d.isUntitled() {
		return
	}
	stageDir, err := filepath.Abs(a.untitledImagesDir())
	if err != nil {
		return
	}
	urls := d.ed.ImageURLs()
	if len(urls) == 0 {
		return
	}
	mode := prefs.ImageInsertInPlace
	fallback := prefs.ImageClipboardAssets
	if a.prefs != nil {
		mode = a.prefs.EffectiveImageInsertMode()
		fallback = a.prefs.EffectiveImageClipboardFallback()
	}
	var targetDir string
	if mode == prefs.ImageInsertInPlace && fallback == prefs.ImageClipboardSameDir {
		if p := a.docDiskPath(d); p != "" {
			targetDir = filepath.Dir(p)
		}
	}
	if targetDir == "" {
		targetDir = a.targetAssetsDiskDir(d)
	}
	imgMap := make(map[string]string)
	for _, rawURL := range urls {
		if _, seen := imgMap[rawURL]; seen {
			continue
		}
		diskPath, local := a.resolveImageDiskPath(d, rawURL)
		if !local || diskPath == "" {
			continue
		}
		absImg, err := filepath.Abs(diskPath)
		if err != nil {
			continue
		}
		if _, inside, err := vault.RelWithin(stageDir, absImg); err != nil || !inside {
			continue
		}
		relURL, err := a.copyImageIntoDir(d, absImg, nil, targetDir, filepath.Base(absImg))
		if err == nil && relURL != "" && relURL != rawURL {
			imgMap[rawURL] = relURL
		}
	}
	if len(imgMap) > 0 {
		d.ed.RelocateImages(imgMap)
		if a.sourceMode {
			a.syncEditorToSource(d)
		}
		a.clearImageCache()
	}
}

// targetAssetsDiskDir returns the disk directory where new assets for doc d
// should be placed according to prefs.ImageAssetsStyle ("assets",
// "filename.assets", or "root-assets").
func (a *App) targetAssetsDiskDir(d *document) string {
	style := prefs.ImageAssetsSubdir
	if a.prefs != nil {
		style = a.prefs.EffectiveImageAssetsStyle()
	}
	if d != nil && d.rel != "" && a.projectRoot != "" {
		relDir := vault.AssetsDirRel(d.rel, style)
		return filepath.Join(a.projectRoot, filepath.FromSlash(relDir))
	}
	if d != nil && d.standalonePath != "" {
		baseDir := filepath.Dir(d.standalonePath)
		switch style {
		case prefs.ImageAssetsFilename:
			return filepath.Join(baseDir, vault.DocAssetsDirName(filepath.Base(d.standalonePath)))
		default:
			return filepath.Join(baseDir, "assets")
		}
	}
	return a.untitledImagesDir()
}

func (a *App) docRelativeURL(d *document, absFile string) string {
	absFile = filepath.Clean(absFile)
	if d != nil && d.rel != "" && a.projectRoot != "" {
		if rel, inside, err := vault.RelWithin(a.projectRoot, absFile); err == nil && inside {
			if link, err := vault.RelFromDoc(d.rel, rel); err == nil {
				return link
			}
		}
		docDir := filepath.Dir(filepath.Join(a.projectRoot, filepath.FromSlash(d.rel)))
		if rel, err := filepath.Rel(docDir, absFile); err == nil {
			s := filepath.ToSlash(rel)
			if !strings.HasPrefix(s, ".") && !strings.HasPrefix(s, "/") {
				s = "./" + s
			}
			return s
		}
	}
	if d != nil && d.standalonePath != "" {
		if rel, err := filepath.Rel(filepath.Dir(d.standalonePath), absFile); err == nil {
			s := filepath.ToSlash(rel)
			if !strings.HasPrefix(s, ".") && !strings.HasPrefix(s, "/") {
				s = "./" + s
			}
			return s
		}
	}
	return filepath.ToSlash(absFile)
}

// InsertImageFromDisk resolves or copies an image file according to NonSenseLit's
// dual image management policy:
//
//  1. "in-place":
//     - Project-internal images are referenced directly via relative path (NO copy).
//     - External images are copied into the assets directory if ImageCopyExternal
//     is true, or referenced in-place otherwise.
//  2. "assets":
//     - Copies into ./assets, ${filename}.assets, or project-root /assets with
//     smart deduplication (reuses file if already inside target dir or if an
//     existing file in target dir has identical SHA-256 content).
func (a *App) InsertImageFromDisk(d *document, srcPath string) (string, error) {
	absSrc, err := filepath.Abs(srcPath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absSrc)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("image path is a directory: %s", absSrc)
	}

	mode := prefs.ImageInsertInPlace
	copyExternal := true
	if a.prefs != nil {
		mode = a.prefs.EffectiveImageInsertMode()
		copyExternal = a.prefs.ImageCopyExternal
	}

	if mode == prefs.ImageInsertInPlace {
		if d != nil && d.rel != "" && a.projectRoot != "" {
			if rel, inside, err := vault.RelWithin(a.projectRoot, absSrc); err == nil && inside {
				// Project-internal image: reference directly by relative path, zero copy!
				return vault.RelFromDoc(d.rel, rel)
			}
			if !copyExternal {
				return a.docRelativeURL(d, absSrc), nil
			}
			return a.copyImageIntoDir(d, absSrc, nil, a.targetAssetsDiskDir(d))
		}
		if d != nil && d.standalonePath != "" {
			docDir := filepath.Dir(d.standalonePath)
			if _, inside, err := vault.RelWithin(docDir, absSrc); err == nil && inside {
				return a.docRelativeURL(d, absSrc), nil
			}
			if !copyExternal {
				return a.docRelativeURL(d, absSrc), nil
			}
			return a.copyImageIntoDir(d, absSrc, nil, a.targetAssetsDiskDir(d))
		}
		if !copyExternal {
			return filepath.ToSlash(absSrc), nil
		}
		return a.copyImageIntoDir(d, absSrc, nil, a.targetAssetsDiskDir(d))
	}

	// "assets" mode: place into configured assets directory with smart dedup.
	return a.copyImageIntoDir(d, absSrc, nil, a.targetAssetsDiskDir(d))
}

// InsertPastedImage persists pasted clipboard PNG bytes following the active
// clipboard fallback policy ("assets" vs "same-dir" in in-place mode) with
// smart SHA-256 deduplication.
func (a *App) InsertPastedImage(d *document, pngBytes []byte) (string, error) {
	if len(pngBytes) == 0 {
		return "", errors.New("empty pasted image")
	}
	mode := prefs.ImageInsertInPlace
	fallback := prefs.ImageClipboardAssets
	if a.prefs != nil {
		mode = a.prefs.EffectiveImageInsertMode()
		fallback = a.prefs.EffectiveImageClipboardFallback()
	}

	var targetDir string
	if mode == prefs.ImageInsertInPlace && fallback == prefs.ImageClipboardSameDir {
		if d != nil && d.rel != "" && a.projectRoot != "" {
			targetDir = filepath.Dir(filepath.Join(a.projectRoot, filepath.FromSlash(d.rel)))
		} else if d != nil && d.standalonePath != "" {
			targetDir = filepath.Dir(d.standalonePath)
		} else {
			targetDir = a.untitledImagesDir()
		}
	} else {
		targetDir = a.targetAssetsDiskDir(d)
	}

	stamp := time.Now().Format("20060102-150405")
	sum := sha256.Sum256(pngBytes)
	suggested := fmt.Sprintf("paste-%s-%s.png", stamp, hex.EncodeToString(sum[:3]))
	return a.copyImageIntoDir(d, "", pngBytes, targetDir, suggested)
}

func (a *App) copyImageIntoDir(d *document, srcPath string, raw []byte, targetDir string, suggestedName ...string) (string, error) {
	absTargetDir, err := filepath.Abs(targetDir)
	if err != nil {
		return "", err
	}

	// Smart dedup #1: if srcPath is already inside targetDir, reuse directly without copying!
	if srcPath != "" {
		absSrc, err := filepath.Abs(srcPath)
		if err == nil {
			if _, inside, err := vault.RelWithin(absTargetDir, absSrc); err == nil && inside {
				return a.docRelativeURL(d, absSrc), nil
			}
		}
		if raw == nil {
			raw, err = os.ReadFile(srcPath)
			if err != nil {
				return "", err
			}
		}
	}

	if err := os.MkdirAll(absTargetDir, 0o755); err != nil {
		return "", err
	}

	// Smart dedup #2: check if targetDir already contains an identical file by size + SHA-256.
	srcHash := sha256.Sum256(raw)
	if entries, err := os.ReadDir(absTargetDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			info, err := ent.Info()
			if err != nil || info.Size() != int64(len(raw)) {
				continue
			}
			candPath := filepath.Join(absTargetDir, ent.Name())
			if existing, err := os.ReadFile(candPath); err == nil {
				if sha256.Sum256(existing) == srcHash {
					return a.docRelativeURL(d, candPath), nil
				}
			}
		}
	}

	baseName := "image.png"
	if len(suggestedName) > 0 && suggestedName[0] != "" {
		baseName = suggestedName[0]
	} else if srcPath != "" {
		baseName = filepath.Base(srcPath)
	}
	ext := strings.ToLower(filepath.Ext(baseName))
	if ext == "" {
		ext = ".png"
	}
	stem := vault.SanitizeName(strings.TrimSuffix(baseName, filepath.Ext(baseName)))
	if stem == "" {
		stem = "image"
	}

	dstPath := uniqueFilePath(absTargetDir, stem, ext)
	if err := fsutil.WriteFileAtomic(dstPath, raw, 0o644); err != nil {
		return "", err
	}
	return a.docRelativeURL(d, dstPath), nil
}

func uniqueFilePath(dir, stem, ext string) string {
	cand := filepath.Join(dir, stem+ext)
	if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
		return cand
	}
	for i := 2; i < 10000; i++ {
		cand = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

func (a *App) insertImageBlocksAt(d *document, urls []string, at int) {
	if d == nil || d.ed == nil || len(urls) == 0 {
		return
	}
	blocks := make([]*docmodel.Block, 0, len(urls))
	for _, u := range urls {
		b := docmodel.NewBlock("image", "")
		b.URL = u
		blocks = append(blocks, b)
	}
	if at >= 0 {
		d.ed.InsertAt(at, blocks...)
	} else {
		for _, b := range blocks {
			d.ed.Insert(b)
		}
	}
	if len(blocks) > 0 {
		d.ed.FocusInsertedImage(blocks[len(blocks)-1].ID)
	}
	a.scheduleAutosave(d)
	a.modelChanged()
}

func (a *App) handleDroppedFiles(d *document, paths []string, at int) {
	if d == nil || len(paths) == 0 {
		return
	}
	var urls []string
	for _, p := range paths {
		if !isImageExt(filepath.Ext(p)) {
			continue
		}
		u, err := a.InsertImageFromDisk(d, p)
		if err != nil {
			a.notifyError("插入图片失败：%v", err)
			continue
		}
		urls = append(urls, u)
	}
	if len(urls) > 0 {
		a.insertImageBlocksAt(d, urls, at)
	}
}

func (a *App) handlePastedImage(d *document, pngBytes []byte) {
	if d == nil || len(pngBytes) == 0 {
		return
	}
	u, err := a.InsertPastedImage(d, pngBytes)
	if err != nil {
		a.notifyError("粘贴图片失败：%v", err)
		return
	}
	a.insertImageBlocksAt(d, []string{u}, -1)
}

func (a *App) pickImagesDialog(d *document, at int) {
	if d == nil || a.disableNativeDialog {
		return
	}
	defaultDir := a.defaultDialogDir()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       i18n.T("插入图片"),
			DefaultPath: defaultDir,
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{Name: i18n.T("图片"), Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnMain(func() {
			a.handleDroppedFiles(d, paths, at)
		})
	}()
}

// Async image decode & cache.

func (a *App) clearImageCache() {
	a.imagesMu.Lock()
	clear(a.images)
	a.imagesMu.Unlock()
}

func (a *App) invalidateImagePath(diskPath string) {
	clean := filepath.Clean(diskPath)
	a.imagesMu.Lock()
	delete(a.images, clean)
	a.imagesMu.Unlock()
}

func (a *App) probeImage(d *document, src string) editor.ImageResource {
	if isDataImageURL(src) {
		key := dataImageCacheKey(src)
		a.imagesMu.Lock()
		if ent, ok := a.images[key]; ok {
			res := ent.res
			a.imagesMu.Unlock()
			return res
		}
		a.imagesMu.Unlock()
		return editor.ImageResource{Loading: true, Deferred: true}
	}
	if isRemoteImageURL(src) {
		key := a.remoteCachePath(src)
		a.imagesMu.Lock()
		if ent, ok := a.images[key]; ok {
			res := ent.res
			a.imagesMu.Unlock()
			return res
		}
		a.imagesMu.Unlock()
		return editor.ImageResource{Loading: true, Deferred: true}
	}
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok {
		return editor.ImageResource{Problem: editor.ImageInvalid}
	}
	a.imagesMu.Lock()
	if ent, ok := a.images[full]; ok {
		res := ent.res
		a.imagesMu.Unlock()
		return res
	}
	a.imagesMu.Unlock()
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		return editor.ImageResource{Problem: editor.ImageMissing, Local: true}
	}
	res := editor.ImageResource{Loading: true, Deferred: true, Local: true}
	if w, h, ok := probeImageHeader(full); ok {
		res.Width, res.Height = w, h
	}
	return res
}

func (a *App) loadImage(d *document, src string) editor.ImageResource {
	if isDataImageURL(src) {
		key := dataImageCacheKey(src)
		a.imagesMu.Lock()
		if ent, ok := a.images[key]; ok {
			res := ent.res
			a.imagesMu.Unlock()
			return res
		}
		a.imagesMu.Unlock()
		res := decodeDataImageURL(src)
		a.imagesMu.Lock()
		a.images[key] = &imageEntry{key: key, res: res}
		a.imagesMu.Unlock()
		return res
	}
	if isRemoteImageURL(src) {
		return a.loadRemoteImage(d, src)
	}
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok {
		return editor.ImageResource{Problem: editor.ImageInvalid}
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return editor.ImageResource{Problem: editor.ImageMissing, Local: true}
	}
	modNano, size := info.ModTime().UnixNano(), info.Size()

	a.imagesMu.Lock()
	ent, exists := a.images[full]
	if exists && ent.modNano == modNano && ent.size == size {
		res := ent.res
		a.imagesMu.Unlock()
		return res
	}

	// Headless / test mode (no mainThread pump): decode synchronously so
	// screenshots and unit tests render images deterministically on frame 1!
	if a.mainThread == nil {
		a.imagesMu.Unlock()
		res := decodeLocalImageFile(full)
		a.imagesMu.Lock()
		a.images[full] = &imageEntry{key: full, modNano: modNano, size: size, res: res}
		a.imagesMu.Unlock()
		return res
	}

	if exists && ent.loading {
		res := ent.res
		a.imagesMu.Unlock()
		return res
	}

	placeholder := editor.ImageResource{Loading: true, Local: true}
	if w, h, ok := probeImageHeader(full); ok {
		placeholder.Width, placeholder.Height = w, h
	}
	a.images[full] = &imageEntry{key: full, modNano: modNano, size: size, res: placeholder, loading: true}
	a.imagesMu.Unlock()

	go func() {
		a.imageDecodeSem <- struct{}{}
		res := decodeLocalImageFile(full)
		<-a.imageDecodeSem
		a.imagesMu.Lock()
		a.images[full] = &imageEntry{key: full, modNano: modNano, size: size, res: res, loading: false}
		a.imagesMu.Unlock()
		a.runOnMain(func() {
			if d != nil && d.ed != nil {
				d.ed.InvalidateImage(src)
			}
			if a.doc != nil && a.doc.ed != nil && a.doc != d {
				a.doc.ed.InvalidateImage(src)
			}
			a.modelChanged()
		})
	}()

	return placeholder
}

func probeImageHeader(full string) (int, int, bool) {
	f, err := os.Open(full)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

func decodeLocalImageFile(full string) editor.ImageResource {
	raw, err := os.ReadFile(full)
	if err != nil {
		return editor.ImageResource{Problem: editor.ImageUnreadable, Local: true}
	}
	return decodeImageBytes(raw, strings.ToLower(filepath.Ext(full)), true)
}

func decodeImageBytes(raw []byte, ext string, local bool) editor.ImageResource {
	if isSVGPayload(raw, ext) {
		return decodeSVGBytes(raw, local)
	}
	if ext == ".gif" || imagecodec.IsAnimatedWebP(raw) {
		if anim, ok := editor.DecodeAnimation(raw); ok {
			anim.Local = local
			anim.LoadedAt = time.Now()
			return anim
		}
	}
	img, _, err := imagecodec.Decode(bytes.NewReader(raw))
	if err != nil {
		return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}
	}
	bm := ui.NewBitmap(img)
	w, h := bm.Size()
	return editor.ImageResource{
		Bitmap:   bm,
		Width:    w,
		Height:   h,
		LoadedAt: time.Now(),
		Local:    local,
	}
}

func (a *App) remoteCachePath(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return filepath.Join(a.remoteCacheDir, hex.EncodeToString(sum[:16])+".img")
}

func (a *App) loadRemoteImage(d *document, rawURL string) editor.ImageResource {
	return a.fetchRemoteImage(d, rawURL, false)
}

func (a *App) refreshRemoteImage(d *document, rawURL string) {
	if !isRemoteImageURL(rawURL) {
		return
	}
	res := a.fetchRemoteImage(d, rawURL, true)
	if !res.HasVisual() && d != nil && d.ed != nil {
		d.ed.InvalidateImage(rawURL)
	}
}

func (a *App) fetchRemoteImage(d *document, rawURL string, forceRefresh bool) editor.ImageResource {
	cachePath := a.remoteCachePath(rawURL)
	a.imagesMu.Lock()
	existing, hasExisting := a.images[cachePath]
	if !forceRefresh && hasExisting {
		res := existing.res
		a.imagesMu.Unlock()
		return res
	}
	if a.mainThread == nil {
		if forceRefresh {
			delete(a.images, cachePath)
			a.imagesMu.Unlock()
			_ = os.Remove(cachePath)
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		a.imagesMu.Unlock()
		return editor.ImageResource{Problem: editor.ImageRemote}
	}
	var prevRes editor.ImageResource
	if hasExisting && existing.res.HasVisual() {
		prevRes = existing.res
	}
	a.imageFetchGen++
	gen := a.imageFetchGen
	placeholder := editor.ImageResource{Loading: true}
	if forceRefresh && prevRes.HasVisual() {
		// Keep showing the last rendered badge/image smoothly while re-fetching
		// in the background so manual reload never flickers or blanks offline.
		placeholder = prevRes
	}
	a.images[cachePath] = &imageEntry{key: cachePath, res: placeholder, loading: true, gen: gen}
	a.imagesMu.Unlock()

	client := a.remoteHTTPClient()
	go func() {
		a.imageDecodeSem <- struct{}{}
		defer func() { <-a.imageDecodeSem }()
		var data []byte
		ext := ""
		if u, err := url.Parse(rawURL); err == nil {
			ext = strings.ToLower(filepath.Ext(u.Path))
		}
		if !forceRefresh {
			if cached, err := os.ReadFile(cachePath); err == nil && len(cached) > 0 {
				data = cached
			}
		}
		if len(data) == 0 {
			req, reqErr := http.NewRequest(http.MethodGet, rawURL, nil)
			if reqErr == nil {
				req.Header.Set("User-Agent", "NonSenseLit/"+Version+" (+https://github.com/KHWLGH/NonSenseLit)")
				req.Header.Set("Accept", "image/svg+xml,image/webp,image/png,image/jpeg,image/gif,image/*,*/*;q=0.8")
				if forceRefresh {
					req.Header.Set("Cache-Control", "no-cache")
					req.Header.Set("Pragma", "no-cache")
				}
				resp, err := client.Do(req)
				if err == nil && resp != nil {
					defer resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						if ct := strings.ToLower(resp.Header.Get("Content-Type")); strings.Contains(ct, "svg") {
							ext = ".svg"
						}
						if b, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20)); err == nil && len(b) > 0 {
							data = b
							_ = os.MkdirAll(a.remoteCacheDir, 0o755)
							_ = fsutil.WriteFileAtomic(cachePath, b, 0o644)
						}
					}
				}
			}
		}
		var res editor.ImageResource
		switch {
		case len(data) > 0:
			res = decodeImageBytes(data, ext, false)
		case forceRefresh && prevRes.HasVisual():
			res = prevRes
		case forceRefresh:
			if cached, err := os.ReadFile(cachePath); err == nil && len(cached) > 0 {
				res = decodeImageBytes(cached, ext, false)
			} else {
				res = editor.ImageResource{Problem: editor.ImageRemote}
			}
		default:
			res = editor.ImageResource{Problem: editor.ImageRemote}
		}
		a.imagesMu.Lock()
		if cur, ok := a.images[cachePath]; !ok || cur.gen <= gen {
			a.images[cachePath] = &imageEntry{key: cachePath, res: res, loading: false, gen: gen}
		}
		a.imagesMu.Unlock()
		a.runOnMain(func() {
			if d != nil && d.ed != nil {
				d.ed.InvalidateImage(rawURL)
			}
			if a.doc != nil && a.doc.ed != nil && a.doc != d {
				a.doc.ed.InvalidateImage(rawURL)
			}
			if forceRefresh && a.host != nil {
				for _, w := range a.host.windows {
					if w == nil || w.closed || w == a {
						continue
					}
					win := w
					win.runOnMain(func() {
						win.invalidateImagePath(cachePath)
						if win.doc != nil && win.doc.ed != nil {
							win.doc.ed.InvalidateImage(rawURL)
						}
						win.modelChanged()
					})
				}
			}
			a.modelChanged()
		})
	}()

	return placeholder
}

func collectDocumentImageURLs(d *document) (localURLs, remoteURLs []string) {
	if d == nil || d.ed == nil || d.ed.Doc == nil {
		return nil, nil
	}
	seenLocal := make(map[string]bool)
	seenRemote := make(map[string]bool)
	add := func(raw string) {
		s := strings.TrimSpace(raw)
		if s == "" || isDataImageURL(s) {
			return
		}
		if isRemoteImageURL(s) {
			if !seenRemote[s] {
				seenRemote[s] = true
				remoteURLs = append(remoteURLs, s)
			}
			return
		}
		if !seenLocal[s] {
			seenLocal[s] = true
			localURLs = append(localURLs, s)
		}
	}
	add(d.ed.Doc.Cover)
	var walk func([]*docmodel.Block)
	walk = func(blocks []*docmodel.Block) {
		for _, b := range blocks {
			if b == nil {
				continue
			}
			if b.Kind == "image" {
				add(b.URL)
				add(b.DarkURL)
			}
			for i := range b.Runs {
				if b.Runs[i].IsImage() {
					add(b.Runs[i].Image.URL)
					add(b.Runs[i].Image.DarkURL)
				}
			}
			if len(b.Children) > 0 {
				walk(b.Children)
			}
		}
	}
	walk(d.ed.Doc.Blocks)
	return localURLs, remoteURLs
}

// refreshDocumentImages invalidates cached local images and triggers forced
// no-cache re-fetches for all remote HTTP(S) images (such as dynamic Shields.io
// badges) referenced by d, returning the number of remote URLs queued.
func (a *App) refreshDocumentImages(d *document) int {
	if d == nil || d.ed == nil {
		return 0
	}
	localURLs, remoteURLs := collectDocumentImageURLs(d)
	for _, src := range localURLs {
		if full, ok := a.resolveImageDiskPath(d, src); ok {
			a.invalidateImagePath(full)
		}
		d.ed.InvalidateImage(src)
	}
	for _, src := range remoteURLs {
		a.refreshRemoteImage(d, src)
	}
	return len(remoteURLs)
}

func (a *App) loadRawImage(d *document, src string) image.Image {
	raw, ext := a.readImageRawBytes(d, src)
	if len(raw) == 0 {
		return nil
	}
	if isSVGPayload(raw, ext) {
		// Let pure vector SVGs render at target print resolution via rasterizeSVGForPDF,
		// while returning composited pixels directly for SVGs with embedded raster <image>.
		if prep, err := imagecodec.PrepareSVG(raw); err == nil && len(prep.Rasters) > 0 {
			return compositePreparedSVG(prep, false)
		}
		return nil
	}
	img, _, err := imagecodec.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return img
}

func (a *App) readImageRawBytes(d *document, src string) ([]byte, string) {
	if isDataImageURL(src) {
		mime, data, ok := imagecodec.DecodeDataURI(src)
		if !ok {
			return nil, ""
		}
		return data, mimeToImageExt(mime)
	}
	if isRemoteImageURL(src) {
		raw, err := os.ReadFile(a.remoteCachePath(src))
		if err != nil {
			return nil, ""
		}
		ext := ""
		if u, err := url.Parse(src); err == nil {
			ext = strings.ToLower(filepath.Ext(u.Path))
		}
		return raw, ext
	}
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok {
		return nil, ""
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, ""
	}
	return raw, strings.ToLower(filepath.Ext(full))
}

// Editor image context menu callbacks.

func (a *App) canOverwriteImage(d *document, src string) bool {
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok || full == "" {
		return false
	}
	info, err := os.Stat(full)
	return err == nil && !info.IsDir()
}

func (a *App) revealImage(d *document, src string) {
	if full, ok := a.resolveImageDiskPath(d, src); ok {
		a.revealPath(full)
	}
}

func (a *App) openImageExternal(d *document, src string) {
	if isRemoteImageURL(src) {
		a.openExternalURL(src)
		return
	}
	if full, ok := a.resolveImageDiskPath(d, src); ok && !a.disableNativeDialog {
		_ = mygo.Shell.OpenPath(full)
	}
}

func (a *App) reloadImage(d *document, src string) {
	if isDataImageURL(src) {
		a.invalidateImagePath(dataImageCacheKey(src))
		if d != nil && d.ed != nil {
			d.ed.InvalidateImage(src)
		}
		a.modelChanged()
		return
	}
	if isRemoteImageURL(src) {
		a.refreshRemoteImage(d, src)
		a.modelChanged()
		return
	}
	if full, ok := a.resolveImageDiskPath(d, src); ok {
		a.invalidateImagePath(full)
	}
	if d != nil && d.ed != nil {
		d.ed.InvalidateImage(src)
	}
	a.modelChanged()
}

func (a *App) copyImage(d *document, src string) {
	img := a.loadRawImage(d, src)
	if img == nil {
		if raw, ext := a.readImageRawBytes(d, src); len(raw) > 0 && isSVGPayload(raw, ext) {
			if rgba, _, _ := rasterizeSVGBytes(raw, false); rgba != nil {
				img = rgba
			}
		}
	}
	if img == nil {
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return
	}
	_ = mygo.Clipboard.WriteImage(buf.Bytes())
	a.notify("已复制图片到剪贴板")
}

func (a *App) saveImageAsDialog(d *document, src string) {
	if a.disableNativeDialog {
		return
	}
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok {
		return
	}
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       i18n.T("图片另存为"),
			DefaultPath: filepath.Base(full),
		})
		if err != nil || dst == "" {
			return
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return
		}
		if err := fsutil.WriteFileAtomic(dst, raw, 0o644); err != nil {
			a.runOnMain(func() { a.notifyError("保存图片失败：%v", err) })
		}
	}()
}

func (a *App) replaceImageDialog(d *document, id, oldURL string) {
	if d == nil || a.disableNativeDialog {
		return
	}
	defaultDir := a.defaultDialogDir()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       i18n.T("替换图片"),
			DefaultPath: defaultDir,
			Filters:     []mygo.FileFilter{{Name: i18n.T("图片"), Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnMain(func() {
			next, err := a.InsertImageFromDisk(d, paths[0])
			if err != nil {
				a.notifyError("替换图片失败：%v", err)
				return
			}
			if d.ed != nil {
				d.ed.ReplaceImage(id, oldURL, next)
			}
			a.scheduleAutosave(d)
			a.modelChanged()
		})
	}()
}

func (a *App) replaceInlineImageDialog(d *document, at int, oldURL string) {
	if d == nil || a.disableNativeDialog {
		return
	}
	defaultDir := a.defaultDialogDir()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       i18n.T("替换行内图片"),
			DefaultPath: defaultDir,
			Filters:     []mygo.FileFilter{{Name: i18n.T("图片"), Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnMain(func() {
			next, err := a.InsertImageFromDisk(d, paths[0])
			if err != nil {
				a.notifyError("替换图片失败：%v", err)
				return
			}
			if d.ed != nil {
				d.ed.ReplaceInlineImage(at, oldURL, next)
			}
			a.scheduleAutosave(d)
			a.modelChanged()
		})
	}()
}

func (a *App) downloadRemoteImageLocal(d *document, id string, inlineAt int, rawURL string) {
	if d == nil || !isRemoteImageURL(rawURL) {
		return
	}
	go func() {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Get(rawURL)
		if err != nil || resp == nil {
			a.runOnMain(func() { a.notifyError("下载图片失败") })
			return
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
		if err != nil || len(data) == 0 {
			a.runOnMain(func() { a.notifyError("下载图片失败") })
			return
		}
		ext := filepath.Ext(rawURL)
		if i := strings.IndexByte(ext, '?'); i >= 0 {
			ext = ext[:i]
		}
		if !isImageExt(ext) {
			ext = ".png"
		}
		a.runOnMain(func() {
			next, err := a.copyImageIntoDir(d, "", data, a.targetAssetsDiskDir(d), "downloaded"+ext)
			if err != nil {
				a.notifyError("保存本地图片失败：%v", err)
				return
			}
			if d.ed != nil {
				if inlineAt >= 0 {
					d.ed.ReplaceInlineImage(inlineAt, rawURL, next)
				} else {
					d.ed.ReplaceImage(id, rawURL, next)
				}
			}
			a.scheduleAutosave(d)
			a.modelChanged()
		})
	}()
}

func (a *App) trashImageFile(d *document, src string) bool {
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok {
		return false
	}
	if err := a.trashPath(full); err != nil {
		return false
	}
	a.invalidateImagePath(full)
	return true
}

func (a *App) cropImage(d *document, id, src string, r image.Rectangle, overwrite bool) {
	img := a.loadRawImage(d, src)
	if img == nil {
		return
	}
	b := r.Intersect(img.Bounds())
	if b.Empty() {
		return
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	a.writeModifiedImage(d, id, -1, src, dst, overwrite)
}

func (a *App) transformImage(d *document, id string, inlineAt int, src string, op editor.ImageTransform) {
	img := a.loadRawImage(d, src)
	if img == nil {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	switch op {
	case editor.ImageRotateCW:
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(h-1-y, x, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	case editor.ImageRotateCCW:
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(y, w-1-x, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	case editor.ImageRotate180:
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(w-1-x, h-1-y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	case editor.ImageFlipH:
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(w-1-x, y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	case editor.ImageFlipV:
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(x, h-1-y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	default:
		return
	}
	a.writeModifiedImage(d, id, inlineAt, src, dst, true)
}

func (a *App) writeModifiedImage(d *document, id string, inlineAt int, src string, img image.Image, overwrite bool) {
	full, ok := a.resolveImageDiskPath(d, src)
	ext := ".png"
	if ok {
		ext = strings.ToLower(filepath.Ext(full))
	}
	var buf bytes.Buffer
	if ext == ".jpg" || ext == ".jpeg" {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
			return
		}
	} else {
		ext = ".png"
		if err := png.Encode(&buf, img); err != nil {
			return
		}
	}
	if overwrite && ok {
		if err := fsutil.WriteFileAtomic(full, buf.Bytes(), 0o644); err != nil {
			return
		}
		a.invalidateImagePath(full)
		if d != nil && d.ed != nil {
			d.ed.InvalidateImage(src)
		}
		a.modelChanged()
		return
	}
	next, err := a.copyImageIntoDir(d, "", buf.Bytes(), a.targetAssetsDiskDir(d), "edited"+ext)
	if err != nil {
		return
	}
	if d != nil && d.ed != nil {
		if inlineAt >= 0 {
			d.ed.ReplaceInlineImage(inlineAt, src, next)
		} else {
			d.ed.ReplaceImage(id, src, next)
		}
	}
	a.scheduleAutosave(d)
	a.modelChanged()
}
