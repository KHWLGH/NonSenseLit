package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRoundTripAndDefaults(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "sub", "prefs.json")}
	p, err := s.Load()
	if err != nil || p.Typewriter || p.Version != CurrentVersion {
		t.Fatalf("defaults %+v %v", p, err)
	}
	if !p.SidebarOpen || !p.ImageCopyExternal {
		t.Fatalf("expected SidebarOpen=true and ImageCopyExternal=true by default, got %+v", p)
	}
	if p.EffectiveTheme() != ThemeBungaku || p.EffectiveSidebarTab() != SidebarTabFiles ||
		p.EffectiveStartupAction() != StartupNewFile ||
		p.EffectiveImageInsertMode() != ImageInsertInPlace ||
		p.EffectiveImageAssetsStyle() != ImageAssetsSubdir ||
		p.EffectiveImageClipboardFallback() != ImageClipboardAssets {
		t.Fatalf("unexpected effective defaults: %+v", p)
	}

	p.Typewriter = true
	p.DrawAnnotations = true
	p.NoDim = true
	p.NoAutosave = true
	p.AutoSpace = true
	p.CodeNoWrap = true
	p.NoCodeAutoFormat = true
	p.NoDefaultTitle = true
	p.StartupAction = StartupReopenLast
	p.Keys = map[string]string{"palette": "Ctrl+P"}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	q, err := s.Load()
	if err != nil || !q.Typewriter || !q.DrawAnnotations || !q.NoDim || !q.NoAutosave ||
		!q.AutoSpace || !q.CodeNoWrap || !q.NoCodeAutoFormat || !q.NoDefaultTitle ||
		q.EffectiveStartupAction() != StartupReopenLast ||
		q.Keys["palette"] != "Ctrl+P" {
		t.Fatalf("loaded %+v %v", q, err)
	}
	if err := os.WriteFile(s.Path, []byte(`{"version": 9}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err == nil {
		t.Error("newer version accepted")
	}
}

func TestThemeSidebarStatusBarAndImagePolicyRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}

	// Partial JSON omitting bools must still default SidebarOpen and ImageCopyExternal to true.
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"theme":"midnight"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if p.Theme != ThemeMidnight || p.EffectiveTheme() != ThemeMidnight || !IsDarkTheme(p.EffectiveTheme()) {
		t.Fatalf("midnight theme mismatch: %+v", p)
	}
	if !p.SidebarOpen || !p.ImageCopyExternal {
		t.Fatalf("partial JSON did not default SidebarOpen/ImageCopyExternal to true: %+v", p)
	}

	// Explicit false values must persist cleanly across Save -> Load.
	p.Theme = ThemeNewsprint
	p.SidebarOpen = false
	p.SidebarTab = SidebarTabOutline
	p.StatusBarHidden = true
	p.ImageInsertMode = ImageInsertAssets
	p.ImageCopyExternal = false
	p.ImageAssetsStyle = ImageAssetsFilename
	p.ImageClipboardFallback = ImageClipboardSameDir
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != ThemeNewsprint || IsDarkTheme(got.EffectiveTheme()) {
		t.Fatalf("theme roundtrip = %q", got.Theme)
	}
	if !IsDarkTheme(ThemeMidnight) || !IsDarkTheme(ThemeGraphite) || IsDarkTheme(ThemeBungaku) || IsDarkTheme(ThemeNewsprint) {
		t.Fatalf("unexpected IsDarkTheme classification")
	}

	// Legacy theme aliases ("sepia" -> "newsprint", "mono" -> "graphite") migrate cleanly on load.
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{raw: ThemeSepia, want: ThemeNewsprint},
		{raw: ThemeMono, want: ThemeGraphite},
	} {
		if err := os.WriteFile(s.Path, []byte(`{"version":1,"theme":"`+tc.raw+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		migrated, err := s.Load()
		if err != nil || migrated.Theme != tc.want || migrated.EffectiveTheme() != tc.want {
			t.Fatalf("legacy theme %q -> (%q, %v), want %q", tc.raw, migrated.Theme, err, tc.want)
		}
	}
	if got.SidebarOpen || got.SidebarTab != SidebarTabOutline || got.EffectiveSidebarTab() != SidebarTabOutline || !got.StatusBarHidden {
		t.Fatalf("sidebar/statusbar roundtrip = %+v", got)
	}
	if got.ImageInsertMode != ImageInsertAssets || got.EffectiveImageInsertMode() != ImageInsertAssets ||
		got.ImageCopyExternal ||
		got.ImageAssetsStyle != ImageAssetsFilename || got.EffectiveImageAssetsStyle() != ImageAssetsFilename ||
		got.ImageClipboardFallback != ImageClipboardSameDir || got.EffectiveImageClipboardFallback() != ImageClipboardSameDir {
		t.Fatalf("image policy roundtrip = %+v", got)
	}

	// All 4 themes and all 3 asset styles validate and round-trip.
	for _, th := range Themes {
		if !IsValidTheme(th) {
			t.Fatalf("IsValidTheme(%q) = false", th)
		}
		got.Theme = th
		if err := s.Save(got); err != nil {
			t.Fatal(err)
		}
		reloaded, err := s.Load()
		if err != nil || reloaded.Theme != th || reloaded.EffectiveTheme() != th {
			t.Fatalf("theme %q failed roundtrip: %+v, %v", th, reloaded, err)
		}
	}
	for _, st := range ImageAssetsStyles {
		got.ImageAssetsStyle = st
		if err := s.Save(got); err != nil {
			t.Fatal(err)
		}
		reloaded, err := s.Load()
		if err != nil || reloaded.ImageAssetsStyle != st || reloaded.EffectiveImageAssetsStyle() != st {
			t.Fatalf("assets style %q failed roundtrip: %+v, %v", st, reloaded, err)
		}
	}

	// Unknown enum values normalize safely to defaults.
	badJSON := `{"version":1,"theme":"neon","sidebarTab":"graph","imageInsertMode":"cloud","imageAssetsStyle":"weird","imageClipboardFallback":"tmp"}`
	if err := os.WriteFile(s.Path, []byte(badJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	sanitized, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if sanitized.Theme != "" || sanitized.EffectiveTheme() != ThemeBungaku ||
		sanitized.SidebarTab != "" || sanitized.EffectiveSidebarTab() != SidebarTabFiles ||
		sanitized.ImageInsertMode != "" || sanitized.EffectiveImageInsertMode() != ImageInsertInPlace ||
		sanitized.ImageAssetsStyle != "" || sanitized.EffectiveImageAssetsStyle() != ImageAssetsSubdir ||
		sanitized.ImageClipboardFallback != "" || sanitized.EffectiveImageClipboardFallback() != ImageClipboardAssets {
		t.Fatalf("invalid enum values were not normalized: %+v", sanitized)
	}
}

func TestRecentProjectsAndProjectSessions(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	projA := filepath.Join(t.TempDir(), "ProjectA")
	projB := filepath.Join(t.TempDir(), "ProjectB")

	p := Default()
	p.AddRecentProject("relative/ignored")
	if len(p.RecentProjects) != 0 || p.LastProject != "" {
		t.Fatalf("relative path should be ignored: %+v", p)
	}
	p.AddRecentProject(projA)
	p.AddRecentProject(projB)
	p.AddRecentProject(projA) // moves projA back to front without duplicating
	if !slices.Equal(p.RecentProjects, []string{filepath.Clean(projA), filepath.Clean(projB)}) || p.LastProject != filepath.Clean(projA) {
		t.Fatalf("recent projects = %v, last = %q", p.RecentProjects, p.LastProject)
	}

	p.SetProjectSession(projA, ProjectSession{
		LastDoc:      "./notes/chapter1.md",
		SidebarOpen:  false,
		SidebarTab:   SidebarTabOutline,
		ExpandedDirs: []string{"notes", "notes/", "../escape", "archive/2026"},
	})
	p.SetProjectSession(projB, ProjectSession{
		LastDoc:     "../escape.md",
		SidebarOpen: true,
		SidebarTab:  "bogus",
	})

	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	sessA, ok := loaded.ProjectSessionOf(projA)
	if !ok || sessA.LastDoc != "notes/chapter1.md" || sessA.SidebarOpen || sessA.SidebarTab != SidebarTabOutline ||
		!slices.Equal(sessA.ExpandedDirs, []string{"notes", "archive/2026"}) {
		t.Fatalf("sessA = %+v, ok=%v", sessA, ok)
	}
	sessB, ok := loaded.ProjectSessionOf(projB)
	if !ok || sessB.LastDoc != "" || !sessB.SidebarOpen || sessB.EffectiveSidebarTab() != SidebarTabFiles {
		t.Fatalf("sessB = %+v, ok=%v", sessB, ok)
	}

	// Missing project returns safe default session (SidebarOpen=true).
	miss, ok := loaded.ProjectSessionOf(filepath.Join(t.TempDir(), "Unknown"))
	if ok || !miss.SidebarOpen || miss.EffectiveSidebarTab() != SidebarTabFiles {
		t.Fatalf("missing session = %+v, ok=%v", miss, ok)
	}

	// Partial ProjectSession JSON without sidebarOpen defaults to true.
	var partial ProjectSession
	if err := json.Unmarshal([]byte(`{"lastDoc":"README.md"}`), &partial); err != nil {
		t.Fatal(err)
	}
	if !partial.SidebarOpen || partial.LastDoc != "README.md" {
		t.Fatalf("partial ProjectSession = %+v", partial)
	}

	// Cap at MaxRecentProjects.
	base := t.TempDir()
	for i := 0; i < MaxRecentProjects+5; i++ {
		loaded.AddRecentProject(filepath.Join(base, "p", string(rune('a'+i))))
	}
	if len(loaded.RecentProjects) != MaxRecentProjects {
		t.Fatalf("RecentProjects len = %d; want %d", len(loaded.RecentProjects), MaxRecentProjects)
	}

	loaded.RemoveRecentProject(loaded.LastProject)
	if loaded.LastProject != "" || len(loaded.RecentProjects) != MaxRecentProjects-1 {
		t.Fatalf("RemoveRecentProject failed: last=%q len=%d", loaded.LastProject, len(loaded.RecentProjects))
	}
}

func TestDefaultConfigDirEnvOverride(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "custom-home")
	t.Setenv("NONSENSELIT_HOME", custom)
	got, err := DefaultConfigDir()
	if err != nil || got != filepath.Clean(custom) {
		t.Fatalf("DefaultConfigDir = (%q, %v); want (%q, nil)", got, err, filepath.Clean(custom))
	}
}

func TestMinimapDefaultAndRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p, err := s.Load()
	if err != nil || p.Minimap {
		t.Fatalf("minimap default = %v, %v", p.Minimap, err)
	}
	p.Minimap = true
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	q, err := s.Load()
	if err != nil || !q.Minimap {
		t.Fatalf("minimap did not round-trip: %v, %v", q.Minimap, err)
	}
}

func TestReadingPreferencesDefaultsAndRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p, _ := s.Load()
	if p.ReadingSize() != 16 || p.ReadingLine() != 1.625 {
		t.Fatal("reading defaults")
	}
	p.FontSize, p.LineHeight, p.NoAutoPair = 22, 1.9, true
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	q, err := s.Load()
	if err != nil || q.FontSize != 22 || q.LineHeight != 1.9 || !q.NoAutoPair {
		t.Fatal(q, err)
	}
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"fontSize":9999,"lineHeight":-2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	q, err = s.Load()
	if err != nil || q.ReadingSize() != 16 || q.ReadingLine() != 1.625 {
		t.Fatal("invalid reading values", q, err)
	}
}

func TestFontAndPageWidth(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p := Default()
	p.Font, p.Page = "serif", "wide"
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil || got.BodyFamily() == "" || got.Column() != 1040 || got.FullWidth() {
		t.Fatal(got, err)
	}
	got.Page = "full"
	if err := store.Save(got); err != nil {
		t.Fatal(err)
	}
	got, err = store.Load()
	if err != nil || got.Page != "full" || !got.FullWidth() || got.Column() != 0 {
		t.Fatal("full width round-trip", got, err)
	}
	got.Font, got.Page = "comic", "huge"
	if err := store.Save(got); err != nil {
		t.Fatal(err)
	}
	if got.Font != "" || got.Page != "" || got.BodyFamily() != "" || got.Column() != 0 || got.FullWidth() {
		t.Fatal("unknown choices fall back to the defaults")
	}
}

func TestMaxHeightNormalizeAndRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p := Default()
	p.CodeMaxHeight, p.ImageMaxHeight = 360, 480
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got.CodeMaxHeight != 360 || got.ImageMaxHeight != 480 {
		t.Fatalf("roundtrip = %+v, err=%v", got, err)
	}

	if err := os.WriteFile(s.Path, []byte(`{"version":1,"codeMaxHeight":-50,"imageMaxHeight":9999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sanitized, err := s.Load()
	if err != nil || sanitized.CodeMaxHeight != 0 || sanitized.ImageMaxHeight != 2000 {
		t.Fatalf("sanitized = %+v, err=%v", sanitized, err)
	}
}

func TestPageZoomDefaultsStepAndRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if p.PageZoom != 0 || p.Zoom() != DefaultPageZoom {
		t.Fatalf("default zoom = (%v, %v); want (0, %v)", p.PageZoom, p.Zoom(), DefaultPageZoom)
	}

	if got := NormalizePageZoom(0); got != DefaultPageZoom {
		t.Fatalf("NormalizePageZoom(0) = %v; want 1", got)
	}
	if got := NormalizePageZoom(0.2); got != MinPageZoom {
		t.Fatalf("NormalizePageZoom(0.2) = %v; want %v", got, MinPageZoom)
	}
	if got := NormalizePageZoom(4.5); got != MaxPageZoom {
		t.Fatalf("NormalizePageZoom(4.5) = %v; want %v", got, MaxPageZoom)
	}

	if got := StepPageZoom(1.0, 1); got != 1.1 {
		t.Fatalf("StepPageZoom(1.0, +1) = %v; want 1.1", got)
	}
	if got := StepPageZoom(1.0, -1); got != 0.9 {
		t.Fatalf("StepPageZoom(1.0, -1) = %v; want 0.9", got)
	}
	if got := StepPageZoom(1.25, 1); got != 1.3 {
		t.Fatalf("StepPageZoom(1.25, +1) = %v; want 1.3", got)
	}
	if got := StepPageZoom(1.25, -1); got != 1.2 {
		t.Fatalf("StepPageZoom(1.25, -1) = %v; want 1.2", got)
	}
	if got := StepPageZoom(MaxPageZoom, 1); got != MaxPageZoom {
		t.Fatalf("StepPageZoom(max, +1) = %v; want %v", got, MaxPageZoom)
	}
	if got := StepPageZoom(MinPageZoom, -1); got != MinPageZoom {
		t.Fatalf("StepPageZoom(min, -1) = %v; want %v", got, MinPageZoom)
	}

	p.PageZoom = 1.3
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Load()
	if err != nil || loaded.PageZoom != 1.3 || loaded.Zoom() != 1.3 {
		t.Fatalf("loaded = %+v, err=%v", loaded, err)
	}

	// Default 1.0 normalizes to 0 and is omitted from prefs.json.
	loaded.PageZoom = DefaultPageZoom
	if err := s.Save(loaded); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PageZoom != 0 || strings.Contains(string(raw), "pageZoom") {
		t.Fatalf("default 100%% zoom should be omitted from json: %s", raw)
	}

	// Out-of-range JSON values clamp cleanly on load.
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"pageZoom":9.9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	clamped, err := s.Load()
	if err != nil || clamped.Zoom() != MaxPageZoom {
		t.Fatalf("clamped high = %+v, err=%v", clamped, err)
	}
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"pageZoom":0.1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	clamped, err = s.Load()
	if err != nil || clamped.Zoom() != MinPageZoom {
		t.Fatalf("clamped low = %+v, err=%v", clamped, err)
	}
}

func TestSidebarDensityAndWidthPrefs(t *testing.T) {
	if DefaultSidebarWidth != 230 || MinSidebarWidth != 180 || MaxSidebarWidth != 480 {
		t.Fatalf("sidebar bounds = %v–%v default %v", MinSidebarWidth, MaxSidebarWidth, DefaultSidebarWidth)
	}
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p, err := s.Load()
	if err != nil || p.SidebarRowHeight() != 32 || p.EffectiveSidebarWidth() != DefaultSidebarWidth {
		t.Fatalf("defaults: %+v err=%v", p, err)
	}
	for _, tc := range []struct {
		density string
		want    float32
	}{
		{"compact", 28},
		{"", 32},
		{"comfortable", 40},
	} {
		p.SidebarDensity = tc.density
		if err := s.Save(p); err != nil {
			t.Fatal(err)
		}
		got, err := s.Load()
		if err != nil || got.SidebarDensity != tc.density || got.SidebarRowHeight() != tc.want {
			t.Fatalf("density %q: got %+v height=%v err=%v", tc.density, got, got.SidebarRowHeight(), err)
		}
	}
	p.SidebarDensity = "giant"
	p.SidebarWidth = 310.4
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got.SidebarDensity != "" || got.SidebarWidth != 310 || got.EffectiveSidebarWidth() != 310 {
		t.Fatalf("round-trip: %+v err=%v", got, err)
	}
	got.SidebarWidth = DefaultSidebarWidth
	if err := s.Save(got); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sidebarWidth") {
		t.Fatalf("default sidebar width should be omitted, got:\n%s", data)
	}
	got.SidebarWidth = 40
	if err := s.Save(got); err != nil {
		t.Fatal(err)
	}
	clamped, err := s.Load()
	if err != nil || clamped.EffectiveSidebarWidth() != MinSidebarWidth {
		t.Fatalf("min clamp: %+v err=%v", clamped, err)
	}
	clamped.SidebarWidth = 900
	if err := s.Save(clamped); err != nil {
		t.Fatal(err)
	}
	clamped, err = s.Load()
	if err != nil || clamped.EffectiveSidebarWidth() != MaxSidebarWidth {
		t.Fatalf("max clamp: %+v err=%v", clamped, err)
	}
	if NormalizeSidebarWidth(0) != DefaultSidebarWidth || NormalizeSidebarWidth(-3) != DefaultSidebarWidth {
		t.Fatal("non-positive width did not fall back to the default")
	}
}

func TestPaperPresetCopyPlainTextLineEndingAndLanguage(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	for _, preset := range PaperPresets {
		if !IsValidPaperPreset(preset) {
			t.Fatalf("IsValidPaperPreset(%q) = false", preset)
		}
		p := Default()
		p.PaperPreset = preset
		if err := s.Save(p); err != nil {
			t.Fatal(err)
		}
		got, err := s.Load()
		if err != nil || got.PaperPreset != preset {
			t.Fatalf("preset %q round-trip: got %q, err=%v", preset, got.PaperPreset, err)
		}
	}
	if IsValidPaperPreset("neon") {
		t.Fatal("IsValidPaperPreset accepted unknown preset")
	}

	p := Default()
	p.CopyPlainText = true
	p.LineEnding = "crlf"
	p.Language = "zh-Hant"
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || !got.CopyPlainText || got.LineEnding != "crlf" || got.Language != "zh-Hant" {
		t.Fatalf("roundtrip = %+v, err=%v", got, err)
	}

	if err := os.WriteFile(s.Path, []byte(`{"version":1,"paperPreset":"neon","lineEnding":"cr","language":"fr"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sanitized, err := s.Load()
	if err != nil || sanitized.PaperPreset != "" || sanitized.LineEnding != "" || sanitized.Language != "" {
		t.Fatalf("sanitized = %+v, err=%v", sanitized, err)
	}
}

func TestUpdatePrefsDefaultsAndRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	p, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !p.AutoCheckUpdates || p.UpdatePrereleases || p.UpdateMirrorURL != "" || !p.UpdateMirrorFallback || p.SkippedUpdateVersion != "" || p.LastUpdateCheck != 0 {
		t.Fatalf("unexpected defaults: %+v", p)
	}

	// Legacy prefs.json omitting autoCheckUpdates and updateMirrorFallback defaults both to true.
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"lastUpdateCheck":-10}`), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy, err := s.Load()
	if err != nil || !legacy.AutoCheckUpdates || !legacy.UpdateMirrorFallback || legacy.LastUpdateCheck != 0 {
		t.Fatalf("legacy load = %+v, err=%v", legacy, err)
	}

	// Explicit false and full fields round-trip cleanly.
	legacy.AutoCheckUpdates = false
	legacy.UpdatePrereleases = true
	legacy.UpdateMirrorURL = "  https://mirror.example.com/  "
	legacy.UpdateMirrorFallback = false
	legacy.SkippedUpdateVersion = " 0.2.0-beta.1 "
	legacy.LastUpdateCheck = 1765000000
	if err := s.Save(legacy); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.AutoCheckUpdates || !got.UpdatePrereleases || got.UpdateMirrorURL != "https://mirror.example.com/" || got.UpdateMirrorFallback || got.SkippedUpdateVersion != "0.2.0-beta.1" || got.LastUpdateCheck != 1765000000 {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
}
