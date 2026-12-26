package main

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-dev/neohm/source/internal/ha"
)

// sceneHeight is the minimum height of the vector scene at the top of a device page.
const sceneHeight core.Points = 142

var (
	bodyTop    = rgb(252, 253, 255)
	bodyBottom = rgb(214, 221, 236)
	bodyEdge   = rgb(132, 138, 152)
)

type fanSpin struct {
	angle float64
	at    time.Time
}

// deviceScene renders the animated vector drawing for entity s on core.Canvas.
func deviceScene(cx *core.Scope, sFn func() ha.State, vFn func() tileView, amountFn func() float64, onPress func()) core.Node {
	phase := core.NewSignal(cx, 0.0)
	spin := &fanSpin{}

	// Request display frames while an animated scene is active and reduced motion is off.
	cx.Effect(func() {
		s := sFn()
		v := vFn()
		still := cx.Env().ReduceMotion()
		if still {
			return
		}
		animates := false
		switch s.Domain() {
		case "fan", "vacuum":
			animates = v.lit
		case "media_player":
			animates = s.State == "playing"
		case "light", "cover", "lock":
			animates = false
		default:
			animates = v.lit
		}
		if !animates {
			spin.at = time.Time{}
			return
		}
		var stop func()
		var tick func(at time.Time)
		tick = func(at time.Time) {
			phase.Set(float64(at.UnixNano()) / 1e9)
			stop = cx.RequestAnimationFrame(tick)
		}
		stop = cx.RequestAnimationFrame(tick)
		cx.Cleanup(func() {
			if stop != nil {
				stop()
			}
		})
	})

	domain := core.Untracked(cx, func() string { return sFn().Domain() })

	var content core.Node
	if domain == "light" || domain == "fan" || domain == "cover" || domain == "lock" || domain == "vacuum" || domain == "media_player" {
		content = core.Canvas{
			TestID: "device-scene",
			Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
			Draw: func(d *core.Drawing, sz core.Size) {
				s := sFn()
				v := vFn()
				lit := float32(0)
				if v.lit {
					lit = 1
				}
				more := float32(amountFn())
				now := phase.Get()
				still := cx.Env().ReduceMotion()
				w, h := float32(sz.Width), float32(sz.Height)
				switch s.Domain() {
				case "light":
					drawLamp(d, w, h, v.color, lit, more)
				case "fan":
					drawFan(d, w, h, v.color, lit, more, spin, now, still)
				case "cover":
					drawWindow(d, w, h, v.color, more, s.Str("device_class") == "curtain")
				case "lock":
					drawLock(d, w, h, v.color, lit)
				case "vacuum":
					drawVacuum(d, w, h, v.color, lit, spin, now, still)
				case "media_player":
					playing := s.State == "playing"
					title := s.Str("media_title")
					if s.Str("device_class") == "tv" {
						drawScreen(d, w, h, v.color, lit, playing, title, now, still)
					} else {
						drawSpeaker(d, w, h, v.color, lit, playing, now, still)
					}
				}
			},
		}
	} else {
		content = core.View{
			Style: core.Style{
				Width:          core.Pct(100),
				Height:         core.Pct(100),
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
				Position:       core.Relative,
			},
			Children: []core.Node{
				core.Canvas{
					TestID: "device-scene",
					Style: core.Style{
						Position:      core.Absolute,
						Top:           core.Pt(0),
						Left:          core.Pt(0),
						Right:         core.Pt(0),
						Bottom:        core.Pt(0),
						PointerEvents: core.PointerEventsNone,
					},
					Draw: func(d *core.Drawing, sz core.Size) {
						v := vFn()
						lit := float32(0)
						if v.lit {
							lit = 1
						}
						drawRipples(d, float32(sz.Width), float32(sz.Height), v.color, lit, phase.Get(), cx.Env().ReduceMotion())
					},
				},
				core.View{
					StyleFunc: func() core.Style {
						v := vFn()
						s := core.Style{CornerRadius: 38}
						if v.lit {
							s.Shadows = []core.BoxShadow{{Offset: core.Point{Y: 10}, Blur: 36, Color: withAlpha(v.color, 0.45)}}
						}
						return s
					},
					Children: []core.Node{deviceDisc(vFn, 76)},
				},
			},
		}
	}

	return core.View{
		TestID: "device-scene-box",
		StyleFunc: func() core.Style {
			st := core.Style{
				Width:      core.Pct(100),
				FlexGrow:   1,
				MinHeight:  core.Pt(sceneHeight),
				FlexShrink: core.NoShrink,
			}
			if !sFn().Available() {
				st.Opacity = core.Alpha(0.45)
			}
			return st
		},
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []core.Node{content},
	}
}

func stageOriginY(h float32) float32 { return (h - float32(sceneHeight)) / 2 }

func drawLine(d *core.Drawing, x0, y0, x1, y1, width float32, col core.Color) {
	d.SetStrokeColor(col)
	d.SetLineWidth(width)
	d.SetLineCap(core.CapRound)
	d.BeginPath()
	d.MoveTo(x0, y0)
	d.LineTo(x1, y1)
	d.Stroke()
}

func drawLamp(d *core.Drawing, rw, rh float32, col core.Color, lit, amount float32) {
	ceiling := float32(0)
	sy := stageOriginY(rh)
	sh := float32(sceneHeight)
	cx := rw / 2
	top := sy + 18
	const w, h float32 = 112, 44
	bright := lit * (0.3 + 0.7*amount)
	rim := top + h

	// Light cone to floor.
	var cone core.Path
	cone.MoveTo(cx-w/2+8, rim).LineTo(cx+w/2-8, rim).LineTo(rw*0.92, sy+sh).LineTo(rw*0.08, sy+sh).ClosePath()
	d.SetFillGradient(core.CanvasLinear(0, rim, 0, sy+sh,
		core.GradientStop{Offset: 0, Color: withAlpha(col, 0.32*bright)},
		core.GradientStop{Offset: 1, Color: withAlpha(col, 0)},
	))
	d.FillPath(&cone, core.NonZero)

	// Floor glow.
	if bright > 0 {
		d.Save()
		d.SetShadow(withAlpha(col, 0.30*bright), 0, 0, 22)
		d.SetFillColor(withAlpha(col, 0.12*bright))
		d.BeginPath()
		d.RoundRect(cx-90, sy+sh-8, 180, 6, 3)
		d.Fill()
		d.Restore()
	}

	// Cord.
	drawLine(d, cx, ceiling, cx, top+2, 2, rgba(255, 255, 255, 0.35))

	// Bulb.
	d.Save()
	if bright > 0 {
		d.SetShadow(withAlpha(col, 0.80*bright), 0, 0, 28)
	}
	d.SetFillColor(mixColor(rgb(120, 128, 148), mixColor(col, rgb(255, 255, 255), 0.4), lit))
	d.BeginPath()
	d.RoundRect(cx-13, rim-13, 26, 26, 13)
	d.Fill()
	d.Restore()

	// Shade.
	var shade core.Path
	shade.MoveTo(cx-14, top).LineTo(cx+14, top).
		CubicTo(cx+38, top+4, cx+w/2, top+22, cx+w/2, rim).LineTo(cx-w/2, rim).
		CubicTo(cx-w/2, top+22, cx-38, top+4, cx-14, top).ClosePath()
	d.SetFillGradient(core.CanvasLinear(0, top, 0, rim,
		core.GradientStop{Offset: 0, Color: bodyTop},
		core.GradientStop{Offset: 1, Color: bodyBottom},
	))
	d.FillPath(&shade, core.NonZero)

	d.SetFillColor(bodyEdge)
	d.BeginPath()
	d.RoundRect(cx-w/2, rim-3, w, 3, 1.5)
	d.Fill()
}

func drawFan(d *core.Drawing, rw, rh float32, col core.Color, lit, amount float32, spin *fanSpin, nowSec float64, still bool) {
	sy := stageOriginY(rh)
	cx, cy := rw/2, sy+float32(sceneHeight)/2
	const radius float32 = 62
	speed := float64(lit) * (90 + 630*float64(amount))
	now := time.Unix(0, int64(nowSec*1e9))
	if !spin.at.IsZero() && !still && nowSec > 0 {
		dt := now.Sub(spin.at).Seconds()
		if dt > 0 && dt < 0.25 {
			spin.angle = math.Mod(spin.angle+dt*speed, 360)
		}
	}
	if nowSec > 0 {
		spin.at = now
	}

	d.Save()
	if lit > 0 {
		d.SetShadow(withAlpha(col, 0.35*lit), 0, 0, 30)
	}
	d.SetFillColor(mixColor(rgba(255, 255, 255, 0.05), withAlpha(col, 0.14), lit*amount))
	d.BeginPath()
	d.RoundRect(cx-radius, cy-radius, 2*radius, 2*radius, radius)
	d.Fill()
	d.Restore()

	for _, g := range []float32{radius * 0.45, radius * 0.75} {
		d.SetStrokeColor(rgba(255, 255, 255, 0.10))
		d.SetLineWidth(1)
		d.BeginPath()
		d.RoundRect(cx-g, cy-g, 2*g, 2*g, g)
		d.Stroke()
	}

	blade := mixColor(rgb(226, 232, 244), mixColor(col, rgb(255, 255, 255), 0.45), lit)
	for i := range 3 {
		d.Save()
		d.Translate(cx, cy)
		d.Rotate(float32((spin.angle + float64(i)*120) * math.Pi / 180))
		var b core.Path
		b.MoveTo(0, -8).CubicTo(28, -18, 30, -52, 6, -56).CubicTo(-14, -56, -16, -30, 0, -8).ClosePath()
		d.SetFillColor(withAlpha(blade, 0.92))
		d.FillPath(&b, core.NonZero)
		d.Restore()
	}

	d.SetStrokeColor(withAlpha(rgb(226, 232, 244), 0.75))
	d.SetLineWidth(3)
	d.BeginPath()
	d.RoundRect(cx-radius, cy-radius, 2*radius, 2*radius, radius)
	d.Stroke()

	d.SetFillGradient(core.CanvasLinear(0, cy-13, 0, cy+13,
		core.GradientStop{Offset: 0, Color: bodyTop},
		core.GradientStop{Offset: 1, Color: bodyBottom},
	))
	d.BeginPath()
	d.RoundRect(cx-13, cy-13, 26, 26, 13)
	d.Fill()

	d.SetFillColor(mixColor(inkMuted, col, lit))
	d.BeginPath()
	d.RoundRect(cx-4, cy-4, 8, 8, 4)
	d.Fill()
}

func drawWindow(d *core.Drawing, rw, rh float32, col core.Color, amount float32, curtain bool) {
	sy := stageOriginY(rh)
	const w, h float32 = 176, 112
	wx, wy := (rw-w)/2, sy+18
	glow := 0.25 + 0.75*amount

	d.Save()
	d.SetShadow(withAlpha(rgb(150, 190, 255), 0.30*glow), 0, 0, 34)
	d.SetFillGradient(core.CanvasLinear(0, wy, 0, wy+h,
		core.GradientStop{Offset: 0, Color: withAlpha(rgb(110, 160, 245), 0.2+0.5*glow)},
		core.GradientStop{Offset: 1, Color: withAlpha(rgb(255, 196, 150), 0.1+0.35*glow)},
	))
	d.BeginPath()
	d.RoundRect(wx, wy, w, h, 10)
	d.Fill()
	d.Restore()

	drawLine(d, wx+w/2, wy, wx+w/2, wy+h, 2, rgba(255, 255, 255, 0.30))
	drawLine(d, wx, wy+h/2, wx+w, wy+h/2, 2, rgba(255, 255, 255, 0.30))

	covered := 1 - amount
	fabric := mixColor(col, rgb(255, 255, 255), 0.25)
	if curtain {
		cw := (w/2 + 14) * (0.16 + 0.84*covered)
		for _, left := range []bool{true, false} {
			px := wx - 10
			if !left {
				px = wx + w + 10 - cw
			}
			py, ph := wy-8, h+18
			d.SetFillGradient(core.CanvasLinear(0, py, 0, py+ph,
				core.GradientStop{Offset: 0, Color: withAlpha(fabric, 0.95)},
				core.GradientStop{Offset: 1, Color: mixColor(fabric, panelBottom, 0.35)},
			))
			d.BeginPath()
			d.RoundRect(px, py, cw, ph, 4)
			d.Fill()
			folds := max(2, int(cw/14))
			for i := 1; i < folds; i++ {
				fx := px + cw*float32(i)/float32(folds)
				drawLine(d, fx, py+4, fx, py+ph-2, 2, withAlpha(panelBottom, 0.18))
			}
		}
		d.SetFillColor(bodyEdge)
		d.BeginPath()
		d.RoundRect(wx-22, wy-12, w+44, 4, 2)
		d.Fill()
		return
	}

	d.SetStrokeColor(rgba(255, 255, 255, 0.55))
	d.SetLineWidth(3)
	d.BeginPath()
	d.RoundRect(wx, wy, w, h, 10)
	d.Stroke()

	d.Save()
	d.BeginPath()
	d.RoundRect(wx, wy, w, h, 10)
	d.Clip()
	down := h * covered
	for y := wy; y < wy+down; y += 9 {
		d.SetFillGradient(core.CanvasLinear(0, y, 0, y+7.5,
			core.GradientStop{Offset: 0, Color: fabric},
			core.GradientStop{Offset: 1, Color: mixColor(fabric, panelBottom, 0.3)},
		))
		d.BeginPath()
		d.RoundRect(wx, y, w, 7.5, 1.5)
		d.Fill()
	}
	d.SetFillColor(bodyEdge)
	d.BeginPath()
	d.RoundRect(wx, wy+down-3, w, 4, 2)
	d.Fill()
	d.Restore()

	d.SetFillColor(bodyBottom)
	d.BeginPath()
	d.RoundRect(wx-8, wy-10, w+16, 10, 4)
	d.Fill()
}

func drawLock(d *core.Drawing, rw, rh float32, col core.Color, lit float32) {
	sy := stageOriginY(rh)
	cx := rw / 2
	const w, h float32 = 84, 64
	bx, by := cx-w/2, sy+float32(sceneHeight)-h-12
	lift := 18 * lit

	var shackle core.Path
	sx, top := float32(24), by-40-lift
	shackle.MoveTo(cx-sx, by+4-lift*0.2).LineTo(cx-sx, top+sx).
		CubicTo(cx-sx, top-6, cx+sx, top-6, cx+sx, top+sx).LineTo(cx+sx, by+4-lift)
	d.SetStrokeColor(rgb(196, 204, 222))
	d.SetLineWidth(10)
	d.SetLineCap(core.CapRound)
	d.StrokePath(&shackle)

	if lit > 0 {
		d.Save()
		d.SetShadow(withAlpha(col, 0.50*lit), 0, 0, 36)
		d.SetFillColor(withAlpha(col, 0.10*lit))
		d.BeginPath()
		d.RoundRect(bx, by, w, h, 16)
		d.Fill()
		d.Restore()
	}

	d.Save()
	d.SetShadow(rgba(0, 0, 0, 0.35), 0, 8, 20)
	d.SetFillGradient(core.CanvasLinear(0, by, 0, by+h,
		core.GradientStop{Offset: 0, Color: bodyTop},
		core.GradientStop{Offset: 1, Color: bodyBottom},
	))
	d.BeginPath()
	d.RoundRect(bx, by, w, h, 16)
	d.Fill()
	d.Restore()

	hole := mixColor(rgb(60, 68, 90), col, lit)
	d.SetFillColor(hole)
	d.BeginPath()
	d.RoundRect(cx-7, by+20, 14, 14, 7)
	d.Fill()
	d.BeginPath()
	d.RoundRect(cx-3, by+28, 6, 16, 3)
	d.Fill()
}

func drawVacuum(d *core.Drawing, rw, rh float32, col core.Color, lit float32, spin *fanSpin, nowSec float64, still bool) {
	sy := stageOriginY(rh)
	cx, cy := rw/2, sy+float32(sceneHeight)/2+4
	const radius float32 = 58
	now := time.Unix(0, int64(nowSec*1e9))
	if !spin.at.IsZero() && !still && nowSec > 0 {
		dt := now.Sub(spin.at).Seconds()
		if dt > 0 && dt < 0.25 {
			spin.angle = math.Mod(spin.angle+dt*540*float64(lit), 360)
		}
	}
	if nowSec > 0 {
		spin.at = now
	}

	// Side brushes under the front of the body.
	for _, side := range []float32{-1, 1} {
		bx, by := cx+side*40, cy-38
		d.Save()
		d.Translate(bx, by)
		d.Rotate(float32(spin.angle*math.Pi/180) * side)
		for k := range 3 {
			d.Save()
			d.Rotate(float32(k) * 120 * math.Pi / 180)
			drawLine(d, 0, 0, 0, -22, 2, rgba(255, 255, 255, 0.50))
			d.Restore()
		}
		d.Restore()
	}

	if lit > 0 {
		d.Save()
		d.SetShadow(withAlpha(col, 0.40*lit), 0, 0, 34)
		d.SetFillColor(withAlpha(col, 0.12*lit))
		d.BeginPath()
		d.RoundRect(cx-radius, cy-radius, 2*radius, 2*radius, radius)
		d.Fill()
		d.Restore()
	}

	d.Save()
	d.SetShadow(rgba(0, 0, 0, 0.35), 0, 8, 20)
	d.SetFillGradient(core.CanvasLinear(0, cy-radius, 0, cy+radius,
		core.GradientStop{Offset: 0, Color: bodyTop},
		core.GradientStop{Offset: 1, Color: bodyBottom},
	))
	d.BeginPath()
	d.RoundRect(cx-radius, cy-radius, 2*radius, 2*radius, radius)
	d.Fill()
	d.Restore()

	// Front bumper arc.
	var bumper core.Path
	bumper.MoveTo(cx-radius+8, cy-18).CubicTo(cx-radius+14, cy-radius-4, cx+radius-14, cy-radius-4, cx+radius-8, cy-18)
	d.SetStrokeColor(withAlpha(bodyEdge, 0.60))
	d.SetLineWidth(3)
	d.StrokePath(&bumper)

	// Sensor turret.
	d.SetFillGradient(core.CanvasLinear(0, cy-17, 0, cy+17,
		core.GradientStop{Offset: 0, Color: rgb(70, 78, 100)},
		core.GradientStop{Offset: 1, Color: rgb(36, 42, 62)},
	))
	d.BeginPath()
	d.RoundRect(cx-17, cy-17, 34, 34, 17)
	d.Fill()

	// Status LED.
	d.Save()
	if lit > 0 {
		d.SetShadow(withAlpha(col, 0.90*lit), 0, 0, 10)
	}
	d.SetFillColor(mixColor(rgb(160, 168, 186), col, lit))
	d.BeginPath()
	d.RoundRect(cx-5, cy+26, 10, 10, 5)
	d.Fill()
	d.Restore()
}

func drawScreen(d *core.Drawing, rw, rh float32, col core.Color, lit float32, playing bool, title string, now float64, still bool) {
	sy := stageOriginY(rh)
	cx := rw / 2
	const w, h float32 = 184, 108
	tx, ty := cx-w/2, sy+6

	d.Save()
	if lit > 0 {
		d.SetShadow(withAlpha(col, 0.40*lit), 0, 0, 40)
	}
	d.SetFillColor(rgb(18, 24, 42))
	d.BeginPath()
	d.RoundRect(tx, ty, w, h, 12)
	d.Fill()
	d.Restore()

	d.SetStrokeColor(rgba(255, 255, 255, 0.14))
	d.SetLineWidth(1)
	d.BeginPath()
	d.RoundRect(tx, ty, w, h, 12)
	d.Stroke()

	sx, sy0, sw, sh := tx+5, ty+5, w-10, h-10
	d.SetFillGradient(core.CanvasLinear(sx, sy0, sx+sw, sy0+sh,
		core.GradientStop{Offset: 0, Color: mixColor(rgb(10, 14, 28), col, 0.55*lit)},
		core.GradientStop{Offset: 1, Color: mixColor(rgb(10, 14, 28), lavender, 0.40*lit)},
	))
	d.BeginPath()
	d.RoundRect(sx, sy0, sw, sh, 8)
	d.Fill()

	if lit > 0 && title != "" {
		d.Save()
		d.BeginPath()
		d.RoundRect(sx, sy0, sw, sh, 8)
		d.Clip()
		d.SetFillColor(withAlpha(ink, lit))
		d.SetTextAlign(core.TextAlignLeft)
		d.SetTextBaseline(core.BaselineTop)
		d.FillText(title, sx+12, sy0+10, core.Font{Size: 12, Weight: core.FontWeightSemibold})
		d.Restore()
	}

	if lit > 0 {
		equalizer(d, sx+12, sy0+sh-34, 60, 24, withAlpha(ink, 0.85*lit), playing, now, still)
	}

	// Stand.
	d.SetFillColor(bodyEdge)
	d.BeginPath()
	d.RoundRect(cx-4, ty+h, 8, 12, 1)
	d.Fill()
	d.SetFillColor(bodyBottom)
	d.BeginPath()
	d.RoundRect(cx-34, ty+h+11, 68, 4, 2)
	d.Fill()
}

func drawSpeaker(d *core.Drawing, rw, rh float32, col core.Color, lit float32, playing bool, now float64, still bool) {
	sy := stageOriginY(rh)
	cx := rw / 2
	const w, h float32 = 88, 128
	bx, by := cx-w/2, sy+(float32(sceneHeight)-h)/2

	d.Save()
	if lit > 0 {
		d.SetShadow(withAlpha(col, 0.40*lit), 0, 0, 36)
	}
	d.SetFillGradient(core.CanvasLinear(0, by, 0, by+h,
		core.GradientStop{Offset: 0, Color: rgb(48, 56, 80)},
		core.GradientStop{Offset: 1, Color: rgb(24, 30, 50)},
	))
	d.BeginPath()
	d.RoundRect(bx, by, w, h, 18)
	d.Fill()
	d.Restore()

	d.SetStrokeColor(rgba(255, 255, 255, 0.14))
	d.SetLineWidth(1)
	d.BeginPath()
	d.RoundRect(bx, by, w, h, 18)
	d.Stroke()

	pulse := float32(0)
	if playing && !still {
		pulse = float32(math.Abs(math.Sin(now * math.Pi * 2)))
	}
	for i, cone := range []struct{ y, r float32 }{{by + 32, 14}, {by + 84, 26}} {
		rr := cone.r * (1 + 0.05*pulse*float32(i))
		d.SetFillColor(rgb(14, 18, 32))
		d.BeginPath()
		d.RoundRect(cx-rr, cone.y-rr, 2*rr, 2*rr, rr)
		d.Fill()

		d.SetStrokeColor(mixColor(rgba(255, 255, 255, 0.18), col, lit))
		d.SetLineWidth(2)
		d.BeginPath()
		d.RoundRect(cx-rr, cone.y-rr, 2*rr, 2*rr, rr)
		d.Stroke()

		d.SetFillColor(mixColor(rgb(70, 78, 100), col, lit*0.6))
		d.BeginPath()
		d.RoundRect(cx-rr*0.3, cone.y-rr*0.3, rr*0.6, rr*0.6, rr*0.3)
		d.Fill()
	}
}

func equalizer(d *core.Drawing, rx, ry, rw, rh float32, col core.Color, playing bool, now float64, still bool) {
	const bars = 5
	bw := rw / (bars*2 - 1)
	d.SetFillColor(col)
	for i := range bars {
		f := float32(0.25)
		if playing {
			f = 0.35 + 0.3*float32(math.Sin(float64(i)*1.7)+1)
			if !still {
				f = 0.2 + 0.8*float32(math.Abs(math.Sin(now*(2.2+0.5*float64(i))+float64(i))))
			}
		}
		bh := rh * f
		d.BeginPath()
		d.RoundRect(rx+float32(i)*bw*2, ry+rh-bh, bw, bh, bw/2)
		d.Fill()
	}
}

func drawRipples(d *core.Drawing, rw, rh float32, col core.Color, lit float32, now float64, still bool) {
	cx, cy := rw/2, rh/2
	for _, g := range []float32{52, 66} {
		d.SetStrokeColor(rgba(255, 255, 255, 0.05))
		d.SetLineWidth(1)
		d.BeginPath()
		d.RoundRect(cx-g, cy-g, 2*g, 2*g, g)
		d.Stroke()
	}
	if lit <= 0 {
		return
	}
	for k := range 3 {
		t := float32(math.Mod(now/2.4+float64(k)/3, 1))
		if still {
			t = float32(k+1) / 4
		}
		g := 40 + 34*t
		d.SetStrokeColor(withAlpha(col, 0.50*lit*(1-t)))
		d.SetLineWidth(1.5)
		d.BeginPath()
		d.RoundRect(cx-g, cy-g, 2*g, 2*g, g)
		d.Stroke()
	}
}
