package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/search"
	"github.com/KHWLGH/NonSenseLit/internal/uimenu"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) searchCacheFilePath() string {
	if a.cfg.ConfigDir == "" || a.projectRoot == "" {
		return ""
	}
	clean := filepath.Clean(a.projectRoot)
	if runtime.GOOS == "windows" {
		clean = strings.ToLower(clean)
	}
	sum := sha256.Sum256([]byte(clean))
	return filepath.Join(a.cfg.ConfigDir, "cache", "search", hex.EncodeToString(sum[:12])+".bin")
}

func (a *App) resetSearchIndex() {
	a.searchMu.Lock()
	a.searchIx = nil
	a.searchRescanPending = false
	a.searchMu.Unlock()
}

func (a *App) loadSearchCache() {
	p := a.searchCacheFilePath()
	if p == "" {
		return
	}
	if ix, err := search.LoadCache(p); err == nil && ix != nil {
		a.searchMu.Lock()
		a.searchIx = ix
		a.searchMu.Unlock()
	}
}

func (a *App) openProjectSearch() {
	if a.projectRoot == "" {
		a.openFind(false)
		return
	}
	a.modal = modalSearch
	a.searchFocusReq = true
	a.refreshSearchSyncIfEmpty()
	a.modelChanged()
}

func (a *App) projectSearchRoots() []search.Root {
	if a.projectRoot == "" {
		return nil
	}
	return []search.Root{{Space: "", Path: a.projectRoot}}
}

func (a *App) refreshSearchSyncIfEmpty() {
	a.searchMu.Lock()
	empty := a.searchIx == nil
	a.searchMu.Unlock()
	if empty {
		a.refreshSearchSync()
	} else {
		a.scheduleSearchRefresh()
	}
}

func (a *App) refreshSearchSync() {
	if a.projectRoot == "" {
		return
	}
	roots := a.projectSearchRoots()
	a.searchMu.Lock()
	prev := a.searchIx
	a.searchMu.Unlock()

	next, _ := search.RefreshToCache(prev, roots, a.searchCacheFilePath(), nil, nil)
	a.searchMu.Lock()
	a.searchIx = next
	a.searchMu.Unlock()
}

func (a *App) scheduleSearchRefresh() {
	if a.projectRoot == "" {
		return
	}
	if a.mainThread == nil {
		a.refreshSearchSync()
		return
	}
	a.searchMu.Lock()
	if a.searchIndexing {
		a.searchRescanPending = true
		a.searchMu.Unlock()
		return
	}
	a.searchIndexing = true
	prev := a.searchIx
	roots := a.projectSearchRoots()
	cachePath := a.searchCacheFilePath()
	a.searchMu.Unlock()

	go func() {
		next, changed := search.RefreshToCache(prev, roots, cachePath, nil, nil)
		a.searchMu.Lock()
		a.searchIx = next
		a.searchIndexing = false
		rescan := a.searchRescanPending
		a.searchRescanPending = false
		a.searchMu.Unlock()
		if changed {
			a.runOnMain(a.modelChanged)
		}
		if rescan {
			a.scheduleSearchRefresh()
		}
	}()
}

func (a *App) liveSearchOverlay() *search.Live {
	if a.doc == nil || a.doc.rel == "" {
		return nil
	}
	return &search.Live{
		Space: "",
		Path:  a.doc.rel,
		Text:  a.serializeDocument(a.doc),
	}
}

// SearchProjectLines returns matching lines across all project Markdown files
// (merging the live unsaved buffer of the active document).
func (a *App) SearchProjectLines(query string, caseSensitive bool, limit int) []search.LineHit {
	if a.projectRoot == "" || strings.TrimSpace(query) == "" {
		return nil
	}
	a.searchMu.Lock()
	ix := a.searchIx
	a.searchMu.Unlock()
	if ix == nil {
		a.refreshSearchSync()
		a.searchMu.Lock()
		ix = a.searchIx
		a.searchMu.Unlock()
	}
	if ix == nil {
		return nil
	}
	return ix.SearchLines(query, caseSensitive, a.liveSearchOverlay(), limit)
}

// ReplaceInProject performs a project-wide search & replace across all matching
// Markdown files and registers a one-step Undo snapshot on the toast bar.
func (a *App) ReplaceInProject(query, replacement string, caseSensitive bool) (filesChanged, totalReplacements int, err error) {
	if a.projectRoot == "" || query == "" {
		return 0, 0, nil
	}
	a.flushPendingSave()
	hits := a.SearchProjectLines(query, caseSensitive, 2000)
	if len(hits) == 0 {
		return 0, 0, nil
	}

	seen := make(map[string]bool)
	var targetRels []string
	for _, h := range hits {
		if !seen[h.Path] {
			seen[h.Path] = true
			targetRels = append(targetRels, h.Path)
		}
	}

	backups := make(map[string][]byte, len(targetRels))
	for _, rel := range targetRels {
		full, resolveErr := vault.Resolve(a.projectRoot, rel)
		if resolveErr != nil {
			continue
		}
		var orig []byte
		if a.doc != nil && a.doc.rel == rel {
			orig = []byte(a.serializeDocument(a.doc))
		} else {
			b, readErr := os.ReadFile(full)
			if readErr != nil {
				continue
			}
			orig = b
		}
		replaced, count := replaceAllString(string(orig), query, replacement, caseSensitive)
		if count == 0 {
			continue
		}
		backups[rel] = orig
		if writeErr := fsutil.WriteFileAtomic(full, []byte(replaced), 0o644); writeErr != nil {
			err = writeErr
			continue
		}
		if a.doc != nil && a.doc.rel == rel {
			info, _ := os.Stat(full)
			a.applyDiskReload(a.doc, []byte(replaced), info)
		} else if a.host != nil {
			a.host.onDocumentFileSaved(a, full)
		}
		filesChanged++
		totalReplacements += count
	}

	if filesChanged > 0 {
		a.refreshSearchSync()
		a.offerUndo(fmt.Sprintf(i18n.T("已在 %d 个文件中替换 %d 处"), filesChanged, totalReplacements), func() {
			for rel, prevBytes := range backups {
				if full, err := vault.Resolve(a.projectRoot, rel); err == nil {
					_ = fsutil.WriteFileAtomic(full, prevBytes, 0o644)
					if a.doc != nil && a.doc.rel == rel {
						info, _ := os.Stat(full)
						a.applyDiskReload(a.doc, prevBytes, info)
					} else if a.host != nil {
						a.host.onDocumentFileSaved(a, full)
					}
				}
			}
			a.refreshSearchSync()
			a.notify(tr("已撤销批量替换", "Undid batch replace"))
		})
	}
	return filesChanged, totalReplacements, err
}

func replaceAllString(src, query, replacement string, caseSensitive bool) (string, int) {
	if query == "" {
		return src, 0
	}
	if caseSensitive {
		n := strings.Count(src, query)
		if n == 0 {
			return src, 0
		}
		return strings.ReplaceAll(src, query, replacement), n
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return src, 0
	}
	count := 0
	out := re.ReplaceAllStringFunc(src, func(_ string) string {
		count++
		return replacement
	})
	return out, count
}

func (a *App) searchModalView() {
	pal := a.palette()
	card := ui.Column().Key("project-search-modal").Style(
		s.Width(640), s.Height(520), s.Radius(10),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Color: pal.shadow}), s.Overflow(s.Clip),
		modalCardTransition,
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(6)),
		s.Exit(s.Opacity(0), s.Scale(0.98), s.Y(4)),
	)
	card.OnClick(func() {})
	card.Children(func() {
		hdr := ui.Column().Style(
			s.Width(s.Fill), s.Padding(14, 16), s.Gap(8),
			s.Background(func() s.Color { a.watchModel(); return a.palette().modalShellBg }),
		)
		hdr.Children(func() {
			row1 := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
			row1.Children(func() {
				iconView(iconSearch, 15, pal.textSubtle)
				inp := uimenu.BoundTextInput(a.searchQuery)
				inp.Key("project-search-input")
				inp.Placeholder(tr("在当前目录文档中搜索…", "Search in folder documents…"))
				inp.Style(
					s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(4, 10),
					s.FontSize(13), s.Radius(6),
					s.Background(pal.paper),
					s.TextColor(pal.text),
				)
				if a.searchFocusReq {
					a.searchFocusReq = false
					inp.AutoFocus()
				}
				inp.OnChange(a.modelChanged)
				a.textInputMenu(inp.Element)

				ui.Dynamic(func() {
					a.watchModel()
					a.zineIconBtn("project-search-case", nil, "Aa", a.searchCase, i18n.T("区分大小写"), func() {
						a.searchCase = !a.searchCase
						a.modelChanged()
					})
					a.zineIconBtn("project-search-toggle-replace", iconArrowLeftRight, "", a.searchReplaceOpen, i18n.T("展开/收起替换"), func() {
						a.searchReplaceOpen = !a.searchReplaceOpen
						a.modelChanged()
					})
					a.zineIconBtn("project-search-close", iconX, "", false, i18n.T("关闭"), a.closeModal)
				})
			})

			ui.Show(func() bool {
				a.watchModel()
				return a.searchReplaceOpen
			}, func() {
				row2 := ui.Row().Key("project-replace-row").Style(
					s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingLeft(23),
					bannerTransition,
					s.Enter(s.Opacity(0), s.Y(-4)),
					s.Exit(s.Opacity(0), s.Y(-3)),
				)
				row2.Children(func() {
					rep := uimenu.BoundTextInput(a.searchReplace)
					rep.Key("project-replace-input")
					rep.Placeholder(i18n.T("替换为…"))
					rep.Style(
						s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(4, 10),
						s.FontSize(13), s.Radius(6),
						s.Background(pal.paper),
						s.TextColor(pal.text),
					)
					a.textInputMenu(rep.Element)

					a.zineSmallBtn("project-replace-all", i18n.T("全部替换"), true, func() {
						_, _, _ = a.ReplaceInProject(a.searchQuery.Peek(), a.searchReplace.Peek(), a.searchCase)
						a.modelChanged()
					})
				})
			})

			ui.Text(func() string {
				a.watchModel()
				q := a.searchQuery.Get()
				if strings.TrimSpace(q) == "" {
					return ""
				}
				hits := a.SearchProjectLines(q, a.searchCase, 300)
				seen := make(map[string]bool)
				for _, h := range hits {
					seen[h.Path] = true
				}
				return fmt.Sprintf(i18n.T("%d 个文件，共 %d 处匹配"), len(seen), len(hits))
			}).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(pal.textSubtle))
		})

		scroll := ui.ScrollView().Key("project-search-results").Style(
			s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8, 10),
		)
		scroll.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				q := a.searchQuery.Get()
				hits := a.SearchProjectLines(q, a.searchCase, 300)

				type fileGroup struct {
					rel  string
					hits []search.LineHit
				}
				var groups []fileGroup
				groupIdx := make(map[string]int)
				for _, h := range hits {
					idx, ok := groupIdx[h.Path]
					if !ok {
						idx = len(groups)
						groupIdx[h.Path] = idx
						groups = append(groups, fileGroup{rel: h.Path})
					}
					groups[idx].hits = append(groups[idx].hits, h)
				}

				if strings.TrimSpace(q) != "" && len(groups) == 0 {
					ui.Row().Style(s.Width(s.Fill), s.Padding(30), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(i18n.T("未找到匹配内容")).Style(s.FontSize(13), s.TextColor(pal.textMuted))
					})
					return
				}
				for _, g := range groups {
					grp := g
					ui.Row().Key("search-grp-"+grp.rel).Style(
						s.Width(s.Fill), s.Padding(8, 6, 4, 6), s.Align(s.Center), s.Gap(6),
					).Children(func() {
						iconView(iconFile, 12.5, pal.accent)
						ui.Text(vault.Title(grp.rel)).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
						ui.Text(grp.rel).Style(s.FontSize(11), s.TextColor(pal.textSubtle), s.MaxLines(1), s.Grow(1))
						ui.Text(fmt.Sprintf("%d", len(grp.hits))).Style(s.FontSize(11), s.TextColor(pal.textMuted))
					})

					for i, h := range grp.hits {
						hit := h
						row := ui.Row().Key(fmt.Sprintf("search-hit-%s-%d-%d", grp.rel, hit.Line, i)).Style(
							s.Width(s.Fill), s.MinHeight(26), s.Padding(4, 10),
							s.Radius(5), s.Align(s.Center), s.Gap(10),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(pal.surfaceHover)),
							controlTransition,
						)
						row.OnClick(func() {
							a.closeModal()
							if a.host != nil && a.projectRoot != "" {
								if full, err := vault.Resolve(a.projectRoot, hit.Path); err == nil {
									if existing := a.host.FindWindowByFile(full); existing != nil && existing != a {
										a.host.FocusWindow(existing)
										existing.runOnMain(func() {
											if existing.doc != nil && existing.doc.ed != nil {
												existing.doc.ed.FindText(q)
											}
											existing.modelChanged()
										})
										return
									}
								}
							}
							a.confirmUnsaved(func() {
								if err := a.openProjectDoc(hit.Path, true); err == nil && a.doc != nil && a.doc.ed != nil {
									a.doc.ed.FindText(q)
								}
							})
						})
						row.Children(func() {
							ui.Text(fmt.Sprintf("L%d", hit.Line)).Style(
								s.Font("monospace"), s.FontSize(11), s.TextColor(pal.textSubtle), s.MinWidth(34),
							)
							ui.Text(strings.TrimSpace(hit.Text)).Style(
								s.FontSize(12.5), s.TextColor(pal.textMuted), s.MaxLines(1), s.Grow(1),
							)
						})
					}
				}
			})
		})
	})
}
