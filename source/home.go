package main

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base/dragdrop"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-dev/neohm/source/internal/ha"
	"github.com/oneo-dev/neohm/source/locales"
)

// tileHeight is the height of a home tile.
const tileHeight core.Points = 112

// pinnedID is the ID of the group of pinned tiles above Home's areas.
const pinnedID = "@pinned"

// homeDrag identifies an area or a tile being dragged.
type homeDrag struct {
	active       bool
	area, entity string
}

// reorder records the order saved before a live drag so Escape or an outside
// drop restores it.
type reorder struct {
	drag          homeDrag
	areas, pinned []string
	tiles         map[string][]string
	moved         bool
	dropped       bool
}

func cloneTileOrder(m map[string][]string) map[string][]string {
	if m == nil {
		return nil
	}
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = slices.Clone(v)
	}
	return out
}

func (a *application) startReorder(d homeDrag) {
	a.reorder = &reorder{
		drag:   d,
		areas:  slices.Clone(a.config.AreaOrder),
		pinned: slices.Clone(a.config.Pinned),
		tiles:  cloneTileOrder(a.config.TileOrder),
	}
	if a.dragSig != nil {
		a.dragSig.Set(d)
	}
}

func (a *application) endReorder(res dragdrop.Result) {
	if a.dragSig != nil {
		a.dragSig.Set(homeDrag{})
	}
	r := a.reorder
	a.reorder = nil
	if r == nil || !r.moved {
		return
	}
	if res.Dropped || r.dropped {
		a.save()
		return
	}
	a.config.AreaOrder, a.config.TileOrder, a.config.Pinned = r.areas, r.tiles, r.pinned
	a.arrange()
	a.bumpHome()
}

type homeMode uint8

const (
	homeSetup homeMode = iota
	homeEmpty
	homeList
)

func (a *application) homePage(cx *core.Scope, radius func() core.Points, windowDrag bool) core.Node {
	scrollRef := &core.Ref{}
	header := pageHeader(
		func() string { return locales.AppName(cx) },
		a.settingsButton(cx),
	)
	mode := core.NewMemo(cx, func() homeMode {
		a.trackHome()
		a.trackState()
		switch {
		case !a.configured() || !a.listed:
			return homeSetup
		case len(a.home) == 0:
			return homeEmpty
		default:
			return homeList
		}
	})
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		switch mode.Get() {
		case homeSetup:
			return a.setupView(cx)
		case homeEmpty:
			return core.View{
				Style: core.Style{
					FlexGrow:       1,
					Width:          core.Pct(100),
					Height:         core.Pct(100),
					JustifyContent: core.JustifyCenter,
					AlignItems:     core.AlignCenter,
					Gap:            10,
					Padding:        core.Edges{Top: headerTotal, Right: 24, Bottom: 48, Left: 24},
				},
				Children: []core.Node{
					core.Icon{
						SVG:   lucide.House(),
						Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), Color: inkMuted},
					},
					core.Text{
						ContentFunc: func() string { return locales.NoDevices(cx) },
						Style:       core.Style{FontSize: 17, FontWeight: core.FontWeightBold, Color: ink},
					},
					core.Text{
						ContentFunc: func() string { return locales.NoDevicesBody(cx) },
						Style: core.Style{
							FontSize:  13,
							Color:     inkMuted,
							TextAlign: core.TextAlignCenter,
							MaxWidth:  core.Pt(260),
						},
					},
				},
			}
		default:
			return a.homeListView(cx, scrollRef)
		}
	})
	return pageFrame(cx, radius, windowDrag, scrollRef, header, content)
}

func (a *application) homeListView(cx *core.Scope, scrollRef *core.Ref) core.Node {
	sections := func() []ha.Section {
		a.trackHome()
		return a.home
	}
	return dragdrop.Area{
		Children: []core.Node{
			scrollContent(
				scrollRef,
				core.Point{Y: a.homeScrollY},
				func(e core.ScrollEvent) {
					if !e.Stale {
						a.homeScrollY = e.Offset.Y
					}
				},
				18,
				// Error banner when a refresh fails after devices were already listed.
				core.Show{
					When: func() bool {
						a.trackState()
						return a.errorDisplay(locales.For(cx)) != ""
					},
					Then: func(cx *core.Scope) core.Node {
						return core.View{
							Style: core.Style{
								Width:      core.Pct(100),
								Direction:  core.Row,
								AlignItems: core.AlignCenter,
								Gap:        8,
								Padding:    core.Symmetric(0, 4),
							},
							Children: []core.Node{
								core.Icon{
									SVG:   lucide.TriangleAlert(),
									Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: danger, FlexShrink: core.NoShrink},
								},
								core.Text{
									ContentFunc: func() string {
										a.trackState()
										return a.errorDisplay(locales.For(cx))
									},
									Style: core.Style{FontSize: 12, Color: inkMuted, FlexGrow: 1, MinWidth: core.Pt(0)},
								},
							},
						}
					},
				},
				// Outer drop target so releasing anywhere among the areas keeps the order.
				dragdrop.Target{
					Accept: func(data any) bool {
						_, ok := data.(homeDrag)
						return ok
					},
					OnDrop: func(dragdrop.Event) {
						if a.reorder != nil {
							a.reorder.dropped = true
						}
					},
					View: core.View{
						Style: core.Style{Width: core.Pct(100), Gap: 18},
						Children: []core.Node{
							core.Each(sections, func(s ha.Section) string { return s.ID },
								func(cx *core.Scope, item func() ha.Section, _ func() int) core.Node {
									return a.areaView(cx, item)
								},
							),
						},
					},
				},
			),
		},
	}
}

func (a *application) areaView(cx *core.Scope, secFn func() ha.Section) core.Node {
	var areaH core.Points
	secID := secFn().ID

	collapsed := func() bool {
		a.trackHome()
		if secID == pinnedID {
			return false
		}
		s := secFn()
		if s.Area == "" && len(a.home) <= 1 {
			return false
		}
		return slices.Contains(a.config.Collapsed, secID)
	}

	moveOver := func(ev dragdrop.Event) {
		d, ok := ev.Data.(homeDrag)
		if !ok || d.entity != "" || d.area == secID || secID == pinnedID {
			return
		}
		after := areaH > 0 && ev.Position.Y >= areaH/2
		a.moveArea(d.area, secID, after)
	}

	tilesFn := func() []ha.Tile {
		a.trackHome()
		return secFn().Tiles
	}

	type areaHeaderKind uint8
	const (
		headerNone areaHeaderKind = iota
		headerPinned
		headerNamed
		headerOther
	)
	headerKind := core.NewMemo(cx, func() areaHeaderKind {
		a.trackHome()
		s := secFn()
		switch {
		case s.ID == pinnedID:
			return headerPinned
		case s.Area != "":
			return headerNamed
		case len(a.home) > 1:
			return headerOther
		default:
			return headerNone
		}
	})

	body := core.View{
		Style: core.Style{Width: core.Pct(100), Gap: 10},
		OnLayout: func(b core.Bounds) {
			areaH = b.Size.Height
		},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				switch headerKind.Get() {
				case headerPinned:
					return core.View{
						Style: core.Style{
							Width:      core.Pct(100),
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        6,
							Padding:    core.Symmetric(2, 4),
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return locales.Pinned(cx) },
								MaxLines:    1,
								Style: core.Style{
									FontSize:   13,
									FontWeight: core.FontWeightBold,
									Color:      inkMuted,
									FlexGrow:   1,
									MinWidth:   core.Pt(0),
								},
							},
							core.Icon{
								SVG:   lucide.Pin(),
								Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: inkMuted},
							},
						},
					}
				case headerNamed:
					return a.areaHeader(cx, secID, func() string { return secFn().Area }, collapsed)
				case headerOther:
					return a.areaHeader(cx, secID, func() string { return locales.OtherDevices(cx) }, collapsed)
				default:
					return nil
				}
			}),
			core.Show{
				When: func() bool { return !collapsed() },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Display:             core.DisplayGrid,
							GridTemplateColumns: "repeat(3, minmax(0, 1fr))",
							Gap:                 8,
							Width:               core.Pct(100),
						},
						Children: []core.Node{
							core.Each(tilesFn, func(t ha.Tile) string { return t.Entity.EntityID },
								func(cx *core.Scope, item func() ha.Tile, _ func() int) core.Node {
									return a.tileCard(cx, item, secFn)
								},
							),
						},
					}
				},
			},
		},
	}

	if secID == pinnedID {
		return body
	}
	return dragdrop.Target{
		Accept: func(data any) bool {
			d, ok := data.(homeDrag)
			return ok && d.entity == "" && d.area != secID
		},
		OnEnter: moveOver,
		OnMove:  moveOver,
		OnDrop: func(dragdrop.Event) {
			if a.reorder != nil {
				a.reorder.dropped = true
			}
		},
		View: body,
	}
}

func (a *application) areaHeader(cx *core.Scope, secID string, name func() string, collapsed func() bool) core.Node {
	headerBtn := core.View{
		Role:      core.RoleButton,
		LabelFunc: name,
		Expanded:  func() bool { return !collapsed() },
		OnPress: func(core.PressEvent) {
			a.toggleArea(secID)
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Width:      core.Pct(100),
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        6,
				Padding:    core.Symmetric(2, 4),
			}
			if a.dragSig != nil {
				d := a.dragSig.Get()
				if d.active && d.entity == "" && d.area == secID {
					s.Opacity = core.Alpha(0.4)
				}
			}
			return s
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: name,
				MaxLines:    1,
				Style: core.Style{
					FontSize:   13,
					FontWeight: core.FontWeightBold,
					Color:      inkMuted,
					FlexGrow:   1,
					MinWidth:   core.Pt(0),
				},
			},
			core.Show{
				When: collapsed,
				Then: func(cx *core.Scope) core.Node {
					return core.Text{
						ContentFunc: func() string {
							a.trackHome()
							for _, s := range a.home {
								if s.ID == secID {
									return strconv.Itoa(len(s.Tiles))
								}
							}
							return ""
						},
						Style: core.Style{FontSize: 12, Color: inkMuted},
					}
				},
			},
			core.Icon{
				SVG: lucide.ChevronDown(),
				StyleFunc: func() core.Style {
					rot := float32(0)
					if collapsed() {
						rot = -90
					}
					return core.Style{
						Width:      core.Pt(14),
						Height:     core.Pt(14),
						Color:      inkMuted,
						Transform:  core.Transform{Rotate: rot},
						Transition: core.Transition{Duration: 160 * time.Millisecond},
					}
				},
			},
		},
	}

	if a.areaCount() <= 1 {
		return headerBtn
	}
	return dragdrop.Source{
		View: headerBtn,
		Data: func() any { return homeDrag{active: true, area: secID} },
		Preview: func(any) core.Node {
			return core.View{
				Style: glassStyle(rgba(20, 30, 60, 0.9), 10, false).Merge(core.Style{
					Padding: core.Symmetric(4, 10),
				}),
				Children: []core.Node{
					core.Text{Content: name(), Style: core.Style{FontSize: 13, FontWeight: core.FontWeightBold, Color: ink}},
				},
			}
		},
		OnStart: func(data any) {
			if d, ok := data.(homeDrag); ok {
				a.startReorder(d)
			}
		},
		OnEnd: a.endReorder,
	}
}

func (a *application) areaCount() int {
	if len(a.home) > 0 && a.home[0].ID == pinnedID {
		return len(a.home) - 1
	}
	return len(a.home)
}

func (a *application) toggleArea(id string) {
	if i := slices.Index(a.config.Collapsed, id); i >= 0 {
		a.config.Collapsed = slices.Delete(slices.Clone(a.config.Collapsed), i, i+1)
	} else {
		a.config.Collapsed = append(slices.Clone(a.config.Collapsed), id)
	}
	a.save()
	a.bumpHome()
}

func (a *application) togglePin(id string) {
	if i := slices.Index(a.config.Pinned, id); i >= 0 {
		a.config.Pinned = slices.Delete(slices.Clone(a.config.Pinned), i, i+1)
	} else {
		a.config.Pinned = append(slices.Clone(a.config.Pinned), id)
	}
	a.arrange()
	a.save()
	a.bumpHome()
}

func (a *application) moveArea(id, target string, after bool) {
	i := slices.IndexFunc(a.home, func(s ha.Section) bool { return s.ID == id })
	to := slices.IndexFunc(a.home, func(s ha.Section) bool { return s.ID == target })
	if i < 0 || to < 0 {
		return
	}
	if after {
		to++
	}
	if i < to {
		to--
	}
	if i == to {
		return
	}
	s := a.home[i]
	a.home = slices.Insert(slices.Delete(slices.Clone(a.home), i, i+1), to, s)
	a.config.AreaOrder = nil
	for _, s := range a.home {
		if s.ID != pinnedID {
			a.config.AreaOrder = append(a.config.AreaOrder, s.ID)
		}
	}
	if a.reorder != nil {
		a.reorder.moved = true
	}
	a.bumpHome()
}

func (a *application) moveTile(area, id, target string) {
	k := slices.IndexFunc(a.home, func(s ha.Section) bool { return s.ID == area })
	if k < 0 {
		return
	}
	tiles := slices.Clone(a.home[k].Tiles)
	i := slices.IndexFunc(tiles, func(t ha.Tile) bool { return t.Entity.EntityID == id })
	to := slices.IndexFunc(tiles, func(t ha.Tile) bool { return t.Entity.EntityID == target })
	if i < 0 || to < 0 || i == to {
		return
	}
	t := tiles[i]
	tiles = slices.Insert(slices.Delete(tiles, i, i+1), to, t)
	home := slices.Clone(a.home)
	home[k].Tiles = tiles
	a.home = home
	if a.reorder != nil {
		a.reorder.moved = true
	}
	if area == pinnedID {
		a.config.Pinned = tileIDs(tiles)
		a.bumpHome()
		return
	}
	a.config.TileOrder = maps.Clone(a.config.TileOrder)
	if a.config.TileOrder == nil {
		a.config.TileOrder = map[string][]string{}
	}
	a.config.TileOrder[area] = tileIDs(tiles)
	a.bumpHome()
}

func tileIDs(tiles []ha.Tile) []string {
	ids := make([]string, len(tiles))
	for i, t := range tiles {
		ids[i] = t.Entity.EntityID
	}
	return ids
}

func (a *application) arrange() {
	var pinned []ha.Tile
	var home []ha.Section
	for _, s := range a.sections {
		s.Tiles = slices.DeleteFunc(slices.Clone(s.Tiles), func(t ha.Tile) bool {
			if !slices.Contains(a.config.Pinned, t.Entity.EntityID) {
				return false
			}
			pinned = append(pinned, t)
			return true
		})
		if len(s.Tiles) > 0 {
			home = append(home, s)
		}
	}
	home = arrange(home, a.config.AreaOrder, a.config.TileOrder)
	if len(pinned) > 0 {
		home = slices.Insert(home, 0, ha.Section{ID: pinnedID, Tiles: pinned})
		arrange(home[:1], nil, map[string][]string{pinnedID: a.config.Pinned})
	}
	a.home = home
}

func arrange(home []ha.Section, areas []string, tiles map[string][]string) []ha.Section {
	slices.SortStableFunc(home, func(x, y ha.Section) int {
		return cmp.Compare(rank(areas, x.ID), rank(areas, y.ID))
	})
	for _, s := range home {
		if order, ok := tiles[s.ID]; ok {
			slices.SortStableFunc(s.Tiles, func(x, y ha.Tile) int {
				return cmp.Compare(rank(order, x.Entity.EntityID), rank(order, y.Entity.EntityID))
			})
		}
	}
	return home
}

func rank(order []string, id string) int {
	if i := slices.Index(order, id); i >= 0 {
		return i
	}
	return len(order)
}

func (a *application) settingsButton(cx *core.Scope) core.Node {
	hasUpdate := func() bool {
		a.trackUpd()
		return a.upd.phase == updateAvailable
	}
	label := func() string {
		if hasUpdate() {
			return locales.SettingsUpdate(cx)
		}
		return locales.SettingsTitle(cx)
	}
	return core.View{
		Style: core.Style{FlexShrink: core.NoShrink, Position: core.Relative},
		Children: []core.Node{
			ui.IconButton{
				Icon:      lucide.Settings,
				LabelFunc: label,
				Variant:   ui.IconButtonFilled,
				Size:      36,
				IconSize:  18,
				Fill:      ui.Fixed(rgba(255, 255, 255, 0.08)),
				Tint:      ui.Fixed(ink),
				OnPress:   func() { a.showSettings() },
			},
			core.Show{
				When: hasUpdate,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						PointerEvents: core.PointerEventsNone,
						Style: core.Style{
							Position:     core.Absolute,
							Top:          core.Pt(0),
							Right:        core.Pt(0),
							Width:        core.Pt(10),
							Height:       core.Pt(10),
							CornerRadius: 5,
							Background:   accent,
							BorderWidth:  2,
							BorderColor:  panelTop,
						},
					}
				},
			},
		},
	}
}

func (a *application) setupView(cx *core.Scope) core.Node {
	loading := func() bool {
		a.trackState()
		return a.configured() && a.errorKey == ""
	}
	return core.View{
		Style: core.Style{
			FlexGrow:       1,
			Width:          core.Pct(100),
			Height:         core.Pct(100),
			JustifyContent: core.JustifyCenter,
			AlignItems:     core.AlignCenter,
			Gap:            14,
			Padding:        core.Edges{Top: headerTotal, Right: 24, Bottom: 48, Left: 24},
		},
		Children: []core.Node{
			core.Icon{
				SVG:   lucide.House(),
				Style: core.Style{Width: core.Pt(48), Height: core.Pt(48), Color: accent},
			},
			core.Show{
				When: loading,
				Then: func(cx *core.Scope) core.Node {
					return ui.Spinner{Size: 28}
				},
				Else: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{AlignItems: core.AlignCenter, Gap: 14},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return locales.SetupTitle(cx) },
								Style:       core.Style{FontSize: 18, FontWeight: core.FontWeightBold, Color: ink},
							},
							core.Text{
								ContentFunc: func() string {
									a.trackState()
									msgs := locales.For(cx)
									if e := a.errorDisplay(msgs); e != "" {
										return e
									}
									return msgs.SetupBody()
								},
								Style: core.Style{
									FontSize:  13,
									Color:     inkMuted,
									TextAlign: core.TextAlignCenter,
									MaxWidth:  core.Pt(260),
								},
							},
							ui.Button{
								TextFunc: func() string { return locales.Settings(cx) },
								Variant:  ui.ButtonPrimary,
								Style:    core.Style{Height: core.Pt(36), Padding: core.Symmetric(0, 18), CornerRadius: 18},
								OnPress:  func() { a.showSettings() },
							},
						},
					}
				},
			},
		},
	}
}

func (a *application) tileCard(cx *core.Scope, tileFn func() ha.Tile, secFn func() ha.Section) core.Node {
	entityID := tileFn().Entity.EntityID
	secID := secFn().ID

	state := func() ha.State {
		a.trackState()
		return a.held(tileFn().Entity)
	}
	view := func() tileView {
		a.trackState()
		t := tileFn()
		return a.tileView(locales.For(cx), t, a.held(t.Entity))
	}
	name := func() string {
		a.trackHome()
		return tileName(tileFn().Name, secFn().Area)
	}
	switches := func() bool {
		_, ok := state().Toggle()
		return ok
	}

	card := core.View{
		Role: func() core.Role {
			if switches() {
				return core.RoleSwitch
			}
			return core.RoleButton
		}(),
		LabelFunc: func() string {
			n := name()
			if switches() {
				return locales.QuickSwitch(cx, n)
			}
			return n + ", " + view().status
		},
		Disabled: func() bool {
			return switches() && !state().Available()
		},
		Checked: func() bool {
			return switches() && view().lit
		},
		OnPress: func(core.PressEvent) {
			t := tileFn()
			s := a.held(t.Entity)
			if _, ok := s.Toggle(); ok {
				if s.Available() {
					a.toggle(s)
				}
				return
			}
			a.open(t)
		},
		StyleFunc: func() core.Style {
			v := view()
			s := state()
			level := float32(0)
			if v.lit {
				level = 1
			}
			tint := mixColor(rgba(255, 255, 255, 0.04), withAlpha(v.color, 0.30), level)
			st := glassStyle(tint, 20, true).Merge(core.Style{
				Width:          core.Pct(100),
				Height:         core.Pt(tileHeight),
				Padding:        core.All(12),
				AlignItems:     core.AlignStart,
				JustifyContent: core.JustifySpaceBetween,
				Transition:     core.Transition{Duration: 220 * time.Millisecond},
				Active: &core.Style{
					Transform: core.Transform{ScaleX: 0.97, ScaleY: 0.97},
				},
				FocusVisible: &core.Style{
					OutlineWidth:  2,
					OutlineOffset: 2,
					OutlineColor:  accent,
				},
			})
			if level > 0 {
				st.Shadows = []core.BoxShadow{{Offset: core.Point{Y: 8}, Blur: 24, Color: withAlpha(v.color, 0.28*level)}}
			}
			if !s.Available() {
				st.Opacity = core.Alpha(0.45)
			}
			return st
		},
		Children: []core.Node{
			deviceDisc(view, 36),
			core.View{
				Style: core.Style{Width: core.Pct(100)},
				Children: []core.Node{
					core.Text{
						ContentFunc: name,
						MaxLines:    2,
						Style: core.Style{
							FontSize:   13,
							FontWeight: core.FontWeightSemibold,
							Color:      ink,
						},
					},
					core.Text{
						ContentFunc: func() string { return view().status },
						MaxLines:    1,
						StyleFunc: func() core.Style {
							v := view()
							c := inkMuted
							if v.lit {
								c = mixColor(v.color, ink, 0.4)
							}
							return core.Style{
								FontSize: 12,
								Color:    c,
								Margin:   core.Edges{Top: 2},
							}
						},
					},
				},
			},
		},
	}

	detailsBtn := core.Show{
		When: switches,
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{
					Position: core.Absolute,
					Top:      core.Pt(16),
					Right:    core.Pt(12),
				},
				Children: []core.Node{
					ui.IconButton{
						Icon:      lucide.ChevronRight,
						LabelFunc: func() string { return locales.DeviceDetails(cx, name()) },
						Variant:   ui.IconButtonFilled,
						Size:      28,
						IconSize:  14,
						Fill:      ui.Fixed(rgba(255, 255, 255, 0.08)),
						Tint:      ui.Fixed(ink),
						OnPress:   func() { a.open(tileFn()) },
					},
				},
			}
		},
	}

	pinIcon := lucide.Pin
	if secID == pinnedID {
		pinIcon = lucide.PinOff
	}
	cardWithMenu := ui.ContextMenu{
		Style:   core.Style{Width: core.Pct(100), Height: core.Pt(tileHeight)},
		Trigger: card,
		Children: []core.Node{
			ui.MenuItem{
				Icon: pinIcon,
				TextFunc: func() string {
					if secID == pinnedID {
						return locales.Unpin(cx)
					}
					return locales.Pin(cx)
				},
				OnSelect: func() { a.togglePin(entityID) },
			},
		},
	}

	outer := core.View{
		StyleFunc: func() core.Style {
			st := core.Style{
				Height:   core.Pt(tileHeight),
				Position: core.Relative,
			}
			if a.dragSig != nil {
				d := a.dragSig.Get()
				if d.active && d.area == secID && d.entity == entityID {
					st.Opacity = core.Alpha(0.4)
				}
			}
			return st
		},
		Children: []core.Node{cardWithMenu, detailsBtn},
	}

	draggable := dragdrop.Source{
		View: outer,
		Data: func() any {
			if len(secFn().Tiles) <= 1 {
				return nil
			}
			return homeDrag{active: true, area: secID, entity: entityID}
		},
		Preview: func(any) core.Node {
			return core.View{
				Style: glassStyle(rgba(20, 30, 60, 0.92), 14, false).Merge(core.Style{
					Padding: core.Symmetric(6, 12),
				}),
				Children: []core.Node{
					core.Text{Content: name(), Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: ink}},
				},
			}
		},
		OnStart: func(data any) {
			if d, ok := data.(homeDrag); ok && d.entity != "" {
				a.startReorder(d)
			}
		},
		OnEnd: a.endReorder,
	}

	return dragdrop.Target{
		Accept: func(data any) bool {
			d, ok := data.(homeDrag)
			return ok && d.area == secID && d.entity != "" && d.entity != entityID
		},
		OnEnter: func(ev dragdrop.Event) {
			if d, ok := ev.Data.(homeDrag); ok {
				a.moveTile(secID, d.entity, entityID)
			}
		},
		OnDrop: func(dragdrop.Event) {
			if a.reorder != nil {
				a.reorder.dropped = true
			}
		},
		View: core.View{
			Style:    core.Style{Height: core.Pt(tileHeight)},
			Children: []core.Node{draggable},
		},
	}
}

func deviceDisc(view func() tileView, size core.Points) core.Node {
	iconSz := size * 19 / 36
	return core.View{
		StyleFunc: func() core.Style {
			v := view()
			disc := rgba(255, 255, 255, 0.07)
			if v.neutral {
				disc = withAlpha(v.color, 0.16)
			} else if v.lit {
				disc = v.color
			}
			return core.Style{
				Width:          core.Pt(size),
				Height:         core.Pt(size),
				CornerRadius:   size / 2,
				FlexShrink:     core.NoShrink,
				Background:     disc,
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
				Transition:     core.Transition{Duration: 220 * time.Millisecond},
			}
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG { return view().icon() },
				StyleFunc: func() core.Style {
					v := view()
					glyph := inkMuted
					if v.neutral {
						glyph = v.color
					} else if v.lit {
						glyph = discInk
					}
					return core.Style{
						Width:  core.Pt(iconSz),
						Height: core.Pt(iconSz),
						Color:  glyph,
					}
				},
			},
		},
	}
}

// open shows the page of the device of tile t.
func (a *application) open(t ha.Tile) {
	if t.Entity.Domain() == "climate" {
		a.openClimate(ha.ParseClimate(a.held(t.Entity)))
		return
	}
	a.openDevice(t.Entity.EntityID)
}

// tileName drops the area's name from the front of a device's, which the
// heading above already says: "Lamp" for "Bedroom Lamp" in the bedroom.
func tileName(name, area string) string {
	if area == "" || len(name) <= len(area) || !strings.EqualFold(name[:len(area)], area) {
		return name
	}
	if rest := strings.TrimLeft(name[len(area):], " -_·:："); rest != "" {
		return rest
	}
	return name
}
