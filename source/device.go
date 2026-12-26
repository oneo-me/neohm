package main

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/oneo-dev/neohm/source/internal/ha"
	"github.com/oneo-dev/neohm/source/locales"
)

func (a *application) devicePage(cx *core.Scope, entityID string, radius func() core.Points, windowDrag bool) core.Node {
	scrollRef := &core.Ref{}

	tileInfo := func() (ha.Tile, string, bool) {
		a.trackHome()
		a.trackState()
		return a.tileOf(entityID)
	}
	state := func() ha.State {
		t, _, ok := tileInfo()
		if !ok {
			return ha.State{EntityID: entityID}
		}
		return a.held(t.Entity)
	}
	view := func() tileView {
		t, _, _ := tileInfo()
		return a.tileView(locales.For(cx), t, state())
	}
	name := func() string {
		t, area, _ := tileInfo()
		return tileName(t.Name, area)
	}
	levelInfo := func() (ha.Level, bool, float64) {
		s := state()
		l, ok := s.Level()
		ok = ok && s.Available()
		val := 0.0
		if ok {
			val = a.level(s, l)
		}
		return l, ok, val
	}
	amount := func() float64 {
		s := state()
		l, ok, val := levelInfo()
		return a.sceneAmount(s, l, ok, val)
	}
	bright := func() float32 {
		l, ok, val := levelInfo()
		if ok && l.Name == "brightness" && val > 0 {
			return float32(amount())
		}
		return 1
	}

	header := a.titledHeader(
		cx,
		name,
		core.Dynamic(func(cx *core.Scope) core.Node {
			_, area, _ := tileInfo()
			s := state()
			msgs := locales.For(cx)
			if problem := a.problem(msgs, s.Available()); problem != "" {
				return headerSubtitle(func() string { return problem }, func() core.Color { return danger })
			}
			if area != "" {
				return headerSubtitle(func() string { return area }, func() core.Color { return inkMuted })
			}
			return nil
		}),
		a.devicePower(cx, state, view, name, bright),
	)

	s0 := core.Untracked(cx, state)

	content := core.Scroll{
		Ref:         scrollRef,
		EdgeEffects: core.EdgeEffects{Top: core.EdgeEffectSoft},
		Style:       core.Style{FlexGrow: 1, Width: core.Pct(100), Height: core.Pct(100)},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:     core.Pct(100),
					MinHeight: core.Pct(100),
					Padding:   core.Edges{Top: headerTotal + pageFade, Right: 18, Bottom: 18, Left: 18},
				},
				Children: []core.Node{
					deviceScene(cx, state, view, amount, func() {
						s := state()
						if _, ok := s.Toggle(); ok && s.Available() {
							a.toggle(s)
						}
					}),
					a.readout(cx, tileInfo, state, view, levelInfo),
					core.Show{
						When: func() bool {
							_, ok, _ := levelInfo()
							return ok
						},
						Then: func(cx *core.Scope) core.Node {
							return sliderRow(cx, sliderOpts{
								Value: func() float64 { _, _, v := levelInfo(); return v },
								Min:   func() float64 { l, _, _ := levelInfo(); return l.Min },
								Max:   func() float64 { l, _, _ := levelInfo(); return l.Max },
								Step:  func() float64 { l, _, _ := levelInfo(); return l.Step },
								Label: func() string {
									l, _, _ := levelInfo()
									return levelText(locales.For(cx), l.Name)
								},
								Lower: func() string {
									l, _, _ := levelInfo()
									msgs := locales.For(cx)
									return msgs.Decrease(levelText(msgs, l.Name))
								},
								Raise: func() string {
									l, _, _ := levelInfo()
									msgs := locales.For(cx)
									return msgs.Increase(levelText(msgs, l.Name))
								},
								Color: func() core.Color { return view().color },
								Bound: func(f float64) string { return strconv.Itoa(int(math.Round(f))) + "%" },
								Stops: func() []float64 { l, _, _ := levelInfo(); return l.Stops() },
								Set: func(f float64) {
									s := state()
									l, ok, _ := levelInfo()
									if ok {
										a.setLevel(s, l, f)
									}
								},
							})
						},
					},
					func() core.Node {
						if s0.Domain() == "light" {
							return a.lightColors(cx, state)
						}
						return nil
					}(),
					core.Dynamic(func(cx *core.Scope) core.Node {
						t, _, ok := tileInfo()
						if !ok {
							return nil
						}
						tiles := a.deviceTiles(cx, t, state(), view())
						if tiles != nil {
							return tiles
						}
						_, hasLevel, _ := levelInfo()
						s := state()
						_, _, warmth := s.Whites()
						if !hasLevel && !(s.Domain() == "light" && (warmth || s.Colorful())) {
							return core.View{Style: core.Style{FlexGrow: 0.45}}
						}
						return nil
					}),
				},
			},
		},
	}

	return pageFrame(cx, radius, windowDrag, scrollRef, header, content)
}

func levelText(msgs locales.Messages, name string) string {
	if s := msgs.LevelLabel(name); s != "" {
		return s
	}
	return name
}

func (a *application) problem(msgs locales.Messages, available bool) string {
	switch {
	case a.errorDisplay(msgs) != "":
		return a.errorDisplay(msgs)
	case !a.online:
		return msgs.Offline()
	case !available:
		return msgs.Unavailable()
	}
	return ""
}

func (a *application) devicePower(cx *core.Scope, state func() ha.State, view func() tileView, name func() string, bright func() float32) core.Node {
	return core.Show{
		When: func() bool {
			_, ok := state().Toggle()
			return ok
		},
		Then: func(cx *core.Scope) core.Node {
			return powerButton(
				func() string { return locales.QuickSwitch(cx, name()) },
				func() *core.SVG {
					s := state()
					if act, ok := s.Toggle(); ok && (act.Name == "open" || act.Name == "close") {
						return view().icon()
					}
					return lucide.Power()
				},
				func() bool { return view().lit },
				func() bool { return !state().Available() },
				func() core.Color { return view().color },
				bright,
				func() { a.toggle(state()) },
			)
		},
	}
}

func (a *application) sceneAmount(s ha.State, l ha.Level, hasLevel bool, value float64) float64 {
	if hasLevel && l.Max > l.Min {
		return (value - l.Min) / (l.Max - l.Min)
	}
	if s.Active() {
		return 1
	}
	return 0
}

func (a *application) readout(
	cx *core.Scope,
	tileInfo func() (ha.Tile, string, bool),
	state func() ha.State,
	view func() tileView,
	levelInfo func() (ha.Level, bool, float64),
) core.Node {
	parts := func() (number, unit, text, detail string, col core.Color) {
		t, _, _ := tileInfo()
		s := state()
		v := view()
		l, hasLevel, value := levelInfo()
		msgs := locales.For(cx)
		col = v.color
		switch {
		case s.Domain() == "sensor" || s.Domain() == "binary_sensor":
			if s.Str("friendly_name") != "" {
				detail = tileName(s.Name(), t.Name)
			}
			number, unit = a.readingParts(msgs, s)
			if _, err := strconv.ParseFloat(number, 64); err != nil {
				text, number, unit = a.readingText(msgs, s), "", ""
			}
		case hasLevel && (l.Name != "brightness" || s.Active() && value > 0):
			number, unit = strconv.Itoa(int(math.Round(value))), "%"
		default:
			text = stateText(msgs, s)
			if rest, ok := strings.CutPrefix(v.status, text+" · "); ok {
				detail = rest
			}
		}
		return
	}

	return core.View{
		Style: core.Style{
			Width:      core.Pct(100),
			AlignItems: core.AlignCenter,
			Margin:     core.Edges{Bottom: 14},
		},
		Children: []core.Node{
			core.Show{
				When: func() bool {
					n, _, _, _, _ := parts()
					return n != ""
				},
				Then: func(cx *core.Scope) core.Node {
					return bigNumber(
						func() string { n, _, _, _, _ := parts(); return n },
						func() string { _, u, _, _, _ := parts(); return u },
						func() core.Color { _, _, _, _, c := parts(); return c },
					)
				},
				Else: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Width:      core.Pct(100),
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							MinHeight:  core.Pt(80),
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { _, _, t, _, _ := parts(); return t },
								MaxLines:    2,
								Style: core.Style{
									FontSize:   40,
									FontWeight: core.FontWeightLight,
									Color:      ink,
									FlexGrow:   1,
									MinWidth:   core.Pt(0),
									TextAlign:  core.TextAlignCenter,
								},
							},
						},
					}
				},
			},
			core.Show{
				When: func() bool {
					_, _, _, d, _ := parts()
					return d != ""
				},
				Then: func(cx *core.Scope) core.Node {
					return core.Text{
						ContentFunc: func() string { _, _, _, d, _ := parts(); return d },
						MaxLines:    1,
						StyleFunc: func() core.Style {
							_, _, _, _, c := parts()
							return core.Style{
								FontSize:  14,
								Color:     mixColor(inkMuted, c, 0.4),
								Width:     core.Pct(100),
								TextAlign: core.TextAlignCenter,
							}
						},
					}
				},
			},
		},
	}
}

func (a *application) deviceTiles(cx *core.Scope, t ha.Tile, s ha.State, v tileView) core.Node {
	if d := s.Domain(); d == "sensor" || d == "binary_sensor" {
		return tileRows(len(t.Readings), func(i int) core.Node {
			return a.readingTile(cx, t, t.Readings[i])
		})
	}
	power := false
	if act, ok := s.Toggle(); ok {
		power = act.Name == "turn_on" || act.Name == "turn_off"
	}
	var actions, options []ha.Action
	for _, act := range s.Actions() {
		switch {
		case power && (act.Name == "turn_on" || act.Name == "turn_off"):
		case act.Option:
			options = append(options, act)
		default:
			actions = append(actions, act)
		}
	}
	n := len(actions)
	if len(options) > 0 {
		n++
	}
	return tileRows(n, func(i int) core.Node {
		if i < len(actions) {
			act := actions[i]
			return a.actionTile(cx, act, s, v)
		}
		return a.optionTile(cx, s, v, options)
	})
}

func (a *application) actionTile(cx *core.Scope, act ha.Action, s ha.State, v tileView) core.Node {
	label := func() string { return actionText(locales.For(cx), act, s) }
	disabled := func() bool { return act.Disabled || !s.Available() }
	checked := func() bool { return act.Current }
	return tileBase(
		label,
		disabled,
		checked,
		func() { a.perform(s, act) },
		core.View{
			Style: core.Style{Width: core.Pct(100), Direction: core.Row, AlignItems: core.AlignStart},
			Children: []core.Node{
				tileIcon(actionIcon(act.Name), func() core.Color { return v.color }),
				core.View{Style: core.Style{FlexGrow: 1}},
				func() core.Node {
					if act.Current {
						return tileDot(func() bool { return true }, func() core.Color { return v.color })
					}
					return nil
				}(),
			},
		},
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Text{
			ContentFunc: label,
			MaxLines:    2,
			Style:       core.Style{FontSize: 12, FontWeight: core.FontWeightBold, Color: ink},
		},
	)
}

func (a *application) optionTile(cx *core.Scope, s ha.State, v tileView, options []ha.Action) core.Node {
	kind := "select"
	title := func() string { return locales.Option(cx) }
	if s.Domain() == "water_heater" {
		kind = "water"
		title = func() string { return locales.Mode(cx) }
	}
	names := make([]string, len(options))
	current := ""
	for i, o := range options {
		names[i] = o.Name
		if o.Current {
			current = o.Name
		}
	}
	return menuTile(
		cx,
		v.icon,
		func() core.Color { return v.color },
		title,
		func() string { return optionText(locales.For(cx), kind, current) },
		kind,
		func() string { return current },
		func() []string { return names },
		func() bool { return !s.Available() },
		core.AlignEnd,
		func(choice string) {
			for _, o := range options {
				if o.Name == choice {
					a.perform(s, o)
					return
				}
			}
		},
	)
}

func (a *application) readingTile(cx *core.Scope, t ha.Tile, r ha.State) core.Node {
	msgs := locales.For(cx)
	name := tileName(r.Name(), t.Name)
	value := a.readingText(msgs, r)
	look := a.sensorTile(msgs, ha.Tile{}, r)
	return core.View{
		Label: name + ": " + value,
		Style: core.Style{
			Width:        core.Pct(100),
			MinWidth:     core.Pt(0),
			Height:       core.Pt(controlHeight),
			CornerRadius: 20,
			Padding:      core.Edges{Top: 12, Right: 8, Bottom: 12, Left: 10},
			Background:   tileFace,
			BorderWidth:  1,
			BorderColor:  tileEdge,
			AlignItems:   core.AlignStart,
		},
		Children: []core.Node{
			tileIcon(look.icon, func() core.Color { return look.color }),
			core.View{Style: core.Style{FlexGrow: 1}},
			tileText(func() string { return name }, func() string { return value }),
		},
	}
}

func actionIcon(name string) func() *core.SVG {
	switch name {
	case "turn_on", "turn_off":
		return lucide.Power
	case "open":
		return lucide.ArrowUpToLine
	case "close":
		return lucide.ArrowDownToLine
	case "stop":
		return lucide.Square
	case "lock":
		return lucide.Lock
	case "unlock":
		return lucide.LockOpen
	case "open_door":
		return lucide.DoorOpen
	case "play", "start":
		return lucide.Play
	case "pause":
		return lucide.Pause
	case "previous":
		return lucide.SkipBack
	case "next":
		return lucide.SkipForward
	case "return", "dock":
		return lucide.House
	case "locate":
		return lucide.LocateFixed
	case "disarm":
		return lucide.ShieldOff
	case "arm_home":
		return lucide.House
	case "arm_away":
		return lucide.Plane
	case "arm_night":
		return lucide.Moon
	case "arm_vacation":
		return lucide.TreePalm
	case "arm_custom_bypass":
		return lucide.ShieldPlus
	case "press":
		return lucide.Pointer
	}
	return lucide.CircleDot
}
