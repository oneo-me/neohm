package main

import (
	"context"
	"errors"
	"log"
	"maps"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/oneo-dev/neohm/source/internal/ha"
	"github.com/oneo-dev/neohm/source/locales"
)

// How often Home Assistant is read while the panel shows. Nothing is read
// while it is closed.
const (
	pollOpen = 3 * time.Second
	// debounce is how long a slider or picker waits for more input before
	// Home Assistant hears it.
	debounce = 450 * time.Millisecond
	// settle is how long after a service call the panel trusts what it
	// shows over what Home Assistant reports.
	settle = 1500 * time.Millisecond
	// Home Assistant's registries change rarely: they are read again after
	// registryAge, or registryRetry after a failure.
	registryAge   = 5 * time.Minute
	registryRetry = time.Minute
)

// application keeps the state of the menu bar app. Everything except the
// fields under mu and the atomics is owned by the engine/UI goroutine.
type application struct {
	path   string
	config config
	// address and token are the values being edited in Settings.
	address, token string

	appCx    *core.Scope
	ready    bool
	quitting bool
	stopPoll chan struct{}
	stopOnce sync.Once

	tray   *desktop.Tray
	panel  *desktop.Window
	window *desktop.Window

	// Navigation state: Home by default; detail shows the climate page,
	// device shows another device's page by entity ID, settingsOpen covers any.
	detail, settingsOpen bool
	device               string

	// Home sections & registries.
	sections    []ha.Section
	home        []ha.Section
	listed      bool
	registry    *ha.Registry
	reorder     *reorder
	homeScrollY core.Points

	// Optimistic holds per entity ID.
	holds map[string]*hold

	// Climate state for the air conditioner opened last.
	climate     ha.Climate
	hasClimate  bool
	unit        string
	online      bool
	errorKey    string
	errorText   string
	connecting  bool
	connected   bool
	tempGen     int
	pending     int
	tempPending bool
	holdUntil   time.Time

	mu      sync.Mutex
	client  *ha.Client
	entity  string
	listing bool
	regFor  *ha.Client
	regNext time.Time

	edits     atomic.Int64
	panelOpen atomic.Bool
	kick      chan struct{}

	// Updater state & hooks.
	upd     updateState
	updates updates

	// Launch at login state read asynchronously when Settings opens.
	atLogin     bool
	loginFailed bool

	// Reactive signals initialized when mounted in a core.Scope.
	navRevSig   *core.Signal[uint64]
	homeRevSig  *core.Signal[uint64]
	stateRevSig *core.Signal[uint64]
	updRevSig   *core.Signal[uint64]
	dragSig     *core.Signal[homeDrag]
	addressSig  *core.Signal[string]
	tokenSig    *core.Signal[string]

	// Runtime hooks replaced in tests.
	post           func(func())
	setLocale      func(string)
	quit           func()
	openAtLogin    func(func(bool))
	setOpenAtLogin func(bool)
	openURL        func(string)
}

func newApplication(path string) *application {
	a := &application{
		path:     path,
		kick:     make(chan struct{}, 1),
		stopPoll: make(chan struct{}),
		unit:     "°C",
	}
	a.updates = a.nsgoUpdates()
	return a
}

// initScope binds reactive signals and default platform hooks to cx once.
func (a *application) initScope(cx *core.Scope) {
	if a.navRevSig != nil {
		return
	}
	a.appCx = cx
	a.navRevSig = core.NewSignal[uint64](cx, 0)
	a.homeRevSig = core.NewSignal[uint64](cx, 0)
	a.stateRevSig = core.NewSignal[uint64](cx, 0)
	a.updRevSig = core.NewSignal[uint64](cx, 0)
	a.dragSig = core.NewSignal(cx, homeDrag{})
	a.addressSig = core.NewSignal(cx, a.address)
	a.tokenSig = core.NewSignal(cx, a.token)

	if a.post == nil {
		a.post = cx.Post
	}
	if a.setLocale == nil {
		a.setLocale = cx.SetLocale
	}
	if a.quit == nil {
		a.quit = func() {
			a.quitting = true
			cx.Quit()
		}
	}
	if a.openAtLogin == nil {
		a.openAtLogin = func(done func(bool)) {
			desktop.LaunchAtLogin(cx, done)
		}
	}
	if a.setOpenAtLogin == nil {
		a.setOpenAtLogin = func(on bool) {
			desktop.SetLaunchAtLogin(cx, on)
		}
	}
	if a.openURL == nil {
		a.openURL = func(url string) {
			cx.OpenURL(url, nil)
		}
	}
}

func bumpSig(s *core.Signal[uint64]) {
	if s != nil {
		s.Set(s.GetUntracked() + 1)
	}
}

func (a *application) bumpNav()   { bumpSig(a.navRevSig) }
func (a *application) bumpHome()  { bumpSig(a.homeRevSig) }
func (a *application) bumpState() { bumpSig(a.stateRevSig) }
func (a *application) bumpUpd()   { bumpSig(a.updRevSig) }

func (a *application) redraw() {
	run := func() {
		a.bumpNav()
		a.bumpHome()
		a.bumpState()
		a.bumpUpd()
	}
	if a.appCx != nil {
		a.appCx.Batch(run)
		return
	}
	run()
}

func (a *application) trackNav() {
	if a.navRevSig != nil {
		_ = a.navRevSig.Get()
	}
}

func (a *application) trackHome() {
	if a.homeRevSig != nil {
		_ = a.homeRevSig.Get()
	}
}

func (a *application) trackState() {
	if a.stateRevSig != nil {
		_ = a.stateRevSig.Get()
	}
}

func (a *application) trackUpd() {
	if a.updRevSig != nil {
		_ = a.updRevSig.Get()
	}
}

func (a *application) report(key string, err error) {
	a.errorKey, a.errorText = key, err.Error()
	log.Printf("%s: %v", key, err)
	a.bumpState()
}

func (a *application) clearError() {
	a.errorKey, a.errorText = "", ""
	a.bumpState()
}

func (a *application) stopBackground() {
	a.stopOnce.Do(func() {
		close(a.stopPoll)
	})
}

func (a *application) configured() bool {
	return a.config.Address != "" && a.config.Token != ""
}

// connect points the poller at the saved address and token, and with list
// reads the devices at once to report the connection in Settings.
func (a *application) connect(list bool) {
	a.mu.Lock()
	if a.configured() {
		a.client = ha.NewClient(a.config.Address, a.config.Token)
	} else {
		a.client = nil
	}
	client := a.client
	a.mu.Unlock()
	// What the old connection read may not exist on this one.
	a.sections, a.home, a.listed, a.registry, a.holds, a.hasClimate, a.detail, a.device = nil, nil, false, nil, nil, false, false, ""
	a.follow()
	a.bumpHome()
	a.bumpNav()
	a.bumpState()
	if !list || client == nil {
		return
	}
	a.connecting, a.connected = true, false
	a.bumpState()
	edits := a.edits.Load()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		states, reg, err := a.readHome(ctx, client, true)
		a.post(func() {
			if !a.current(client) {
				return
			}
			a.connecting, a.connected = false, err == nil
			a.applyList(client, edits, states, reg, "", err)
		})
	}()
}

// follow points the poller at what the panel shows: every device while Home
// or a device's page is open, else the air conditioner opened last.
func (a *application) follow() {
	a.mu.Lock()
	a.entity = a.config.Entity
	a.listing = a.panelOpen.Load() && !a.detail
	a.mu.Unlock()
	a.wake()
}

func (a *application) current(client *ha.Client) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.client == client
}

// openClimate shows the controls of air conditioner d in place of Home.
func (a *application) openClimate(d ha.Climate) {
	if d.EntityID != a.config.Entity {
		a.sendTarget()
		a.config.Entity = d.EntityID
		a.save()
	}
	if !a.hasClimate || a.climate.EntityID != d.EntityID {
		a.climate, a.hasClimate = d, true
	}
	a.detail, a.device = true, ""
	a.follow()
	a.bumpNav()
	a.bumpState()
}

// openDevice shows the page of the device of entity id in place of Home.
func (a *application) openDevice(id string) {
	a.detail, a.device = false, id
	a.follow()
	a.bumpNav()
}

// closeDevice returns the panel to Home.
func (a *application) closeDevice() {
	a.detail, a.device = false, ""
	a.follow()
	a.bumpNav()
}

func (a *application) save() {
	if err := saveConfig(a.path, a.config); err != nil {
		a.report("saveError", err)
	} else if a.errorKey == "saveError" || a.errorKey == "loadError" {
		a.clearError()
	}
}

// setLanguage shows the app in the language of tag, one of the catalogs',
// or follows the system's with "".
func (a *application) setLanguage(tag string) {
	a.config.Language = tag
	a.save()
	if a.setLocale != nil {
		a.setLocale(tag)
	}
	a.bumpState()
}

// saveConnection applies the address and token edited in Settings.
func (a *application) saveConnection() {
	a.config.Address, a.config.Token = ha.NormalizeURL(a.address), a.token
	a.address = a.config.Address
	if a.addressSig != nil {
		a.addressSig.Set(a.address)
	}
	a.save()
	a.connect(true)
}

func (a *application) wake() {
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

// poll reads Home Assistant on a background goroutine and hands each result
// to the engine goroutine via post.
func (a *application) poll() {
	var unitFor *ha.Client
	for {
		a.mu.Lock()
		client, entity, listing := a.client, a.entity, a.listing
		a.mu.Unlock()
		open := a.panelOpen.Load()
		if client != nil && open && (listing || entity != "") {
			edits := a.edits.Load()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			var (
				states []ha.State
				reg    *ha.Registry
				s      ha.State
				err    error
			)
			if listing {
				states, reg, err = a.readHome(ctx, client, false)
			} else {
				s, err = client.State(ctx, entity)
			}
			unit := ""
			if err == nil && unitFor != client {
				if u, uerr := client.TemperatureUnit(ctx); uerr == nil && u != "" {
					unit, unitFor = u, client
				}
			}
			cancel()
			if listing {
				a.post(func() { a.applyList(client, edits, states, reg, unit, err) })
			} else {
				a.post(func() { a.applyState(client, edits, ha.ParseClimate(s), unit, err) })
			}
		}
		if !open {
			select {
			case <-a.stopPoll:
				return
			case <-a.kick:
			}
			continue
		}
		timer := time.NewTimer(pollOpen)
		select {
		case <-a.stopPoll:
			timer.Stop()
			return
		case <-a.kick:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (a *application) readHome(ctx context.Context, client *ha.Client, always bool) (states []ha.State, reg *ha.Registry, err error) {
	if states, err = client.States(ctx); err != nil {
		return nil, nil, err
	}
	a.mu.Lock()
	due := always || a.regFor != client || !time.Now().Before(a.regNext)
	if due {
		a.regFor, a.regNext = client, time.Now().Add(registryRetry)
	}
	a.mu.Unlock()
	if !due {
		return states, nil, nil
	}
	r, err := client.Registry(ctx)
	if err != nil {
		log.Printf("registry: %v", err)
		return states, nil, nil
	}
	a.mu.Lock()
	if a.regFor == client {
		a.regNext = time.Now().Add(registryAge)
	}
	a.mu.Unlock()
	return states, &r, nil
}

func (a *application) applyList(client *ha.Client, edits int64, states []ha.State, reg *ha.Registry, unit string, err error) {
	if !a.current(client) || !a.reached(unit, err) {
		return
	}
	if reg != nil {
		a.registry = reg
	}
	wasListed := a.listed
	prevDevice := a.device
	prevDetail := a.detail
	a.sections, a.listed = ha.Arrange(states, a.registry), true
	a.arrange()
	if _, _, ok := a.tileOf(a.device); !ok {
		a.device = ""
	}
	a.release(edits)
	if i := indexState(states, a.config.Entity); i >= 0 {
		a.update(edits, ha.ParseClimate(states[i]))
	} else if a.config.Entity != "" {
		a.config.Entity, a.hasClimate, a.detail = "", false, false
		a.save()
		a.follow()
	}
	run := func() {
		a.bumpHome()
		a.bumpState()
		if !wasListed || prevDevice != a.device || prevDetail != a.detail {
			a.bumpNav()
		}
	}
	if a.appCx != nil {
		a.appCx.Batch(run)
	} else {
		run()
	}
}

func indexState(states []ha.State, id string) int {
	for i, s := range states {
		if s.EntityID == id {
			return i
		}
	}
	return -1
}

func (a *application) applyState(client *ha.Client, edits int64, c ha.Climate, unit string, err error) {
	a.mu.Lock()
	current := a.client == client && (err != nil || a.entity == c.EntityID)
	a.mu.Unlock()
	if !current || !a.reached(unit, err) {
		return
	}
	a.update(edits, c)
	a.bumpState()
}

func (a *application) reached(unit string, err error) bool {
	if err != nil {
		a.online = false
		a.report("requestError", err)
		if errors.Is(err, ha.ErrUnauthorized) {
			a.errorKey = "unauthorized"
		}
		a.bumpState()
		return false
	}
	a.online = true
	if a.errorKey == "requestError" || a.errorKey == "unauthorized" {
		a.clearError()
	}
	if unit != "" {
		a.unit = unit
	}
	return true
}

func (a *application) update(edits int64, c ha.Climate) {
	if !a.hasClimate || a.edits.Load() == edits && a.pending == 0 && !a.tempPending && !time.Now().Before(a.holdUntil) {
		a.climate, a.hasClimate = c, true
	}
}

func (a *application) shown(d ha.Climate) ha.Climate {
	if a.hasClimate && a.climate.EntityID == d.EntityID {
		return a.climate
	}
	return d
}

func (a *application) call(service string, data map[string]any) {
	a.edits.Add(1)
	a.mu.Lock()
	client, entity := a.client, a.entity
	a.mu.Unlock()
	a.bumpState()
	if client == nil || entity == "" {
		return
	}
	a.pending++
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := client.Call(ctx, "climate", service, entity, data)
		a.post(func() {
			a.pending--
			a.edits.Add(1)
			if err != nil {
				a.report("requestError", err)
				if errors.Is(err, ha.ErrUnauthorized) {
					a.errorKey = "unauthorized"
				}
				a.holdUntil = time.Time{}
				a.wake()
			} else {
				a.holdUntil = time.Now().Add(settle)
				time.AfterFunc(settle, a.wake)
			}
			a.bumpState()
		})
	}()
}

// hold is what a device shows after an action, until a read that started
// once the action's calls returned and settled.
type hold struct {
	state    string
	attrs    map[string]any
	level    float64
	hasLevel bool
	pending  int
	waiting  bool
	gen      int
	edits    int64
	until    time.Time
}

func (a *application) tileOf(id string) (ha.Tile, string, bool) {
	if id == "" {
		return ha.Tile{}, "", false
	}
	for _, s := range a.sections {
		for _, t := range s.Tiles {
			if t.Entity.EntityID == id {
				return t, s.Area, true
			}
		}
	}
	return ha.Tile{}, "", false
}

func (a *application) tileCount() int {
	n := 0
	for _, s := range a.home {
		n += len(s.Tiles)
	}
	return n
}

func (a *application) held(s ha.State) ha.State {
	h := a.holds[s.EntityID]
	if h == nil {
		return s
	}
	if h.state != "" {
		s.State = h.state
	}
	if len(h.attrs) > 0 {
		attrs := maps.Clone(s.Attributes)
		if attrs == nil {
			attrs = map[string]any{}
		}
		maps.Copy(attrs, h.attrs)
		s.Attributes = attrs
	}
	return s
}

func (h *hold) show(act ha.Action) {
	if act.Next != "" {
		h.state = act.Next
	}
	if len(act.Shows) > 0 {
		if h.attrs == nil {
			h.attrs = map[string]any{}
		}
		maps.Copy(h.attrs, act.Shows)
	}
}

func (a *application) holdOf(id string) *hold {
	h := a.holds[id]
	if h == nil {
		h = &hold{}
		if a.holds == nil {
			a.holds = map[string]*hold{}
		}
		a.holds[id] = h
	}
	return h
}

func (a *application) level(s ha.State, l ha.Level) float64 {
	if h := a.holds[s.EntityID]; h != nil && h.hasLevel {
		return h.level
	}
	return l.Value
}

func (a *application) setLevel(s ha.State, l ha.Level, v float64) {
	h := a.holdOf(s.EntityID)
	h.level, h.hasLevel = v, true
	a.adjust(s, l.Set(v))
}

func (a *application) adjust(s ha.State, act ha.Action) {
	h := a.holdOf(s.EntityID)
	if !h.waiting {
		h.waiting = true
		h.pending++
	}
	h.show(act)
	h.gen++
	gen := h.gen
	a.edits.Add(1)
	a.bumpState()
	time.AfterFunc(debounce, func() {
		a.post(func() {
			if a.holds[s.EntityID] != h || h.gen != gen {
				return
			}
			h.waiting = false
			h.pending--
			a.perform(s, act)
		})
	})
}

func (a *application) toggle(s ha.State) {
	if s.Domain() == "climate" && a.hasClimate && a.climate.EntityID == s.EntityID {
		a.togglePower()
		return
	}
	if act, ok := s.Toggle(); ok {
		a.perform(s, act)
	}
}

func (a *application) perform(s ha.State, act ha.Action) {
	a.mu.Lock()
	client := a.client
	a.mu.Unlock()
	if client == nil {
		return
	}
	h := a.holds[s.EntityID]
	if act.Next != "" || len(act.Shows) > 0 {
		h = a.holdOf(s.EntityID)
		h.show(act)
	}
	if h != nil {
		h.pending++
	}
	a.edits.Add(1)
	a.bumpState()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := client.Call(ctx, s.Domain(), act.Service, s.EntityID, act.Data)
		a.post(func() {
			if !a.current(client) {
				return
			}
			if h != nil && a.holds[s.EntityID] == h {
				h.pending--
				h.edits, h.until = a.edits.Add(1), time.Now().Add(settle)
				if err != nil {
					delete(a.holds, s.EntityID)
				}
			}
			if err != nil {
				a.report("requestError", err)
				if errors.Is(err, ha.ErrUnauthorized) {
					a.errorKey = "unauthorized"
				}
				a.wake()
			} else {
				time.AfterFunc(settle, a.wake)
			}
			a.bumpState()
		})
	}()
}

func (a *application) release(edits int64) {
	now := time.Now()
	for id, h := range a.holds {
		if h.pending == 0 && edits >= h.edits && !now.Before(h.until) {
			delete(a.holds, id)
		}
	}
}

func (a *application) togglePower() {
	if a.climate.On() {
		a.climate.Mode = "off"
		a.call("turn_off", nil)
		return
	}
	mode := a.climate.OnMode()
	if mode == "" {
		return
	}
	a.climate.Mode = mode
	a.call("set_hvac_mode", map[string]any{"hvac_mode": mode})
}

func (a *application) setMode(mode string) {
	a.climate.Mode = mode
	a.call("set_hvac_mode", map[string]any{"hvac_mode": mode})
}

func (a *application) setFan(mode string) {
	a.climate.FanMode = mode
	a.call("set_fan_mode", map[string]any{"fan_mode": mode})
}

func (a *application) setSwing(mode string) {
	a.climate.SwingMode = mode
	a.call("set_swing_mode", map[string]any{"swing_mode": mode})
}

func (a *application) togglePreset(p string) {
	next := p
	if a.climate.Preset == p {
		next = a.climate.NeutralPreset()
	}
	if next == "" {
		return
	}
	a.climate.Preset = next
	a.call("set_preset_mode", map[string]any{"preset_mode": next})
}

func (a *application) setTarget(t float64) {
	a.climate.Target = a.climate.Clamp(t)
	a.climate.HasTarget = true
	a.edits.Add(1)
	a.tempGen++
	a.tempPending = true
	gen := a.tempGen
	a.bumpState()
	time.AfterFunc(debounce, func() {
		a.post(func() {
			if gen == a.tempGen {
				a.sendTarget()
			}
		})
	})
}

func (a *application) sendTarget() {
	if !a.tempPending {
		return
	}
	a.tempPending = false
	a.call("set_temperature", map[string]any{"temperature": a.climate.Target})
}

func formatTemp(t float64) string { return strconv.FormatFloat(t, 'f', -1, 64) }

func optionText(msgs locales.Messages, kind, value string) string {
	if value == "" {
		return "—"
	}
	var s string
	switch kind {
	case "mode":
		s = msgs.ClimateMode(value)
	case "fan":
		s = msgs.FanMode(value)
	case "swing":
		s = msgs.SwingMode(value)
	case "state":
		s = msgs.EntityState(value)
	case "water":
		s = msgs.WaterMode(value)
	}
	if s != "" {
		return s
	}
	return value
}

func (a *application) errorDisplay(msgs locales.Messages) string {
	switch a.errorKey {
	case "":
		return ""
	case "unauthorized":
		return msgs.Unauthorized()
	case "requestError":
		return msgs.RequestError() + " " + a.errorText
	case "saveError":
		return msgs.SaveError() + " " + a.errorText
	case "loadError":
		return msgs.LoadError() + " " + a.errorText
	case "trayError":
		return msgs.TrayError() + " " + a.errorText
	case "trayIconError":
		return msgs.TrayIconError() + " " + a.errorText
	}
	return a.errorKey + " " + a.errorText
}
