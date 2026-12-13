package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestAppProjectOpenAndZeroPollution(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"01-intro.md":         "# Welcome to NonSenseLit\n\nParagraph text.\n",
		"essays/manifesto.md": "# Manifesto\n\n## Core Values\n\nFlat and clean.\n",
	})

	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()

	if !a.sidebarOpen {
		t.Fatalf("expected sidebar open by default when opening project folder")
	}
	if !tester.HasText("01-intro") {
		t.Fatalf("expected sidebar Files tree to show 01-intro; texts=%v", tester.Texts())
	}
	if !tester.HasText("LF") {
		t.Fatalf("expected bottom status bar to display line ending LF")
	}

	// Switch to Outline tab and verify heading renders.
	a.setSidebarTab(prefs.SidebarTabOutline)
	tester.Frame()
	if !tester.HasText("Welcome to NonSenseLit") {
		items, active := a.docOutlineItems(a.doc)
		t.Fatalf("expected Outline tab to render document heading (rel=%q, tab=%q, items=%+v, active=%d, texts=%v)",
			a.doc.rel, a.sidebarTab, items, active, tester.Texts())
	}

	// Open second document inside subdirectory.
	if err := a.openProjectDoc("essays/manifesto.md", true); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("Core Values") {
		t.Fatalf("expected Outline to update with Core Values heading")
	}

	// Verify ZERO hidden directories/files inside project directory; state lives under ConfigDir.
	assertZeroProjectPollution(t, projDir)
	if _, err := os.Stat(filepath.Join(a.cfg.ConfigDir, "prefs.json")); err != nil {
		t.Fatalf("expected prefs.json inside ConfigDir: %v", err)
	}
}

func TestAppStandaloneSingleFileAndUntitled(t *testing.T) {
	// 1. Standalone single .md file -> sidebar collapsed by default!
	cfgDir := t.TempDir()
	singleDir := t.TempDir()
	singlePath := filepath.Join(singleDir, "solo.md")
	if err := os.WriteFile(singlePath, []byte("# Solo Note\n\nJust one file.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{ConfigDir: cfgDir, OpenPath: singlePath})
	if err != nil {
		t.Fatal(err)
	}
	a.disableWatch = true
	a.disableNativeDialog = true

	tester := ui.NewTester(a.View, 1100, 720)
	defer tester.Close()

	if a.sidebarOpen {
		t.Fatalf("standalone single .md should collapse sidebar by default")
	}
	if a.projectRoot != "" {
		t.Fatalf("standalone single .md should not set projectRoot, got %q", a.projectRoot)
	}
	if !tester.HasText("solo") {
		t.Fatalf("expected top bar to display standalone title 'solo'")
	}
	assertZeroProjectPollution(t, singleDir)

	// 2. Fresh launch with no OpenPath and no LastProject -> blank untitled doc!
	cfgDir2 := t.TempDir()
	a2, err := New(Config{ConfigDir: cfgDir2})
	if err != nil {
		t.Fatal(err)
	}
	a2.disableWatch = true
	a2.disableNativeDialog = true
	tester2 := ui.NewTester(a2.View, 1000, 680)
	defer tester2.Close()

	if a2.doc == nil || !a2.doc.isUntitled() {
		t.Fatalf("expected blank untitled doc on clean launch")
	}
	if a2.sidebarOpen {
		t.Fatalf("expected sidebar collapsed on blank untitled launch")
	}
}

func TestAppSourceModeToggleSyncAndAutosave(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"draft.md": "# Draft Title\n\nOriginal paragraph.\n",
	})
	tester := ui.NewTester(a.View, 1200, 760)
	defer tester.Close()

	// Toggle into Source Mode (Ctrl+/).
	a.toggleSourceMode()
	tester.Frame()
	if !a.sourceMode {
		t.Fatalf("expected sourceMode=true after toggle")
	}
	if got := a.doc.sourceText.Peek(); !strings.Contains(got, "Original paragraph.") {
		t.Fatalf("sourceText missing original content: %q", got)
	}

	// Edit source text and advance timer past autosaveDelay (no sleeping!).
	a.doc.sourceText.Set("# Updated Heading\n\nEdited from source mode.\n")
	a.onSourceTextEdited(a.doc)
	tester.Frame()
	tester.Advance(autosaveDelay + 150*time.Millisecond)

	// Toggle back to WYSIWYG and verify editor + disk both updated!
	a.toggleSourceMode()
	tester.Frame()
	if a.sourceMode {
		t.Fatalf("expected sourceMode=false after toggling back")
	}
	items, _ := a.docOutlineItems(a.doc)
	if len(items) == 0 || items[0].Text != "Updated Heading" {
		t.Fatalf("WYSIWYG editor did not sync heading from source mode: %+v", items)
	}
	onDisk, err := os.ReadFile(filepath.Join(projDir, "draft.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(onDisk), "Edited from source mode.") {
		t.Fatalf("autosave did not flush source edit to disk:\n%s", string(onDisk))
	}
}

func TestAppPaletteAndProjectSearchReplaceUndo(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"alpha.md": "# Alpha\n\nNonSenseLit replaces legacyToken here.\n",
		"文学笔记.md":  "# 文学笔记\n\nAnother legacyToken occurrence.\n",
	})
	tester := ui.NewTester(a.View, 1200, 760)
	defer tester.Close()

	// 1. Quick Switcher (Ctrl+P) with Chinese pinyin query.
	a.openPalette(false)
	a.paletteQuery.Set("wxbj")
	tester.Frame()
	res := a.paletteResults("wxbj")
	if len(res) == 0 || res[0].label != "文学笔记" {
		t.Fatalf("palette pinyin search 'wxbj' failed: %+v", res)
	}
	res[0].run()
	a.closeModal()
	tester.Frame()
	if a.doc.rel != "文学笔记.md" {
		t.Fatalf("palette run did not open 文学笔记.md; active=%q", a.doc.rel)
	}

	// 2. Project-wide search & replace + one-step Undo!
	a.openProjectSearch()
	a.searchQuery.Set("legacyToken")
	tester.Frame()
	hits := a.SearchProjectLines("legacyToken", true, 50)
	if len(hits) != 2 {
		t.Fatalf("expected 2 project search hits, got %d (%+v)", len(hits), hits)
	}

	filesChanged, totalRep, err := a.ReplaceInProject("legacyToken", "zineToken", true)
	if err != nil {
		t.Fatalf("ReplaceInProject: %v", err)
	}
	if filesChanged != 2 || totalRep != 2 {
		t.Fatalf("ReplaceInProject = (%d files, %d reps), want (2, 2)", filesChanged, totalRep)
	}
	bAlpha, _ := os.ReadFile(filepath.Join(projDir, "alpha.md"))
	if !strings.Contains(string(bAlpha), "zineToken") {
		t.Fatalf("alpha.md not replaced: %s", string(bAlpha))
	}

	// Trigger one-step undo from toast bar.
	if a.toastUndo == nil {
		t.Fatalf("expected toastUndo callback after project replace")
	}
	a.toastUndo()
	tester.Frame()
	bAlphaUndo, _ := os.ReadFile(filepath.Join(projDir, "alpha.md"))
	if !strings.Contains(string(bAlphaUndo), "legacyToken") {
		t.Fatalf("undo did not restore alpha.md: %s", string(bAlphaUndo))
	}
}

func TestAppThemesLineEndingFocusAndSettings(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"note.md": "# Note\n\nLine 1.\nLine 2.\n",
	})
	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()

	// Cycle through all 4 Zine themes cleanly.
	for _, want := range []string{prefs.ThemeBungaku, prefs.ThemeMidnight, prefs.ThemeSepia, prefs.ThemeMono} {
		a.setTheme(want)
		tester.Frame()
		if a.activeThemeID() != want {
			t.Fatalf("theme = %q, want %q", a.activeThemeID(), want)
		}
	}

	// Toggle line ending LF -> CRLF and verify file written with \r\n!
	if a.lineEndingLabel(a.doc) != "LF" {
		t.Fatalf("initial line ending = %q, want LF", a.lineEndingLabel(a.doc))
	}
	a.toggleLineEnding()
	tester.Frame()
	if a.lineEndingLabel(a.doc) != "CRLF" {
		t.Fatalf("toggled line ending = %q, want CRLF", a.lineEndingLabel(a.doc))
	}
	raw, _ := os.ReadFile(filepath.Join(projDir, "note.md"))
	if !strings.Contains(string(raw), "\r\n") {
		t.Fatalf("expected CRLF written to note.md, got %q", string(raw))
	}

	// Focus mode hides sidebar and status bar cleanly.
	a.toggleFocusMode()
	tester.Frame()
	if !a.focusMode || a.sidebarOpen {
		t.Fatalf("focusMode should hide sidebar")
	}
	a.toggleFocusMode()
	tester.Frame()

	// Settings modal renders all 4 tabs cleanly without panics.
	for tab := 0; tab < 4; tab++ {
		a.openSettings(tab)
		tester.Frame()
	}
	a.closeModal()
	tester.Frame()
}

func TestAppSettingsLiveReactiveUpdates(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"note.md": "# Settings Live Test\n",
	})
	a.prefs.Language = "zh-CN"
	a.applyLanguage()
	a.prefs.ImageInsertMode = prefs.ImageInsertInPlace
	a.prefs.FontSize = 16

	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()

	// 1. Images tab: clicking "集中管理" hides in-place-only rows live without reopening modal!
	a.openSettings(2)
	tester.Frame()
	if !tester.HasText("剪贴板截图保存位置") {
		t.Fatalf("expected in-place clipboard fallback row visible initially")
	}
	if err := tester.Click("集中管理"); err != nil {
		t.Fatalf("click 集中管理: %v", err)
	}
	if a.prefs.EffectiveImageInsertMode() != prefs.ImageInsertAssets {
		t.Fatalf("mode = %q, want assets", a.prefs.EffectiveImageInsertMode())
	}
	if tester.HasText("剪贴板截图保存位置") {
		t.Fatalf("settings UI stayed stale after switching to assets mode")
	}
	if err := tester.Click("原位引用"); err != nil {
		t.Fatalf("click 原位引用: %v", err)
	}
	if !tester.HasText("剪贴板截图保存位置") {
		t.Fatalf("settings UI did not restore in-place rows after switching back")
	}

	// 2. Appearance tab: clicking "A+" updates displayed font size live!
	a.openSettings(1)
	tester.Frame()
	if !tester.HasText("16 px") {
		t.Fatalf("expected initial font size 16 px; texts=%v", tester.Texts())
	}
	if err := tester.Click("A+"); err != nil {
		t.Fatalf("click A+: %v", err)
	}
	if !tester.HasText("17 px") {
		t.Fatalf("font size label did not update live to 17 px after clicking A+; texts=%v", tester.Texts())
	}
}

func TestDocumentArgumentsWithWorkingDir(t *testing.T) {
	otherDir := t.TempDir()
	notePath := filepath.Join(otherDir, "note.md")
	if err := os.WriteFile(notePath, []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(otherDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	got := documentArguments([]string{"--flag", "./note.md", ".", "./missing.md", "sub"}, otherDir)
	if len(got) != 3 {
		t.Fatalf("documentArguments got %v, want 3 entries", got)
	}
	if got[0] != notePath {
		t.Fatalf("got[0] = %q, want %q", got[0], notePath)
	}
	if got[1] != filepath.Clean(otherDir) {
		t.Fatalf("got[1] = %q, want %q", got[1], filepath.Clean(otherDir))
	}
	if got[2] != subDir {
		t.Fatalf("got[2] = %q, want %q", got[2], subDir)
	}
}

func TestReplaceAllStringUnicodeCaseInsensitive(t *testing.T) {
	// 'İ' (U+0130, 2 UTF-8 bytes) lowercases to "i\u0307" (3 bytes) and
	// 'K' (U+212A, 3 UTF-8 bytes) lowercases to "k" (1 byte).
	src := "İstanbul foo and FOO and Kelvin Foo $1"
	got, n := replaceAllString(src, "foo", "$bar", false)
	want := "İstanbul $bar and $bar and Kelvin $bar $1"
	if n != 3 || got != want {
		t.Fatalf("replaceAllString = (%q, %d), want (%q, 3)", got, n, want)
	}
}
