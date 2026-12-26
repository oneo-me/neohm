package main

import (
	"log"
	"runtime"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
	"github.com/oneo-dev/neohm/source/locales"
)

type updatePhase int

const (
	updateIdle updatePhase = iota
	updateChecking
	updateCurrent
	updateAvailable
	updateInstalling
	updateFailed
	updateDisabled
)

const (
	autoCheckEvery     = 24 * time.Hour
	updateNotification = "update"
)

// updates abstracts nsgo/updater operations so tests can inject deterministic results.
type updates struct {
	find      func(cx *core.Scope, background bool, done func(updater.Update))
	download  func(cx *core.Scope, u updater.Update, done func(error))
	install   func(cx *core.Scope, done func(error))
	loadNotes func(cx *core.Scope, n updater.Notes, done func(string, error))
	status    func(cx *core.Scope) updater.State
	notify    func(cx *core.Scope, version string)
}

func (a *application) nsgoUpdates() updates {
	return updates{
		find:      updater.Find,
		download:  updater.Download,
		install:   updater.Install,
		loadNotes: updater.LoadNotes,
		status:    updater.Status,
		notify: func(cx *core.Scope, version string) {
			if cx == nil {
				return
			}
			msgs := locales.For(cx)
			n := core.Notification{
				ID:    updateNotification,
				Title: msgs.UpdateAvailable(version),
				Body:  msgs.UpdateNotificationBody(),
			}
			send := func() {
				if err := cx.ShowNotification(n, nil); err != nil {
					log.Printf("updateNotifyError: %v", err)
				}
			}
			cx.NotificationPermission(func(p core.NotificationPermission) {
				switch p {
				case core.NotificationsGranted:
					send()
				case core.NotificationsNotAsked:
					cx.RequestNotificationPermission(func(next core.NotificationPermission) {
						if next == core.NotificationsGranted {
							send()
						}
					})
				}
			})
		},
	}
}

type updateState struct {
	phase         updatePhase
	found         *updater.Update
	notes         string
	progress      float64
	installFailed bool
	checked       time.Time
	notified      string
}

func (u *updateState) usesPage() bool {
	if u.found == nil {
		return false
	}
	return u.found.Managed == updater.ManagedPage || (!u.found.Restart && u.found.Size <= 0)
}

func (a *application) startUpdateWatcher(app *core.Scope) {
	var stopInit, stopTick func() bool
	var schedule func()
	schedule = func() {
		stopTick = app.AfterFunc(30*time.Minute, func() {
			a.autoCheck()
			schedule()
		})
	}
	stopInit = app.AfterFunc(10*time.Second, func() {
		a.autoCheck()
		schedule()
	})
	app.Cleanup(func() {
		if stopInit != nil {
			stopInit()
		}
		if stopTick != nil {
			stopTick()
		}
	})
}

func (a *application) updatesGroup(cx *core.Scope) core.Node {
	currentVersion := func() string {
		if v := core.App().Version; v != "" {
			return v
		}
		return "0.0.0"
	}

	viewInfo := func() (icon func() *core.SVG, color core.Color, title, detail string, detailColor core.Color, act func()) {
		a.trackUpd()
		msgs := locales.For(cx)
		u := &a.upd
		icon = lucide.RefreshCw
		color = accent
		title = msgs.CheckForUpdates()
		detail = msgs.UpdateVersion(currentVersion())
		detailColor = inkMuted
		act = func() { a.checkForUpdates(false) }

		switch u.phase {
		case updateChecking:
			icon, color, title, act = nil, quietBadge, msgs.UpdateChecking(), nil
		case updateCurrent:
			icon, color, title = lucide.CircleCheck, green, msgs.UpdateCurrent()
		case updateDisabled:
			icon, color, title, detail, act = lucide.CircleAlert, quietBadge, msgs.UpdateDisabled(), updateDisabledBody(msgs), nil
		case updateFailed:
			icon, color, title, detail, detailColor = lucide.TriangleAlert, danger, msgs.UpdateCheckError(), msgs.UpdateRetry(), accent
			if u.installFailed {
				title, act = msgs.UpdateInstallError(), a.installUpdate
			}
		case updateAvailable:
			ver := ""
			if u.found != nil {
				ver = u.found.Version
			}
			icon = lucide.CircleArrowUp
			title = msgs.UpdateAvailable(ver)
			detailColor = accent
			if u.usesPage() {
				detail = msgs.UpdateDownload()
			} else {
				detail = msgs.UpdateInstall()
			}
			act = a.installUpdate
		case updateInstalling:
			ver := ""
			if u.found != nil {
				ver = u.found.Version
			}
			icon, title, detail, act = lucide.Download, msgs.UpdateInstalling(ver), msgs.UpdateRelaunch(), nil
		}
		return
	}

	progressVal := func() float64 {
		a.trackUpd()
		p := a.upd.progress
		if a.updates.status != nil {
			if st := a.updates.status(cx); st.Total > 0 {
				p = max(p, st.Fraction())
			}
		}
		return p
	}

	return ui.FormSection{
		TitleFunc:  func() string { return locales.Updates(cx) },
		FooterFunc: func() string { return locales.AutoCheckUpdatesHint(cx) },
		CardStyle:  settingsCardStyle(),
		Children: []core.Node{
			ui.FormRow{
				Leading: badge(
					cx,
					func() *core.SVG {
						ic, _, _, _, _, _ := viewInfo()
						if ic == nil {
							return nil
						}
						return ic()
					},
					func() core.Color { _, c, _, _, _, _ := viewInfo(); return c },
				),
				LeadingWidth: badgeSize,
				TitleFunc:    func() string { _, _, t, _, _, _ := viewInfo(); return t },
				MinHeight:    54,
				Below: core.View{
					Style: core.Style{Width: core.Pct(100), Gap: 8},
					Children: []core.Node{
						coloredDetail(
							func() string { _, _, _, d, _, _ := viewInfo(); return d },
							func() core.Color { _, _, _, _, dc, _ := viewInfo(); return dc },
						),
						core.Show{
							When: func() bool {
								a.trackUpd()
								return a.upd.phase == updateInstalling
							},
							Then: func(*core.Scope) core.Node {
								return ui.Progress{
									Value: func() float32 { return float32(progressVal() * 100) },
									Style: core.Style{Width: core.Pct(100), Margin: core.Edges{Top: 4}},
								}
							},
						},
					},
				},
				OnPress: func() {
					_, _, _, _, _, act := viewInfo()
					if act != nil {
						act()
					}
				},
			},
			core.Show{
				When: func() bool {
					a.trackUpd()
					return a.upd.phase == updateAvailable && a.upd.notes != ""
				},
				Then: func(*core.Scope) core.Node {
					return core.Scroll{
						Style: core.Style{
							Width:     core.Pct(100),
							MaxHeight: core.Pt(180),
						},
						Children: []core.Node{
							core.View{
								Style: core.Style{
									Width:   core.Pct(100),
									Padding: core.Edges{Top: 10, Right: 14, Bottom: 12, Left: 14},
								},
								Children: []core.Node{
									ui.TextView{
										MarkdownFunc: func() string {
											a.trackUpd()
											return a.upd.notes
										},
										OpenLinks: true,
										StyleOf: func(p textview.Part) core.Style {
											switch p {
											case textview.PartRoot:
												return core.Style{FontSize: 12, LineHeight: 17, Color: inkMuted, Gap: 6}
											case textview.PartHeading:
												return core.Style{FontSize: 13, Color: ink}
											case textview.PartStrong:
												return core.Style{Color: ink}
											}
											return core.Style{}
										},
									},
								},
							},
						},
					}
				},
			},
			ui.FormRow{
				Leading:      badge(cx, lucide.Clock, ui.Fixed(accent)),
				LeadingWidth: badgeSize,
				TitleFunc:    func() string { return locales.AutoCheckUpdates(cx) },
				MinHeight:    54,
				Control: ui.Switch{
					Checked:   func() bool { a.trackState(); return !a.config.ManualUpdates },
					LabelFunc: func() string { return locales.AutoCheckUpdates(cx) },
					OnChange:  func(on bool) { a.setAutoCheck(on) },
				},
			},
		},
	}
}

func updateDisabledBody(msgs locales.Messages) string {
	switch runtime.GOOS {
	case "windows":
		return msgs.UpdateDisabledBodyWindows()
	case "linux":
		return msgs.UpdateDisabledBodyLinux()
	}
	return msgs.UpdateDisabledBody()
}

func (a *application) autoCheck() {
	u := &a.upd
	if a.config.ManualUpdates || time.Since(u.checked) < autoCheckEvery {
		return
	}
	switch u.phase {
	case updateIdle, updateCurrent, updateDisabled:
		a.checkForUpdates(true)
	case updateFailed:
		if !u.installFailed {
			a.checkForUpdates(true)
		}
	}
}

func (a *application) setAutoCheck(on bool) {
	a.config.ManualUpdates = !on
	a.save()
	a.bumpState()
	if on {
		a.upd.checked = time.Time{}
		a.autoCheck()
	}
}

func (a *application) checkForUpdates(auto bool) {
	if a.updates.find == nil {
		return
	}
	u := &a.upd
	before := u.phase
	u.phase, u.found, u.notes, u.installFailed, u.checked = updateChecking, nil, "", false, time.Now().Round(0)
	a.bumpUpd()

	cx := a.appCx
	a.updates.find(cx, auto, func(res updater.Update) {
		switch {
		case res.Managed == updater.ManagedDevelopment || res.Managed == updater.ManagedChannel || res.Managed == updater.ManagedStore || res.Managed == updater.ManagedUnavailable:
			u.phase = updateDisabled
		case res.Err != nil:
			log.Printf("updateCheckError: %v", res.Err)
			u.phase = updateFailed
			if auto {
				u.phase = before
			}
		case !res.Found():
			u.phase = updateCurrent
		default:
			found := res
			u.phase = updateAvailable
			u.found = &found
			u.notes = found.Notes.Markdown
			if u.notes == "" && found.Notes.Size > 0 && a.updates.loadNotes != nil {
				ver := found.Version
				a.updates.loadNotes(cx, found.Notes, func(md string, err error) {
					if err != nil {
						log.Printf("updateNotesError: %v", err)
						return
					}
					if a.upd.found != nil && a.upd.found.Version == ver {
						a.upd.notes = md
						a.bumpUpd()
					}
				})
			}
			if auto && found.Version != "" && u.notified != found.Version {
				u.notified = found.Version
				if a.updates.notify != nil {
					a.updates.notify(cx, found.Version)
				}
			}
		}
		a.bumpUpd()
	})
}

func (a *application) installUpdate() {
	u := &a.upd
	if u.found == nil {
		return
	}
	found := *u.found
	if u.usesPage() {
		if found.Page != "" && a.openURL != nil {
			a.openURL(found.Page)
		}
		return
	}
	if a.updates.download == nil || a.updates.install == nil {
		return
	}
	cx := a.appCx
	u.phase, u.progress, u.installFailed = updateInstalling, 0, false
	a.bumpUpd()

	a.updates.download(cx, found, func(err error) {
		if err != nil {
			log.Printf("updateDownloadError: %v", err)
			u.phase, u.installFailed = updateFailed, true
			a.bumpUpd()
			return
		}
		u.progress = 1
		a.bumpUpd()
		a.updates.install(cx, func(err error) {
			if err != nil {
				log.Printf("updateInstallError: %v", err)
				u.phase, u.installFailed = updateFailed, true
				a.bumpUpd()
			}
		})
	})
}
