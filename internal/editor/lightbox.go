package editor

import (
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	uiglass "github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	lightboxMaxZoom       float32 = 8
	lightboxMinZoom       float32 = 0.05
	lightboxMaxSVGPixels  float32 = 2048
	lightboxDragThreshold float32 = 5
)

var (
	lightboxBackdropTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 165 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 120 * time.Millisecond,
		Opacity:      true,
	})
	lightboxChromeTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 110 * time.Millisecond,
		Opacity:      true,
		Pose:         true,
	})
	lightboxBtnTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
		Colors:    true,
		Pose:      true,
	})
)

// lightboxPalette derives the floating lightbox's paper-ink vellum colors from
// the host theme & editor Page so Light (Bungaku/Sepia/Mono), Dark (Midnight),
// and style.json overrides all stay completely cohesive with the app shell.
type lightboxPalette struct {
	dark         bool
	scrim        s.Color
	surface      s.Color
	surfaceHover s.Color
	border       s.Color
	sep          s.Color
	text         s.Color
	textMuted    s.Color
	accent       s.Color
	accentSoft   s.Color
	shadow       s.Color
	imageShadow  s.Color
	imageBorder  s.Color
	plateBg      s.Color
}

func (e *Editor) lightboxTheme(c *ui.Context) *ui.Theme {
	if e.cacheTheme.Background.IsSet() {
		t := e.cacheTheme
		return &t
	}
	return ui.Untrack(func() *ui.Theme { return c.Theme() })
}

func resolveLightboxPalette(t *ui.Theme, pg Page) lightboxPalette {
	white := s.RGB(255, 255, 255)
	black := s.RGB(0, 0, 0)
	accent := pg.Marker
	if !accent.IsSet() || accent.A == 0 {
		accent = t.Accent
	}
	popover := pg.Popover
	if !popover.IsSet() || popover.A == 0 {
		popover = t.Background
	}
	muted := pg.Caption
	if !muted.IsSet() || muted.A == 0 {
		muted = t.TextMuted
	}
	if t.Dark {
		bdr := t.Border
		if !bdr.IsSet() || bdr.A == 0 {
			bdr = white.Alpha(0.11)
		} else {
			bdr = bdr.Mix(white, 0.08)
		}
		return lightboxPalette{
			dark:         true,
			scrim:        t.Background.Mix(black, 0.38).Alpha(0.84),
			surface:      popover.Alpha(0.92),
			surfaceHover: white.Alpha(0.08),
			border:       bdr,
			sep:          white.Alpha(0.10),
			text:         t.Text,
			textMuted:    muted,
			accent:       accent,
			accentSoft:   accent.Alpha(0.18),
			shadow:       black.Alpha(0.46),
			imageShadow:  black.Alpha(0.52),
			imageBorder:  white.Alpha(0.10),
			plateBg:      t.Background,
		}
	}
	bdr := t.Border
	if !bdr.IsSet() || bdr.A == 0 {
		bdr = t.Text.Alpha(0.11)
	}
	return lightboxPalette{
		dark:         false,
		scrim:        t.Background.Mix(t.Text, 0.075).Alpha(0.84),
		surface:      popover.Alpha(0.94),
		surfaceHover: t.Text.Alpha(0.055),
		border:       bdr,
		sep:          t.Text.Alpha(0.10),
		text:         t.Text,
		textMuted:    muted,
		accent:       accent,
		accentSoft:   accent.Alpha(0.11),
		shadow:       t.Text.Alpha(0.13),
		imageShadow:  t.Text.Alpha(0.18),
		imageBorder:  t.Text.Alpha(0.10),
		plateBg:      t.Background,
	}
}

func styleLightboxSurface(el ui.Element, pal lightboxPalette, radius float32) ui.Element {
	return el.Style(
		s.Background(s.Transparent),
		s.Radius(radius),
		s.BorderWidth(1),
		s.BorderColor(pal.border),
		s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -6, Color: pal.shadow}),
	).Material(uiglass.Glass{
		Style:   uiglass.Regular,
		Tint:    pal.surface,
		Clarity: 0.14,
	})
}

func lightboxCaptionPill(title, meta string, maxW float32, pal lightboxPalette) {
	if title == "" && meta == "" {
		return
	}
	pill := ui.Row().Key("lightbox-caption").Style(
		s.Position(s.Absolute),
		s.Top(16),
		s.Left(18),
		s.MaxWidth(max(120, maxW)),
		s.Height(32),
		s.Padding(0, 12),
		s.Gap(8),
		s.Align(s.Center),
		lightboxChromeTransition,
		s.Enter(s.Opacity(0), s.Y(-5)),
	)
	styleLightboxSurface(pill, pal, 8)
	pill.Children(func() {
		if title != "" {
			ui.Text(title).Style(
				s.MinWidth(0),
				s.Shrink(1),
				s.MaxLines(1),
				s.FontSize(12),
				s.FontWeight(550),
				s.TextColor(pal.text),
			)
		}
		if meta != "" {
			ui.Text(meta).Style(
				s.Shrink(0),
				s.FontSize(11),
				s.FontFeatures("tnum"),
				s.TextColor(pal.textMuted),
			)
		}
	})
}

func lightboxCloseButton(pal lightboxPalette, onClose func()) {
	btn := ui.Row().Key("lightbox-close").Style(
		s.Position(s.Absolute),
		s.Top(16),
		s.Right(18),
		s.Size(32),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
		s.Pressed(s.Scale(0.94)),
		lightboxChromeTransition,
		s.Enter(s.Opacity(0), s.Scale(0.94)),
	).Role(ui.RoleButton).Label(i18n.T("关闭")).Tooltip(i18n.T("关闭 (Esc)"))
	styleLightboxSurface(btn, pal, 8)
	btn.OnClick(onClose)
	btn.Children(func() {
		ui.Icon(iconClose).Style(s.Size(14), s.TextColor(pal.textMuted))
	})
}

type lightboxDockConfig struct {
	pal          lightboxPalette
	zoomOutLabel string
	zoomInLabel  string
	percentText  func() string
	fitText      func() string
	fitActive    func() bool
	onZoomOut    func()
	onResetZoom  func()
	onZoomIn     func()
	onToggleFit  func()
}

func lightboxDock(cfg lightboxDockConfig) {
	pal := cfg.pal
	wrap := ui.Row().Key("lightbox-dock-wrap").Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Right(0),
		s.Bottom(20),
		s.Justify(s.Center),
	).PassThrough(true)
	wrap.Children(func() {
		dock := ui.Row().Key("lightbox-dock").Style(
			s.Height(36),
			s.Padding(4, 5),
			s.Gap(2),
			s.Align(s.Center),
			lightboxChromeTransition,
			s.Enter(s.Opacity(0), s.Y(8)),
		)
		styleLightboxSurface(dock, pal, 9)
		dock.Children(func() {
			iconGhost := func(key, label string, icon *ui.SVG, onClick func()) {
				b := ui.Row().Key(key).Style(
					s.Size(28),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pal.surfaceHover)),
					s.Pressed(s.Scale(0.93)),
					lightboxBtnTransition,
				).Role(ui.RoleButton).Label(label).Tooltip(label)
				b.OnClick(onClick)
				b.Children(func() {
					ui.Icon(icon).Style(s.Size(13.5), s.TextColor(pal.textMuted))
				})
			}

			iconGhost("lightbox-zoom-out", cfg.zoomOutLabel, iconRule, cfg.onZoomOut)

			pctBtn := ui.Row().Key("lightbox-zoom-reset").Style(
				s.Height(28),
				s.MinWidth(46),
				s.Padding(0, 7),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(pal.surfaceHover)),
				s.Pressed(s.Scale(0.95)),
				lightboxBtnTransition,
			).Role(ui.RoleButton).Tooltip(i18n.T("重置缩放"))
			pctBtn.OnClick(cfg.onResetZoom)
			pctBtn.Children(func() {
				ui.Text(cfg.percentText).Style(
					s.FontSize(11.5),
					s.FontWeight(550),
					s.FontFeatures("tnum"),
					s.TextColor(pal.text),
				)
			})

			iconGhost("lightbox-zoom-in", cfg.zoomInLabel, iconPlus, cfg.onZoomIn)

			ui.Box().Style(
				s.Width(1),
				s.Height(14),
				s.Margin(0, 4),
				s.Background(pal.sep),
			)

			fitBtn := ui.Row().Key("lightbox-fit-toggle").Style(
				s.Height(28),
				s.Padding(0, 10),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Background(func() s.Color {
					if cfg.fitActive != nil && cfg.fitActive() {
						return pal.accentSoft
					}
					return s.Transparent
				}),
				s.Hover(s.Background(pal.surfaceHover)),
				s.Pressed(s.Scale(0.96)),
				lightboxBtnTransition,
			).Role(ui.RoleButton)
			fitBtn.OnClick(cfg.onToggleFit)
			fitBtn.Children(func() {
				ui.Text(cfg.fitText).Style(
					s.FontSize(11.5),
					s.FontWeight(500),
					s.TextColor(func() s.Color {
						if cfg.fitActive != nil && cfg.fitActive() {
							return pal.accent
						}
						return pal.textMuted
					}),
				)
			})
		})
	})
}

// paintLightboxBitmap crops dst strictly to the visible viewport r and paints
// only the visible bitmap sub-region via ImageRegion so extreme zoom levels
// never overflow the stage or produce oversized off-screen GPU quads.
func paintLightboxBitmap(p *ui.Painter, bitmap *ui.Bitmap, dst, clip ui.Rect) {
	if bitmap == nil || dst.W <= 0 || dst.H <= 0 {
		return
	}
	visX0 := max(dst.X, clip.X)
	visY0 := max(dst.Y, clip.Y)
	visX1 := min(dst.X+dst.W, clip.X+clip.W)
	visY1 := min(dst.Y+dst.H, clip.Y+clip.H)
	if visX1 <= visX0 || visY1 <= visY0 {
		return
	}
	bw, bh := bitmap.Size()
	if bw <= 0 || bh <= 0 {
		return
	}
	sx0 := (visX0 - dst.X) / dst.W * float32(bw)
	sy0 := (visY0 - dst.Y) / dst.H * float32(bh)
	sw := (visX1 - visX0) / dst.W * float32(bw)
	sh := (visY1 - visY0) / dst.H * float32(bh)
	p.ImageRegion(
		bitmap,
		ui.Rect{X: sx0, Y: sy0, W: sw, H: sh},
		ui.Rect{X: visX0, Y: visY0, W: visX1 - visX0, H: visY1 - visY0},
	)
}

// paintLightboxSVG paints svg at dst while keeping the underlying raster target
// below MyGo's 4096px SVG ceiling. Beyond lightboxMaxSVGPixels, the SVG is
// rasterized once at high resolution and scaled by GPU transform so it remains
// crisp and never disappears at extreme zoom or HiDPI scales.
func paintLightboxSVG(p *ui.Painter, svg *ui.SVG, dst ui.Rect) {
	if svg == nil || dst.W <= 0 || dst.H <= 0 {
		return
	}
	dpi := p.Scale()
	if dpi <= 0 {
		dpi = 1
	}
	devW, devH := dst.W*dpi, dst.H*dpi
	if devW <= lightboxMaxSVGPixels && devH <= lightboxMaxSVGPixels {
		p.Image(svg, snapSVGRect(dst), ui.Contain)
		return
	}
	fit := min(lightboxMaxSVGPixels/devW, lightboxMaxSVGPixels/devH)
	if fit <= 0 {
		return
	}
	baseRect := ui.Rect{X: dst.X, Y: dst.Y, W: dst.W * fit, H: dst.H * fit}
	invFit := 1 / fit
	p.Transform(ui.Scaling(invFit, invFit).Around(dst.X, dst.Y), func() {
		p.Image(svg, baseRect, ui.Contain)
	})
}

func rectContainsPoint(r ui.Rect, x, y float32) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// attachLightboxPointer handles smooth drag-to-pan, double-click zoom toggle
// inside contentRect, and single-click dismiss on empty backdrop space outside
// contentRect.
func attachLightboxPointer(
	canvas ui.Element,
	contentRect func() ui.Rect,
	onPan func(dx, dy float32),
	onDoubleClick func(x, y float32),
	onDismiss func(),
) {
	var (
		down       bool
		dragged    bool
		pressPt    ui.Point
		lastPt     ui.Point
		pressClick int
	)
	canvas.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			down = true
			dragged = false
			pressPt = ui.Point{X: ev.X, Y: ev.Y}
			lastPt = pressPt
			pressClick = ev.Clicks
			if ev.Clicks == 2 && rectContainsPoint(contentRect(), ev.X, ev.Y) {
				down = false
				if onDoubleClick != nil {
					onDoubleClick(ev.X, ev.Y)
				}
			}
		case ui.PointerMove:
			if !down {
				return
			}
			dx, dy := ev.X-lastPt.X, ev.Y-lastPt.Y
			lastPt = ui.Point{X: ev.X, Y: ev.Y}
			if !dragged {
				tdx, tdy := ev.X-pressPt.X, ev.Y-pressPt.Y
				if tdx*tdx+tdy*tdy >= lightboxDragThreshold*lightboxDragThreshold {
					dragged = true
				}
			}
			if dragged && (dx != 0 || dy != 0) && onPan != nil {
				onPan(dx, dy)
			}
		case ui.PointerRelease:
			if !down {
				return
			}
			wasDragged := dragged
			clicks := pressClick
			down = false
			dragged = false
			if !wasDragged && clicks == 1 && !rectContainsPoint(contentRect(), ev.X, ev.Y) {
				if onDismiss != nil {
					onDismiss()
				}
			}
		case ui.PointerCancel:
			down = false
			dragged = false
		}
	})
}
