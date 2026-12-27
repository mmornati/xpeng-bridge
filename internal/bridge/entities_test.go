package bridge

import (
	"encoding/json"
	"testing"
	"time"
)

func TestValuesForHomeAssistant(t *testing.T) {
	b := &Bridge{}
	b.apply("flux", map[string]any{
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

func TestEveryEntityIsAnnounced(t *testing.T) {
	_, p := Discovery("car")
	var d struct {
		Cmps map[string]map[string]any `json:"cmps"`
	}
	if err := json.Unmarshal(p, &d); err != nil {
		t.Fatal(err)
	}
	if want := len(sensors) + len(entities) + 5; len(d.Cmps) != want {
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
		b.readings.add("flux", map[string]any{"instant": map[string]any{"door": map[string]any{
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
