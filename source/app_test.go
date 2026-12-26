package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
	"github.com/oneo-dev/neohm/source/internal/ha"
	"github.com/oneo-dev/neohm/source/locales"
	"go.yaml.in/yaml/v3"
)

func TestMain(m *testing.M) {
	nsgotest.Main(m)
}

func parseStates(t *testing.T, list string) []ha.State {
	t.Helper()
	var states []ha.State
	if err := json.Unmarshal([]byte(list), &states); err != nil {
		t.Fatal(err)
	}
	return states
}

const demoStates = `[
	{"entity_id":"climate.bedroom","state":"cool","attributes":{
		"friendly_name":"Bedroom AC","hvac_modes":["off","cool","heat","dry","fan_only","auto"],
		"min_temp":16,"max_temp":30,"target_temp_step":1,"current_temperature":24,"temperature":16,
		"fan_modes":["auto","low","medium","high"],"fan_mode":"low",
		"swing_modes":["on","off"],"swing_mode":"on",
		"preset_modes":["none","eco","sleep"],"preset_mode":"none"}},
	{"entity_id":"climate.living_room","state":"off","attributes":{
		"friendly_name":"Living Room Cabinet AC","hvac_modes":["off","cool","heat"],
		"min_temp":16,"max_temp":30,"current_temperature":26.5,"temperature":24}},
	{"entity_id":"light.ceiling","state":"on","attributes":{"friendly_name":"Living Room Ceiling Light","brightness":204,"rgb_color":[255,180,107],"color_mode":"color_temp","color_temp_kelvin":2604,"min_color_temp_kelvin":2000,"max_color_temp_kelvin":6535,"supported_color_modes":["color_temp","hs"]}},
	{"entity_id":"cover.curtain","state":"open","attributes":{"friendly_name":"Living Room Curtain","device_class":"curtain","current_position":60,"supported_features":15}},
	{"entity_id":"media_player.tv","state":"playing","attributes":{"friendly_name":"Living Room TV","device_class":"tv","media_title":"Interstellar","supported_features":16817}},
	{"entity_id":"lock.front_door","state":"locked","attributes":{"friendly_name":"Front Door","supported_features":0}},
	{"entity_id":"light.lamp","state":"off","attributes":{"friendly_name":"Bedroom Lamp"}},
	{"entity_id":"switch.heater","state":"off","attributes":{"friendly_name":"Bedroom Heater","device_class":"outlet"}},
	{"entity_id":"sensor.thermo_temperature","state":"24.27","attributes":{"friendly_name":"Bedroom Thermometer Temperature","device_class":"temperature","unit_of_measurement":"°C"}},
	{"entity_id":"sensor.thermo_humidity","state":"45","attributes":{"friendly_name":"Bedroom Thermometer Humidity","device_class":"humidity","unit_of_measurement":"%"}},
	{"entity_id":"sensor.thermo_battery","state":"88","attributes":{"device_class":"battery","unit_of_measurement":"%"}},
	{"entity_id":"binary_sensor.window","state":"on","attributes":{"device_class":"window"}},
	{"entity_id":"vacuum.robot","state":"docked","attributes":{"friendly_name":"Robot Vacuum","supported_features":12316}},
	{"entity_id":"fan.bedroom","state":"on","attributes":{"friendly_name":"Bedroom Fan","percentage":40,"percentage_step":10,"supported_features":1}}
]`

func demoRegistry() *ha.Registry {
	return &ha.Registry{
		Entities: map[string]ha.RegistryEntry{
			"climate.bedroom": {Device: "ac"}, "light.lamp": {Device: "lamp"}, "switch.heater": {Device: "plug"},
			"sensor.thermo_temperature": {Device: "thermo", Precision: 1, HasPrecision: true},
			"sensor.thermo_humidity":    {Device: "thermo"}, "sensor.thermo_battery": {Device: "thermo", Hidden: true},
			"binary_sensor.window": {Device: "window"}, "vacuum.robot": {Device: "vacuum"}, "fan.bedroom": {Device: "fan"},
			"climate.living_room": {Area: "living_room"}, "light.ceiling": {Area: "living_room"},
			"cover.curtain": {Area: "living_room"}, "media_player.tv": {Area: "living_room"},
			"lock.front_door": {Area: "living_room"},
		},
		Devices: map[string]ha.Device{
			"ac": {Name: "Bedroom AC", Area: "bedroom"}, "lamp": {Name: "Bedroom Lamp", Area: "bedroom"},
			"plug": {Name: "Bedroom Plug", Area: "bedroom"}, "thermo": {Name: "Bedroom Thermometer", Area: "bedroom"},
			"window": {Name: "Bedroom Window", Area: "bedroom"}, "vacuum": {Name: "Robot Vacuum"}, "fan": {Name: "Bedroom Fan", Area: "bedroom"},
		},
		Areas: []ha.Area{{ID: "living_room", Name: "Living Room"}, {ID: "bedroom", Name: "Bedroom"}},
	}
}

func demoApp(t *testing.T) *application {
	states := parseStates(t, demoStates)
	a := newApplication(filepath.Join(t.TempDir(), "config.yaml"))
	a.post = func(fn func()) {}
	fakeLogin(a, nil)
	a.config = config{Address: "http://ha.test", Token: "token", Entity: "climate.bedroom"}
	a.address, a.token = a.config.Address, a.config.Token
	a.registry = demoRegistry()
	a.sections, a.listed = ha.Arrange(states, a.registry), true
	a.arrange()
	a.climate, a.hasClimate, a.online = ha.ParseClimate(states[0]), true, true
	return a
}

func fakeLogin(a *application, deny *bool) *bool {
	on := false
	a.openAtLogin = func(done func(bool)) { done(on) }
	a.setOpenAtLogin = func(v bool) {
		if deny != nil && *deny {
			return
		}
		on = v
	}
	return &on
}

func startPanel(t *testing.T, a *application, h core.Points, extra ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	opts := append([]nsgotest.Option{
		nsgotest.Size(panelWidth, h),
		nsgotest.Environment(core.Environment{
			OS:     core.OSMacOS,
			Idiom:  core.IdiomDesktop,
			Locale: "en",
		}),
	}, extra...)
	return nsgotest.Start(t, a.panelRoot, opts...)
}

func post(app *nsgotest.App, fn func()) {
	app.Post(fn)
	app.Settle()
}

func hasText(app *nsgotest.App, want string) bool {
	return slices.Contains(app.Texts(), want)
}

func serviceCalls(t *testing.T) (string, func() []string) {
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, r.URL.Path[len("/api/services/"):]+" "+body["entity_id"].(string))
		mu.Unlock()
		w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}
}

func returned(t *testing.T, app *nsgotest.App, posted chan func()) {
	t.Helper()
	select {
	case fn := <-posted:
		post(app, fn)
	case <-time.After(5 * time.Second):
		t.Fatal("no service call returned")
	}
}

func TestPanelControls(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	a.detail = true
	app := startPanel(t, a, panelHeight)

	for _, s := range []string{"Bedroom AC", en.Room(), "24°C", "16", en.Eco(), en.ClimateMode("cool"), en.FanMode("low"), en.SwingMode("on")} {
		if !hasText(app, s) {
			t.Fatalf("missing %q in %v", s, app.Texts())
		}
	}

	app.Press("label:" + en.Raise())
	if a.climate.Target != 17 {
		t.Fatalf("raise: %v", a.climate.Target)
	}

	app.Press("label:" + en.Eco())
	if a.climate.Preset != "eco" {
		t.Fatalf("eco: %q", a.climate.Preset)
	}
	post(app, func() { a.togglePreset("eco") })

	app.Press("label:" + en.Sleep() + ": " + en.Off())
	if a.climate.Preset != "sleep" {
		t.Fatalf("sleep: %q", a.climate.Preset)
	}
	post(app, func() { a.togglePreset("sleep") })
	if a.climate.Preset != "none" {
		t.Fatalf("sleep off: %q", a.climate.Preset)
	}

	app.Press("label:" + en.Power())
	if a.climate.Mode != "off" {
		t.Fatalf("power off: %q", a.climate.Mode)
	}
	app.Press("id:climate-unit-scene")
	if a.climate.Mode != "cool" {
		t.Fatalf("power on from unit scene: %q", a.climate.Mode)
	}

	app.Press("label:" + en.Mode() + ": " + en.ClimateMode("cool"))
	app.Key("escape")
	if !a.detail || app.Exists("label:"+en.ClimateMode("heat")) {
		t.Fatalf("escape from menu: detail=%v heatVisible=%v", a.detail, app.Exists("label:"+en.ClimateMode("heat")))
	}

	app.Press("label:" + en.Mode() + ": " + en.ClimateMode("cool"))
	app.Press("label:" + en.ClimateMode("heat"))
	if a.climate.Mode != "heat" {
		t.Fatalf("mode: %q", a.climate.Mode)
	}

	app.Press("label:" + en.Back())
	if a.detail || !hasText(app, en.AppName()) {
		t.Fatalf("back: detail=%v texts=%v", a.detail, app.Texts())
	}
}

// sceneFrames counts the frames that redraw canvas id during one second of a
// 120 Hz display.
func sceneFrames(app *nsgotest.App, id string) int {
	n := 0
	last := app.Find("id:" + id).Drawing
	for range 120 {
		app.Advance(time.Second / 120)
		if d := app.Find("id:" + id).Drawing; d != last {
			n, last = n+1, d
		}
	}
	return n
}

func TestSceneFrameRate(t *testing.T) {
	a := demoApp(t)
	a.detail = true
	app := startPanel(t, a, panelHeight, nsgotest.DisplayRate(120))
	if n := sceneFrames(app, "climate-unit-scene"); n < 55 || n > 61 {
		t.Errorf("running air conditioner drew %d frames in a second, want about 60", n)
	}
	post(app, func() { a.openDevice("media_player.tv") })
	if n := sceneFrames(app, "device-scene"); n < 55 || n > 61 {
		t.Errorf("playing TV drew %d frames in a second, want about 60", n)
	}
	post(app, func() { a.openDevice("lock.front_door") })
	if n := sceneFrames(app, "device-scene"); n != 0 {
		t.Errorf("lock drew %d frames in a second, want 0", n)
	}
}

// TestHiddenPanelStopsScenes hides the tray panel over a running air
// conditioner, whose scene must go with it.
func TestHiddenPanelStopsScenes(t *testing.T) {
	a := demoApp(t)
	climate := a.climate
	a.config = config{ManualUpdates: true} // not connected, so nothing is polled
	app := nsgotest.StartApp(t, func(cx *core.Scope) { a.start(cx) }, nsgotest.Environment(core.Environment{
		OS:     core.OSMacOS,
		Idiom:  core.IdiomDesktop,
		Locale: "en",
	}))
	post(app, func() {
		a.climate, a.hasClimate, a.detail, a.settingsOpen = climate, true, true, false
		a.showPanel()
		a.redraw()
	})
	panel := app.Surface("index:0")
	if !a.panelOpen.Load() || !panel.Exists("id:climate-unit-scene") {
		t.Fatalf("open=%v texts=%v", a.panelOpen.Load(), panel.Texts())
	}
	post(app, a.hidePanel)
	if a.panelOpen.Load() || panel.Exists("id:climate-unit-scene") {
		t.Fatalf("hidden panel kept its scene: open=%v texts=%v", a.panelOpen.Load(), panel.Texts())
	}
}

func TestHome(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	a.climate.Target = 21
	app := startPanel(t, a, 900)

	for _, s := range []string{
		en.AppName(), "Living Room", "Bedroom", en.OtherDevices(),
		"Cabinet AC", en.ClimateMode("off"), "AC", en.ClimateMode("cool") + " · 21°",
		"Ceiling Light", en.EntityState("on") + " · 80%", "Curtain", en.EntityState("open") + " · 60%",
		"TV", en.EntityState("playing") + " · Interstellar", "Front Door", en.EntityState("locked"),
		"Thermometer", "24.3 °C · 45%", "Window", "Heater", "Robot Vacuum", en.EntityState("docked"),
	} {
		if !hasText(app, s) {
			t.Fatalf("missing %q in %v", s, app.Texts())
		}
	}

	app.Press("label:" + en.DeviceDetails("Cabinet AC"))
	if !a.detail || a.climate.EntityID != "climate.living_room" || a.entity != "climate.living_room" {
		t.Fatalf("open: detail=%v entity=%q a.entity=%q", a.detail, a.climate.EntityID, a.entity)
	}
	if saved, err := loadConfig(a.path); err != nil || saved.Entity != "climate.living_room" {
		t.Fatalf("saved %+v %v", saved, err)
	}
	if !app.Exists("label:" + en.Power()) {
		t.Fatalf("detail power button missing: %v", app.Texts())
	}

	app.Key("escape")
	if a.detail || !hasText(app, "Ceiling Light") {
		t.Fatalf("escape: detail=%v texts=%v", a.detail, app.Texts())
	}
}

func TestHomeKeepsScroll(t *testing.T) {
	a := demoApp(t)
	app := startPanel(t, a, panelHeight)

	post(app, func() { a.homeScrollY = 120 })
	post(app, func() { a.openDevice("light.ceiling") })
	app.Key("escape")
	if a.device != "" || a.homeScrollY != 120 {
		t.Fatalf("back: device=%q scroll=%v want 120", a.device, a.homeScrollY)
	}
	post(app, func() { a.resetPanel() })
	if a.homeScrollY != 0 {
		t.Fatalf("reset scroll=%v", a.homeScrollY)
	}
}

func TestArrangeHome(t *testing.T) {
	a := demoApp(t)
	app := startPanel(t, a, 900)

	order := func() (areas, living []string) {
		for _, s := range a.home {
			areas = append(areas, s.ID)
		}
		idx := slices.IndexFunc(a.home, func(s ha.Section) bool { return s.ID == "living_room" })
		for _, tile := range a.home[idx].Tiles {
			living = append(living, tile.Entity.EntityID)
		}
		return areas, living
	}

	app.Press("label:Bedroom")
	if hasText(app, "Lamp") || !hasText(app, "Ceiling Light") {
		t.Fatalf("collapse: %v", app.Texts())
	}
	if saved, _ := loadConfig(a.path); !slices.Equal(saved.Collapsed, []string{"bedroom"}) {
		t.Fatalf("collapsed %q", saved.Collapsed)
	}
	app.Press("label:Bedroom")
	if !hasText(app, "Lamp") {
		t.Fatalf("expand: %v", app.Texts())
	}

	areas, living := order()
	// Drag tile then cancel with Escape: order must revert.
	f := app.Touch("text:Ceiling Light", core.Point{X: 10, Y: 10})
	tv := app.Find("text:TV")
	ce := app.Find("text:Ceiling Light")
	f.Move(core.Point{X: 20, Y: 20})
	f.Move(core.Point{X: tv.Frame.Origin.X - ce.Frame.Origin.X + 10, Y: tv.Frame.Origin.Y - ce.Frame.Origin.Y + 10})
	app.Key("escape")
	f.Lift()
	if a2, l2 := order(); !slices.Equal(a2, areas) || !slices.Equal(l2, living) {
		t.Fatalf("escape kept %q %q", a2, l2)
	}

	// Drag tile and drop on TV.
	en := locales.In("en")
	app.DragTo("label:"+en.QuickSwitch("Ceiling Light"), "label:"+en.QuickSwitch("TV"))
	want := []string{"climate.living_room", "cover.curtain", "media_player.tv", "light.ceiling", "lock.front_door"}
	if _, l := order(); !slices.Equal(l, want) {
		t.Fatalf("tiles after drag: %q want %q", l, want)
	}

	// Drag Bedroom heading above Living Room.
	app.DragTo("label:Bedroom", "label:Living Room")
	if a2, _ := order(); !slices.Equal(a2, []string{"bedroom", "living_room", ""}) {
		t.Fatalf("areas after drag: %q", a2)
	}
	saved, _ := loadConfig(a.path)
	if !slices.Equal(saved.AreaOrder, []string{"bedroom", "living_room", ""}) || !slices.Equal(saved.TileOrder["living_room"], want) {
		t.Fatalf("saved %q %v", saved.AreaOrder, saved.TileOrder)
	}

	// Fresh read keeps saved order.
	post(app, func() { a.applyList(nil, a.edits.Load(), parseStates(t, demoStates), nil, "", nil) })
	if a2, l := order(); !slices.Equal(a2, saved.AreaOrder) || !slices.Equal(l, want) {
		t.Fatalf("read: %q %q", a2, l)
	}
}

func TestPinTiles(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	app := startPanel(t, a, 900)

	pin := func(sel, item string) {
		t.Helper()
		app.RightClick(sel)
		app.Press("label:" + item)
	}
	pinned := func() []string {
		if len(a.home) == 0 || a.home[0].ID != pinnedID {
			return nil
		}
		return tileIDs(a.home[0].Tiles)
	}

	pin("label:"+en.QuickSwitch("Ceiling Light"), en.Pin())
	pin("label:"+en.QuickSwitch("Lamp"), en.Pin())
	if got := pinned(); !slices.Equal(got, []string{"light.ceiling", "light.lamp"}) {
		t.Fatalf("pinned %q", got)
	}
	if !hasText(app, en.Pinned()) || !hasText(app, "Living Room Ceiling Light") || len(a.home[1].Tiles) != 4 {
		t.Fatalf("pinned view: %v", app.Texts())
	}

	app.DragTo("text:Bedroom Lamp", "text:Living Room Ceiling Light")
	want := []string{"light.lamp", "light.ceiling"}
	if got := pinned(); !slices.Equal(got, want) {
		t.Fatalf("dragged pinned: %q want %q", got, want)
	}

	// Pinned group neither moves nor folds.
	app.DragTo("label:Living Room", "text:"+en.Pinned())
	app.DragTo("text:Bedroom Lamp", "label:Bedroom")
	if got := pinned(); !slices.Equal(got, want) || a.home[0].ID != pinnedID || a.home[1].ID != "living_room" || len(a.config.Collapsed) > 0 {
		t.Fatalf("pinned affected: %q home0=%q home1=%q collapsed=%q", got, a.home[0].ID, a.home[1].ID, a.config.Collapsed)
	}
	saved, _ := loadConfig(a.path)
	if !slices.Equal(saved.Pinned, want) {
		t.Fatalf("saved pinned %q", saved.Pinned)
	}

	post(app, func() { a.applyList(nil, a.edits.Load(), parseStates(t, demoStates), nil, "", nil) })
	if got := pinned(); !slices.Equal(got, want) {
		t.Fatalf("read pinned %q", got)
	}

	pin("label:"+en.QuickSwitch("Bedroom Lamp"), en.Unpin())
	if got := pinned(); !slices.Equal(got, []string{"light.ceiling"}) || !hasText(app, "Lamp") {
		t.Fatalf("unpinned lamp: %q %v", got, app.Texts())
	}
	pin("label:"+en.QuickSwitch("Living Room Ceiling Light"), en.Unpin())
	if a.home[0].ID == pinnedID || hasText(app, en.Pinned()) || len(a.home[0].Tiles) != 5 {
		t.Fatalf("unpinned all: %v", app.Texts())
	}
}

func TestTileActions(t *testing.T) {
	en := locales.In("en")
	url, calls := serviceCalls(t)
	a := demoApp(t)
	posted := make(chan func(), 8)
	a.post = func(fn func()) { posted <- fn }
	client := ha.NewClient(url, "token")
	a.client = client
	app := startPanel(t, a, 900)

	edits := a.edits.Load()
	app.Press("label:" + en.QuickSwitch("Ceiling Light"))
	if a.device != "" || !hasText(app, en.EntityState("off")) || hasText(app, en.EntityState("on")+" · 80%") {
		t.Fatalf("turn off: device=%q texts=%v", a.device, app.Texts())
	}
	returned(t, app, posted)

	states := parseStates(t, demoStates)
	post(app, func() { a.applyList(client, edits, states, nil, "", nil) })
	if hasText(app, en.EntityState("on")+" · 80%") {
		t.Fatal("a read from before the action undid it")
	}
	post(app, func() {
		a.holds["light.ceiling"].until = time.Time{}
		states[2].State = "off"
		a.applyList(client, a.edits.Load(), states, nil, "", nil)
	})
	if len(a.holds) != 0 {
		t.Fatalf("holds not cleared: %v", a.holds)
	}

	// Climate quick-switch.
	app.Press("label:" + en.QuickSwitch("AC"))
	if a.climate.Mode != "off" {
		t.Fatalf("opened last: %q", a.climate.Mode)
	}
	app.Press("label:" + en.QuickSwitch("Cabinet AC"))
	if !hasText(app, en.ClimateMode("cool")+" · 24°") {
		t.Fatalf("turn on cabinet ac: %v", app.Texts())
	}
	returned(t, app, posted)

	// Lock opens device page directly without quick-switch.
	if app.Exists("label:" + en.QuickSwitch("Front Door")) {
		t.Fatal("a lock should not quick-switch")
	}
	if app.Exists("label:" + en.DeviceDetails("Front Door")) {
		t.Fatal("a lock tile should not have details chevron")
	}
	app.Press("text:Front Door")
	if a.device != "lock.front_door" || !hasText(app, en.DeviceAction("lock")) {
		t.Fatalf("lock page: device=%q texts=%v", a.device, app.Texts())
	}
	app.Press("label:" + en.DeviceAction("unlock"))
	if !hasText(app, en.EntityState("unlocking")) {
		t.Fatalf("unlock: %v", app.Texts())
	}
	returned(t, app, posted)

	app.Key("escape")
	if a.device != "" {
		t.Fatalf("escape from lock: %q", a.device)
	}

	app.Press("text:Robot Vacuum")
	app.Press("label:" + en.DeviceAction("start"))
	returned(t, app, posted)

	want := []string{
		"light/turn_off light.ceiling",
		"climate/set_hvac_mode climate.living_room",
		"lock/unlock lock.front_door",
		"vacuum/start vacuum.robot",
	}
	if got := calls(); !slices.Equal(got, want) {
		t.Fatalf("calls %v want %v", got, want)
	}
}

func TestDevicePage(t *testing.T) {
	en := locales.In("en")
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		body["service"] = r.URL.Path[len("/api/services/"):]
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	a := demoApp(t)
	posted := make(chan func(), 8)
	a.post = func(fn func()) { posted <- fn }
	a.client = ha.NewClient(srv.URL, "token")
	a.panelOpen.Store(true)
	app := startPanel(t, a, 900)

	app.Press("label:" + en.DeviceDetails("Curtain"))
	for _, s := range []string{"Living Room", "60", en.DeviceAction("open"), en.DeviceAction("stop"), en.DeviceAction("close")} {
		if !hasText(app, s) {
			t.Fatalf("missing %q in %v", s, app.Texts())
		}
	}
	if !a.listing {
		t.Fatal("device page should keep listing")
	}

	app.Focus("label:" + en.LevelLabel("position"))
	app.Key("end")
	if !hasText(app, "100") {
		t.Fatalf("level 100 not shown: %v", app.Texts())
	}
	returned(t, app, posted) // debounce fires
	returned(t, app, posted) // HTTP call completes
	mu.Lock()
	if len(bodies) != 1 || bodies[0]["service"] != "cover/set_cover_position" || bodies[0]["position"] != 100.0 {
		t.Fatalf("calls %v", bodies)
	}
	mu.Unlock()

	post(app, func() { a.applyList(a.client, a.edits.Load(), parseStates(t, demoStates), nil, "", nil) })
	if !hasText(app, "100") {
		t.Fatalf("read undid held level: %v", app.Texts())
	}

	app.Key("escape")
	app.Press("text:Thermometer")
	for _, s := range []string{"Temperature", "24.3", "°C", "Humidity", "45%"} {
		if !hasText(app, s) {
			t.Fatalf("missing %q in %v", s, app.Texts())
		}
	}

	app.Key("escape")
	app.Press("label:" + en.DeviceDetails("Ceiling Light"))
	app.Focus("label:" + en.LevelLabel("brightness"))
	app.Key("home")
	if !hasText(app, en.EntityState("off")) {
		t.Fatalf("brightness 0: %v", app.Texts())
	}
	returned(t, app, posted)
	returned(t, app, posted)

	app.Press("label:" + en.QuickSwitch("Ceiling Light"))
	if !hasText(app, en.EntityState("on")) {
		t.Fatalf("power on: %v", app.Texts())
	}
	returned(t, app, posted)

	app.Press("id:device-scene-box")
	if !hasText(app, en.EntityState("off")) {
		t.Fatalf("scene press off: %v", app.Texts())
	}
	returned(t, app, posted)

	app.Key("escape")
	app.Press("label:" + en.DeviceDetails("Curtain"))
	app.Press("label:" + en.QuickSwitch("Curtain"))
	returned(t, app, posted)

	mu.Lock()
	var services []string
	for _, b := range bodies[1:] {
		services = append(services, b["service"].(string))
	}
	mu.Unlock()
	if want := []string{"light/turn_off", "light/turn_on", "light/turn_off", "cover/close_cover"}; !slices.Equal(services, want) {
		t.Fatalf("services %v want %v", services, want)
	}

	app.Key("escape")
	app.Press("text:Thermometer")
	post(app, func() { a.applyList(a.client, a.edits.Load(), parseStates(t, demoStates)[:8], nil, "", nil) })
	if a.device != "" {
		t.Fatalf("gone device did not close: %q", a.device)
	}
}

func TestQuickSettings(t *testing.T) {
	en := locales.In("en")
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		body["service"] = r.URL.Path[len("/api/services/"):]
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	a := demoApp(t)
	posted := make(chan func(), 8)
	a.post = func(fn func()) { posted <- fn }
	a.client = ha.NewClient(srv.URL, "token")
	a.panelOpen.Store(true)
	app := startPanel(t, a, 900)

	sent := func() map[string]any {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if len(bodies) != 1 {
			t.Fatalf("calls %v", bodies)
		}
		b := bodies[0]
		bodies = nil
		return b
	}

	app.Press("label:" + en.DeviceDetails("Curtain"))
	app.Press("label:" + en.LevelLabel("position") + ": 25%")
	if !hasText(app, "25") {
		t.Fatalf("position 25 not shown: %v", app.Texts())
	}
	returned(t, app, posted)
	returned(t, app, posted)
	if body := sent(); body["service"] != "cover/set_cover_position" || body["position"] != 25.0 {
		t.Fatalf("stop sent %v", body)
	}

	app.Key("escape")
	app.Press("label:" + en.DeviceDetails("Ceiling Light"))
	for _, lbl := range []string{"2600 K", en.ColorName("red"), en.ChooseColor()} {
		if !app.Exists("label:" + lbl) {
			t.Fatalf("missing swatch %q", lbl)
		}
	}
	app.Press("label:" + en.ColorName("blue"))
	tile, _, _ := a.tileOf("light.ceiling")
	if shining, ok := a.held(tile.Entity).Shining(); !ok || !shining.Near(ha.Hues[4]) {
		t.Fatalf("color not shown: %+v", shining)
	}
	returned(t, app, posted)
	if body := sent(); body["service"] != "light/turn_on" || !slices.Equal(body["hs_color"].([]any), []any{215.0, 80.0}) {
		t.Fatalf("color sent %v", body)
	}

	app.Press("label:" + en.ChooseColor())
	if !hasText(app, en.ColorTemperature()) {
		t.Fatalf("picker not open: %v", app.Texts())
	}
	dlg := app.Find("role:dialog")
	if dlg.Frame.Origin.X < 0 || dlg.Frame.Origin.X+dlg.Frame.Size.Width > panelWidth {
		t.Fatalf("color picker popover misaligned: frame=%+v panelWidth=%v", dlg.Frame, panelWidth)
	}
	app.Focus("label:" + en.ColorTemperature())
	app.Key("home")
	returned(t, app, posted)
	returned(t, app, posted)
	if body := sent(); body["color_temp_kelvin"] != 2000.0 {
		t.Fatalf("white sent %v", body)
	}
	app.Key("escape")
	if a.device != "light.ceiling" || hasText(app, en.ColorTemperature()) {
		t.Fatalf("escape from color picker: device=%q texts=%v", a.device, app.Texts())
	}
}

func TestListRead(t *testing.T) {
	a := demoApp(t)
	client := ha.NewClient("http://ha.test", "token")
	a.client, a.detail = client, true
	a.panelOpen.Store(true)
	read := parseStates(t, demoStates)
	edits := a.edits.Load()
	a.climate.Target = 20
	a.edits.Add(1)
	a.applyList(client, edits, read, nil, "", nil)
	cl := ha.ParseClimate(read[0])
	if a.climate.Target != 20 || a.shown(cl).Target != 20 || a.tileCount() != 12 {
		t.Fatalf("stale read replaced local change: %v, %d tiles", a.climate.Target, a.tileCount())
	}
	a.applyList(client, a.edits.Load(), read[1:], nil, "", nil)
	if a.hasClimate || a.detail || a.tileCount() != 11 || !a.listing || a.config.Entity != "" || a.entity != "" {
		t.Fatalf("gone device: %v %v %v %q", a.hasClimate, a.detail, a.listing, a.config.Entity)
	}
	if saved, err := loadConfig(a.path); err != nil || saved.Entity != "" {
		t.Fatalf("saved %+v %v", saved, err)
	}
	a.applyList(ha.NewClient("http://ha.test", "old"), a.edits.Load(), read, nil, "", nil)
	if a.tileCount() != 11 {
		t.Fatal("read of another connection shown")
	}
	if a.registry == nil || len(a.home) != 3 || a.home[0].Area != "Living Room" {
		t.Fatalf("sections %+v", a.home)
	}
}

func TestOpenDeviceSendsWaitingTarget(t *testing.T) {
	var mu sync.Mutex
	var calls []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, body)
		mu.Unlock()
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	a := demoApp(t)
	posted := make(chan func(), 4)
	a.post = func(fn func()) { posted <- fn }
	a.client, a.entity, a.detail = ha.NewClient(srv.URL, "token"), "climate.bedroom", true
	a.setTarget(22)
	a.openClimate(ha.ParseClimate(parseStates(t, demoStates)[1]))
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no service call returned")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 || calls[0]["entity_id"] != "climate.bedroom" || calls[0]["temperature"] != 22.0 {
		t.Fatalf("calls %v", calls)
	}
	if a.tempPending || a.pending != 0 || a.climate.EntityID != "climate.living_room" {
		t.Fatalf("after: %v %v %q", a.tempPending, a.pending, a.climate.EntityID)
	}
}

func TestStaleReadIgnored(t *testing.T) {
	a := demoApp(t)
	client := ha.NewClient("http://ha.test", "token")
	a.client, a.entity = client, "climate.bedroom"
	edits := a.edits.Load()
	old := a.climate
	a.climate.Target = 20
	a.edits.Add(1)
	a.applyState(client, edits, old, "", nil)
	if a.climate.Target != 20 {
		t.Fatal("stale read replaced a local change")
	}
	a.applyState(client, a.edits.Load(), old, "", nil)
	if a.climate.Target != 16 {
		t.Fatal("fresh read ignored")
	}
}

func TestTileName(t *testing.T) {
	for _, tc := range []struct{ name, area, want string }{
		{"Bedroom Lamp", "Bedroom", "Lamp"},
		{"bedroom lamp", "Bedroom", "lamp"},
		{"卧室空调", "卧室", "空调"},
		{"Bedroom", "Bedroom", "Bedroom"},
		{"Bedroom - ", "Bedroom", "Bedroom - "},
		{"Lamp", "Bedroom", "Lamp"},
		{"Lamp", "", "Lamp"},
	} {
		if got := tileName(tc.name, tc.area); got != tc.want {
			t.Errorf("%q in %q: %q", tc.name, tc.area, got)
		}
	}
}

func TestSetupView(t *testing.T) {
	en := locales.In("en")
	a := newApplication(filepath.Join(t.TempDir(), "config.yaml"))
	a.post = func(func()) {}
	fakeLogin(a, nil)
	app := startPanel(t, a, panelHeight)

	if !hasText(app, en.SetupTitle()) {
		t.Fatal(app.Texts())
	}
	app.Press("label:" + en.Settings())
	if !a.settingsOpen || !hasText(app, en.Address()) {
		t.Fatal(app.Texts())
	}

	post(app, func() {
		a.settingsOpen = false
		a.resetPanel()
	})
	if !a.settingsOpen {
		t.Fatal("reset to home before setup")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) }))
	defer srv.Close()

	app.Type("label:"+en.Address(), srv.URL)
	app.Type("label:"+en.Token(), "secret")
	app.Press("label:" + en.Connect())

	if saved, err := loadConfig(a.path); err != nil || saved.Address != srv.URL || saved.Token != "secret" || !a.configured() {
		t.Fatalf("saved %+v %v", saved, err)
	}
}

func TestSettingsPage(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	denyLogin := false
	loginOn := fakeLogin(a, &denyLogin)
	var shown []string
	a.setLocale = func(tag string) { shown = append(shown, tag) }
	app := startPanel(t, a, 900)

	app.Press("label:" + en.SettingsTitle())
	for _, s := range []string{en.Connection(), en.Address(), en.Token(), en.Connect()} {
		if !hasText(app, s) {
			t.Fatalf("missing %q in %v", s, app.Texts())
		}
	}

	// Language switch via ui.Menu.
	app.Press("label:" + en.Language() + ": " + en.LanguageSystem())
	app.Press("label:日本語")
	if saved, err := loadConfig(a.path); err != nil || a.config.Language != "ja" || saved.Language != "ja" || !slices.Equal(shown, []string{"ja"}) {
		t.Fatalf("language %q saved=%+v err=%v shown=%v", a.config.Language, saved, err, shown)
	}

	// Launch at login toggle + verification failure fallback.
	app.Press("label:" + en.OpenAtLogin())
	if !*loginOn || !a.atLogin || a.loginFailed {
		t.Fatalf("enable login: on=%v atLogin=%v failed=%v", *loginOn, a.atLogin, a.loginFailed)
	}
	denyLogin = true
	app.Press("label:" + en.OpenAtLogin())
	if !a.atLogin || !a.loginFailed || !hasText(app, en.OpenAtLoginError()) {
		t.Fatalf("denied login: atLogin=%v failed=%v texts=%v", a.atLogin, a.loginFailed, app.Texts())
	}

	// Reopening Settings clears the error.
	post(app, func() { a.showSettings() })
	if hasText(app, en.OpenAtLoginError()) {
		t.Fatal("login error outlived Settings reopen")
	}

	app.Press("label:" + en.CloseSettings())
	if a.settingsOpen || !hasText(app, "Cabinet AC") {
		t.Fatal(app.Texts())
	}

	post(app, func() {
		a.detail = true
		a.showSettings()
	})
	app.Key("escape")
	if a.settingsOpen || !app.Exists("label:"+en.Power()) {
		t.Fatalf("escape back to climate: settings=%v texts=%v", a.settingsOpen, app.Texts())
	}
	post(app, func() { a.resetPanel() })
	if a.settingsOpen || a.detail {
		t.Fatal("resetPanel did not return to Home")
	}
}

func TestQuitShortcut(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	quits := 0
	a.quit = func() { quits++ }
	app := startPanel(t, a, 1200)

	app.Key("mod+q")
	post(app, func() { a.showSettings() })
	app.Focus("label:" + en.Address())
	app.Key("mod+q")
	app.Press("label:" + en.Quit())
	if quits != 3 {
		t.Fatalf("quit %d times, want 3", quits)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x", "config.yaml")
	want := config{
		Address: "http://ha.local:8123", Token: "secret", Entity: "climate.a", Language: "zh-Hant",
		ManualUpdates: true,
		AreaOrder:     []string{"bedroom", ""}, TileOrder: map[string][]string{"bedroom": {"light.lamp"}},
		Collapsed: []string{""}, Pinned: []string{"light.ceiling"},
	}
	if err := saveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		t.Fatalf("saved config is JSON, want YAML:\n%s", raw)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(raw, &parsed); err != nil || parsed["address"] != want.Address {
		t.Fatalf("invalid YAML (%v): %v\n%s", err, parsed, raw)
	}
	if got, err := loadConfig(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	if err := saveConfig(path, config{Language: "fr"}); err != nil {
		t.Fatal(err)
	}
	if got, err := loadConfig(path); err != nil || got.Language != "" {
		t.Fatalf("%+v %v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 && runtime.GOOS != "windows" {
		t.Fatalf("mode %v", perm)
	}
}

func yamlKeys(t *testing.T, path string) map[string]bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	keys := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		raw := sc.Text()
		if raw == "" || raw[0] == ' ' || raw[0] == '\t' || raw[0] == '#' {
			continue
		}
		if k, _, ok := strings.Cut(raw, ":"); ok {
			k = strings.TrimSpace(k)
			if k != "" && !strings.Contains(k, "/") {
				keys[k] = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestLanguages(t *testing.T) {
	for system, want := range map[string]string{
		"en-US": "en", "zh-CN": "zh-Hans", "zh-SG": "zh-Hans", "zh-TW": "zh-Hant", "zh-HK": "zh-Hant",
		"ja-JP": "ja", "ko-KR": "ko",
	} {
		if got := locales.Catalog.Match(system); got != want {
			t.Errorf("%s reads %q, not %q", system, got, want)
		}
	}
	for _, tag := range locales.Catalog.Languages() {
		if name := locales.In(tag).LanguageName(); name == "" || name == tag {
			t.Errorf("%s missing languageName: %q", tag, name)
		}
	}
	localesDir := "locales"
	if _, err := os.Stat(filepath.Join(localesDir, locales.Source+".yaml")); os.IsNotExist(err) {
		return
	}
	source := yamlKeys(t, filepath.Join(localesDir, locales.Source+".yaml"))
	for _, tag := range locales.Catalog.Languages() {
		m := yamlKeys(t, filepath.Join(localesDir, tag+".yaml"))
		for key := range source {
			if !m[key] {
				t.Errorf("%s lacks %s", tag, key)
			}
		}
	}
}

func TestTrayIcon(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(trayIcon()))
	if err != nil || img.Bounds().Dx() != 36 || img.Bounds().Dy() != 36 {
		t.Fatal(err)
	}
	for y := range 36 {
		for x := range 18 {
			r, g, b, a := img.At(x, y).RGBA()
			if _, _, _, mirror := img.At(35-x, y).RGBA(); a != mirror {
				t.Fatalf("not symmetric at %d,%d", x, y)
			}
			if runtime.GOOS == "darwin" && r|g|b != 0 {
				t.Fatalf("not black at %d,%d", x, y)
			}
		}
	}
}

func fakeUpdates(findRes updater.Update, dlErr, instErr error, installed *int, notified *[]string) updates {
	return updates{
		find: func(_ *core.Scope, _ bool, done func(updater.Update)) {
			done(findRes)
		},
		download: func(_ *core.Scope, _ updater.Update, done func(error)) {
			done(dlErr)
		},
		install: func(_ *core.Scope, done func(error)) {
			if instErr == nil {
				*installed++
			}
			done(instErr)
		},
		loadNotes: func(_ *core.Scope, n updater.Notes, done func(string, error)) {
			done(n.Markdown, nil)
		},
		status: func(*core.Scope) updater.State { return updater.State{} },
		notify: func(_ *core.Scope, version string) {
			*notified = append(*notified, version)
		},
	}
}

func TestUpdates(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	installed, notified := 0, []string(nil)
	var openedURL string
	a.openURL = func(u string) { openedURL = u }
	a.updates = fakeUpdates(updater.Update{Managed: updater.ManagedSelf}, nil, nil, &installed, &notified)
	a.settingsOpen = true
	app := startPanel(t, a, 1200)

	app.Press("label:" + en.CheckForUpdates())
	if !hasText(app, en.UpdateCurrent()) {
		t.Fatalf("up to date: %v", app.Texts())
	}

	// Development build cannot update itself.
	a.updates = fakeUpdates(updater.Update{Managed: updater.ManagedDevelopment}, nil, nil, &installed, &notified)
	post(app, func() { a.checkForUpdates(false) })
	if !hasText(app, en.UpdateDisabled()) {
		t.Fatalf("disabled: %v", app.Texts())
	}

	// Available update with Markdown notes and self-install.
	avail := updater.Update{
		Managed: updater.ManagedSelf,
		Size:    1024,
		Release: updater.Release{
			Version: "9.0.0",
			Notes:   updater.Notes{Markdown: "- Something new."},
		},
	}
	a.updates = fakeUpdates(avail, nil, nil, &installed, &notified)
	post(app, func() { a.checkForUpdates(false) })
	if !hasText(app, en.UpdateAvailable("9.0.0")) || !hasText(app, "Something new.") || notified != nil {
		t.Fatalf("available: texts=%v notified=%v", app.Texts(), notified)
	}

	app.Press("label:" + en.UpdateAvailable("9.0.0"))
	if installed != 1 {
		t.Fatalf("installed=%d want 1", installed)
	}

	// Failed install allows Retry.
	a.updates = fakeUpdates(avail, nil, errors.New("offline"), &installed, &notified)
	post(app, func() {
		a.upd.phase = updateAvailable
		a.upd.found = &avail
		a.bumpUpd()
	})
	app.Press("label:" + en.UpdateAvailable("9.0.0"))
	if !hasText(app, en.UpdateInstallError()) || installed != 1 {
		t.Fatalf("failed install: texts=%v installed=%d", app.Texts(), installed)
	}

	// ManagedPage opens the download page URL instead of self-installing.
	pageUpdate := updater.Update{
		Managed: updater.ManagedPage,
		Release: updater.Release{
			Version: "9.1.0",
			Page:    "https://github.com/oneo-dev/neohm/releases/tag/v9.1.0",
		},
	}
	a.updates = fakeUpdates(pageUpdate, nil, nil, &installed, &notified)
	post(app, func() { a.checkForUpdates(false) })
	if !hasText(app, en.UpdateDownload()) {
		t.Fatalf("managed page text missing: %v", app.Texts())
	}
	app.Press("label:" + en.UpdateAvailable("9.1.0"))
	if openedURL != pageUpdate.Page {
		t.Fatalf("openedURL=%q want %q", openedURL, pageUpdate.Page)
	}
}

func TestAutoCheck(t *testing.T) {
	en := locales.In("en")
	a := demoApp(t)
	installed, notified := 0, []string(nil)
	a.updates = fakeUpdates(updater.Update{Managed: updater.ManagedSelf, Err: errors.New("offline")}, nil, nil, &installed, &notified)
	app := startPanel(t, a, 1200)

	// Quiet failure leaves phase idle.
	post(app, func() { a.autoCheck() })
	if a.upd.phase != updateIdle {
		t.Fatalf("failed autoCheck phase=%d", a.upd.phase)
	}

	// Within 24h interval does not re-check.
	avail := updater.Update{
		Managed: updater.ManagedSelf,
		Size:    1024,
		Release: updater.Release{Version: "9.0.0"},
	}
	a.updates = fakeUpdates(avail, nil, nil, &installed, &notified)
	post(app, func() { a.autoCheck() })
	if a.upd.phase != updateIdle {
		t.Fatal("checked again within a day")
	}

	// After 24h interval notifies once and marks Settings button.
	post(app, func() {
		a.upd.checked = time.Now().Add(-autoCheckEvery)
		a.autoCheck()
	})
	if a.upd.phase != updateAvailable || !slices.Equal(notified, []string{"9.0.0"}) || !app.Exists("label:"+en.SettingsUpdate()) {
		t.Fatalf("autoCheck available: phase=%d notified=%v", a.upd.phase, notified)
	}

	// Same version is not notified a second time.
	post(app, func() {
		a.upd.phase = updateCurrent
		a.upd.checked = time.Time{}
		a.autoCheck()
	})
	if len(notified) != 1 {
		t.Fatalf("notified twice: %v", notified)
	}

	// Toggle Auto-check off and on in Settings.
	post(app, func() {
		a.settingsOpen = true
		a.upd.phase = updateCurrent
		a.bumpNav()
		a.bumpUpd()
	})
	app.Press("label:" + en.AutoCheckUpdates())
	if !a.config.ManualUpdates || a.upd.phase != updateCurrent {
		t.Fatalf("auto check off: manual=%v phase=%d", a.config.ManualUpdates, a.upd.phase)
	}
	if c, err := loadConfig(a.path); err != nil || !c.ManualUpdates {
		t.Fatalf("manualUpdates not saved: %+v %v", c, err)
	}

	// Turning it back on checks immediately.
	app.Press("label:" + en.AutoCheckUpdates())
	if a.config.ManualUpdates || a.upd.phase != updateAvailable {
		t.Fatalf("auto check on: manual=%v phase=%d", a.config.ManualUpdates, a.upd.phase)
	}
}

// TestSnapshot renders NeoHM's pages to PNG under `go tool nsgo test -target macos`
// when HA_SNAPSHOT_DIR is set, and skips cleanly in headless `go test`.
func TestSnapshot(t *testing.T) {
	dir := os.Getenv("HA_SNAPSHOT_DIR")
	if dir == "" {
		t.Skip("set HA_SNAPSHOT_DIR to write snapshots")
	}
	en := locales.In("en")
	a := demoApp(t)
	app := startPanel(t, a, panelHeight)

	madeDir := false
	write := func(name string) {
		t.Helper()
		pngBytes := app.CapturePNG()
		if !madeDir {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			madeDir = true
		}
		if err := os.WriteFile(filepath.Join(dir, name), pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// First CapturePNG skips cleanly in headless runs before touching disk.
	write("home.png")
	if err := os.WriteFile(filepath.Join(dir, "tray.png"), trayIcon(), 0o644); err != nil {
		t.Fatal(err)
	}
	post(app, func() {
		a.homeScrollY = 140
		a.bumpNav()
	})
	write("home-scrolled.png")
	post(app, func() {
		a.homeScrollY = 0
		a.toggleArea("living_room")
		a.bumpNav()
	})
	write("home-collapsed.png")
	post(app, func() {
		a.toggleArea("living_room")
		a.togglePin("light.ceiling")
		a.togglePin("light.lamp")
	})
	write("home-pinned.png")
	post(app, func() {
		a.togglePin("light.ceiling")
		a.togglePin("light.lamp")
		a.settingsOpen = true
		a.bumpNav()
	})
	write("settings.png")

	// Settings with update available and Markdown release notes (taller viewport to see full form + notes).
	avail := updater.Update{
		Managed: updater.ManagedSelf,
		Size:    2048,
		Release: updater.Release{
			Version: "2.0.0",
			Notes: updater.Notes{
				Markdown: "### What's New\n\n- Native Liquid Glass controls across all pages.\n- Faster Home Assistant WebSocket updates.\n- Improved **color temperature** and hue picker.",
			},
		},
	}
	aUpd := demoApp(t)
	aUpd.settingsOpen = true
	aUpd.upd.phase = updateAvailable
	aUpd.upd.found = &avail
	aUpd.upd.notes = avail.Release.Notes.Markdown
	appUpd := startPanel(t, aUpd, 960)
	if err := os.WriteFile(filepath.Join(dir, "settings-update.png"), appUpd.CapturePNG(), 0o644); err != nil {
		t.Fatal(err)
	}

	// Setup view (unconfigured state).
	aSetup := newApplication(filepath.Join(t.TempDir(), "config.yaml"))
	aSetup.post = func(func()) {}
	fakeLogin(aSetup, nil)
	appSetup := startPanel(t, aSetup, panelHeight)
	if err := os.WriteFile(filepath.Join(dir, "setup.png"), appSetup.CapturePNG(), 0o644); err != nil {
		t.Fatal(err)
	}

	post(app, func() {
		a.settingsOpen = false
		a.detail = true
		a.bumpNav()
	})
	write("panel.png")
	app.Press("label:" + en.Mode() + ": " + en.ClimateMode("cool"))
	write("panel-menu.png")
	app.Key("escape")
	post(app, func() {
		a.climate.Mode = "heat"
		a.climate.Preset = "sleep"
		a.bumpState()
	})
	write("panel-heat.png")
	for _, id := range []string{
		"light.ceiling", "light.lamp", "cover.curtain", "media_player.tv",
		"sensor.thermo_temperature", "binary_sensor.window", "lock.front_door",
		"switch.heater", "fan.bedroom", "vacuum.robot",
	} {
		entity := id
		post(app, func() { a.openDevice(entity) })
		write(strings.ReplaceAll(entity, ".", "-") + ".png")
		if entity == "light.ceiling" {
			app.Press("label:" + en.ChooseColor())
			write("light-ceiling-picker.png")
			app.Key("escape")
		}
	}

	// Render the Color Picker popover contents in-window so native pixels can be inspected
	// (macOS hosts BeyondWindow popovers in a separate child NSPanel excluded from single-window capture).
	aPicker := demoApp(t)
	appPicker := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(neohmTheme())
		aPicker.initScope(cx)
		sFn := func() ha.State {
			t, _, _ := aPicker.tileOf("light.ceiling")
			return aPicker.held(t.Entity)
		}
		warm, cool, _ := sFn().Whites()
		shiningInfo := func() (ha.Color, bool, bool) {
			aPicker.trackState()
			sh, lit := sFn().Shining()
			return sh, lit, false
		}
		return core.View{
			Style: core.Style{
				Width:          core.Pct(100),
				Height:         core.Pct(100),
				Background:     panelTop,
				Gradients:      []core.Gradient{core.LinearGradient(180, panelTop, panelBottom)},
				CornerRadius:   panelRadius,
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
			},
			Children: []core.Node{
				core.View{
					StyleFunc: func() core.Style {
						return ui.FinOf(cx).Menu().Over(core.Style{
							Width:        core.Pt(272),
							CornerRadius: 18,
							BorderWidth:  1,
							Padding:      core.All(14),
							Gap:          12,
							Color:        ui.ColorsOf(cx).Text(),
						})
					},
					Children: []core.Node{
						aPicker.huePlane(cx, sFn, shiningInfo, nil),
						aPicker.warmthSlider(cx, sFn, shiningInfo, warm, cool, nil),
					},
				},
			},
		}
	}, nsgotest.Size(panelWidth, 340), nsgotest.Environment(core.Environment{
		OS:     core.OSMacOS,
		Idiom:  core.IdiomDesktop,
		Locale: "en",
	}))
	if err := os.WriteFile(filepath.Join(dir, "color-picker-card.png"), appPicker.CapturePNG(), 0o644); err != nil {
		t.Fatal(err)
	}
}
