package app

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/merge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openConflictMergeModal(d *document) {
	if d == nil || !d.conflict {
		return
	}
	diskRaw := append([]byte(nil), d.conflictDiskBytes...)
	var diskInfo os.FileInfo
	if full := a.docDiskPath(d); full != "" {
		if latest, err := os.ReadFile(full); err == nil {
			diskRaw = latest
			diskInfo, _ = os.Stat(full)
			d.conflictDiskBytes = append([]byte(nil), latest...)
		}
	}
	ours := a.serializeDocument(d)
	res := merge.ThreeWay(d.baseText, ours, string(diskRaw))
	if !res.HasConflicts {
		// Conflict disappeared (e.g., user edited away overlap or external edit reverted).
		a.handleExternalDiskChange(d, diskRaw, diskInfo, true)
		return
	}
	a.conflictMergeDoc = d
	a.conflictMergeRes = res
	a.conflictMergeDiskRaw = diskRaw
	a.modal = modalConflictMerge
	a.modelChanged()
}

func (a *App) refreshConflictMergeSession(d *document) {
	if d == nil || a.conflictMergeDoc != d {
		return
	}
	diskRaw := append([]byte(nil), d.conflictDiskBytes...)
	ours := a.serializeDocument(d)
	res := merge.ThreeWay(d.baseText, ours, string(diskRaw))
	if !res.HasConflicts {
		a.closeConflictMergeModal()
		return
	}
	a.conflictMergeRes = res
	a.conflictMergeDiskRaw = diskRaw
}

func (a *App) closeConflictMergeModal() {
	a.conflictMergeDoc = nil
	a.conflictMergeRes = nil
	a.conflictMergeDiskRaw = nil
	if a.modal == modalConflictMerge {
		a.modal = modalNone
	}
	a.modelChanged()
}

func (a *App) applyConflictMerge() {
	d := a.conflictMergeDoc
	res := a.conflictMergeRes
	if d == nil || d != a.doc || res == nil {
		a.closeConflictMergeModal()
		return
	}
	if rem := res.UnresolvedCount(); rem > 0 {
		a.notify(tr("还有 %d 处冲突尚未选择保留方式", "%d conflict(s) still need a selection"), rem)
		return
	}

	// Re-verify disk has not changed again while the merge modal was open.
	if full := a.docDiskPath(d); full != "" {
		if curDisk, err := os.ReadFile(full); err == nil && !bytes.Equal(curDisk, a.conflictMergeDiskRaw) {
			d.conflictDiskBytes = append([]byte(nil), curDisk...)
			if info, stErr := os.Stat(full); stErr == nil {
				d.conflictDiskMod = info.ModTime()
				d.conflictDiskSize = info.Size()
			}
			a.refreshConflictMergeSession(d)
			a.notify(tr("磁盘文件刚才再次被外部修改，已刷新对比视图", "Disk file changed externally again; refreshed diff"))
			a.modelChanged()
			return
		}
	}

	mergedLF, ok := res.MergedText()
	if !ok {
		return
	}
	merged := editor.NormalizeLineEndings(mergedLF, d.lineEnding)
	a.applyMergedText(d, merged)
	a.closeConflictMergeModal()
	if err := a.saveCurrentSyncMode(true); err != nil {
		a.notifyError("保存失败：%v", err)
		return
	}
	a.notify(tr("已应用合并结果并保存", "Merged changes saved"))
}

func (a *App) conflictMergeModalView() {
	pal := a.palette()
	card := ui.Column().Key("conflict-merge-modal").Style(
		s.Width(780), s.MaxHeight(600), s.Radius(10),
		s.Background(func() s.Color { a.watchModel(); return a.palette().modalBg }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Color: pal.shadow}),
		s.Overflow(s.Clip),
		modalCardTransition,
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(6)),
		s.Exit(s.Opacity(0), s.Scale(0.98), s.Y(4)),
	)
	card.OnClick(func() {})
	card.Children(func() {
		// Header bar.
		hdr := ui.Row().Key("conflict-merge-header").Style(
			s.Width(s.Fill), s.Padding(13, 18), s.Align(s.Center), s.Gap(10),
			s.Background(func() s.Color { a.watchModel(); return a.palette().modalShellBg }),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		)
		hdr.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				curPal := a.palette()
				res := a.conflictMergeRes
				iconView(iconAlert, 15, curPal.accent)
				titleCol := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2))
				titleCol.Children(func() {
					title := tr("对比与合并外部修改", "Compare & Merge External Changes")
					if a.conflictMergeDoc != nil {
						title += " · " + a.docDisplayTitle(a.conflictMergeDoc)
					}
					ui.Text(title).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(curPal.text), s.MaxLines(1))
					if res != nil {
						autoMerged := max(0, res.ChangedCount-res.ConflictCount)
						summary := fmt.Sprintf(
							tr("%d 处冲突需选择 · %d 处无冲突已自动合并", "%d conflict(s) to resolve · %d non-overlapping change(s) auto-merged"),
							res.ConflictCount, autoMerged,
						)
						ui.Text(summary).Style(s.FontSize(11.5), s.TextColor(curPal.textMuted))
					}
				})

				if res != nil {
					a.zineSmallBtn("conflict-all-ours", tr("全部保留我的", "Keep All Mine"), false, func() {
						res.ResolveAll(merge.ChoiceOurs)
						a.modelChanged()
					})
					a.zineSmallBtn("conflict-all-theirs", tr("全部采用外部", "Use All External"), false, func() {
						res.ResolveAll(merge.ChoiceTheirs)
						a.modelChanged()
					})
				}
				a.zineIconBtn("conflict-modal-close", iconX, "", false, i18n.T("关闭"), a.closeConflictMergeModal)
			})
		})

		// Scrollable diff & conflict hunk list.
		body := ui.ScrollView().Key("conflict-merge-scroll").Style(
			s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14, 18),
		)
		body.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				curPal := a.palette()
				res := a.conflictMergeRes
				if res == nil {
					return
				}
				col := ui.Column().Key("conflict-chunks").Style(s.Width(s.Fill), s.Gap(10))
				col.Children(func() {
					conflictNum := 0
					for idx, ch := range res.Chunks {
						chunkIdx := idx
						chunk := ch
						switch chunk.Kind {
						case merge.ChunkEqual:
							a.conflictEqualChunkView(chunkIdx, chunk.Base, curPal)
						case merge.ChunkOurs:
							a.conflictCleanChangeView(chunkIdx, tr("本地修改（已保留）", "Local edit (kept)"), chunk.Ours, curPal.accentSoft, curPal.accent, curPal)
						case merge.ChunkTheirs:
							a.conflictCleanChangeView(chunkIdx, tr("外部修改（自动合并）", "External edit (auto-merged)"), chunk.Theirs, curPal.success.Alpha(0.11), curPal.success, curPal)
						case merge.ChunkConflict:
							conflictNum++
							a.conflictHunkCardView(chunkIdx, conflictNum, chunk, curPal)
						}
					}
				})
			})
		})

		// Footer actions.
		ftr := ui.Row().Key("conflict-merge-footer").Style(
			s.Width(s.Fill), s.Padding(11, 18), s.Align(s.Center), s.Gap(8),
			s.Background(func() s.Color { a.watchModel(); return a.palette().modalShellBg }),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(func() s.Color { a.watchModel(); return a.palette().hairline }),
		)
		ftr.Children(func() {
			ui.Dynamic(func() {
				a.watchModel()
				curPal := a.palette()
				rem := 0
				if a.conflictMergeRes != nil {
					rem = a.conflictMergeRes.UnresolvedCount()
				}
				hint := tr("所有冲突已解决，点击右侧按钮应用并保存", "All conflicts resolved. Ready to apply & save.")
				hintColor := curPal.success
				if rem > 0 {
					hint = fmt.Sprintf(tr("还有 %d 处冲突待选择", "%d conflict(s) remaining"), rem)
					hintColor = curPal.textMuted
				}
				ui.Text(hint).Style(s.FontSize(12), s.TextColor(hintColor), s.Grow(1))
				a.zineSmallBtn("conflict-cancel", i18n.T("取消"), false, a.closeConflictMergeModal)
				a.zineSmallBtn("conflict-apply", tr("应用合并并保存", "Apply Merge & Save"), rem == 0, a.applyConflictMerge)
			})
		})
	})
}

func (a *App) conflictEqualChunkView(idx int, lines []string, pal zinePalette) {
	if len(lines) == 0 {
		return
	}
	const ctxLines = 2
	col := ui.Column().Key(fmt.Sprintf("conflict-eq-%d", idx)).Style(
		s.Width(s.Fill), s.Padding(4, 10), s.Gap(2),
	)
	col.Children(func() {
		if len(lines) <= ctxLines*2+1 {
			for i, ln := range lines {
				conflictCodeLine(fmt.Sprintf("eq-%d-%d", idx, i), ln, pal.textSubtle)
			}
			return
		}
		for i := 0; i < ctxLines; i++ {
			conflictCodeLine(fmt.Sprintf("eq-head-%d-%d", idx, i), lines[i], pal.textSubtle)
		}
		hidden := len(lines) - ctxLines*2
		ui.Row().Key(fmt.Sprintf("eq-skip-%d", idx)).Style(
			s.Width(s.Fill), s.Padding(3, 6), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Text(fmt.Sprintf(tr("··· 省略 %d 行未变更内容 ···", "··· %d unchanged line(s) omitted ···"), hidden)).Style(
				s.FontSize(11), s.TextColor(pal.textSubtle.Alpha(0.85)),
			)
		})
		for i := len(lines) - ctxLines; i < len(lines); i++ {
			conflictCodeLine(fmt.Sprintf("eq-tail-%d-%d", idx, i), lines[i], pal.textSubtle)
		}
	})
}

func (a *App) conflictCleanChangeView(idx int, badge string, lines []string, fill, badgeFg s.Color, pal zinePalette) {
	box := ui.Column().Key(fmt.Sprintf("conflict-clean-%d", idx)).Style(
		s.Width(s.Fill), s.Radius(7), s.Background(fill),
		s.BorderWidth(1), s.BorderColor(badgeFg.Alpha(0.24)),
		s.Padding(8, 10), s.Gap(4),
	)
	box.Children(func() {
		ui.Text(badge).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(badgeFg))
		if len(lines) == 0 {
			ui.Text(tr("（已删除该区域内容）", "(deleted lines)")).Style(s.FontSize(11.5), s.TextColor(pal.textMuted))
			return
		}
		for i, ln := range lines {
			conflictCodeLine(fmt.Sprintf("clean-%d-%d", idx, i), ln, pal.text)
		}
	})
}

func (a *App) conflictHunkCardView(chunkIdx, conflictNum int, ch merge.Chunk, pal zinePalette) {
	resolved := ch.Choice != merge.ChoiceUnresolved
	borderCol := pal.accent.Alpha(0.55)
	badgeText := tr("待选择", "Unresolved")
	badgeCol := pal.accent
	switch ch.Choice {
	case merge.ChoiceOurs:
		borderCol = pal.success.Alpha(0.45)
		badgeText = tr("已选：保留我的", "Selected: Mine")
		badgeCol = pal.success
	case merge.ChoiceTheirs:
		borderCol = pal.success.Alpha(0.45)
		badgeText = tr("已选：采用外部", "Selected: External")
		badgeCol = pal.success
	case merge.ChoiceBothOursFirst:
		borderCol = pal.success.Alpha(0.45)
		badgeText = tr("已选：两者都保留", "Selected: Both")
		badgeCol = pal.success
	}

	card := ui.Column().Key(fmt.Sprintf("conflict-hunk-%d", chunkIdx)).Style(
		s.Width(s.Fill), s.Radius(8),
		s.Background(pal.paper),
		s.BorderWidth(1), s.BorderColor(borderCol),
		s.Overflow(s.Clip),
	)
	card.Children(func() {
		top := ui.Row().Key(fmt.Sprintf("conflict-hunk-bar-%d", chunkIdx)).Style(
			s.Width(s.Fill), s.Padding(7, 10), s.Align(s.Center), s.Gap(6),
			s.Background(pal.modalShellBg),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.hairline),
		)
		top.Children(func() {
			ui.Text(fmt.Sprintf(tr("冲突 #%d", "Conflict #%d"), conflictNum)).Style(
				s.FontSize(12), s.FontWeight(650), s.TextColor(pal.text),
			)
			ui.Box().Style(
				s.Padding(2, 7), s.Radius(999), s.Background(badgeCol.Alpha(0.14)),
			).Children(func() {
				ui.Text(badgeText).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(badgeCol))
			})
			ui.Spacer()
			a.conflictChoiceBtn(
				fmt.Sprintf("conflict-pick-ours-%d", chunkIdx),
				tr("保留我的", "Keep Mine"),
				ch.Choice == merge.ChoiceOurs,
				func() {
					if a.conflictMergeRes != nil {
						a.conflictMergeRes.Resolve(chunkIdx, merge.ChoiceOurs)
						a.modelChanged()
					}
				},
			)
			a.conflictChoiceBtn(
				fmt.Sprintf("conflict-pick-theirs-%d", chunkIdx),
				tr("采用外部", "Use External"),
				ch.Choice == merge.ChoiceTheirs,
				func() {
					if a.conflictMergeRes != nil {
						a.conflictMergeRes.Resolve(chunkIdx, merge.ChoiceTheirs)
						a.modelChanged()
					}
				},
			)
			a.conflictChoiceBtn(
				fmt.Sprintf("conflict-pick-both-%d", chunkIdx),
				tr("两者都保留", "Keep Both"),
				ch.Choice == merge.ChoiceBothOursFirst,
				func() {
					if a.conflictMergeRes != nil {
						a.conflictMergeRes.Resolve(chunkIdx, merge.ChoiceBothOursFirst)
						a.modelChanged()
					}
				},
			)
		})

		cols := ui.Row().Key(fmt.Sprintf("conflict-hunk-cols-%d", chunkIdx)).Style(
			s.Width(s.Fill), s.Align(s.Stretch),
		)
		cols.Children(func() {
			oursDim := resolved && ch.Choice == merge.ChoiceTheirs
			theirsDim := resolved && ch.Choice == merge.ChoiceOurs
			a.conflictSideColumn(
				fmt.Sprintf("conflict-side-ours-%d", chunkIdx),
				tr("我的修改（编辑器）", "My Edits (Editor)"),
				ch.Ours,
				pal.accentSoft,
				pal.accent,
				oursDim,
				pal,
			)
			ui.Box().Style(s.Width(1), s.Background(pal.hairline))
			a.conflictSideColumn(
				fmt.Sprintf("conflict-side-theirs-%d", chunkIdx),
				tr("外部版本（磁盘）", "External Version (Disk)"),
				ch.Theirs,
				pal.success.Alpha(0.10),
				pal.success,
				theirsDim,
				pal,
			)
		})
	})
}

func (a *App) conflictChoiceBtn(key, label string, active bool, onClick func()) {
	pal := a.palette()
	bg := pal.surface
	fg := pal.text
	hoverBg := pal.surfaceActive
	if active {
		bg = pal.accent
		fg = pal.accentText
		hoverBg = primaryHoverBg(pal)
	}
	el := ui.Row().Key(key).Style(
		s.Align(s.Center), s.Justify(s.Center), s.Height(24), s.PaddingX(9), s.Radius(5),
		s.Background(bg), s.TextColor(fg), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg), s.TextColor(fg)),
		controlTransition,
	)
	el.Role(ui.RoleButton).Label(label)
	el.OnClick(onClick)
	el.Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(550))
	})
}

func (a *App) conflictSideColumn(key, title string, lines []string, tint, hdrFg s.Color, dimmed bool, pal zinePalette) {
	opacity := float32(1)
	if dimmed {
		opacity = 0.45
	}
	col := ui.Column().Key(key).Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0),
		s.Background(tint), s.Padding(8, 10), s.Gap(3),
		s.Opacity(opacity),
		controlTransition,
	)
	col.Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(hdrFg))
		if len(lines) == 0 {
			ui.Text(tr("（空 / 已删除）", "(empty / deleted)")).Style(s.FontSize(11.5), s.TextColor(pal.textSubtle))
			return
		}
		for i, ln := range lines {
			conflictCodeLine(fmt.Sprintf("%s-ln-%d", key, i), ln, pal.text)
		}
	})
}

func conflictCodeLine(key, raw string, color s.Color) {
	txt := merge.FormatDisplayLine(raw)
	if strings.TrimSpace(txt) == "" && txt == "" {
		txt = " "
	}
	ui.Text(txt).Key(key).Style(
		s.Font("monospace"), s.FontSize(12), s.LineHeight(1.45),
		s.TextColor(color), s.Width(s.Fill),
	)
}
