// Package bridge turns XPENG state frames into Home Assistant MQTT messages.
package bridge

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

type sensor struct {
	key, path, class, unit, stateClass string
}

var sensors = []sensor{
	{"soc", "instant.charge.battery_soc", "battery", "%", "measurement"},
	{"range", "instant.odometer.avalible_driving_distance", "distance", "km", "measurement"},
	{"odometer", "instant.odometer.total_mileage", "distance", "km", "total_increasing"},
	{"charge_power", "interval.charge.power", "power", "kW", "measurement"},
	{"speed", "interval.drive.speed", "speed", "km/h", "measurement"},
	{"cabin_temp", "instant.hvac.hvac_inner_temp_float", "temperature", "°C", "measurement"},
}

// State is the merged view of the car, keyed by our own field names.
type State map[string]float64

func number(root any, path string) (float64, bool) {
	for _, p := range strings.Split(path, ".") {
		m, ok := root.(map[string]any)
		if !ok {
			return 0, false
		}
		root = m[p]
	}
	switch v := root.(type) {
	case float64:
		return v, true
	case string: // the car sends speed as text
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	}
	return 0, false
}

// frameContent returns the content of a valid state frame.
func frameContent(payload []byte) (map[string]any, bool) {
	var f struct {
		ServiceType int            `json:"service_type"`
		MsgType     int            `json:"msg_type"`
		Content     map[string]any `json:"msg_content"`
	}
	if json.Unmarshal(payload, &f) != nil || f.ServiceType != 19 || f.MsgType != 1 {
		return nil, false
	}
	c, ok := number(f.Content, "code")
	return f.Content, ok && c == 200
}

// merge copies the known fields. Input is partial, so absent fields keep their
// last value; known placeholder values are ignored.
func (s State) merge(c map[string]any) bool {
	found := false
	for _, d := range sensors {
		v, ok := number(c, d.path)
		if !ok || d.key == "cabin_temp" && v >= 87.5 || d.key == "soc" && (v < 0 || v > 100) ||
			v == -1 && (d.key == "range" || d.key == "speed" || d.key == "charge_power") ||
			d.key == "odometer" && (v <= 0 || v < s["odometer"]) {
			continue
		}
		s[d.key], found = v, true
	}
	valid, _ := number(c, "interval.drive.coordValid")
	lat, ok1 := number(c, "interval.drive.latitude")
	lon, ok2 := number(c, "interval.drive.longitude")
	if valid == 1 && ok1 && ok2 && (lat != 0 || lon != 0) {
		s["latitude"], s["longitude"], s["gps_accuracy"], found = lat, lon, 10, true
	}
	return found
}

// BridgeTopic tells Home Assistant whether this program runs.
func BridgeTopic(id string) string { return "xpeng/" + id + "/bridge" }

// Discovery returns the retained Home Assistant device payload and its topic.
// default_entity_id keeps the entity ids the same in every language. Home
// Assistant only uses it for an entity it has never seen. What is off is sent with
// its platform alone, which removes it when it was on before.
func Discovery(id string, t i18n.Texts, live, exports bool) (string, []byte) {
	base := "xpeng/" + id
	alive := []map[string]any{{"topic": BridgeTopic(id)}}
	car := append(alive[:1:1], map[string]any{"topic": base + "/availability"})
	cmps := map[string]any{
		"location": map[string]any{
			"p": "device_tracker", "name": t.Entities["location"], "unique_id": "xpeng_" + id + "_location",
			"json_attributes_topic": base + "/state", "source_type": "gps",
			"availability": car, "availability_mode": "all",
		},
		"login_required": map[string]any{
			"p": "binary_sensor", "name": t.Entities["login_required"], "unique_id": "xpeng_" + id + "_login_required",
			"device_class": "problem", "state_topic": base + "/login_required", "availability": alive,
		},
		"session_since": map[string]any{
			"p": "sensor", "name": t.Entities["session_since"], "unique_id": "xpeng_" + id + "_session_since",
			"device_class": "timestamp", "state_topic": base + "/session_since", "availability": alive,
		},
	}
	cmps["queries"] = map[string]any{
		"p": "sensor", "name": t.Entities["queries"], "unique_id": "xpeng_" + id + "_queries",
		"state_class": "total_increasing", "state_topic": base + "/queries", "availability": alive,
	}
	cmps["last_query"] = map[string]any{
		"p": "sensor", "name": t.Entities["last_query"], "unique_id": "xpeng_" + id + "_last_query",
		"device_class": "timestamp", "state_topic": base + "/last_query", "availability": alive,
	}
	cmps["export_login_required"] = map[string]any{
		"p": "binary_sensor", "name": t.Entities["export_login_required"], "unique_id": "xpeng_" + id + "_export_login_required",
		"device_class": "problem", "state_topic": base + "/export_login_required", "availability": alive,
	}
	cmps["last_export"] = map[string]any{
		"p": "sensor", "name": t.Entities["last_export"], "unique_id": "xpeng_" + id + "_last_export",
		"device_class": "timestamp", "state_topic": base + "/last_export", "availability": alive,
	}
	cmps["software"] = map[string]any{
		"p": "update", "name": t.Entities["software"], "unique_id": "xpeng_" + id + "_software",
		"device_class": "firmware", "state_topic": base + "/software", "availability": alive,
	}
	cmps["message"] = map[string]any{
		"p": "sensor", "name": t.Entities["message"], "unique_id": "xpeng_" + id + "_message",
		"state_topic": base + "/message", "value_template": "{{ (value_json.message or value_json.title)[:255] }}", // Home Assistant takes no longer state
		"json_attributes_topic": base + "/message",
		"availability":          alive,
	}
	cmps["picture"] = map[string]any{
		"p": "image", "name": t.Entities["picture"], "unique_id": "xpeng_" + id + "_picture",
		"content_type": "image/png", "image_topic": base + "/picture", "availability": alive,
	}
	for _, d := range sensors {
		cmps[d.key] = map[string]any{
			"p": "sensor", "name": t.Entity(d.key, strings.TrimPrefix(d.path, "instant.")), "unique_id": "xpeng_" + id + "_" + d.key,
			"device_class": d.class, "unit_of_measurement": d.unit, "state_class": d.stateClass,
			"state_topic": base + "/state", "availability": car, "availability_mode": "all",
			"value_template": fmt.Sprintf("{{ value_json.%s | default(none) }}", d.key),
		}
	}
	cmps["car_seen"] = map[string]any{
		"p": "sensor", "name": t.Entities["car_seen"], "unique_id": "xpeng_" + id + "_car_seen", "device_class": "timestamp",
		"state_topic": base + "/state", "value_template": "{{ value_json.car_seen | default(none) }}", "availability": alive,
	}
	for _, e := range entities {
		cmps[e.key] = e.discovery(id, base+"/state", t, car)
	}
	for key, c := range cmps {
		c := c.(map[string]any)
		on := live
		if key == "export_login_required" || key == "last_export" {
			on = exports
		}
		if !on {
			cmps[key] = map[string]any{"p": c["p"]}
			continue
		}
		c["default_entity_id"] = fmt.Sprintf("%s.xpeng_%s", c["p"], key)
	}
	b, _ := json.Marshal(map[string]any{
		"dev":  map[string]any{"ids": []string{"xpeng_" + id}, "name": "XPENG", "mf": "XPENG"},
		"o":    map[string]any{"name": "xpeng-bridge"},
		"cmps": cmps,
	})
	return "homeassistant/device/xpeng_" + id + "/config", b
}
