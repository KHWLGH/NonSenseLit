package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func newHeadlessManager(t *testing.T, cfgDir string) *Manager {
	t.Helper()
	m, err := NewManager(Config{ConfigDir: cfgDir})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	m.headless = true
	m.disableWatch = true
	m.disableNativeDialog = true
	return m
}

func makeTestPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := range 12 {
		for x := range 12 {
			img.SetRGBA(x, y, color.RGBA{R: 201, G: 59, B: 43, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	return buf.Bytes()
}

func TestNewDocStagesInMemoryNeverCreatesDiskFile(t *testing.T) {
	cfgDir := t.TempDir()
	existingDir := t.TempDir()
	existingPath := filepath.Join(existingDir, "existing.md")
	if err := os.WriteFile(existingPath, []byte("# Existing\n\nOriginal file.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Single-App mode: opening a file then calling newDocAction must NEVER write
	// any file into existingDir — it creates an in-memory untitled draft instead.
	a, err := New(Config{ConfigDir: cfgDir, OpenPath: existingPath})
	if err != nil {
		t.Fatal(err)
	}
	a.disableWatch = true
	a.disableNativeDialog = true
	tt := ui.NewTester(a.View, 1100, 720)
	defer tt.Close()

	a.newDocAction()
	tt.Frame()

	entries, err := os.ReadDir(existingDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "existing.md" {
		t.Fatalf("newDocAction polluted disk directory %q: entries=%v", existingDir, entries)
	}
	if a.doc == nil || !a.doc.isUntitled() || !a.isCleanEmptyUntitled() {
		t.Fatalf("expected clean empty untitled draft, got rel=%q standalone=%q dirty=%v", a.doc.rel, a.doc.standalonePath, a.doc.isDirty())
	}
	if a.projectRoot != "" {
		t.Fatalf("untitled draft should not remain bound to previous folder %q", a.projectRoot)
	}
	if a.sidebarOpen {
		t.Fatalf("untitled draft should start with sidebar collapsed")
	}

	// 2. Typing into the untitled draft marks it dirty in memory, suggests the
	// first heading as Save As filename, and NEVER autosaves to disk.
	a.toggleSourceMode()
	tt.Frame()
	a.doc.sourceText.Set("# Quarterly Notes\n\nStaged purely in memory.\n")
	a.onSourceTextEdited(a.doc)
	a.toggleSourceMode()
	tt.Frame()
	tt.Advance(autosaveDelay + 200*time.Millisecond)

	if !a.doc.isDirty() || !a.needsUnsavedPrompt() {
		t.Fatalf("expected edited untitled draft to be dirty and require unsaved prompt")
	}
	if got := a.suggestedSaveBaseName(a.doc); got != "Quarterly Notes" {
		t.Fatalf("suggestedSaveBaseName = %q, want %q", got, "Quarterly Notes")
	}
	// Still zero extra files in existingDir!
	entries, _ = os.ReadDir(existingDir)
	if len(entries) != 1 {
		t.Fatalf("autosave must not create disk files for untitled draft; entries=%v", entries)
	}

	// 3. Pasting an image into an unsaved draft stages it under ConfigDir cache
	// and migrates it to clean relative ./assets on first save!
	a.handlePastedImage(a.doc, makeTestPNGBytes(t))
	tt.Frame()
	stagedURLs := a.doc.ed.ImageURLs()
	if len(stagedURLs) != 1 {
		t.Fatalf("expected 1 staged pasted image URL, got %v", stagedURLs)
	}

	saveDir := t.TempDir()
	dstPath := filepath.Join(saveDir, "Quarterly Notes.md")
	if err := a.saveAsPath(dstPath); err != nil {
		t.Fatalf("saveAsPath: %v", err)
	}
	if a.doc.isUntitled() || a.doc.isDirty() {
		t.Fatalf("after saveAsPath, expected saved clean document; untitled=%v dirty=%v", a.doc.isUntitled(), a.doc.isDirty())
	}
	if a.projectRoot != saveDir || a.doc.rel != "Quarterly Notes.md" {
		t.Fatalf("after saveAsPath, folder/rel = (%q, %q), want (%q, %q)", a.projectRoot, a.doc.rel, saveDir, "Quarterly Notes.md")
	}
	savedRaw, err := os.ReadFile(dstPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	savedStr := string(savedRaw)
	if !strings.Contains(savedStr, "Staged purely in memory.") {
		t.Fatalf("saved markdown missing body:\n%s", savedStr)
	}
	if !strings.Contains(savedStr, "assets/paste-") || strings.Contains(savedStr, "untitled-images") {
		t.Fatalf("expected untitled pasted image migrated to relative assets/ path in saved markdown:\n%s", savedStr)
	}
	assetEntries, err := os.ReadDir(filepath.Join(saveDir, "assets"))
	if err != nil || len(assetEntries) != 1 {
		t.Fatalf("expected 1 migrated image file in %s/assets, got %v (err=%v)", saveDir, assetEntries, err)
	}

	// 4. Clearing all text back to blank in an untitled draft returns it to clean empty.
	a.resetToUntitledDoc()
	a.toggleSourceMode()
	a.doc.sourceText.Set("Temporary scratch")
	a.onSourceTextEdited(a.doc)
	if !a.doc.isDirty() {
		t.Fatalf("expected dirty after typing scratch")
	}
	a.doc.sourceText.Set("   \n")
	a.onSourceTextEdited(a.doc)
	if a.doc.isDirty() {
		t.Fatalf("expected whitespace-only untitled draft to be treated as clean empty")
	}
}

func TestTyporaStartupDefaultsToBlankUntitledAndOptionalReopenLast(t *testing.T) {
	cfgDir := t.TempDir()
	noteDir := t.TempDir()
	notePath := filepath.Join(noteDir, "essay.md")
	if err := os.WriteFile(notePath, []byte("# Essay\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Open a file once so prefs.json records LastFile.
	m1 := newHeadlessManager(t, cfgDir)
	if _, err := m1.OpenPath(notePath, nil); err != nil {
		t.Fatal(err)
	}
	if m1.prefs.LastFile != notePath {
		t.Fatalf("LastFile = %q, want %q", m1.prefs.LastFile, notePath)
	}

	// Default launch (StartupNewFile, Typora behavior): opens blank untitled draft.
	m2 := newHeadlessManager(t, cfgDir)
	m2.OpenInitial()
	wins2 := m2.Windows()
	if len(wins2) != 1 || !wins2[0].isCleanEmptyUntitled() {
		t.Fatalf("default launch should open 1 blank untitled draft, got %d windows", len(wins2))
	}

	// Opt-in StartupReopenLast: reopens LastFile cleanly.
	m2.prefs.StartupAction = prefs.StartupReopenLast
	if err := m2.prefsStore.Save(m2.prefs); err != nil {
		t.Fatal(err)
	}
	m3 := newHeadlessManager(t, cfgDir)
	m3.OpenInitial()
	wins3 := m3.Windows()
	if len(wins3) != 1 || !sameDiskFile(wins3[0].docDiskPath(wins3[0].doc), notePath) {
		t.Fatalf("StartupReopenLast should reopen %q, got %d windows", notePath, len(wins3))
	}
}

func TestMultiWindowOpenDedupReuseAndSecondInstance(t *testing.T) {
	cfgDir := t.TempDir()
	dir := t.TempDir()
	fileA := filepath.Join(dir, "alpha.md")
	fileB := filepath.Join(dir, "beta.md")
	fileC := filepath.Join(dir, "gamma.md")
	for _, f := range []struct{ p, c string }{
		{fileA, "# Alpha\n\nSee [Beta](./beta.md).\n"},
		{fileB, "# Beta\n\nSecond document.\n"},
		{fileC, "# Gamma\n\nThird document.\n"},
	} {
		if err := os.WriteFile(f.p, []byte(f.c), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	m := newHeadlessManager(t, cfgDir)
	var focused []*App
	m.onFocusWindow = func(a *App) { focused = append(focused, a) }

	// 1. Initial launch -> 1 blank untitled window.
	m.OpenInitial()
	if len(m.Windows()) != 1 || !m.Windows()[0].isCleanEmptyUntitled() {
		t.Fatalf("expected 1 blank untitled window initially")
	}
	w1 := m.Windows()[0]

	// 2. Second instance opens alpha.md -> reuses the clean empty untitled window!
	m.HandleSecondInstance([]string{fileA}, "")
	if len(m.Windows()) != 1 {
		t.Fatalf("opening file with sole empty untitled window should reuse it, got %d windows", len(m.Windows()))
	}
	if !sameDiskFile(w1.docDiskPath(w1.doc), fileA) {
		t.Fatalf("w1 path = %q, want %q", w1.docDiskPath(w1.doc), fileA)
	}

	// 3. Second instance launched with NO args -> spawns a new untitled window!
	m.HandleSecondInstance(nil, "")
	if len(m.Windows()) != 2 {
		t.Fatalf("second instance with no args should open a new window, got %d", len(m.Windows()))
	}
	w2 := m.Windows()[1]
	if !w2.isCleanEmptyUntitled() {
		t.Fatalf("second window should be clean empty untitled draft")
	}

	// 4. Ctrl+N / newDocAction from w1 (alpha.md) opens a 3rd untitled window ("未命名 2")
	// WITHOUT creating any file on disk and WITHOUT disturbing w1!
	w1.newDocAction()
	if len(m.Windows()) != 3 {
		t.Fatalf("newDocAction should open new untitled window, got %d windows", len(m.Windows()))
	}
	w3 := m.Windows()[2]
	if w3.doc.untitledIndex != 2 {
		t.Fatalf("second simultaneous untitled draft index = %d, want 2", w3.doc.untitledIndex)
	}
	dirEntries, _ := os.ReadDir(dir)
	if len(dirEntries) != 3 {
		t.Fatalf("newDocAction must never create files in %q; entries=%v", dir, dirEntries)
	}

	// 5. Opening beta.md from w1 (which already has alpha.md) opens a dedicated window.
	wB, err := m.OpenPath(fileB, w1)
	if err != nil {
		t.Fatal(err)
	}
	if wB == w1 || len(m.Windows()) != 4 {
		t.Fatalf("opening beta.md from occupied w1 should spawn a 4th window; len=%d", len(m.Windows()))
	}

	// 6. Opening alpha.md AGAIN (e.g. Explorer double-click or MyGo post-second-instance
	// deliverArgs OnOpenFile) deduplicates and focuses w1 instead of duplicating!
	focused = nil
	m.HandleSecondInstance([]string{fileA}, "")
	if len(m.Windows()) != 4 {
		t.Fatalf("reopening alpha.md must not create duplicate window; len=%d", len(m.Windows()))
	}
	if m.ActiveWindow() != w1 || len(focused) == 0 || focused[len(focused)-1] != w1 {
		t.Fatalf("reopening alpha.md should focus w1; active=%p want=%p", m.ActiveWindow(), w1)
	}

	// 7. Clicking relative link [Beta](./beta.md) or sibling doc in w1 focuses existing wB!
	focused = nil
	w1.followLink("./beta.md")
	if m.ActiveWindow() != wB || !sameDiskFile(w1.docDiskPath(w1.doc), fileA) {
		t.Fatalf("following link to already-open beta.md should focus wB without replacing w1")
	}
	w1.switchToProjectDoc("beta.md")
	if m.ActiveWindow() != wB {
		t.Fatalf("switchToProjectDoc to already-open beta.md should focus wB")
	}

	// 8. Dropping multiple .md files on w1 opens gamma.md in a new window and focuses alpha.md.
	w1.handleWindowDrop([]string{fileC, fileA})
	if len(m.Windows()) != 5 {
		t.Fatalf("dropping gamma.md + alpha.md should open 1 new window (gamma) and focus alpha; len=%d", len(m.Windows()))
	}

	// 9. Title-bar switcher UI lists open windows and lets user switch in 1 click!
	w1.prefs.Language = "en"
	w1.applyLanguage()
	tt := ui.NewTester(w1.View, 1100, 720)
	defer tt.Close()
	if err := tt.Click("alpha"); err != nil {
		t.Fatalf("click title switcher pill: %v", err)
	}
	if !tt.HasText("Untitled 2") {
		t.Fatalf("expected title switcher popover to list other open window 'Untitled 2'; texts=%v", tt.Texts())
	}
	if err := tt.Click("Untitled 2"); err != nil {
		t.Fatalf("click Untitled 2 in title switcher: %v", err)
	}
	if m.ActiveWindow() != w3 {
		t.Fatalf("clicking Untitled 2 in title switcher did not focus w3")
	}
}

func TestMultiWindowPrefsThemeLanguageAndFileSync(t *testing.T) {
	cfgDir := t.TempDir()
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.md")
	fileB := filepath.Join(dir, "b.md")
	if err := os.WriteFile(fileA, []byte("# Doc A\n\nsharedToken in A.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("# Doc B\n\nsharedToken in B.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newHeadlessManager(t, cfgDir)
	wA, err := m.OpenPath(fileA, nil)
	if err != nil {
		t.Fatal(err)
	}
	wB, err := m.OpenPath(fileB, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Theme change in Window A syncs live to Window B!
	revBefore := wB.optionsRevision
	wA.setTheme(prefs.ThemeMidnight)
	if wB.activeThemeID() != prefs.ThemeMidnight || wB.optionsRevision <= revBefore {
		t.Fatalf("theme change did not sync to Window B: theme=%q rev=%d->%d", wB.activeThemeID(), revBefore, wB.optionsRevision)
	}

	// 2. Keybinding change in Window A syncs live to Window B!
	keyGenBefore := wB.keyGen
	wA.setKeyBinding("sidebar", wA.combos("palette")[0])
	if wB.keyGen <= keyGenBefore {
		t.Fatalf("keybinding change did not propagate to Window B: keyGen=%d->%d", keyGenBefore, wB.keyGen)
	}

	// 3. Language change in Window A syncs live to Window B!
	wA.setLanguage("en")
	if wB.prefs.Language != "en" {
		t.Fatalf("language change did not sync to Window B: lang=%q", wB.prefs.Language)
	}

	// 4. Folder ReplaceInProject in Window A immediately reloads clean Window B from disk!
	filesChanged, totalRep, err := wA.ReplaceInProject("sharedToken", "syncedToken", true)
	if err != nil || filesChanged != 2 || totalRep != 2 {
		t.Fatalf("ReplaceInProject = (%d, %d, %v), want (2, 2, nil)", filesChanged, totalRep, err)
	}
	gotB := wB.serializeDocument(wB.doc)
	if !strings.Contains(gotB, "syncedToken") {
		t.Fatalf("Window B did not live-reload after cross-file replace in Window A:\n%s", gotB)
	}
}

func TestMultiWindowCloseUnsavedAndQuitAll(t *testing.T) {
	cfgDir := t.TempDir()
	dir := t.TempDir()
	savedFile := filepath.Join(dir, "saved.md")
	if err := os.WriteFile(savedFile, []byte("# Saved\n\nInitial.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newHeadlessManager(t, cfgDir)
	wClean := m.OpenNewUntitled(nil)
	wDirty := m.OpenNewUntitled(nil)
	wSaved, err := m.OpenPath(savedFile, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Edit dirty untitled draft.
	wDirty.toggleSourceMode()
	wDirty.doc.sourceText.Set("# Unsaved Draft\n\nDo not lose me.")
	wDirty.onSourceTextEdited(wDirty.doc)
	wDirty.toggleSourceMode()

	// Edit saved file (autosave is ON by default).
	wSaved.toggleSourceMode()
	wSaved.doc.sourceText.Set("# Saved\n\nEdited before close.\n")
	wSaved.onSourceTextEdited(wSaved.doc)
	wSaved.toggleSourceMode()

	// 1. Clean empty untitled closes immediately without modal.
	if !m.RequestWindowClose(wClean) {
		t.Fatalf("clean empty untitled window should close immediately")
	}
	if len(m.Windows()) != 2 {
		t.Fatalf("remaining windows = %d, want 2", len(m.Windows()))
	}

	// 2. Dirty saved doc with autosave ON flushes to disk and closes immediately.
	if !m.RequestWindowClose(wSaved) {
		t.Fatalf("saved doc with autosave ON should save and close immediately")
	}
	raw, _ := os.ReadFile(savedFile)
	if !strings.Contains(string(raw), "Edited before close.") {
		t.Fatalf("closing saved doc did not flush edits to disk:\n%s", string(raw))
	}

	// 3. Dirty untitled draft prevents close and displays unsaved confirmation modal.
	m.quittingAll = true
	if m.RequestWindowClose(wDirty) {
		t.Fatalf("dirty untitled draft should prevent close and prompt")
	}
	if wDirty.modal != modalUnsaved {
		t.Fatalf("modal = %v, want modalUnsaved", wDirty.modal)
	}
	// Canceling dismisses modal and aborts quittingAll.
	wDirty.closeModal()
	if m.quittingAll || wDirty.closed {
		t.Fatalf("canceling unsaved modal should clear quittingAll and keep window open")
	}

	// Re-request close and discard via UI button -> closes cleanly!
	tt := ui.NewTester(wDirty.View, 1000, 680)
	defer tt.Close()
	wDirty.prefs.Language = "en"
	wDirty.applyLanguage()
	if m.RequestWindowClose(wDirty) {
		t.Fatalf("expected unsaved modal again")
	}
	tt.Frame()
	if err := tt.Click("Don't Save"); err != nil {
		t.Fatalf("click Don't Save in unsaved modal (texts=%v): %v", tt.Texts(), err)
	}
	if !wDirty.closed || len(m.Windows()) != 0 {
		t.Fatalf("discarding dirty untitled draft did not close window; closed=%v remaining=%d", wDirty.closed, len(m.Windows()))
	}
}

func TestCascadeWindowGeometryAndArgsParsing(t *testing.T) {
	work := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}

	// Normal cascade shifts +28,+28 keeping reference dimensions.
	pos, w, h := computeCascadeRect(mygo.Rectangle{X: 200, Y: 120, Width: 1200, Height: 780}, false, work, 1)
	if pos.X != 228 || pos.Y != 148 || w != 1200 || h != 780 {
		t.Fatalf("normal cascade = (%+v, %dx%d), want (228,148, 1200x780)", pos, w, h)
	}

	// Near bottom-right edge wraps cleanly back inside work area.
	posEdge, wEdge, hEdge := computeCascadeRect(mygo.Rectangle{X: 720, Y: 260, Width: 1200, Height: 780}, false, work, 2)
	if posEdge.X < work.X || posEdge.Y < work.Y || posEdge.X+wEdge > work.X+work.Width || posEdge.Y+hEdge > work.Y+work.Height {
		t.Fatalf("edge cascade escaped workArea: pos=%+v size=%dx%d work=%+v", posEdge, wEdge, hEdge, work)
	}

	// Maximized reference opens a centered, non-maximized default window inside workArea.
	posMax, wMax, hMax := computeCascadeRect(work, true, work, 1)
	if wMax != defaultWindowWidth || hMax != defaultWindowHeight || posMax.X < work.X || posMax.Y < work.Y {
		t.Fatalf("maximized cascade = (%+v, %dx%d)", posMax, wMax, hMax)
	}

	// parseInstanceArgs supports --new-window, file:// URIs, deduplication, and filters non-md.
	dir := t.TempDir()
	note := filepath.Join(dir, "hello world.md")
	other := filepath.Join(dir, "ignored.txt")
	_ = os.WriteFile(note, []byte("# Hi\n"), 0o644)
	_ = os.WriteFile(other, []byte("txt"), 0o644)
	fileURI := (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(note)}).String()

	paths, newWin := parseInstanceArgs([]string{"--new-window", "hello world.md", fileURI, "ignored.txt"}, dir)
	if !newWin {
		t.Fatalf("expected newWin=true for --new-window flag")
	}
	if len(paths) != 1 || !sameDiskFile(paths[0], note) {
		t.Fatalf("parseInstanceArgs = %v, want single deduped %q", paths, note)
	}
}

func TestManagerOpenPathFileURIAndPreReadyQueue(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "笔记 space.md")
	if err := os.WriteFile(note, []byte("# 笔记\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uriPath := filepath.ToSlash(note)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	fileURI := (&url.URL{Scheme: "file", Path: uriPath}).String()

	// 1. Pre-ready HandleOpenFile queues path so OpenInitial opens it directly without an extra blank window.
	m, err := NewManager(Config{ConfigDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	m.disableWatch = true
	m.disableNativeDialog = true
	m.HandleOpenFile(fileURI)
	if len(m.pendingOpenFiles) != 1 {
		t.Fatalf("pendingOpenFiles = %v, want 1 queued path before OnReady", m.pendingOpenFiles)
	}
	m.headless = true
	m.ready = true
	m.OpenInitial()
	if len(m.Windows()) != 1 {
		t.Fatalf("expected exactly 1 window from queued pre-ready OnOpenFile, got %d", len(m.Windows()))
	}
	if !sameDiskFile(m.Windows()[0].docDiskPath(m.Windows()[0].doc), note) {
		t.Fatalf("opened doc = %q, want %q", m.Windows()[0].docDiskPath(m.Windows()[0].doc), note)
	}

	// 2. Direct OpenPath with a percent-encoded file:// URI deduplicates and focuses the existing window.
	w2, err := m.OpenPath(fileURI, nil)
	if err != nil {
		t.Fatalf("OpenPath(fileURI): %v", err)
	}
	if w2 != m.Windows()[0] || len(m.Windows()) != 1 {
		t.Fatalf("expected OpenPath(fileURI) to focus existing window; len=%d", len(m.Windows()))
	}
}
