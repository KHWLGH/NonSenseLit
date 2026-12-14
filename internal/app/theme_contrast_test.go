package app

import (
	"image"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func wcagContrast(a, b style.Color) float64 {
	la := relativeLuminance(a)
	lb := relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func countRectPixels(img *image.RGBA, r ui.Rect) (redFill, brightWhite int) {
	b := img.Bounds()
	x0 := max(b.Min.X, int(math.Floor(float64(r.X))))
	y0 := max(b.Min.Y, int(math.Floor(float64(r.Y))))
	x1 := min(b.Max.X, int(math.Ceil(float64(r.X+r.W))))
	y1 := min(b.Max.Y, int(math.Ceil(float64(r.Y+r.H))))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if c.R >= 170 && c.G <= 85 && c.B <= 85 {
				redFill++
			}
			if c.R >= 225 && c.G >= 225 && c.B >= 225 {
				brightWhite++
			}
		}
	}
	return redFill, brightWhite
}

func TestAccentAndDangerHoverLegibilityAcrossThemes(t *testing.T) {
	themes := []string{
		prefs.ThemeBungaku,
		prefs.ThemeMidnight,
		prefs.ThemeNewsprint,
		prefs.ThemeGraphite,
	}

	for _, themeID := range themes {
		t.Run(themeID, func(t *testing.T) {
			pal := themePalette(themeID)

			// 1. Verify mathematical contrast of primary accent, danger fill, and caption close colors.
			if ratio := wcagContrast(pal.accent, pal.accentText); ratio < 4.5 {
				t.Fatalf("%s: accentText on accent contrast = %.2f (< 4.5)", themeID, ratio)
			}
			if ratio := wcagContrast(primaryHoverBg(pal), pal.accentText); ratio < 4.5 {
				t.Fatalf("%s: accentText on primaryHoverBg contrast = %.2f (< 4.5)", themeID, ratio)
			}
			if ratio := wcagContrast(pal.dangerFill, pal.dangerText); ratio < 4.5 {
				t.Fatalf("%s: dangerText on dangerFill contrast = %.2f (< 4.5)", themeID, ratio)
			}
			th := buildUITheme(themeID, nil)
			closeBg, closeFg := captionCloseColors(th, false)
			if ratio := wcagContrast(closeBg, closeFg); ratio < 4.5 {
				t.Fatalf("%s: captionCloseColors contrast = %.2f (< 4.5)", themeID, ratio)
			}

			// 2. Verify GlassMenu OnAccent is legible on every theme (including Graphite's light silver accent).
			pg := buildPageStyle(themeID, nil)
			look := editor.GlassMenuLookOf(th, pg)
			if ratio := wcagContrast(look.Accent, look.OnAccent); ratio < 4.5 {
				t.Fatalf("%s: GlassMenu OnAccent (%v) on Accent (%v) contrast = %.2f (< 4.5)", themeID, look.OnAccent, look.Accent, ratio)
			}

			// 3. Render the unsaved modal and hover "不保存" -> must paint BOTH crimson fill AND crisp white text!
			a, err := New(Config{ConfigDir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			a.disableWatch = true
			a.disableNativeDialog = true
			a.prefs.Language = "zh-Hans"
			a.prefs.Theme = themeID
			a.applyLanguage()
			a.unsavedTitle = "未保存的更改"
			a.unsavedBody = "是否保存对「测试文档」的修改？"
			a.modal = modalUnsaved
			a.modelChanged()

			tt := ui.NewTester(a.View, 1080, 720)
			defer tt.Close()
			tt.Advance(250 * time.Millisecond)
			tt.Frame()

			discardRect, ok := tt.Find("不保存")
			if !ok {
				t.Fatalf("%s: 不保存 button not found", themeID)
			}
			if err := tt.Hover("不保存"); err != nil {
				t.Fatalf("%s: hover 不保存: %v", themeID, err)
			}
			tt.Advance(200 * time.Millisecond)
			img := tt.Image()
			redPx, whitePx := countRectPixels(img, discardRect)
			if redPx < 80 {
				t.Fatalf("%s: hovered 不保存 missing crimson fill pixels (red=%d, white=%d)", themeID, redPx, whitePx)
			}
			if whitePx < 15 {
				t.Fatalf("%s: hovered 不保存 text did not turn crisp white on red background (red=%d, white=%d)", themeID, redPx, whitePx)
			}

			// 4. Close modal and hover top-right window close "X" button (non-macOS chrome).
			if runtime.GOOS != "darwin" {
				a.closeModal()
				tt.Advance(200 * time.Millisecond)
				tt.Frame()

				closeRect, ok := tt.Find("关闭窗口")
				if !ok {
					t.Fatalf("%s: 关闭窗口 (X) button not found", themeID)
				}
				if err := tt.Hover("关闭窗口"); err != nil {
					t.Fatalf("%s: hover 关闭窗口: %v", themeID, err)
				}
				tt.Advance(200 * time.Millisecond)
				img2 := tt.Image()
				xRed, xWhite := countRectPixels(img2, closeRect)
				if xRed < 80 {
					t.Fatalf("%s: hovered window X button missing crimson fill (red=%d, white=%d)", themeID, xRed, xWhite)
				}
				if xWhite < 8 {
					t.Fatalf("%s: hovered window X icon did not turn crisp white on red background (red=%d, white=%d)", themeID, xRed, xWhite)
				}
			}
		})
	}
}

func TestStyleJSONCustomAccentAutoContrast(t *testing.T) {
	lightAccentCfg := &prefs.StyleConfig{
		Light: prefs.StylePalette{Accent: "#F5E663"}, // bright yellow
		Dark:  prefs.StylePalette{Accent: "#E6E8EE"}, // bright silver
	}
	thLight := buildUITheme(prefs.ThemeBungaku, lightAccentCfg)
	if ratio := wcagContrast(thLight.Accent, thLight.AccentText); ratio < 7.0 {
		t.Fatalf("light custom accent contrast = %.2f, want dark AccentText on yellow", ratio)
	}
	thDark := buildUITheme(prefs.ThemeMidnight, lightAccentCfg)
	if ratio := wcagContrast(thDark.Accent, thDark.AccentText); ratio < 7.0 {
		t.Fatalf("dark custom bright accent contrast = %.2f, want dark AccentText on silver", ratio)
	}
}
