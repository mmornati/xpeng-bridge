package bridge

import (
	"math"
	"slices"
	"strconv"
	"time"
)

// liveFor is how long a speed, a power or a remaining time is shown. The car
// falls silent without announcing the end of a drive or of a charge.
const liveFor = 15 * time.Minute

// entity is a Home Assistant entity made from one reading. off lists the raw
// values that mean "off" for a binary sensor; for a sensor it is empty.
type entity struct {
	key, path, name, class, unit string
	off                          []string
	live                         bool
}

var closed = []string{"0"}

// entities complete the sensors list. Unknown values are sent as null, which
// Home Assistant shows as unknown.
var entities = []entity{
	{key: "charge_limit", path: "charge.max_range_charge", name: "Limite de charge", unit: "%"},
	{key: "charge_time_left", path: "charge.time_to_complete_charge_min", name: "Temps de charge restant", class: "duration", unit: "min", live: true},
	{key: "charge_state", path: calcCharge, name: "État de charge"},
	{key: "plugged", path: calcPlugged, name: "Câble", class: "plug", off: []string{"0"}},
	{key: "unlocked", path: lockPath, name: "Verrouillage", class: "lock", off: []string{"1"}},
	{key: "door_fl", path: "door.driver_door_ajar_st", name: "Porte conducteur", class: "door", off: closed},
	{key: "door_fr", path: "door.passenger_door_ajar_st", name: "Porte passager", class: "door", off: closed},
	{key: "door_rl", path: "door.rear_left_door_ajar_st", name: "Porte arrière gauche", class: "door", off: closed},
	{key: "door_rr", path: "door.rear_right_door_ajar_st", name: "Porte arrière droite", class: "door", off: closed},
	{key: "bonnet", path: "door.bonnet_ajar_st", name: "Capot", class: "opening", off: closed},
	{key: "trunk", path: "door.trunk_ajar_st_new", name: "Coffre", class: "opening", off: []string{"0", "1"}},
	{key: "window_fl", path: "window.front_left_window_position", name: "Vitre avant gauche", class: "window", off: []string{"100"}},
	{key: "window_fr", path: "window.front_right_window_position", name: "Vitre avant droite", class: "window", off: []string{"100"}},
	{key: "window_rl", path: "window.rear_left_window_position", name: "Vitre arrière gauche", class: "window", off: []string{"100"}},
	{key: "window_rr", path: "window.rear_right_window_position", name: "Vitre arrière droite", class: "window", off: []string{"100"}},
	{key: "tyre_fl", path: "tpms.tpms_pressure_fl", name: "Pneu avant gauche", class: "pressure", unit: "kPa"},
	{key: "tyre_fr", path: "tpms.tpms_pressure_fr", name: "Pneu avant droit", class: "pressure", unit: "kPa"},
	{key: "tyre_rl", path: "tpms.tpms_pressure_rl", name: "Pneu arrière gauche", class: "pressure", unit: "kPa"},
	{key: "tyre_rr", path: "tpms.tpms_pressure_rr", name: "Pneu arrière droit", class: "pressure", unit: "kPa"},
}

const lockPath = "door.driver_door_lock_st"

func (e entity) value(r readings, now time.Time) any {
	v, ok := r[e.path]
	if !ok || noReading(e.path, v.Raw) || v.Raw == "?" || e.live && now.Sub(v.At) > liveFor {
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
		if v.Raw == "impossible à savoir" {
			return nil
		}
		return v.Raw
	}
	f, err := strconv.ParseFloat(v.Raw, 64)
	if err != nil {
		return nil
	}
	return f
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
		if now.Sub(b.readings[path].At) > liveFor {
			delete(out, key)
		}
	}
	for _, e := range entities {
		out[e.key] = e.value(b.readings, now)
	}
	return out
}

func (e entity) discovery(id, state string, availability any) map[string]any {
	c := map[string]any{
		"p": "sensor", "name": e.name, "unique_id": "xpeng_" + id + "_" + e.key,
		"state_topic": state, "availability": availability, "availability_mode": "all",
		"value_template": "{{ value_json." + e.key + " | default(none) }}",
	}
	if e.off != nil {
		c["p"] = "binary_sensor"
	}
	if e.class != "" {
		c["device_class"] = e.class
	}
	if e.unit != "" {
		c["unit_of_measurement"], c["state_class"] = e.unit, "measurement"
	}
	return c
}
