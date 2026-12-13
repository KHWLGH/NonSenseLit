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
		"01-intro.md":         "# Welcome to NonSenseLit\n\n## Quick Start\n\nParagraph text.\n",
		"essays/manifesto.md": "# Manifesto\n\n## Core Values\n\nFlat and clean.\n",
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()

	if !a.sidebarOpen {
		t.Fatalf("expected Outline sidebar open by default when opening project folder")
	}
	// Pure Outline-only sidebar: shows Outline header & headings, NO Files tab.
	if !tester.HasText("Outline") {
		t.Fatalf("expected pure-Outline sidebar header; texts=%v", tester.Texts())
	}
	if tester.HasExactText("Files") {
		t.Fatalf("unexpected legacy Files sidebar tab present; texts=%v", tester.Texts())
	}
	if !tester.HasText("Welcome to NonSenseLit") || !tester.HasText("Quick Start") {
		t.Fatalf("expected Outline sidebar to render headings of 01-intro.md; texts=%v", tester.Texts())
	}
	// Folio footer keeps WYSIWYG writing mode clean by hiding LF/CRLF until source mode.
	if tester.HasExactText("LF") {
		t.Fatalf("expected WYSIWYG folio footer to omit LF indicator; texts=%v", tester.Texts())
	}
	// Verify centered running title aligns geometrically with the prose column axis.
	titleBox, ok := tester.Find("01-intro")
	if !ok {
		t.Fatalf("could not find topbar title bounds")
	}
	paneX := a.sidebarWidth
	proseCenter := paneX + a.doc.ed.Padding() + a.doc.ed.BodyWidth()/2
	titleCenter := titleBox.X + titleBox.W/2
	if diff := proseCenter - titleCenter; diff < -16 || diff > 16 {
		t.Fatalf("topbar title center (%.1f) misaligned with prose center (%.1f), diff=%.1f", titleCenter, proseCenter, diff)
	}

	// Click centered document title pill to open the Project Notes Switcher popover
	// and switch directly to essays/manifesto.md.
	if err := tester.Click("01-intro"); err != nil {
		t.Fatalf("click topbar title switcher pill: %v", err)
	}
	if !a.projectSwitcherOpen.Peek() {
		t.Fatalf("clicking title pill did not open project switcher popover")
	}
	if err := tester.Click("manifesto  ·  essays"); err != nil {
		t.Fatalf("click manifesto in title-bar notes switcher (texts=%v): %v", tester.Texts(), err)
	}
	if a.doc == nil || a.doc.rel != "essays/manifesto.md" {
		t.Fatalf("after title switcher click, active doc = %v, want essays/manifesto.md", a.doc)
	}
	if !tester.HasText("Core Values") {
		t.Fatalf("expected Outline sidebar to update with Core Values heading; texts=%v", tester.Texts())
	}

	// Rename current note via rename modal and verify UI + disk update cleanly.
	a.openRenameModal()
	tester.Frame()
	a.renameInput.Set("zine-manifesto")
	if err := tester.Click("Rename"); err != nil {
		t.Fatalf("click Rename confirm: %v", err)
	}
	if a.doc.rel != "essays/zine-manifesto.md" {
		t.Fatalf("after rename, active doc = %q, want essays/zine-manifesto.md", a.doc.rel)
	}
	if !tester.HasText("zine-manifesto") {
		t.Fatalf("expected top bar title to update to zine-manifesto; texts=%v", tester.Texts())
	}

	// Verify ZERO hidden directories/files inside project directory; state lives under ConfigDir.
	assertZeroProjectPollution(t, projDir)
	if _, err := os.Stat(filepath.Join(a.cfg.ConfigDir, "prefs.json")); err != nil {
		t.Fatalf("expected prefs.json inside ConfigDir: %v", err)
	}
}

func TestAppStandaloneSingleFileAndUntitled(t *testing.T) {
	// 1. Opening a .md document directly attaches its parent directory silently
	//    for sibling switching, relative links, and recent document history.
	cfgDir := t.TempDir()
	singleDir := t.TempDir()
	singlePath := filepath.Join(singleDir, "solo.md")
	siblingPath := filepath.Join(singleDir, "companion.md")
	if err := os.WriteFile(singlePath, []byte("# Solo Note\n\nSee [Companion](companion.md).\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(siblingPath, []byte("# Companion\n\nSibling file.\n"), 0o644); err != nil {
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

	if a.projectRoot != singleDir {
		t.Fatalf("opening document should silently attach parent folder %q, got %q", singleDir, a.projectRoot)
	}
	if len(a.projectDocs) != 2 {
		t.Fatalf("expected sibling docs discovered in parent dir, got %v", a.projectDocs)
	}
	if a.prefs.LastFile != singlePath || len(a.prefs.RecentFiles) == 0 || a.prefs.RecentFiles[0] != singlePath {
		t.Fatalf("expected LastFile/RecentFiles to record %q, got last=%q recent=%v", singlePath, a.prefs.LastFile, a.prefs.RecentFiles)
	}
	if !tester.HasText("solo") {
		t.Fatalf("expected top bar to display document title 'solo'")
	}
	// Verify "Open Project Folder" UI remnants are removed from title switcher menu.
	if err := tester.Click("solo"); err != nil {
		t.Fatalf("click title pill: %v", err)
	}
	if tester.HasText("打开项目文件夹") || tester.HasText("Open Folder") || tester.HasText("关闭当前目录") {
		t.Fatalf("legacy project-folder menu items should be removed; texts=%v", tester.Texts())
	}
	assertZeroProjectPollution(t, singleDir)

	// 2. Fresh launch with no OpenPath and no LastFile/LastProject -> blank untitled doc!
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
	if !tester.HasText("LF") {
		t.Fatalf("expected source mode status bar to display LF toggle; texts=%v", tester.Texts())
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

func TestAppLightDarkToggleAndStandaloneAbout(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"note.md": "# Note\n",
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()

	// Select Sepia (a light theme), then toggle Light <-> Dark repeatedly:
	// main toggle must strictly flip between Midnight and the last light theme (Sepia).
	a.setTheme(prefs.ThemeSepia)
	tester.Frame()
	a.toggleLightDark()
	tester.Frame()
	if a.activeThemeID() != prefs.ThemeMidnight {
		t.Fatalf("after first toggle from Sepia, theme = %q, want midnight", a.activeThemeID())
	}
	a.toggleLightDark()
	tester.Frame()
	if a.activeThemeID() != prefs.ThemeSepia {
		t.Fatalf("after second toggle from Midnight, theme = %q, want sepia", a.activeThemeID())
	}
	// Switching to Mono updates LastLightTheme; Dark -> Light returns to Mono.
	a.setTheme(prefs.ThemeMono)
	a.toggleLightDark()
	if a.activeThemeID() != prefs.ThemeMidnight {
		t.Fatalf("expected midnight after toggle from mono, got %q", a.activeThemeID())
	}
	a.toggleLightDark()
	if a.activeThemeID() != prefs.ThemeMono {
		t.Fatalf("expected mono restored from midnight, got %q", a.activeThemeID())
	}

	// Standalone About page opens independently of Settings and shows colophon metadata.
	a.openAbout()
	tester.Frame()
	if a.modal != modalAbout {
		t.Fatalf("modal = %v, want modalAbout", a.modal)
	}
	if !tester.HasText("NonSenseLit") || !tester.HasText("v"+Version) || !tester.HasText("Pure-Go") {
		t.Fatalf("standalone About modal missing colophon text; texts=%v", tester.Texts())
	}
	a.closeModal()
	tester.Frame()
}

func TestAppFooterOmitsRedundantSidebarButton(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"features.md": `## 核心功能

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>分组组织、关联目录与多视图浏览</strong><br />
      <sub><code>GRID · LIST · LINKED FOLDER</code></sub><br /><br />
      支持一级分组与二级分类、拖拽排序和跨组移动。
    </td>
    <td width="50%" valign="top">
      <strong>即时检索与全键盘流</strong><br />
      <sub><code>PINYIN · KEYBOARD</code></sub><br /><br />
      按名称、别名和备注搜索。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>全屏游戏勿扰保护</strong><br />
      <sub><code>FULLSCREEN DND</code></sub><br /><br />
      自动检测全屏应用并支持严格保护程序列表。
    </td>
    <td width="50%" valign="top">
      <strong>单库离线便携与外观定制</strong><br />
      <sub><code>SQLITE WAL · UI SCALE · I18N</code></sub><br /><br />
      数据保存在同级目录 <code>raptim.db</code>，支持 <code>80%-150%</code> 精细缩放。
    </td>
  </tr>
</table>
`,
	})
	tester := ui.NewTester(a.View, 1180, 680)
	defer tester.Close()
	tester.Advance(60 * time.Millisecond)
	tester.Frame()

	// Footer should only keep source mode toggle on the left, NOT a duplicate sidebar button
	// (the top-left window chrome already hosts the sidebar toggle).
	if box, ok := tester.Find("侧边栏"); ok && box.Y > 600 {
		t.Fatalf("found redundant sidebar button in footer at %+v", box)
	}
	if p := os.Getenv("NONSENSELIT_VERIFY_PNG"); p != "" {
		savePNG(t, p, tester.Image())
	}
}

func TestAppSidebarTransitionAndOutlineJump(t *testing.T) {
	var body strings.Builder
	body.WriteString("# Chapter One\n\n")
	for i := range 25 {
		body.WriteString("Opening section filler paragraph line ")
		body.WriteString(strings.Repeat("word ", 18))
		body.WriteString("\n\n")
		_ = i
	}
	body.WriteString("## Middle Section\n\n")
	for range 25 {
		body.WriteString("Middle section filler paragraph line " + strings.Repeat("prose ", 18) + "\n\n")
	}
	body.WriteString("## Final Chapter\n\nTarget destination paragraph at the bottom.\n")

	a, _ := newTestAppWithProject(t, map[string]string{
		"long.md": body.String(),
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tester := ui.NewTester(a.View, 1200, 720)
	defer tester.Close()
	tester.Frame()

	// 1. Verify sidebar collapse & reopen animate width smoothly (intermediate frames, not 1-frame snap!).
	openBox, ok := tester.Find("long")
	if !ok {
		t.Fatalf("could not find topbar title")
	}
	// Sidebar open -> paper sheet starts at x ~ 232, so centered title X is shifted right by sidebarWidth/2 (~116px) vs closed.
	openTitleX := openBox.X

	a.toggleSidebar()
	tester.Advance(90 * time.Millisecond)
	midCloseBox, _ := tester.Find("long")
	tester.Advance(260 * time.Millisecond)
	closedBox, _ := tester.Find("long")

	// Title X shifts left by ~sidebarWidth/2 (~116px) as sidebar collapses 232 -> 0.
	if !(midCloseBox.X < openTitleX-10 && midCloseBox.X > closedBox.X+10) {
		t.Fatalf("sidebar collapse did not animate smoothly: openX=%.1f midX=%.1f closedX=%.1f", openTitleX, midCloseBox.X, closedBox.X)
	}

	a.toggleSidebar()
	tester.Advance(90 * time.Millisecond)
	midOpenBox, _ := tester.Find("long")
	tester.Advance(260 * time.Millisecond)
	reopenBox, _ := tester.Find("long")

	if !(midOpenBox.X > closedBox.X+10 && midOpenBox.X < reopenBox.X-10) {
		t.Fatalf("sidebar reopen did not animate smoothly: closedX=%.1f midX=%.1f reopenX=%.1f", closedBox.X, midOpenBox.X, reopenBox.X)
	}

	// 2. Verify clicking an outline heading in the sidebar actually scrolls the editor!
	if got := a.doc.ed.Scroll.Y(); got != 0 {
		t.Fatalf("initial scroll Y = %.1f, want 0", got)
	}
	if err := tester.Click("Final Chapter"); err != nil {
		t.Fatalf("click Final Chapter in sidebar: %v", err)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if got := a.doc.ed.Scroll.Y(); got < 400 {
		t.Fatalf("clicking Final Chapter in outline sidebar failed to scroll editor: scrollY=%.1f", got)
	}

	// Click back to Chapter One and verify it smoothly returns to the top.
	if err := tester.Click("Chapter One"); err != nil {
		t.Fatalf("click Chapter One in sidebar: %v", err)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if got := a.doc.ed.Scroll.Y(); got > 40 {
		t.Fatalf("clicking Chapter One in outline sidebar failed to return near top: scrollY=%.1f", got)
	}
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
