package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if _, err := (settings{}).config(); err == nil {
		t.Fatal("missing password accepted")
	}
	p := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(p, []byte("secret \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XPENG_PASSWORD_FILE", p)
	c, err := (settings{}).config()
	if err != nil || c.Password != "secret " || c.CarMQTT != "off" {
		t.Fatalf("%v %+v", err, c)
	}
	t.Setenv("LANGUAGE", "xx")
	if _, err := (settings{}).config(); err == nil {
		t.Fatal("an unknown language was accepted")
	}
	t.Setenv("LANGUAGE", "")
	t.Setenv("POLL_CLOUD", "1s")
	if _, err := (settings{}).config(); err == nil {
		t.Fatal("a one second poll was accepted")
	}
	t.Setenv("POLL_CLOUD", "")
	t.Setenv("CAR_HEARTBEAT", "on")
	if _, err := (settings{}).config(); err == nil {
		t.Fatal("a heartbeat without CAR_MQTT=follow was accepted")
	}
	t.Setenv("CAR_MQTT", "follow")
	if c, err := (settings{}).config(); err != nil || !c.Heartbeat {
		t.Fatalf("heartbeat refused: %v", err)
	}
}

func TestConfigWithoutAccount(t *testing.T) {
	for _, name := range []string{"XPENG_EMAIL", "XPENG_PASSWORD", "XPENG_PASSWORD_FILE", "VM_URL", "LANGUAGE"} {
		t.Setenv(name, "")
	}
	t.Setenv("LOGIN_PASSWORD", "page-password")
	if _, err := (settings{}).config(); err == nil || !strings.Contains(err.Error(), "VM_URL") {
		t.Fatalf("nothing to do: %v", err)
	}
	t.Setenv("VM_URL", "http://127.0.0.1:8428")
	if c, err := (settings{}).config(); err != nil || c.Live {
		t.Fatalf("exports alone: %v %+v", err, c)
	}
	t.Setenv("XPENG_PASSWORD", "secret")
	if _, err := (settings{}).config(); err == nil {
		t.Fatal("a password without an email was accepted")
	}
	t.Setenv("XPENG_EMAIL", "a@b.test")
	if c, err := (settings{}).config(); err != nil || !c.Live {
		t.Fatalf("an account: %v %+v", err, c)
	}
}

// Exports alone need neither an account nor the app's certificate.
func TestRunWithoutAccount(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	dir := t.TempDir()
	c := config{VMURL: "http://127.0.0.1:1", PagePassword: "page-password", Listen: addr, DataDir: dir, CertDir: filepath.Join(dir, "none"), ID: "car", ExportLocale: "fr-FR"}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ended := make(chan error, 1)
	go func() { ended <- run(ctx, c) }()
	req, _ := http.NewRequest("GET", "http://"+addr+"/", nil)
	req.SetBasicAuth("x", "page-password")
	var resp *http.Response
	for range 100 {
		if resp, err = http.DefaultClient.Do(req); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Request.URL.Path != "/import" {
		t.Fatalf("first page: %d %s", resp.StatusCode, resp.Request.URL)
	}
	if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
		t.Error("a device id was made without an account")
	}
	stop()
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	c.Live = true
	if err := run(context.Background(), c); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("an account without the certificate: %v", err)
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
