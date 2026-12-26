package main

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/oneo-dev/neohm/source/internal/ha"
	"github.com/oneo-dev/neohm/source/locales"
)

// tileView is how a tile, and the page it opens, show its device.
type tileView struct {
	icon    func() *core.SVG
	color   core.Color
	lit     bool
	neutral bool
	status  string
}

func (a *application) tileView(msgs locales.Messages, t ha.Tile, s ha.State) tileView {
	v := tileView{icon: lucide.CircleDot, color: accent, lit: s.Active(), status: stateText(msgs, s)}
	switch s.Domain() {
	case "climate":
		return a.climateTile(msgs, s)
	case "sensor", "binary_sensor":
		return a.sensorTile(msgs, t, s)
	case "light":
		v.icon, v.color = lucide.Lightbulb, amber
		if c, ok := lightColor(s); ok {
			v.color = c
		}
		v.status = withDetail(msgs, s, percent(s, "brightness", 255))
	case "switch":
		v.icon, v.color = lucide.Power, green
		if s.Str("device_class") == "outlet" {
			v.icon = lucide.Plug
		}
	case "fan":
		v.icon, v.color = lucide.Fan, cyan
		v.status = withDetail(msgs, s, percent(s, "percentage", 100))
	case "humidifier":
		v.icon = lucide.Droplets
		v.status = withDetail(msgs, s, percent(s, "humidity", 100))
	case "water_heater":
		v.icon, v.color = lucide.ShowerHead, orange
		if s.Available() && s.State != "unknown" {
			v.status = optionText(msgs, "water", s.State)
			if target, ok := s.Num("temperature"); ok && s.Active() {
				v.status += " · " + formatTemp(target) + "°"
			}
		}
	case "cover":
		v.icon, v.color = coverIcon(s), lavender
		v.status = withDetail(msgs, s, position(s))
	case "valve":
		v.icon = lucide.Faucet
		if s.Str("device_class") == "gas" {
			v.icon, v.color = lucide.Flame, orange
		}
		v.status = withDetail(msgs, s, position(s))
	case "lock":
		v.icon, v.color = lucide.LockOpen, orange
		switch s.State {
		case "locked", "locking":
			v.icon = lucide.Lock
		case "jammed":
			v.color = danger
		}
	case "media_player":
		v.icon, v.color = lucide.Speaker, pink
		switch s.Str("device_class") {
		case "tv":
			v.icon = lucide.Tv
		case "receiver":
			v.icon = lucide.Radio
		}
		if s.State == "playing" || s.State == "paused" {
			v.status = withDetail(msgs, s, s.Str("media_title"))
		}
	case "vacuum":
		v.icon, v.color = lucide.RobotVacuum, teal
	case "lawn_mower":
		v.icon, v.color = lucide.Tractor, teal
	case "alarm_control_panel":
		v.icon, v.color = lucide.ShieldCheck, green
		switch s.State {
		case "disarmed":
			v.icon = lucide.Shield
		case "triggered":
			v.icon, v.color = lucide.ShieldAlert, danger
		case "pending", "arming", "disarming":
			v.icon, v.color = lucide.ShieldEllipsis, orange
		}
	case "siren":
		v.icon, v.color = lucide.Siren, danger
	case "camera":
		v.icon, v.lit, v.neutral = lucide.Cctv, false, true
	case "select":
		v.icon, v.lit, v.neutral = lucide.ListChecks, false, true
		if s.Available() && s.State != "unknown" {
			v.status = s.State
		}
	case "button":
		v.icon, v.lit, v.neutral = lucide.CircleDot, false, true
		if s.Available() {
			v.status = msgs.DeviceAction("press")
		}
	}
	return v
}

func (a *application) climateTile(msgs locales.Messages, s ha.State) tileView {
	cl := a.shown(ha.ParseClimate(s))
	v := tileView{icon: lucide.AirVent, color: modeColor(cl.Mode), lit: cl.On()}
	switch {
	case !cl.Available():
		v.status = msgs.Unavailable()
	case cl.On():
		v.icon, v.status = modeIcon(cl.Mode), optionText(msgs, "mode", cl.Mode)
		if cl.HasTarget {
			v.status += " · " + formatTemp(cl.Target) + "°"
		}
	default:
		v.status = msgs.EntityState("off")
	}
	return v
}

func (a *application) sensorTile(msgs locales.Messages, t ha.Tile, s ha.State) tileView {
	v := tileView{neutral: true, status: a.readingText(msgs, s)}
	if len(t.Readings) > 0 {
		v.status += " · " + a.readingText(msgs, t.Readings[0])
	}
	class := s.Str("device_class")
	if s.Domain() == "binary_sensor" {
		v.icon, v.color, v.lit, v.neutral = binaryIcon(s), orange, s.Active(), false
		switch class {
		case "moisture", "smoke", "gas", "carbon_monoxide", "safety", "heat", "cold":
			v.color = danger
		}
		return v
	}
	switch class {
	case "humidity", "moisture", "water":
		v.icon, v.color = lucide.Droplet, accent
	case "illuminance":
		v.icon, v.color = lucide.Sun, amber
	case "pressure", "atmospheric_pressure":
		v.icon, v.color = lucide.Gauge, lavender
	case "power", "energy":
		v.icon, v.color = lucide.Zap, amber
	case "gas":
		v.icon, v.color = lucide.Flame, orange
	case "pm25", "pm10", "pm1", "carbon_dioxide", "aqi", "volatile_organic_compounds",
		"volatile_organic_compounds_parts", "carbon_monoxide", "nitrogen_dioxide", "ozone":
		v.icon, v.color = lucide.Wind, teal
	default:
		v.icon, v.color = lucide.Thermometer, orange
	}
	return v
}

func binaryIcon(s ha.State) func() *core.SVG {
	on := s.State == "on"
	switch s.Str("device_class") {
	case "door", "opening":
		if on {
			return lucide.DoorOpen
		}
		return lucide.DoorClosed
	case "garage_door":
		return lucide.Warehouse
	case "window":
		return lucide.AppWindow
	case "lock":
		if on {
			return lucide.LockOpen
		}
		return lucide.Lock
	case "motion", "occupancy", "presence":
		return lucide.PersonStanding
	case "moisture":
		return lucide.Droplets
	case "smoke", "carbon_monoxide":
		return lucide.AlarmSmoke
	case "gas":
		return lucide.Flame
	case "safety":
		return lucide.ShieldAlert
	case "vibration":
		return lucide.Vibrate
	case "sound":
		return lucide.AudioLines
	case "heat":
		return lucide.ThermometerSun
	case "cold":
		return lucide.ThermometerSnowflake
	case "light":
		return lucide.Sun
	case "plug":
		return lucide.Plug
	case "power":
		return lucide.Zap
	case "moving":
		return lucide.Move
	}
	return lucide.Activity
}

func coverIcon(s ha.State) func() *core.SVG {
	switch s.Str("device_class") {
	case "garage":
		return lucide.Warehouse
	case "door", "gate":
		if s.State == "closed" {
			return lucide.DoorClosed
		}
		return lucide.DoorOpen
	case "window":
		return lucide.AppWindow
	}
	return lucide.Blinds
}

type binaryPair struct {
	sensor  bool
	off, on string
}

var binaryText = map[string]binaryPair{
	"door": {off: "closed", on: "open"}, "garage_door": {off: "closed", on: "open"},
	"window": {off: "closed", on: "open"}, "opening": {off: "closed", on: "open"},
	"lock":   {off: "locked", on: "unlocked"},
	"motion": {sensor: true, off: "clear", on: "detected"}, "occupancy": {sensor: true, off: "clear", on: "detected"},
	"presence": {sensor: true, off: "clear", on: "detected"}, "vibration": {sensor: true, off: "clear", on: "detected"},
	"sound": {sensor: true, off: "clear", on: "detected"}, "smoke": {sensor: true, off: "clear", on: "detected"},
	"gas": {sensor: true, off: "clear", on: "detected"}, "carbon_monoxide": {sensor: true, off: "clear", on: "detected"},
	"moisture": {sensor: true, off: "dry", on: "wet"},
	"safety":   {sensor: true, off: "safe", on: "unsafe"},
	"heat":     {sensor: true, off: "normal", on: "hot"}, "cold": {sensor: true, off: "normal", on: "cold"},
	"light":  {sensor: true, off: "dark", on: "light"},
	"plug":   {sensor: true, off: "unplugged", on: "plugged"},
	"moving": {sensor: true, off: "still", on: "moving"}, "running": {sensor: true, off: "stopped", on: "running"},
}

func (a *application) readingText(msgs locales.Messages, s ha.State) string {
	value, unit := a.readingParts(msgs, s)
	switch unit {
	case "":
		return value
	case "%", "°":
		return value + unit
	}
	return value + " " + unit
}

func (a *application) readingParts(msgs locales.Messages, s ha.State) (value, unit string) {
	switch {
	case !s.Available():
		return msgs.Unavailable(), ""
	case s.State == "unknown":
		return "—", ""
	case s.Domain() == "binary_sensor":
		pair, ok := binaryText[s.Str("device_class")]
		if !ok {
			pair = binaryPair{off: "off", on: "on"}
		}
		key := pair.off
		if s.State == "on" {
			key = pair.on
		}
		if pair.sensor {
			if t := msgs.SensorState(key); t != "" {
				return t, ""
			}
			return key, ""
		}
		if t := msgs.EntityState(key); t != "" {
			return t, ""
		}
		return key, ""
	}
	value = s.State
	if f, err := strconv.ParseFloat(value, 64); err == nil {
		if p, ok := a.registry.Precision(s.EntityID); ok {
			value = strconv.FormatFloat(f, 'f', p, 64)
		} else {
			value = strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64)
		}
	}
	return value, s.Str("unit_of_measurement")
}

func stateText(msgs locales.Messages, s ha.State) string {
	if !s.Available() {
		return msgs.Unavailable()
	}
	return optionText(msgs, "state", s.State)
}

func withDetail(msgs locales.Messages, s ha.State, detail string) string {
	if detail == "" || !s.Active() {
		return stateText(msgs, s)
	}
	return stateText(msgs, s) + " · " + detail
}

func percent(s ha.State, k string, full float64) string {
	v, ok := s.Num(k)
	if !ok || full <= 0 {
		return ""
	}
	return strconv.Itoa(int(math.Round(v/full*100))) + "%"
}

func position(s ha.State) string {
	if v, ok := s.Num("current_position"); ok && v > 0 && v < 100 {
		return strconv.Itoa(int(v)) + "%"
	}
	return ""
}

func lightColor(s ha.State) (core.Color, bool) {
	rgbVals, _ := s.Attributes["rgb_color"].([]any)
	if len(rgbVals) != 3 {
		return 0, false
	}
	var c [3]float64
	top := 0.0
	for i, v := range rgbVals {
		f, ok := v.(float64)
		if !ok {
			return 0, false
		}
		c[i], top = f, max(top, f)
	}
	if top <= 0 {
		return 0, false
	}
	k := 255 / top
	return mixColor(rgb(uint8(c[0]*k), uint8(c[1]*k), uint8(c[2]*k)), rgb(255, 255, 255), 0.35), true
}

func actionText(msgs locales.Messages, act ha.Action, s ha.State) string {
	switch {
	case !act.Option:
		if t := msgs.DeviceAction(act.Name); t != "" {
			return t
		}
		return act.Name
	case s.Domain() == "water_heater":
		return optionText(msgs, "water", act.Name)
	}
	return act.Name
}
