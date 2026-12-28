package portal

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/export"
)

const good = "0123456789abcdef0123456789abcdef"

// site is a stand-in for XPENG's website and for the server of the files.
type site struct {
	t        *testing.T
	session  string // the cookie it accepts
	renewed  string // the one it then gives
	status   string // of the request
	limited  bool
	broken   bool // the file cannot be read
	down     int  // answers 502 this many times
	submits  []map[string]any
	files    int
	requests int
	fileHost string
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.requests++
	reply := func(code int, data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": "test", "data": data})
	}
	if s.down > 0 {
		s.down--
		w.WriteHeader(http.StatusBadGateway)
		reply(502, nil)
		return
	}
	if !strings.Contains(r.Header.Get("Accept"), "*/*") { // as the real one does
		w.WriteHeader(http.StatusBadGateway)
		reply(502, nil)
		return
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value != s.session {
		w.WriteHeader(http.StatusBadRequest)
		reply(codeSignedOut, map[string]any{"authUrl": "x"})
		return
	}
	if s.renewed != "" {
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: s.renewed})
		s.session = s.renewed
	}
	body := map[string]any{}
	redirect := r.URL.Query().Get("frontRedirect")
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&body)
		redirect, _ = body["frontRedirect"].(string)
	}
	if !strings.HasSuffix(redirect, "/fr/data-act/my-data") || r.Header.Get("country") != "FR" || r.Header.Get("language") != "fr-FR" || r.Header.Get("timezone") == "" {
		s.t.Errorf("%s: redirect %q, headers %v", r.URL.Path, redirect, r.Header)
	}
	switch r.Method + " " + strings.TrimPrefix(r.URL.Path, api) {
	case "GET vehicles":
		reply(codeOK, map[string]any{"boundStatus": "OK", "vehicles": []any{map[string]any{"vin": "TESTVIN", "vinToken": "token"}}})
	case "POST submit":
		if s.limited {
			reply(codeLimit, nil)
			return
		}
		s.submits = append(s.submits, body)
		reply(codeOK, map[string]any{"recordNo": "R1"})
	case "GET recentActivities":
		reply(codeOK, []any{map[string]any{"recordNo": "R0", "status": "FAILED"}, map[string]any{"recordNo": "R1", "status": s.status}})
	case "GET url/R1":
		reply(codeOK, map[string]any{"downloadUrl": s.fileHost + "/file?signature=secret", "fileName": "x.zip"})
	default:
		s.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}
}

func (s *site) file(w http.ResponseWriter, r *http.Request) {
	s.files++
	if r.Header.Get("Cookie") != "" {
		s.t.Error("the server of the files got the session")
	}
	if s.broken {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	z := zip.NewWriter(w)
	f, _ := z.Create("a.csv")
	_, _ = io.WriteString(f, "timer,cdcu_totalodometer\n1795999980,33000\n")
	_ = z.Close()
}

func setup(t *testing.T) (*site, *Portal, *State, *int) {
	s := &site{t: t, session: good, status: "PENDING"}
	web := httptest.NewTLSServer(s)
	files := httptest.NewTLSServer(http.HandlerFunc(s.file))
	t.Cleanup(web.Close)
	t.Cleanup(files.Close)
	s.fileHost = files.URL
	saved, imports := &State{}, new(int)
	p := New(State{})
	p.Pause = 0
	p.Site, p.Web, p.Files = web.URL, web.Client(), files.Client()
	p.Save = func(s State) error { *saved = s; return nil }
	p.Import = func(context.Context, *export.Data) (export.Summary, error) {
		*imports++
		return export.Summary{Added: 1, Points: 7}, nil
	}
	return s, p, saved, imports
}

func TestAWeek(t *testing.T) {
	s, p, saved, imports := setup(t)
	now := time.Now()
	if p.step(t.Context(), now); s.requests != 0 {
		t.Fatal("something was sent before anyone connected")
	}
	if err := p.Connect(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	s.renewed = "fedcba9876543210fedcba9876543210"
	if d := p.step(t.Context(), now); d != look || len(s.submits) != 1 || !p.Status().Waiting {
		t.Fatalf("first request: %v, %v, %+v", d, s.submits, p.Status())
	}
	if b := s.submits[0]; b["vin"] != "token" || b["timeRange"] != 30.0 || len(b["dataClusters"].([]any)) != 6 {
		t.Errorf("request: %v", b)
	}
	if saved.Cookies[sessionCookie] != s.renewed || saved.Record != "R1" {
		t.Errorf("saved: %+v", saved)
	}
	// A restart in the middle does not ask again
	restarted := New(*saved)
	restarted.Site, restarted.Web, restarted.Files, restarted.Save, restarted.Import = p.Site, p.Web, p.Files, p.Save, p.Import
	p = restarted
	if d := p.step(t.Context(), now.Add(look)); d != look || *imports != 0 {
		t.Fatalf("still being prepared: %v", d)
	}
	s.status = "AVAILABLE"
	p.step(t.Context(), now.Add(2*look))
	if got := p.Status(); *imports != 1 || got.Waiting || got.Points != 7 || got.Error != "" || got.ImportedAt.IsZero() {
		t.Fatalf("import: %d, %+v", *imports, got)
	}
	if p.step(t.Context(), now.Add(3*again)); len(s.submits) != 1 {
		t.Fatal("asked again too early")
	}
	if p.step(t.Context(), now.Add(every)); len(s.submits) != 2 || s.submits[1]["timeRange"] != 14.0 {
		t.Fatalf("a week later: %v", s.submits)
	}
	b, _ := json.Marshal(p.Status())
	if bytes.Contains(b, []byte(s.session)) {
		t.Error("the status shows the session")
	}
}

func TestTheSessionEnds(t *testing.T) {
	s, p, saved, _ := setup(t)
	now := time.Now()
	if err := p.Connect(t.Context(), "Cookie: a={\"b\": 1}; wasxuid=1; "+sessionCookie+"="+good); err != nil || len(saved.Cookies) != 2 {
		t.Fatalf("%v, %d cookies", err, len(saved.Cookies))
	}
	p.step(t.Context(), now)
	s.session = "another"
	p.step(t.Context(), now.Add(look))
	if !p.Status().SignedOut || !saved.SignedOut {
		t.Fatalf("the end was not seen: %+v", p.Status())
	}
	before := s.requests
	if p.step(t.Context(), now.Add(again)); s.requests != before {
		t.Error("it goes on without a session")
	}
	if err := p.Connect(t.Context(), good); !errors.Is(err, ErrSignedOut) || !p.Status().SignedOut {
		t.Errorf("an old cookie: %v", err)
	}
	s.session, s.status = good, "AVAILABLE"
	if err := p.Connect(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	if p.step(t.Context(), now.Add(again)); len(s.submits) != 1 || p.Status().ImportedAt.IsZero() {
		t.Errorf("the request under way was not taken up again: %+v", p.Status())
	}
	if err := p.Disconnect(); err != nil || len(saved.Cookies) != 0 || p.Status().On {
		t.Error("the session was not forgotten")
	}
}

func TestFailures(t *testing.T) {
	s, p, _, imports := setup(t)
	now := time.Now()
	if err := p.Connect(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	s.limited = true
	p.step(t.Context(), now)
	if p.step(t.Context(), now.Add(retry)); len(s.submits) != 0 {
		t.Fatal("asked again the same day")
	}
	s.limited = false
	now = now.Add(again)
	p.step(t.Context(), now)
	if len(s.submits) != 1 {
		t.Fatalf("not asked again the next day: %+v", p.Status())
	}
	s.status, s.broken = "AVAILABLE", true
	if d := p.step(t.Context(), now.Add(look)); d != retry || !strings.Contains(p.Status().Error, "403") || strings.Contains(p.Status().Error, "secret") {
		t.Errorf("a file that is refused: %v %+v", d, p.Status())
	}
	if p.step(t.Context(), now.Add(patient+look)); p.Status().Waiting || *imports != 0 {
		t.Errorf("not given up: %+v", p.Status())
	}
	s.broken = false
	now = now.Add(patient + look + again)
	p.step(t.Context(), now)
	s.status = "FAILED"
	if p.step(t.Context(), now.Add(look)); p.Status().Waiting || len(s.submits) != 2 {
		t.Errorf("XPENG failed: %+v", p.Status())
	}
	// The address of a file gives access to it: no error may show it
	s.fileHost = "https://127.0.0.1:1"
	if _, err := p.download(t.Context(), "R1"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error: %v", err)
	}
	s.fileHost = "http://127.0.0.1:1"
	if _, err := p.download(t.Context(), "R1"); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("a file without TLS: %v", err)
	}
}

func TestTheWebsiteIsDown(t *testing.T) {
	s, p, _, _ := setup(t)
	s.down = 2
	if err := p.Connect(t.Context(), good); !errors.Is(err, ErrBroken) || p.Status().On {
		t.Errorf("down: %v", err)
	}
	s.down = 1
	if err := p.Connect(t.Context(), good); err != nil {
		t.Errorf("down once: %v", err)
	}
	s.down = 1
	if d := p.step(t.Context(), time.Now()); d != retry || p.Status().SignedOut || len(s.submits) != 0 {
		t.Errorf("down later: %v %+v", d, p.Status())
	}
}

func TestCookies(t *testing.T) {
	for _, text := range []string{"", "short", "a b" + good, good + "\nX-Other: 1", "other=" + good} {
		if c, err := parseCookies(text); err == nil {
			t.Errorf("%q accepted: %v", text, c)
		} else if strings.Contains(err.Error(), good) {
			t.Errorf("the error shows the value: %v", err)
		}
	}
}
