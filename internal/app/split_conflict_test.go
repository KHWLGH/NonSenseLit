package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/merge"
	"github.com/egoist/mygo/ui"
)

func TestAppQuickSplitModeSwitchingAndDivider(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"split.md": "# Heading One\n\nIntro paragraph.\n\n## Section Two\n\nSecond paragraph.\n",
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()
	tt.Frame()

	// 1. Start in WYSIWYG -> Cmd+Alt+/ jumps directly into Split Preview.
	if a.sourceMode || a.sourceSplit {
		t.Fatalf("expected initial WYSIWYG mode, got source=%v split=%v", a.sourceMode, a.sourceSplit)
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeySlash)
	tt.Frame()
	if !a.sourceMode || !a.sourceSplit {
		t.Fatalf("expected Cmd+Alt+/ to enter Split Preview, got source=%v split=%v", a.sourceMode, a.sourceSplit)
	}
	if !tt.HasText("Split") {
		t.Fatalf("expected active Split status chip label in Split Preview; texts=%v", tt.Texts())
	}

	// 2. Clicking an Outline heading while in Split Preview keeps Split Preview open.
	if err := tt.Click("Section Two"); err != nil {
		t.Fatalf("click outline heading in split mode: %v", err)
	}
	tt.Frame()
	if !a.sourceMode || !a.sourceSplit {
		t.Fatalf("clicking outline heading in Split Preview unexpectedly exited split mode")
	}

	// 2b. Collapse sidebar cleanly so window width 1280 puts the 50/50 split divider at x=640,
	// drag right by ~160px to verify ratio updates, then double-click to reset to 0.50.
	a.toggleSidebar()
	a.sourceSplitRatio = 0.50
	a.modelChanged()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	divCenter := ui.Point{X: 640, Y: 400}
	tt.Drag(divCenter, ui.Point{X: 800, Y: 400})
	tt.Frame()
	if a.sourceSplitRatio <= 0.55 {
		t.Fatalf("expected dragging split divider right to grow left pane ratio (>0.55), got %.3f", a.sourceSplitRatio)
	}
	newDivX := a.sourceSplitRatio * 1280
	tt.ClickCount(ui.Point{X: newDivX, Y: 400}, 2)
	tt.Frame()
	if a.sourceSplitRatio < 0.49 || a.sourceSplitRatio > 0.51 {
		t.Fatalf("expected double-clicking split divider to reset ratio to 0.50, got %.3f", a.sourceSplitRatio)
	}

	// 3. Swap panes mirrors the ratio cleanly.
	a.sourceSplitRatio = 0.35
	a.swapSourceSplit()
	tt.Frame()
	if !a.sourceSplitSwapped {
		t.Fatalf("expected sourceSplitSwapped=true")
	}
	if a.sourceSplitRatio < 0.64 || a.sourceSplitRatio > 0.66 {
		t.Fatalf("expected swapped split ratio ~0.65, got %.2f", a.sourceSplitRatio)
	}

	// 4. Clicking Source chip from Split switches to Pure Source, and Cmd+Alt+/ jumps back to Split.
	a.clickSourceChip()
	tt.Frame()
	if !a.sourceMode || a.sourceSplit {
		t.Fatalf("expected Pure Source after clickSourceChip from Split, got source=%v split=%v", a.sourceMode, a.sourceSplit)
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeySlash)
	tt.Frame()
	if !a.sourceMode || !a.sourceSplit {
		t.Fatalf("expected Cmd+Alt+/ from Pure Source to enter Split Preview")
	}

	// 5. Pressing Cmd+Alt+/ again in Split Preview returns directly to WYSIWYG.
	tt.Key(ui.Cmd|ui.Alt, ui.KeySlash)
	tt.Frame()
	if a.sourceMode || a.sourceSplit {
		t.Fatalf("expected second Cmd+Alt+/ to return directly to WYSIWYG, got source=%v split=%v", a.sourceMode, a.sourceSplit)
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("split mode switching triggered untracked signal reads:\n%s", strings.Join(u, "\n"))
	}
}

func TestAppExternalAutoMergeNonOverlappingAndUndo(t *testing.T) {
	initial := "# Title\n\nParagraph A.\n\nParagraph B.\n\nParagraph C.\n"
	a, projDir := newTestAppWithProject(t, map[string]string{
		"collab.md": initial,
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tt := ui.NewTester(a.View, 1200, 760)
	defer tt.Close()
	tt.Frame()

	// Human edits Paragraph A in memory (unsaved).
	humanText := "# Title\n\nParagraph A (human edit).\n\nParagraph B.\n\nParagraph C.\n"
	a.doc.ed.ReplaceDocument(editor.ImportMarkdown(humanText))
	tt.Frame()
	if !a.doc.isDirty() {
		t.Fatalf("expected document to be dirty after local edit")
	}

	// AI Agent concurrently edits Paragraph C and appends a section on disk.
	diskPath := filepath.Join(projDir, "collab.md")
	aiText := "# Title\n\nParagraph A.\n\nParagraph B.\n\nParagraph C (AI edit).\n\n## AI Appendix\n\nAdded by agent.\n"
	if err := os.WriteFile(diskPath, []byte(aiText), 0o644); err != nil {
		t.Fatal(err)
	}

	// Trigger disk check: disjoint edits must auto-merge with zero conflict banner.
	a.checkDisk(a.doc)
	tt.Frame()

	if a.doc.conflict {
		t.Fatalf("expected non-overlapping external edit to auto-merge without conflict")
	}
	merged := a.serializeDocument(a.doc)
	if !strings.Contains(merged, "Paragraph A (human edit).") || !strings.Contains(merged, "Paragraph C (AI edit).") || !strings.Contains(merged, "Added by agent.") {
		t.Fatalf("auto-merged document missing edits:\n%s", merged)
	}
	if a.toastUndo == nil {
		t.Fatalf("expected undo callback on auto-merge toast")
	}

	// Clicking Undo before autosave restores human pre-merge text AND raises conflict
	// banner so AI's disk version is not silently overwritten.
	a.toastUndo()
	tt.Frame()
	if !a.doc.conflict {
		t.Fatalf("undoing unpersisted auto-merge must surface conflict banner to protect external edits")
	}
	afterUndo := a.serializeDocument(a.doc)
	if !strings.Contains(afterUndo, "Paragraph A (human edit).") || strings.Contains(afterUndo, "Added by agent.") {
		t.Fatalf("undo did not restore pre-merge local content:\n%s", afterUndo)
	}

	// Trigger checkDisk again after clearing conflict manually: re-merges and autosaves cleanly.
	a.doc.conflict = false
	a.doc.conflictDiskBytes = nil
	a.checkDisk(a.doc)
	tt.Advance(autosaveDelay + 150*time.Millisecond)
	tt.Frame()

	savedDisk, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(savedDisk), "Paragraph A (human edit).") || !strings.Contains(string(savedDisk), "Added by agent.") {
		t.Fatalf("autosaved merged file missing edits:\n%s", string(savedDisk))
	}
}

func TestAppPreWriteCASPreventsSilentOverwrite(t *testing.T) {
	initial := "# Spec\n\nShared line.\n\nFooter.\n"
	a, projDir := newTestAppWithProject(t, map[string]string{
		"spec.md": initial,
	})
	tt := ui.NewTester(a.View, 1200, 760)
	defer tt.Close()
	tt.Frame()

	// Human modifies Shared line and schedules autosave.
	a.doc.ed.ReplaceDocument(editor.ImportMarkdown("# Spec\n\nHuman line.\n\nFooter.\n"))
	a.scheduleAutosave(a.doc)

	// AI modifies the EXACT same Shared line on disk BEFORE watcher fires (TOCTOU window).
	diskPath := filepath.Join(projDir, "spec.md")
	aiContent := "# Spec\n\nAI Agent line.\n\nFooter.\n"
	if err := os.WriteFile(diskPath, []byte(aiContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Autosave fires -> pre-write CAS must detect mismatch, abort overwrite, and raise conflict.
	tt.Advance(autosaveDelay + 150*time.Millisecond)
	tt.Frame()

	if !a.doc.conflict {
		t.Fatalf("expected pre-write CAS during autosave to detect conflict")
	}
	onDisk, _ := os.ReadFile(diskPath)
	if string(onDisk) != aiContent {
		t.Fatalf("autosave silently overwrote AI edits on disk!\ngot:  %q\nwant: %q", string(onDisk), aiContent)
	}

	// Explicit saveCurrentSync() must also refuse overwrite and return errDiskConflict.
	if err := a.saveCurrentSync(); !errors.Is(err, errDiskConflict) {
		t.Fatalf("saveCurrentSync() = %v, want errDiskConflict", err)
	}
	onDisk2, _ := os.ReadFile(diskPath)
	if string(onDisk2) != aiContent {
		t.Fatalf("saveCurrentSync overwrote disk during conflict")
	}
}

func TestAppPreWriteCASAutoMergesDisjointEditOnSave(t *testing.T) {
	initial := "# Spec\n\nTop line.\n\nMiddle.\n\nBottom line.\n"
	a, projDir := newTestAppWithProject(t, map[string]string{
		"spec.md": initial,
	})
	tt := ui.NewTester(a.View, 1200, 760)
	defer tt.Close()
	tt.Frame()

	// Human edits Top line; AI edits Bottom line during debounce window before Ctrl+S.
	a.doc.ed.ReplaceDocument(editor.ImportMarkdown("# Spec\n\nTop line (human).\n\nMiddle.\n\nBottom line.\n"))
	diskPath := filepath.Join(projDir, "spec.md")
	if err := os.WriteFile(diskPath, []byte("# Spec\n\nTop line.\n\nMiddle.\n\nBottom line (AI).\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := a.saveCurrentSync(); err != nil {
		t.Fatalf("expected disjoint CAS save to auto-merge cleanly, got err=%v", err)
	}
	onDisk, _ := os.ReadFile(diskPath)
	if !strings.Contains(string(onDisk), "Top line (human).") || !strings.Contains(string(onDisk), "Bottom line (AI).") {
		t.Fatalf("merged save missing edits:\n%s", string(onDisk))
	}
}

func TestAppConflictGuardsFlushSwitchAndWindowClose(t *testing.T) {
	cfgDir := t.TempDir()
	projDir := t.TempDir()
	pathA := filepath.Join(projDir, "a.md")
	pathB := filepath.Join(projDir, "b.md")
	if err := os.WriteFile(pathA, []byte("# A\n\nOriginal.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, []byte("# B\n\nOther.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := NewManager(Config{ConfigDir: cfgDir, OpenPath: pathA})
	if err != nil {
		t.Fatal(err)
	}
	m.headless = true
	m.disableWatch = true
	m.disableNativeDialog = true
	m.OpenInitial()
	a := m.ActiveWindow()
	if a == nil {
		t.Fatalf("expected active window")
	}

	// Create overlapping conflict on a.md.
	a.doc.ed.ReplaceDocument(editor.ImportMarkdown("# A\n\nHuman edit.\n"))
	aiDisk := "# A\n\nAI edit.\n"
	if err := os.WriteFile(pathA, []byte(aiDisk), 0o644); err != nil {
		t.Fatal(err)
	}
	a.checkDisk(a.doc)
	if !a.doc.conflict {
		t.Fatalf("expected conflict on a.md")
	}

	// 1. flushPendingSave must NOT overwrite AI disk changes.
	a.flushPendingSave()
	gotDisk, _ := os.ReadFile(pathA)
	if string(gotDisk) != aiDisk {
		t.Fatalf("flushPendingSave overwrote conflicted disk file: %q", string(gotDisk))
	}

	// 2. Switching to b.md must open modalUnsaved instead of silently leaving/overwriting.
	a.switchToProjectDoc("b.md")
	if a.modal != modalUnsaved || a.doc.rel != "a.md" {
		t.Fatalf("expected switchToProjectDoc to intercept conflict with modalUnsaved; modal=%v rel=%q", a.modal, a.doc.rel)
	}
	a.closeModal()

	// 3. Closing window must be intercepted instead of silently overwriting.
	closed := m.RequestWindowClose(a)
	if closed || a.closed || a.modal != modalUnsaved {
		t.Fatalf("expected RequestWindowClose to intercept conflicted window; closed=%v modal=%v", closed, a.modal)
	}
	gotDisk2, _ := os.ReadFile(pathA)
	if string(gotDisk2) != aiDisk {
		t.Fatalf("window close overwrote conflicted disk file: %q", string(gotDisk2))
	}

	// 4. Rename while conflicted must be blocked cleanly.
	a.closeModal()
	a.renameCurrentNote("renamed-a")
	if a.doc.rel != "a.md" {
		t.Fatalf("expected renameCurrentNote to be blocked during conflict, rel=%q", a.doc.rel)
	}
}

func TestAppConflictDiffMergeModalPerHunkResolution(t *testing.T) {
	initial := "# Plan\n\nSection 1 base.\n\nContext line.\n\nSection 2 base.\n\nSection 3 base.\n"
	a, projDir := newTestAppWithProject(t, map[string]string{
		"plan.md": initial,
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()
	tt.Frame()

	// Human edits Section 1 and Section 2.
	human := "# Plan\n\nSection 1 human.\n\nContext line.\n\nSection 2 human.\n\nSection 3 base.\n"
	a.doc.ed.ReplaceDocument(editor.ImportMarkdown(human))

	// AI edits Section 1 (conflict #1), Section 2 (conflict #2), AND Section 3 (disjoint auto-merge!).
	diskPath := filepath.Join(projDir, "plan.md")
	ai := "# Plan\n\nSection 1 AI.\n\nContext line.\n\nSection 2 AI.\n\nSection 3 AI auto.\n"
	if err := os.WriteFile(diskPath, []byte(ai), 0o644); err != nil {
		t.Fatal(err)
	}

	a.checkDisk(a.doc)
	tt.Frame()
	if !a.doc.conflict {
		t.Fatalf("expected conflict")
	}

	// Open Conflict Diff/Merge modal via the banner button.
	if err := tt.Click("Compare & Merge…"); err != nil {
		t.Fatalf("click Compare & Merge button: %v (texts=%v)", err, tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	if a.modal != modalConflictMerge || a.conflictMergeRes == nil {
		t.Fatalf("expected modalConflictMerge open; modal=%v", a.modal)
	}
	if a.conflictMergeRes.ConflictCount != 2 {
		t.Fatalf("ConflictCount = %d, want 2", a.conflictMergeRes.ConflictCount)
	}

	// Resolve conflict #1 -> Keep Mine, conflict #2 -> Keep Both.
	conflictIndices := make([]int, 0, 2)
	for i, ch := range a.conflictMergeRes.Chunks {
		if ch.Kind == merge.ChunkConflict {
			conflictIndices = append(conflictIndices, i)
		}
	}
	a.conflictMergeRes.Resolve(conflictIndices[0], merge.ChoiceOurs)
	a.conflictMergeRes.Resolve(conflictIndices[1], merge.ChoiceBothOursFirst)
	a.modelChanged()
	tt.Frame()

	if err := tt.Click("Apply Merge & Save"); err != nil {
		t.Fatalf("click Apply Merge & Save: %v (texts=%v)", err, tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	if a.modal != modalNone || a.doc.conflict {
		t.Fatalf("expected merge modal closed and conflict cleared; modal=%v conflict=%v", a.modal, a.doc.conflict)
	}
	gotBytes, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	for _, want := range []string{"Section 1 human.", "Section 2 human.", "Section 2 AI.", "Section 3 AI auto."} {
		if !strings.Contains(got, want) {
			t.Fatalf("merged disk content missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Section 1 AI.") {
		t.Fatalf("merged disk content unexpectedly included rejected Section 1 AI:\n%s", got)
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("conflict merge modal triggered untracked signal reads:\n%s", strings.Join(u, "\n"))
	}
}

func TestAppCleanReloadPreservesScrollAndCaret(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("# Long Note\n\n")
	for i := 0; i < 18; i++ {
		sb.WriteString("Filler paragraph line with enough prose to create scrollable document height.\n\n")
	}
	sb.WriteString("Target anchor paragraph kept across AI edit.\n\n")
	for i := 0; i < 10; i++ {
		sb.WriteString("Trailing filler paragraph content for bottom scrolling room.\n\n")
	}

	a, projDir := newTestAppWithProject(t, map[string]string{
		"long.md": sb.String(),
	})
	tt := ui.NewTester(a.View, 1200, 720)
	defer tt.Close()
	tt.Frame()

	// Find Target anchor paragraph and place caret at offset 7 inside it, plus scroll down.
	targetLeafStart := -1
	for i := 0; i < a.doc.ed.Engine.LeafCount(); i++ {
		leaf := a.doc.ed.Engine.LeafAtIndex(i)
		if leaf.Block != nil && leaf.Block.VisibleText() == "Target anchor paragraph kept across AI edit." {
			targetLeafStart = leaf.Start
			break
		}
	}
	if targetLeafStart < 0 {
		t.Fatalf("could not locate target leaf")
	}
	a.doc.ed.SetSelection(targetLeafStart+7, targetLeafStart+7)
	a.doc.ed.Scroll.SetY(320)
	tt.Frame()

	// AI inserts a new section at the very top of the file while doc is clean.
	diskPath := filepath.Join(projDir, "long.md")
	updated := "# Long Note\n\n> Summary added by AI at the top.\n\n" + strings.TrimPrefix(sb.String(), "# Long Note\n\n")
	if err := os.WriteFile(diskPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	a.checkDisk(a.doc)
	tt.Frame()

	if a.doc.ed.Scroll.Y() < 200 {
		t.Fatalf("clean reload reset scroll position: got %.1f, want preserved near 320", a.doc.ed.Scroll.Y())
	}
	newLeaf := a.doc.ed.Engine.LeafAt(a.doc.ed.Caret)
	if newLeaf.Block == nil || newLeaf.Block.VisibleText() != "Target anchor paragraph kept across AI edit." {
		t.Fatalf("clean reload lost caret paragraph: caret=%d leaf=%q", a.doc.ed.Caret, func() string {
			if newLeaf.Block == nil {
				return ""
			}
			return newLeaf.Block.VisibleText()
		}())
	}
	if off := a.doc.ed.Caret - newLeaf.Start; off != 7 {
		t.Fatalf("clean reload caret offset inside paragraph = %d, want 7", off)
	}
}

func TestAppConflictModalDetectsMidModalDiskChange(t *testing.T) {
	initial := "# Doc\n\nLine base.\n"
	a, projDir := newTestAppWithProject(t, map[string]string{
		"doc.md": initial,
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()
	tt.Frame()

	diskPath := filepath.Join(projDir, "doc.md")
	a.doc.ed.ReplaceDocument(editor.ImportMarkdown("# Doc\n\nLine human.\n"))
	if err := os.WriteFile(diskPath, []byte("# Doc\n\nLine AI v1.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.checkDisk(a.doc)
	a.openConflictMergeModal(a.doc)
	tt.Frame()

	a.conflictMergeRes.ResolveAll(merge.ChoiceOurs)

	// AI updates the file AGAIN on disk while user is inside the merge modal!
	aiV2 := "# Doc\n\nLine AI v2 newer.\n"
	if err := os.WriteFile(diskPath, []byte(aiV2), 0o644); err != nil {
		t.Fatal(err)
	}

	// Clicking Apply must refuse stale write, keep modal open, and refresh with AI v2.
	a.applyConflictMerge()
	tt.Frame()

	if a.modal != modalConflictMerge {
		t.Fatalf("expected merge modal to stay open and refresh after mid-modal disk change")
	}
	onDisk, _ := os.ReadFile(diskPath)
	if string(onDisk) != aiV2 {
		t.Fatalf("stale merge modal overwrote newer AI v2 disk content: %q", string(onDisk))
	}
	if !strings.Contains(string(a.conflictMergeDiskRaw), "Line AI v2 newer.") {
		t.Fatalf("merge modal did not refresh to latest AI v2 disk bytes")
	}
}

func TestAppExternalChangeDeferredWhileIMEComposing(t *testing.T) {
	initial := "# Note\n\nParagraph 1.\n\nParagraph 2.\n"
	a, projDir := newTestAppWithProject(t, map[string]string{
		"ime.md": initial,
	})
	tt := ui.NewTester(a.View, 1200, 760)
	defer tt.Close()
	tt.Frame()

	// Start active IME composition at the start of the document.
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
	if !a.doc.ed.Composing() {
		t.Fatalf("expected editor to be in IME composing state")
	}

	diskPath := filepath.Join(projDir, "ime.md")
	aiDisk := "# Note\n\nParagraph 1.\n\nParagraph 2 (AI updated).\n"
	if err := os.WriteFile(diskPath, []byte(aiDisk), 0o644); err != nil {
		t.Fatal(err)
	}

	// checkDisk must defer while composing and NOT tear down marked text.
	a.checkDisk(a.doc)
	if !a.doc.ed.Composing() {
		t.Fatalf("checkDisk interrupted active IME composition")
	}
	if !a.doc.pendingDiskCheck {
		t.Fatalf("expected pendingDiskCheck=true while composing")
	}

	// Committing IME text fires OnDocumentChange which runs the deferred checkDisk + auto-merge!
	a.doc.ed.ReplaceText(nil, "你好")
	tt.Frame()

	if a.doc.pendingDiskCheck {
		t.Fatalf("expected pendingDiskCheck cleared after IME commit")
	}
	merged := a.serializeDocument(a.doc)
	if !strings.Contains(merged, "你好") || !strings.Contains(merged, "Paragraph 2 (AI updated).") {
		t.Fatalf("deferred post-IME auto-merge missed local or AI edit:\n%s", merged)
	}
}
