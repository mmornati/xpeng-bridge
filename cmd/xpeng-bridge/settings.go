package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
	"github.com/mmornati/xpeng-bridge/internal/web"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

// settings are what the setup page saved, by name of the environment variable.
// The environment wins over them. They hold passwords.
type settings map[string]string

func dataDir() string      { return env("DATA_DIR", "/data") }
func settingsFile() string { return filepath.Join(dataDir(), "settings.json") }

func loadSettings() (settings, error) {
	s := settings{}
	b, err := os.ReadFile(settingsFile())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil {
		return nil, fmt.Errorf("settings.json: %w", err)
	}
	return s, nil
}

func (s settings) get(name, def string) string {
	if v := env(name, s[name]); v != "" {
		return v
	}
	return def
}

// secret reads NAME_FILE, or NAME when there is no file or it is empty.
func (s settings) secret(name string) (string, error) {
	if p := os.Getenv(name + "_FILE"); p != "" {
		b, err := os.ReadFile(p)
		if v := strings.TrimRight(string(b), "\r\n"); v != "" || err != nil {
			return v, err
		}
	}
	return s.get(name, ""), nil
}

// locked reports that the environment sets this one, so the page cannot.
func locked(name string) bool {
	v, err := settings{}.secret(name)
	return v != "" || err != nil
}

var certFiles = []string{"ca-chain.crt", "client-cert-0.pem", "client-key.pem"}

// certDir is where the app's certificate is. The one mounted in the container, if
// any, wins over the one given on the setup page.
func certDir() (dir string, mounted bool) {
	if dir := os.Getenv("CERT_DIR"); dir != "" {
		return dir, true
	}
	if _, err := os.Stat(filepath.Join("/certs", certFiles[1])); err == nil {
		return "/certs", true
	}
	return filepath.Join(dataDir(), "certs"), false
}

// setup is what the setup page can do.
type setup struct {
	problem error // why the program does not run, if so
	restart func()
	mu      sync.Mutex
}

// pageFields are the settings the page can change.
var pageFields = []string{
	"LANGUAGE", "TZ", "LOGIN_PASSWORD", "VM_URL", "EXPORT_LOCALE", "XPENG_EMAIL", "XPENG_PASSWORD", "XPENG_VIN", "CAR_MQTT",
	"MQTT_URL", "MQTT_USER", "MQTT_PASSWORD",
}

func (*setup) Current() (web.SetupState, error) {
	s, err := loadSettings()
	if err != nil {
		return web.SetupState{}, err
	}
	state := web.SetupState{Fields: map[string]web.SetupField{}}
	for _, name := range pageFields {
		v, _ := s.secret(name)
		f := web.SetupField{Name: name, Set: v != "", Locked: locked(name)}
		if !strings.HasSuffix(name, "PASSWORD") { // those never go back to the page
			f.Value = v
		}
		if name == "VM_URL" && v == "" {
			f.Value = env("SETUP_VM_URL", "") // the database installed beside this program
		}
		state.Fields[name] = f
	}
	dir, mounted := certDir()
	_, err = xpeng.TLSConfig(dir, "")
	state.Certificate, state.CertificateLocked = err == nil, mounted
	return state, nil
}

func (s *setup) Problem() string {
	if s.problem == nil {
		return ""
	}
	return s.problem.Error()
}

func (s *setup) Restart() { s.restart() }

// candidate applies a change to a copy of the settings. The new certificate waits
// in its own folder, which done deletes if it is still there.
func candidate(change web.SetupChange) (s settings, dir string, done func(), err error) {
	done = func() {}
	if s, err = loadSettings(); err != nil {
		return
	}
	for name, v := range change.Values {
		if !slices.Contains(pageFields, name) || locked(name) {
			return s, "", done, fmt.Errorf("%s cannot be changed here", name)
		}
		if v = strings.Trim(v, "\r\n"); !strings.HasSuffix(name, "PASSWORD") {
			v = strings.TrimSpace(v)
		}
		if s[name] = v; v == "" {
			delete(s, name)
		}
	}
	dir, mounted := certDir()
	if len(change.Certificate) == 0 {
		return s, dir, done, nil
	}
	if mounted {
		return s, "", done, errors.New("the certificate cannot be changed here")
	}
	if dir, err = os.MkdirTemp(dataDir(), ".certs-*"); err != nil {
		return s, "", done, err
	}
	temp := dir
	done = func() { _ = os.RemoveAll(temp) }
	for _, name := range certFiles {
		if change.Certificate[name] == "" {
			return s, "", done, fmt.Errorf("the certificate needs its three files: %s", strings.Join(certFiles, ", "))
		}
		if err = os.WriteFile(filepath.Join(dir, name), []byte(change.Certificate[name]), 0o600); err != nil {
			return s, "", done, err
		}
	}
	return s, dir, done, nil
}

// Save checks the whole configuration, then writes it. The program reads it when
// it starts again.
func (u *setup) Save(change web.SetupChange) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	s, dir, done, err := candidate(change)
	defer done()
	if err != nil {
		return err
	}
	c, err := s.config()
	c.CertDir = dir
	if err = errors.Join(err, c.checkCertificate()); err != nil {
		return err
	}
	if final, _ := certDir(); dir != final {
		if err := errors.Join(os.RemoveAll(final), os.Rename(dir, final)); err != nil {
			return err
		}
	}
	if err := writeJSON(settingsFile(), s); err != nil {
		return err
	}
	slog.Info("settings saved", "set", slices.Sorted(maps.Keys(s)))
	return nil
}

// Test tries one part of a change without saving it.
func (*setup) Test(ctx context.Context, part string, change web.SetupChange) error {
	s, dir, done, err := candidate(change)
	defer done()
	if err != nil {
		return err
	}
	switch part {
	case "database":
		return testDatabase(ctx, s.get("VM_URL", ""))
	case "broker":
		password, err := s.secret("MQTT_PASSWORD")
		if err != nil {
			return err
		}
		return testBroker(s.get("MQTT_URL", ""), s.get("MQTT_USER", ""), password)
	case "certificate":
		_, err := checkServers(dir)
		return err
	}
	return errors.New("unknown test")
}

func testDatabase(ctx context.Context, base string) error {
	if err := checkDatabaseURL(base); err != nil || base == "" {
		return errDatabaseURL
	}
	ctx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/api/v1/query?query=1", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var answer struct{ Status string }
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&answer) != nil || answer.Status != "success" {
		return fmt.Errorf("this is not VictoriaMetrics (it answered %s)", resp.Status)
	}
	return nil
}

func testBroker(address, user, password string) error {
	if u, err := url.Parse(address); err != nil || u.Host == "" {
		return errors.New("MQTT_URL must look like tcp://192.168.1.10:1883")
	}
	m := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(address).SetClientID("xpeng-bridge-setup").
		SetUsername(user).SetPassword(password).SetAutoReconnect(false).SetConnectTimeout(8 * time.Second))
	t := m.Connect()
	if !t.WaitTimeout(10 * time.Second) {
		m.Disconnect(0)
		return errors.New("no answer from the broker")
	}
	if t.Error() == nil {
		m.Disconnect(100)
	}
	return t.Error()
}

// errRestart asks main to start the program again, with the new settings.
var errRestart = errors.New("restart")

// serveSetup only serves the setup page, until the settings are complete.
func serveSetup(ctx context.Context, s settings, problem error) error {
	first := len(s) == 0 && !slices.ContainsFunc([]string{"LOGIN_PASSWORD", "VM_URL", "XPENG_EMAIL", "XPENG_PASSWORD", "MQTT_URL"}, locked)
	password, err := s.secret("LOGIN_PASSWORD")
	if err != nil || len(password) < minPassword {
		password = strings.ToLower(rand.Text()[:12])
		slog.Warn("setup: open the page and use this code as the password, with any user name", "code", password)
	}
	if first {
		problem = nil // nothing is wrong yet
	} else {
		slog.Error("the settings are not complete, only the setup page runs", "error", problem)
	}
	texts, err := i18n.Load(s.get("LANGUAGE", "en"))
	if err != nil {
		texts, _ = i18n.Load("en")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	pages := &web.Server{
		PagePassword: password, Texts: texts, SetupOnly: true, GuessLanguage: s.get("LANGUAGE", "") == "",
		Setup: &setup{problem: problem, restart: func() { cancel(errRestart) }},
	}
	return serveUntil(ctx, env("LISTEN", ":8080"), pages.Handler(), nil)
}

// serveUntil serves the pages until the context ends. work, if any, runs meanwhile.
func serveUntil(ctx context.Context, listen string, h http.Handler, work func(context.Context, <-chan error) error) error {
	srv := &http.Server{Addr: listen, ReadHeaderTimeout: 10 * time.Second, Handler: h}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	var err error
	if work != nil {
		err = work(ctx, failed)
	} else {
		select {
		case err = <-failed:
		case <-ctx.Done():
		}
	}
	if err != nil {
		return err
	}
	// The page that asked for a restart still waits for its answer.
	end, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	if srv.Shutdown(end) != nil {
		_ = srv.Close()
	}
	if errors.Is(context.Cause(ctx), errRestart) {
		return errRestart
	}
	return nil
}

// resetPassword forgets the password of the pages, for someone who lost it.
func resetPassword() error {
	if locked("LOGIN_PASSWORD") {
		return errors.New("the password is set by LOGIN_PASSWORD or LOGIN_PASSWORD_FILE: change it there")
	}
	s, err := loadSettings()
	if err != nil {
		return err
	}
	delete(s, "LOGIN_PASSWORD")
	if err := writeJSON(settingsFile(), s); err != nil {
		return err
	}
	fmt.Println("Password forgotten. Restart the container: its logs then give a code for the setup page, where you choose a new one.")
	return nil
}
