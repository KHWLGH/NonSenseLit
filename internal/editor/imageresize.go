package editor

import (
	"fmt"
	"math"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/canvasinput"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type imageResize struct {
	id    string
	width float32
}

func (e *Editor) imageHandles(id string, hovered *ui.Signal[string], layoutUpdate *ui.Signal[uint64]) {
	current := func() *row {
		e.mount.revision.Get()
		if layoutUpdate != nil {
			layoutUpdate.Get()
		}
		if i, ok := e.rowIDs[id]; ok {
			return e.indexedRow(i)
		}
		return nil
	}
	for _, side := range []int{-1, 1} {
		h := ui.Box().Key(fmt.Sprintf("resize-image:%s:%d", id, side)).
			Style(
				s.Position(s.Absolute),
				s.Cursor(s.CursorResizeEW),
				s.Radius(5),
				s.Background(e.page.Popover),
				s.BorderWidth(1),
				s.BorderColor(e.page.TableLine),
				s.Width(8),
				s.Height(32),
				s.Hover(s.BorderColor(s.Palette.Accent), s.Background(e.page.Popover)),
				s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Accent)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Colors: true}),
			).
			Focusable().Role(ui.RoleSlider).Label(i18n.T("调整图片宽度"))
		handleHover := hoverSignal(h)
		ui.Effect(func() {
			r := current()
			if r == nil || r.picture == nil {
				h.Hidden(true)
				return
			}
			rect := r.picture.bounds
			x := rect.X - 4
			if side > 0 {
				x += rect.W
			}
			h.Style(s.Left(x), s.Top(rect.Y+rect.H/2-16))
			h.Value(fmt.Sprintf("%.0f", rect.W))
			h.Hidden(!handleHover.Get() && !h.Focused() && hovered.Get() != id && e.imageResize.id != id && !e.hovered(rect, 12) && e.LeafAt(e.Caret).Block.ID != id)
		})
		dragBy(h, func(dx, _ float32) {
			r := current()
			if r == nil || r.picture == nil {
				return
			}
			if e.imageResize.id != id {
				e.imageResize = imageResize{id, r.picture.bounds.W}
			}
			mult := float32(2)
			if align := r.leaf.Block.Align; align == "left" || align == "right" {
				mult = 1
			}
			e.imageResize.width = max(48, min(r.rect.W, e.imageResize.width+float32(side)*mult*dx))
			e.ready = false
			e.invalidate()
		}, func(canceled bool) {
			if e.imageResize.id != id {
				return
			}
			if !canceled {
				e.SetImageWidth(id, e.imageResize.width/e.zoomFactor())
			}
			e.imageResize = imageResize{}
			e.ready = false
			e.invalidate()
		})
		h.OnKey(func(ev ui.KeyEvent) bool {
			r := current()
			if r == nil || r.picture == nil {
				return false
			}
			z := e.zoomFactor()
			switch ev.Key {
			case ui.KeyLeft, ui.KeyDown:
				e.SetImageWidth(id, max(48, r.picture.bounds.W-10)/z)
			case ui.KeyRight, ui.KeyUp:
				e.SetImageWidth(id, min(r.rect.W, r.picture.bounds.W+10)/z)
			case ui.KeyHome:
				e.SetImageWidth(id, 0)
			case ui.KeyEscape:
				e.imageResize = imageResize{}
				e.ready = false
			default:
				return false
			}
			e.invalidate()
			return true
		})
	}
}

func (v *imageViewer) fitScale(w, h float32) float32 {
	iw, ih := v.intrinsicSize()
	availW := max(120, w-80)
	availH := max(120, h-132)
	return min(float32(1), availW/max(1, iw), availH/max(1, ih))
}

func (v *imageViewer) scaleFor(w, h float32) float32 {
	if v.zoom > 0 {
		return v.zoom
	}
	if v.actual {
		return 1
	}
	return v.fitScale(w, h)
}

func (v *imageViewer) zoomAt(scale, x, y, w, h float32) {
	old := v.scaleFor(w, h)
	next := max(lightboxMinZoom, min(lightboxMaxZoom, scale))
	ratio := next / old
	v.pan.X = (v.pan.X-(x-w/2))*ratio + (x - w/2)
	v.pan.Y = (v.pan.Y-(y-h/2))*ratio + (y - h/2)
	v.zoom, v.actual = next, next == 1
	v.clampPan(w, h)
}

func (v *imageViewer) clampPan(w, h float32) {
	iw, ih := v.intrinsicSize()
	scale := v.scaleFor(w, h)
	var x, y float32
	if iw*scale > w {
		x = (iw*scale-w)/2 + 24
	}
	if ih*scale > h {
		y = (ih*scale-h)/2 + 68
	}
	v.pan.X = max(-x, min(x, v.pan.X))
	v.pan.Y = max(-y, min(y, v.pan.Y))
}

func (e *Editor) imageCanvas(w, h float32, updates *ui.Signal[uint64], pal lightboxPalette, onDismiss func()) {
	c := ui.Current()
	v := &e.imageViewer
	canvas := ui.Box().Key("preview-canvas").Style(
		s.Width(w),
		s.Height(h),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorGrab),
		s.Pressed(s.Cursor(s.CursorGrabbing)),
	).Focusable().Role(ui.RoleImage).Label(i18n.T("图片预览画布：滚轮缩放，拖动平移"))
	winActive := c.WindowActive()
	winHidden := c.WindowHidden()
	ui.Effect(func() {
		updates.Get()
		_ = winActive.Get()
		_ = winHidden.Get()
		canvas.Repaint()
	})
	attachLightboxPointer(
		canvas,
		func() ui.Rect { return v.lastDst },
		func(dx, dy float32) {
			v.pan.X += dx
			v.pan.Y += dy
			v.clampPan(w, h)
			v.shownPan = v.pan
			canvas.Repaint()
		},
		func(x, y float32) {
			fit := v.fitScale(w, h)
			cur := v.scaleFor(w, h)
			if v.zoom > 0 || v.actual {
				v.zoom, v.actual, v.pan = 0, false, ui.Point{}
			} else if fit < 0.85 {
				v.zoomAt(1, x, y, w, h)
			} else {
				v.zoomAt(cur*2, x, y, w, h)
			}
			updates.Set(updates.Peek() + 1)
		},
		onDismiss,
	)

	handleCanvasInput := canvasinput.Handler(func(ev canvasinput.Event) bool {
		defer func() { updates.Set(updates.Peek() + 1) }()
		if ev.Kind == canvasinput.Zoom {
			v.zoomAt(v.scaleFor(w, h)*ev.Scale, ev.X, ev.Y, w, h)
			v.shownScale = v.scaleFor(w, h)
			v.shownPan = v.pan
			return true
		}
		if ev.Kind == canvasinput.Scroll {
			v.zoomAt(v.scaleFor(w, h)*float32(math.Exp(-float64(ev.DY)*.003)), ev.X, ev.Y, w, h)
			return true
		}
		if ev.Kind == canvasinput.KeyDown {
			switch ev.Key {
			case ui.KeyEqual:
				v.zoomAt(v.scaleFor(w, h)*1.2, w/2, h/2, w, h)
			case ui.KeyMinus:
				v.zoomAt(v.scaleFor(w, h)/1.2, w/2, h/2, w, h)
			case ui.KeyLeft:
				v.pan.X += 32
			case ui.KeyRight:
				v.pan.X -= 32
			case ui.KeyUp:
				v.pan.Y += 32
			case ui.KeyDown:
				v.pan.Y -= 32
			case ui.Key0:
				v.zoom, v.actual, v.pan = 0, false, ui.Point{}
			default:
				return false
			}
			v.clampPan(w, h)
			return true
		}
		return false
	})
	handleCanvasInput.Keys(canvas)
	handleCanvasInput.Gestures(canvas)
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		awake := winActive.Peek() && !winHidden.Peek()
		v.clampPan(w, h)
		targetScale := v.scaleFor(w, h)
		targetPan := v.pan
		now := p.Now()
		reduceMotion := p.Preferences().ReduceMotion
		if v.shownScale <= 0 || reduceMotion {
			v.shownScale, v.shownPan, v.zoomAtTime = targetScale, targetPan, now
		} else {
			dt := now.Sub(v.zoomAtTime).Seconds()
			v.zoomAtTime = now
			if dt > 0 && dt < 0.25 {
				alpha := 1 - float32(math.Exp(-dt/0.036))
				v.shownScale += (targetScale - v.shownScale) * alpha
				v.shownPan.X += (targetPan.X - v.shownPan.X) * alpha
				v.shownPan.Y += (targetPan.Y - v.shownPan.Y) * alpha
			}
			if math.Abs(float64(targetScale-v.shownScale)) < 0.0015 &&
				math.Abs(float64(targetPan.X-v.shownPan.X)) < 0.35 &&
				math.Abs(float64(targetPan.Y-v.shownPan.Y)) < 0.35 {
				v.shownScale, v.shownPan = targetScale, targetPan
			} else if awake {
				p.RepaintNext()
			}
		}
		if awake && !reduceMotion && !v.openedAt.IsZero() && v.origin.W > 0 && v.origin.H > 0 {
			if elapsed := now.Sub(v.openedAt); elapsed >= 0 && elapsed < 180*time.Millisecond {
				p.RepaintNext()
			}
		}

		scale, pan := v.shownScale, v.shownPan
		if scale <= 0 {
			scale = targetScale
		}
		iw, ih := v.intrinsicSize()
		pw, ph := iw*scale, ih*scale
		dst := ui.Rect{X: r.X + (w-pw)/2 + pan.X, Y: r.Y + (h-ph)/2 + pan.Y, W: pw, H: ph}
		if !reduceMotion && !v.openedAt.IsZero() && v.origin.W > 0 && v.origin.H > 0 {
			const heroDur = 180 * time.Millisecond
			if elapsed := p.Now().Sub(v.openedAt); elapsed >= 0 && elapsed < heroDur {
				u := float32(elapsed) / float32(heroDur)
				inv := 1 - u
				k := 1 - inv*inv*inv
				dst = ui.Rect{
					X: v.origin.X + (dst.X-v.origin.X)*k,
					Y: v.origin.Y + (dst.Y-v.origin.Y)*k,
					W: v.origin.W + (dst.W-v.origin.W)*k,
					H: v.origin.H + (dst.H-v.origin.H)*k,
				}
			}
		}
		v.lastDst = ui.Rect{X: dst.X - r.X, Y: dst.Y - r.Y, W: dst.W, H: dst.H}

		p.Clip(r, 0, func() {
			dark := e.lightboxTheme(c).Dark
			if bitmap := v.bitmapFor(dark); bitmap != nil {
				if dst.W <= w*2.5 && dst.H <= h*2.5 {
					p.Shadow(dst, 6, 0, 18, 42, -8, pal.imageShadow)
				}
				if awake && !reduceMotion {
					res := ImageResource{Bitmap: bitmap, Frames: v.frames, Delays: v.delays, LoopCount: v.loopCount, LoadedAt: v.openedAt}
					bitmap = res.playbackBitmap(p, bitmap)
				}
				paintLightboxBitmap(p, bitmap, dst, r)
				if dst.W <= w*2.5 && dst.H <= h*2.5 {
					p.Border(dst, pal.imageBorder, 1, 4)
				}
			} else if svg := v.svgFor(dark); svg != nil {
				// Float SVGs on a theme-matched paper plate so transparent diagrams
				// stay crisp and grounded against the translucent vellum backdrop.
				platePad := min(float32(12), max(float32(6), 10*min(scale, 1.25)))
				plate := ui.Rect{
					X: dst.X - platePad,
					Y: dst.Y - platePad,
					W: dst.W + platePad*2,
					H: dst.H + platePad*2,
				}
				v.lastDst = ui.Rect{X: plate.X - r.X, Y: plate.Y - r.Y, W: plate.W, H: plate.H}
				if plate.W <= w*2.5 && plate.H <= h*2.5 {
					p.Shadow(plate, 8, 0, 18, 42, -8, pal.imageShadow)
				}
				visPlate := ui.Rect{
					X: max(plate.X, r.X-12),
					Y: max(plate.Y, r.Y-12),
					W: min(plate.X+plate.W, r.X+r.W+12) - max(plate.X, r.X-12),
					H: min(plate.Y+plate.H, r.Y+r.H+12) - max(plate.Y, r.Y-12),
				}
				if visPlate.W > 0 && visPlate.H > 0 {
					p.Fill(visPlate, pal.plateBg, 8)
				}
				paintLightboxSVG(p, svg, dst)
				if plate.W <= w*2.5 && plate.H <= h*2.5 {
					p.Border(plate, pal.imageBorder, 1, 8)
				}
			}
		})
	})
}
