package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/updatecheck"
	"github.com/egoist/mygo/ui"
)

type fakeUpdateBackend struct {
	mu             sync.Mutex
	selfEnabled    bool
	prereleases    bool
	mirrorURL      string
	mirrorFallback bool
	rolledBack     string
	selfRes        *updateAvailable
	selfErr        error
	fallbackRes    *updateAvailable
	fallbackErr    error
	testMirrorLat  time.Duration
	testMirrorErr  error
	testMirrorURLs []string
	relaunchCnt    int
	checkDone      chan struct{}
	installStart   chan struct{}
	installGate    chan struct{}
	installDone    chan struct{}
}

func (f *fakeUpdateBackend) SelfUpdateEnabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.selfEnabled
}

func (f *fakeUpdateBackend) SetPrereleases(on bool) {
	f.mu.Lock()
	f.prereleases = on
	f.mu.Unlock()
}

func (f *fakeUpdateBackend) SetMirror(mirrorURL string, fallback bool) {
	f.mu.Lock()
	f.mirrorURL = mirrorURL
	f.mirrorFallback = fallback
	f.mu.Unlock()
}

func (f *fakeUpdateBackend) TestMirror(ctx context.Context, mirrorURL string) (time.Duration, error) {
	f.mu.Lock()
	f.testMirrorURLs = append(f.testMirrorURLs, mirrorURL)
	lat, err := f.testMirrorLat, f.testMirrorErr
	f.mu.Unlock()
	return lat, err
}

func (f *fakeUpdateBackend) RolledBack() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rolledBack
}

func (f *fakeUpdateBackend) CheckSelf(ctx context.Context) (*updateAvailable, error) {
	f.mu.Lock()
	res, err, done := f.selfRes, f.selfErr, f.checkDone
	f.mu.Unlock()
	if done != nil {
		defer func() {
			select {
			case done <- struct{}{}:
			default:
			}
		}()
	}
	if err != nil || res == nil {
		return nil, err
	}
	cp := *res
	return &cp, nil
}

func (f *fakeUpdateBackend) CheckFallback(ctx context.Context, currentVersion string, prereleases bool) (*updateAvailable, error) {
	f.mu.Lock()
	res, err, done := f.fallbackRes, f.fallbackErr, f.checkDone
	f.prereleases = prereleases
	f.mu.Unlock()
	if done != nil {
		defer func() {
			select {
			case done <- struct{}{}:
			default:
			}
		}()
	}
	if err != nil || res == nil {
		return nil, err
	}
	cp := *res
	return &cp, nil
}

func (f *fakeUpdateBackend) Relaunch() {
	f.mu.Lock()
	f.relaunchCnt++
	f.mu.Unlock()
}

func newAboutTestApp(t *testing.T, backend updateBackend) (*App, chan func(), func()) {
	t.Helper()
	a, err := New(Config{ConfigDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	a.disableWatch = true
	a.disableNativeDialog = true
	a.prefs.Language = "zh-Hans"
	a.applyLanguage()
	a.updateCtrl().setBackend(backend)

	mainQ := make(chan func(), 64)
	a.mainThread = func(fn func()) {
		mainQ <- fn
	}
	drain := func() {
		for {
			select {
			case fn := <-mainQ:
				fn()
			default:
				return
			}
		}
	}
	return a, mainQ, drain
}

func waitMainEvent(t *testing.T, mainQ chan func(), drain func(), pred func() bool) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		drain()
		if pred() {
			return
		}
		select {
		case fn := <-mainQ:
			fn()
		case <-deadline:
			t.Fatal("timed out waiting for update state transition")
		}
	}
}

func TestAboutGitHubStarButtonOnlyInAbout(t *testing.T) {
	backend := &fakeUpdateBackend{}
	a, _, _ := newAboutTestApp(t, backend)

	var opened []string
	a.onOpenExternal = func(u string) { opened = append(opened, u) }

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()
	tt.Frame()

	// Must NOT appear on the main writing window top bar.
	if _, ok := tt.Find("去 GitHub 给个 Star"); ok {
		t.Fatal("Star button must not appear outside About page")
	}

	// Must NOT appear on General settings tab.
	a.openSettings(settingsTabGeneral)
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("去 GitHub 给个 Star"); ok {
		t.Fatal("Star button must not appear on General settings tab")
	}

	// Must appear on About page and open the repository URL when clicked.
	a.openAbout()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("去 GitHub 给个 Star"); err != nil {
		t.Fatalf("click Star button in About: %v", err)
	}
	if len(opened) != 1 || opened[0] != updatecheck.DefaultRepoURL {
		t.Fatalf("opened URLs = %v, want [%s]", opened, updatecheck.DefaultRepoURL)
	}
}

func TestAboutUpdateSelfInstallAndRelaunchFlow(t *testing.T) {
	installStarted := make(chan struct{}, 1)
	installGate := make(chan struct{})

	backend := &fakeUpdateBackend{
		selfEnabled: true,
		selfRes: &updateAvailable{
			Version:     "0.2.0",
			Notes:       "### Added\n- Signed delta updates\n- Automatic crash rollback",
			URL:         "https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.2.0",
			Date:        time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
			SelfInstall: true,
			installFn: func(ctx context.Context, progress func(downloaded, total int64)) error {
				progress(512*1024, 1024*1024)
				installStarted <- struct{}{}
				select {
				case <-installGate:
					progress(1024*1024, 1024*1024)
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		},
	}

	a, mainQ, drain := newAboutTestApp(t, backend)
	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()

	a.openAbout()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()

	// Click "检查更新" inside About page.
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check updates: %v", err)
	}
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.updateCtrl().snapshot().Status == updateStatusAvailable
	})
	tt.Frame()

	if !a.hasVisibleUpdateBadge() {
		t.Fatal("expected visible update badge when new version is available")
	}
	if _, ok := tt.Find("v" + Version + " → v0.2.0"); !ok {
		t.Fatal("expected version transition header in About update detail")
	}

	// Click "立即更新" to start signed self-install.
	if err := tt.Click("立即更新"); err != nil {
		t.Fatalf("click install update: %v", err)
	}
	<-installStarted
	waitMainEvent(t, mainQ, drain, func() bool {
		snap := a.updateCtrl().snapshot()
		return snap.Status == updateStatusDownloading && snap.Downloaded > 0
	})
	tt.Frame()

	if _, ok := tt.Find("取消"); !ok {
		t.Fatal("expected Cancel button while downloading")
	}

	// Finish install and verify ready-to-restart state.
	close(installGate)
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.updateCtrl().snapshot().Status == updateStatusReadyToRestart
	})
	tt.Frame()

	if err := tt.Click("立即重启并应用更新"); err != nil {
		t.Fatalf("click restart to apply update: %v", err)
	}
	backend.mu.Lock()
	relaunches := backend.relaunchCnt
	backend.mu.Unlock()
	if relaunches != 1 {
		t.Fatalf("relaunch count = %d, want 1", relaunches)
	}
}

func TestAboutUpdateFallbackDownloadSkipAndPrerelease(t *testing.T) {
	backend := &fakeUpdateBackend{
		selfEnabled: false,
		fallbackRes: &updateAvailable{
			Version:     "0.3.0-beta.1",
			Notes:       "Beta release notes",
			URL:         "https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.3.0-beta.1",
			Prerelease:  true,
			SelfInstall: false,
		},
	}

	a, mainQ, drain := newAboutTestApp(t, backend)
	var opened []string
	a.onOpenExternal = func(u string) { opened = append(opened, u) }

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()

	a.openAbout()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()

	// Enable Beta prereleases via prefs toggle.
	a.prefs.UpdatePrereleases = true
	a.updateCtrl().syncPrereleases(true)
	a.savePrefs()
	tt.Frame()

	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check updates: %v", err)
	}
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.updateCtrl().snapshot().Status == updateStatusAvailable
	})
	tt.Frame()

	if _, ok := tt.Find("立即更新"); ok {
		t.Fatal("fallback mode must not offer in-app self-install")
	}
	if err := tt.Click("前往下载页"); err != nil {
		t.Fatalf("click open download page: %v", err)
	}
	if len(opened) != 1 || opened[0] != "https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.3.0-beta.1" {
		t.Fatalf("opened = %v", opened)
	}

	// Skip version and verify badge clears + prefs persisted.
	if err := tt.Click("跳过此版本"); err != nil {
		t.Fatalf("click skip version: %v", err)
	}
	tt.Frame()
	if a.prefs.SkippedUpdateVersion != "0.3.0-beta.1" {
		t.Fatalf("SkippedUpdateVersion = %q, want 0.3.0-beta.1", a.prefs.SkippedUpdateVersion)
	}
	if a.hasVisibleUpdateBadge() {
		t.Fatal("badge should clear after skipping version")
	}

	// Silent background check respects skipped version.
	a.runUpdateCheck(false)
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.prefs.LastUpdateCheck > 0 && a.updateCtrl().snapshot().Status == updateStatusIdle
	})
	if a.hasVisibleUpdateBadge() {
		t.Fatal("silent check must respect skipped version")
	}

	// Restore skipped version reminder.
	if err := tt.Click("恢复提醒"); err != nil {
		t.Fatalf("click restore skipped reminder: %v", err)
	}
	tt.Frame()
	if a.prefs.SkippedUpdateVersion != "" {
		t.Fatalf("SkippedUpdateVersion = %q, want empty", a.prefs.SkippedUpdateVersion)
	}
}

func TestAboutUpdateRateLimitAndRollbackNotice(t *testing.T) {
	backend := &fakeUpdateBackend{
		selfEnabled: false,
		rolledBack:  "v0.2.0",
		fallbackErr: updatecheck.ErrRateLimited,
	}

	a, mainQ, drain := newAboutTestApp(t, backend)
	a.prefs.Theme = prefs.ThemeMidnight
	if got := a.updateCtrl().captureStartupRollback(); got != "0.2.0" {
		t.Fatalf("captureStartupRollback = %q, want 0.2.0", got)
	}

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()

	a.openAbout()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()

	if _, ok := tt.Find("上一版本 v0.2.0 首次启动异常，已自动回滚至 v" + Version + "，后续不会自动重复推送该版本。"); !ok {
		t.Fatal("expected rollback warning notice inside About page")
	}

	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check updates: %v", err)
	}
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.updateCtrl().snapshot().Status == updateStatusError
	})
	tt.Frame()

	if _, ok := tt.Find("GitHub API 请求过于频繁，请稍后再试。"); !ok {
		t.Fatal("expected localized rate-limit error inside About page")
	}
}

func TestAboutUpdateSelf404FallsBackToGitHubReleases(t *testing.T) {
	// 1. When signed updater gets HTTP 404 (no manifest yet), fallback returns up-to-date cleanly.
	backend := &fakeUpdateBackend{
		selfEnabled: true,
		selfErr:     errors.New("mygo: checking for updates: GET https://github.com/KHWLGH/NonSenseLit/releases/latest/download/update-windows-amd64.json: 404 Not Found"),
		fallbackRes: nil,
	}

	a, mainQ, drain := newAboutTestApp(t, backend)
	a.checkForUpdatesManual()
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.updateCtrl().snapshot().Status == updateStatusUpToDate
	})

	// 2. When signed manifest is 404 but an unsigned GitHub release exists, fallback offers download link.
	backend.mu.Lock()
	backend.fallbackRes = &updateAvailable{
		Version:     "0.2.0",
		Notes:       "Unsigned release",
		URL:         "https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.2.0",
		SelfInstall: false,
	}
	backend.mu.Unlock()

	a.checkForUpdatesManual()
	waitMainEvent(t, mainQ, drain, func() bool {
		snap := a.updateCtrl().snapshot()
		return snap.Status == updateStatusAvailable && snap.Available != nil && snap.Available.Version == "0.2.0" && !snap.Available.SelfInstall
	})

	// 3. Non-404 errors (e.g. TLS or signature error) must still surface as errors.
	backend.mu.Lock()
	backend.selfErr = errors.New("mygo: checking for updates: bad signature")
	backend.mu.Unlock()
	a.updateCtrl().mu.Lock()
	a.updateCtrl().status = updateStatusIdle
	a.updateCtrl().available = nil
	a.updateCtrl().mu.Unlock()

	a.checkForUpdatesManual()
	waitMainEvent(t, mainQ, drain, func() bool {
		return a.updateCtrl().snapshot().Status == updateStatusError
	})
}

func TestAboutUpdateMirrorConfigTestAndClearFlow(t *testing.T) {
	backend := &fakeUpdateBackend{
		selfEnabled:   true,
		testMirrorLat: 128 * time.Millisecond,
	}
	a, mainQ, drain := newAboutTestApp(t, backend)

	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()

	a.openAbout()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()

	if _, ok := tt.Find("直连 · 跟随系统代理"); !ok {
		t.Fatal("expected direct connection pill by default")
	}

	// 1. Invalid non-HTTPS mirror URL is rejected inline without polluting prefs.
	a.updateMirrorInput.Set("http://evil.example.com/")
	a.updateMirrorDirty = true
	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("click test mirror (invalid): %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("加速地址必须使用 https:// 协议。"); !ok {
		t.Fatal("expected inline HTTPS validation error")
	}
	if a.prefs.UpdateMirrorURL != "" {
		t.Fatalf("invalid mirror should not be saved: %q", a.prefs.UpdateMirrorURL)
	}

	// 2. Valid prefix URL normalizes with trailing slash, syncs backend, and runs probe.
	a.updateMirrorInput.Set("https://gh.example.com")
	a.updateMirrorDirty = true
	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("click test mirror (valid): %v", err)
	}
	waitMainEvent(t, mainQ, drain, func() bool {
		snap := a.updateCtrl().snapshot()
		return !snap.MirrorTesting && snap.MirrorTestOK && snap.MirrorTestText != ""
	})
	tt.Frame()

	if a.prefs.UpdateMirrorURL != "https://gh.example.com/" {
		t.Fatalf("UpdateMirrorURL = %q, want https://gh.example.com/", a.prefs.UpdateMirrorURL)
	}
	backend.mu.Lock()
	gotMirror, gotFallback := backend.mirrorURL, backend.mirrorFallback
	tested := append([]string(nil), backend.testMirrorURLs...)
	backend.mu.Unlock()
	if gotMirror != "https://gh.example.com/" || !gotFallback {
		t.Fatalf("backend mirror = (%q, %v), want (https://gh.example.com/, true)", gotMirror, gotFallback)
	}
	if len(tested) != 1 || tested[0] != "https://gh.example.com/" {
		t.Fatalf("tested mirror URLs = %v", tested)
	}
	if _, ok := tt.Find("已启用加速"); !ok {
		t.Fatal("expected active mirror pill after saving mirror URL")
	}
	if _, ok := tt.Find("加速源连接正常 · 128 ms"); !ok {
		t.Fatal("expected mirror latency confirmation text")
	}
	if _, ok := tt.Find("加速失败时自动回退直连 GitHub"); !ok {
		t.Fatal("expected fallback toggle when mirror URL is configured")
	}

	// 3. Toggle fallback off and verify backend syncs immediately.
	a.toggleUpdateMirrorFallback()
	tt.Frame()
	backend.mu.Lock()
	gotFallback = backend.mirrorFallback
	backend.mu.Unlock()
	if a.prefs.UpdateMirrorFallback || gotFallback {
		t.Fatalf("expected UpdateMirrorFallback=false after toggle")
	}

	// 4. Clear button resets back to direct GitHub.
	if err := tt.Click("清除"); err != nil {
		t.Fatalf("click clear mirror: %v", err)
	}
	tt.Frame()
	if a.prefs.UpdateMirrorURL != "" || a.updateMirrorInput.Peek() != "" {
		t.Fatalf("expected mirror cleared, got prefs=%q input=%q", a.prefs.UpdateMirrorURL, a.updateMirrorInput.Peek())
	}
	backend.mu.Lock()
	gotMirror = backend.mirrorURL
	backend.mu.Unlock()
	if gotMirror != "" {
		t.Fatalf("expected backend mirror cleared, got %q", gotMirror)
	}
	if _, ok := tt.Find("直连 · 跟随系统代理"); !ok {
		t.Fatal("expected direct connection pill after clearing mirror")
	}
}
