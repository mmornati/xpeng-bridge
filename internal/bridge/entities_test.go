package bridge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

func TestValuesForHomeAssistant(t *testing.T) {
	b := &Bridge{Texts: french}
	b.apply("car", map[string]any{
		"instant": map[string]any{
			"door":   map[string]any{"driver_door_lock_st": 1.0, "driver_door_ajar_st": 1.0, "trunk_ajar_st_new": 1.0},
			"window": map[string]any{"front_left_window_position": 100.0, "rear_left_window_position": 40.0},
			"tpms":   map[string]any{"tpms_pressure_fl": 217.0, "tpms_pressure_fr": 0.0},
			"charge": map[string]any{"battery_soc": 80.0, "charging_state": 2.0, "charge_gun_status": 4.0, "time_to_complete_charge_min": 167.0},
		},
		"interval": map[string]any{"charge": map[string]any{"power": 6.900000095367432}},
	})
	got := b.values(time.Now())
	for key, want := range map[string]any{
		"soc": 80.0, "charge_power": 6.9, "charge_time_left": 167.0, "charge_state": "en charge", "plugged": "ON",
		"unlocked": "OFF", "door_fl": "ON", "door_fr": nil, "trunk": "OFF",
		"window_fl": "OFF", "window_rl": "ON", "window_rr": nil, "tyre_fl": 217.0, "tyre_fr": nil,
	} {
		if got[key] != want {
			t.Errorf("%s = %v, want %v", key, got[key], want)
		}
	}
	later := b.values(time.Now().Add(liveFor + time.Minute))
	if _, ok := later["charge_power"]; ok || later["charge_time_left"] != nil {
		t.Error("an old power or remaining time is still shown")
	}
	if later["soc"] != 80.0 || later["window_fl"] != "OFF" {
		t.Error("lasting values disappeared")
	}
}

// An automation can wait for the code, whatever the language of the state.
func TestTextStatesHaveACode(t *testing.T) {
	b := &Bridge{Texts: french}
	b.apply("car", map[string]any{"instant": map[string]any{
		"charge": map[string]any{"charging_state": 2.0, "charge_gun_status": 4.0},
		"seat":   map[string]any{"driver_seat_heat": 2.0},
		"drive":  map[string]any{"shift_state": 4.0},
	}})
	got := b.values(time.Now())
	for key, want := range map[string]any{
		"charge_state": "en charge", "charge_state_code": "charging", "seat_heat_driver": "niveau 2", "seat_heat_driver_code": "level_2",
		"gear": "P", "gear_code": "P", "wheel_heat": nil, "wheel_heat_code": nil,
	} {
		if v, ok := got[key]; !ok || v != want {
			t.Errorf("%s = %v, want %v", key, v, want)
		}
	}
	if _, ok := got["sentinel_code"]; ok {
		t.Error("a binary sensor has a code")
	}
}

func TestOnlyOffLastsWhenTheCarIsSilent(t *testing.T) {
	b := &Bridge{Texts: french}
	b.apply("car", map[string]any{
		"instant": map[string]any{
			"hvac": map[string]any{"hvac_on": 1.0, "hvac_auto": 1.0, "hvac_temp_float": 21.5},
			"seat": map[string]any{"driver_seat_heat": 2.0, "passenger_seat_heat": 0.0},
			"ext":  map[string]any{"soldier_camera_status": 1.0},
		},
		"interval": map[string]any{"charge": map[string]any{"voltage": 401.29998779296875, "electricity": 16.0}},
	})
	for _, c := range []struct {
		at   time.Time
		want map[string]any
	}{
		{time.Now(), map[string]any{"climate": "ON", "climate_auto": "ON", "target_temp": 21.5, "seat_heat_driver": "niveau 2",
			"seat_heat_passenger": "arrêt", "sentinel": "ON", "charge_voltage": 401.3, "charge_current": 16.0, "wheel_heat": nil}},
		{time.Now().Add(liveFor + time.Minute), map[string]any{"climate": nil, "climate_auto": "ON", "target_temp": 21.5, "seat_heat_driver": nil,
			"seat_heat_passenger": "arrêt", "sentinel": "ON", "charge_voltage": nil, "charge_current": nil}},
	} {
		got := b.values(c.at)
		for key, want := range c.want {
			if got[key] != want {
				t.Errorf("%s = %v, want %v", key, got[key], want)
			}
		}
	}
	b.apply("car", map[string]any{"instant": map[string]any{"hvac": map[string]any{"hvac_on": 0.0}}})
	if got := b.values(time.Now().Add(24 * time.Hour))["climate"]; got != "OFF" {
		t.Errorf("climate switched off yesterday = %v", got)
	}
}

func TestEveryEntityIsAnnounced(t *testing.T) {
	_, p := Discovery("car", french, true, true)
	var d struct {
		Cmps map[string]map[string]any `json:"cmps"`
	}
	if err := json.Unmarshal(p, &d); err != nil {
		t.Fatal(err)
	}
	if want := len(sensors) + len(entities) + 11; len(d.Cmps) != want {
		t.Fatalf("%d entities announced, want %d", len(d.Cmps), want)
	}
	for _, e := range entities {
		if _, ok := catalogue[e.path]; !ok {
			t.Errorf("%s reads an unexplained field", e.key)
		}
	}
}

func TestAnOpenDoorIsForgottenOnceLocked(t *testing.T) {
	start := time.Now()
	b := &Bridge{state: State{}, readings: readings{}}
	car := func(at time.Time, lock, door float64) {
		b.readings.add("car", map[string]any{"instant": map[string]any{"door": map[string]any{
			"driver_door_lock_st": lock, "driver_door_ajar_st": 0.0, "passenger_door_ajar_st": door}}}, at)
	}
	car(start, 0, 1)
	check := func(when string, want any) {
		t.Helper()
		got := b.values(start.Add(time.Hour))
		if got["door_fr"] != want || got["door_fl"] != "OFF" {
			t.Errorf("%s: passenger %v, driver %v, want %v, OFF", when, got["door_fr"], got["door_fl"], want)
		}
	}
	check("unloading", "ON")
	b.readings.add("cloud", map[string]any{"instant": map[string]any{"door": map[string]any{"driver_door_lock_st": 1.0}}}, start.Add(8*time.Minute))
	check("locked", nil)
	car(start.Add(9*time.Minute), 1, 0)
	check("asked again", "OFF")
}

func TestEveryLanguageNamesEverything(t *testing.T) {
	for _, code := range i18n.Languages() {
		texts := language(code)
		for path, m := range catalogue {
			if texts.Fields[path] == "" {
				t.Errorf("%s: no name for %s", code, path)
			}
			for _, key := range m.Values {
				if texts.Values[key] == "" && key != strings.ToUpper(key) {
					t.Errorf("%s: no text for %s", code, key)
				}
			}
		}
		for _, key := range []string{"charging", "scheduled", "unknown", "unknown_value", "no_reading", "until_limit"} {
			if texts.Values[key] == "" {
				t.Errorf("%s: no text for %s", code, key)
			}
		}
		for _, texts := range []map[string]string{texts.Fields, texts.Notes} {
			for path := range texts {
				if _, ok := catalogue[path]; !ok {
					t.Errorf("%s: %s is not a field", code, path)
				}
			}
		}
		_, p := Discovery("car", texts, true, true)
		var d struct {
			Cmps map[string]struct {
				Platform string `json:"p"`
				Name     string `json:"name"`
				EntityID string `json:"default_entity_id"`
			} `json:"cmps"`
		}
		if err := json.Unmarshal(p, &d); err != nil {
			t.Fatal(err)
		}
		for key, c := range d.Cmps {
			if c.Name == "" || c.EntityID != c.Platform+".xpeng_"+key {
				t.Errorf("%s: %s is announced as %+v", code, key, c)
			}
		}
	}
}

func TestGearLimitPreheatingAndLastData(t *testing.T) {
	b := &Bridge{Texts: french}
	if got := b.values(time.Now())["car_seen"]; got != nil {
		t.Errorf("car seen %v before any data", got)
	}
	send := func(gear, limit, warm float64) {
		b.apply("car", map[string]any{"instant": map[string]any{
			"drive":  map[string]any{"shift_state": gear},
			"charge": map[string]any{"electric_current_limit": limit, "battery_keep_warm_status": warm}}})
	}
	check := func(at time.Time, want map[string]any) {
		t.Helper()
		got := b.values(at)
		for key, w := range want {
			if got[key] != w {
				t.Errorf("%s = %v, want %v", key, got[key], w)
			}
		}
	}
	later := time.Now().Add(liveFor + time.Minute)
	send(1, 27, 1)
	seen := b.readings["drive.shift_state"].At.Truncate(time.Minute).Format(time.RFC3339)
	check(time.Now(), map[string]any{"gear": "D", "charge_current_limit": 32.0, "battery_preheating": "ON", "car_seen": seen})
	check(later, map[string]any{"gear": nil, "charge_current_limit": 32.0, "battery_preheating": nil, "car_seen": seen})
	send(0, 0, 0)
	check(time.Now(), map[string]any{"gear": "N", "charge_current_limit": nil, "battery_preheating": "OFF"})
	check(later, map[string]any{"gear": nil})
	send(4, 1, 0)
	check(later, map[string]any{"gear": "P", "charge_current_limit": 6.0, "battery_preheating": "OFF"})
}
