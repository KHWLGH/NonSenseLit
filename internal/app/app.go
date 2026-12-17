package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/merge"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/search"
	"github.com/KHWLGH/NonSenseLit/internal/vault"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const Version = "0.1.1"

// Config controls where NonSenseLit stores its own app state (never inside a
// user's project folder) and an optional initial path to open.
type Config struct {
	ConfigDir    string
	OpenPath     string
	StartupGuard bool
}

// DefaultConfig returns the default app configuration under UserConfigDir/NonSenseLit.
func DefaultConfig() (Config, error) {
	dir, err := prefs.DefaultConfigDir()
	if err != nil {
		return Config{}, err
	}
	return Config{ConfigDir: dir}, nil
}

// AcquireSingleInstance acquires the platform single-instance lock so a second
// launch forwards its file/folder arguments (or new-window request) to the
// running multi-window process. Launches with a custom NONSENSELIT_HOME profile
// or --new-process run independently without colliding with the primary app.
func AcquireSingleInstance(_ Config) bool {
	mygo.App.SetName("NonSenseLit")
	mygo.App.SetVersion(Version)
	if strings.TrimSpace(os.Getenv("NONSENSELIT_HOME")) != "" {
		return true
	}
	for _, arg := range os.Args[1:] {
		if arg == "--new-process" {
			return true
		}
	}
	return mygo.App.RequestSingleInstanceLock()
}

type modalKind int

const (
	modalNone modalKind = iota
	modalPalette
	modalSearch
	modalSettings
	modalUnsaved
	modalRename
	modalConflictMerge
)

type toastKind int

const (
	toastInfo toastKind = iota
	toastError
)

type historyEntry struct {
	rel     string
	anchor  string
	blockID string
}

type outlineDragState struct {
	srcID    string
	startPt  ui.Point
	curPt    ui.Point
	active   bool
	beforeID string // target heading ID to insert before ("" for end)
}

// App is the top-level Typora-style NonSenseLit application controller.
type App struct {
	cfg        Config
	prefsStore prefs.Store
	prefs      *prefs.Prefs

	// Workspace state: either a single open project folder (invisible writing
	// context for notes, relative links, search, and images), a standalone .md
	// file (projectRoot == ""), or an untitled blank document.
	projectRoot string
	projectDocs []string
	doc         *document

	// Navigation history across project documents & heading jumps (Alt+Left/Right).
	history    []historyEntry
	historyIdx int

	// View & layout state.
	sourceMode            bool
	sourceSplit           bool
	sourceSplitSwapped    bool
	sourceSplitRatio      float32
	sourceSplitResizing   bool
	sourceSplitDragStartX float32
	sourceSplitDragStartR float32
	sourceSplitDragWidth  float32
	focusMode             bool
	sidebarOpen           bool
	sidebarWidth          float32
	sidebarResizing       bool
	sidebarTransitioning  bool
	sidebarPersistTimer   *time.Timer
	sidebarDragStartX     float32
	sidebarDragStartW     float32

	// Popovers & menus.
	projectSwitcherOpen *ui.Signal[bool]
	moreMenuOpen        *ui.Signal[bool]

	// Subtle hover states for receding editorial chrome & resize handles.
	topBarHovered      *ui.Signal[bool]
	statusBarHovered   *ui.Signal[bool]
	sidebarEdgeHovered *ui.Signal[bool]
	sourceSplitHovered *ui.Signal[bool]

	// Outline sidebar drag-reorder state.
	outlineDrag *outlineDragState

	// Modals.
	modal                modalKind
	modalCloseReset      bool
	unsavedTitle         string
	unsavedBody          string
	unsavedProceed       func()
	renameInput          *ui.Signal[string]
	renameFocusReq       bool
	conflictMergeDoc     *document
	conflictMergeRes     *merge.Result
	conflictMergeDiskRaw []byte

	// Palette (Ctrl+P / Ctrl+K).
	paletteQuery    *ui.Signal[string]
	paletteSel      int
	paletteCommands bool
	paletteFocusReq bool

	// Project-wide Search & Replace (Ctrl+Shift+F).
	searchQuery         *ui.Signal[string]
	searchReplace       *ui.Signal[string]
	searchCase          bool
	searchReplaceOpen   bool
	searchFocusReq      bool
	searchIx            *search.Index
	searchIndexing      bool
	searchRescanPending bool
	searchMu            sync.Mutex

	// Settings dialog & shortcut recording.
	settingsTab         int
	recording           string
	updateMirrorInput   *ui.Signal[string]
	updateMirrorDirty   bool
	updateMirrorErr     string
	updateMirrorFocused bool

	// Toast / Undo bar.
	toastText        string
	toastKind        toastKind
	toastActionLabel string
	toastUndo        func()
	toastSeq         uint64
	toastCancel      func()

	// Software updates controller (shared via Manager in multi-window mode).
	updater *updateController

	// Platform file association backend (Windows Default Apps shortcut).
	fileAssoc fileAssocBackend

	// File watcher.
	watchMu         sync.Mutex
	watchCancel     context.CancelFunc
	watchRoot       string
	watchSingleFile string

	// Image decode cache & remote image disk cache (strictly under ConfigDir).
	imagesMu          sync.Mutex
	images            map[string]*imageEntry
	imageFetchGen     uint64
	imageDecodeSem    chan struct{}
	remoteCacheDir    string
	remoteImageClient *http.Client

	// Optional style.json overrides under ConfigDir.
	styleCfg styleConfigState

	// Reactive UI signals & caches.
	modelRev             *ui.Signal[uint64]
	modelGen             uint64
	sidebarRev           *ui.Signal[uint64]
	sidebarGen           uint64
	optionsRevision      uint64
	keyGen               uint64
	shortcutRevision     *ui.Signal[uint64]
	keysCacheValid       bool
	keysCachePrefs       *prefs.Prefs
	keysCacheGen         uint64
	keysCacheLen         int
	cachedEditorBindings map[string]editor.Combo
	cachedReserved       []editor.Combo

	// Window & platform integration.
	host            *Manager
	win             *mygo.Window
	uiCtx           *ui.Context
	menuBar         *mygo.Menu
	mainThread      func(func())
	closed          bool
	allowCloseDirty bool
	quitting        bool

	// Testability hooks (zero overhead in production).
	disableWatch        bool
	disableNativeDialog bool
	onOpenExternal      func(string)
	onNotify            func(string)
	onTrash             func(string) error
}

func newAppWithPrefs(cfg Config, store prefs.Store, p *prefs.Prefs, host *Manager) *App {
	if p == nil {
		p = prefs.Default()
	}
	a := &App{
		cfg:                 cfg,
		prefsStore:          store,
		prefs:               p,
		host:                host,
		historyIdx:          -1,
		sourceSplitRatio:    0.5,
		sidebarOpen:         p.SidebarOpen,
		sidebarWidth:        p.EffectiveSidebarWidth(),
		projectSwitcherOpen: ui.NewSignal(false),
		moreMenuOpen:        ui.NewSignal(false),
		topBarHovered:       ui.NewSignal(false),
		statusBarHovered:    ui.NewSignal(false),
		sidebarEdgeHovered:  ui.NewSignal(false),
		sourceSplitHovered:  ui.NewSignal(false),
		renameInput:         ui.NewSignal(""),
		paletteQuery:        ui.NewSignal(""),
		searchQuery:         ui.NewSignal(""),
		searchReplace:       ui.NewSignal(""),
		updateMirrorInput:   ui.NewSignal(p.UpdateMirrorURL),
		images:              make(map[string]*imageEntry),
		imageDecodeSem:      make(chan struct{}, max(2, runtime.NumCPU()/2)),
		remoteCacheDir:      filepath.Join(cfg.ConfigDir, "cache", "remote-images"),
		modelRev:            ui.NewSignal(uint64(1)),
		modelGen:            1,
		sidebarRev:          ui.NewSignal(uint64(1)),
		sidebarGen:          1,
		optionsRevision:     1,
	}
	if host != nil && host.updater != nil {
		a.updater = host.updater
	} else {
		a.updater = newUpdateController(nil)
	}
	a.applyLanguage()
	a.ensureStyleConfigLoaded()
	return a
}

// New initializes a single NonSenseLit document window controller without
// starting the OS event loop, making it suitable for headless ui.Tester tests.
func New(cfg Config) (*App, error) {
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

	a := newAppWithPrefs(cfg, store, p, nil)

	// Determine initial open target (Typora document-first logic):
	// explicit OpenPath > CLI args > LastFile (only when StartupReopenLast) > blank untitled draft.
	target := strings.TrimSpace(cfg.OpenPath)
	forceNew := false
	if target == "" && cfg.StartupGuard {
		args, newWin := parseInstanceArgs(os.Args[1:], "")
		forceNew = newWin
		if len(args) > 0 {
			target = args[0]
		}
	}
	if target != "" {
		if err := a.openSystemPath(target); err != nil {
			a.sidebarOpen = false
			a.newUntitledDoc()
		}
	} else if !forceNew && p.EffectiveStartupAction() == prefs.StartupReopenLast {
		if lf := strings.TrimSpace(p.LastFile); lf != "" {
			if info, err := os.Stat(lf); err == nil && !info.IsDir() && vault.IsMarkdown(lf) {
				if err := a.openDocumentFile(lf); err != nil {
					a.sidebarOpen = false
					a.newUntitledDoc()
				}
			} else {
				a.sidebarOpen = false
				a.newUntitledDoc()
			}
		} else {
			a.sidebarOpen = false
			a.newUntitledDoc()
		}
	} else {
		a.sidebarOpen = false
		a.newUntitledDoc()
	}

	return a, nil
}

// Run creates the native MyGo window(s) via Manager and enters the platform
// event loop so multi-window / multi-instance routing works seamlessly.
func (a *App) Run() error {
	m := &Manager{
		cfg:                 a.cfg,
		prefsStore:          a.prefsStore,
		prefs:               a.prefs,
		updater:             a.updateCtrl(),
		disableWatch:        a.disableWatch,
		disableNativeDialog: a.disableNativeDialog,
	}
	a.host = m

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
		opts := m.windowOptionsFor(nil, a)
		a.attachWindow(opts)
		m.windows = append(m.windows, a)
		m.active = a
		if len(m.pendingOpenFiles) > 0 {
			queued, _ := parseInstanceArgs(m.pendingOpenFiles, "")
			m.pendingOpenFiles = nil
			m.OpenPaths(queued, a)
		}
		if a.cfg.StartupGuard {
			if extra, _ := parseInstanceArgs(os.Args[1:], ""); len(extra) > 1 {
				m.OpenPaths(extra[1:], nil)
			}
		}
		m.refreshAllMenus()
		m.initUpdatesOnReady()
	})

	return mygo.App.Run()
}

func (a *App) attachWindow(opts mygo.WindowOptions) {
	a.win = newAppWindow(opts, a.View)
	a.mainThread = a.win.Update
	a.syncWindowChrome()
	if a.host == nil {
		a.installNativeMenu()
	}

	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.host != nil {
			a.host.handleWindowCloseEvent(a, e.PreventDefault)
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
				e.PreventDefault()
				a.promptUnsaved(func() {
					a.allowCloseDirty = true
					if a.win != nil {
						a.win.Close()
					}
				})
				return
			}
		}
		a.persistSession()
		a.stopWatcher()
		a.stopStyleConfigPoll()
	})

	a.win.OnClosed(func() {
		if a.host != nil {
			a.host.finalizeWindowClose(a)
			return
		}
		a.closed = true
		a.persistSession()
		a.stopWatcher()
		a.stopStyleConfigPoll()
		if a.updater != nil {
			a.updater.stop()
		}
	})

	a.win.OnFocus(func() {
		a.runOnMain(func() {
			if a.host != nil {
				a.host.onWindowFocused(a)
			}
			if a.doc != nil {
				a.checkDisk(a.doc)
			}
			if a.checkStyleConfig(false) {
				a.optionsRevision++
				if a.host != nil {
					a.host.broadcastStyleReloaded(a)
				}
				a.modelChanged()
			}
		})
	})

	a.win.Show()
}

func documentArguments(args []string, workingDir string) []string {
	paths, _ := parseInstanceArgs(args, workingDir)
	return paths
}

func (a *App) runOnMain(fn func()) {
	if fn == nil || a.closed {
		return
	}
	if a.mainThread != nil {
		a.mainThread(func() {
			if a.closed {
				return
			}
			fn()
		})
		return
	}
	fn()
}

func (a *App) modelChanged() {
	a.modelGen++
	if a.modelRev != nil {
		a.modelRev.Set(a.modelGen)
	}
	a.sidebarChanged()
	a.syncWindowChrome()
}

func (a *App) watchModel() {
	if a.modelRev != nil {
		_ = a.modelRev.Get()
	}
}

func (a *App) sidebarChanged() {
	a.sidebarGen++
	if a.sidebarRev != nil {
		a.sidebarRev.Set(a.sidebarGen)
	}
}

func (a *App) watchSidebar() {
	if a.sidebarRev != nil {
		_ = a.sidebarRev.Get()
	}
}

func (a *App) syncEditorResizing() {
	a.optionsRevision++
	if a.doc != nil && a.doc.ed != nil {
		a.doc.ed.SetOptions(a.editorOptionsFor(a.doc, a.currentUITheme()))
	}
}

func (a *App) syncWindowChrome() {
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.SetTitle(a.windowTitle())
		if a.doc != nil {
			a.win.SetDocumentEdited(a.doc.isDirty())
			if p := a.docDiskPath(a.doc); p != "" {
				a.win.SetRepresentedFile(p)
			} else {
				a.win.SetRepresentedFile("")
			}
		}
		pal := a.palette()
		if pal.dark {
			a.win.SetWindowButtonsTheme(mygo.ThemeDark)
		} else {
			a.win.SetWindowButtonsTheme(mygo.ThemeLight)
		}
	}
	if a.host != nil {
		a.host.onWindowChromeChanged()
	}
}

func (a *App) windowTitle() string {
	docTitle := a.docDisplayTitle(a.doc)
	if a.doc != nil && a.doc.isDirty() {
		docTitle = "● " + docTitle
	}
	return docTitle + " — NonSenseLit"
}

func (a *App) applyLanguage() {
	if a.prefs == nil {
		return
	}
	lang := a.prefs.Language
	if lang == "" {
		lang = i18n.Pick(mygo.App.PreferredLanguages())
	}
	i18n.SetLanguage(lang)
}

func (a *App) setLanguage(lang string) {
	if a.prefs == nil {
		return
	}
	a.prefs.Language = lang
	if a.host != nil {
		a.host.broadcastLanguageChanged(a)
		return
	}
	a.applyLanguage()
	a.savePrefs()
	a.installNativeMenu()
	a.modelChanged()
}

func (a *App) savePrefs() {
	if a.host != nil {
		a.host.broadcastPrefsChanged(a, false)
		return
	}
	if a.prefs == nil || a.prefsStore.Path == "" {
		return
	}
	_ = a.prefsStore.Save(a.prefs)
	a.optionsRevision++
	a.modelChanged()
}

func (a *App) saveKeyPrefs() {
	if a.host != nil {
		a.host.broadcastPrefsChanged(a, true)
		return
	}
	a.savePrefs()
}

func (a *App) recordOpenedFile(abs string) {
	if abs == "" {
		return
	}
	if a.prefs != nil {
		a.prefs.LastFile = abs
		a.prefs.AddRecentFile(abs)
	}
	if a.host != nil {
		a.host.onRecentFilesChanged(a, abs)
	}
}

func (a *App) updateSessionPrefs() {
	if a.prefs == nil {
		return
	}
	a.prefs.SidebarWidth = prefs.NormalizeSidebarWidth(a.sidebarWidth)
	a.prefs.SidebarTab = prefs.SidebarTabOutline
	a.prefs.SidebarOpen = a.sidebarOpen
	if p := a.docDiskPath(a.doc); p != "" {
		a.prefs.LastFile = p
	}
	if a.projectRoot != "" {
		a.prefs.LastProject = a.projectRoot
		lastDoc := ""
		if a.doc != nil && a.doc.rel != "" {
			lastDoc = a.doc.rel
		}
		a.prefs.SetProjectSession(a.projectRoot, prefs.ProjectSession{
			LastDoc:     lastDoc,
			SidebarOpen: a.sidebarOpen,
			SidebarTab:  prefs.SidebarTabOutline,
		})
	}
}

func (a *App) persistSession() {
	if a.prefs == nil {
		return
	}
	if a.sidebarPersistTimer != nil {
		a.sidebarPersistTimer.Stop()
		a.sidebarPersistTimer = nil
	}
	a.updateSessionPrefs()
	_ = a.prefsStore.Save(a.prefs)
}

func (a *App) schedulePersistSession() {
	if a.prefs == nil {
		return
	}
	a.updateSessionPrefs()
	if a.mainThread == nil {
		_ = a.prefsStore.Save(a.prefs)
		return
	}
	if a.sidebarPersistTimer != nil {
		a.sidebarPersistTimer.Stop()
	}
	a.sidebarPersistTimer = time.AfterFunc(320*time.Millisecond, func() {
		a.runOnMain(func() {
			if a.closed || a.prefs == nil {
				return
			}
			a.sidebarPersistTimer = nil
			_ = a.prefsStore.Save(a.prefs)
		})
	})
}

// openSystemPath opens a Markdown document (automatically deriving its parent
// folder context for sibling switching, relative links, images, and search) or
// a dropped/CLI directory (opening its first Markdown document).
func (a *App) openSystemPath(raw string) error {
	abs, err := filepath.Abs(raw)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return a.openProject(abs)
	}
	if !vault.IsMarkdown(abs) {
		return fmt.Errorf("not a markdown file: %s", abs)
	}
	return a.openDocumentFile(abs)
}

// openDocumentFile opens a Markdown file and silently attaches its parent
// directory as the sibling/link/search context without any explicit project UX.
func (a *App) openDocumentFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if a.projectRoot != "" {
		if rel, inside, err := vault.RelWithin(a.projectRoot, abs); err == nil && inside {
			return a.openProjectDoc(rel, true)
		}
	}
	dir := filepath.Dir(abs)
	rel := filepath.Base(abs)
	a.flushPendingSave()
	a.persistSession()
	a.projectRoot = dir
	a.history = nil
	a.historyIdx = -1
	if sess, ok := a.prefs.ProjectSessionOf(dir); ok {
		a.sidebarOpen = sess.SidebarOpen
	}
	a.clearImageCache()

	d, err := a.loadDocumentFromDisk(rel, abs)
	if err != nil {
		return err
	}
	a.setActiveDocument(d)
	a.pushHistory(historyEntry{rel: rel})
	a.refreshProjectDocs()
	a.startWatcher()
	a.resetSearchIndex()
	if !isBroadUserDir(dir) {
		a.loadSearchCache()
		a.scheduleSearchRefresh()
	}
	a.recordOpenedFile(abs)
	a.persistSession()
	a.modelChanged()
	return nil
}

// openRecentDocument opens a file chosen from Recent Documents (Typora style:
// focuses an existing window if open, reuses a clean empty untitled window,
// otherwise spawns a new independent window).
func (a *App) openRecentDocument(path string) {
	if a.host != nil {
		if _, err := a.host.OpenPath(path, a); err != nil {
			a.notifyError("打开文档失败：%v", err)
		}
		return
	}
	a.confirmUnsaved(func() {
		if err := a.openDocumentFile(path); err != nil {
			a.notifyError("打开文档失败：%v", err)
		}
	})
}

// switchToProjectDoc opens a sibling document in-place (confirming unsaved
// changes if needed), or focuses an existing window if already open elsewhere.
func (a *App) switchToProjectDoc(rel string) {
	if a.projectRoot == "" {
		return
	}
	full, err := vault.Resolve(a.projectRoot, rel)
	if err != nil {
		a.notifyError("打开文档失败：%v", err)
		return
	}
	run := func() error {
		a.confirmUnsaved(func() {
			if err := a.openProjectDoc(rel, true); err != nil {
				a.notifyError("打开文档失败：%v", err)
			}
		})
		return nil
	}
	if a.host != nil {
		_ = a.host.SwitchOrFocusFile(a, full, run)
		return
	}
	_ = run()
}

func (a *App) otherOpenWindows() []*App {
	if a.host == nil {
		return nil
	}
	return a.host.OtherWindows(a)
}

func (a *App) openAbout() {
	a.openSettings(settingsTabAbout)
}

func (a *App) recentDocumentPaths() []string {
	if a.prefs == nil || len(a.prefs.RecentFiles) == 0 {
		return nil
	}
	out := make([]string, 0, len(a.prefs.RecentFiles))
	for _, p := range a.prefs.RecentFiles {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// openProject opens a user directory as the active single-project workspace.
// Zero hidden files or directories are ever created inside dir.
func (a *App) openProject(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", abs)
	}

	if a.projectRoot != "" && a.projectRoot != abs {
		a.persistSession()
	}

	a.flushPendingSave()
	a.projectRoot = abs
	a.history = nil
	a.historyIdx = -1
	a.clearImageCache()

	sess, _ := a.prefs.ProjectSessionOf(abs)
	a.sidebarOpen = sess.SidebarOpen

	a.prefs.LastProject = abs
	a.prefs.AddRecentProject(abs)
	a.refreshProjectDocs()
	a.startWatcher()
	a.resetSearchIndex()
	a.loadSearchCache()
	a.scheduleSearchRefresh()

	// Restore last opened document in this project, else first .md file, else blank untitled.
	opened := false
	if sess.LastDoc != "" {
		if err := a.openProjectDoc(sess.LastDoc, false); err == nil {
			opened = true
		}
	}
	if !opened {
		if first := a.firstProjectDoc(); first != "" {
			if err := a.openProjectDoc(first, false); err == nil {
				opened = true
			}
		}
	}
	if !opened {
		a.newUntitledDoc()
	}

	a.persistSession()
	a.modelChanged()
	return nil
}

func (a *App) openProjectDoc(rel string, recordHistory bool) error {
	if a.projectRoot == "" {
		return fmt.Errorf("no open project")
	}
	full, err := vault.Resolve(a.projectRoot, rel)
	if err != nil {
		return err
	}
	if a.doc != nil && a.doc.rel == rel {
		return nil
	}
	a.flushPendingSave()
	d, err := a.loadDocumentFromDisk(rel, full)
	if err != nil {
		return err
	}
	a.setActiveDocument(d)
	a.recordOpenedFile(full)
	if recordHistory || len(a.history) == 0 {
		a.pushHistory(historyEntry{rel: rel})
	}
	a.persistSession()
	a.modelChanged()
	return nil
}

func (a *App) pushHistory(e historyEntry) {
	if e.rel == "" {
		return
	}
	if a.historyIdx >= 0 && a.historyIdx < len(a.history) {
		cur := a.history[a.historyIdx]
		if cur.rel == e.rel && cur.anchor == e.anchor && cur.blockID == e.blockID {
			return
		}
		a.history = a.history[:a.historyIdx+1]
	}
	a.history = append(a.history, e)
	if len(a.history) > 64 {
		a.history = a.history[len(a.history)-64:]
	}
	a.historyIdx = len(a.history) - 1
}

func (a *App) canGoHistory(delta int) bool {
	next := a.historyIdx + delta
	return next >= 0 && next < len(a.history)
}

func (a *App) goHistory(delta int) bool {
	next := a.historyIdx + delta
	if next < 0 || next >= len(a.history) {
		return false
	}
	entry := a.history[next]
	if entry.rel != "" && a.projectRoot != "" && (a.doc == nil || a.doc.rel != entry.rel) {
		if a.doc != nil && (a.doc.conflict || a.doc.missingOnDisk) {
			a.confirmUnsaved(func() {
				a.historyIdx = next
				if err := a.openProjectDoc(entry.rel, false); err != nil {
					a.notifyError("打开文档失败：%v", err)
					return
				}
				if a.doc != nil && a.doc.ed != nil {
					if entry.blockID != "" {
						a.doc.ed.JumpToBlock(entry.blockID)
					} else if entry.anchor != "" {
						a.doc.ed.JumpToAnchor(entry.anchor)
					}
				}
				a.modelChanged()
			})
			return false
		}
	}
	a.historyIdx = next
	if entry.rel != "" && a.projectRoot != "" {
		if a.doc == nil || a.doc.rel != entry.rel {
			if err := a.openProjectDoc(entry.rel, false); err != nil {
				return false
			}
		}
	}
	if a.doc != nil && a.doc.ed != nil {
		if entry.blockID != "" {
			a.doc.ed.JumpToBlock(entry.blockID)
		} else if entry.anchor != "" {
			a.doc.ed.JumpToAnchor(entry.anchor)
		}
	}
	a.modelChanged()
	return true
}

func (a *App) refreshProjectDocs() {
	if a.projectRoot == "" {
		a.projectDocs = nil
		return
	}
	a.projectDocs = a.projectMarkdownList()
}

func (a *App) firstProjectDoc() string {
	// Prefer top-level Markdown files first, then nested files in sorted order.
	for _, rel := range a.projectDocs {
		if !strings.Contains(rel, "/") {
			return rel
		}
	}
	if len(a.projectDocs) > 0 {
		return a.projectDocs[0]
	}
	return ""
}

func (a *App) openRenameModal() {
	if a.doc == nil || a.doc.isUntitled() {
		return
	}
	a.renameInput.Set(a.docDisplayTitle(a.doc))
	a.renameFocusReq = true
	a.modal = modalRename
	a.modelChanged()
}

func (a *App) renameCurrentNote(newName string) {
	newName = strings.TrimSpace(newName)
	if a.doc == nil || a.doc.isUntitled() || newName == "" {
		return
	}
	if a.doc.conflict || a.doc.missingOnDisk {
		a.notify("请先解决当前文档的外部冲突")
		return
	}
	if a.doc.rel != "" && a.projectRoot != "" {
		a.renameProjectItem(a.doc.rel, newName, false)
		return
	}
	if a.doc.standalonePath != "" {
		a.flushPendingSave()
		dir := filepath.Dir(a.doc.standalonePath)
		ext := filepath.Ext(a.doc.standalonePath)
		if ext == "" {
			ext = ".md"
		}
		clean := vault.SanitizeName(newName)
		if clean == "" {
			return
		}
		if !vault.IsMarkdown(clean) {
			clean += ext
		}
		dst := filepath.Join(dir, clean)
		if dst == a.doc.standalonePath {
			return
		}
		if err := os.Rename(a.doc.standalonePath, dst); err != nil {
			a.notifyError("重命名失败：%v", err)
			return
		}
		a.doc.standalonePath = dst
		a.recordOpenedFile(dst)
		a.startWatcher()
		if a.host != nil {
			a.host.onDocumentFileSaved(a, dst)
		}
		a.modelChanged()
	}
}

func (a *App) trashCurrentNote() {
	if a.doc == nil || a.doc.isUntitled() {
		return
	}
	if a.doc.rel != "" && a.projectRoot != "" {
		a.deleteProjectItem(a.doc.rel, false)
		return
	}
	if a.doc.standalonePath != "" {
		full := a.doc.standalonePath
		if err := a.trashPath(full); err != nil {
			a.notifyError("移至回收站失败：%v", err)
			return
		}
		a.resetToUntitledDoc()
		if a.host != nil {
			a.host.onDocumentFileSaved(a, full)
		}
		a.notify("已移至系统回收站：%s", filepath.Base(full))
	}
}

func (a *App) renameProjectItem(oldRel, newName string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	if a.doc != nil && (a.doc.conflict || a.doc.missingOnDisk) && (a.doc.rel == oldRel || (isDir && strings.HasPrefix(a.doc.rel, oldRel+"/"))) {
		a.notify("请先解决当前文档的外部冲突")
		return
	}
	a.flushPendingSave()
	oldDocs := a.projectMarkdownList()
	newRel, err := vault.Rename(a.projectRoot, oldRel, newName)
	if err != nil {
		a.notifyError("重命名失败：%v", err)
		return
	}
	if newRel == oldRel {
		a.modelChanged()
		return
	}
	a.onProjectPathMoved(oldRel, newRel, isDir, oldDocs)
}

func (a *App) moveProjectItem(srcRel, dstDirRel string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	if a.doc != nil && (a.doc.conflict || a.doc.missingOnDisk) && (a.doc.rel == srcRel || (isDir && strings.HasPrefix(a.doc.rel, srcRel+"/"))) {
		a.notify("请先解决当前文档的外部冲突")
		return
	}
	curParent := filepath.ToSlash(filepath.Dir(srcRel))
	if curParent == "." {
		curParent = ""
	}
	if curParent == dstDirRel {
		return
	}
	a.flushPendingSave()
	oldDocs := a.projectMarkdownList()
	newRel, err := vault.Move(a.projectRoot, srcRel, dstDirRel)
	if err != nil {
		a.notifyError("移动失败：%v", err)
		return
	}
	a.onProjectPathMoved(srcRel, newRel, isDir, oldDocs)
}

func (a *App) onProjectPathMoved(oldRel, newRel string, isDir bool, oldDocs []string) {
	if a.doc != nil && a.doc.rel != "" {
		if updated, ok := remapMovedPath(a.doc.rel, oldRel, newRel, isDir); ok {
			a.doc.rel = updated
		}
	}
	for i := range a.history {
		if updated, ok := remapMovedPath(a.history[i].rel, oldRel, newRel, isDir); ok {
			a.history[i].rel = updated
		}
	}

	updated := a.rewriteProjectLinksOnMove(oldRel, newRel, isDir, oldDocs)
	a.refreshProjectDocs()
	if full := a.docDiskPath(a.doc); full != "" {
		a.recordOpenedFile(full)
		if a.host != nil {
			a.host.onDocumentFileSaved(a, full)
		}
	}
	a.persistSession()
	a.scheduleSearchRefresh()
	if updated > 0 {
		a.notify("已更新 %d 篇文档中的相对路径引用", updated)
	} else {
		a.modelChanged()
	}
}

func (a *App) deleteProjectItem(rel string, isDir bool) {
	if a.projectRoot == "" {
		return
	}
	full, err := vault.Resolve(a.projectRoot, rel)
	if err != nil {
		return
	}
	if err := a.trashPath(full); err != nil {
		a.notifyError("移至回收站失败：%v", err)
		return
	}
	wasActive := a.doc != nil && (a.doc.rel == rel || (isDir && strings.HasPrefix(a.doc.rel, rel+"/")))
	a.refreshProjectDocs()
	if wasActive {
		a.resetToUntitledDoc()
	}
	if a.host != nil {
		a.host.onDocumentFileSaved(a, full)
	}
	a.scheduleSearchRefresh()
	a.notify("已移至系统回收站：%s", filepath.Base(rel))
}

// View toggle helpers.

func (a *App) toggleSidebar() {
	a.sidebarOpen = !a.sidebarOpen
	exitedFocus := false
	if a.focusMode && a.sidebarOpen {
		a.focusMode = false
		exitedFocus = true
	}
	a.schedulePersistSession()
	if exitedFocus {
		a.optionsRevision++
		a.modelChanged()
	} else {
		a.sidebarChanged()
	}
}

func (a *App) toggleFocusMode() {
	a.focusMode = !a.focusMode
	if a.focusMode {
		a.sidebarOpen = false
	}
	a.optionsRevision++
	a.modelChanged()
}

func (a *App) toggleTypewriter() {
	if a.prefs == nil {
		return
	}
	a.prefs.Typewriter = !a.prefs.Typewriter
	a.savePrefs()
}

func (a *App) toggleStatusBar() {
	if a.prefs == nil {
		return
	}
	a.prefs.StatusBarHidden = !a.prefs.StatusBarHidden
	a.savePrefs()
}

func (a *App) toggleFullWidth() {
	if a.prefs == nil {
		return
	}
	if a.prefs.FullWidth() {
		a.prefs.Page = ""
	} else {
		a.prefs.Page = "full"
	}
	a.savePrefs()
}

func (a *App) stepZoom(delta int) {
	if a.prefs == nil {
		return
	}
	next := prefs.StepPageZoom(a.prefs.Zoom(), delta)
	a.setZoom(next)
}

func (a *App) setZoom(z float32) {
	if a.prefs == nil {
		return
	}
	a.prefs.PageZoom = prefs.NormalizePageZoom(z)
	a.savePrefs()
}

func (a *App) resetZoom() {
	a.setZoom(prefs.DefaultPageZoom)
}

// Toast & undo feedback.

func (a *App) notify(format string, args ...any) {
	a.showToast(fmt.Sprintf(i18n.T(format), args...), toastInfo, nil)
}

func (a *App) notifyError(format string, args ...any) {
	a.showToast(fmt.Sprintf(i18n.T(format), args...), toastError, nil)
}

func (a *App) offerUndo(msg string, undo func()) {
	a.showToastWithAction(i18n.T(msg), toastInfo, "", undo)
}

func (a *App) showActionToast(msg, actionLabel string, action func()) {
	a.showToastWithAction(msg, toastInfo, actionLabel, action)
}

func (a *App) showToast(msg string, kind toastKind, undo func()) {
	a.showToastWithAction(msg, kind, "", undo)
}

func (a *App) showToastWithAction(msg string, kind toastKind, actionLabel string, undo func()) {
	a.toastText = msg
	a.toastKind = kind
	a.toastActionLabel = actionLabel
	a.toastUndo = undo
	a.toastSeq++
	if a.toastCancel != nil {
		a.toastCancel()
		a.toastCancel = nil
	}
	if a.onNotify != nil {
		a.onNotify(msg)
	}
	if c := a.uiCtx; c != nil {
		seq := a.toastSeq
		dur := 3200 * time.Millisecond
		if undo != nil {
			dur = 6500 * time.Millisecond
		}
		a.toastCancel = c.After(dur, func() {
			if a.toastSeq == seq {
				a.toastText = ""
				a.toastActionLabel = ""
				a.toastUndo = nil
				a.toastCancel = nil
				a.modelChanged()
			}
		})
	}
	a.modelChanged()
}

func (a *App) dismissToast() {
	a.toastText = ""
	a.toastActionLabel = ""
	a.toastUndo = nil
	if a.toastCancel != nil {
		a.toastCancel()
		a.toastCancel = nil
	}
	a.modelChanged()
}

// Dialog helpers.

func (a *App) openFileDialog() {
	if a.disableNativeDialog {
		return
	}
	defaultDir := a.defaultDialogDir()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       tr("打开文档", "Open Document"),
			DefaultPath: defaultDir,
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{Name: "Markdown", Extensions: []string{"md", "markdown", "mdx"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnMain(func() {
			if a.host != nil {
				a.host.OpenPaths(paths, a)
				return
			}
			a.confirmUnsaved(func() {
				if err := a.openSystemPath(paths[0]); err != nil {
					a.notifyError("打开文档失败：%v", err)
				}
			})
		})
	}()
}

func (a *App) trashPath(full string) error {
	if a.onTrash != nil {
		return a.onTrash(full)
	}
	if a.disableNativeDialog {
		return os.RemoveAll(full)
	}
	return mygo.Shell.TrashItem(full)
}

func (a *App) revealPath(full string) {
	if full == "" || a.disableNativeDialog {
		return
	}
	mygo.Shell.ShowItemInFolder(full)
}

func (a *App) openExternalURL(u string) {
	if u == "" {
		return
	}
	if a.onOpenExternal != nil {
		a.onOpenExternal(u)
		return
	}
	if c := a.uiCtx; c != nil {
		c.OpenURL(u)
		return
	}
	_ = mygo.Shell.OpenExternal(u)
}

// Native application menu bar (macOS menu bar / Windows & Linux menus).
func (a *App) installNativeMenu() {
	if a.win == nil {
		return
	}
	fileItems := []*mygo.MenuItem{
		{Label: i18n.T("新建文档"), Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.newDocAction() }},
		{Label: tr("打开文档…", "Open Document…"), Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.openFileDialog() }},
		mygo.Separator(),
		{Label: i18n.T("保存"), Accelerator: "CmdOrCtrl+S", Click: func(*mygo.MenuItem, *mygo.Window) { a.saveAction() }},
		{Label: i18n.T("另存为…"), Accelerator: "CmdOrCtrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) { a.saveAsDialog() }},
		mygo.Separator(),
		{Label: i18n.T("导出为 PDF…"), Accelerator: "CmdOrCtrl+Shift+E", Click: func(*mygo.MenuItem, *mygo.Window) { a.exportPDFDialog() }},
		{Label: i18n.T("导出为 HTML…"), Click: func(*mygo.MenuItem, *mygo.Window) { a.exportHTMLDialog() }},
		{Label: i18n.T("导出为 Word (.docx)…"), Click: func(*mygo.MenuItem, *mygo.Window) { a.exportDOCXDialog() }},
		mygo.Separator(),
		{Label: i18n.T("设置…"), Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings(0) }},
		{Label: i18n.T("关于 NonSenseLit"), Click: func(*mygo.MenuItem, *mygo.Window) { a.openAbout() }},
	}

	editItems := []*mygo.MenuItem{
		{Role: mygo.RoleUndo},
		{Role: mygo.RoleRedo},
		mygo.Separator(),
		{Role: mygo.RoleCut},
		{Role: mygo.RoleCopy},
		{Role: mygo.RolePaste},
		{Role: mygo.RoleSelectAll},
		mygo.Separator(),
		{Label: i18n.T("查找"), Accelerator: "CmdOrCtrl+F", Click: func(*mygo.MenuItem, *mygo.Window) { a.openFind(false) }},
		{Label: i18n.T("查找和替换"), Accelerator: "CmdOrCtrl+H", Click: func(*mygo.MenuItem, *mygo.Window) { a.openFind(true) }},
		{Label: tr("同目录搜索…", "Search in Folder…"), Accelerator: "CmdOrCtrl+Shift+F", Click: func(*mygo.MenuItem, *mygo.Window) { a.openProjectSearch() }},
	}

	viewItems := []*mygo.MenuItem{
		{Label: i18n.T("收起/展开侧边栏"), Accelerator: "CmdOrCtrl+Shift+L", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleSidebar() }},
		{Label: i18n.T("切换源码模式"), Accelerator: "CmdOrCtrl+/", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleSourceMode() }},
		{Label: i18n.T("分屏实时预览"), Accelerator: "CmdOrCtrl+Alt+/", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleSourceSplit() }},
		{Label: i18n.T("快速切换文件…"), Accelerator: "CmdOrCtrl+P", Click: func(*mygo.MenuItem, *mygo.Window) { a.openPalette(false) }},
		mygo.Separator(),
		{Label: i18n.T("专注模式"), Accelerator: "F8", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleFocusMode() }},
		{Label: i18n.T("打字机模式"), Accelerator: "F9", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleTypewriter() }},
		{Label: i18n.T("显示/隐藏状态栏"), Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleStatusBar() }},
		{Label: i18n.T("全宽页面"), Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleFullWidth() }},
		mygo.Separator(),
		{Label: i18n.T("放大"), Accelerator: "CmdOrCtrl+=", Click: func(*mygo.MenuItem, *mygo.Window) { a.stepZoom(1) }},
		{Label: i18n.T("缩小"), Accelerator: "CmdOrCtrl+-", Click: func(*mygo.MenuItem, *mygo.Window) { a.stepZoom(-1) }},
		{Label: i18n.T("实际大小"), Accelerator: "CmdOrCtrl+0", Click: func(*mygo.MenuItem, *mygo.Window) { a.resetZoom() }},
	}

	var top []*mygo.MenuItem
	if runtime.GOOS == "darwin" {
		top = append(top, &mygo.MenuItem{
			Label: "NonSenseLit",
			Submenu: []*mygo.MenuItem{
				{Label: i18n.T("关于 NonSenseLit"), Click: func(*mygo.MenuItem, *mygo.Window) { a.openAbout() }},
				mygo.Separator(),
				{Label: i18n.T("设置…"), Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings(0) }},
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
	)
	m := mygo.NewMenu(top)
	a.menuBar = m
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(m)
	} else {
		a.win.SetMenu(m)
	}
}
