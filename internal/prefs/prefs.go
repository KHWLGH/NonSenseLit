// Package prefs keeps NonSenseLit's user preferences and per-project session
// state in prefs.json inside the user's configuration directory (never inside
// user project folders). The package has no dependency on the UI toolkit.
package prefs

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
)

// CurrentVersion is the version of prefs.json this NonSenseLit writes.
const CurrentVersion = 1

// Config directory and file naming constants.
const (
	AppDirName        = "NonSenseLit"
	PrefsFileName     = "prefs.json"
	MaxRecentProjects = 12
)

// DefaultConfigDir returns NonSenseLit's configuration directory, respecting
// NONSENSELIT_HOME when set (for development and isolated testing) and falling
// back to os.UserConfigDir()/NonSenseLit.
func DefaultConfigDir() (string, error) {
	if home := strings.TrimSpace(os.Getenv("NONSENSELIT_HOME")); home != "" {
		return filepath.Clean(home), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, AppDirName), nil
}

// Page zoom bounds and discrete keyboard/menu step (10%).
const (
	MinPageZoom     float32 = 0.50
	MaxPageZoom     float32 = 2.00
	DefaultPageZoom float32 = 1.00
	PageZoomStep    float32 = 0.10
)

// File/outline sidebar width bounds and default in DIPs; 0 in prefs.json means
// DefaultSidebarWidth.
const (
	MinSidebarWidth     float32 = 180
	MaxSidebarWidth     float32 = 480
	DefaultSidebarWidth float32 = 230
)

// Built-in NonSenseLit theme identifiers (2 light + 2 dark, zero overlap).
// Legacy IDs ("sepia", "mono") are retained as migration aliases via NormalizeTheme.
const (
	ThemeBungaku   = "bungaku"   // default light: cool white paper + carbon ink + cobalt accent
	ThemeMidnight  = "midnight"  // dark: ink-black + cool white + electric blue
	ThemeNewsprint = "newsprint" // light low-glare: dry ash-newsprint + charcoal + crimson
	ThemeGraphite  = "graphite"  // dark matte: pencil graphite slate + pure monochrome inversion

	ThemeSepia = "sepia" // legacy alias -> ThemeNewsprint
	ThemeMono  = "mono"  // legacy alias -> ThemeGraphite
)

// Startup action values when NonSenseLit launches without a file argument.
const (
	// StartupNewFile opens a fresh in-memory untitled draft (Typora default).
	StartupNewFile = ""
	// StartupReopenLast reopens LastFile if it still exists on disk.
	StartupReopenLast = "reopen-last"
)

// Left sidebar tabs.
const (
	SidebarTabFiles   = "files"
	SidebarTabOutline = "outline"
)

// Dual image management policy values.
const (
	// ImageInsertInPlace references project-internal local images in place via
	// relative paths without copying.
	ImageInsertInPlace = "in-place"
	// ImageInsertAssets copies inserted images into the configured assets folder.
	ImageInsertAssets = "assets"

	// ImageAssetsSubdir stores copied assets in ./assets beside the Markdown file.
	ImageAssetsSubdir = "assets"
	// ImageAssetsFilename stores copied assets in ${filename}.assets beside the Markdown file.
	ImageAssetsFilename = "filename.assets"
	// ImageAssetsRoot stores copied assets in /assets at the project root.
	ImageAssetsRoot = "root-assets"

	// ImageClipboardAssets saves pasted screenshots using ImageAssetsStyle.
	ImageClipboardAssets = "assets"
	// ImageClipboardSameDir saves pasted screenshots directly beside the Markdown file.
	ImageClipboardSameDir = "same-dir"
)

// ProjectSession remembers per-project UI state inside prefs.json (never inside
// the user's project folder).
type ProjectSession struct {
	LastDoc      string   `json:"lastDoc,omitempty"`
	SidebarOpen  bool     `json:"sidebarOpen"`
	SidebarTab   string   `json:"sidebarTab,omitempty"`
	ExpandedDirs []string `json:"expandedDirs,omitempty"`
}

// DefaultProjectSession returns the initial session for a newly opened project
// folder: sidebar open on the Files tab.
func DefaultProjectSession() ProjectSession {
	return ProjectSession{
		SidebarOpen: true,
		SidebarTab:  SidebarTabFiles,
	}
}

// EffectiveSidebarTab returns SidebarTabOutline when s.SidebarTab is "outline",
// otherwise SidebarTabFiles.
func (s ProjectSession) EffectiveSidebarTab() string {
	if s.SidebarTab == SidebarTabOutline {
		return SidebarTabOutline
	}
	return SidebarTabFiles
}

// UnmarshalJSON defaults SidebarOpen to true when omitted from JSON while
// honoring explicit false values.
func (s *ProjectSession) UnmarshalJSON(data []byte) error {
	type alias ProjectSession
	aux := alias{SidebarOpen: true}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*s = ProjectSession(aux)
	return nil
}

// Prefs are NonSenseLit's persistent user preferences and session state.
type Prefs struct {
	Version int `json:"version"`

	// Writing & typography preferences.
	FontSize   float32 `json:"fontSize,omitempty"`
	LineHeight float32 `json:"lineHeight,omitempty"`
	// PageZoom scales the entire document page proportionally (0.50–2.00);
	// 0 means 100% (DefaultPageZoom).
	PageZoom float32 `json:"pageZoom,omitempty"`
	// NoAutosave disables background automatic saving so edits stay in memory
	// until explicitly saved or confirmed when closing.
	NoAutosave bool `json:"noAutosave,omitempty"`
	// LineEnding selects the line terminator written to Markdown files:
	// "" (auto: preserve each existing file's style, defaulting to LF for new files),
	// "lf" (always \n), or "crlf" (always \r\n).
	LineEnding string `json:"lineEnding,omitempty"`
	NoAutoPair bool   `json:"noAutoPair,omitempty"`
	// NoDefaultTitle starts newly created blank documents with an empty
	// paragraph instead of a default H1 page title.
	NoDefaultTitle bool `json:"noDefaultTitle,omitempty"`
	// AutoSpace puts a space between Chinese and Latin text as it is typed.
	AutoSpace bool `json:"autoSpace,omitempty"`
	// CopyPlainText strips Markdown formatting and omits external HTML/Markdown
	// pasteboard formats on standard copy while keeping internal fragment copy.
	CopyPlainText bool `json:"copyPlainText,omitempty"`
	// CodeNoWrap disables soft wrapping in code blocks by default so long
	// lines scroll horizontally instead.
	CodeNoWrap bool `json:"codeNoWrap,omitempty"`
	// NoCodeAutoFormat disables automatic formatting when pasting into a code block.
	NoCodeAutoFormat bool `json:"noCodeAutoFormat,omitempty"`
	// CodeMaxHeight and ImageMaxHeight cap the display height (DIP) of long
	// code blocks and images in the editor with internal scrolling; 0 means full height.
	CodeMaxHeight  float32 `json:"codeMaxHeight,omitempty"`
	ImageMaxHeight float32 `json:"imageMaxHeight,omitempty"`
	// RecentCommands are the command palette's commands used last, latest first.
	RecentCommands []string `json:"recentCommands,omitempty"`
	// Language is the interface's language, "zh-Hans", "zh-Hant" or "en"; "" follows
	// the system.
	Language string `json:"language,omitempty"`
	// Font is the body text's typeface, one of Fonts ("" the system's);
	// Page the text column's width, one of Pages ("" the standard 820).
	Font              string `json:"font,omitempty"`
	Page              string `json:"page,omitempty"`
	PaperPreset       string `json:"paperPreset,omitempty"`
	PreferPresetPaper bool   `json:"preferPresetPaper,omitempty"`
	SidebarDensity    string `json:"sidebarDensity,omitempty"`
	// Typewriter keeps the line being written in the middle of the page.
	Typewriter bool `json:"typewriter,omitempty"`
	// DrawAnnotations lets the hand-drawn marks in view draw themselves,
	// one after another, when a document opens.
	DrawAnnotations bool `json:"drawAnnotations,omitempty"`
	// NoDim keeps the other paragraphs bright in focus mode, which fades
	// them by default.
	NoDim bool `json:"noDim,omitempty"`
	// Minimap shows a scaled overview of the document at the editor's right
	// edge, with a viewport thumb for navigation.
	Minimap bool `json:"minimap,omitempty"`
	// Keys rebind commands, by their IDs, to shortcuts written as
	// "Ctrl+Shift+K"; a command left out keeps its default.
	Keys map[string]string `json:"keys,omitempty"`

	// StartupAction controls what happens when NonSenseLit launches with no
	// file argument: "" (StartupNewFile, Typora default: open blank untitled
	// draft) or "reopen-last" (reopen LastFile if it exists).
	StartupAction string `json:"startupAction,omitempty"`

	// NonSenseLit editorial UI preferences.
	// Theme selects the active visual theme: "bungaku" (default), "midnight",
	// "newsprint", or "graphite" (legacy "sepia"/"mono" migrate automatically).
	Theme string `json:"theme,omitempty"`
	// LastLightTheme remembers the preferred light theme ("bungaku" or "newsprint")
	// and LastDarkTheme remembers the preferred dark theme ("midnight" or "graphite")
	// so the top-bar Light/Dark toggle flips cleanly between the user's chosen pair.
	LastLightTheme string `json:"lastLightTheme,omitempty"`
	LastDarkTheme  string `json:"lastDarkTheme,omitempty"`
	// SidebarOpen controls whether the left Files/Outline sidebar is open in
	// project mode (defaults to true via Default/Load).
	SidebarOpen bool `json:"sidebarOpen"`
	// SidebarTab selects the active left sidebar tab: "files" (default) or "outline".
	SidebarTab string `json:"sidebarTab,omitempty"`
	// SidebarWidth is the docked left sidebar width in DIPs. 0 uses DefaultSidebarWidth.
	SidebarWidth float32 `json:"sidebarWidth,omitempty"`
	// StatusBarHidden hides the bottom status bar when true.
	StatusBarHidden bool `json:"statusBarHidden,omitempty"`

	// Dual Image Management policy.
	// ImageInsertMode is "in-place" (default) or "assets".
	ImageInsertMode string `json:"imageInsertMode,omitempty"`
	// ImageCopyExternal automatically copies local images located outside the
	// active project folder into assets when ImageInsertMode is "in-place"
	// so links do not break (defaults to true via Default/Load).
	ImageCopyExternal bool `json:"imageCopyExternal"`
	// ImageAssetsStyle selects where copied images are stored: "assets" (./assets),
	// "filename.assets" (${filename}.assets), or "root-assets" (/assets at project root).
	ImageAssetsStyle string `json:"imageAssetsStyle,omitempty"`
	// ImageClipboardFallback selects where pasted screenshots are saved when
	// ImageInsertMode is "in-place": "assets" (uses ImageAssetsStyle) or "same-dir".
	ImageClipboardFallback string `json:"imageClipboardFallback,omitempty"`

	// Software update preferences (persisted only in user config dir).
	// AutoCheckUpdates checks for new versions in the background after launch
	// (defaults to true via Default/Load).
	AutoCheckUpdates     bool   `json:"autoCheckUpdates"`
	UpdatePrereleases    bool   `json:"updatePrereleases,omitempty"`
	UpdateMirrorURL      string `json:"updateMirrorUrl,omitempty"`
	UpdateMirrorFallback bool   `json:"updateMirrorFallback"`
	SkippedUpdateVersion string `json:"skippedUpdateVersion,omitempty"`
	LastUpdateCheck      int64  `json:"lastUpdateCheck,omitempty"`

	// Session / Recent Documents & Projects (persisted only in user config dir).
	LastFile        string                    `json:"lastFile,omitempty"`
	RecentFiles     []string                  `json:"recentFiles,omitempty"`
	LastProject     string                    `json:"lastProject,omitempty"`
	RecentProjects  []string                  `json:"recentProjects,omitempty"`
	ProjectSessions map[string]ProjectSession `json:"projectSessions,omitempty"`
}

// Default returns a fresh Prefs initialized with NonSenseLit's defaults
// (SidebarOpen: true, ImageCopyExternal: true, AutoCheckUpdates: true,
// UpdateMirrorFallback: true).
func Default() *Prefs {
	return &Prefs{
		Version:              CurrentVersion,
		SidebarOpen:          true,
		ImageCopyExternal:    true,
		AutoCheckUpdates:     true,
		UpdateMirrorFallback: true,
	}
}

// UnmarshalJSON defaults SidebarOpen, ImageCopyExternal, AutoCheckUpdates, and
// UpdateMirrorFallback to true when omitted from JSON while honoring explicit
// false values.
func (p *Prefs) UnmarshalJSON(data []byte) error {
	type alias Prefs
	aux := alias{
		SidebarOpen:          true,
		ImageCopyExternal:    true,
		AutoCheckUpdates:     true,
		UpdateMirrorFallback: true,
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*p = Prefs(aux)
	return nil
}

// Store reads and writes prefs.json.
type Store struct{ Path string }

// Load reads the preferences; when the file does not yet exist, Load returns
// Default(). A newer or invalid version is refused rather than overwritten.
func (s Store) Load() (*Prefs, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return nil, err
	}
	var p Prefs
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("prefs: %w", err)
	}
	if p.Version > CurrentVersion || p.Version < 1 {
		return nil, fmt.Errorf("prefs: unsupported version %d", p.Version)
	}
	p.normalize()
	return &p, nil
}

// Save writes the preferences atomically.
func (s Store) Save(p *Prefs) error {
	if p == nil {
		p = Default()
	}
	p.normalize()
	p.Version = CurrentVersion
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.Path, append(data, '\n'), 0o644)
}

// NormalizeTheme maps canonical and legacy theme IDs ("sepia" -> "newsprint",
// "mono" -> "graphite") to a canonical theme identifier, or "" if unknown.
func NormalizeTheme(id string) string {
	switch id {
	case ThemeBungaku, ThemeMidnight, ThemeNewsprint, ThemeGraphite:
		return id
	case ThemeSepia:
		return ThemeNewsprint
	case ThemeMono:
		return ThemeGraphite
	default:
		return ""
	}
}

// EffectiveTheme returns the active canonical theme name, defaulting to ThemeBungaku.
func (p *Prefs) EffectiveTheme() string {
	if p != nil {
		if norm := NormalizeTheme(p.Theme); norm != "" {
			return norm
		}
	}
	return ThemeBungaku
}

// IsValidTheme reports whether id is a supported NonSenseLit theme name
// (including legacy migration aliases).
func IsValidTheme(id string) bool {
	return NormalizeTheme(id) != ""
}

// IsDarkTheme reports whether theme is a dark appearance theme.
func IsDarkTheme(theme string) bool {
	norm := NormalizeTheme(theme)
	return norm == ThemeMidnight || norm == ThemeGraphite
}

// EffectiveStartupAction returns StartupReopenLast when explicitly configured,
// otherwise StartupNewFile (Typora default: open blank untitled draft).
func (p *Prefs) EffectiveStartupAction() string {
	if p != nil && p.StartupAction == StartupReopenLast {
		return StartupReopenLast
	}
	return StartupNewFile
}

// EffectiveSidebarTab returns SidebarTabOutline when set to "outline",
// otherwise SidebarTabFiles.
func (p *Prefs) EffectiveSidebarTab() string {
	if p != nil && p.SidebarTab == SidebarTabOutline {
		return SidebarTabOutline
	}
	return SidebarTabFiles
}

// EffectiveImageInsertMode returns ImageInsertAssets when set to "assets",
// otherwise ImageInsertInPlace.
func (p *Prefs) EffectiveImageInsertMode() string {
	if p != nil && p.ImageInsertMode == ImageInsertAssets {
		return ImageInsertAssets
	}
	return ImageInsertInPlace
}

// EffectiveImageAssetsStyle returns the active assets folder style, defaulting
// to ImageAssetsSubdir ("assets").
func (p *Prefs) EffectiveImageAssetsStyle() string {
	if p != nil && slices.Contains(ImageAssetsStyles, p.ImageAssetsStyle) {
		return p.ImageAssetsStyle
	}
	return ImageAssetsSubdir
}

// EffectiveImageClipboardFallback returns ImageClipboardSameDir when set to
// "same-dir", otherwise ImageClipboardAssets ("assets").
func (p *Prefs) EffectiveImageClipboardFallback() string {
	if p != nil && p.ImageClipboardFallback == ImageClipboardSameDir {
		return ImageClipboardSameDir
	}
	return ImageClipboardAssets
}

// AddRecentProject records dir at the front of RecentProjects, deduplicating
// existing entries, capping the list at MaxRecentProjects, and updating
// LastProject. Non-absolute or empty paths are ignored.
func (p *Prefs) AddRecentProject(dir string) {
	if p == nil {
		return
	}
	clean, ok := cleanAbsProjectPath(dir)
	if !ok {
		return
	}
	out := make([]string, 0, min(len(p.RecentProjects)+1, MaxRecentProjects))
	out = append(out, clean)
	for _, existing := range p.RecentProjects {
		c, valid := cleanAbsProjectPath(existing)
		if !valid || sameProjectPath(c, clean) {
			continue
		}
		out = append(out, c)
		if len(out) >= MaxRecentProjects {
			break
		}
	}
	p.RecentProjects = out
	p.LastProject = clean
}

// RemoveRecentProject removes dir from RecentProjects (and clears LastProject
// if it matched dir).
func (p *Prefs) RemoveRecentProject(dir string) {
	if p == nil {
		return
	}
	clean, ok := cleanAbsProjectPath(dir)
	if !ok {
		return
	}
	var out []string
	for _, existing := range p.RecentProjects {
		c, valid := cleanAbsProjectPath(existing)
		if !valid || sameProjectPath(c, clean) {
			continue
		}
		out = append(out, c)
	}
	p.RecentProjects = out
	if sameProjectPath(p.LastProject, clean) {
		p.LastProject = ""
	}
}

// ProjectSessionOf returns the stored session for project folder dir. When no
// session exists yet, it returns DefaultProjectSession() and false.
func (p *Prefs) ProjectSessionOf(dir string) (ProjectSession, bool) {
	if p == nil || len(p.ProjectSessions) == 0 {
		return DefaultProjectSession(), false
	}
	clean, ok := cleanAbsProjectPath(dir)
	if !ok {
		return DefaultProjectSession(), false
	}
	if sess, found := p.ProjectSessions[clean]; found {
		return sess, true
	}
	if runtime.GOOS == "windows" {
		for k, sess := range p.ProjectSessions {
			if sameProjectPath(k, clean) {
				return sess, true
			}
		}
	}
	return DefaultProjectSession(), false
}

// SetProjectSession stores a normalized ProjectSession for project folder dir.
func (p *Prefs) SetProjectSession(dir string, sess ProjectSession) {
	if p == nil {
		return
	}
	clean, ok := cleanAbsProjectPath(dir)
	if !ok {
		return
	}
	if p.ProjectSessions == nil {
		p.ProjectSessions = make(map[string]ProjectSession)
	}
	if runtime.GOOS == "windows" {
		for k := range p.ProjectSessions {
			if k != clean && sameProjectPath(k, clean) {
				delete(p.ProjectSessions, k)
			}
		}
	}
	p.ProjectSessions[clean] = normalizeProjectSession(sess)
}

func (p *Prefs) ReadingSize() float32 {
	if p.FontSize >= 12 && p.FontSize <= 28 {
		return p.FontSize
	}
	return 16
}

func (p *Prefs) ReadingLine() float32 {
	if p.LineHeight >= 1.2 && p.LineHeight <= 2.2 {
		return p.LineHeight
	}
	return 26.0 / 16
}

// NormalizePageZoom clamps zoom to [MinPageZoom, MaxPageZoom] rounded to whole
// percents, returning DefaultPageZoom for invalid or non-positive values.
func NormalizePageZoom(z float32) float32 {
	if math.IsNaN(float64(z)) || math.IsInf(float64(z), 0) || z <= 0 {
		return DefaultPageZoom
	}
	pct := math.Round(float64(z) * 100)
	if pct < float64(MinPageZoom*100) {
		pct = float64(MinPageZoom * 100)
	}
	if pct > float64(MaxPageZoom*100) {
		pct = float64(MaxPageZoom * 100)
	}
	return float32(pct / 100)
}

// StepPageZoom moves cur up (delta > 0) or down (delta < 0) in PageZoomStep
// (10%) stops within [MinPageZoom, MaxPageZoom].
func StepPageZoom(cur float32, delta int) float32 {
	z := NormalizePageZoom(cur)
	if delta == 0 {
		return z
	}
	pct := int(math.Round(float64(z) * 100))
	step := int(math.Round(float64(PageZoomStep) * 100))
	minPct := int(math.Round(float64(MinPageZoom) * 100))
	maxPct := int(math.Round(float64(MaxPageZoom) * 100))
	if delta > 0 {
		next := ((pct / step) + 1) * step
		if delta > 1 {
			next += (delta - 1) * step
		}
		if next > maxPct {
			next = maxPct
		}
		return float32(next) / 100
	}
	next := ((pct - 1) / step) * step
	if delta < -1 {
		next += (delta + 1) * step
	}
	if next < minPct {
		next = minPct
	}
	return float32(next) / 100
}

// Zoom returns the document page zoom factor (1.0 when unset).
func (p *Prefs) Zoom() float32 {
	if p == nil {
		return DefaultPageZoom
	}
	return NormalizePageZoom(p.PageZoom)
}

// Enumerated preference options by the names prefs.json keeps them under.
var (
	Fonts                   = []string{"", "serif", "kai", "mono"}
	Pages                   = []string{"narrow", "", "wide", "full"}
	SidebarDensities        = []string{"compact", "", "comfortable"}
	LineEndings             = []string{"", "lf", "crlf"}
	Themes                  = []string{ThemeBungaku, ThemeMidnight, ThemeNewsprint, ThemeGraphite}
	SidebarTabs             = []string{SidebarTabFiles, SidebarTabOutline}
	ImageInsertModes        = []string{ImageInsertInPlace, ImageInsertAssets}
	ImageAssetsStyles       = []string{ImageAssetsSubdir, ImageAssetsFilename, ImageAssetsRoot}
	ImageClipboardFallbacks = []string{ImageClipboardAssets, ImageClipboardSameDir}
)

// fontFamilies are the family lists of Fonts: the first a system has sets
// the text, Latin before CJK so each script gets a face of its kind.
var fontFamilies = map[string]string{
	"serif": `Georgia, "Source Han Serif SC", "Noto Serif CJK SC", "Songti SC", "STZhongsong", "STSong", SimSun, serif`,
	"kai":   `"Kaiti SC", "LXGW WenKai", "STKaiti", "KaiTi", "Noto Serif CJK SC", serif`,
	"mono":  "monospace",
}

// BodyFamily is the family list body text is set in, "" for the system's.
func (p *Prefs) BodyFamily() string { return fontFamilies[p.Font] }

// Column is the width of the text column: 680 narrow, 1040 wide, 0 for
// the standard 820 (FullWidth takes precedence when Page is "full").
func (p *Prefs) Column() float32 {
	switch p.Page {
	case "narrow":
		return 680
	case "wide":
		return 1040
	}
	return 0
}

// FullWidth reports whether the reader chose to span the full editor viewport.
func (p *Prefs) FullWidth() bool { return p.Page == "full" }

// SidebarRowHeight returns the sidebar file tree row height in DIPs:
// 28 compact, 32 standard (default), 40 comfortable.
func (p *Prefs) SidebarRowHeight() float32 {
	if p == nil {
		return 32
	}
	switch p.SidebarDensity {
	case "compact":
		return 28
	case "comfortable":
		return 40
	default:
		return 32
	}
}

// NormalizeSidebarWidth clamps width to [MinSidebarWidth, MaxSidebarWidth]
// rounded to whole DIPs, returning DefaultSidebarWidth for invalid or non-positive values.
func NormalizeSidebarWidth(w float32) float32 {
	if math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) || w <= 0 {
		return DefaultSidebarWidth
	}
	d := float32(math.Round(float64(w)))
	if d < MinSidebarWidth {
		return MinSidebarWidth
	}
	if d > MaxSidebarWidth {
		return MaxSidebarWidth
	}
	return d
}

// EffectiveSidebarWidth returns the file sidebar width in DIPs (230 when unset).
func (p *Prefs) EffectiveSidebarWidth() float32 {
	if p == nil {
		return DefaultSidebarWidth
	}
	return NormalizeSidebarWidth(p.SidebarWidth)
}

func (p *Prefs) normalize() {
	if p.Language != "zh-Hans" && p.Language != "zh-Hant" && p.Language != "en" {
		p.Language = ""
	}
	if p.LineEnding != "lf" && p.LineEnding != "crlf" {
		p.LineEnding = ""
	}
	if _, ok := fontFamilies[p.Font]; !ok {
		p.Font = ""
	}
	if p.Page != "narrow" && p.Page != "wide" && p.Page != "full" {
		p.Page = ""
	}
	if !IsValidPaperPreset(p.PaperPreset) {
		p.PaperPreset = ""
	}
	if p.SidebarDensity != "compact" && p.SidebarDensity != "comfortable" {
		p.SidebarDensity = ""
	}
	p.Theme = NormalizeTheme(p.Theme)
	p.LastLightTheme = NormalizeTheme(p.LastLightTheme)
	if p.LastLightTheme == "" || IsDarkTheme(p.LastLightTheme) {
		p.LastLightTheme = ""
	}
	p.LastDarkTheme = NormalizeTheme(p.LastDarkTheme)
	if p.LastDarkTheme == "" || !IsDarkTheme(p.LastDarkTheme) {
		p.LastDarkTheme = ""
	}
	if p.StartupAction != StartupReopenLast {
		p.StartupAction = StartupNewFile
	}
	if p.SidebarTab != SidebarTabFiles && p.SidebarTab != SidebarTabOutline {
		p.SidebarTab = ""
	}
	if p.SidebarWidth != 0 {
		w := NormalizeSidebarWidth(p.SidebarWidth)
		if w == DefaultSidebarWidth {
			p.SidebarWidth = 0
		} else {
			p.SidebarWidth = w
		}
	}
	if !(p.FontSize >= 12 && p.FontSize <= 28) {
		p.FontSize = 0
	}
	if !(p.LineHeight >= 1.2 && p.LineHeight <= 2.2) {
		p.LineHeight = 0
	}
	if p.PageZoom != 0 {
		z := NormalizePageZoom(p.PageZoom)
		if z == DefaultPageZoom {
			p.PageZoom = 0
		} else {
			p.PageZoom = z
		}
	}
	p.CodeMaxHeight = sanitizeMaxHeight(p.CodeMaxHeight)
	p.ImageMaxHeight = sanitizeMaxHeight(p.ImageMaxHeight)

	if !slices.Contains(ImageInsertModes, p.ImageInsertMode) {
		p.ImageInsertMode = ""
	}
	if !slices.Contains(ImageAssetsStyles, p.ImageAssetsStyle) {
		p.ImageAssetsStyle = ""
	}
	if !slices.Contains(ImageClipboardFallbacks, p.ImageClipboardFallback) {
		p.ImageClipboardFallback = ""
	}

	p.UpdateMirrorURL = strings.TrimSpace(p.UpdateMirrorURL)
	p.SkippedUpdateVersion = strings.TrimSpace(p.SkippedUpdateVersion)
	if p.LastUpdateCheck < 0 {
		p.LastUpdateCheck = 0
	}

	if clean, ok := cleanAbsProjectPath(p.LastFile); ok {
		p.LastFile = clean
	} else {
		p.LastFile = ""
	}
	p.RecentFiles = normalizeRecentProjects(p.RecentFiles)
	if clean, ok := cleanAbsProjectPath(p.LastProject); ok {
		p.LastProject = clean
	} else {
		p.LastProject = ""
	}
	p.RecentProjects = normalizeRecentProjects(p.RecentProjects)
	p.ProjectSessions = normalizeProjectSessions(p.ProjectSessions)
}

// EffectiveLightTheme returns the preferred light theme for light/dark toggling.
func (p *Prefs) EffectiveLightTheme() string {
	if p != nil {
		if norm := NormalizeTheme(p.LastLightTheme); norm != "" && !IsDarkTheme(norm) {
			return norm
		}
	}
	return ThemeBungaku
}

// EffectiveDarkTheme returns the preferred dark theme for light/dark toggling.
func (p *Prefs) EffectiveDarkTheme() string {
	if p != nil {
		if norm := NormalizeTheme(p.LastDarkTheme); norm != "" && IsDarkTheme(norm) {
			return norm
		}
	}
	return ThemeMidnight
}

// AddRecentFile records filePath at the front of RecentFiles, deduplicating
// case-insensitively on Windows and capping the list at MaxRecentProjects.
func (p *Prefs) AddRecentFile(filePath string) {
	if p == nil {
		return
	}
	clean, ok := cleanAbsProjectPath(filePath)
	if !ok {
		return
	}
	next := make([]string, 0, min(len(p.RecentFiles)+1, MaxRecentProjects))
	next = append(next, clean)
	for _, prev := range p.RecentFiles {
		if sameProjectPath(prev, clean) {
			continue
		}
		if c, ok := cleanAbsProjectPath(prev); ok {
			next = append(next, c)
		}
		if len(next) >= MaxRecentProjects {
			break
		}
	}
	p.RecentFiles = next
}

func cleanAbsProjectPath(dir string) (string, bool) {
	d := strings.TrimSpace(dir)
	if d == "" {
		return "", false
	}
	d = filepath.Clean(d)
	if !filepath.IsAbs(d) {
		return "", false
	}
	return d, true
}

func sameProjectPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func normalizeRecentProjects(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(items), MaxRecentProjects))
	for _, item := range items {
		c, ok := cleanAbsProjectPath(item)
		if !ok {
			continue
		}
		dup := false
		for _, prev := range out {
			if sameProjectPath(prev, c) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		out = append(out, c)
		if len(out) >= MaxRecentProjects {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeProjectSessions(in map[string]ProjectSession) map[string]ProjectSession {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]ProjectSession, len(in))
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		c, ok := cleanAbsProjectPath(k)
		if !ok {
			continue
		}
		if runtime.GOOS == "windows" {
			dup := false
			for existing := range out {
				if sameProjectPath(existing, c) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
		}
		out[c] = normalizeProjectSession(in[k])
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeProjectSession(s ProjectSession) ProjectSession {
	s.LastDoc = cleanSessionRelPath(s.LastDoc)
	if s.SidebarTab != SidebarTabFiles && s.SidebarTab != SidebarTabOutline {
		s.SidebarTab = ""
	}
	if len(s.ExpandedDirs) > 0 {
		seen := make(map[string]struct{}, len(s.ExpandedDirs))
		dirs := make([]string, 0, len(s.ExpandedDirs))
		for _, d := range s.ExpandedDirs {
			c := cleanSessionRelPath(d)
			if c == "" {
				continue
			}
			if _, dup := seen[c]; dup {
				continue
			}
			seen[c] = struct{}{}
			dirs = append(dirs, c)
		}
		if len(dirs) > 0 {
			s.ExpandedDirs = dirs
		} else {
			s.ExpandedDirs = nil
		}
	} else {
		s.ExpandedDirs = nil
	}
	return s
}

func cleanSessionRelPath(rel string) string {
	s := strings.TrimSpace(filepath.ToSlash(rel))
	if s == "" || path.IsAbs(s) || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return ""
	}
	c := path.Clean(s)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || strings.HasPrefix(c, "/") {
		return ""
	}
	return c
}

func sanitizeMaxHeight(h float32) float32 {
	if !(h > 0) {
		return 0
	}
	if h > 2000 {
		return 2000
	}
	return h
}
