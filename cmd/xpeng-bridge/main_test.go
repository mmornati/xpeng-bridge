package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mmornati/xpeng-bridge/internal/bridge"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

func TestStore(t *testing.T) {
	s := store(filepath.Join(t.TempDir(), "session.json"))
	a, err := s.load()
	if err != nil || len(a.DeviceID) != 32 {
		t.Fatalf("%v %q", err, a.DeviceID)
	}
	if b, err := s.load(); err != nil || b.DeviceID != a.DeviceID {
		t.Fatal("the device id changed after a restart")
	}
	if i, err := os.Stat(string(s)); err != nil || i.Mode().Perm() != 0o600 {
		t.Fatal("the session file is readable by others")
	}
	if err := os.WriteFile(string(s), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.load(); err == nil {
		t.Fatal("a damaged file was silently replaced")
	}
}

func TestValuesSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.json")
	a := &bridge.Bridge{Save: func(s bridge.Snapshot) error { return writeJSON(path, s) }}
	if err := a.OnCloudState([]byte(`{"charge":{"battery_soc":50}}`)); err != nil {
		t.Fatal(err)
	}
	b := &bridge.Bridge{}
	b.Restore(lastValues(path))
	if r := b.Readings(); len(r) != 1 || r[0].Text != "50 %" {
		t.Fatalf("restored: %+v", r)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.Restore(lastValues(path))
}

func TestConfig(t *testing.T) {
	t.Setenv("XPENG_EMAIL", "a@b.test")
	t.Setenv("LOGIN_PASSWORD", "page-password")
	t.Setenv("LANGUAGE", "") // some desktops set it for other programs
	if _, err := loadConfig(); err == nil {
		t.Fatal("missing password accepted")
	}
	p := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(p, []byte("secret \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XPENG_PASSWORD_FILE", p)
	c, err := loadConfig()
	if err != nil || c.Password != "secret " || c.CarMQTT != "off" {
		t.Fatalf("%v %+v", err, c)
	}
	t.Setenv("LANGUAGE", "xx")
	if _, err := loadConfig(); err == nil {
		t.Fatal("an unknown language was accepted")
	}
	t.Setenv("LANGUAGE", "")
	t.Setenv("POLL_CLOUD", "1s")
	if _, err := loadConfig(); err == nil {
		t.Fatal("a one second poll was accepted")
	}
}

func TestPick(t *testing.T) {
	two := []xpeng.Vehicle{{VIN: "A"}, {VIN: "B"}}
	if v, err := pick(two, "B"); err != nil || v.VIN != "B" {
		t.Fatal(v, err)
	}
	for _, c := range []struct {
		list []xpeng.Vehicle
		vin  string
	}{{two, ""}, {two, "C"}, {nil, ""}} {
		if _, err := pick(c.list, c.vin); err == nil {
			t.Fatalf("%v accepted", c)
		}
	}
}

func TestPrivate(t *testing.T) {
	for path, want := range map[string]bool{
		"interval.drive.latitude": true, "interval.drive.longitude": true, "vin": true, "a.VIN": true, "ownerPhone": true, "car.userId": true,
		"odometer.avalible_driving_distance": false, "charge.battery_soc": false, "door.front_left_flat": false,
	} {
		if private.MatchString(path) != want {
			t.Errorf("%s: hidden should be %v", path, want)
		}
	}
}
