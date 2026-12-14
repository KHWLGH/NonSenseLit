package app

import (
	"fmt"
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

	// Cycle through all 4 themes cleanly (2 light + 2 dark).
	for _, want := range []string{prefs.ThemeBungaku, prefs.ThemeMidnight, prefs.ThemeNewsprint, prefs.ThemeGraphite} {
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

	// Settings modal renders all 5 tabs (including About) cleanly without panics.
	for tab := settingsTabGeneral; tab <= settingsTabAbout; tab++ {
		a.openSettings(tab)
		tester.Frame()
	}
	a.closeModal()
	tester.Frame()
}

func TestAppLightDarkToggleAndAboutSettingsTab(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"note.md": "# Note\n",
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	var openedURLs []string
	a.onOpenExternal = func(u string) {
		openedURLs = append(openedURLs, u)
	}

	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()

	// Select Newsprint (light), then toggle Light <-> Dark repeatedly:
	// main toggle flips cleanly between LastLightTheme and LastDarkTheme.
	a.setTheme(prefs.ThemeNewsprint)
	tester.Frame()
	a.toggleLightDark()
	tester.Frame()
	if a.activeThemeID() != prefs.ThemeMidnight {
		t.Fatalf("after first toggle from Newsprint, theme = %q, want midnight", a.activeThemeID())
	}
	a.toggleLightDark()
	tester.Frame()
	if a.activeThemeID() != prefs.ThemeNewsprint {
		t.Fatalf("after second toggle from Midnight, theme = %q, want newsprint", a.activeThemeID())
	}
	// Switching to Graphite updates LastDarkTheme; Light -> Dark returns to Graphite.
	a.setTheme(prefs.ThemeGraphite)
	a.toggleLightDark()
	if a.activeThemeID() != prefs.ThemeNewsprint {
		t.Fatalf("expected newsprint after toggle from graphite, got %q", a.activeThemeID())
	}
	a.toggleLightDark()
	if a.activeThemeID() != prefs.ThemeGraphite {
		t.Fatalf("expected graphite restored from newsprint, got %q", a.activeThemeID())
	}
	// Switching back to Bungaku updates LastLightTheme; Dark -> Light returns to Bungaku.
	a.setTheme(prefs.ThemeBungaku)
	a.toggleLightDark()
	if a.activeThemeID() != prefs.ThemeGraphite {
		t.Fatalf("expected graphite after toggle from bungaku, got %q", a.activeThemeID())
	}
	a.toggleLightDark()
	if a.activeThemeID() != prefs.ThemeBungaku {
		t.Fatalf("expected bungaku restored from graphite, got %q", a.activeThemeID())
	}

	// openAbout opens Settings directly on the dedicated About tab with concise colophon
	// and complete open-source acknowledgments.
	a.openAbout()
	tester.Advance(220 * time.Millisecond)
	tester.Frame()
	if a.modal != modalSettings || a.settingsTab != settingsTabAbout {
		t.Fatalf("modal=%v settingsTab=%d, want modalSettings + settingsTabAbout", a.modal, a.settingsTab)
	}
	for _, want := range []string{
		"NonSenseLit", "v" + Version, "MIT", "Pure-Go",
		"Open-Source Acknowledgments",
		"ArcMD", "MyGo", "KaTeX", "Textus", "Opensource UI", "Lucide",
		"PureGo", "go-text/typesetting", "Go & golang.org/x",
	} {
		if !tester.HasText(want) {
			t.Fatalf("Settings About tab missing %q; texts=%v", want, tester.Texts())
		}
	}

	// Clicking an open-source credit opens its project URL.
	if err := tester.Click("ArcMD"); err != nil {
		t.Fatalf("click ArcMD credit row: %v", err)
	}
	tester.Frame()
	if len(openedURLs) != 1 || openedURLs[0] != "https://github.com/Ciao1019/ArcMD" {
		t.Fatalf("openedURLs = %v, want ArcMD GitHub URL", openedURLs)
	}

	// Switching from General tab to About tab via sidebar nav works cleanly.
	a.openSettings(settingsTabGeneral)
	tester.Frame()
	if err := tester.Click("About"); err != nil {
		t.Fatalf("click About settings tab: %v", err)
	}
	tester.Advance(180 * time.Millisecond)
	tester.Frame()
	if a.settingsTab != settingsTabAbout {
		t.Fatalf("after clicking About tab, settingsTab = %d, want %d", a.settingsTab, settingsTabAbout)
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

func TestAppSourceModeNoInnerScrollbarAndAlignedGutter(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 320; i++ {
		fmt.Fprintf(&sb, "Line %d short text\n", i)
	}
	sb.WriteString(`### Star History

<div align="center">
  <a href="https://www.star-history.com/#KHWLGH/Raptim&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=KHWLGH/Raptim&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=KHWLGH/Raptim&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=KHWLGH/Raptim&type=Date" width="100%" />
    </picture>
  </a>
</div>

<br />

<div align="center">

[![Last commit](https://img.shields.io/github/last-commit/KHWLGH/Raptim?style=flat-square&labelColor=1E293B&color=0D9488)](https://github.com/KHWLGH/Raptim/commits/main)
[![Repo size](https://img.shields.io/github/repo-size/KHWLGH/Raptim?style=flat-square&labelColor=1E293B&color=475569)](https://github.com/KHWLGH/Raptim)
[![Top language](https://img.shields.io/github/languages/top/KHWLGH/Raptim?style=flat-square&labelColor=1E293B&color=CE422B)](https://github.com/KHWLGH/Raptim)

</div>
`)

	a, _ := newTestAppWithProject(t, map[string]string{
		"README.md": sb.String(),
	})
	a.sidebarOpen = false
	a.toggleSourceMode()

	tester := ui.NewTester(a.View, 1280, 800)
	defer tester.Close()
	tester.Frame()
	tester.Frame()

	if a.doc == nil || a.doc.sourceArea == nil {
		t.Fatalf("expected sourceArea to be mounted in source mode")
	}
	r := a.doc.sourceArea.Bounds()
	if r.W <= 0 || r.H <= 0 {
		t.Fatalf("unexpected source-textarea bounds: %+v", r)
	}
	lines := a.doc.sourceArea.TrackLines().Get()
	if lines.Count() < 340 {
		t.Fatalf("TrackLines.Count() = %d, want >= 340", lines.Count())
	}
	// Verify long URL lines actually soft-wrapped (so this test exercises the bug condition).
	wrappedLine := 325 // <source media="(prefers-color-scheme: dark)" ... />
	rowH := lines.Top(1) - lines.Top(0)
	wrappedH := lines.Top(wrappedLine+1) - lines.Top(wrappedLine)
	if wrappedH < rowH*1.5 {
		t.Fatalf("expected line %d to wrap onto >=2 visual rows; rowH=%.1f wrappedH=%.1f", wrappedLine+1, rowH, wrappedH)
	}
	// TextAreaBase must expand to the full soft-wrapped height so it never triggers its
	// internal 6px vertical scrollbar (which requires total > h + 0.5).
	if lines.Height() > r.H+0.5 {
		t.Fatalf("source-textarea overflows internally: contentHeight=%.2f > boxHeight=%.2f (inner gray scrollbar would appear)", lines.Height(), r.H)
	}
	if lines.ScrollY != 0 {
		t.Fatalf("source-textarea scrolled internally (ScrollY=%.2f); outer ScrollView should be the sole scroller", lines.ScrollY)
	}

	// Scroll outer ScrollView to the bottom section with wrapped URLs and check pixels
	// along the right edge of source-textarea: no continuous vertical gray bar.
	tester.Scroll(ui.Point{X: 640, Y: 400}, 0, 99999)
	tester.Frame()
	tester.Frame()

	img := tester.Image()
	if outDir := os.Getenv("NONSENSELIT_SNAPSHOT_DIR"); outDir != "" {
		savePNG(t, filepath.Join(outDir, "nonsenselit-source-wrapped.png"), img)
	}
	bg := img.RGBAAt(40, 400) // clean paper background
	barX := int(r.X + r.W - 5)
	nonBg := 0
	for y := 100; y < 700; y++ {
		px := img.RGBAAt(barX, y)
		if px != bg {
			nonBg++
		}
	}
	// A full-height 6px scrollbar stripe would cover nearly all 600 sampled pixels.
	if nonBg > 120 {
		t.Fatalf("detected unexpected vertical bar along right edge of source-textarea (x=%d): %d/600 non-paper pixels", barX, nonBg)
	}
}

func TestAppAndEditorNoUntrackedSignalReads(t *testing.T) {
	cfgDir := t.TempDir()
	projDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(projDir, "sample.png"), makeTestPNGBytes(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "signal.md"), []byte("# Heading\n\nParagraph text here.\n\n![pic](sample.png)\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n```go\nfmt.Println(1)\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "other.md"), []byte("# Other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{ConfigDir: cfgDir, OpenPath: filepath.Join(projDir, "signal.md")})
	if err != nil {
		t.Fatal(err)
	}
	a.disableWatch = true
	a.stopWatcher()
	a.disableNativeDialog = true
	a.prefs.Language = "en"
	a.applyLanguage()

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()

	// 1. Open top-bar title switcher popover (exercises GlassPopupPage + drawPanel + NewGlassMenuPanel).
	if err := tt.Click("signal"); err != nil {
		t.Fatalf("click title switcher: %v", err)
	}
	tt.Frame()
	tt.CloseMenu()
	tt.Frame()

	// 2. Right-click prose, select text, and open link popover.
	tt.RightClickAt(ui.Point{X: 600, Y: 180})
	tt.Frame()
	tt.CloseMenu()
	tt.Frame()
	a.doc.ed.SetSelection(0, 5)
	tt.Frame()
	a.doc.ed.EditLink()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	a.doc.ed.SetSelection(0, 0)
	tt.Frame()

	// 3. Hover image, right-click image, ACTUALLY open image lightbox via Enter,
	//    zoom in, resize window while lightbox is open, then dismiss!
	pic, ok := tt.Find("View image: sample.png")
	if !ok {
		pic, ok = tt.Find("查看图片：sample.png")
	}
	if !ok {
		t.Fatalf("expected rendered image element to exercise image context menu & lightbox")
	}
	center := ui.Point{X: pic.X + pic.W/2, Y: pic.Y + pic.H/2}
	tt.MoveTo(center)
	tt.Frame()
	tt.RightClickAt(center)
	tt.Frame()
	tt.CloseMenu()
	tt.Frame()

	// Focus the image and press Enter to open the floating image lightbox!
	tt.ClickAt(center)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("sample.png") {
		t.Fatalf("image lightbox did not actually open; texts=%v", tt.Texts())
	}
	// Resize window while lightbox is open (verifies modalKey tracks c.Size reactively without untracked reads).
	tt.Resize(1120, 740)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Advance(180 * time.Millisecond)
	tt.Frame()

	// 4. Open Settings, Palette (including right-click on TextInput), and Source mode.
	a.openSettings(settingsTabGeneral)
	tt.Frame()
	a.closeModal()
	tt.Frame()
	a.openPalette(false)
	tt.Frame()
	if inpBox, ok := tt.Find("Search notes"); ok {
		tt.RightClickAt(ui.Point{X: inpBox.X + 20, Y: inpBox.Y + inpBox.H/2})
		tt.Frame()
		tt.CloseMenu()
		tt.Frame()
	}
	a.closeModal()
	tt.Frame()
	a.toggleSourceMode()
	tt.Frame()

	if untracked := tt.Untracked(); len(untracked) != 0 {
		t.Fatalf("detected untracked signal reads outside bindings:\n%s", strings.Join(untracked, "\n"))
	}
}
