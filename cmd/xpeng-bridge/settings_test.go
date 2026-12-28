package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/bridge"
	"github.com/mmornati/xpeng-bridge/internal/web"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

// clean gives an empty data folder and an environment without settings.
func clean(t *testing.T) (dir string) {
	t.Helper()
	for _, name := range pageFields {
		t.Setenv(name, "")
		t.Setenv(name+"_FILE", "")
	}
	dir = t.TempDir()
	t.Setenv("DATA_DIR", dir)
	t.Setenv("CERT_DIR", "")
	return dir
}

func certificate(t *testing.T) map[string]string {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	sec1, _ := x509.MarshalECPrivateKey(key)
	c := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	return map[string]string{"ca-chain.crt": c, "client-cert-0.pem": c, "client-key.pem": string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: sec1}))}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

type logs struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// From nothing: the code in the logs, the page, then the program with its settings.
func TestFirstStart(t *testing.T) {
	dir := clean(t)
	addr := freeAddress(t)
	t.Setenv("LISTEN", addr)
	out := &logs{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(out, nil)))
	defer slog.SetDefault(before)

	_, problem := (settings{}).config()
	ended := make(chan error, 1)
	go func() { ended <- serveSetup(t.Context(), settings{}, problem) }()
	call := func(method, path, password, body string) (int, string) {
		t.Helper()
		var resp *http.Response
		var err error
		for range 100 {
			req, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
			req.SetBasicAuth("x", password)
			if resp, err = http.DefaultClient.Do(req); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, body := call("GET", "/", "", ""); code != 401 || !strings.Contains(body, "logs") {
		t.Fatalf("no code asked for: %d %s", code, body)
	}
	m := regexp.MustCompile(`code=(\w{12})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no code in the logs: %s", out)
	}
	if code, body := call("GET", "/", m[1], ""); code != 200 || !strings.Contains(body, `id="setup"`) || strings.Contains(body, "class=\"problem\"") {
		t.Fatalf("setup page: %d %s", code, body)
	}
	if code, body := call("GET", "/import", m[1], ""); code != 200 || !strings.Contains(body, `id="check"`) || strings.Contains(body, `id="add"`) {
		t.Fatalf("no check before the settings: %d %s", code, body)
	}
	if code, body := call("POST", "/api/check", m[1], ""); code != 400 { // no files, but it answers
		t.Fatalf("check before the settings: %d %s", code, body)
	}
	if code, _ := call("POST", "/api/import", m[1], ""); code == 200 {
		t.Fatal("an import before the settings")
	}
	if code, body := call("POST", "/api/setup", m[1], `{"values":{"LOGIN_PASSWORD":"short"}}`); code != 400 || !strings.Contains(body, "12") || !strings.Contains(body, "nothing to do") {
		t.Fatalf("incomplete settings: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); err == nil {
		t.Fatal("wrong settings were saved")
	}
	if code, body := call("POST", "/api/setup", m[1], `{"values":{"LOGIN_PASSWORD":"page-password","VM_URL":"http://127.0.0.1:1","TZ":"Europe/Rome"}}`); code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}
	if err := <-ended; !errors.Is(err, errRestart) {
		t.Fatalf("no restart: %v", err)
	}
	if strings.Contains(out.String(), "page-password") {
		t.Error("the password is in the logs")
	}
	if i, err := os.Stat(filepath.Join(dir, "settings.json")); err != nil || i.Mode().Perm() != 0o600 {
		t.Fatalf("settings readable by others: %v", err)
	}

	s, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.config()
	if err != nil || c.VMURL != "http://127.0.0.1:1" || c.Zone.String() != "Europe/Rome" || c.Live {
		t.Fatalf("%v %+v", err, c)
	}
	go func() { ended <- run(t.Context(), c) }()
	if code, _ := call("GET", "/import", m[1], ""); code != 401 {
		t.Errorf("the code still works: %d", code)
	}
	if code, body := call("GET", "/setup", "page-password", ""); code != 200 || strings.Contains(body, "page-password") {
		t.Errorf("setup page of a running program: %d", code)
	}
	if code, body := call("POST", "/api/setup", "page-password", `{"values":{"LANGUAGE":"fr"}}`); code != 200 {
		t.Errorf("second change: %d %s", code, body)
	}
	if err := <-ended; !errors.Is(err, errRestart) {
		t.Fatalf("no second restart: %v", err)
	}
	if s, _ := loadSettings(); s["LANGUAGE"] != "fr" || s["LOGIN_PASSWORD"] != "page-password" {
		t.Error("a change lost what was saved")
	}
}

func TestSettings(t *testing.T) {
	dir := clean(t)
	u := &setup{}
	save := func(certificate map[string]string, values ...string) error {
		c := web.SetupChange{Values: map[string]string{}, Certificate: certificate}
		for i := 0; i < len(values); i += 2 {
			c.Values[values[i]] = values[i+1]
		}
		return u.Save(c)
	}
	account := []string{"LOGIN_PASSWORD", "page-password", "XPENG_EMAIL", " a@b.test ", "XPENG_PASSWORD", "secret "}
	if err := save(nil, account...); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("an account without a certificate: %v", err)
	}
	files := certificate(t)
	if err := save(map[string]string{"client-key.pem": files["client-key.pem"]}, account...); err == nil {
		t.Fatal("one file of three was accepted")
	}
	if err := save(map[string]string{"ca-chain.crt": "x", "client-cert-0.pem": "x", "client-key.pem": "x"}, account...); err == nil {
		t.Fatal("a wrong certificate was accepted")
	}
	if err := save(files, account...); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".certs-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	s, _ := loadSettings()
	if c, err := s.config(); err != nil || !c.Live || c.Email != "a@b.test" || c.Password != "secret " || c.checkCertificate() != nil {
		t.Fatalf("%v %+v", err, c)
	}
	state, err := u.Current()
	if err != nil || !state.Certificate || !state.Fields["XPENG_PASSWORD"].Set || state.Fields["XPENG_PASSWORD"].Value != "" || state.Fields["XPENG_EMAIL"].Value != "a@b.test" {
		t.Fatalf("%v %+v", err, state)
	}
	if err := save(nil, "DATA_DIR", "/tmp"); err == nil {
		t.Error("a setting that is not on the page was accepted")
	}

	t.Setenv("XPENG_EMAIL", "env@b.test")
	if s, _ := loadSettings(); s.get("XPENG_EMAIL", "") != "env@b.test" {
		t.Error("the environment does not win")
	}
	if err := save(nil, "XPENG_EMAIL", "c@b.test"); err == nil {
		t.Error("a setting of the environment was changed")
	}
	t.Setenv("XPENG_EMAIL", "")
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XPENG_PASSWORD_FILE", empty)
	if v, err := s.secret("XPENG_PASSWORD"); err != nil || v != "secret " {
		t.Errorf("an empty secret file hides the saved one: %q %v", v, err)
	}

	if err := save(nil, "XPENG_EMAIL", "", "XPENG_PASSWORD", "", "VM_URL", "http://127.0.0.1:8428"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(settingsFile()); strings.Contains(string(b), "XPENG") {
		t.Errorf("a part turned off is still there: %s", b)
	}
	if err := resetPassword(); err != nil {
		t.Fatal(err)
	}
	if s, _ := loadSettings(); s["LOGIN_PASSWORD"] != "" || s["VM_URL"] == "" {
		t.Errorf("after a forgotten password: %d settings", len(s))
	}
}

func TestDatabaseTest(t *testing.T) {
	answer := `{"status":"success"}`
	db := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, answer) }))
	defer db.Close()
	if err := testDatabase(t.Context(), db.URL+"/"); err != nil {
		t.Error(err)
	}
	answer = "<html>"
	for _, base := range []string{db.URL, "", "file:///etc", "http://127.0.0.1:1"} {
		if testDatabase(t.Context(), base) == nil {
			t.Errorf("%q accepted", base)
		}
	}
}

// Another account must not go on with the session of the first one.
func TestAccountChanged(t *testing.T) {
	dir := clean(t)
	certs := filepath.Join(dir, "certs")
	if err := os.Mkdir(certs, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range certificate(t) {
		if err := os.WriteFile(filepath.Join(certs, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := store(filepath.Join(dir, "session.json"))
	device := xpeng.NewDeviceID()
	if err := st.save(xpeng.Session{DeviceID: device, UID: "42"}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ email, uid string }{{"a@b.test", "42"}, {"A@b.test", "42"}, {"c@b.test", ""}} {
		if _, err := newLive(config{DataDir: dir, CertDir: certs, Email: step.email}, &bridge.Bridge{}, &web.Server{}); err != nil {
			t.Fatal(err)
		}
		if s, err := st.load(); err != nil || s.DeviceID != device || s.UID != step.uid {
			t.Errorf("%s: %v %+v", step.email, err, s)
		}
	}
}
