package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/updatecheck"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

const (
	autoUpdateCheckDelay    = 10 * time.Second
	autoUpdateCheckInterval = 24 * time.Hour
	updateProgressThrottle  = 60 * time.Millisecond
)

type updateStatus int

const (
	updateStatusIdle updateStatus = iota
	updateStatusChecking
	updateStatusUpToDate
	updateStatusAvailable
	updateStatusDownloading
	updateStatusReadyToRestart
	updateStatusError
)

type updateAvailable struct {
	Version     string
	Notes       string
	URL         string
	Date        time.Time
	Prerelease  bool
	SelfInstall bool
	installFn   func(ctx context.Context, progress func(downloaded, total int64)) error
}

type updateSnapshot struct {
	Status      updateStatus
	SelfEnabled bool
	Available   *updateAvailable
	Downloaded  int64
	Total       int64
	ErrText     string
	RolledBack  string
}

type updateBackend interface {
	SelfUpdateEnabled() bool
	SetPrereleases(on bool)
	RolledBack() string
	CheckSelf(ctx context.Context) (*updateAvailable, error)
	CheckFallback(ctx context.Context, currentVersion string, prereleases bool) (*updateAvailable, error)
	Relaunch()
}

type defaultUpdateBackend struct {
	enabledOnce sync.Once
	selfEnabled bool
}

func (b *defaultUpdateBackend) SelfUpdateEnabled() bool {
	b.enabledOnce.Do(func() {
		b.selfEnabled = mygo.Updater.Enabled()
	})
	return b.selfEnabled
}

func (*defaultUpdateBackend) SetPrereleases(on bool) {
	mygo.Updater.SetPrereleases(on)
}

func (*defaultUpdateBackend) RolledBack() string {
	return strings.TrimSpace(mygo.Updater.RolledBack())
}

func (*defaultUpdateBackend) CheckSelf(ctx context.Context) (*updateAvailable, error) {
	up, err := mygo.Updater.Check(ctx)
	if err != nil || up == nil {
		return nil, err
	}
	ver := updatecheck.NormalizeVersion(up.Version)
	return &updateAvailable{
		Version:     ver,
		Notes:       strings.TrimSpace(strings.ReplaceAll(up.Notes, "\r\n", "\n")),
		URL:         updatecheck.ReleaseTagURL(updatecheck.DefaultRepo, ver),
		Date:        up.Date,
		Prerelease:  updatecheck.IsPrerelease(ver),
		SelfInstall: true,
		installFn:   up.Install,
	}, nil
}

func (*defaultUpdateBackend) CheckFallback(ctx context.Context, currentVersion string, prereleases bool) (*updateAvailable, error) {
	transport := netproxy.Transport().Clone()
	cli := &updatecheck.Client{
		HTTPClient: &http.Client{
			Transport: transport,
			Timeout:   15 * time.Second,
		},
		Repo: updatecheck.DefaultRepo,
	}
	rel, err := cli.CheckLatest(ctx, currentVersion, prereleases)
	if err != nil || rel == nil {
		return nil, err
	}
	return &updateAvailable{
		Version:     rel.Version,
		Notes:       rel.Notes,
		URL:         rel.URL,
		Date:        rel.PublishedAt,
		Prerelease:  rel.Prerelease,
		SelfInstall: false,
	}, nil
}

func (*defaultUpdateBackend) Relaunch() {
	mygo.App.Relaunch()
}

// updateController coordinates MyGo signed self-updates and the GitHub
// Releases fallback across all windows belonging to a Manager (or a standalone
// App instance in tests).
type updateController struct {
	mu            sync.Mutex
	backend       updateBackend
	status        updateStatus
	available     *updateAvailable
	downloaded    int64
	total         int64
	errText       string
	rolledBack    string
	checkCancel   context.CancelFunc
	installCancel context.CancelFunc
	bgTimer       *time.Timer
	bgScheduled   bool
	closed        bool
	now           func() time.Time
}

func newUpdateController(backend updateBackend) *updateController {
	if backend == nil {
		backend = &defaultUpdateBackend{}
	}
	return &updateController{
		backend: backend,
		now:     time.Now,
	}
}

func (u *updateController) snapshot() updateSnapshot {
	u.mu.Lock()
	defer u.mu.Unlock()
	var availCopy *updateAvailable
	if u.available != nil {
		cp := *u.available
		availCopy = &cp
	}
	return updateSnapshot{
		Status:      u.status,
		SelfEnabled: u.backend.SelfUpdateEnabled(),
		Available:   availCopy,
		Downloaded:  u.downloaded,
		Total:       u.total,
		ErrText:     u.errText,
		RolledBack:  u.rolledBack,
	}
}

func (u *updateController) setBackend(backend updateBackend) {
	if backend == nil {
		backend = &defaultUpdateBackend{}
	}
	u.mu.Lock()
	u.backend = backend
	u.mu.Unlock()
}

func (u *updateController) syncPrereleases(on bool) {
	u.mu.Lock()
	b := u.backend
	u.mu.Unlock()
	b.SetPrereleases(on)
}

func (u *updateController) captureStartupRollback() string {
	u.mu.Lock()
	b := u.backend
	u.mu.Unlock()
	ver := strings.TrimSpace(b.RolledBack())
	if ver == "" {
		return ""
	}
	u.mu.Lock()
	u.rolledBack = updatecheck.NormalizeVersion(ver)
	got := u.rolledBack
	u.mu.Unlock()
	return got
}

func (u *updateController) stop() {
	u.mu.Lock()
	u.closed = true
	if u.bgTimer != nil {
		u.bgTimer.Stop()
		u.bgTimer = nil
	}
	if u.checkCancel != nil {
		u.checkCancel()
		u.checkCancel = nil
	}
	if u.installCancel != nil {
		u.installCancel()
		u.installCancel = nil
	}
	u.mu.Unlock()
}

// App-level update methods (backing the Settings -> About panel).

func (a *App) updateCtrl() *updateController {
	if a.updater == nil {
		if a.host != nil && a.host.updater != nil {
			a.updater = a.host.updater
		} else {
			a.updater = newUpdateController(nil)
		}
	}
	return a.updater
}

func (a *App) notifyUpdateUI() {
	if a.host != nil {
		a.host.notifyAllWindowsChanged()
		return
	}
	a.runOnMain(func() {
		a.modelChanged()
	})
}

func (a *App) openGitHubStar() {
	a.openExternalURL(updatecheck.DefaultRepoURL)
}

func (a *App) openUpdateReleasePage() {
	snap := a.updateCtrl().snapshot()
	target := updatecheck.DefaultReleasesURL
	if snap.Available != nil && strings.TrimSpace(snap.Available.URL) != "" {
		target = snap.Available.URL
	}
	a.openExternalURL(target)
}

func (a *App) hasVisibleUpdateBadge() bool {
	snap := a.updateCtrl().snapshot()
	if snap.Status == updateStatusReadyToRestart {
		return true
	}
	if snap.Status == updateStatusAvailable && snap.Available != nil {
		skipped := ""
		if a.prefs != nil {
			skipped = a.prefs.SkippedUpdateVersion
		}
		return skipped == "" || updatecheck.CompareVersions(snap.Available.Version, skipped) != 0
	}
	return false
}

func (a *App) checkForUpdatesManual() {
	a.runUpdateCheck(true)
}

func (a *App) runUpdateCheck(manual bool) {
	u := a.updateCtrl()
	includePre := a.prefs != nil && a.prefs.UpdatePrereleases
	skipped := ""
	if a.prefs != nil {
		skipped = a.prefs.SkippedUpdateVersion
	}

	u.mu.Lock()
	if u.closed || u.status == updateStatusChecking || u.status == updateStatusDownloading || u.status == updateStatusReadyToRestart {
		u.mu.Unlock()
		return
	}
	prevStatus := u.status
	ctx, cancel := context.WithCancel(context.Background())
	u.checkCancel = cancel
	if manual {
		u.status = updateStatusChecking
		u.errText = ""
	}
	backend := u.backend
	nowFn := u.now
	u.mu.Unlock()

	if manual {
		a.notifyUpdateUI()
	}

	go func() {
		defer cancel()
		backend.SetPrereleases(includePre)

		var avail *updateAvailable
		var err error
		if backend.SelfUpdateEnabled() {
			avail, err = backend.CheckSelf(ctx)
			if errors.Is(err, mygo.ErrUpdatesDisabled) || isUpdateManifestMissing(err) {
				avail, err = backend.CheckFallback(ctx, Version, includePre)
			}
		} else {
			avail, err = backend.CheckFallback(ctx, Version, includePre)
		}

		checkedAt := nowFn().Unix()

		u.mu.Lock()
		if u.closed {
			u.mu.Unlock()
			return
		}
		u.checkCancel = nil
		if err != nil {
			if errors.Is(err, context.Canceled) {
				if manual {
					u.status = prevStatus
				}
				u.mu.Unlock()
				if manual {
					a.notifyUpdateUI()
				}
				return
			}
			if manual {
				u.status = updateStatusError
				u.errText = formatUpdateCheckError(err)
			}
			u.mu.Unlock()
			if manual {
				a.notifyUpdateUI()
			}
			return
		}

		var bgToastVersion string
		if avail == nil {
			u.available = nil
			u.errText = ""
			if manual || u.status == updateStatusAvailable {
				u.status = updateStatusUpToDate
			}
		} else {
			isSkipped := !manual && skipped != "" && updatecheck.CompareVersions(avail.Version, skipped) == 0
			if isSkipped {
				// Respect skipped version during silent background checks.
				u.available = nil
				u.errText = ""
			} else {
				u.available = avail
				u.errText = ""
				u.status = updateStatusAvailable
				if !manual {
					bgToastVersion = avail.Version
				}
			}
		}
		u.mu.Unlock()

		a.runOnMain(func() {
			if a.prefs != nil {
				a.prefs.LastUpdateCheck = checkedAt
				a.savePrefs()
			} else {
				a.notifyUpdateUI()
			}
			if bgToastVersion != "" {
				target := a
				if a.host != nil {
					if act := a.host.activeWindow(); act != nil {
						target = act
					}
				}
				target.showActionToast(
					fmt.Sprintf(tr("发现新版本 v%s", "Update v%s is available"), bgToastVersion),
					tr("查看", "View"),
					func() {
						target.openSettings(settingsTabAbout)
					},
				)
			}
		})
	}()
}

func (a *App) startInstallUpdate() {
	u := a.updateCtrl()
	u.mu.Lock()
	if u.closed || u.status != updateStatusAvailable || u.available == nil || !u.available.SelfInstall || u.available.installFn == nil {
		u.mu.Unlock()
		return
	}
	avail := *u.available
	ctx, cancel := context.WithCancel(context.Background())
	u.installCancel = cancel
	u.status = updateStatusDownloading
	u.downloaded = 0
	u.total = 0
	u.errText = ""
	u.mu.Unlock()

	a.notifyUpdateUI()

	go func() {
		defer cancel()
		var lastNotify time.Time
		err := avail.installFn(ctx, func(downloaded, total int64) {
			now := time.Now()
			shouldNotify := false
			u.mu.Lock()
			if !u.closed && u.status == updateStatusDownloading {
				u.downloaded = downloaded
				u.total = total
				if lastNotify.IsZero() || now.Sub(lastNotify) >= updateProgressThrottle || (total > 0 && downloaded >= total) {
					lastNotify = now
					shouldNotify = true
				}
			}
			u.mu.Unlock()
			if shouldNotify {
				a.notifyUpdateUI()
			}
		})

		u.mu.Lock()
		if u.closed {
			u.mu.Unlock()
			return
		}
		u.installCancel = nil
		if err != nil {
			u.status = updateStatusAvailable
			u.downloaded = 0
			u.total = 0
			if !errors.Is(err, context.Canceled) {
				u.errText = formatUpdateInstallError(err)
			}
			u.mu.Unlock()
			a.notifyUpdateUI()
			return
		}
		u.status = updateStatusReadyToRestart
		u.errText = ""
		if u.total > 0 {
			u.downloaded = u.total
		}
		u.mu.Unlock()
		a.notifyUpdateUI()
	}()
}

func (a *App) cancelUpdateDownload() {
	u := a.updateCtrl()
	u.mu.Lock()
	cancel := u.installCancel
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) skipAvailableUpdate() {
	u := a.updateCtrl()
	u.mu.Lock()
	if u.available == nil {
		u.mu.Unlock()
		return
	}
	ver := u.available.Version
	u.available = nil
	u.status = updateStatusIdle
	u.errText = ""
	u.mu.Unlock()

	if a.prefs != nil {
		a.prefs.SkippedUpdateVersion = ver
		a.savePrefs()
		return
	}
	a.notifyUpdateUI()
}

func (a *App) clearSkippedUpdate() {
	if a.prefs == nil || a.prefs.SkippedUpdateVersion == "" {
		return
	}
	a.prefs.SkippedUpdateVersion = ""
	a.savePrefs()
}

func (a *App) relaunchToApplyUpdate() {
	u := a.updateCtrl()
	u.mu.Lock()
	backend := u.backend
	u.mu.Unlock()

	if a.host != nil {
		for _, w := range append([]*App(nil), a.host.windows...) {
			if w != nil && !w.closed {
				w.flushPendingSave()
				w.persistSession()
			}
		}
	} else {
		a.flushPendingSave()
		a.persistSession()
	}
	backend.Relaunch()
}

func (m *Manager) initUpdatesOnReady() {
	if m.updater == nil {
		return
	}
	if m.prefs != nil {
		m.updater.syncPrereleases(m.prefs.UpdatePrereleases)
	}
	if rolledBack := m.updater.captureStartupRollback(); rolledBack != "" {
		if target := m.activeWindow(); target != nil {
			target.showActionToast(
				fmt.Sprintf(tr("已从异常版本 v%s 自动回滚", "Rolled back from failed update v%s"), rolledBack),
				tr("查看", "View"),
				func() {
					target.openSettings(settingsTabAbout)
				},
			)
		}
	}
	m.scheduleAutoUpdateCheck()
}

func (m *Manager) scheduleAutoUpdateCheck() {
	if m.headless || m.updater == nil || m.prefs == nil || !m.prefs.AutoCheckUpdates {
		return
	}
	u := m.updater
	u.mu.Lock()
	if u.closed || u.bgScheduled {
		u.mu.Unlock()
		return
	}
	u.bgScheduled = true
	nowFn := u.now
	u.bgTimer = time.AfterFunc(autoUpdateCheckDelay, func() {
		m.onMain(func() {
			if m.prefs == nil || !m.prefs.AutoCheckUpdates {
				return
			}
			if m.prefs.LastUpdateCheck > 0 && nowFn().Sub(time.Unix(m.prefs.LastUpdateCheck, 0)) < autoUpdateCheckInterval {
				return
			}
			if target := m.activeWindow(); target != nil {
				target.runUpdateCheck(false)
			}
		})
	})
	u.mu.Unlock()
}

func (m *Manager) notifyAllWindowsChanged() {
	for _, w := range m.windows {
		if w == nil || w.closed {
			continue
		}
		win := w
		win.runOnMain(func() {
			win.modelChanged()
		})
	}
}

func isUpdateManifestMissing(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, ": 404 ") || strings.HasSuffix(msg, ": 404")
}

func formatUpdateCheckError(err error) string {
	if errors.Is(err, updatecheck.ErrRateLimited) {
		return tr("GitHub API 请求过于频繁，请稍后再试。", "GitHub API rate limit reached. Please try again later.")
	}
	msg := strings.TrimSpace(err.Error())
	msg = strings.TrimPrefix(msg, "mygo: checking for updates: ")
	msg = strings.TrimPrefix(msg, "updatecheck: ")
	if len(msg) > 120 {
		msg = msg[:120] + "…"
	}
	return fmt.Sprintf(tr("检查更新失败：%s", "Update check failed: %s"), msg)
}

func formatUpdateInstallError(err error) string {
	msg := strings.TrimSpace(err.Error())
	msg = strings.TrimPrefix(msg, "mygo: ")
	if len(msg) > 120 {
		msg = msg[:120] + "…"
	}
	return fmt.Sprintf(tr("更新安装失败：%s", "Update install failed: %s"), msg)
}

func formatUpdateBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatLastUpdateCheck(ts int64, now time.Time) string {
	if ts <= 0 {
		return tr("尚未检查", "Never checked")
	}
	t := time.Unix(ts, 0)
	diff := now.Sub(t)
	if diff < 0 {
		diff = 0
	}
	switch {
	case diff < time.Minute:
		return tr("刚刚", "Just now")
	case diff < time.Hour:
		mins := int(diff / time.Minute)
		return fmt.Sprintf(tr("%d 分钟前", "%dm ago"), mins)
	case diff < 24*time.Hour:
		hours := int(diff / time.Hour)
		return fmt.Sprintf(tr("%d 小时前", "%dh ago"), hours)
	default:
		return t.Local().Format("2006-01-02 15:04")
	}
}
