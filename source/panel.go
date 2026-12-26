package main

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-dev/neohm/source/locales"
)

// modeColor is the color of the air the unit blows in mode.
func modeColor(mode string) core.Color {
	switch mode {
	case "heat":
		return orange
	case "dry":
		return teal
	case "fan_only":
		return rgb(170, 190, 230)
	case "auto", "heat_cool":
		return lavender
	}
	return accent
}

func modeIcon(mode string) func() *core.SVG {
	switch mode {
	case "heat":
		return lucide.Sun
	case "dry":
		return lucide.Droplets
	case "fan_only":
		return lucide.Fan
	case "auto", "heat_cool":
		return lucide.RefreshCw
	case "off":
		return lucide.Power
	}
	return lucide.Snowflake
}

// panelRoot mounts the panel UI directly for tests.
func (a *application) panelRoot(cx *core.Scope) core.Node {
	return a.panelView(cx, true)
}

// sceneFrameRate caps the looping device scenes, which recomposite the panel on
// every frame, on displays faster than 60 Hz. Native scrolling and transitions
// keep the display's own rate.
const sceneFrameRate = 60

func (a *application) panelView(cx *core.Scope, isPanel bool) core.Node {
	cx.SetTheme(neohmTheme())
	cx.SetPreferredFrameRate(core.FrameRateRange{Preferred: sceneFrameRate})
	a.initScope(cx)

	cx.OnKeyWith("mod+q", core.KeyOptions{When: core.KeyAlways, OverModals: true}, func() {
		a.quit()
	})
	cx.OnKeyWith("mod+,", core.KeyOptions{When: core.KeyAlways}, func() {
		a.showSettings()
	})
	cx.OnKeyWith("mod+w", core.KeyOptions{When: core.KeyAlways}, func() {
		if isPanel {
			a.hidePanel()
		} else if a.window != nil {
			a.window.Close()
		}
	})
	cx.OnBackPress(func() bool {
		if a.back() {
			return true
		}
		if isPanel {
			a.hidePanel()
			return true
		}
		return false
	})

	radius := func() core.Points {
		if isPanel {
			return panelRadius
		}
		return 0
	}
	windowDrag := !isPanel

	return core.View{
		StyleFunc: func() core.Style {
			r := radius()
			return core.Style{
				Width:        core.Pct(100),
				Height:       core.Pct(100),
				FlexGrow:     1,
				Background:   panelTop,
				Gradients:    []core.Gradient{core.LinearGradient(180, panelTop, panelBottom)},
				CornerRadius: r,
				Overflow:     core.Hidden,
				Color:        ink,
			}
		},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				a.trackNav()
				switch {
				case a.settingsOpen:
					return a.settingsPage(cx, radius, windowDrag)
				case a.showsDetail():
					return a.climatePage(cx, radius, windowDrag)
				case a.hasOpenDevice():
					return a.devicePage(cx, a.device, radius, windowDrag)
				default:
					return a.homePage(cx, radius, windowDrag)
				}
			}),
		},
	}
}

func (a *application) showsDetail() bool { return a.detail && a.hasClimate && !a.settingsOpen }

func (a *application) hasOpenDevice() bool {
	_, _, ok := a.tileOf(a.device)
	return ok
}

// pageHeader titles a page in its floating header bar, with actions at right.
func pageHeader(title func() string, actions core.Node) core.Node {
	return core.View{
		Style: core.Style{
			Width:      core.Pct(100),
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        8,
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: title,
				MaxLines:    1,
				Style: core.Style{
					FontSize:   20,
					FontWeight: core.FontWeightBold,
					Color:      ink,
					FlexGrow:   1,
					MinWidth:   core.Pt(0),
					Margin:     core.Edges{Left: 8},
				},
			},
			actions,
		},
	}
}

const headerButton, headerSide core.Points = 36, 36

func (a *application) backButton(cx *core.Scope) core.Node {
	return ui.IconButton{
		Icon:      lucide.ChevronLeft,
		LabelFunc: func() string { return locales.Back(cx) },
		Variant:   ui.IconButtonFilled,
		Size:      headerButton,
		IconSize:  18,
		Fill:      ui.Fixed(rgba(255, 255, 255, 0.08)),
		Tint:      ui.Fixed(ink),
		OnPress:   func() { a.closeDevice() },
	}
}

func (a *application) titledHeader(cx *core.Scope, title func() string, subtitle core.Node, trailing core.Node) core.Node {
	return core.View{
		Style: core.Style{
			Width:      core.Pct(100),
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        8,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:      core.Pt(headerSide),
					FlexShrink: core.NoShrink,
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
				},
				Children: []core.Node{a.backButton(cx)},
			},
			core.View{
				Style: core.Style{
					FlexGrow:   1,
					FlexBasis:  core.Pt(0),
					MinWidth:   core.Pt(0),
					Gap:        2,
					AlignItems: core.AlignCenter,
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: title,
						MaxLines:    1,
						Style: core.Style{
							FontSize:   16,
							FontWeight: core.FontWeightBold,
							Color:      ink,
							Width:      core.Pct(100),
							TextAlign:  core.TextAlignCenter,
						},
					},
					subtitle,
				},
			},
			core.View{
				Style: core.Style{
					Width:          core.Pt(headerSide),
					FlexShrink:     core.NoShrink,
					Direction:      core.Row,
					JustifyContent: core.JustifyEnd,
					AlignItems:     core.AlignCenter,
				},
				Children: []core.Node{trailing},
			},
		},
	}
}

func headerSubtitle(text func() string, col func() core.Color) core.Node {
	return core.Text{
		ContentFunc: text,
		MaxLines:    1,
		StyleFunc: func() core.Style {
			return core.Style{
				FontSize:  12,
				Color:     col(),
				Width:     core.Pct(100),
				TextAlign: core.TextAlignCenter,
			}
		},
	}
}

// climatePage controls the air conditioner opened.
func (a *application) climatePage(cx *core.Scope, radius func() core.Points, windowDrag bool) core.Node {
	header := a.climateHeader(cx)
	content := core.View{
		Style: core.Style{
			FlexGrow: 1,
			Width:    core.Pct(100),
			Height:   core.Pct(100),
			Padding:  core.Edges{Top: headerTotal + pageFade, Right: 18, Bottom: 18, Left: 18},
		},
		Children: []core.Node{
			a.unitView(cx),
			core.View{Style: core.Style{FlexGrow: 1}},
			a.temperatureRow(cx),
			a.climateSliderRow(cx),
			a.climateTiles(cx),
		},
	}
	return pageFrame(cx, radius, windowDrag, nil, header, content)
}

func (a *application) climateHeader(cx *core.Scope) core.Node {
	title := func() string {
		a.trackState()
		return a.climate.Name
	}
	subtitle := core.Dynamic(func(cx *core.Scope) core.Node {
		a.trackState()
		msgs := locales.For(cx)
		cl := a.climate
		if problem := a.problem(msgs, cl.Available()); problem != "" {
			return headerSubtitle(func() string { return problem }, func() core.Color { return danger })
		}
		current := "—"
		if cl.HasCurrent {
			current = formatTemp(math.Round(cl.Current*10)/10) + a.unit
		}
		return core.View{
			Style: core.Style{
				Direction:      core.Row,
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
				Gap:            4,
			},
			Children: []core.Node{
				core.Icon{
					SVG:   lucide.Thermometer(),
					Style: core.Style{Width: core.Pt(13), Height: core.Pt(13), Color: accent},
				},
				core.Text{
					Content: msgs.Room(),
					Style:   core.Style{FontSize: 12, Color: inkMuted},
				},
				core.Text{
					Content: current,
					Style:   core.Style{FontSize: 12, FontWeight: core.FontWeightBold, Color: ink},
				},
			},
		}
	})
	power := a.climatePowerButton(cx)
	return a.titledHeader(cx, title, subtitle, power)
}

func (a *application) climatePowerButton(cx *core.Scope) core.Node {
	return powerButton(
		func() string { return locales.Power(cx) },
		lucide.Power,
		func() bool { a.trackState(); return a.climate.On() },
		func() bool { a.trackState(); return !a.climate.Available() },
		func() core.Color {
			a.trackState()
			if a.climate.On() {
				return modeColor(a.climate.Mode)
			}
			return accent
		},
		func() float32 { return 1 },
		func() { a.togglePower() },
	)
}

// unitView draws the indoor AC unit and animated airflow streams on core.Canvas.
func (a *application) unitView(cx *core.Scope) core.Node {
	phase := core.NewSignal(cx, 0.0)
	airLevel := core.NewSignal(cx, func() float32 {
		if a.climate.On() {
			return 1
		}
		return 0
	}())

	// Animate air fade-in/out and continuous airflow dashes when active.
	cx.Effect(func() {
		a.trackState()
		on := a.climate.On()
		still := cx.Env().ReduceMotion()
		target := float32(0)
		if on {
			target = 1
		}
		if still {
			airLevel.Set(target)
			return
		}
		startLevel := airLevel.GetUntracked()
		if startLevel != target {
			stopFade := cx.Animate(600*time.Millisecond, core.EaseOut, func(p float64) {
				airLevel.Set(startLevel + (target-startLevel)*float32(p))
			})
			cx.Cleanup(stopFade)
		}
		if !on && startLevel == 0 {
			return
		}
		var stop func()
		var tick func(at time.Time)
		tick = func(at time.Time) {
			phase.Set(float64(at.UnixNano()) / 1e9)
			if airLevel.GetUntracked() > 0 || a.climate.On() {
				stop = cx.RequestAnimationFrame(tick)
			}
		}
		stop = cx.RequestAnimationFrame(tick)
		cx.Cleanup(func() {
			if stop != nil {
				stop()
			}
		})
	})

	return core.View{
		Style: core.Style{
			Width:  core.Pct(100),
			Height: core.Pt(142),
		},
		OnPress: func(core.PressEvent) {
			if a.climate.Available() {
				a.togglePower()
			}
		},
		Children: []core.Node{
			core.Canvas{
				TestID: "climate-unit-scene",
				Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
				Draw: func(d *core.Drawing, sz core.Size) {
					a.trackState()
					cl := a.climate
					level := airLevel.Get()
					now := phase.Get()
					still := cx.Env().ReduceMotion()
					col := modeColor(cl.Mode)
					target := formatTemp(cl.Target)
					if !cl.HasTarget {
						target = "--"
					}
					period := 2.2
					switch cl.FanMode {
					case "medium", "middle", "mid":
						period = 1.6
					case "high", "strong", "turbo":
						period = 1.1
					case "quiet", "silent", "low":
						period = 2.6
					}
					swing := cl.SwingMode != "" && cl.SwingMode != "off"
					w, h := float32(sz.Width), float32(sz.Height)
					uw, uh := float32(128), float32(40)
					ux, uy := (w-uw)/2, float32(0)

					// Soft glow behind the unit.
					d.Save()
					d.SetShadow(withAlpha(accent, 0.16), 0, 6, 36)
					d.SetFillColor(withAlpha(accent, 0.08))
					d.BeginPath()
					d.RoundRect(w/2-65, 6, 130, 28, 14)
					d.Fill()
					d.Restore()

					if level > 0 {
						drawAir(d, ux, uy, uw, uh, w, h, col, level, now, period, swing, still)
					}

					// White body with shadow.
					d.Save()
					d.SetShadow(rgba(0, 0, 0, 0.35), 0, 8, 20)
					d.SetFillGradient(core.CanvasLinear(ux, uy, ux, uy+uh,
						core.GradientStop{Offset: 0, Color: bodyTop},
						core.GradientStop{Offset: 1, Color: bodyBottom},
					))
					d.BeginPath()
					d.RoundRect(ux, uy, uw, uh, 12)
					d.Fill()
					d.Restore()

					// Vent slot.
					d.SetFillColor(bodyEdge)
					d.BeginPath()
					d.RoundRect(ux+10, uy+uh-9, uw-20, 3.5, 1.75)
					d.Fill()

					// Display readout and status dot.
					display := withAlpha(col, 0.35+0.65*level)
					font := core.Font{Size: 10, Weight: core.FontWeightSemibold}
					d.SetFillColor(display)
					d.SetTextAlign(core.TextAlignRight)
					d.SetTextBaseline(core.BaselineMiddle)
					d.FillText(target, ux+uw-24, uy+15, font)
					d.BeginPath()
					d.RoundRect(ux+uw-18, uy+13, 4, 4, 2)
					d.Fill()
				},
			},
		},
	}
}

func drawAir(d *core.Drawing, ux, uy, uw, uh, rw, rh float32, col core.Color, level float32, now, period float64, swing, still bool) {
	const streams = 11
	top := uy + uh + 2
	bottom := rh - 4
	sway := float32(0)
	if swing && !still {
		sway = float32(math.Sin(now*2*math.Pi/5)) * 26
	}
	d.SetLineCap(core.CapRound)
	for i := range streams {
		f := float32(i)/(streams-1)*2 - 1
		x0 := ux + uw/2 + f*(uw/2-14)
		x1 := rw/2 + f*rw*0.44 + sway*(1-0.4*abs32(f))
		var p core.Path
		p.MoveTo(x0, top).CubicTo(x0+f*6, top+30, x1-f*12+sway*0.3, bottom-60, x1, bottom)
		fade := 0.18 + 0.12*(1-abs32(f))
		d.SetLineWidth(1.2)
		d.SetStrokeGradient(core.CanvasLinear(0, top, 0, bottom,
			core.GradientStop{Offset: 0, Color: withAlpha(col, fade*level)},
			core.GradientStop{Offset: 1, Color: withAlpha(col, 0)},
		))
		d.StrokePath(&p)
		if still {
			continue
		}
		for k := range 2 {
			t := float32(math.Mod(now/period+float64(i)*0.137+float64(k)*0.5, 1))
			dash := p.Trim(t, min(1, t+0.07))
			alpha := level * (1 - t) * 0.9
			d.SetLineWidth(1.6)
			d.SetStrokeColor(withAlpha(mixColor(ink, col, 0.35), alpha))
			d.StrokePath(dash)
		}
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (a *application) temperatureRow(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{
			Width:      core.Pct(100),
			AlignItems: core.AlignCenter,
			Margin:     core.Edges{Bottom: 14},
		},
		Children: []core.Node{
			bigNumber(
				func() string {
					a.trackState()
					if !a.climate.HasTarget {
						return "--"
					}
					return formatTemp(a.climate.Target)
				},
				func() string { a.trackState(); return a.unit },
				func() core.Color { return accent },
			),
			core.View{
				Style: core.Style{Margin: core.Edges{Top: -6}},
				Children: []core.Node{
					toggleChip(
						lucide.Leaf,
						func() string { return locales.Eco(cx) },
						func() bool { a.trackState(); return a.climate.Preset == "eco" },
						func() bool { a.trackState(); return !a.climate.HasPreset("eco") || !a.climate.Available() },
						func() core.Color { return green },
						func() { a.togglePreset("eco") },
					),
				},
			},
		},
	}
}

func (a *application) climateSliderRow(cx *core.Scope) core.Node {
	return sliderRow(cx, sliderOpts{
		Value:    func() float64 { a.trackState(); return a.climate.Target },
		Min:      func() float64 { a.trackState(); return a.climate.Min },
		Max:      func() float64 { a.trackState(); return a.climate.Max },
		Step:     func() float64 { a.trackState(); return a.climate.Step },
		Label:    func() string { return locales.Target(cx) },
		Lower:    func() string { return locales.Lower(cx) },
		Raise:    func() string { return locales.Raise(cx) },
		Color:    func() core.Color { a.trackState(); return modeColor(a.climate.Mode) },
		Disabled: func() bool { a.trackState(); return !a.climate.Available() },
		Bound:    func(t float64) string { return formatTemp(t) + "°" },
		Set:      a.setTarget,
	})
}

func (a *application) climateTiles(cx *core.Scope) core.Node {
	return tileRows(4, func(i int) core.Node {
		switch i {
		case 0:
			return menuTile(
				cx,
				func() *core.SVG { a.trackState(); return modeIcon(a.climate.Mode)() },
				func() core.Color { return accent },
				func() string { return locales.Mode(cx) },
				func() string { a.trackState(); return optionText(locales.For(cx), "mode", a.climate.Mode) },
				"mode",
				func() string { a.trackState(); return a.climate.Mode },
				func() []string { a.trackState(); return a.climate.ActiveModes() },
				func() bool { a.trackState(); return !a.climate.Available() },
				core.AlignStart,
				a.setMode,
			)
		case 1:
			return menuTile(
				cx,
				lucide.Fan,
				func() core.Color { return accent },
				func() string { return locales.FanSpeed(cx) },
				func() string { a.trackState(); return optionText(locales.For(cx), "fan", a.climate.FanMode) },
				"fan",
				func() string { a.trackState(); return a.climate.FanMode },
				func() []string { a.trackState(); return a.climate.FanModes },
				func() bool { a.trackState(); return !a.climate.Available() },
				core.AlignStart,
				a.setFan,
			)
		case 2:
			return a.sleepTile(cx)
		default:
			return menuTile(
				cx,
				lucide.Wind,
				func() core.Color { return accent },
				func() string { return locales.Airflow(cx) },
				func() string { a.trackState(); return optionText(locales.For(cx), "swing", a.climate.SwingMode) },
				"swing",
				func() string { a.trackState(); return a.climate.SwingMode },
				func() []string { a.trackState(); return a.climate.SwingModes },
				func() bool { a.trackState(); return !a.climate.Available() },
				core.AlignEnd,
				a.setSwing,
			)
		}
	})
}

func (a *application) sleepTile(cx *core.Scope) core.Node {
	on := func() bool { a.trackState(); return a.climate.Preset == "sleep" }
	disabled := func() bool { a.trackState(); return !a.climate.HasPreset("sleep") || !a.climate.Available() }
	valText := func() string {
		if on() {
			return locales.On(cx)
		}
		return locales.Off(cx)
	}
	return tileBase(
		func() string { return locales.Sleep(cx) + ": " + valText() },
		disabled,
		on,
		func() { a.togglePreset("sleep") },
		core.View{
			Style: core.Style{Width: core.Pct(100), Direction: core.Row, AlignItems: core.AlignStart},
			Children: []core.Node{
				tileIcon(lucide.Moon, func() core.Color {
					if on() {
						return accent
					}
					return inkMuted
				}),
				core.View{Style: core.Style{FlexGrow: 1}},
				tileDot(on, func() core.Color { return accent }),
			},
		},
		core.View{Style: core.Style{FlexGrow: 1}},
		tileText(func() string { return locales.Sleep(cx) }, valText),
	)
}
