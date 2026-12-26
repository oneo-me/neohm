package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	desktoplocales "github.com/nsgo-dev/nsgo/desktop/locales"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-dev/neohm/source/locales"
)

// The panel's size in points.
const (
	panelWidth  core.Points = 388
	panelHeight core.Points = 572
)

func (a *application) start(app *core.Scope) {
	app.SetTheme(neohmTheme())
	a.initScope(app)
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)

	app.Cleanup(func() {
		a.stopBackground()
	})

	desktop.OnQuitRequest(app, func(q *desktop.QuitRequest) {
		a.quitting = true
	})

	desktop.OnReopen(app, func() {
		a.reopen()
	})

	app.OnNotificationPress(func(id string) {
		if id == updateNotification && a.ready {
			a.openSettings()
		}
	})

	a.panel = desktop.OpenPanel(app, desktop.PanelOptions{
		Width:       panelWidth,
		Height:      panelHeight,
		HideOnBlur:  true,
		Transparent: true,
	}, func(cx *core.Scope) core.Node {
		return a.panelView(cx, true)
	})

	a.tray = desktop.NewTray(app, desktop.TrayOptions{
		Icon:     trayIcon(),
		Template: runtime.GOOS == "darwin",
		Tooltip:  locales.AppName(app),
		Panel:    a.panel,
		Menu:     func() []desktop.MenuItem { return a.trayMenuItems(app) },
	})

	if a.tray == nil {
		key := "trayError"
		if runtime.GOOS != "darwin" {
			key = "trayIconError"
		}
		a.errorKey = key
	}

	// Track panel visibility to pause/resume polling and reset navigation on hide.
	var wasPanelVisible bool
	app.Effect(func() {
		vis := a.panel != nil && a.panel.Visible()
		winVis := a.window != nil && a.window.Visible()
		open := vis || winVis
		a.panelOpen.Store(open)
		if wasPanelVisible && !vis && !winVis {
			a.resetPanel()
		} else if open {
			a.follow()
		}
		wasPanelVisible = vis
	})

	// On Linux, if the tray icon becomes unavailable (e.g. GNOME without AppIndicator),
	// fall back to a regular window so the user can reach the app.
	if a.tray != nil && runtime.GOOS == "linux" {
		app.Effect(func() {
			if !a.tray.Visible() && !a.quitting {
				a.showWindow()
			}
		})
	}

	// Relabel application menu, tray tooltip, and window title reactively on locale changes.
	app.Effect(func() {
		_ = i18n.Language(app)
		a.relabel(app)
	})

	a.ready = true
	a.connect(false)
	go a.poll()
	a.startUpdateWatcher(app)

	switch {
	case !a.configured():
		a.openSettings()
	case a.tray == nil:
		a.showWindow()
	}
}

func (a *application) installMenus(app *core.Scope) {
	msgs := locales.For(app)
	appMenu := desktop.MenuItem{
		Label: msgs.AppName(),
		Items: []desktop.MenuItem{
			{
				Label:    msgs.Settings(),
				Shortcut: "mod+,",
				OnSelect: func() { a.openSettings() },
			},
			{Separator: true},
			{
				Label:    msgs.Quit(),
				Role:     desktop.MenuQuit,
				Shortcut: "mod+q",
				OnSelect: func() { a.quit() },
			},
		},
	}
	editMenu := desktop.MenuItem{
		Label: desktoplocales.Edit(app),
		Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo},
			{Role: desktop.MenuRedo},
			{Separator: true},
			{Role: desktop.MenuCut},
			{Role: desktop.MenuCopy},
			{Role: desktop.MenuPaste},
			{Role: desktop.MenuSelectAll},
		},
	}
	app.Run(func() {
		desktop.SetApplicationMenu(app, []desktop.MenuItem{appMenu, editMenu})
	})
}

func (a *application) trayMenuItems(app *core.Scope) []desktop.MenuItem {
	msgs := locales.For(app)
	quit := desktop.MenuItem{
		Label:    msgs.Quit(),
		Shortcut: "mod+q",
		OnSelect: func() { a.quit() },
	}
	if runtime.GOOS == "linux" {
		return []desktop.MenuItem{
			{
				Label:    msgs.OpenPanel(),
				OnSelect: func() { a.showPanel() },
			},
			{Separator: true},
			quit,
		}
	}
	return []desktop.MenuItem{quit}
}

func (a *application) relabel(app *core.Scope) {
	a.installMenus(app)
	title := locales.AppName(app)
	if a.tray != nil {
		a.tray.SetTooltip(title)
	}
	if a.window != nil && !a.window.Closed() {
		if sc := a.window.Scope(); sc != nil {
			desktop.SetTitle(sc, title)
		}
	}
}

func (a *application) reopen() {
	if !a.quitting {
		a.showPanel()
	}
}

func (a *application) hidePanel() {
	if a.panel != nil && !a.panel.Closed() {
		a.panel.Hide()
	}
}

func (a *application) showPanel() {
	if a.tray == nil || (runtime.GOOS == "linux" && !a.tray.Visible()) {
		a.showWindow()
		return
	}
	if a.panel != nil && !a.panel.Closed() {
		a.panel.Show()
		a.panel.Focus()
	}
}

// showWindow opens the panel's pages in a standard desktop window when there
// is no tray icon available. Closing it quits the app.
func (a *application) showWindow() {
	if a.appCx == nil {
		return
	}
	if a.window == nil || a.window.Closed() {
		a.appCx.Run(func() {
			w := desktop.OpenWindow(a.appCx, desktop.WindowOptions{
				Title:          locales.AppName(a.appCx),
				Key:            "main",
				Width:          panelWidth,
				Height:         panelHeight + ui.HeaderHeight,
				TitleBar:       desktop.TitleBarHidden,
				TitleBarHeight: ui.HeaderHeight,
				Constraints: desktop.WindowConstraints{
					MinWidth:  360,
					MinHeight: 480,
				},
			}, func(cx *core.Scope) core.Node {
				cx.SetTheme(neohmTheme())
				return ui.PlainShell{
					Leading: []core.Node{
						core.Text{
							ContentFunc: func() string { return locales.AppName(cx) },
							MaxLines:    1,
							Role:        core.RoleHeader,
							Style:       ui.TypeLabel.Merge(core.Style{FlexShrink: core.Shrink(1), Color: ink}),
						},
					},
					Content: []core.Node{a.panelView(cx, false)},
				}
			})
			if w == nil {
				return
			}
			a.window = w
			desktop.SetMainWindow(a.appCx, w)
			w.OnClose(a.appCx, func() {
				if a.window == w {
					a.window = nil
				}
				if !a.quitting {
					a.quit()
				}
			})
		})
	}
	if a.window != nil {
		a.window.Show()
		a.window.Focus()
		a.panelOpen.Store(true)
		a.follow()
	}
}

// resetPanel returns the closed panel to Home, or Settings until configured.
func (a *application) resetPanel() {
	a.detail, a.device, a.settingsOpen = false, "", !a.configured()
	a.homeScrollY = 0
	a.follow()
	a.bumpNav()
}

// openSettings shows Settings in the panel, opening the panel first when closed.
func (a *application) openSettings() {
	a.showSettings()
	a.showPanel()
}

// showSettings opens Settings over the current page and refreshes Launch at Login.
func (a *application) showSettings() {
	if !a.connecting {
		a.connected = false
	}
	a.loginFailed = false
	a.settingsOpen = true
	a.bumpNav()
	a.bumpState()
	if a.openAtLogin != nil {
		a.openAtLogin(func(on bool) {
			a.atLogin = on
			a.bumpState()
		})
	}
}

func (a *application) closeSettings() {
	a.settingsOpen = false
	a.bumpNav()
}

// back leaves Settings, else the open device/climate page, reporting whether
// either was closed.
func (a *application) back() bool {
	switch {
	case a.settingsOpen:
		a.closeSettings()
	case a.detail || a.device != "":
		a.closeDevice()
	default:
		return false
	}
	return true
}

// trayIcon draws a house holding four blocks, the tiles of the home page, as
// a template image: black on transparent, 18 points at 2x.
func trayIcon() []byte {
	const size = 36
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	inkCol := color.NRGBA{A: 255}
	if runtime.GOOS != "darwin" {
		inkCol = color.NRGBA{R: 77, G: 141, B: 255, A: 255}
	}
	const r = 2.5
	house := [][2]float64{{18, 4.5 + 1.25*r}, {30.5 - r, 14.5}, {30.5 - r, 30.5 - r}, {5.5 + r, 30.5 - r}, {5.5 + r, 14.5}}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			d := math.Abs(polygonDist(px, py, house)-r) - 1.5
			for _, b := range [][2]float64{{14.5, 16.5}, {21.5, 16.5}, {14.5, 23.5}, {21.5, 23.5}} {
				d = min(d, roundRectDist(px, py, b[0], b[1], 2.5, 2.5, 1.2))
			}
			if cov := max(0, min(1, 0.5-d)); cov > 0 {
				c := inkCol
				c.A = uint8(float64(inkCol.A) * cov)
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func roundRectDist(px, py, cx, cy, hw, hh, r float64) float64 {
	qx, qy := math.Abs(px-cx)-hw+r, math.Abs(py-cy)-hh+r
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
}

func polygonDist(px, py float64, v [][2]float64) float64 {
	d, inside := math.Inf(1), false
	for i, j := 0, len(v)-1; i < len(v); j, i = i, i+1 {
		ax, ay, bx, by := v[i][0], v[i][1], v[j][0], v[j][1]
		ex, ey, wx, wy := bx-ax, by-ay, px-ax, py-ay
		t := max(0, min(1, (wx*ex+wy*ey)/(ex*ex+ey*ey)))
		d = min(d, math.Hypot(wx-ex*t, wy-ey*t))
		if (ay > py) != (by > py) && px < ax+(py-ay)*ex/ey {
			inside = !inside
		}
	}
	if inside {
		return -d
	}
	return d
}
