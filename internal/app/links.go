package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/fuzzy"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
)

// Standard Markdown relative links (NO [[wikilinks]]):
//   - Same-doc anchor:       [sec](#heading-slug)
//   - Relative Markdown:     [doc](./other.md) or [sec](../sub/other.md#heading)
//   - External URI:          https://..., mailto:..., etc.

func isExternalURI(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	lower := strings.ToLower(s)
	for _, prefix := range []string{"http://", "https://", "mailto:", "tel:", "ftp://", "file://", "data:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func splitLinkAnchor(raw string) (pathPart, anchor string, hasAnchor bool) {
	pathPart, anchor, hasAnchor = strings.Cut(strings.TrimSpace(raw), "#")
	if unesc, err := url.PathUnescape(pathPart); err == nil {
		pathPart = unesc
	}
	if unesc, err := url.PathUnescape(anchor); err == nil {
		anchor = unesc
	}
	return pathPart, anchor, hasAnchor
}

func joinLinkAnchor(pathPart, anchor string, hasAnchor bool) string {
	if !hasAnchor {
		return pathPart
	}
	return pathPart + "#" + anchor
}

// followLink handles clicking a Markdown link in the active document.
func (a *App) followLink(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	if isExternalURI(raw) {
		a.openExternalURL(raw)
		return
	}

	pathPart, anchor, hasAnchor := splitLinkAnchor(raw)

	// Same-document heading jump: #heading
	if pathPart == "" && hasAnchor {
		if a.doc != nil && a.doc.ed != nil {
			if a.doc.rel != "" {
				a.pushHistory(historyEntry{rel: a.doc.rel, anchor: anchor})
			}
			if !a.doc.ed.JumpToAnchor(anchor) {
				a.notify("未找到标题锚点：#%s", anchor)
			}
		}
		return
	}

	// Relative Markdown link within or adjacent to the active document's folder.
	if a.projectRoot != "" && a.doc != nil && a.doc.rel != "" {
		targetRel, full, err := vault.ResolveRelative(a.projectRoot, a.doc.rel, pathPart)
		if err == nil {
			if info, statErr := os.Stat(full); statErr == nil && !info.IsDir() {
				if vault.IsMarkdown(targetRel) {
					openTarget := func() error {
						if err := a.openProjectDoc(targetRel, true); err != nil {
							a.notifyError("打开链接失败：%v", err)
							return err
						}
						if hasAnchor && anchor != "" && a.doc != nil && a.doc.ed != nil {
							a.doc.ed.JumpToAnchor(anchor)
							if a.historyIdx >= 0 && a.historyIdx < len(a.history) {
								a.history[a.historyIdx].anchor = anchor
							}
						}
						return nil
					}
					if a.host != nil {
						if existing := a.host.FindWindowByFile(full); existing != nil && existing != a {
							a.host.FocusWindow(existing)
							if hasAnchor && anchor != "" && existing.doc != nil && existing.doc.ed != nil {
								existing.runOnMain(func() {
									existing.doc.ed.JumpToAnchor(anchor)
									existing.modelChanged()
								})
							}
							return
						}
					}
					a.confirmUnsaved(func() { _ = openTarget() })
					return
				}
				a.revealPath(full)
				return
			}
		}
		// Fallback when navigating upward (e.g. "../README.md") outside the initial directory:
		docPath := a.docDiskPath(a.doc)
		if docPath != "" {
			candidate := filepath.Clean(filepath.Join(filepath.Dir(docPath), filepath.FromSlash(pathPart)))
			if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
				if vault.IsMarkdown(candidate) {
					if a.host != nil {
						if existing := a.host.FindWindowByFile(candidate); existing != nil && existing != a {
							a.host.FocusWindow(existing)
							if hasAnchor && anchor != "" && existing.doc != nil && existing.doc.ed != nil {
								existing.runOnMain(func() {
									existing.doc.ed.JumpToAnchor(anchor)
									existing.modelChanged()
								})
							}
							return
						}
					}
					a.confirmUnsaved(func() {
						if err := a.openDocumentFile(candidate); err == nil && hasAnchor && anchor != "" && a.doc != nil && a.doc.ed != nil {
							a.doc.ed.JumpToAnchor(anchor)
						}
					})
					return
				}
				a.revealPath(candidate)
				return
			}
		}
		a.notify("找不到目标文件：%s", pathPart)
		return
	}

	// Standalone file relative link.
	if a.doc != nil && a.doc.standalonePath != "" {
		baseDir := filepath.Dir(a.doc.standalonePath)
		candidate := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(pathPart)))
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			if vault.IsMarkdown(candidate) {
				if a.host != nil {
					if existing := a.host.FindWindowByFile(candidate); existing != nil && existing != a {
						a.host.FocusWindow(existing)
						if hasAnchor && anchor != "" && existing.doc != nil && existing.doc.ed != nil {
							existing.runOnMain(func() {
								existing.doc.ed.JumpToAnchor(anchor)
								existing.modelChanged()
							})
						}
						return
					}
				}
				a.confirmUnsaved(func() {
					if err := a.openDocumentFile(candidate); err == nil && hasAnchor && anchor != "" && a.doc != nil && a.doc.ed != nil {
						a.doc.ed.JumpToAnchor(anchor)
					}
				})
				return
			}
			a.revealPath(candidate)
			return
		}
		a.notify("找不到目标文件：%s", pathPart)
	}
}

// suggestLinks provides standard relative Markdown path + heading completions
// when typing "](" in the editor (supports fuzzy & Chinese pinyin matching).
func (a *App) suggestLinks(d *document, typed string) []editor.LinkItem {
	const limit = 20
	q := strings.TrimSpace(typed)

	// 1. Same-document heading anchor completion: ](#...
	if strings.HasPrefix(q, "#") {
		if d == nil || d.ed == nil {
			return nil
		}
		headQ := strings.TrimPrefix(q, "#")
		items, _ := a.docOutlineItems(d)
		return scoreOutlineItems(items, "", headQ, limit)
	}

	// 2. Cross-document heading completion: ](other.md#...
	if filePart, headPart, hasHash := strings.Cut(q, "#"); hasHash && a.projectRoot != "" && d != nil && d.rel != "" {
		if targetRel, full, err := vault.ResolveRelative(a.projectRoot, d.rel, filePart); err == nil && vault.IsMarkdown(targetRel) {
			if raw, readErr := os.ReadFile(full); readErr == nil {
				tmp := editor.New(string(raw))
				return scoreOutlineItems(tmp.OutlineItems(), filePart, headPart, limit)
			}
		}
		return nil
	}

	// 3. Relative Markdown files in project (fuzzy + pinyin) + same-doc headings.
	type scored struct {
		item  editor.LinkItem
		score int
	}
	var out []scored

	if a.projectRoot != "" {
		fromRel := ""
		if d != nil {
			fromRel = d.rel
		}
		files := a.projectMarkdownList()
		for _, rel := range files {
			if rel == fromRel {
				continue
			}
			linkPath := rel
			if fromRel != "" {
				if rp, err := vault.RelFromDoc(fromRel, rel); err == nil {
					linkPath = rp
				}
			}
			title := vault.Title(rel)
			sc := 100
			if q != "" {
				s1, ok1 := fuzzy.ScoreWithHint(q, title, linkPath)
				if !ok1 {
					continue
				}
				sc = s1
			}
			out = append(out, scored{
				item: editor.LinkItem{
					Label: title,
					Path:  linkPath,
					Hint:  linkPath,
				},
				score: sc,
			})
		}
	}

	// Also offer current document's headings when query doesn't look like a path traversal.
	if d != nil && d.ed != nil && !strings.Contains(q, "/") {
		items, _ := a.docOutlineItems(d)
		for _, it := range items {
			slug := editor.HeadingAnchorSlug(it.Text)
			if slug == "" {
				continue
			}
			sc := 50
			if q != "" {
				s1, ok1 := fuzzy.ScoreWithHint(q, it.Text, slug)
				if !ok1 {
					continue
				}
				sc = s1 - 10 // slightly below direct file matches on tie
			}
			out = append(out, scored{
				item: editor.LinkItem{
					Label: strings.TrimSpace(it.Text),
					Path:  "#" + slug,
					Hint:  fmt.Sprintf("H%d", it.Level),
				},
				score: sc,
			})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].item.Path < out[j].item.Path
	})
	if len(out) > limit {
		out = out[:limit]
	}
	res := make([]editor.LinkItem, len(out))
	for i := range out {
		res[i] = out[i].item
	}
	return res
}

func scoreOutlineItems(items []editor.OutlineItem, filePrefix, query string, limit int) []editor.LinkItem {
	type scored struct {
		item  editor.LinkItem
		score int
	}
	var out []scored
	for _, it := range items {
		slug := editor.HeadingAnchorSlug(it.Text)
		if slug == "" {
			continue
		}
		sc := 100
		if query != "" {
			s1, ok := fuzzy.ScoreWithHint(query, it.Text, slug)
			if !ok {
				continue
			}
			sc = s1
		}
		out = append(out, scored{
			item: editor.LinkItem{
				Label: strings.TrimSpace(it.Text),
				Path:  filePrefix + "#" + slug,
				Hint:  fmt.Sprintf("H%d", it.Level),
			},
			score: sc,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].score > out[j].score
	})
	if len(out) > limit {
		out = out[:limit]
	}
	res := make([]editor.LinkItem, len(out))
	for i := range out {
		res[i] = out[i].item
	}
	return res
}

// isBroadUserDir reports whether dir is a top-level user folder (Home, Desktop,
// Downloads, Documents, or a filesystem root) where recursive walking would
// crawl unrelated projects; for such folders we only list direct sibling files.
func isBroadUserDir(dir string) bool {
	clean := filepath.Clean(dir)
	if filepath.Dir(clean) == clean {
		return true
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	home = filepath.Clean(home)
	for _, cand := range []string{
		home,
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "Documents"),
	} {
		if strings.EqualFold(clean, filepath.Clean(cand)) {
			return true
		}
	}
	return false
}

func (a *App) projectMarkdownList() []string {
	if a.projectRoot == "" {
		return nil
	}
	if isBroadUserDir(a.projectRoot) {
		entries, err := os.ReadDir(a.projectRoot)
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if vault.IsMarkdown(e.Name()) {
				out = append(out, e.Name())
			}
		}
		sort.Strings(out)
		return out
	}
	list, err := vault.List(a.projectRoot)
	if err != nil {
		return nil
	}
	out := make([]string, len(list))
	for i, d := range list {
		out[i] = d.Path
	}
	return out
}

func remapMovedPath(rel, oldRel, newRel string, isDir bool) (string, bool) {
	if rel == oldRel {
		return newRel, true
	}
	if isDir && strings.HasPrefix(rel, oldRel+"/") {
		return newRel + strings.TrimPrefix(rel, oldRel), true
	}
	return rel, false
}

// rewriteProjectLinksOnMove recomputes:
//  1. Outgoing relative Markdown links inside moved document(s),
//  2. In-place relative image paths inside moved document(s) (WITHOUT moving
//     the user's original image files!), and
//  3. Incoming relative Markdown links across all other project .md files.
func (a *App) rewriteProjectLinksOnMove(oldRel, newRel string, isDir bool, oldDocs []string) int {
	if a.projectRoot == "" || oldRel == newRel {
		return 0
	}

	// Build exact mapping of moved Markdown files: oldDocRel -> newDocRel,
	// and reverse lookup newDocRel -> oldDocRel.
	movedOldToNew := make(map[string]string)
	movedNewToOld := make(map[string]string)
	for _, oldDoc := range oldDocs {
		if dst, ok := remapMovedPath(oldDoc, oldRel, newRel, isDir); ok && dst != oldDoc {
			movedOldToNew[oldDoc] = dst
			movedNewToOld[dst] = oldDoc
		}
	}
	if !isDir && vault.IsMarkdown(oldRel) {
		movedOldToNew[oldRel] = newRel
		movedNewToOld[newRel] = oldRel
	}

	curDocs := a.projectMarkdownList()
	updatedCount := 0

	for _, curRel := range curDocs {
		oldSelfRel, selfMoved := movedNewToOld[curRel]

		rewriteLink := func(raw string) string {
			if raw == "" || isExternalURI(raw) || strings.HasPrefix(raw, "#") {
				return raw
			}
			pathPart, anchor, hasAnchor := splitLinkAnchor(raw)
			if pathPart == "" || strings.HasPrefix(pathPart, "/") {
				return raw
			}

			if selfMoved {
				// First resolve what this link pointed to BEFORE the move.
				targetOldRel, _, err := vault.ResolveRelative(a.projectRoot, oldSelfRel, pathPart)
				if err == nil {
					// If target also moved (e.g. inside the same moved folder),
					// compute relative path between the two new locations.
					if targetNewRel, alsoMoved := movedOldToNew[targetOldRel]; alsoMoved {
						if rp, err := vault.RelFromDoc(curRel, targetNewRel); err == nil {
							if strings.HasPrefix(pathPart, "./") && !strings.HasPrefix(rp, ".") {
								rp = "./" + rp
							}
							return joinLinkAnchor(rp, anchor, hasAnchor)
						}
					}
					// If target was a non-md file inside the moved folder, remap it too.
					if isDir {
						if targetNewRel, insideMovedDir := remapMovedPath(targetOldRel, oldRel, newRel, true); insideMovedDir {
							if rp, err := vault.RelFromDoc(curRel, targetNewRel); err == nil {
								if strings.HasPrefix(pathPart, "./") && !strings.HasPrefix(rp, ".") {
									rp = "./" + rp
								}
								return joinLinkAnchor(rp, anchor, hasAnchor)
							}
						}
					}
				}
				// Otherwise target stayed put: rebase relative path from oldSelfRel -> curRel.
				if rebased, changed := vault.RebaseRelative(oldSelfRel, curRel, pathPart); changed {
					return joinLinkAnchor(rebased, anchor, hasAnchor)
				}
				return raw
			}

			// Document did NOT move: check whether this link targets any moved .md file.
			for oldTarget, newTarget := range movedOldToNew {
				if rebased, changed := vault.RebaseTargetMove(curRel, oldTarget, newTarget, pathPart); changed {
					return joinLinkAnchor(rebased, anchor, hasAnchor)
				}
			}
			return raw
		}

		// For moved documents, also rebase in-place relative image URLs WITHOUT
		// moving the user's original image files!
		rewriteImage := func(raw string) string {
			if !selfMoved || raw == "" || isExternalURI(raw) || strings.HasPrefix(raw, "/") {
				return raw
			}
			if isDir {
				// If the image itself lived inside the moved directory, its relative
				// path from the moved doc is unchanged.
				if targetOldRel, _, err := vault.ResolveRelative(a.projectRoot, oldSelfRel, raw); err == nil {
					if _, insideMovedDir := remapMovedPath(targetOldRel, oldRel, newRel, true); insideMovedDir {
						return raw
					}
				}
			}
			if rebased, changed := vault.RebaseRelative(oldSelfRel, curRel, raw); changed {
				return rebased
			}
			return raw
		}

		// Live open document: update in-place through editor API & save.
		if a.doc != nil && a.doc.rel == curRel && a.doc.ed != nil {
			changed := false
			a.doc.ed.RelocateLinks(func(u string) string {
				next := rewriteLink(u)
				if next != u {
					changed = true
				}
				return next
			})
			if selfMoved {
				imgMap := make(map[string]string)
				for _, u := range a.doc.ed.ImageURLs() {
					if next := rewriteImage(u); next != u {
						imgMap[u] = next
					}
				}
				if len(imgMap) > 0 {
					a.doc.ed.RelocateImages(imgMap)
					changed = true
				}
			}
			if changed {
				if a.sourceMode {
					a.syncEditorToSource(a.doc)
				}
				_ = a.saveCurrentSync()
				updatedCount++
			}
			continue
		}

		// On-disk project document: parse, remap links/images, save atomically if changed.
		full, err := vault.Resolve(a.projectRoot, curRel)
		if err != nil {
			continue
		}
		rawBytes, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		src := string(rawBytes)
		le := editor.DetectLineEnding(src)
		parsed := editor.ImportMarkdown(src)
		changed := false
		parsed.MapLinks(func(u string) string {
			next := rewriteLink(u)
			if next != u {
				changed = true
			}
			return next
		})
		if selfMoved {
			parsed.MapImages(func(u string) string {
				next := rewriteImage(u)
				if next != u {
					changed = true
				}
				return next
			})
		}
		if !changed {
			continue
		}
		out := editor.ExportMarkdownWithLineEnding(parsed, le)
		if err := fsutil.WriteFileAtomic(full, []byte(out), 0o644); err == nil {
			updatedCount++
		}
	}

	return updatedCount
}
