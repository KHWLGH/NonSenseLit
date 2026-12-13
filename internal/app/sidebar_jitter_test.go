package app

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// leftmostInkX finds the leftmost dark-ink pixel inside [y0, y1) and [xMin, xMax)
// relative to the paper background color sampled at (xMin, y0).
func leftmostInkX(img *image.RGBA, xMin, xMax, y0, y1 int) (int, bool) {
	b := img.Bounds()
	xMin = max(b.Min.X, xMin)
	xMax = min(b.Max.X, xMax)
	y0 = max(b.Min.Y, y0)
	y1 = min(b.Max.Y, y1)
	if xMin >= xMax || y0 >= y1 {
		return 0, false
	}
	bg := img.RGBAAt(xMax-2, y0)
	diff := func(a, c uint8) int {
		if a > c {
			return int(a - c)
		}
		return int(c - a)
	}
	for x := xMin; x < xMax; x++ {
		for y := y0; y < y1; y++ {
			px := img.RGBAAt(x, y)
			if diff(px.R, bg.R)+diff(px.G, bg.G)+diff(px.B, bg.B) > 90 {
				return x, true
			}
		}
	}
	return 0, false
}

func TestAppSidebarToggleZeroJitterLockstepAndStationaryChrome(t *testing.T) {
	var body strings.Builder
	body.WriteString("# Chapter One Heading\n\n")
	for range 24 {
		body.WriteString("Editorial prose paragraph with enough words to test wrapping and centering stability across frames. ")
		body.WriteString(strings.Repeat("smooth ", 12))
		body.WriteString("\n\n")
	}
	body.WriteString("## Second Section\n\nClosing paragraph.\n")

	a, _ := newTestAppWithProject(t, map[string]string{
		"guide.md": body.String(),
	})
	a.prefs.Language = "en"
	a.applyLanguage()

	tester := ui.NewTester(a.View, 1200, 720)
	defer tester.Close()
	tester.Frame()
	tester.Frame()

	findSidebarBtn := func() ui.Rect {
		t.Helper()
		box, ok := tester.Find(a.withKey("大纲侧边栏", "sidebar"))
		if !ok {
			t.Fatalf("missing stationary sidebar toggle button")
		}
		return box
	}
	findTitleCenter := func() float32 {
		t.Helper()
		box, ok := tester.Find("guide")
		if !ok {
			t.Fatalf("missing topbar title")
		}
		return box.X + box.W/2
	}
	sampleHeadingInkX := func() float32 {
		t.Helper()
		img := tester.Image()
		// Scan the first heading band inside the editor pane (below topbar y=40, right of sidebar).
		surfBox, ok := tester.Find(i18n.T("文档"))
		if !ok {
			t.Fatal("missing editor surface")
		}
		// Avoid left handle area; scan inside surface from surface.X+40.
		xMin := int(math.Max(0, float64(surfBox.X)+40))
		xMax := int(math.Min(float64(img.Bounds().Dx()), float64(surfBox.X+surfBox.W)-20))
		y0 := int(surfBox.Y) + 32
		y1 := y0 + 64
		ix, found := leftmostInkX(img, xMin, xMax, y0, y1)
		if !found {
			t.Fatalf("could not find heading ink in x=[%d,%d) y=[%d,%d) (surfBox=%+v)", xMin, xMax, y0, y1, surfBox)
		}
		return float32(ix)
	}

	initBtn := findSidebarBtn()
	initTitleC := findTitleCenter()
	initInkX := sampleHeadingInkX()
	initOffset := initTitleC - initInkX
	modelRevBefore := a.modelGen

	// 1. Close sidebar: step every 16ms across 280ms and assert:
	//    - modelRev did NOT bump (no chrome teardown on toggle!)
	//    - sidebar toggle button stays 100% stationary (<= 0.5px drift)
	//    - rendered heading ink moves monotonically left (zero rubber-band overshoot/bounce)
	//    - heading ink stays in tight lockstep with topbar title center (<= 3px error vs initial offset)
	//    - ScrollView MaxX stays 0 on every frame (zero horizontal scrollbar flicker)
	a.toggleSidebar()
	if a.modelGen != modelRevBefore {
		t.Fatalf("toggleSidebar bumped modelGen (%d -> %d), tearing down unrelated chrome", modelRevBefore, a.modelGen)
	}
	prevInkX := initInkX
	for step := 1; step <= 18; step++ {
		tester.Advance(16 * time.Millisecond)
		btn := findSidebarBtn()
		if math.Abs(float64(btn.X-initBtn.X)) > 0.5 || math.Abs(float64(btn.Y-initBtn.Y)) > 0.5 {
			t.Fatalf("close step %d: sidebar button moved from %+v to %+v", step, initBtn, btn)
		}
		maxX := ui.Untrack(func() float32 { return a.doc.ed.Scroll.Track().MaxX() })
		if maxX > 0.5 {
			t.Fatalf("close step %d: horizontal scrollbar overflowed MaxX=%.1f", step, maxX)
		}
		titleC := findTitleCenter()
		inkX := sampleHeadingInkX()
		if inkX > prevInkX+1.5 {
			t.Fatalf("close step %d: sawtooth/rubber-band jitter detected (inkX bounced right from %.1f to %.1f)", step, prevInkX, inkX)
		}
		if deltaErr := math.Abs(float64((titleC - inkX) - initOffset)); deltaErr > 3.5 {
			t.Fatalf("close step %d: editor canvas lagged behind topbar center by %.1fpx (titleC=%.1f inkX=%.1f initOffset=%.1f)", step, deltaErr, titleC, inkX, initOffset)
		}
		prevInkX = inkX
	}
	if a.sidebarTransitioning {
		t.Fatalf("sidebarTransitioning remained true after close animation settled")
	}

	// 2. Reopen sidebar: step every 16ms across 280ms and assert the same guarantees in reverse!
	//    Opening shrinks the editor pane — previously this flashed a horizontal scrollbar on EVERY frame!
	a.toggleSidebar()
	if a.modelGen != modelRevBefore {
		t.Fatalf("reopen toggleSidebar bumped modelGen (%d -> %d)", modelRevBefore, a.modelGen)
	}
	for step := 1; step <= 18; step++ {
		tester.Advance(16 * time.Millisecond)
		btn := findSidebarBtn()
		if math.Abs(float64(btn.X-initBtn.X)) > 0.5 || math.Abs(float64(btn.Y-initBtn.Y)) > 0.5 {
			t.Fatalf("open step %d: sidebar button moved from %+v to %+v", step, initBtn, btn)
		}
		maxX := ui.Untrack(func() float32 { return a.doc.ed.Scroll.Track().MaxX() })
		if maxX > 0.5 {
			t.Fatalf("open step %d: horizontal scrollbar flickered during sidebar open (MaxX=%.1f)", step, maxX)
		}
		titleC := findTitleCenter()
		inkX := sampleHeadingInkX()
		if inkX < prevInkX-1.5 {
			t.Fatalf("open step %d: sawtooth/rubber-band jitter detected (inkX bounced left from %.1f to %.1f)", step, prevInkX, inkX)
		}
		if deltaErr := math.Abs(float64((titleC - inkX) - initOffset)); deltaErr > 3.5 {
			t.Fatalf("open step %d: editor canvas lagged behind topbar center by %.1fpx (titleC=%.1f inkX=%.1f initOffset=%.1f)", step, deltaErr, titleC, inkX, initOffset)
		}
		prevInkX = inkX
	}
	if a.sidebarTransitioning {
		t.Fatalf("sidebarTransitioning remained true after open animation settled")
	}

	if u := tester.Untracked(); len(u) != 0 {
		t.Fatalf("sidebar toggle triggered untracked signal reads: %v", u)
	}
	if writes := tester.OwnedWrites(); len(writes) != 0 {
		t.Fatalf("sidebar toggle triggered owned-scope signal writes: %v", writes)
	}
}

func TestAppSidebarToggleFullWidthPreservesReadingScrollAndResizingState(t *testing.T) {
	var body strings.Builder
	body.WriteString("# Full Width Stability\n\n")
	for i := range 36 {
		body.WriteString("Section paragraph ")
		body.WriteString(strings.Repeat("typography layout stability ", 10))
		if i == 18 {
			body.WriteString("\n\n## Midpoint Anchor\n\n")
		} else {
			body.WriteString("\n\n")
		}
	}

	a, _ := newTestAppWithProject(t, map[string]string{
		"wide.md": body.String(),
	})
	a.prefs.Page = "full"
	a.optionsRevision++

	tester := ui.NewTester(a.View, 1100, 680)
	defer tester.Close()
	tester.Frame()
	tester.Frame()

	// Scroll to the middle of the document before toggling the sidebar.
	ui.Untrack(func() int {
		a.doc.ed.Scroll.SetY(900)
		return 0
	})
	tester.Frame()
	tester.Frame()
	beforeY := ui.Untrack(func() float32 { return a.doc.ed.Scroll.Y() })
	if beforeY < 500 {
		t.Fatalf("expected scrolled position >= 500, got %.1f", beforeY)
	}

	// Close sidebar in FullWidth mode: wrap.Transitioning() activates Resizing so
	// offscreen shaping defers and reading scroll stays anchored smoothly.
	sawTransitioning := false
	a.toggleSidebar()
	for range 18 {
		tester.Advance(16 * time.Millisecond)
		if a.sidebarTransitioning {
			sawTransitioning = true
		}
		maxX := ui.Untrack(func() float32 { return a.doc.ed.Scroll.Track().MaxX() })
		if maxX > 0.5 {
			t.Fatalf("FullWidth sidebar close flashed horizontal scrollbar MaxX=%.1f", maxX)
		}
	}
	if !sawTransitioning {
		t.Fatal("expected sidebarTransitioning to activate during FullWidth sidebar animation")
	}
	if a.sidebarTransitioning {
		t.Fatal("sidebarTransitioning did not clear after animation completed")
	}
	afterCloseY := ui.Untrack(func() float32 { return a.doc.ed.Scroll.Y() })
	if afterCloseY < 300 {
		t.Fatalf("FullWidth sidebar close lost reading scroll position: before=%.1f after=%.1f", beforeY, afterCloseY)
	}
}
