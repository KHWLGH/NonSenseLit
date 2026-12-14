package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	"github.com/egoist/mygo"
)

const (
	defaultWindowWidth  = 1220
	defaultWindowHeight = 800
	minWindowWidth      = 640
	minWindowHeight     = 440
	cascadeStep         = 28
)

// Manager coordinates multiple independent NonSenseLit document windows within
// a single native process (Typora-style multi-instance without tabs):
//   - Each window owns an independent *App (document, editor, outline, source
//     mode, scroll position, file watcher, modals) and native OS window.
//   - Opening a file already open in another window focuses and restores that
//     window instead of spawning a conflicting duplicate editor.
//   - New Document (Ctrl+N) and second-instance launches with no file args open
//     a fresh in-memory untitled draft window (never writing to disk until saved).
//   - Preferences, recent documents, theme, language, and style.json stay
//     synchronized live across all open windows without prefs.json write races.
type Manager struct {
	cfg        Config
	prefsStore prefs.Store
	prefs      *prefs.Prefs

	windows          []*App
	active           *App
	ready            bool
	pendingOpenFiles []string
	quittingAll      bool
	sessionEnding    bool
	menuSignature    string
	updater          *updateController

	// Headless / testability hooks (zero overhead in production).
	headless            bool
	disableWatch        bool
	disableNativeDialog bool
	onFocusWindow       func(*App)
	onCloseWindow       func(*App)
}

// Run launches NonSenseLit with multi-window coordination and enters the
// platform event loop.
func Run(cfg Config) error {
	m, err := NewManager(cfg)
	if err != nil {
		return err
	}
	return m.Run()
}

// NewManager initializes shared app configuration and preferences for
// coordinating one or more NonSenseLit document windows.
func NewManager(cfg Config) (*Manager, error) {
	if cfg.ConfigDir == "" {
		var err error
		cfg, err = DefaultConfig()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(cfg.ConfigDir, 0o755); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	store := prefs.Store{Path: filepath.Join(cfg.ConfigDir, "prefs.json")}
	p, err := store.Load()
	if err != nil {
		p = prefs.Default()
	}

	m := &Manager{
		cfg:        cfg,
		prefsStore: store,
		prefs:      p,
		updater:    newUpdateController(nil),
	}
	m.applyLanguage()
	return m, nil
}

// Run registers application lifecycle hooks, opens the initial document
// window(s), and enters the native MyGo event loop.
func (m *Manager) Run() error {
	mygo.App.SetName("NonSenseLit")
	mygo.App.SetVersion(Version)
	mygo.App.SetOpenFileExtensions("md", "markdown", "mdx")

	mygo.App.OnOpenFile(func(path string) {
		m.HandleOpenFile(path)
	})

	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		m.onMain(func() {
			m.HandleSecondInstance(args, workingDir)
		})
	})

	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		m.onMain(func() {
			if !hasVisibleWindows && len(m.windows) == 0 {
				m.OpenNewUntitled(nil)
			}
		})
	})

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if e != nil && e.SessionEnding {
			m.sessionEnding = true
			if m.updater != nil {
				m.updater.stop()
			}
			for _, w := range append([]*App(nil), m.windows...) {
				w.flushPendingSave()
				w.persistSession()
				w.stopWatcher()
				w.stopStyleConfigPoll()
			}
			return
		}
		m.quittingAll = true
	})

	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS != "darwin" {
			if m.updater != nil {
				m.updater.stop()
			}
			mygo.App.Quit()
			return
		}
		m.refreshAllMenus()
	})

	mygo.App.OnReady(func() {
		m.ready = true
		m.installPlatformTaskbarAndDock()
		m.OpenInitial()
		m.refreshAllMenus()
		m.initUpdatesOnReady()
	})

	return mygo.App.Run()
}

func (m *Manager) onMain(fn func()) {
	if fn == nil {
		return
	}
	if !m.headless && mygo.App.IsReady() {
		mygo.App.WhenReady(fn)
		return
	}
	fn()
}

func (m *Manager) applyLanguage() {
	if m.prefs == nil {
		return
	}
	lang := m.prefs.Language
	if lang == "" {
		lang = i18n.Pick(mygo.App.PreferredLanguages())
	}
	i18n.SetLanguage(lang)
}

// HandleOpenFile routes OS file-association opens (Explorer/Finder/Dock/xdg).
// If the event arrives before OnReady completes, the path is queued and
// consumed by OpenInitial so cold launches never spawn an extra blank window.
func (m *Manager) HandleOpenFile(path string) {
	p := strings.TrimSpace(path)
	if p == "" {
		return
	}
	if !m.headless && !m.ready {
		m.pendingOpenFiles = append(m.pendingOpenFiles, p)
		return
	}
	m.onMain(func() {
		_, _ = m.OpenPath(p, m.activeWindow())
	})
}

// OpenInitial opens the initial document window(s) on launch:
// explicit OpenPath / CLI args / pre-ready OnOpenFile events (multiple files
// open in separate windows), else Typora default blank untitled draft (or
// LastFile when StartupReopenLast is configured).
func (m *Manager) OpenInitial() {
	var targets []string
	forceNewWindow := false
	if raw := strings.TrimSpace(m.cfg.OpenPath); raw != "" {
		targets = []string{raw}
	} else if m.cfg.StartupGuard {
		targets, forceNewWindow = parseInstanceArgs(os.Args[1:], "")
	}
	if len(m.pendingOpenFiles) > 0 {
		queued, _ := parseInstanceArgs(m.pendingOpenFiles, "")
		m.pendingOpenFiles = nil
		seen := make(map[string]bool, len(targets))
		for _, t := range targets {
			seen[canonicalFileKey(t)] = true
		}
		for _, q := range queued {
			key := canonicalFileKey(q)
			if !seen[key] {
				seen[key] = true
				targets = append(targets, q)
			}
		}
	}

	if len(targets) > 0 {
		opened := 0
		for _, p := range targets {
			if _, err := m.OpenPath(p, nil); err == nil {
				opened++
			}
		}
		if opened > 0 {
			return
		}
	}

	if !forceNewWindow && m.prefs != nil && m.prefs.EffectiveStartupAction() == prefs.StartupReopenLast {
		if lf := strings.TrimSpace(m.prefs.LastFile); lf != "" {
			if info, err := os.Stat(lf); err == nil && !info.IsDir() && vault.IsMarkdown(lf) {
				if _, err := m.OpenPath(lf, nil); err == nil {
					return
				}
			}
		}
	}

	m.OpenNewUntitled(nil)
}

// HandleSecondInstance handles a second launch forwarded by MyGo's single-
// instance IPC: opens every passed file/folder in its own window (deduping
// already-open files), or spawns a fresh untitled draft window when launched
// with no file arguments or --new-window.
func (m *Manager) HandleSecondInstance(args []string, workingDir string) {
	paths, _ := parseInstanceArgs(args, workingDir)
	if len(paths) == 0 {
		m.OpenNewUntitled(m.activeWindow())
		return
	}
	m.OpenPaths(paths, m.activeWindow())
}

// OpenPaths opens one or more Markdown files or folders, focusing already-open
// windows, reusing a clean empty untitled window for the first document, and
// spawning cascaded windows for additional documents.
func (m *Manager) OpenPaths(paths []string, requester *App) {
	for i, p := range paths {
		req := requester
		if i > 0 {
			req = nil
		}
		_, _ = m.OpenPath(p, req)
	}
}

// OpenPath opens a Markdown file or directory in an existing window (if that
// file is already open), reuses a clean empty untitled window if available, or
// spawns a brand-new window.
func (m *Manager) OpenPath(raw string, requester *App) (*App, error) {
	cleaned := normalizeFileArg(raw)
	if cleaned == "" {
		return nil, fmt.Errorf("empty file path")
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() && !vault.IsMarkdown(abs) {
		return nil, fmt.Errorf("not a markdown file: %s", abs)
	}

	// 1. Deduplicate already-open documents across all windows.
	if !info.IsDir() {
		if existing := m.FindWindowByFile(abs); existing != nil {
			m.FocusWindow(existing)
			return existing, nil
		}
	}

	// 2. Reuse a clean empty untitled draft window if one is ready (preferring
	// the requester, or the sole open window when launched from Explorer/Finder).
	if target := m.reusableUntitledWindow(requester); target != nil {
		if err := target.openSystemPath(abs); err != nil {
			return nil, err
		}
		m.FocusWindow(target)
		m.refreshAllMenus()
		return target, nil
	}

	// 3. Otherwise spawn a new dedicated window.
	ref := requester
	if ref == nil {
		ref = m.activeWindow()
	}
	return m.spawnWindow(ref, abs)
}

// OpenNewUntitled opens a new independent window containing a clean in-memory
// untitled draft (never creating any file on disk).
func (m *Manager) OpenNewUntitled(ref *App) *App {
	if ref == nil {
		ref = m.activeWindow()
	}
	a, _ := m.spawnWindow(ref, "")
	return a
}

// SwitchOrFocusFile is used by in-window document navigation (sibling switcher,
// relative links, quick switcher, folder search). If targetPath is already open
// in another window, it focuses that window instead of opening a duplicate;
// otherwise it runs openInPlace inside requester.
func (m *Manager) SwitchOrFocusFile(requester *App, targetPath string, openInPlace func() error) error {
	if targetPath != "" {
		if existing := m.FindWindowByFile(targetPath); existing != nil && existing != requester {
			m.FocusWindow(existing)
			return nil
		}
	}
	if openInPlace == nil {
		return nil
	}
	return openInPlace()
}

func (m *Manager) reusableUntitledWindow(requester *App) *App {
	if requester != nil && !requester.closed && requester.isCleanEmptyUntitled() {
		return requester
	}
	if len(m.windows) == 1 && !m.windows[0].closed && m.windows[0].isCleanEmptyUntitled() {
		return m.windows[0]
	}
	return nil
}

func (m *Manager) spawnWindow(ref *App, openPath string) (*App, error) {
	a := m.newAppInstance()
	if openPath != "" {
		if err := a.openSystemPath(openPath); err != nil {
			return nil, err
		}
	} else {
		a.sidebarOpen = false
		a.newUntitledDoc()
	}

	if !m.headless {
		opts := m.windowOptionsFor(ref, a)
		a.attachWindow(opts)
	}

	m.windows = append(m.windows, a)
	m.active = a
	m.refreshAllMenus()
	m.notifyWindowListChanged(a)
	return a, nil
}

func (m *Manager) newAppInstance() *App {
	cfg := m.cfg
	cfg.OpenPath = ""
	cfg.StartupGuard = false
	a := newAppWithPrefs(cfg, m.prefsStore, m.prefs, m)
	a.disableWatch = m.disableWatch
	a.disableNativeDialog = m.disableNativeDialog
	return a
}

func (m *Manager) windowOptionsFor(ref *App, a *App) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:         a.windowTitle(),
		Width:         defaultWindowWidth,
		Height:        defaultWindowHeight,
		MinWidth:      minWindowWidth,
		MinHeight:     minWindowHeight,
		TitleBarStyle: mygo.TitleBarHiddenInset,
	}
	if len(m.windows) == 0 {
		opts.StateKey = "main-window"
		return opts
	}

	var refBounds mygo.Rectangle
	var refMax bool
	var workArea mygo.Rectangle
	if ref != nil && ref.win != nil && !ref.win.IsDestroyed() {
		refBounds = ref.win.Bounds()
		refMax = ref.win.IsMaximized() || ref.win.IsFullScreen()
		workArea = mygo.Screen.DisplayMatching(refBounds).WorkArea
	} else {
		workArea = mygo.Screen.PrimaryDisplay().WorkArea
	}
	pos, w, h := computeCascadeRect(refBounds, refMax, workArea, len(m.windows))
	opts.Width = w
	opts.Height = h
	opts.Position = &pos
	return opts
}

// computeCascadeRect calculates a cascaded window frame relative to ref inside
// workArea so secondary windows are immediately visible and never drift off-screen.
func computeCascadeRect(ref mygo.Rectangle, refMaximized bool, workArea mygo.Rectangle, index int) (mygo.Point, int, int) {
	if workArea.Width <= 0 || workArea.Height <= 0 {
		workArea = mygo.Rectangle{X: 0, Y: 0, Width: 1440, Height: 900}
	}
	w, h := defaultWindowWidth, defaultWindowHeight
	if !refMaximized && ref.Width >= minWindowWidth && ref.Height >= minWindowHeight {
		w, h = ref.Width, ref.Height
	}
	maxW := max(minWindowWidth, workArea.Width-32)
	maxH := max(minWindowHeight, workArea.Height-32)
	if w > maxW {
		w = maxW
	}
	if h > maxH {
		h = maxH
	}

	var x, y int
	if refMaximized || ref.Width <= 0 || ref.Height <= 0 {
		stagger := (index % 6) * cascadeStep
		x = workArea.X + (workArea.Width-w)/2 + stagger - cascadeStep
		y = workArea.Y + (workArea.Height-h)/2 + stagger - cascadeStep
	} else {
		x = ref.X + cascadeStep
		y = ref.Y + cascadeStep
	}

	// Wrap gracefully back inside the display work area when cascade nears an edge.
	rightLimit := workArea.X + workArea.Width - w
	bottomLimit := workArea.Y + workArea.Height - h
	if x > rightLimit || y > bottomLimit {
		slot := (index % 6) * cascadeStep
		x = workArea.X + 36 + slot
		y = workArea.Y + 36 + slot
	}
	if x < workArea.X {
		x = workArea.X
	}
	if y < workArea.Y {
		y = workArea.Y
	}
	if x > rightLimit {
		x = rightLimit
	}
	if y > bottomLimit {
		y = bottomLimit
	}
	return mygo.Point{X: x, Y: y}, w, h
}

// Windows returns a snapshot of all currently open document windows.
func (m *Manager) Windows() []*App {
	return append([]*App(nil), m.windows...)
}

// OtherWindows returns all open windows other than self.
func (m *Manager) OtherWindows(self *App) []*App {
	if len(m.windows) <= 1 {
		return nil
	}
	out := make([]*App, 0, len(m.windows)-1)
	for _, w := range m.windows {
		if w != nil && w != self && !w.closed {
			out = append(out, w)
		}
	}
	return out
}

// ActiveWindow returns the most recently focused open window, if any.
func (m *Manager) ActiveWindow() *App {
	return m.activeWindow()
}

func (m *Manager) activeWindow() *App {
	if m.active != nil && !m.active.closed {
		return m.active
	}
	for i := len(m.windows) - 1; i >= 0; i-- {
		if w := m.windows[i]; w != nil && !w.closed {
			return w
		}
	}
	return nil
}

// FindWindowByFile returns the open window editing path, if any.
func (m *Manager) FindWindowByFile(path string) *App {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	for _, w := range m.windows {
		if w == nil || w.closed {
			continue
		}
		if cur := w.docDiskPath(w.doc); cur != "" && sameDiskFile(cur, path) {
			return w
		}
	}
	return nil
}

// FocusWindow unminimizes (if needed), shows, and focuses window a.
func (m *Manager) FocusWindow(a *App) {
	if a == nil || a.closed {
		return
	}
	m.active = a
	if a.win != nil && !a.win.IsDestroyed() {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
	}
	if m.onFocusWindow != nil {
		m.onFocusWindow(a)
	}
	m.refreshAllMenus()
}

// FocusNextWindow cycles focus to the next open window.
func (m *Manager) FocusNextWindow(current *App) {
	if len(m.windows) <= 1 {
		return
	}
	idx := -1
	for i, w := range m.windows {
		if w == current {
			idx = i
			break
		}
	}
	next := m.windows[(idx+1)%len(m.windows)]
	m.FocusWindow(next)
}

func (m *Manager) onWindowFocused(a *App) {
	if a == nil || a.closed {
		return
	}
	m.active = a
	m.refreshAllMenus()
}

func (m *Manager) nextUntitledIndex(self *App) int {
	used := make(map[int]bool, len(m.windows))
	for _, w := range m.windows {
		if w == nil || w == self || w.closed || w.doc == nil || !w.doc.isUntitled() {
			continue
		}
		used[w.doc.untitledIndex] = true
	}
	if !used[0] {
		return 0
	}
	for i := 2; ; i++ {
		if !used[i] {
			return i
		}
	}
}

// RequestWindowClose requests closing window a, honoring unsaved prompts.
// Returns true if the window closed immediately, false if waiting on confirmation.
func (m *Manager) RequestWindowClose(a *App) bool {
	if a == nil || a.closed {
		return true
	}
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Close()
		return a.closed
	}
	// Headless path used by unit tests.
	prevented := false
	m.handleWindowCloseEvent(a, func() { prevented = true })
	if prevented {
		return false
	}
	m.finalizeWindowClose(a)
	return true
}

func (m *Manager) handleWindowCloseEvent(a *App, prevent func()) {
	if a == nil || a.closed {
		return
	}
	if m.sessionEnding {
		a.flushPendingSave()
		a.persistSession()
		a.stopWatcher()
		a.stopStyleConfigPoll()
		return
	}
	if a.doc != nil && (a.doc.isDirty() || a.doc.conflict || a.doc.missingOnDisk) {
		needPrompt := a.needsUnsavedPrompt()
		if !needPrompt {
			if err := a.saveCurrentSync(); err != nil {
				needPrompt = true
			}
		}
		if needPrompt && !a.allowCloseDirty {
			if prevent != nil {
				prevent()
			}
			m.FocusWindow(a)
			a.promptUnsaved(func() {
				a.allowCloseDirty = true
				wasQuitting := m.quittingAll
				if a.win != nil && !a.win.IsDestroyed() {
					a.win.Close()
				} else {
					m.finalizeWindowClose(a)
				}
				if wasQuitting && !m.headless {
					mygo.App.Quit()
				}
			})
			return
		}
	}
	a.persistSession()
	a.stopWatcher()
	a.stopStyleConfigPoll()
}

func (m *Manager) finalizeWindowClose(a *App) {
	if a == nil || a.closed {
		return
	}
	a.closed = true
	a.persistSession()
	a.stopWatcher()
	a.stopStyleConfigPoll()
	if a.doc != nil && a.doc.autosaveCancel != nil {
		a.doc.autosaveCancel()
		a.doc.autosaveCancel = nil
	}
	if a.toastCancel != nil {
		a.toastCancel()
		a.toastCancel = nil
	}
	m.unregisterWindow(a)
	if m.onCloseWindow != nil {
		m.onCloseWindow(a)
	}
}

func (m *Manager) unregisterWindow(a *App) {
	next := m.windows[:0]
	for _, w := range m.windows {
		if w != a {
			next = append(next, w)
		}
	}
	m.windows = next
	if m.active == a {
		m.active = nil
		if len(m.windows) > 0 {
			m.active = m.windows[len(m.windows)-1]
		}
	}
	if len(m.windows) == 0 {
		m.quittingAll = false
	}
	m.refreshAllMenus()
	m.notifyWindowListChanged(a)
}

func (m *Manager) cancelQuitAll() {
	m.quittingAll = false
}

// Cross-window synchronization broadcasts.

func (m *Manager) broadcastPrefsChanged(source *App, bindingsChanged bool) {
	if m.prefs != nil && m.prefsStore.Path != "" {
		_ = m.prefsStore.Save(m.prefs)
	}
	for _, w := range m.windows {
		if w == nil || w.closed {
			continue
		}
		win := w
		if win == source {
			win.styleCfg.cachedTheme = nil
			win.optionsRevision++
			win.modelChanged()
			continue
		}
		win.runOnMain(func() {
			win.styleCfg.cachedTheme = nil
			win.optionsRevision++
			if bindingsChanged {
				win.bindingsChanged()
			} else {
				win.modelChanged()
			}
		})
	}
}

func (m *Manager) broadcastLanguageChanged(source *App) {
	m.applyLanguage()
	if m.prefs != nil && m.prefsStore.Path != "" {
		_ = m.prefsStore.Save(m.prefs)
	}
	m.installPlatformTaskbarAndDock()
	m.menuSignature = ""
	m.refreshAllMenus()
	for _, w := range m.windows {
		if w == nil || w.closed {
			continue
		}
		win := w
		if win == source {
			win.optionsRevision++
			win.modelChanged()
			continue
		}
		win.runOnMain(func() {
			win.optionsRevision++
			win.modelChanged()
		})
	}
}

func (m *Manager) broadcastStyleReloaded(source *App) {
	for _, w := range m.windows {
		if w == nil || w.closed || w == source {
			continue
		}
		win := w
		win.runOnMain(func() {
			win.checkStyleConfig(true)
			win.optionsRevision++
			win.modelChanged()
		})
	}
}

func (m *Manager) onDocumentFileSaved(source *App, absPath string) {
	if absPath == "" {
		return
	}
	for _, w := range m.windows {
		if w == nil || w.closed || w == source {
			continue
		}
		win := w
		sameFile := sameDiskFile(win.docDiskPath(win.doc), absPath)
		inFolder := false
		if win.projectRoot != "" {
			if _, inside, err := vault.RelWithin(win.projectRoot, absPath); err == nil && inside {
				inFolder = true
			}
		}
		if !sameFile && !inFolder {
			continue
		}
		win.runOnMain(func() {
			if inFolder {
				win.refreshProjectDocs()
			}
			if (sameFile || inFolder) && win.doc != nil {
				win.checkDisk(win.doc)
			}
			win.modelChanged()
		})
	}
}

func (m *Manager) onRecentFilesChanged(source *App, absPath string) {
	if absPath != "" && !m.headless && mygo.App.IsReady() {
		_ = mygo.App.AddRecentDocument(absPath)
	}
	m.menuSignature = ""
	m.refreshAllMenus()
	for _, w := range m.windows {
		if w == nil || w.closed || w == source {
			continue
		}
		win := w
		win.runOnMain(func() {
			win.modelChanged()
		})
	}
}

func (m *Manager) onWindowChromeChanged() {
	m.refreshAllMenus()
}

func (m *Manager) notifyWindowListChanged(exclude *App) {
	for _, w := range m.windows {
		if w == nil || w.closed || w == exclude {
			continue
		}
		win := w
		win.runOnMain(func() {
			win.modelChanged()
		})
	}
}

// Platform taskbar / Dock & native menu integration.

func (m *Manager) installPlatformTaskbarAndDock() {
	if m.headless || !mygo.App.IsReady() {
		return
	}
	if runtime.GOOS == "windows" {
		_ = mygo.App.JumpList.SetTasks([]mygo.JumpListTask{
			{
				Title:       tr("新建窗口", "New Window"),
				Description: tr("打开一个新的空白 Markdown 文档窗口", "Open a new blank Markdown document window"),
				Args:        []string{"--new-window"},
			},
		})
	}
	if runtime.GOOS == "darwin" {
		dockMenu := mygo.NewMenu([]*mygo.MenuItem{
			{
				Label: tr("新建文档", "New Document"),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					m.OpenNewUntitled(m.activeWindow())
				},
			},
			{
				Label: tr("打开文档…", "Open Document…"),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if target := m.activeWindow(); target != nil {
						target.openFileDialog()
						return
					}
					a := m.OpenNewUntitled(nil)
					if a != nil {
						a.openFileDialog()
					}
				},
			},
		})
		mygo.App.Dock.SetMenu(dockMenu)
	}
}

func (m *Manager) computeMenuSignature() string {
	var b strings.Builder
	if m.prefs != nil {
		b.WriteString(m.prefs.Language)
		b.WriteByte('|')
		for i, f := range m.prefs.RecentFiles {
			if i >= 10 {
				break
			}
			b.WriteString(f)
			b.WriteByte(';')
		}
	}
	b.WriteByte('|')
	for _, w := range m.windows {
		if w == nil || w.closed {
			continue
		}
		if w == m.active {
			b.WriteByte('*')
		}
		if w.doc != nil && w.doc.isDirty() {
			b.WriteByte('!')
		}
		b.WriteString(w.docDisplayTitle(w.doc))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m *Manager) refreshAllMenus() {
	if m.headless || !mygo.App.IsReady() {
		return
	}
	sig := m.computeMenuSignature()
	if sig == m.menuSignature {
		return
	}
	m.menuSignature = sig
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(m.buildNativeMenu(nil))
		return
	}
	for _, w := range m.windows {
		if w == nil || w.closed || w.win == nil || w.win.IsDestroyed() {
			continue
		}
		menu := m.buildNativeMenu(w)
		w.menuBar = menu
		w.win.SetMenu(menu)
	}
}

func (m *Manager) menuTarget(owner *App, win *mygo.Window) *App {
	if win != nil {
		for _, w := range m.windows {
			if w != nil && !w.closed && w.win == win {
				return w
			}
		}
	}
	if owner != nil && !owner.closed {
		return owner
	}
	return m.activeWindow()
}

func (m *Manager) withTarget(owner *App, win *mygo.Window, ensureWindow bool, fn func(*App)) {
	target := m.menuTarget(owner, win)
	if target == nil && ensureWindow {
		target = m.OpenNewUntitled(nil)
	}
	if target != nil && fn != nil {
		fn(target)
	}
}

func (m *Manager) buildNativeMenu(owner *App) *mygo.Menu {
	var recentSub []*mygo.MenuItem
	if m.prefs != nil {
		for _, fp := range m.prefs.RecentFiles {
			if info, err := os.Stat(fp); err != nil || info.IsDir() {
				continue
			}
			p := fp
			lbl := vault.Title(filepath.Base(p)) + "  ·  " + filepath.Base(filepath.Dir(p))
			recentSub = append(recentSub, &mygo.MenuItem{
				Label: lbl,
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					_, _ = m.OpenPath(p, m.menuTarget(owner, win))
				},
			})
		}
	}

	fileItems := []*mygo.MenuItem{
		{
			Label:       i18n.T("新建文档"),
			Accelerator: "CmdOrCtrl+N",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.OpenNewUntitled(m.menuTarget(owner, win))
			},
		},
		{
			Label:       tr("新建窗口", "New Window"),
			Accelerator: "CmdOrCtrl+Shift+N",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.OpenNewUntitled(m.menuTarget(owner, win))
			},
		},
		{
			Label:       tr("打开文档…", "Open Document…"),
			Accelerator: "CmdOrCtrl+O",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, true, func(a *App) { a.openFileDialog() })
			},
		},
	}
	if len(recentSub) > 0 {
		fileItems = append(fileItems, &mygo.MenuItem{
			Label:   tr("最近打开的文档", "Recent Documents"),
			Submenu: recentSub,
		})
	}
	fileItems = append(fileItems, []*mygo.MenuItem{
		mygo.Separator(),
		{
			Label:       i18n.T("保存"),
			Accelerator: "CmdOrCtrl+S",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.saveAction() })
			},
		},
		{
			Label:       i18n.T("另存为…"),
			Accelerator: "CmdOrCtrl+Shift+S",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.saveAsDialog() })
			},
		},
		mygo.Separator(),
		{
			Label:       i18n.T("导出为 PDF…"),
			Accelerator: "CmdOrCtrl+Shift+E",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.exportPDFDialog() })
			},
		},
		{
			Label: i18n.T("导出为 HTML…"),
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.exportHTMLDialog() })
			},
		},
		{
			Label: i18n.T("导出为 Word (.docx)…"),
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.exportDOCXDialog() })
			},
		},
		mygo.Separator(),
		{
			Label:       tr("关闭窗口", "Close Window"),
			Accelerator: "CmdOrCtrl+W",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.closeWindowAction() })
			},
		},
		{
			Label:       i18n.T("设置…"),
			Accelerator: "CmdOrCtrl+,",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, true, func(a *App) { a.openSettings(0) })
			},
		},
		{
			Label: i18n.T("关于 NonSenseLit"),
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, true, func(a *App) { a.openAbout() })
			},
		},
	}...)

	editItems := []*mygo.MenuItem{
		{Role: mygo.RoleUndo},
		{Role: mygo.RoleRedo},
		mygo.Separator(),
		{Role: mygo.RoleCut},
		{Role: mygo.RoleCopy},
		{Role: mygo.RolePaste},
		{Role: mygo.RoleSelectAll},
		mygo.Separator(),
		{
			Label:       i18n.T("查找"),
			Accelerator: "CmdOrCtrl+F",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.openFind(false) })
			},
		},
		{
			Label:       i18n.T("查找和替换"),
			Accelerator: "CmdOrCtrl+H",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.openFind(true) })
			},
		},
		{
			Label:       tr("同目录搜索…", "Search in Folder…"),
			Accelerator: "CmdOrCtrl+Shift+F",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.openProjectSearch() })
			},
		},
	}

	viewItems := []*mygo.MenuItem{
		{
			Label:       i18n.T("收起/展开侧边栏"),
			Accelerator: "CmdOrCtrl+Shift+L",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleSidebar() })
			},
		},
		{
			Label:       i18n.T("切换源码模式"),
			Accelerator: "CmdOrCtrl+/",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleSourceMode() })
			},
		},
		{
			Label:       i18n.T("分屏实时预览"),
			Accelerator: "CmdOrCtrl+Alt+/",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleSourceSplit() })
			},
		},
		{
			Label:       i18n.T("快速切换文件…"),
			Accelerator: "CmdOrCtrl+P",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.openPalette(false) })
			},
		},
		mygo.Separator(),
		{
			Label:       i18n.T("专注模式"),
			Accelerator: "F8",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleFocusMode() })
			},
		},
		{
			Label:       i18n.T("打字机模式"),
			Accelerator: "F9",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleTypewriter() })
			},
		},
		{
			Label: i18n.T("显示/隐藏状态栏"),
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleStatusBar() })
			},
		},
		{
			Label: i18n.T("全宽页面"),
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.toggleFullWidth() })
			},
		},
		mygo.Separator(),
		{
			Label:       i18n.T("放大"),
			Accelerator: "CmdOrCtrl+=",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.stepZoom(1) })
			},
		},
		{
			Label:       i18n.T("缩小"),
			Accelerator: "CmdOrCtrl+-",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.stepZoom(-1) })
			},
		},
		{
			Label:       i18n.T("实际大小"),
			Accelerator: "CmdOrCtrl+0",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.resetZoom() })
			},
		},
	}

	windowItems := []*mygo.MenuItem{
		{
			Label:       tr("新建窗口", "New Window"),
			Accelerator: "CmdOrCtrl+Shift+N",
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.OpenNewUntitled(m.menuTarget(owner, win))
			},
		},
		{
			Label:    tr("切换下一个窗口", "Next Window"),
			Disabled: len(m.windows) <= 1,
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.FocusNextWindow(m.menuTarget(owner, win))
			},
		},
		{
			Label:       tr("关闭窗口", "Close Window"),
			Accelerator: "CmdOrCtrl+W",
			Disabled:    len(m.windows) == 0,
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				m.withTarget(owner, win, false, func(a *App) { a.closeWindowAction() })
			},
		},
	}
	if len(m.windows) > 0 {
		windowItems = append(windowItems, mygo.Separator())
		for _, w := range m.windows {
			if w == nil || w.closed {
				continue
			}
			winApp := w
			lbl := winApp.docDisplayTitle(winApp.doc)
			if winApp.doc != nil && winApp.doc.isDirty() {
				lbl = "● " + lbl
			}
			windowItems = append(windowItems, &mygo.MenuItem{
				Label:   lbl,
				Type:    mygo.MenuItemCheckbox,
				Checked: winApp == m.active,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					m.FocusWindow(winApp)
				},
			})
		}
	}

	var top []*mygo.MenuItem
	if runtime.GOOS == "darwin" {
		top = append(top, &mygo.MenuItem{
			Label: "NonSenseLit",
			Submenu: []*mygo.MenuItem{
				{
					Label: i18n.T("关于 NonSenseLit"),
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						m.withTarget(owner, win, true, func(a *App) { a.openAbout() })
					},
				},
				mygo.Separator(),
				{
					Label:       i18n.T("设置…"),
					Accelerator: "CmdOrCtrl+,",
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						m.withTarget(owner, win, true, func(a *App) { a.openSettings(0) })
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		})
	}
	top = append(top,
		&mygo.MenuItem{Label: i18n.T("文件"), Submenu: fileItems},
		&mygo.MenuItem{Label: i18n.T("编辑"), Submenu: editItems},
		&mygo.MenuItem{Label: i18n.T("视图"), Submenu: viewItems},
		&mygo.MenuItem{Label: tr("窗口", "Window"), Submenu: windowItems},
	)
	return mygo.NewMenu(top)
}

// Path canonicalization & argument parsing helpers.

func canonicalFileKey(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

func sameDiskFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if canonicalFileKey(a) == canonicalFileKey(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func normalizeFileArg(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		if u, err := url.Parse(p); err == nil && strings.EqualFold(u.Scheme, "file") {
			decoded := u.Path
			if unesc, err := url.PathUnescape(decoded); err == nil {
				decoded = unesc
			}
			if runtime.GOOS == "windows" && len(decoded) >= 3 && decoded[0] == '/' && decoded[2] == ':' {
				decoded = decoded[1:]
			}
			p = filepath.FromSlash(decoded)
		}
	}
	return p
}

func parseInstanceArgs(args []string, workingDir string) (paths []string, newWindow bool) {
	seen := make(map[string]bool)
	for _, raw := range args {
		if raw == "" {
			continue
		}
		if raw == "--new-window" || raw == "-n" {
			newWindow = true
			continue
		}
		if strings.HasPrefix(raw, "-") {
			continue
		}
		p := normalizeFileArg(raw)
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) && workingDir != "" {
			p = filepath.Join(workingDir, p)
		}
		p = filepath.Clean(p)
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !info.IsDir() && !vault.IsMarkdown(p) {
			continue
		}
		key := canonicalFileKey(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		paths = append(paths, p)
	}
	return paths, newWindow
}
