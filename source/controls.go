package main

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-dev/neohm/source/locales"
)

// powerButton switches a device on and off, or opens and closes it: a disc of
// glass tinted and glowing in tint while on, dimmed by bright (0..1).
func powerButton(label func() string, icon func() *core.SVG, on, disabled func() bool, tint func() core.Color, bright func() float32, onPress func()) core.Node {
	effectiveTint := func() core.Color {
		b := float32(1)
		if bright != nil {
			b = bright()
		}
		return mixColor(tint(), panelTop, 0.6*(1-b))
	}
	return base.Button{
		Role:      core.RoleSwitch,
		LabelFunc: label,
		Disabled:  disabled,
		Selected:  on,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			isOn := on != nil && on()
			isOff := disabled != nil && disabled()
			t := effectiveTint()
			bg := rgba(255, 255, 255, 0.06)
			if isOn {
				bg = t
			}
			s := glassStyle(bg, headerButton/2, !isOff).Merge(core.Style{
				Width:          core.Pt(headerButton),
				Height:         core.Pt(headerButton),
				FlexShrink:     core.NoShrink,
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
				Transition:     core.Transition{Duration: 220 * time.Millisecond},
				Active: &core.Style{
					Transform: core.Transform{ScaleX: 0.95, ScaleY: 0.95},
				},
				FocusVisible: &core.Style{
					OutlineWidth:  2,
					OutlineOffset: 2,
					OutlineColor:  accent,
				},
			})
			if isOn {
				s.Shadows = []core.BoxShadow{{Offset: core.Point{Y: 4}, Blur: 18, Color: withAlpha(t, 0.55)}}
			}
			if isOff {
				s.Opacity = core.Alpha(0.45)
			}
			return s
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: icon,
				StyleFunc: func() core.Style {
					c := ink
					if on != nil && on() && luminance(effectiveTint()) > 0.4 {
						c = discInk
					}
					return core.Style{
						Width:  core.Pt(18),
						Height: core.Pt(18),
						Color:  c,
					}
				},
			},
		},
	}
}

// bigNumber shows a device's main numeric value centered with its unit hanging
// to the right.
func bigNumber(number, unit func() string, color func() core.Color) core.Node {
	return core.View{
		Style: core.Style{
			Width:      core.Pct(100),
			Direction:  core.Row,
			AlignItems: core.AlignEnd,
		},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}},
			core.Text{
				ContentFunc: number,
				MaxLines:    1,
				Style: core.Style{
					FontSize:      68,
					FontWeight:    core.FontWeightLight,
					Color:         ink,
					LetterSpacing: -2,
					FlexShrink:    core.NoShrink,
				},
			},
			core.View{
				Style: core.Style{
					FlexGrow:  1,
					FlexBasis: core.Pt(0),
					MinWidth:  core.Pt(0),
					Direction: core.Row,
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: unit,
						MaxLines:    1,
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:   20,
								FontWeight: core.FontWeightMedium,
								Color:      color(),
								Margin:     core.Edges{Bottom: 12, Left: 4},
							}
						},
					},
				},
			},
		},
	}
}

// toggleChip is a small glass pill that toggles a setting such as Eco Mode.
func toggleChip(icon func() *core.SVG, label func() string, on, disabled func() bool, color func() core.Color, onPress func()) core.Node {
	return base.Button{
		Role:      core.RoleSwitch,
		LabelFunc: label,
		Selected:  on,
		Disabled:  disabled,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			isOn := on != nil && on()
			isOff := disabled != nil && disabled()
			tint := rgba(255, 255, 255, 0.06)
			if isOn {
				tint = withAlpha(color(), 0.28)
			}
			s := glassStyle(tint, 16, !isOff).Merge(core.Style{
				Height:         core.Pt(32),
				Padding:        core.Symmetric(0, 14),
				Direction:      core.Row,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Gap:            6,
				Transition:     core.Transition{Duration: 220 * time.Millisecond},
				FocusVisible: &core.Style{
					OutlineWidth:  2,
					OutlineOffset: 2,
					OutlineColor:  accent,
				},
			})
			if isOff {
				s.Opacity = core.Alpha(0.45)
			}
			return s
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: icon,
				StyleFunc: func() core.Style {
					c := inkMuted
					if on != nil && on() {
						c = color()
					}
					return core.Style{Width: core.Pt(15), Height: core.Pt(15), Color: c}
				},
			},
			core.Text{
				ContentFunc: label,
				MaxLines:    1,
				StyleFunc: func() core.Style {
					c := inkMuted
					if on != nil && on() {
						c = ink
					}
					return core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: c}
				},
			},
		},
	}
}

// sliderOpts configures a device level or temperature slider.
type sliderOpts struct {
	Value    func() float64
	Min      func() float64
	Max      func() float64
	Step     func() float64
	Label    func() string
	Lower    func() string
	Raise    func() string
	Color    func() core.Color
	Disabled func() bool
	Bound    func(float64) string
	Stops    func() []float64
	Set      func(float64)
}

const (
	sliderHeight core.Points = 56
	sliderInset  core.Points = 4
	sliderThumb  core.Points = sliderHeight - 2*sliderInset // 48
	sliderRadius core.Points = 18
)

// sliderRow lays out minus button, glass slider with bounds or stops, and plus button.
func sliderRow(cx *core.Scope, s sliderOpts) core.Node {
	lowerDisabled := func() bool {
		return (s.Disabled != nil && s.Disabled()) || s.Value() <= s.Min()
	}
	raiseDisabled := func() bool {
		return (s.Disabled != nil && s.Disabled()) || s.Value() >= s.Max()
	}
	hasStops := func() bool {
		return s.Stops != nil && len(s.Stops()) > 0
	}
	return core.View{
		Style: core.Style{
			Width:      core.Pct(100),
			Direction:  core.Row,
			AlignItems: core.AlignStart,
			Gap:        12,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Margin: core.Edges{Top: 6}, FlexShrink: core.NoShrink},
				Children: []core.Node{
					ui.IconButton{
						Icon:      lucide.Minus,
						LabelFunc: s.Lower,
						Variant:   ui.IconButtonFilled,
						Size:      44,
						IconSize:  18,
						Fill:      ui.Fixed(rgba(255, 255, 255, 0.08)),
						Tint:      ui.Fixed(ink),
						Disabled:  lowerDisabled,
						OnPress: func() {
							s.Set(max(s.Min(), s.Value()-s.Step()))
						},
					},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 8},
				Children: []core.Node{
					glassSlider(cx, s),
					core.Show{
						When: hasStops,
						Then: func(cx *core.Scope) core.Node {
							return sliderStops(cx, s)
						},
						Else: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									Width:          core.Pct(100),
									Direction:      core.Row,
									JustifyContent: core.JustifySpaceBetween,
									Padding:        core.Symmetric(0, 10),
								},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string { return s.Bound(s.Min()) },
										Style:       core.Style{FontSize: 13, Color: inkMuted},
									},
									core.Text{
										ContentFunc: func() string { return s.Bound(s.Max()) },
										Style:       core.Style{FontSize: 13, Color: inkMuted},
									},
								},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{Margin: core.Edges{Top: 6}, FlexShrink: core.NoShrink},
				Children: []core.Node{
					ui.IconButton{
						Icon:      lucide.Plus,
						LabelFunc: s.Raise,
						Variant:   ui.IconButtonFilled,
						Size:      44,
						IconSize:  18,
						Fill:      ui.Fixed(rgba(255, 255, 255, 0.08)),
						Tint:      ui.Fixed(ink),
						Disabled:  raiseDisabled,
						OnPress: func() {
							s.Set(min(s.Max(), s.Value()+s.Step()))
						},
					},
				},
			},
		},
	}
}

// glassSlider composes a Canvas track/fill/ticks with a GlassClear thumb built
// on base.Slider for full pointer drag, keyboard, and accessibility semantics.
func glassSlider(cx *core.Scope, s sliderOpts) core.Node {
	fraction := func() float32 {
		lo, hi := s.Min(), s.Max()
		if hi <= lo {
			return 0
		}
		return float32(min(max((s.Value()-lo)/(hi-lo), 0), 1))
	}

	trackCanvas := core.Canvas{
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
			if w <= 0 || h <= 0 {
				return
			}
			inset := float32(sliderInset)
			thumb := float32(sliderThumb)
			rad := float32(sliderRadius)
			frac := fraction()
			col := s.Color()
			lo, hi, step := s.Min(), s.Max(), s.Step()

			// Dark track background and subtle border.
			d.SetFillColor(rgba(0, 0, 0, 0.42))
			d.BeginPath()
			d.RoundRect(0, 0, w, h, rad)
			d.Fill()
			d.SetStrokeColor(rgba(255, 255, 255, 0.05))
			d.SetLineWidth(1)
			d.BeginPath()
			d.RoundRect(0.5, 0.5, w-1, h-1, rad)
			d.Stroke()

			left := inset + thumb/2
			span := max(0, w-2*inset-thumb)
			x := left + span*frac

			// Colored gradient fill with soft glow, clipped cleanly to the inner track.
			innerW := max(0, w-2*inset)
			fillW := innerW * frac
			if fillW > 0 {
				d.Save()
				d.BeginPath()
				d.RoundRect(inset, inset, innerW, thumb, rad-inset)
				d.Clip()
				d.SetShadow(withAlpha(col, 0.25), 0, 0, 16)
				d.SetFillGradient(core.CanvasLinear(inset, 0, inset+fillW, 0,
					core.GradientStop{Offset: 0, Color: withAlpha(col, 0.20)},
					core.GradientStop{Offset: 1, Color: withAlpha(col, 0.85)},
				))
				d.BeginPath()
				d.RoundRect(inset, inset, fillW, thumb, rad-inset)
				d.Fill()
				d.Restore()
			}

			// Tick marks along the track, cleared around the thumb.
			ticks := 0
			if step > 0 && hi > lo {
				ticks = int(math.Round((hi - lo) / step))
			}
			for ticks > 28 {
				ticks /= 2
			}
			for i := 0; i <= ticks && ticks > 0; i++ {
				tx := left + span*float32(i)/float32(ticks)
				if abs32(tx-x) < thumb/2+4 {
					continue
				}
				th := float32(8)
				if i%5 == 0 {
					th = 12
				}
				tickCol := rgba(255, 255, 255, 0.22)
				if tx < x {
					tickCol = withAlpha(discInk, 0.30)
				}
				d.SetFillColor(tickCol)
				d.BeginPath()
				d.RoundRect(tx-0.75, h/2-th/2, 1.5, th, 0.75)
				d.Fill()
			}
		},
	}

	// Crisp vertical grip line positioned over the GlassClear thumb center.
	gripOverlay := core.View{
		PointerEvents: core.PointerEventsNone,
		Style: core.Style{
			Position: core.Absolute,
			Top:      core.Pt(0),
			Bottom:   core.Pt(0),
			Left:     core.Pt(sliderInset + sliderThumb/2),
			Right:    core.Pt(sliderInset + sliderThumb/2),
		},
		Children: []core.Node{
			core.View{
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					return core.Style{
						Position:     core.Absolute,
						Top:          core.Pct(50),
						Left:         core.Pct(fraction() * 100),
						Width:        core.Pt(3),
						Height:       core.Pt(18),
						CornerRadius: 1.5,
						Background:   withAlpha(ink, 0.85),
						Transform:    core.Transform{TranslateXPercent: -50, TranslateYPercent: -50},
					}
				},
			},
		},
	}

	return core.View{
		StyleFunc: func() core.Style {
			st := core.Style{
				Width:    core.Pct(100),
				Height:   core.Pt(sliderHeight),
				Position: core.Relative,
			}
			if s.Disabled != nil && s.Disabled() {
				st.Opacity = core.Alpha(0.45)
			}
			return st
		},
		Children: []core.Node{
			trackCanvas,
			base.Slider{
				Value:     func() base.SliderValue { return base.SingleValue(s.Value()) },
				Min:       s.Min,
				Max:       s.Max,
				Step:      s.Step,
				Disabled:  s.Disabled,
				LabelFunc: s.Label,
				ValueText: s.Bound,
				OnChange: func(v base.SliderValue) {
					s.Set(v.End)
				},
				Style: core.Style{
					Width:  core.Pct(100),
					Height: core.Pt(sliderHeight),
				},
				TrackStyle: core.Style{
					Width:      core.Pct(100),
					Height:     core.Pt(sliderHeight),
					Padding:    core.Symmetric(0, sliderInset+sliderThumb/2),
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
				},
				IndicatorStyle: core.Style{
					FlexGrow: 1,
					Height:   core.Pt(sliderHeight),
					Position: core.Relative,
				},
				ThumbStyle: core.Style{
					Width:            core.Pt(sliderThumb),
					Height:           core.Pt(sliderThumb),
					CornerRadius:     sliderRadius - sliderInset,
					Background:       rgba(255, 255, 255, 0.12),
					BorderWidth:      1,
					BorderColor:      rgba(255, 255, 255, 0.24),
					BackdropFilters:  []core.Filter{core.Blur(16)},
					GlassEffect:      core.GlassClear,
					GlassInteractive: true,
					Shadows:          []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 16, Color: rgba(0, 0, 0, 0.34)}},
					Active: &core.Style{
						Background: rgba(255, 255, 255, 0.18),
						Transform:  core.Transform{TranslateXPercent: -50, TranslateYPercent: -50, ScaleX: 1.08, ScaleY: 1.08},
					},
					FocusVisible: &core.Style{
						OutlineWidth:  2,
						OutlineOffset: 3,
						OutlineColor:  accent,
					},
					Transition: core.Transition{Duration: 140 * time.Millisecond},
				},
			},
			gripOverlay,
		},
	}
}

func sliderStops(cx *core.Scope, s sliderOpts) core.Node {
	const stopW, stopH core.Points = 44, 26
	return core.View{
		Style: core.Style{
			Width:   core.Pct(100),
			Padding: core.Symmetric(0, sliderInset+sliderThumb/2),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:    core.Pct(100),
					Height:   core.Pt(stopH),
					Position: core.Relative,
				},
				Children: []core.Node{
					core.Each(s.Stops, func(v float64) float64 { return v },
						func(cx *core.Scope, item func() float64, _ func() int) core.Node {
							return base.Button{
								Disabled: s.Disabled,
								Selected: func() bool { return math.Round(s.Value()) == item() },
								LabelFunc: func() string {
									return s.Label() + ": " + s.Bound(item())
								},
								OnPress: func(core.PressEvent) {
									s.Set(item())
								},
								StyleFunc: func() core.Style {
									v := item()
									lo, hi := s.Min(), s.Max()
									pct := float32(0)
									if hi > lo {
										pct = float32((v - lo) / (hi - lo) * 100)
									}
									on := math.Round(s.Value()) == v
									off := s.Disabled != nil && s.Disabled()
									face, edge := core.Transparent, core.Transparent
									if !off && on {
										face = withAlpha(s.Color(), 0.20)
										edge = withAlpha(s.Color(), 0.45)
									}
									return core.Style{
										Position:       core.Absolute,
										Left:           core.Pct(pct),
										Top:            core.Pt(0),
										Margin:         core.Edges{Left: -stopW / 2},
										Width:          core.Pt(stopW),
										Height:         core.Pt(stopH),
										CornerRadius:   stopH / 2,
										Background:     face,
										BorderWidth:    1,
										BorderColor:    edge,
										JustifyContent: core.JustifyCenter,
										AlignItems:     core.AlignCenter,
										Active: &core.Style{
											Background: rgba(255, 255, 255, 0.12),
										},
									}
								},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string { return s.Bound(item()) },
										MaxLines:    1,
										StyleFunc: func() core.Style {
											c := inkMuted
											if (s.Disabled == nil || !s.Disabled()) && math.Round(s.Value()) == item() {
												c = ink
											}
											return core.Style{
												FontSize:   13,
												FontWeight: core.FontWeightSemibold,
												Color:      c,
											}
										},
									},
								},
							}
						},
					),
				},
			},
		},
	}
}

const controlHeight core.Points = 104

func tileBase(label func() string, disabled, checked func() bool, onPress func(), children ...core.Node) core.Node {
	return base.Button{
		LabelFunc: label,
		Disabled:  disabled,
		Selected:  checked,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			off := disabled != nil && disabled()
			s := glassStyle(rgba(255, 255, 255, 0.06), 20, !off).Merge(core.Style{
				Width:      core.Pct(100),
				MinWidth:   core.Pt(0),
				Height:     core.Pt(controlHeight),
				Padding:    core.Edges{Top: 12, Right: 8, Bottom: 12, Left: 10},
				AlignItems: core.AlignStart,
				Active: &core.Style{
					Background: rgba(255, 255, 255, 0.12),
					Transform:  core.Transform{ScaleX: 0.97, ScaleY: 0.97},
				},
				FocusVisible: &core.Style{
					OutlineWidth:  2,
					OutlineOffset: 2,
					OutlineColor:  accent,
				},
				Transition: core.Transition{Duration: 150 * time.Millisecond},
			})
			if off {
				s.Opacity = core.Alpha(0.45)
			}
			return s
		},
		Children: children,
	}
}

func tileText(title, value func() string) core.Node {
	return core.View{
		Style: core.Style{Width: core.Pct(100)},
		Children: []core.Node{
			core.Text{
				ContentFunc: title,
				MaxLines:    1,
				Style:       core.Style{FontSize: 12, Color: inkMuted},
			},
			core.Text{
				ContentFunc: value,
				MaxLines:    1,
				Style: core.Style{
					FontSize:   12,
					FontWeight: core.FontWeightBold,
					Color:      ink,
					Margin:     core.Edges{Top: 2},
				},
			},
		},
	}
}

func tileIcon(icon func() *core.SVG, color func() core.Color) core.Node {
	return core.Icon{
		SVGFunc: icon,
		StyleFunc: func() core.Style {
			return core.Style{
				Width:  core.Pt(26),
				Height: core.Pt(26),
				Color:  mixColor(color(), ink, 0.15),
			}
		},
	}
}

func tileDot(on func() bool, color func() core.Color) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			isOn := on != nil && on()
			dot := rgba(255, 255, 255, 0.30)
			if isOn {
				dot = color()
			}
			s := core.Style{
				Width:        core.Pt(8),
				Height:       core.Pt(8),
				CornerRadius: 4,
				Background:   dot,
				Margin:       core.Edges{Top: 4, Right: 3},
			}
			if isOn {
				s.Shadows = []core.BoxShadow{{Blur: 8, Color: withAlpha(color(), 0.80)}}
			}
			return s
		},
	}
}

func menuTile(
	cx *core.Scope,
	icon func() *core.SVG,
	color func() core.Color,
	title, value func() string,
	kind string,
	current func() string,
	options func() []string,
	disabled func() bool,
	align core.Align,
	choose func(string),
) core.Node {
	isDisabled := func() bool {
		return (disabled != nil && disabled()) || len(options()) == 0
	}
	open := core.NewSignal(cx, false)
	face := core.View{
		StyleFunc: func() core.Style {
			off := isDisabled()
			s := glassStyle(rgba(255, 255, 255, 0.06), 20, !off).Merge(core.Style{
				Width:      core.Pct(100),
				Height:     core.Pt(controlHeight),
				Padding:    core.Edges{Top: 12, Right: 8, Bottom: 12, Left: 10},
				AlignItems: core.AlignStart,
				GroupStyle: &core.GroupStyle{
					Active: &core.Style{
						Background: rgba(255, 255, 255, 0.12),
						Transform:  core.Transform{ScaleX: 0.97, ScaleY: 0.97},
					},
				},
				Transition: core.Transition{Duration: 150 * time.Millisecond},
			})
			if off {
				s.Opacity = core.Alpha(0.45)
			}
			return s
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Width: core.Pct(100), Direction: core.Row, AlignItems: core.AlignStart},
				Children: []core.Node{
					tileIcon(icon, color),
					core.View{Style: core.Style{FlexGrow: 1}},
					core.Icon{
						SVG:   lucide.ChevronDown(),
						Style: core.Style{Width: core.Pt(15), Height: core.Pt(15), Color: inkMuted},
					},
				},
			},
			core.View{Style: core.Style{FlexGrow: 1}},
			tileText(title, value),
		},
	}
	return ui.Menu{
		Open: open.Get,
		OnOpenChange: func(v bool, _ base.Reason) {
			if v && isDisabled() {
				return
			}
			open.Set(v)
		},
		LabelFunc: func() string { return title() + ": " + value() },
		Placement: core.PlaceTop,
		Align:     align,
		Trigger: ui.Button{
			Style: core.Style{
				Width:        core.Pct(100),
				MinWidth:     core.Pt(0),
				Height:       core.Pt(controlHeight),
				CornerRadius: 20,
			},
		},
		Face: face,
		Children: []core.Node{
			core.Each(options, func(o string) string { return o },
				func(cx *core.Scope, item func() string, _ func() int) core.Node {
					opt := item()
					return ui.MenuItem{
						TextFunc: func() string { return optionText(locales.For(cx), kind, opt) },
						Checked:  func() bool { return current() == opt },
						OnSelect: func() { choose(opt) },
					}
				},
			),
		},
	}
}

func tileRows(n int, tile func(i int) core.Node) core.Node {
	if n == 0 {
		return nil
	}
	cols := n
	if n > 4 {
		cols = 4
		if n <= 6 {
			cols = 3
		}
	}
	if n == 1 {
		return core.View{
			Style: core.Style{
				Width:               core.Pct(100),
				Display:             core.DisplayGrid,
				GridTemplateColumns: "0.5fr 1fr 0.5fr",
				Gap:                 8,
				Margin:              core.Edges{Top: 18},
			},
			Children: []core.Node{
				core.View{},
				tile(0),
				core.View{},
			},
		}
	}
	cells := make([]core.Node, 0, n)
	for i := range n {
		cells = append(cells, tile(i))
	}
	return core.View{
		Style: core.Style{
			Width:               core.Pct(100),
			Display:             core.DisplayGrid,
			GridTemplateColumns: core.GridTracks(fmt.Sprintf("repeat(%d, minmax(0, 1fr))", cols)),
			Gap:                 8,
			Margin:              core.Edges{Top: 18},
		},
		Children: cells,
	}
}
