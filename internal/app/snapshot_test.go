package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestVisualSnapshotsBungakuAndMidnight(t *testing.T) {
	bungakuDoc := `# ナンセンス文学 — Editorial Notes

NonSenseLit is a <span data-mark="wavy" data-mark-color="blue">pure-Go native Markdown editor</span> designed around a crisp monochrome paper-and-ink canvas with <span data-mark="highlight" data-mark-color="blue">zero hidden project pollution</span>.

> "Write on clean paper. Keep every file plain Markdown, every link relative, and every pixel intentional."

## Typography & Formulae

Inline expressions like $e^{i\pi} + 1 = 0$ sit flush with prose, while display equations render crisply via native KaTeX fonts:

$$
\mathcal{F}(\omega) = \int_{-\infty}^{\infty} f(t)\,e^{-i\omega t}\,dt
$$

## Dual Image Policy

| Policy | Internal Images | External Images | Rebase on Move |
| --- | --- | --- | --- |
| ` + "`in-place`" + ` | Relative path (no copy) | Optional auto-copy | Paths rebased, originals stay put |
| ` + "`assets`" + ` | Copy + SHA-256 dedup | Copy into ` + "`./assets`" + ` | Always valid relative paths |

## Minimal Go Architecture

` + "```go\npackage main\n\nfunc main() {\n\t// Zero WebView. Zero Electron. Pure CGO_ENABLED=0 Go.\n\tprintln(\"NonSenseLit v0.1.1\")\n}\n```" + `

See also [Typography Guide](./typography.md) and [Math Notes](./essays/math-notes.md#integrals).
`

	midnightDoc := `# Midnight Drafting Desk

Switching to <span data-mark="circle" data-mark-color="blue">Midnight</span> pairs inverted ink-black surfaces with crisp white typography and luminous blueprint-cobalt focus lines.

## Heading Outline Navigation

Click any heading in the left **Outline** tab to jump directly to its section, or drag headings to reorder full sections effortlessly.

### Relative Link Workflow

- Type ` + "`](`" + ` to trigger fuzzy & Pinyin path completions across the project folder.
- Follow ` + "`./other.md#heading`" + ` and navigate back with ` + "`Alt+Left`" + `.
- Moving or renaming files automatically recomputes all relative links.

## Native Math & Code

$$
\nabla \times \mathbf{E} = -\frac{\partial \mathbf{B}}{\partial t}
$$

> All settings, recent projects, and remote image caches stay strictly inside ` + "`UserConfigDir/NonSenseLit`" + `.

## Pure-Go Export Pipeline

| Format | Engine | Dependencies |
| --- | --- | --- |
| PDF | ` + "`internal/pdf`" + ` vector + bookmarks | Pure Go |
| HTML | Standalone light/dark CSS + SVG | Pure Go |
| DOCX | ` + "`internal/docx`" + ` + native OMML | Pure Go |
`

	files := map[string]string{
		"01-manifesto.md":       bungakuDoc,
		"typography.md":         "# Typography Guide\n\n## Serif vs Sans\n\nClean hierarchy.\n",
		"essays/midnight.md":    midnightDoc,
		"essays/math-notes.md":  "# Math Notes\n\n## Integrals\n\nGaussian integral.\n",
		"essays/zine-layout.md": "# Zine Layout\n\nFlat monochrome paper-ink aesthetic.\n",
	}

	outDir := os.Getenv("NONSENSELIT_SNAPSHOT_DIR")

	newNamedProjectApp := func(name string) (*App, string) {
		cfgDir := t.TempDir()
		projDir := filepath.Join(t.TempDir(), name)
		for rel, content := range files {
			full := filepath.Join(projDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		a, err := New(Config{ConfigDir: cfgDir, OpenPath: projDir})
		if err != nil {
			t.Fatal(err)
		}
		a.disableWatch = true
		a.disableNativeDialog = true
		return a, projDir
	}

	// 1. Bungaku (Light) snapshot — Pure Outline sidebar, clean paper top, rich Bungaku editorial doc.
	aLight, projLight := newNamedProjectApp("nonsense-zine")
	aLight.prefs.Theme = prefs.ThemeBungaku
	aLight.prefs.Language = "en"
	aLight.applyLanguage()
	aLight.prefs.DrawAnnotations = false // draw annotations fully visible immediately
	aLight.sidebarOpen = true
	if err := aLight.openProjectDoc("01-manifesto.md", true); err != nil {
		t.Fatal(err)
	}
	tLight := ui.NewTester(aLight.View, 1280, 800)
	defer tLight.Close()
	tLight.Advance(50 * time.Millisecond)
	tLight.Frame()
	imgLight := tLight.Image()
	if imgLight.Bounds().Dx() != 1280 || imgLight.Bounds().Dy() != 800 {
		t.Fatalf("light snapshot size = %v, want 1280x800", imgLight.Bounds())
	}
	assertNonUniformImage(t, imgLight, "bungaku-light")
	if outDir != "" {
		savePNG(t, filepath.Join(outDir, "nonsenselit-bungaku-light.png"), imgLight)
		aLight.openSettings(1)
		tLight.Advance(220 * time.Millisecond)
		tLight.Frame()
		savePNG(t, filepath.Join(outDir, "nonsenselit-settings-appearance.png"), tLight.Image())
		aLight.prefs.Language = "zh-Hans"
		aLight.applyLanguage()
		aLight.openAbout()
		tLight.Advance(220 * time.Millisecond)
		tLight.Frame()
		savePNG(t, filepath.Join(outDir, "nonsenselit-settings-about-zh.png"), tLight.Image())
		aLight.prefs.Language = "en"
		aLight.applyLanguage()
		aLight.closeModal()
		tLight.Advance(180 * time.Millisecond)
		tLight.Frame()
		aLight.toggleSourceSplit()
		tLight.Advance(220 * time.Millisecond)
		tLight.Frame()
		savePNG(t, filepath.Join(outDir, "nonsenselit-split-preview.png"), tLight.Image())
		aLight.toggleSourceSplit()
		tLight.Advance(220 * time.Millisecond)
		tLight.Frame()
	}
	assertZeroProjectPollution(t, projLight)

	// 2. Midnight (Dark) snapshot — Pure Outline sidebar, clean paper top, rich Midnight doc.
	aDark, projDark := newNamedProjectApp("nonsense-zine")
	aDark.prefs.Theme = prefs.ThemeMidnight
	aDark.prefs.Language = "en"
	aDark.applyLanguage()
	aDark.prefs.DrawAnnotations = false
	aDark.sidebarOpen = true
	if err := aDark.openProjectDoc("essays/midnight.md", true); err != nil {
		t.Fatal(err)
	}
	tDark := ui.NewTester(aDark.View, 1280, 800)
	defer tDark.Close()
	tDark.Advance(50 * time.Millisecond)
	tDark.Frame()
	imgDark := tDark.Image()
	if imgDark.Bounds().Dx() != 1280 || imgDark.Bounds().Dy() != 800 {
		t.Fatalf("dark snapshot size = %v, want 1280x800", imgDark.Bounds())
	}
	assertNonUniformImage(t, imgDark, "midnight-dark")
	if outDir != "" {
		savePNG(t, filepath.Join(outDir, "nonsenselit-midnight-dark.png"), imgDark)
		aDark.openAbout()
		tDark.Advance(220 * time.Millisecond)
		tDark.Frame()
		savePNG(t, filepath.Join(outDir, "nonsenselit-settings-about-dark-en.png"), tDark.Image())
		aDark.closeModal()
		tDark.Advance(180 * time.Millisecond)
		tDark.Frame()
	}
	assertZeroProjectPollution(t, projDark)
}

func assertNonUniformImage(t *testing.T, img *image.RGBA, label string) {
	t.Helper()
	b := img.Bounds()
	first := img.RGBAAt(b.Min.X, b.Min.Y)
	diff := 0
	for y := b.Min.Y; y < b.Max.Y; y += 8 {
		for x := b.Min.X; x < b.Max.X; x += 8 {
			if img.RGBAAt(x, y) != first {
				diff++
			}
		}
	}
	if diff < 100 {
		t.Fatalf("%s snapshot looks blank/uniform (%d differing sampled pixels)", label, diff)
	}
}

func savePNG(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir snapshot dir: %v", err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create snapshot %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode snapshot %s: %v", path, err)
	}
}
