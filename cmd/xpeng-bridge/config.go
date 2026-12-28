package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/bridge"
	"github.com/mmornati/xpeng-bridge/internal/i18n"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

type config struct {
	Live                                bool // read the car through the app's API: needs an account and the certificate
	Email, Password, PagePassword, VIN  string
	MQTTURL, MQTTUser, MQTTPassword, ID string
	CertDir, DataDir, Listen            string
	Texts                               i18n.Texts
	CarMQTT                             string // off, listen, query or follow
	VMURL                               string
	ExportLocale                        string
	Cloud, Parked, Active               time.Duration
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// secret reads NAME_FILE, or NAME when there is no file.
func secret(name string) (string, error) {
	if p := os.Getenv(name + "_FILE"); p != "" {
		b, err := os.ReadFile(p)
		return strings.TrimRight(string(b), "\r\n"), err
	}
	return os.Getenv(name), nil
}

func loadConfig() (c config, err error) {
	var errs []error
	read := func(name string, required bool) string {
		v, err := secret(name)
		if err == nil && v == "" && required {
			err = fmt.Errorf("%s or %s_FILE is required", name, name)
		}
		errs = append(errs, err)
		return v
	}
	every := func(name, def string, least time.Duration) time.Duration {
		d, err := time.ParseDuration(env(name, def))
		if err == nil && d < least {
			err = fmt.Errorf("%s must be at least %s", name, least)
		}
		errs = append(errs, err)
		return d
	}
	c = config{
		Email: read("XPENG_EMAIL", false), Password: read("XPENG_PASSWORD", false), PagePassword: read("LOGIN_PASSWORD", true),
		VIN:     strings.ToUpper(os.Getenv("XPENG_VIN")),
		MQTTURL: os.Getenv("MQTT_URL"), MQTTUser: os.Getenv("MQTT_USER"), MQTTPassword: read("MQTT_PASSWORD", false),
		ID: env("MQTT_DEVICE_ID", "car"), CertDir: env("CERT_DIR", "/certs"), DataDir: env("DATA_DIR", "/data"),
		VMURL: os.Getenv("VM_URL"), ExportLocale: env("EXPORT_LOCALE", "fr-FR"),
		Listen: env("LISTEN", ":8080"), CarMQTT: env("CAR_MQTT", "off"),
		Cloud:  every("POLL_CLOUD", "5m", time.Minute),
		Parked: every("POLL_PARKED", "1h", 10*time.Minute), Active: every("POLL_ACTIVE", "1m", 30*time.Second),
	}
	c.Live = c.Email != "" || c.Password != ""
	if c.Live && (c.Email == "" || c.Password == "") {
		errs = append(errs, errors.New("XPENG_EMAIL and XPENG_PASSWORD go together: set both, or neither to only use exports"))
	}
	if !c.Live && c.VMURL == "" {
		errs = append(errs, errors.New("nothing to do: set VM_URL to add exports from XPENG, or XPENG_EMAIL and XPENG_PASSWORD to read the car"))
	}
	c.Texts, err = i18n.Load(env("LANGUAGE", "en"))
	errs = append(errs, err)
	if len(c.PagePassword) > 0 && len(c.PagePassword) < 12 {
		errs = append(errs, errors.New("LOGIN_PASSWORD must have at least 12 characters"))
	}
	if u, err := url.Parse(c.VMURL); c.VMURL != "" && (err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https") {
		errs = append(errs, errors.New("VM_URL must look like http://192.168.1.10:8428"))
	}
	if !regexp.MustCompile(`^[a-z]{2}-[A-Z]{2}$`).MatchString(c.ExportLocale) {
		errs = append(errs, errors.New("EXPORT_LOCALE must look like fr-FR"))
	}
	if !slices.Contains([]string{"off", "listen", "query", "follow"}, c.CarMQTT) {
		errs = append(errs, errors.New("CAR_MQTT must be off, listen, query or follow"))
	}
	if strings.ContainsAny(c.ID, "/+# ") {
		errs = append(errs, errors.New("MQTT_DEVICE_ID must not contain / + # or spaces"))
	}
	return c, errors.Join(errs...)
}

type store string

func (s store) load() (xpeng.Session, error) {
	var v xpeng.Session
	b, err := os.ReadFile(string(s))
	if errors.Is(err, os.ErrNotExist) {
		v.DeviceID = xpeng.NewDeviceID()
		return v, s.save(v)
	}
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	if err == nil && len(v.DeviceID) != 32 {
		err = errors.New("no device id in the saved session")
	}
	return v, err
}

func (s store) save(v xpeng.Session) error { return writeJSON(string(s), v) }

// writeJSON replaces the file in one step, so a crash cannot leave half of it.
func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// lastValues reads the saved values. Losing them is harmless, so any error
// only means starting empty.
func lastValues(path string) (v bridge.Snapshot) {
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("saved values ignored", "error", err)
		return bridge.Snapshot{}
	}
	return v
}
