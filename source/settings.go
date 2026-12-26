package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-dev/neohm/source/locales"
)

const (
	groupRadius core.Points = 22
	badgeSize   core.Points = 30
)

func settingsCardStyle() core.Style {
	return glassStyle(rgba(255, 255, 255, 0.04), groupRadius, false).Merge(core.Style{
		Width: core.Pct(100),
	})
}

func (a *application) settingsPage(cx *core.Scope, radius func() core.Points, windowDrag bool) core.Node {
	scrollRef := &core.Ref{}
	header := pageHeader(
		func() string { return locales.SettingsTitle(cx) },
		ui.IconButton{
			Icon:      lucide.X,
			LabelFunc: func() string { return locales.CloseSettings(cx) },
			Variant:   ui.IconButtonFilled,
			Size:      36,
			IconSize:  18,
			Fill:      ui.Fixed(rgba(255, 255, 255, 0.08)),
			Tint:      ui.Fixed(ink),
			OnPress:   func() { a.closeSettings() },
		},
	)
	content := scrollContent(
		scrollRef,
		core.Point{},
		nil,
		18,
		ui.FormSection{
			TitleFunc: func() string { return locales.General(cx) },
			CardStyle: settingsCardStyle(),
			Children: []core.Node{
				a.languageRow(cx),
				a.openAtLoginRow(cx),
			},
		},
		a.connectionGroup(cx),
		a.updatesGroup(cx),
		ui.FormSection{
			CardStyle: settingsCardStyle(),
			Children: []core.Node{
				ui.FormRow{
					Leading:      badge(cx, lucide.LogOut, ui.Fixed(danger)),
					LeadingWidth: badgeSize,
					TitleFunc:    func() string { return locales.Quit(cx) },
					Variant:      ui.FormRowDanger,
					MinHeight:    54,
					OnPress:      func() { a.quit() },
				},
			},
		},
	)
	return pageFrame(cx, radius, windowDrag, scrollRef, header, content)
}

func (a *application) connectionGroup(cx *core.Scope) core.Node {
	connectDetail := func() (string, core.Color) {
		a.trackState()
		msgs := locales.For(cx)
		switch e := a.errorDisplay(msgs); {
		case a.connecting:
			return msgs.Connecting(), inkMuted
		case e != "":
			return e, danger
		case a.connected:
			return msgs.ConnectedTo(a.tileCount()), green
		default:
			return "", inkMuted
		}
	}
	connecting := func() bool {
		a.trackState()
		return a.connecting
	}
	return ui.FormSection{
		TitleFunc:  func() string { return locales.Connection(cx) },
		FooterFunc: func() string { return locales.TokenHint(cx) },
		CardStyle:  settingsCardStyle(),
		Children: []core.Node{
			fieldRow(
				cx,
				lucide.Server,
				cyan,
				func() string { return locales.Address(cx) },
				func() string {
					if a.addressSig != nil {
						return a.addressSig.Get()
					}
					return a.address
				},
				func(v string) {
					a.address = v
					if a.addressSig != nil {
						a.addressSig.Set(v)
					}
				},
				"http://homeassistant.local:8123",
				false,
				a.saveConnection,
			),
			fieldRow(
				cx,
				lucide.KeyRound,
				amber,
				func() string { return locales.Token(cx) },
				func() string {
					if a.tokenSig != nil {
						return a.tokenSig.Get()
					}
					return a.token
				},
				func(v string) {
					a.token = v
					if a.tokenSig != nil {
						a.tokenSig.Set(v)
					}
				},
				"",
				true,
				a.saveConnection,
			),
			ui.FormRow{
				Leading:      badge(cx, lucide.Link, ui.Fixed(accent)),
				LeadingWidth: badgeSize,
				TitleFunc:    func() string { return locales.Connect(cx) },
				Variant:      ui.FormRowAccent,
				MinHeight:    54,
				Below: coloredDetail(
					func() string { d, _ := connectDetail(); return d },
					func() core.Color { _, c := connectDetail(); return c },
				),
				Control: core.Show{
					When: connecting,
					Then: func(*core.Scope) core.Node {
						return ui.Spinner{Size: 16}
					},
				},
				Disabled: func() bool {
					if connecting() {
						return false
					}
					addr := a.address
					if a.addressSig != nil {
						addr = a.addressSig.Get()
					}
					tok := a.token
					if a.tokenSig != nil {
						tok = a.tokenSig.Get()
					}
					return addr == "" || tok == ""
				},
				OnPress: func() {
					if !connecting() {
						a.saveConnection()
					}
				},
			},
		},
	}
}

func (a *application) languageRow(cx *core.Scope) core.Node {
	current := func() string {
		a.trackState()
		if a.config.Language == "" {
			return locales.LanguageSystem(cx)
		}
		return locales.In(a.config.Language).LanguageName()
	}
	return ui.FormRow{
		Leading:      badge(cx, lucide.Languages, ui.Fixed(lavender)),
		LeadingWidth: badgeSize,
		TitleFunc:    func() string { return locales.Language(cx) },
		MinHeight:    54,
		Control:      a.languageMenu(cx, current),
	}
}

func (a *application) languageMenu(cx *core.Scope, current func() string) core.Node {
	langs := locales.Catalog.Languages()
	items := make([]core.Node, 0, len(langs)+1)
	items = append(items, ui.MenuItem{
		TextFunc: func() string { return locales.LanguageSystem(cx) },
		Checked:  func() bool { a.trackState(); return a.config.Language == "" },
		OnSelect: func() { a.setLanguage("") },
	})
	for _, tag := range langs {
		t := tag
		items = append(items, ui.MenuItem{
			Text:     locales.In(t).LanguageName(),
			Checked:  func() bool { a.trackState(); return a.config.Language == t },
			OnSelect: func() { a.setLanguage(t) },
		})
	}
	return ui.Menu{
		LabelFunc: func() string { return locales.Language(cx) + ": " + current() },
		Placement: core.PlaceBottom,
		Align:     core.AlignEnd,
		Trigger: ui.Button{
			Style: core.Style{Height: core.Pt(30), CornerRadius: 15},
		},
		Face: core.View{
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          4,
				Height:       core.Pt(30),
				Padding:      core.Symmetric(0, 10),
				CornerRadius: 15,
				GroupStyle: &core.GroupStyle{
					Hover:  &core.Style{Background: rgba(255, 255, 255, 0.08)},
					Active: &core.Style{Background: rgba(255, 255, 255, 0.14)},
				},
			},
			Children: []core.Node{
				core.Text{
					ContentFunc: current,
					MaxLines:    1,
					Style:       core.Style{FontSize: 13, Color: inkMuted},
				},
				core.Icon{
					SVG:   lucide.ChevronsUpDown(),
					Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: inkMuted, FlexShrink: core.NoShrink},
				},
			},
		},
		Children: items,
	}
}

func (a *application) openAtLoginRow(cx *core.Scope) core.Node {
	detail := func() string {
		a.trackState()
		if a.loginFailed {
			return locales.OpenAtLoginError(cx)
		}
		return locales.OpenAtLoginHint(cx)
	}
	detailColor := func() core.Color {
		a.trackState()
		if a.loginFailed {
			return danger
		}
		return inkMuted
	}
	return ui.FormRow{
		Leading:      badge(cx, lucide.Power, ui.Fixed(green)),
		LeadingWidth: badgeSize,
		TitleFunc:    func() string { return locales.OpenAtLogin(cx) },
		MinHeight:    54,
		Below:        coloredDetail(detail, detailColor),
		Control: ui.Switch{
			Checked:   func() bool { a.trackState(); return a.atLogin },
			LabelFunc: func() string { return locales.OpenAtLogin(cx) },
			OnChange:  a.changeOpenAtLogin,
		},
	}
}

// changeOpenAtLogin asks the system to enable or disable Launch at Login, then
// re-queries LaunchAtLogin to verify whether the system accepted the change.
func (a *application) changeOpenAtLogin(on bool) {
	if a.setOpenAtLogin != nil {
		a.setOpenAtLogin(on)
	}
	if a.openAtLogin != nil {
		a.openAtLogin(func(actual bool) {
			a.atLogin = actual
			a.loginFailed = actual != on
			a.bumpState()
		})
		return
	}
	a.atLogin = on
	a.loginFailed = false
	a.bumpState()
}

func fieldRow(
	cx *core.Scope,
	icon func() *core.SVG,
	color core.Color,
	title func() string,
	value func() string,
	onChange func(string),
	placeholder string,
	password bool,
	submit func(),
) core.Node {
	return ui.FormRow{
		Leading:      badge(cx, icon, ui.Fixed(color)),
		LeadingWidth: badgeSize,
		TitleFunc:    title,
		TitleStyle:   core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: inkMuted},
		MinHeight:    58,
		Below: ui.Input{
			Value:       value,
			Placeholder: placeholder,
			Masked:      password,
			LabelFunc:   title,
			OnChange:    onChange,
			OnSubmit: func(string) {
				if submit != nil {
					submit()
				}
			},
			Style: core.Style{
				Width:  core.Pct(100),
				Margin: core.Edges{Top: 4},
			},
		},
	}
}

func badge(cx *core.Scope, icon func() *core.SVG, color func() core.Color) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:          core.Pt(badgeSize),
				Height:         core.Pt(badgeSize),
				CornerRadius:   badgeSize / 2,
				FlexShrink:     core.NoShrink,
				Background:     color(),
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
			}
		},
		Children: []core.Node{
			core.Show{
				When: func() bool { return icon == nil || icon() == nil },
				Then: func(*core.Scope) core.Node {
					return ui.Spinner{Size: 16}
				},
				Else: func(*core.Scope) core.Node {
					return core.Icon{
						SVGFunc: icon,
						StyleFunc: func() core.Style {
							c := color()
							glyph := ink
							if (c&0xff) == 0xff && luminance(c) > 0.4 {
								glyph = discInk
							}
							return core.Style{
								Width:  core.Pt(16),
								Height: core.Pt(16),
								Color:  glyph,
							}
						},
					}
				},
			},
		},
	}
}

func coloredDetail(text func() string, col func() core.Color) core.Node {
	return core.Show{
		When: func() bool { return text != nil && text() != "" },
		Then: func(*core.Scope) core.Node {
			return core.Text{
				ContentFunc: text,
				StyleFunc: func() core.Style {
					return core.Style{
						FontSize:   11.5,
						LineHeight: 15,
						Color:      col(),
					}
				},
			}
		},
	}
}
