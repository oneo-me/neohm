package main

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-dev/neohm/source/internal/ha"
	"github.com/oneo-dev/neohm/source/locales"
)

func (a *application) lightColors(cx *core.Scope, sFn func() ha.State) core.Node {
	s0 := core.Untracked(cx, sFn)
	whites := s0.Swatches()
	colorful := s0.Colorful()
	_, _, warmth := s0.Whites()
	if !warmth && !colorful {
		return nil
	}
	var hues []ha.Color
	if colorful {
		hues = ha.Hues
	}

	shiningInfo := func() (ha.Color, bool, bool) {
		a.trackState()
		s := sFn()
		shining, lit := s.Shining()
		other := lit
		for _, col := range whites {
			if lit && shining.Near(col) {
				other = false
			}
		}
		for _, col := range hues {
			if lit && shining.Near(col) {
				other = false
			}
		}
		return shining, lit, other
	}
	disabled := func() bool {
		a.trackState()
		return !sFn().Available()
	}

	makeRow := func(colors []ha.Color, withPicker bool) core.Node {
		var nodes []core.Node
		for _, col := range colors {
			c := col
			nodes = append(nodes, swatch(
				cx,
				func() string { return colorName(locales.For(cx), c) },
				c,
				func() bool {
					shining, lit, _ := shiningInfo()
					return lit && shining.Near(c)
				},
				disabled,
				func() { a.perform(sFn(), c.Set()) },
			))
		}
		if withPicker {
			nodes = append(nodes, a.colorPicker(cx, sFn, shiningInfo, disabled))
		}
		return core.View{
			Style: core.Style{
				Width:          core.Pct(100),
				Direction:      core.Row,
				JustifyContent: core.JustifyCenter,
				Gap:            6,
			},
			Children: nodes,
		}
	}

	rows := []core.Node{makeRow(whites, !colorful)}
	if colorful {
		rows = append(rows, makeRow(hues, true))
	}
	return core.View{
		Style: core.Style{
			Width:  core.Pct(100),
			Gap:    4,
			Margin: core.Edges{Top: 18},
		},
		Children: rows,
	}
}

func colorName(msgs locales.Messages, col ha.Color) string {
	if col.Kelvin > 0 {
		return strconv.Itoa(int(col.Kelvin)) + " K"
	}
	if s := msgs.ColorName(col.Name); s != "" {
		return s
	}
	return col.Name
}

func uiColor(col ha.Color) core.Color {
	r, g, b := col.RGB()
	return rgb(r, g, b)
}

const swatchSize core.Points = 44

func swatchCanvas(current, disabled func() bool, paint func(d *core.Drawing, x, y, size float32)) core.Node {
	return core.Canvas{
		Style: core.Style{
			Width:         core.Pt(swatchSize),
			Height:        core.Pt(swatchSize),
			PointerEvents: core.PointerEventsNone,
		},
		Draw: func(d *core.Drawing, sz core.Size) {
			w := float32(sz.Width)
			isCur := current != nil && current()
			isOff := disabled != nil && disabled()
			inset := float32(4)
			faceSize := w - 2*inset
			r := faceSize / 2

			d.Save()
			d.SetShadow(rgba(0, 0, 0, 0.30), 0, 3, 10)
			paint(d, inset, inset, faceSize)
			d.Restore()

			d.SetStrokeColor(rgba(255, 255, 255, 0.14))
			d.SetLineWidth(1)
			d.BeginPath()
			d.RoundRect(inset, inset, faceSize, faceSize, r)
			d.Stroke()

			if isCur && !isOff {
				d.SetStrokeColor(ink)
				d.SetLineWidth(2)
				d.BeginPath()
				d.RoundRect(1, 1, w-2, w-2, (w-2)/2)
				d.Stroke()
			}
		},
	}
}

func swatch(cx *core.Scope, label func() string, col ha.Color, current, disabled func() bool, onPress func()) core.Node {
	face := uiColor(col)
	return base.Button{
		LabelFunc: label,
		Selected:  current,
		Disabled:  disabled,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Width:        core.Pt(swatchSize),
				Height:       core.Pt(swatchSize),
				CornerRadius: swatchSize / 2,
				FlexShrink:   core.NoShrink,
				Active: &core.Style{
					Transform: core.Transform{ScaleX: 0.94, ScaleY: 0.94},
				},
				FocusVisible: &core.Style{
					OutlineWidth:  2,
					OutlineOffset: 2,
					OutlineColor:  accent,
				},
			}
			if disabled != nil && disabled() {
				s.Opacity = core.Alpha(0.45)
			}
			return s
		},
		Children: []core.Node{
			swatchCanvas(current, disabled, func(d *core.Drawing, x, y, size float32) {
				d.SetFillColor(face)
				d.BeginPath()
				d.RoundRect(x, y, size, size, size/2)
				d.Fill()
			}),
		},
	}
}

var hueStops = func() []core.GradientStop {
	out := make([]core.GradientStop, 0, 7)
	for i := 0; i <= 6; i++ {
		out = append(out, core.GradientStop{
			Offset: float32(i) / 6,
			Color:  uiColor(ha.Color{Hue: float64(i * 60), Saturation: 100}),
		})
	}
	return out
}()

func whiteStops(warm, cool float64) []core.GradientStop {
	const n = 8
	out := make([]core.GradientStop, 0, n+1)
	for i := range n + 1 {
		m := 1e6/warm + (1e6/cool-1e6/warm)*float64(i)/n
		out = append(out, core.GradientStop{
			Offset: float32(i) / n,
			Color:  uiColor(ha.White(1e6 / m)),
		})
	}
	return out
}

func (a *application) colorPicker(
	cx *core.Scope,
	sFn func() ha.State,
	shiningInfo func() (ha.Color, bool, bool),
	disabled func() bool,
) core.Node {
	s0 := core.Untracked(cx, sFn)
	warm, cool, warmth := s0.Whites()
	colorful := s0.Colorful()
	open := core.NewSignal(cx, false)

	cx.Effect(func() {
		if disabled() && open.GetUntracked() {
			open.Set(false)
		}
	})

	other := func() bool {
		_, _, o := shiningInfo()
		return o
	}

	trigger := core.View{
		StyleFunc: func() core.Style {
			s := core.Style{
				Width:        core.Pt(swatchSize),
				Height:       core.Pt(swatchSize),
				CornerRadius: swatchSize / 2,
				FlexShrink:   core.NoShrink,
			}
			if disabled() {
				s.Opacity = core.Alpha(0.45)
			}
			return s
		},
		Children: []core.Node{
			swatchCanvas(other, disabled, func(d *core.Drawing, x, y, size float32) {
				r := size / 2
				cx0, cy0 := x+r, y+r
				if colorful {
					d.SetFillGradient(core.CanvasConic(0, cx0, cy0, hueStops...))
					d.BeginPath()
					d.RoundRect(x, y, size, size, r)
					d.Fill()
					d.SetFillGradient(core.CanvasLinear(x, y, x, y+size,
						core.GradientStop{Offset: 0, Color: rgba(255, 255, 255, 0.55)},
						core.GradientStop{Offset: 1, Color: rgba(255, 255, 255, 0)},
					))
					d.BeginPath()
					d.RoundRect(x, y, size, size, r)
					d.Fill()
					return
				}
				d.SetFillGradient(core.CanvasLinear(x, y, x, y+size, whiteStops(warm, cool)...))
				d.BeginPath()
				d.RoundRect(x, y, size, size, r)
				d.Fill()
			}),
		},
	}

	firstFocus := &core.Ref{}
	var children []core.Node
	if colorful {
		children = append(children, a.huePlane(cx, sFn, shiningInfo, firstFocus))
	}
	if warmth {
		var thumbRef *core.Ref
		if !colorful {
			thumbRef = firstFocus
		}
		children = append(children, a.warmthSlider(cx, sFn, shiningInfo, warm, cool, thumbRef))
	}

	cx.Effect(func() {
		if open.Get() {
			cx.Post(func() {
				if open.GetUntracked() {
					firstFocus.Focus()
				}
			})
		}
	})

	return base.Popover{
		Open: open.Get,
		OnOpenChange: func(v bool, _ base.Reason) {
			open.Set(v)
		},
		Disabled:  disabled,
		LabelFunc: func() string { return locales.ChooseColor(cx) },
		Placement: core.PlaceTop,
		Align:     core.AlignEnd,
		Offset:    8,
		Margin:    12,
		PopupStyleFunc: func() core.Style {
			return ui.FinOf(cx).Menu().Over(core.Style{
				Width:        core.Pt(272),
				CornerRadius: 18,
				BorderWidth:  1,
				Padding:      core.All(14),
				Gap:          12,
				Color:        ui.ColorsOf(cx).Text(),
			})
		},
		Trigger: trigger,
		Children: []core.Node{
			core.View{
				FocusScope: true,
				Style:      core.Style{Width: core.Pct(100), Gap: 12},
				Children:   children,
			},
		},
	}
}

func (a *application) huePlane(cx *core.Scope, sFn func() ha.State, shiningInfo func() (ha.Color, bool, bool), ref *core.Ref) core.Node {
	const radius core.Points = 14
	var bounds core.Bounds
	if ref == nil {
		ref = &core.Ref{}
	}

	currentColor := func() (ha.Color, bool) {
		shining, _, _ := shiningInfo()
		if shining.Kelvin > 0 {
			return ha.Color{}, true
		}
		return shining, false
	}

	pickAt := func(p core.Point) {
		if bounds.Size.Width <= 0 || bounds.Size.Height <= 0 {
			return
		}
		hue := float64(min(max(p.X/bounds.Size.Width, 0), 1)) * 360
		sat := (1 - float64(min(max(p.Y/bounds.Size.Height, 0), 1))) * 100
		next := ha.Color{Hue: hue, Saturation: sat}
		a.adjust(sFn(), next.Set())
	}

	return core.View{
		Ref:       ref,
		Role:      core.RoleAdjustable,
		LabelFunc: func() string { return locales.Color(cx) },
		Focusable: func() bool { return true },
		OnLayout:  func(b core.Bounds) { bounds = b },
		Style: core.Style{
			Width:        core.Pct(100),
			Height:       core.Pt(150),
			CornerRadius: radius,
			Cursor:       core.CursorCrosshair,
			Overflow:     core.Hidden,
			FocusVisible: &core.Style{
				OutlineWidth:  2,
				OutlineOffset: 2,
				OutlineColor:  accent,
			},
		},
		AccessibilityValue: func() core.AccessibilityValue {
			col, _ := currentColor()
			return core.AccessibilityValue{
				Min:  0,
				Max:  360,
				Now:  float32(col.Hue),
				Text: strconv.Itoa(int(math.Round(col.Hue))) + "°, " + strconv.Itoa(int(math.Round(col.Saturation))) + "%",
			}
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			col, _ := currentColor()
			next := col
			switch ev.Key {
			case "right":
				next.Hue = math.Mod(next.Hue+5, 360)
			case "left":
				next.Hue = math.Mod(next.Hue+355, 360)
			case "up":
				next.Saturation = min(100, next.Saturation+5)
			case "down":
				next.Saturation = max(0, next.Saturation-5)
			default:
				return false
			}
			if next != col {
				a.adjust(sFn(), next.Set())
			}
			return true
		},
		Responder: &core.Responder{
			Keep:   true,
			Claims: []core.TouchClaim{{Ask: func(core.ResponderEvent) bool { return true }}},
			OnGrant: func(e core.ResponderEvent) {
				ref.Focus()
				pickAt(e.Position)
			},
			OnMove: func(e core.ResponderEvent) {
				pickAt(e.Position)
			},
		},
		Children: []core.Node{
			core.Canvas{
				Style: core.Style{
					Width:         core.Pct(100),
					Height:        core.Pct(100),
					PointerEvents: core.PointerEventsNone,
				},
				Draw: func(d *core.Drawing, sz core.Size) {
					w, h := float32(sz.Width), float32(sz.Height)
					rad := float32(radius)
					col, isKelvin := currentColor()

					d.SetFillGradient(core.CanvasLinear(0, 0, w, 0, hueStops...))
					d.BeginPath()
					d.RoundRect(0, 0, w, h, rad)
					d.Fill()

					d.SetFillGradient(core.CanvasLinear(0, 0, 0, h,
						core.GradientStop{Offset: 0, Color: rgba(255, 255, 255, 0)},
						core.GradientStop{Offset: 1, Color: rgb(255, 255, 255)},
					))
					d.BeginPath()
					d.RoundRect(0, 0, w, h, rad)
					d.Fill()

					if isKelvin {
						return
					}
					kx := w*float32(col.Hue/360) - 12
					ky := h*float32(1-col.Saturation/100) - 12
					d.Save()
					d.SetShadow(rgba(0, 0, 0, 0.35), 0, 2, 8)
					d.SetFillColor(uiColor(col))
					d.BeginPath()
					d.RoundRect(kx, ky, 24, 24, 12)
					d.Fill()
					d.Restore()
					d.SetStrokeColor(rgb(255, 255, 255))
					d.SetLineWidth(3)
					d.BeginPath()
					d.RoundRect(kx, ky, 24, 24, 12)
					d.Stroke()
				},
			},
		},
	}
}

func (a *application) warmthSlider(cx *core.Scope, sFn func() ha.State, shiningInfo func() (ha.Color, bool, bool), warm, cool float64, thumbRef *core.Ref) core.Node {
	const height, radius core.Points = 30, 15
	stops := whiteStops(warm, cool)

	kelvin := func() (float64, bool) {
		shining, _, _ := shiningInfo()
		if shining.Kelvin > 0 {
			return shining.Kelvin, true
		}
		return math.Round(math.Sqrt(warm * cool)), false
	}

	return core.View{
		Style: core.Style{Width: core.Pct(100), Gap: 8},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:          core.Pct(100),
					Direction:      core.Row,
					JustifyContent: core.JustifySpaceBetween,
					AlignItems:     core.AlignCenter,
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { return locales.ColorTemperature(cx) },
						MaxLines:    1,
						Style:       core.Style{FontSize: 13, Color: inkMuted, FlexGrow: 1, MinWidth: core.Pt(0)},
					},
					core.Show{
						When: func() bool { _, ok := kelvin(); return ok },
						Then: func(cx *core.Scope) core.Node {
							return core.Text{
								ContentFunc: func() string {
									shining, _, _ := shiningInfo()
									return colorName(locales.For(cx), shining)
								},
								MaxLines: 1,
								Style:    core.Style{FontSize: 13, FontWeight: core.FontWeightBold, Color: ink},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{Width: core.Pct(100), Height: core.Pt(height), Position: core.Relative},
				Children: []core.Node{
					core.Canvas{
						Style: core.Style{
							Position:      core.Absolute,
							Top:           core.Pt(0),
							Left:          core.Pt(0),
							Right:         core.Pt(0),
							Bottom:        core.Pt(0),
							PointerEvents: core.PointerEventsNone,
						},
						Draw: func(d *core.Drawing, sz core.Size) {
							w, h := float32(sz.Width), float32(sz.Height)
							d.SetFillGradient(core.CanvasLinear(0, 0, w, 0, stops...))
							d.BeginPath()
							d.RoundRect(0, 0, w, h, float32(radius))
							d.Fill()
						},
					},
					base.Slider{
						ThumbRef:  thumbRef,
						Value:     func() base.SliderValue { k, _ := kelvin(); return base.SingleValue(k) },
						Min:       func() float64 { return warm },
						Max:       func() float64 { return cool },
						Step:      func() float64 { return 50 },
						LabelFunc: func() string { return locales.ColorTemperature(cx) },
						ValueText: func(v float64) string { return colorName(locales.For(cx), ha.White(v)) },
						OnChange: func(v base.SliderValue) {
							a.adjust(sFn(), ha.White(v.End).Set())
						},
						Style: core.Style{Width: core.Pct(100), Height: core.Pt(height)},
						TrackStyle: core.Style{
							Width:      core.Pct(100),
							Height:     core.Pt(height),
							Padding:    core.Symmetric(0, radius),
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
						},
						IndicatorStyle: core.Style{
							FlexGrow: 1,
							Height:   core.Pt(height),
							Position: core.Relative,
						},
						ThumbStyleFunc: func() core.Style {
							k, shown := kelvin()
							if !shown {
								return core.Style{
									Width:        core.Pt(24),
									Height:       core.Pt(24),
									CornerRadius: 12,
									Background:   core.Transparent,
									FocusVisible: &core.Style{
										OutlineWidth:  2,
										OutlineOffset: 3,
										OutlineColor:  accent,
									},
								}
							}
							return core.Style{
								Width:        core.Pt(24),
								Height:       core.Pt(24),
								CornerRadius: 12,
								Background:   uiColor(ha.White(k)),
								BorderWidth:  3,
								BorderColor:  rgb(255, 255, 255),
								Shadows:      []core.BoxShadow{{Offset: core.Point{Y: 2}, Blur: 8, Color: rgba(0, 0, 0, 0.35)}},
								FocusVisible: &core.Style{
									OutlineWidth:  2,
									OutlineOffset: 3,
									OutlineColor:  accent,
								},
							}
						},
					},
				},
			},
		},
	}
}
