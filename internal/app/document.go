package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/merge"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/uistate"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const autosaveDelay = 700 * time.Millisecond

var errDiskConflict = errors.New("external file modification conflict")

// document represents the single active Markdown document in NonSenseLit.
// It may belong to the open project folder (rel != ""), be a standalone file
// outside a project (standalonePath != ""), or be a brand-new untitled buffer.
type document struct {
	rel            string
	standalonePath string
	untitledName   string
	untitledIndex  int

	ed         *editor.Editor
	lineEnding editor.LineEnding

	diskMod  time.Time
	diskSize int64
	diskHash [32]byte
	baseText string // raw disk text at last load/save/merge baseline (for 3-way merge)

	savedRev    uint64
	sourceDirty bool

	conflict          bool
	missingOnDisk     bool
	conflictDiskBytes []byte
	conflictDiskMod   time.Time
	conflictDiskSize  int64
	pendingDiskCheck  bool // re-run checkDisk once in-flight save or IME composition ends

	saving         bool
	saveSeq        uint64
	lastSavedAt    time.Time
	autosaveCancel func()

	// Source mode (Ctrl+/) state.
	sourceText         *ui.Signal[string]
	sourceArea         *ui.TextAreaElement
	sourceHighlight    *editor.SourceHighlightCache
	sourceMap          *editor.MarkdownSourceMap
	sourceMapText      string
	sourceScroll       uistate.ScrollPosition
	sourceFindOpen     bool
	sourceReplaceOpen  bool
	sourceFindQuery    *ui.Signal[string]
	sourceReplaceQuery *ui.Signal[string]
	sourceFindCase     bool
	sourceMatches      []sourceMatch
	sourceMatchIdx     int
	suppressSourceSync bool
	suppressEditorSync bool
	lastClickSyncSeq   uint64

	// Cached editor.Options so we only rebuild when preferences/theme change.
	cachedOpts      editor.Options
	cachedOptsRev   uint64
	cachedOptsTheme *ui.Theme

	scrollPos uistate.ScrollPosition
}

func (d *document) isUntitled() bool {
	return d == nil || (d.rel == "" && d.standalonePath == "")
}

func (d *document) isEmptyContent() bool {
	if d == nil {
		return true
	}
	if d.sourceDirty && d.sourceText != nil {
		return strings.TrimSpace(d.sourceText.Peek()) == ""
	}
	if d.ed == nil || d.ed.Doc == nil || len(d.ed.Doc.Blocks) == 0 {
		return true
	}
	for _, b := range d.ed.Doc.Blocks {
		if b == nil {
			continue
		}
		switch b.Kind {
		case "paragraph", "title":
			if len(b.Children) > 0 || len(b.Comments) > 0 {
				return false
			}
			for _, r := range b.Runs {
				if r.IsImage() || strings.TrimSpace(r.Text) != "" {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func (d *document) isDirty() bool {
	if d == nil {
		return false
	}
	if d.isUntitled() {
		return !d.isEmptyContent()
	}
	if d.sourceDirty {
		return true
	}
	if d.ed == nil {
		return false
	}
	return d.ed.Revision() != d.savedRev
}

func (d *document) markSaved(raw []byte, info os.FileInfo) {
	if d == nil {
		return
	}
	if d.ed != nil {
		d.savedRev = d.ed.Revision()
	}
	d.sourceDirty = false
	d.diskHash = sha256.Sum256(raw)
	d.baseText = string(raw)
	if info != nil {
		d.diskMod = info.ModTime()
		d.diskSize = info.Size()
	}
	d.conflict = false
	d.missingOnDisk = false
	d.conflictDiskBytes = nil
	d.conflictDiskMod = time.Time{}
	d.conflictDiskSize = 0
	d.lastSavedAt = time.Now()
}

func (a *App) docDiskPath(d *document) string {
	if d == nil {
		return ""
	}
	if d.rel != "" && a.projectRoot != "" {
		if p, err := vault.Resolve(a.projectRoot, d.rel); err == nil {
			return p
		}
	}
	return d.standalonePath
}

func (a *App) docDisplayTitle(d *document) string {
	if d == nil {
		return i18n.T("未命名")
	}
	if d.rel != "" {
		return vault.Title(d.rel)
	}
	if d.standalonePath != "" {
		return vault.Title(filepath.Base(d.standalonePath))
	}
	if d.untitledIndex >= 2 {
		return fmt.Sprintf("%s %d", i18n.T("未命名"), d.untitledIndex)
	}
	if d.untitledName != "" {
		return d.untitledName
	}
	return i18n.T("未命名")
}

// isCleanEmptyUntitled reports whether the window holds a blank, unmodified
// untitled draft that can be reused seamlessly when opening a document.
func (a *App) isCleanEmptyUntitled() bool {
	return a.doc != nil && a.doc.isUntitled() && !a.doc.isDirty() && a.doc.isEmptyContent()
}

// needsUnsavedPrompt reports whether closing or replacing the active document
// requires explicit user confirmation (unresolved external conflict/deletion,
// untitled draft with content, or a dirty saved file when autosave is disabled).
func (a *App) needsUnsavedPrompt() bool {
	if a.doc == nil {
		return false
	}
	if a.doc.conflict || a.doc.missingOnDisk {
		return true
	}
	if !a.doc.isDirty() {
		return false
	}
	if a.doc.isUntitled() {
		return true
	}
	return a.prefs != nil && a.prefs.NoAutosave
}

// suggestedSaveBaseName derives a sensible default file stem for Save As /
// Export dialogs: for untitled drafts, prefers the first heading text (like
// Typora) before falling back to the untitled label.
func (a *App) suggestedSaveBaseName(d *document) string {
	if d == nil {
		return i18n.T("未命名")
	}
	if !d.isUntitled() {
		return a.docDisplayTitle(d)
	}
	if d.ed != nil && d.ed.Doc != nil {
		for _, b := range d.ed.Doc.Blocks {
			if b == nil {
				continue
			}
			if b.Kind == "heading" || b.Kind == "title" {
				raw := strings.TrimSpace(b.VisibleText())
				if raw != "" {
					clean := vault.SanitizeName(raw)
					if r := []rune(clean); len(r) > 64 {
						clean = strings.TrimSpace(string(r[:64]))
					}
					if clean != "" {
						return clean
					}
				}
			}
		}
	}
	return a.docDisplayTitle(d)
}

func (a *App) defaultDialogDir() string {
	if p := a.docDiskPath(a.doc); p != "" {
		return filepath.Dir(p)
	}
	if a.projectRoot != "" {
		return a.projectRoot
	}
	if a.prefs != nil && a.prefs.LastFile != "" {
		dir := filepath.Dir(a.prefs.LastFile)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		docs := filepath.Join(home, "Documents")
		if info, err := os.Stat(docs); err == nil && info.IsDir() {
			return docs
		}
		return home
	}
	return ""
}

func (a *App) newDocumentStruct(rel, standalone, rawMarkdown string, info os.FileInfo) *document {
	prefLE := editor.LineEnding(strings.ToLower(strings.TrimSpace(a.prefs.LineEnding)))
	le := editor.ResolveLineEnding(prefLE, rawMarkdown)
	ed := editor.New(rawMarkdown)
	d := &document{
		rel:                rel,
		standalonePath:     standalone,
		ed:                 ed,
		lineEnding:         le,
		savedRev:           ed.Revision(),
		sourceText:         ui.NewSignal(rawMarkdown),
		sourceHighlight:    &editor.SourceHighlightCache{},
		sourceFindQuery:    ui.NewSignal(""),
		sourceReplaceQuery: ui.NewSignal(""),
	}
	if rawMarkdown != "" || info != nil {
		d.diskHash = sha256.Sum256([]byte(rawMarkdown))
		d.baseText = rawMarkdown
		if info != nil {
			d.diskMod = info.ModTime()
			d.diskSize = info.Size()
		}
	}
	return d
}

func (a *App) loadDocumentFromDisk(rel, fullPath string) (*document, error) {
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, err
	}
	info, _ := os.Stat(fullPath)
	standalone := ""
	if rel == "" {
		standalone = fullPath
	}
	return a.newDocumentStruct(rel, standalone, string(raw), info), nil
}

func (a *App) setActiveDocument(d *document) {
	if a.doc != nil && a.doc.autosaveCancel != nil {
		a.doc.autosaveCancel()
		a.doc.autosaveCancel = nil
	}
	a.doc = d
	if d != nil && d.ed != nil {
		d.ed.RequestFocus = true
	}
	if a.sourceMode && d != nil {
		a.syncEditorToSource(d)
	}
	a.syncWindowChrome()
}

func (a *App) newUntitledDoc() {
	d := a.newDocumentStruct("", "", "", nil)
	if a.host != nil {
		d.untitledIndex = a.host.nextUntitledIndex(a)
	}
	a.setActiveDocument(d)
}

// resetToUntitledDoc turns this window into a clean in-memory untitled draft
// with no bound disk folder (Typora behavior: nothing is created on disk).
func (a *App) resetToUntitledDoc() {
	a.flushPendingSave()
	a.projectRoot = ""
	a.projectDocs = nil
	a.history = nil
	a.historyIdx = -1
	a.sidebarOpen = false
	a.stopWatcher()
	a.clearImageCache()
	a.resetSearchIndex()
	a.newUntitledDoc()
}

// newDocAction creates a fresh in-memory untitled draft — NEVER writing a file
// to disk before the user explicitly saves. When a multi-window host is active,
// it opens the new draft in a separate window (Typora model without tabs).
func (a *App) newDocAction() {
	if a.host != nil {
		a.host.OpenNewUntitled(a)
		return
	}
	a.confirmUnsaved(func() {
		a.resetToUntitledDoc()
		a.modelChanged()
	})
}

func (a *App) newWindowAction() {
	a.newDocAction()
}

func (a *App) closeWindowAction() {
	if a.host != nil {
		a.host.RequestWindowClose(a)
		return
	}
	if a.win != nil {
		a.win.Close()
	}
}

func (a *App) serializeDocument(d *document) string {
	if d == nil {
		return ""
	}
	if a.sourceMode && d.sourceDirty && d.sourceText != nil {
		return editor.NormalizeLineEndings(d.sourceText.Peek(), d.lineEnding)
	}
	if d.ed == nil {
		return ""
	}
	return editor.ExportMarkdownWithLineEnding(d.ed.Committed(), d.lineEnding)
}

func (a *App) saveAction() {
	if a.doc == nil {
		return
	}
	if a.doc.isUntitled() {
		a.saveAsDialog()
		return
	}
	if a.doc.conflict {
		a.openConflictMergeModal(a.doc)
		return
	}
	if err := a.saveCurrentSync(); err != nil {
		if errors.Is(err, errDiskConflict) {
			if a.doc.conflict {
				a.notify("检测到外部更改冲突，请先选择合并或保留版本")
			} else if a.doc.missingOnDisk {
				a.notify("文件已被外部移动或删除，请点击上方横幅重新保存")
			}
			a.modelChanged()
			return
		}
		a.notifyError("保存失败：%v", err)
		return
	}
	a.modelChanged()
}

func (a *App) saveCurrentSync() error {
	return a.saveCurrentSyncMode(false)
}

func (a *App) saveCurrentSyncMode(force bool) error {
	d := a.doc
	if d == nil || d.isUntitled() {
		return nil
	}
	if d.autosaveCancel != nil {
		d.autosaveCancel()
		d.autosaveCancel = nil
	}
	if a.sourceMode && d.sourceDirty {
		a.syncSourceToEditor(d)
	}
	full := a.docDiskPath(d)
	if full == "" {
		return errors.New("no disk path")
	}

	if !force {
		if d.conflict || d.missingOnDisk {
			return errDiskConflict
		}
		// Pre-write CAS check: verify disk bytes still match our last synced baseline
		// so we never silently overwrite edits made by an AI agent or external tool.
		diskRaw, readErr := os.ReadFile(full)
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				d.missingOnDisk = true
				a.modelChanged()
				return errDiskConflict
			}
			return readErr
		}
		if sha256.Sum256(diskRaw) != d.diskHash {
			diskInfo, _ := os.Stat(full)
			if !a.handleExternalDiskChange(d, diskRaw, diskInfo, false) {
				return errDiskConflict
			}
			// Auto-merge reconciled non-overlapping edits cleanly; fall through to
			// persist the merged result atomically.
			if a.sourceMode && d.sourceDirty {
				a.syncSourceToEditor(d)
			}
		}
	}

	data := []byte(a.serializeDocument(d))
	if err := fsutil.WriteFileAtomic(full, data, 0o644); err != nil {
		return err
	}
	info, _ := os.Stat(full)
	d.markSaved(data, info)
	a.scheduleSearchRefresh()
	a.syncWindowChrome()
	if a.host != nil {
		a.host.onDocumentFileSaved(a, full)
	}
	return nil
}

func (a *App) flushPendingSave() {
	if a.doc == nil {
		return
	}
	if a.doc.autosaveCancel != nil {
		a.doc.autosaveCancel()
		a.doc.autosaveCancel = nil
	}
	if a.doc.conflict || a.doc.missingOnDisk {
		return
	}
	if a.doc.isDirty() && !a.doc.isUntitled() && (a.prefs == nil || !a.prefs.NoAutosave) {
		_ = a.saveCurrentSync()
	}
}

func (a *App) scheduleAutosave(d *document) {
	if d == nil || d.isUntitled() || d.conflict || d.missingOnDisk {
		return
	}
	if a.prefs != nil && a.prefs.NoAutosave {
		return
	}
	if !d.isDirty() {
		return
	}
	if d.autosaveCancel != nil {
		d.autosaveCancel()
		d.autosaveCancel = nil
	}
	c := a.uiCtx
	if c == nil {
		return
	}
	d.autosaveCancel = c.After(autosaveDelay, func() {
		d.autosaveCancel = nil
		if a.doc != d || !d.isDirty() || d.isUntitled() || d.conflict || d.missingOnDisk {
			return
		}
		a.saveDocumentAsync(d)
	})
}

func (a *App) saveDocumentAsync(d *document) {
	if d == nil || d.isUntitled() || d.conflict || d.missingOnDisk {
		return
	}
	if a.sourceMode && d.sourceDirty {
		a.syncSourceToEditor(d)
	}
	full := a.docDiskPath(d)
	if full == "" {
		return
	}
	data := []byte(a.serializeDocument(d))
	expectedHash := d.diskHash
	rev := uint64(0)
	if d.ed != nil {
		rev = d.ed.Revision()
	}
	d.saveSeq++
	seq := d.saveSeq
	d.saving = true

	// Fast synchronous path in headless tests (no mainThread pump).
	if a.mainThread == nil {
		diskRaw, readErr := os.ReadFile(full)
		if readErr != nil && errors.Is(readErr, os.ErrNotExist) {
			d.saving = false
			d.missingOnDisk = true
			a.modelChanged()
			return
		}
		if readErr == nil && sha256.Sum256(diskRaw) != expectedHash {
			diskInfo, _ := os.Stat(full)
			d.saving = false
			if a.handleExternalDiskChange(d, diskRaw, diskInfo, true) && d.isDirty() && !d.conflict {
				// Auto-merge reconciled cleanly; write merged bytes right away.
				mergedData := []byte(a.serializeDocument(d))
				if err := fsutil.WriteFileAtomic(full, mergedData, 0o644); err == nil {
					info, _ := os.Stat(full)
					d.markSaved(mergedData, info)
					a.scheduleSearchRefresh()
				}
			}
			a.modelChanged()
			return
		}
		if err := fsutil.WriteFileAtomic(full, data, 0o644); err == nil {
			info, _ := os.Stat(full)
			d.markSaved(data, info)
			d.savedRev = rev
			a.scheduleSearchRefresh()
		}
		d.saving = false
		if d.pendingDiskCheck {
			d.pendingDiskCheck = false
			a.checkDisk(d)
		}
		a.modelChanged()
		return
	}

	go func() {
		var (
			err         error
			info        os.FileInfo
			missing     bool
			casMismatch bool
			diskRaw     []byte
			diskInfo    os.FileInfo
		)
		curRaw, readErr := os.ReadFile(full)
		switch {
		case readErr != nil && errors.Is(readErr, os.ErrNotExist):
			missing = true
		case readErr != nil:
			err = readErr
		case sha256.Sum256(curRaw) != expectedHash:
			casMismatch = true
			diskRaw = curRaw
			diskInfo, _ = os.Stat(full)
		default:
			err = fsutil.WriteFileAtomic(full, data, 0o644)
			if err == nil {
				info, _ = os.Stat(full)
			}
		}

		a.runOnMain(func() {
			if d.saveSeq != seq {
				return
			}
			d.saving = false
			if missing {
				d.missingOnDisk = true
				a.modelChanged()
				return
			}
			if casMismatch {
				a.handleExternalDiskChange(d, diskRaw, diskInfo, true)
				if d.pendingDiskCheck {
					d.pendingDiskCheck = false
					a.checkDisk(d)
				}
				return
			}
			if err != nil {
				a.notifyError("自动保存失败：%v", err)
				return
			}
			if d.ed != nil && d.ed.Revision() == rev && !d.sourceDirty {
				d.markSaved(data, info)
			} else {
				d.diskHash = sha256.Sum256(data)
				d.baseText = string(data)
				if info != nil {
					d.diskMod = info.ModTime()
					d.diskSize = info.Size()
				}
				d.lastSavedAt = time.Now()
				a.scheduleAutosave(d)
			}
			a.scheduleSearchRefresh()
			if a.host != nil {
				a.host.onDocumentFileSaved(a, full)
			}
			if d.pendingDiskCheck {
				d.pendingDiskCheck = false
				a.checkDisk(d)
			}
			a.modelChanged()
		})
	}()
}

func (a *App) saveAsDialog() {
	a.saveAsDialogThen(nil)
}

func (a *App) saveAsDialogThen(onSaved func()) {
	if a.doc == nil || a.disableNativeDialog {
		if a.host != nil {
			a.host.cancelQuitAll()
		}
		return
	}
	defaultPath := a.docDiskPath(a.doc)
	if defaultPath == "" {
		name := a.suggestedSaveBaseName(a.doc)
		if name == "" {
			name = "Untitled"
		}
		if !vault.IsMarkdown(name) {
			name += ".md"
		}
		if dir := a.defaultDialogDir(); dir != "" {
			defaultPath = filepath.Join(dir, name)
		} else {
			defaultPath = name
		}
	}
	title := i18n.T("另存为")
	if a.doc.isUntitled() {
		title = i18n.T("保存")
	}
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             title,
			DefaultPath:       defaultPath,
			CreateDirectories: true,
			Filters: []mygo.FileFilter{
				{Name: "Markdown", Extensions: []string{"md", "markdown"}},
			},
		})
		if err != nil || dst == "" {
			if a.host != nil {
				a.runOnMain(func() { a.host.cancelQuitAll() })
			}
			return
		}
		if !vault.IsMarkdown(dst) {
			dst += ".md"
		}
		a.runOnMain(func() {
			if err := a.saveAsPath(dst); err != nil {
				if a.host != nil {
					a.host.cancelQuitAll()
				}
				a.notifyError("另存为失败：%v", err)
				return
			}
			if onSaved != nil {
				onSaved()
			}
		})
	}()
}

func (a *App) saveAsPath(dst string) error {
	d := a.doc
	if d == nil {
		return nil
	}
	abs, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if a.sourceMode && d.sourceDirty {
		a.syncSourceToEditor(d)
	}
	wasUntitled := d.isUntitled()
	oldRoot := a.projectRoot
	oldRel, oldStandalone := d.rel, d.standalonePath

	// Bind document to its destination folder context cleanly (Typora model:
	// saving an untitled draft or saving to a new folder rebinds the sibling
	// directory context to the destination directory).
	targetRoot := filepath.Dir(abs)
	targetRel := filepath.Base(abs)
	if !wasUntitled && a.projectRoot != "" {
		if rel, inside, err := vault.RelWithin(a.projectRoot, abs); err == nil && inside {
			targetRoot = a.projectRoot
			targetRel = rel
		}
	}
	a.projectRoot = targetRoot
	d.rel = targetRel
	d.standalonePath = ""

	// If saving an untitled draft for the first time, migrate any staged
	// untitled clipboard/dropped images into the document's local assets so
	// the saved Markdown file uses portable relative image links.
	if wasUntitled {
		a.migrateUntitledImages(d)
	}

	data := []byte(a.serializeDocument(d))
	if err := fsutil.WriteFileAtomic(abs, data, 0o644); err != nil {
		a.projectRoot = oldRoot
		d.rel = oldRel
		d.standalonePath = oldStandalone
		return err
	}
	info, _ := os.Stat(abs)
	d.untitledIndex = 0
	d.untitledName = ""
	d.markSaved(data, info)
	if oldRoot != a.projectRoot {
		a.resetSearchIndex()
	}
	a.refreshProjectDocs()
	a.startWatcher()
	if !isBroadUserDir(a.projectRoot) {
		a.scheduleSearchRefresh()
	}
	a.recordOpenedFile(abs)
	a.persistSession()
	if a.host != nil {
		a.host.onDocumentFileSaved(a, abs)
	}
	a.modelChanged()
	return nil
}

type editorViewState struct {
	scrollY       float32
	sourceScrollY float32
	caret         int
	anchor        int
	leafText      string
	inLeaf        int
	hadLeaf       bool
	srcStart      int
	srcEnd        int
	hadSourceArea bool
}

func captureEditorViewState(d *document) editorViewState {
	var st editorViewState
	if d == nil {
		return st
	}
	if d.ed != nil {
		st.scrollY = d.ed.Scroll.Y()
		st.caret, st.anchor = d.ed.Caret, d.ed.Anchor
		if d.ed.Engine != nil && d.ed.Engine.LeafCount() > 0 {
			leaf := d.ed.Engine.LeafAt(d.ed.Caret)
			if leaf.Block != nil {
				st.leafText = leaf.Block.VisibleText()
				st.inLeaf = max(0, d.ed.Caret-leaf.Start)
				st.hadLeaf = true
			}
		}
	}
	st.sourceScrollY = d.sourceScroll.Y()
	if d.sourceArea != nil {
		st.srcStart, st.srcEnd = d.sourceArea.TextSelection()
		st.hadSourceArea = true
	}
	return st
}

func restoreEditorViewState(d *document, st editorViewState, newSourceText string) {
	if d == nil {
		return
	}
	if d.ed != nil {
		docLen := d.ed.Len()
		target := min(max(0, st.caret), docLen)
		if st.hadLeaf && strings.TrimSpace(st.leafText) != "" && d.ed.Engine != nil {
			bestDist := int(^uint(0) >> 1)
			matched := false
			count := d.ed.Engine.LeafCount()
			for i := 0; i < count; i++ {
				leaf := d.ed.Engine.LeafAtIndex(i)
				if leaf.Block == nil || leaf.Block.VisibleText() != st.leafText {
					continue
				}
				cand := leaf.Start + min(st.inLeaf, max(0, leaf.End-leaf.Start))
				dist := cand - st.caret
				if dist < 0 {
					dist = -dist
				}
				if dist < bestDist {
					bestDist = dist
					target = cand
					matched = true
				}
			}
			if matched {
				target = min(max(0, target), docLen)
			}
		}
		d.ed.SetSelection(target, target)
		d.ed.Scroll.SetY(st.scrollY)
	}
	if st.hadSourceArea && d.sourceArea != nil {
		maxRunes := utf8.RuneCountInString(newSourceText)
		s0 := min(max(0, st.srcStart), maxRunes)
		s1 := min(max(0, st.srcEnd), maxRunes)
		d.sourceArea.SetTextSelection(s0, s1)
	}
	d.sourceScroll.SetY(st.sourceScrollY)
}

// checkDisk inspects the document's file on disk for external modifications or
// deletion. Clean documents reload automatically (preserving viewport/caret);
// dirty documents attempt a non-destructive three-way auto-merge for disjoint
// edits and surface a conflict banner + diff/merge modal on overlapping edits.
func (a *App) checkDisk(d *document) {
	if d == nil || d.isUntitled() {
		return
	}
	if d.saving {
		d.pendingDiskCheck = true
		return
	}
	full := a.docDiskPath(d)
	if full == "" {
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if d.autosaveCancel != nil {
				d.autosaveCancel()
				d.autosaveCancel = nil
			}
			if !d.missingOnDisk {
				d.missingOnDisk = true
				a.modelChanged()
			}
		}
		return
	}
	if d.missingOnDisk {
		d.missingOnDisk = false
	}
	if !d.conflict && info.ModTime().Equal(d.diskMod) && info.Size() == d.diskSize {
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return
	}
	a.handleExternalDiskChange(d, raw, info, true)
}

// handleExternalDiskChange reconciles newly read disk bytes with document d.
// It returns true if the external change was reconciled cleanly (unchanged,
// clean reload, identical content, or conflict-free 3-way auto-merge), and
// false if an overlapping conflict or deferred IME composition prevents saving.
func (a *App) handleExternalDiskChange(d *document, raw []byte, info os.FileInfo, scheduleSaveOnMerge bool) bool {
	if d == nil {
		return true
	}
	sum := sha256.Sum256(raw)
	if sum == d.diskHash {
		if info != nil {
			d.diskMod = info.ModTime()
			d.diskSize = info.Size()
		}
		if d.conflict {
			d.conflict = false
			d.conflictDiskBytes = nil
			d.conflictDiskMod = time.Time{}
			d.conflictDiskSize = 0
			if a.modal == modalConflictMerge && a.conflictMergeDoc == d {
				a.closeConflictMergeModal()
			}
			a.modelChanged()
		}
		return true
	}

	if d.ed != nil && d.ed.Composing() {
		d.pendingDiskCheck = true
		if d.autosaveCancel != nil {
			d.autosaveCancel()
			d.autosaveCancel = nil
		}
		return false
	}

	if !d.isDirty() {
		a.applyDiskReload(d, raw, info)
		return true
	}

	ours := a.serializeDocument(d)
	theirs := string(raw)
	if merge.NormalizeLF(ours) == merge.NormalizeLF(theirs) {
		d.markSaved(raw, info)
		if a.modal == modalConflictMerge && a.conflictMergeDoc == d {
			a.closeConflictMergeModal()
		}
		a.modelChanged()
		return true
	}

	res := merge.ThreeWay(d.baseText, ours, theirs)
	if !res.HasConflicts {
		mergedLF, _ := res.MergedText()
		merged := editor.NormalizeLineEndings(mergedLF, d.lineEnding)
		prevBase := d.baseText
		prevHash := d.diskHash
		prevMod := d.diskMod
		prevSize := d.diskSize
		rawCopy := append([]byte(nil), raw...)

		a.applyMergedText(d, merged)
		d.baseText = theirs
		d.diskHash = sum
		if info != nil {
			d.diskMod = info.ModTime()
			d.diskSize = info.Size()
		}
		d.conflict = false
		d.missingOnDisk = false
		d.conflictDiskBytes = nil
		d.conflictDiskMod = time.Time{}
		d.conflictDiskSize = 0
		if a.modal == modalConflictMerge && a.conflictMergeDoc == d {
			a.closeConflictMergeModal()
		}
		if scheduleSaveOnMerge {
			a.scheduleAutosave(d)
		}
		a.offerUndo(tr("已自动合并外部更改", "Merged external changes"), func() {
			if a.doc != d || d == nil {
				return
			}
			if d.autosaveCancel != nil {
				d.autosaveCancel()
				d.autosaveCancel = nil
			}
			if d.ed != nil && d.ed.CanUndo() {
				d.suppressEditorSync = true
				d.ed.Undo()
				d.suppressEditorSync = false
				if a.sourceMode {
					a.syncEditorToSource(d)
				}
			}
			// If autosave has not yet written the merged text over disk, restore the
			// pre-merge baseline and surface the conflict banner so neither version is lost.
			if d.diskHash == sum {
				d.baseText = prevBase
				d.diskHash = prevHash
				d.diskMod = prevMod
				d.diskSize = prevSize
				d.conflict = true
				d.conflictDiskBytes = rawCopy
			} else {
				a.scheduleAutosave(d)
			}
			a.modelChanged()
		})
		return true
	}

	// Overlapping or touching edits: lock autosave and surface conflict banner.
	if d.autosaveCancel != nil {
		d.autosaveCancel()
		d.autosaveCancel = nil
	}
	changed := !d.conflict || !bytes.Equal(d.conflictDiskBytes, raw)
	d.conflict = true
	d.conflictDiskBytes = append([]byte(nil), raw...)
	if info != nil {
		d.conflictDiskMod = info.ModTime()
		d.conflictDiskSize = info.Size()
	}
	if changed {
		if a.modal == modalConflictMerge && a.conflictMergeDoc == d {
			a.refreshConflictMergeSession(d)
		}
		a.modelChanged()
	}
	return false
}

func (a *App) applyMergedText(d *document, merged string) {
	if d == nil {
		return
	}
	st := captureEditorViewState(d)
	parsed := editor.ImportMarkdown(merged)
	if d.ed != nil {
		d.suppressEditorSync = true
		d.ed.ReplaceDocument(parsed)
		d.suppressEditorSync = false
	} else {
		d.ed = editor.FromOwnedDocument(parsed)
	}
	d.sourceDirty = false
	if d.sourceText != nil {
		d.suppressSourceSync = true
		d.sourceText.Set(merged)
		d.suppressSourceSync = false
	}
	d.sourceMap = nil
	d.sourceMapText = ""
	restoreEditorViewState(d, st, merged)
}

func (a *App) applyDiskReload(d *document, raw []byte, info os.FileInfo) {
	if d == nil {
		return
	}
	st := captureEditorViewState(d)
	text := string(raw)
	parsed := editor.ImportMarkdown(text)
	if d.ed != nil {
		d.suppressEditorSync = true
		d.ed.ReplaceDocument(parsed)
		d.suppressEditorSync = false
	} else {
		d.ed = editor.FromOwnedDocument(parsed)
	}
	prefLE := editor.LineEnding(strings.ToLower(strings.TrimSpace(a.prefs.LineEnding)))
	d.lineEnding = editor.ResolveLineEnding(prefLE, text)
	d.markSaved(raw, info)
	if d.sourceText != nil {
		d.suppressSourceSync = true
		d.sourceText.Set(text)
		d.suppressSourceSync = false
	}
	d.sourceMap = nil
	d.sourceMapText = ""
	restoreEditorViewState(d, st, text)
	if a.modal == modalConflictMerge && a.conflictMergeDoc == d {
		a.closeConflictMergeModal()
	}
	a.modelChanged()
}

func (a *App) reloadFromDisk() {
	d := a.doc
	if d == nil {
		return
	}
	if d.isUntitled() {
		if nRemote := a.refreshDocumentImages(d); nRemote > 0 {
			a.modelChanged()
			a.notify("正在刷新在线资源…")
			return
		}
		a.modelChanged()
		a.notify("已重新加载")
		return
	}
	full := a.docDiskPath(d)
	raw, err := os.ReadFile(full)
	if err != nil {
		a.notifyError("重新加载失败：%v", err)
		return
	}
	info, _ := os.Stat(full)
	a.applyDiskReload(d, raw, info)
	if nRemote := a.refreshDocumentImages(d); nRemote > 0 {
		a.notify("已重新加载，正在刷新在线资源…")
		return
	}
	a.notify("已重新加载")
}

func (a *App) keepMineResolveConflict() {
	d := a.doc
	if d == nil {
		return
	}
	if a.modal == modalConflictMerge && a.conflictMergeDoc == d {
		a.closeConflictMergeModal()
	}
	if err := a.saveCurrentSyncMode(true); err != nil {
		a.notifyError("保存失败：%v", err)
		return
	}
	a.notify("已保留当前内容并写入磁盘")
}

func (a *App) toggleLineEnding() {
	d := a.doc
	if d == nil {
		return
	}
	if d.lineEnding == editor.LineEndingCRLF {
		d.lineEnding = editor.LineEndingLF
	} else {
		d.lineEnding = editor.LineEndingCRLF
	}
	if !d.isUntitled() {
		if err := a.saveCurrentSync(); err != nil {
			a.notifyError("保存换行符更改失败：%v", err)
		}
	}
	a.modelChanged()
}

func (a *App) lineEndingLabel(d *document) string {
	if d != nil && d.lineEnding == editor.LineEndingCRLF {
		return "CRLF"
	}
	return "LF"
}

func (a *App) docWordCount(d *document) int {
	if d == nil {
		return 0
	}
	if d.ed != nil {
		return d.ed.WordCount()
	}
	return 0
}

func (a *App) docReadMinutes(words int) int {
	if words <= 0 {
		return 0
	}
	mins := (words + 249) / 250
	if mins < 1 {
		mins = 1
	}
	return mins
}

func (a *App) confirmUnsaved(proceed func()) {
	if a.doc == nil {
		proceed()
		return
	}
	if a.doc.conflict || a.doc.missingOnDisk {
		a.promptUnsaved(proceed)
		return
	}
	if !a.doc.isDirty() {
		proceed()
		return
	}
	if !a.doc.isUntitled() && (a.prefs == nil || !a.prefs.NoAutosave) {
		if err := a.saveCurrentSync(); err != nil {
			if errors.Is(err, errDiskConflict) {
				a.promptUnsaved(proceed)
				return
			}
			a.notifyError("保存失败：%v", err)
			return
		}
		proceed()
		return
	}
	a.promptUnsaved(proceed)
}

func (a *App) promptUnsaved(proceed func()) {
	if a.doc != nil && a.doc.conflict {
		a.unsavedTitle = fmt.Sprintf(tr("“%s”存在外部修改冲突", "“%s” has an external edit conflict"), a.docDisplayTitle(a.doc))
		a.unsavedBody = tr("磁盘上的文件已被其他程序或 AI 修改。你可以打开对比与合并，或放弃当前修改。", "The file on disk was modified externally. You can compare & merge changes, or discard your local edits.")
	} else if a.doc != nil && a.doc.missingOnDisk {
		a.unsavedTitle = fmt.Sprintf(tr("“%s”在磁盘上已不存在", "“%s” is missing on disk"), a.docDisplayTitle(a.doc))
		a.unsavedBody = tr("该文件已被外部移动或删除。你可以将其重新保存到原位置，或放弃当前修改。", "This file was moved or deleted externally. You can recreate it at its original path, or discard your edits.")
	} else {
		a.unsavedTitle = fmt.Sprintf(i18n.T("是否保存对“%s”的更改？"), a.docDisplayTitle(a.doc))
		a.unsavedBody = i18n.T("如果不保存，当前未保存的修改将会丢失。")
	}
	a.unsavedProceed = proceed
	a.modal = modalUnsaved
	a.modelChanged()
}

// editorOptionsFor builds (and caches per revision/theme) editor.Options wired
// to NonSenseLit's theme, relative links, dual image policy, and shortcuts.
func (a *App) editorOptionsFor(d *document, th *ui.Theme) editor.Options {
	if d != nil && d.cachedOptsRev == a.optionsRevision && d.cachedOptsTheme == th {
		return d.cachedOpts
	}
	pg := a.currentPageStyle()
	p := a.prefs
	if p == nil {
		p = prefs.Default()
	}
	dim := a.focusMode && !p.NoDim
	col := p.Column()
	if col == 0 && !p.FullWidth() {
		col = 740
	}
	lineH := p.ReadingLine()
	if p.LineHeight == 0 {
		lineH = 1.70
	}

	opts := editor.Options{
		OnDocumentChange: func() {
			if a.doc == d && d != nil {
				if a.sourceMode && !d.suppressEditorSync {
					a.syncEditorToSource(d)
				}
				if d.pendingDiskCheck && !d.saving && (d.ed == nil || !d.ed.Composing()) {
					d.pendingDiskCheck = false
					a.checkDisk(d)
				}
				a.scheduleAutosave(d)
				a.modelChanged()
			}
		},
		Resizing:         a.sidebarResizing || a.sidebarTransitioning || a.sourceSplitResizing,
		NoAutoPair:       p.NoAutoPair,
		CodeNoWrap:       p.CodeNoWrap,
		NoCodeAutoFormat: p.NoCodeAutoFormat,
		CodeMaxHeight:    p.CodeMaxHeight,
		ImageMaxHeight:   p.ImageMaxHeight,
		FontSize:         p.ReadingSize(),
		LineHeight:       lineH,
		Zoom:             p.Zoom(),
		OnZoom: func(z float32) {
			a.setZoom(z)
		},
		FontFamily:       p.BodyFamily(),
		DocTitle:         a.docDisplayTitle(d),
		Column:           col,
		FullWidth:        p.FullWidth(),
		HideStarter:      true,
		SymmetricMargins: true,
		Theme:            th,
		Page:             pg,
		AutoSpace:        p.AutoSpace,
		CopyPlainText:    p.CopyPlainText,
		DrawAnnotations:  p.DrawAnnotations,
		Typewriter:       p.Typewriter,
		Dim:              dim,
		Minimap:          p.Minimap,
		Bindings:         a.editorBindings(),
		Reserved:         a.reservedKeys(),

		// Outline is rendered in NonSenseLit's left sidebar Outline tab; keep
		// editor's built-in floating outline disabled.
		Outline:    false,
		SetOutline: nil,

		// Standard Markdown relative links + path completion (NO [[wiki]]).
		OpenLink: func(url string) {
			a.followLink(url)
		},
		LinkSuggest: func(typed string) []editor.LinkItem {
			return a.suggestLinks(d, typed)
		},

		// Image loading, dual-policy insertion, and manipulation callbacks.
		LoadImage: func(src string) editor.ImageResource {
			return a.loadImage(d, src)
		},
		ProbeImage: func(src string) editor.ImageResource {
			return a.probeImage(d, src)
		},
		LoadRawImage: func(src string) image.Image {
			return a.loadRawImage(d, src)
		},
		Attach: func() {
			a.pickImagesDialog(d, -1)
		},
		DropFiles: func(paths []string, at int) {
			a.handleDroppedFiles(d, paths, at)
		},
		PasteImage: func(png []byte) {
			a.handlePastedImage(d, png)
		},
		ReplaceImage: func(id, url string) {
			a.replaceImageDialog(d, id, url)
		},
		ReplaceInlineImage: func(at int, url string) {
			a.replaceInlineImageDialog(d, at, url)
		},
		RevealImage: func(url string) {
			a.revealImage(d, url)
		},
		CropImage: func(id, url string, r image.Rectangle, overwrite bool) {
			a.cropImage(d, id, url, r, overwrite)
		},
		TransformImage: func(id string, inlineAt int, url string, op editor.ImageTransform) {
			a.transformImage(d, id, inlineAt, url, op)
		},
		CanOverwriteImage: func(url string) bool {
			return a.canOverwriteImage(d, url)
		},
		CopyImage: func(url string) {
			a.copyImage(d, url)
		},
		SaveImageAs: func(url string) {
			a.saveImageAsDialog(d, url)
		},
		OpenImageExternal: func(url string) {
			a.openImageExternal(d, url)
		},
		ResolveImagePath: func(url string) string {
			p, _ := a.resolveImageDiskPath(d, url)
			return p
		},
		ReloadImage: func(url string) {
			a.reloadImage(d, url)
		},
		DownloadImageLocal: func(id string, inlineAt int, url string) {
			a.downloadRemoteImageLocal(d, id, inlineAt, url)
		},
		CanTrashImage: func(url string) bool {
			return a.canOverwriteImage(d, url)
		},
		TrashImageFile: func(url string) bool {
			return a.trashImageFile(d, url)
		},
	}
	if d != nil {
		d.cachedOpts = opts
		d.cachedOptsRev = a.optionsRevision
		d.cachedOptsTheme = th
	}
	return opts
}
