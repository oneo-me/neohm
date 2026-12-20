package main

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Fixed dark-blue palette for the panel, matching a physical remote look.
var (
	panelTop    = rgb(31, 45, 80)
	panelBottom = rgb(9, 14, 30)
	panelCard   = rgb(18, 27, 54)
	ink         = rgb(236, 241, 250)
	inkMuted    = rgba(214, 224, 245, 0.62)
	accent      = rgb(80, 144, 255)
	tileFace    = rgba(255, 255, 255, 0.045)
	tileEdge    = rgba(255, 255, 255, 0.08)
	danger      = rgb(255, 99, 99)
	quietBadge  = rgba(255, 255, 255, 0.12)

	// Device glow colors while active; discInk draws glyphs on light discs.
	amber    = rgb(255, 190, 70)
	green    = rgb(95, 210, 140)
	cyan     = rgb(90, 205, 245)
	teal     = rgb(84, 214, 200)
	orange   = rgb(255, 150, 82)
	lavender = rgb(168, 140, 255)
	pink     = rgb(255, 120, 180)
	discInk  = rgb(14, 20, 38)
)

const (
	panelRadius core.Points = 26
	headerInset core.Points = 8
	headerBarH  core.Points = 48
	headerTotal core.Points = headerInset*2 + headerBarH // 64
	pageFade    core.Points = 24
	listGap     core.Points = 16
)

func rgb(r, g, b uint8) core.Color {
	return core.RGB(uint32(r)<<16 | uint32(g)<<8 | uint32(b))
}

func rgba(r, g, b uint8, a float32) core.Color {
	return core.RGBA(uint32(r)<<16|uint32(g)<<8|uint32(b), a)
}

func withAlpha(c core.Color, a float32) core.Color {
	return core.RGBA(uint32(c>>8), a)
}

func mixColor(a, b core.Color, t float32) core.Color {
	t = min(max(t, 0), 1)
	ar, ag, ab, aa := float32(a>>24&0xff), float32(a>>16&0xff), float32(a>>8&0xff), float32(a&0xff)
	br, bg, bb, ba := float32(b>>24&0xff), float32(b>>16&0xff), float32(b>>8&0xff), float32(b&0xff)
	r := uint32(math.Round(float64(ar + (br-ar)*t)))
	g := uint32(math.Round(float64(ag + (bg-ag)*t)))
	bl := uint32(math.Round(float64(ab + (bb-ab)*t)))
	al := uint32(math.Round(float64(aa + (ba-aa)*t)))
	return core.Color(r<<24 | g<<16 | bl<<8 | al)
}

// luminance is the WCAG relative luminance of c, from 0 to 1.
func luminance(c core.Color) float64 {
	r, g, b, _ := c.Components()
	linear := func(f float64) float64 {
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// neohmTheme returns NeoHM's fixed dark-blue theme for NSGo's ui components.
func neohmTheme() *core.Theme {
	t := core.DefaultTheme()
	p := t.Dark
	p.Background = panelTop
	p.Surface = panelCard
	p.SurfaceHover = rgba(255, 255, 255, 0.08)
	p.SurfacePressed = rgba(255, 255, 255, 0.14)
	p.Border = rgba(255, 255, 255, 0.12)
	p.Text = ink
	p.TextMuted = inkMuted
	p.Accent = accent
	p.AccentHover = mixColor(accent, ink, 0.12)
	p.AccentPressed = mixColor(accent, panelBottom, 0.15)
	p.AccentText = ink
	p.Danger = danger
	p.Warning = amber
	p.Success = green
	p.Selection = withAlpha(accent, 0.35)
	p.Focus = accent
	p.Scrollbar = rgba(214, 224, 245, 0.30)

	for name, c := range map[string]core.Color{
		"inset":       rgba(255, 255, 255, 0.06),
		"raised":      rgba(255, 255, 255, 0.10),
		"field":       rgba(255, 255, 255, 0.05),
		"fieldBorder": rgba(255, 255, 255, 0.12),
		"line":        rgba(255, 255, 255, 0.08),
		"faint":       rgba(214, 224, 245, 0.38),
		"accentFill":  accent,
		"light":       ink,
		"onLight":     discInk,
		"track":       rgba(255, 255, 255, 0.16),
		"knob":        rgba(255, 255, 255, 0.94),
		"code":        ink,
		"info":        cyan,
		"down":        danger,
	} {
		p.SetColor(name, c)
	}
	t.Dark = p
	t.Light = p
	return t
}

// glassStyle returns a translucent glass surface style using GlassClear with a
// backdrop blur fallback for platforms without native glass.
func glassStyle(tint core.Color, radius core.Points, interactive bool) core.Style {
	return core.Style{
		Background:       tint,
		CornerRadius:     radius,
		BorderWidth:      1,
		BorderColor:      rgba(255, 255, 255, 0.10),
		BackdropFilters:  []core.Filter{core.Blur(16)},
		GlassEffect:      core.GlassClear,
		GlassInteractive: interactive,
	}
}

// pageFrame builds a page whose floating header sits over content that reaches
// the top edge and blurs softly behind the header via EdgeEffects + EdgeBar.
func pageFrame(cx *core.Scope, radius func() core.Points, windowDrag bool, scrollRef *core.Ref, header core.Node, content core.Node) core.Node {
	drag := core.WindowDragInherit
	if windowDrag {
		drag = core.WindowDragOn
	}
	return core.View{
		StyleFunc: func() core.Style {
			r := core.Points(0)
			if radius != nil {
				r = radius()
			}
			return core.Style{
				FlexGrow:     1,
				Width:        core.Pct(100),
				Height:       core.Pct(100),
				CornerRadius: r,
				Overflow:     core.Hidden,
				Position:     core.Relative,
			}
		},
		Children: []core.Node{
			content,
			core.View{
				EdgeBar: core.EdgeBar{Scroll: scrollRef, Side: core.SideTop},
				Desktop: core.DesktopViewProps{WindowDrag: drag},
				Style: core.Style{
					Position:   core.Absolute,
					Top:        core.Pt(0),
					Left:       core.Pt(0),
					Right:      core.Pt(0),
					Height:     core.Pt(headerTotal),
					Padding:    core.Edges{Top: headerInset, Right: 14, Bottom: headerInset, Left: 14},
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        8,
				},
				Children: []core.Node{header},
			},
		},
	}
}

// scrollContent builds a full-height vertical scroll view with soft top edge
// blur under its floating header.
func scrollContent(scrollRef *core.Ref, initialOffset core.Point, onScroll func(core.ScrollEvent), side core.Points, children ...core.Node) core.Node {
	return core.Scroll{
		Ref:           scrollRef,
		ContentOffset: initialOffset,
		OnScroll:      onScroll,
		EdgeEffects:   core.EdgeEffects{Top: core.EdgeEffectSoft},
		Style: core.Style{
			FlexGrow: 1,
			Width:    core.Pct(100),
			Height:   core.Pct(100),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:   core.Pct(100),
					Padding: core.Edges{Top: headerTotal + listGap, Right: side, Bottom: 18, Left: side},
					Gap:     18,
				},
				Children: children,
			},
		},
	}
}
