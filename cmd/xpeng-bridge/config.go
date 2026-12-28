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
	Heartbeat                           bool   // with follow, keep the stream open between two requests
	VMURL                               string
	ExportLocale                        string
	Cloud, Parked, Active               time.Duration
	Zone                                *time.Location // the car's
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

const minPassword = 12

var errDatabaseURL = errors.New("VM_URL must look like http://192.168.1.10:8428")

func checkDatabaseURL(base string) error {
	if u, err := url.Parse(base); base != "" && (err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https") {
		return errDatabaseURL
	}
	return nil
}

// checkCertificate reports a certificate that the live data needs and cannot use.
func (c config) checkCertificate() error {
	if !c.Live {
		return nil
	}
	_, err := xpeng.TLSConfig(c.CertDir, "")
	return err
}

// config reads the environment, then the saved settings.
func (s settings) config() (c config, err error) {
	var errs []error
	read := func(name string, required bool) string {
		v, err := s.secret(name)
		if err == nil && v == "" && required {
			err = fmt.Errorf("%s or %s_FILE is required", name, name)
		}
		errs = append(errs, err)
		return v
	}
	every := func(name, def string, least time.Duration) time.Duration {
		d, err := time.ParseDuration(s.get(name, def))
		if err == nil && d < least {
			err = fmt.Errorf("%s must be at least %s", name, least)
		}
		errs = append(errs, err)
		return d
	}
	c = config{
		Email: read("XPENG_EMAIL", false), Password: read("XPENG_PASSWORD", false), PagePassword: read("LOGIN_PASSWORD", true),
		VIN:     strings.ToUpper(s.get("XPENG_VIN", "")),
		MQTTURL: s.get("MQTT_URL", ""), MQTTUser: s.get("MQTT_USER", ""), MQTTPassword: read("MQTT_PASSWORD", false),
		ID: s.get("MQTT_DEVICE_ID", "car"), DataDir: dataDir(),
		VMURL: s.get("VM_URL", ""), ExportLocale: s.get("EXPORT_LOCALE", "fr-FR"),
		Listen: env("LISTEN", ":8080"), CarMQTT: s.get("CAR_MQTT", "off"),
		Cloud:  every("POLL_CLOUD", "5m", time.Minute),
		Parked: every("POLL_PARKED", "1h", 10*time.Minute), Active: every("POLL_ACTIVE", "1m", 30*time.Second),
	}
	c.CertDir, _ = certDir()
	c.Live = c.Email != "" || c.Password != ""
	if c.Live && (c.Email == "" || c.Password == "") {
		errs = append(errs, errors.New("XPENG_EMAIL and XPENG_PASSWORD go together: set both, or neither to only use exports"))
	}
	if !c.Live && c.VMURL == "" {
		errs = append(errs, errors.New("nothing to do: set VM_URL to add exports from XPENG, or XPENG_EMAIL and XPENG_PASSWORD to read the car"))
	}
	c.Texts, err = i18n.Load(s.get("LANGUAGE", "en"))
	errs = append(errs, err)
	if len(c.PagePassword) > 0 && len(c.PagePassword) < minPassword {
		errs = append(errs, fmt.Errorf("LOGIN_PASSWORD must have at least %d characters", minPassword))
	}
	errs = append(errs, checkDatabaseURL(c.VMURL))
	if !regexp.MustCompile(`^[a-z]{2}-[A-Z]{2}$`).MatchString(c.ExportLocale) {
		errs = append(errs, errors.New("EXPORT_LOCALE must look like fr-FR"))
	}
	if !slices.Contains([]string{"off", "listen", "query", "follow"}, c.CarMQTT) {
		errs = append(errs, errors.New("CAR_MQTT must be off, listen, query or follow"))
	}
	switch beat := s.get("CAR_HEARTBEAT", "off"); {
	case beat != "on" && beat != "off":
		errs = append(errs, errors.New("CAR_HEARTBEAT must be on or off"))
	case beat == "on" && c.CarMQTT != "follow":
		errs = append(errs, errors.New("CAR_HEARTBEAT needs CAR_MQTT=follow"))
	default:
		c.Heartbeat = beat == "on"
	}
	if strings.ContainsAny(c.ID, "/+# ") {
		errs = append(errs, errors.New("MQTT_DEVICE_ID must not contain / + # or spaces"))
	}
	if c.Zone, err = time.LoadLocation(s.get("TZ", "Europe/Paris")); err != nil {
		errs = append(errs, errors.New("TZ must look like Europe/Paris"))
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
