package bridge

import (
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

// liveFor is how long a speed, a power or a remaining time is shown. The car
// falls silent without announcing the end of a drive or of a charge.
const liveFor = 15 * time.Minute

// entity is a Home Assistant entity made from one reading. off lists the raw
// values that mean "off" for a binary sensor; for a sensor it is empty. live
// marks what stops by itself while the car is silent: only its "off" lasts, or
// the raw value given by rest. decode replaces the usual reading of a number.
type entity struct {
	key, path, class, unit string
	off                    []string
	live                   bool
	rest                   string
	decode                 func(raw string) (float64, bool)
}

var closed = []string{"0"}

// entities complete the sensors list. Unknown values are sent as null, which
// Home Assistant shows as unknown.
var entities = []entity{
	{key: "charge_limit", path: "charge.max_range_charge", unit: "%"},
	{key: "charge_time_left", path: "charge.time_to_complete_charge_min", class: "duration", unit: "min", live: true},
	{key: "charge_voltage", path: "interval.charge.voltage", class: "voltage", unit: "V", live: true},
	{key: "charge_current", path: "interval.charge.electricity", class: "current", unit: "A", live: true},
	{key: "charge_current_limit", path: "charge.electric_current_limit", class: "current", unit: "A", decode: slider},
	{key: "battery_preheating", path: "charge.battery_keep_warm_status", class: "running", off: []string{"0"}, live: true},
	{key: "gear", path: "drive.shift_state", live: true, rest: "4"},
	{key: "charge_state", path: calcCharge},
	{key: "plugged", path: calcPlugged, class: "plug", off: []string{"0"}},
	{key: "unlocked", path: lockPath, class: "lock", off: []string{"1"}},
	{key: "door_fl", path: "door.driver_door_ajar_st", class: "door", off: closed},
	{key: "door_fr", path: "door.passenger_door_ajar_st", class: "door", off: closed},
	{key: "door_rl", path: "door.rear_left_door_ajar_st", class: "door", off: closed},
	{key: "door_rr", path: "door.rear_right_door_ajar_st", class: "door", off: closed},
	{key: "bonnet", path: "door.bonnet_ajar_st", class: "opening", off: closed},
	{key: "trunk", path: "door.trunk_ajar_st_new", class: "opening", off: []string{"0", "1"}},
	{key: "window_fl", path: "window.front_left_window_position", class: "window", off: []string{"100"}},
	{key: "window_fr", path: "window.front_right_window_position", class: "window", off: []string{"100"}},
	{key: "window_rl", path: "window.rear_left_window_position", class: "window", off: []string{"100"}},
	{key: "window_rr", path: "window.rear_right_window_position", class: "window", off: []string{"100"}},
	{key: "tyre_fl", path: "tpms.tpms_pressure_fl", class: "pressure", unit: "kPa"},
	{key: "tyre_fr", path: "tpms.tpms_pressure_fr", class: "pressure", unit: "kPa"},
	{key: "tyre_rl", path: "tpms.tpms_pressure_rl", class: "pressure", unit: "kPa"},
	{key: "tyre_rr", path: "tpms.tpms_pressure_rr", class: "pressure", unit: "kPa"},
	{key: "climate", path: "hvac.hvac_on", class: "running", off: []string{"0"}, live: true},
	{key: "climate_auto", path: "hvac.hvac_auto", off: []string{"0"}},
	{key: "target_temp", path: "hvac.hvac_temp_float", class: "temperature", unit: "°C"},
	{key: "seat_heat_driver", path: "seat.driver_seat_heat", live: true},
	{key: "seat_heat_passenger", path: "seat.passenger_seat_heat", live: true},
	{key: "seat_heat_rl", path: "seat.left_rear_seat_heat", live: true},
	{key: "seat_heat_rr", path: "seat.right_rear_seat_heat", live: true},
	{key: "wheel_heat", path: "steerWheel.steering_wheel_heat", live: true},
	{key: "sentinel", path: "ext.soldier_camera_status", off: []string{"0"}},
}

const lockPath = "door.driver_door_lock_st"

func (e entity) value(r readings, t i18n.Texts, now time.Time) any {
	v, ok := r[e.path]
	rest := e.rest
	if rest == "" {
		rest = "0"
	}
	lasts := e.unit == "" && v.Raw == rest
	if !ok || noReading(e.path, v.Raw) || v.Raw == "?" || e.live && !lasts && now.Sub(v.At) > liveFor {
		return nil
	}
	if e.off != nil {
		if slices.Contains(e.off, v.Raw) {
			return "OFF"
		}
		// Only the car tells about these: once it is locked, "open" is old news.
		if lock := r[lockPath]; (e.class == "door" || e.class == "window") && lock.Raw == "1" && lock.Changed.After(v.At) {
			return nil
		}
		return "ON"
	}
	if e.unit == "" {
		if v.Raw == "unknown" {
			return nil
		}
		return v.explain(t).Text
	}
	if e.decode != nil {
		if f, ok := e.decode(v.Raw); ok {
			return f
		}
		return nil
	}
	f, err := strconv.ParseFloat(v.Raw, 64)
	if err != nil {
		return nil
	}
	return math.Round(f*100) / 100
}

// carSeen is when the car itself last sent a value, to the minute so that Home
// Assistant does not record one more state every five seconds.
func (r readings) carSeen() any {
	var last time.Time
	for _, v := range r {
		if v.Source == "car" && v.At.After(last) {
			last = v.At
		}
	}
	if last.IsZero() {
		return nil
	}
	return last.Truncate(time.Minute).Format(time.RFC3339)
}

// values is what Home Assistant receives.
func (b *Bridge) values(now time.Time) map[string]any {
	out := map[string]any{}
	for k, v := range b.state {
		if k != "latitude" && k != "longitude" {
			v = math.Round(v*100) / 100 // the car sends 6.9 as 6.900000095
		}
		out[k] = v
	}
	for key, path := range map[string]string{"speed": "interval.drive.speed", "charge_power": "interval.charge.power"} {
		if v := b.readings[path]; noReading(path, v.Raw) || now.Sub(v.At) > liveFor {
			delete(out, key)
		}
	}
	for _, e := range entities {
		out[e.key] = e.value(b.readings, b.Texts, now)
		if e.text() {
			out[e.key+"_code"] = nil
			if out[e.key] != nil {
				out[e.key+"_code"] = e.code(b.readings[e.path].Raw)
			}
		}
	}
	out["car_seen"] = b.readings.carSeen()
	return out
}

// text reports an entity whose state is a text, in the language of the settings.
func (e entity) text() bool { return e.unit == "" && e.off == nil }

// code is what such a state means, the same in every language: "charging".
func (e entity) code(raw string) string {
	if key, ok := catalogue[e.path].Values[raw]; ok {
		return key
	}
	return raw
}

func (e entity) discovery(id, state string, t i18n.Texts, availability any) map[string]any {
	c := map[string]any{
		"p": "sensor", "name": t.Entity(e.key, e.path), "unique_id": "xpeng_" + id + "_" + e.key,
		"state_topic": state, "availability": availability, "availability_mode": "all",
		"value_template": "{{ value_json." + e.key + " | default(none) }}",
	}
	if e.off != nil {
		c["p"] = "binary_sensor"
	}
	if e.text() {
		c["json_attributes_topic"] = state
		c["json_attributes_template"] = "{{ {'code': value_json." + e.key + "_code | default(none)} | tojson }}"
	}
	if e.class != "" {
		c["device_class"] = e.class
	}
	if e.unit != "" {
		c["unit_of_measurement"], c["state_class"] = e.unit, "measurement"
	}
	return c
}
