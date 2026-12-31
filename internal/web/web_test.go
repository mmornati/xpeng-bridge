package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/bridge"
	"github.com/mmornati/xpeng-bridge/internal/export"
	"github.com/mmornati/xpeng-bridge/internal/i18n"
	"github.com/mmornati/xpeng-bridge/internal/portal"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

// fake is an XPENG server that checks every signature and envelope.
type fake struct {
	t                       *testing.T
	pool                    [][]byte
	wrapped, device, tee    string
	slider, stale, dead     bool
	trusted                 bool // no captcha for this device
	refreshes, logins       int
	denied                  int    // code that refuses the software version
	messages                any    // vehicle messages
	none                    int    // code for no software update
	offered                 string // software update waiting
	access, refresh, secret string
}

func newFake(t *testing.T) *fake {
	b, err := os.ReadFile("../../testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct{ DeviceID, TeeID, WrappedLegacy string }
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	pool, err := xpeng.KeyPool(g.WrappedLegacy, g.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	return &fake{t: t, pool: pool, wrapped: g.WrappedLegacy, device: g.DeviceID, tee: g.TeeID, secret: "d0j2mgd15qqoblq2"}
}

func (f *fake) seal(s string) string {
	n := strings.Repeat("n", 36)
	v, err := xpeng.Authorization(f.tee, f.device, 1, f.pool[1], []byte(n+s), 2, 36, 1, make([]byte, 12))
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f *fake) tokens() map[string]any {
	f.access, f.refresh = "a"+time.Now().String(), "r"+time.Now().String()
	b, _ := json.Marshal(map[string]any{"uid": 42, "accessToken": f.seal(f.access), "refreshToken": f.seal(f.refresh)})
	return map[string]any{"sData": f.seal(string(b))}
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	h := map[string]string{}
	for k := range r.Header {
		h[k] = r.Header.Get(k)
	}
	if xpeng.Sign(f.secret, xpeng.Canonical(r.Method, string(body), h, r.URL.String())) != h["Xp-Signature"] {
		f.t.Errorf("%s: wrong signature", r.URL.Path)
	}
	out := func(status, code int, data any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "data": data, "msg": "test"})
	}
	if r.URL.Path == "/gateway/v1/secure/teeIndiv4OverseaApp" {
		out(200, 200, map[string]any{"teeId": f.tee, "secreteKey": f.wrapped, "version": 2})
		return
	}
	pt, n, err := xpeng.OpenEnvelope(h["Xp-Authorization"], f.pool)
	if err != nil {
		f.t.Errorf("%s: envelope: %v", r.URL.Path, err)
		return
	}
	head, ext, _ := strings.Cut(string(pt[n:]), "&")
	inner, _ := base64.StdEncoding.DecodeString(head)
	delete(h, "Xp-Authorization")
	if want := xpeng.Sign(f.secret, xpeng.Canonical(r.Method, string(body), h, r.URL.String())); !strings.Contains(string(inner), want) {
		f.t.Errorf("%s: wrong inner signature", r.URL.Path)
	}
	switch r.URL.Path {
	case "/sso/app/v7/email/getUserStateByEmail":
		w.Header().Set("Xp-Xid", "xid-1")
		out(200, 200, nil)
	case "/sso/app/v7/email/pwdLogin":
		f.logins++
		if h["Xp-Xid"] == "" || !strings.Contains(string(body), `\u003d\n"`) {
			f.t.Error("login lacks the xid or the app's password encoding")
		}
		if !f.trusted && (!f.slider || h["Xp-Ptoken"] != "guard") {
			out(200, 12040106, nil)
			return
		}
		f.stale, f.dead = false, false
		out(200, 200, f.tokens())
	case "/verification/app/v3/drag/validate":
		f.slider = strings.Contains(string(body), `"validate":"solved"`)
		out(200, 200, nil)
	case "/sso/app/v3/token/refresh":
		f.refreshes++
		if f.dead {
			out(401, 12010202, nil)
			return
		}
		if !strings.Contains(ext, "refreshToken="+f.refresh) {
			f.t.Error("a spent refresh token was used")
		}
		f.stale = false
		out(200, 200, f.tokens())
	case "/biz/v5/vehicle/v2/myVehicles":
		if f.stale || !strings.Contains(ext, "accessToken="+f.access+"&") {
			out(403, 12010101, nil)
			return
		}
		out(200, 200, map[string]any{"list": []any{map[string]string{"vin": "TESTVIN", "vehicleTypeCode": "F"}}})
	case "/ota/remote/v1/vehicle/getOsVersion":
		if r.Method != "GET" || r.URL.Query().Get("vin") != "TESTVIN" {
			f.t.Errorf("%s %s", r.Method, r.URL)
		}
		if f.denied != 0 {
			out(403, f.denied, nil)
			return
		}
		out(200, 200, map[string]string{"osVersion": "5.9.0", "osName": "XOS"})
	case "/ota/remote/v1/vehicle/getUpgradeInfo":
		if f.offered == "" {
			out(200, f.none, nil)
			return
		}
		out(200, 200, map[string]any{"upgradeId": 7, "osVersion": f.offered})
	case "/v3/app/notification/page":
		if strings.Contains(string(body), "XPMOBILE-VEH") && strings.Contains(string(body), `"uid":"42"`) {
			out(200, 200, f.messages)
			return
		}
		out(200, 200, []any{})
	default:
		f.t.Errorf("unexpected call to %s", r.URL.Path)
	}
}

func TestLoginRefreshAndExpiry(t *testing.T) {
	f := newFake(t)
	api := httptest.NewServer(f)
	defer api.Close()
	var saved xpeng.Session
	c, err := xpeng.NewClient(api.Client(), xpeng.Session{DeviceID: f.device}, func(s xpeng.Session) error { saved = s; return nil })
	if err != nil {
		t.Fatal(err)
	}
	c.Base = api.URL
	texts, err := i18n.Load("fr")
	if err != nil {
		t.Fatal(err)
	}
	done := 0
	page := httptest.NewServer((&Server{Live: true, Client: c, Email: "a@b.test", Password: "synthetic", PagePassword: "page-password", Texts: texts,
		Valid: c.LoggedIn, Done: func() { done++ },
		Readings: func() []bridge.Reading { return []bridge.Reading{{Path: "x.y", Raw: "<script>", Source: "car"}} }}).Handler())
	defer page.Close()

	call := func(path, pw, body string, header ...string) (int, string) {
		req, _ := http.NewRequest("POST", page.URL+path, bytes.NewBufferString(body))
		req.SetBasicAuth("x", pw)
		if len(header) > 0 {
			req.Header.Set(header[0], header[1])
		}
		r, err := page.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if code, _ := call("/api/start", "wrong", "{}"); code != 401 || f.logins != 0 {
		t.Fatal("the page works without its password")
	}
	if code, _ := call("/api/start", "page-password", "{}", "Sec-Fetch-Site", "cross-site"); code != 403 || f.logins != 0 {
		t.Fatal("another site can start a login")
	}
	if code, b := call("/api/start", "page-password", "{}"); code != 200 || !strings.Contains(b, xpeng.CaptchaID) {
		t.Fatalf("start: %d %s", code, b)
	}
	if code, b := call("/api/slider", "page-password", `{"validate":"solved"}`); code != 200 {
		t.Fatalf("slider: %d %s", code, b)
	}
	if code, b := call("/api/finish", "page-password", `{"guardian":"bad"}`); code != 502 || !strings.Contains(b, "captcha") || done != 0 {
		t.Fatalf("refused token: %d %s", code, b)
	}
	if code, b := call("/api/finish", "page-password", `{"guardian":"guard"}`); code != 200 || done != 1 {
		t.Fatalf("finish: %d %s", code, b)
	}
	if saved.UID != "42" || saved.LoginAt.IsZero() || saved.DeviceID != f.device {
		t.Fatalf("saved session: %+v", saved)
	}

	req, _ := http.NewRequest("GET", page.URL+"/data", nil)
	if r, err := page.Client().Do(req); err != nil || r.StatusCode != 401 {
		t.Fatal("the car's data is readable without the password")
	}
	req.SetBasicAuth("x", "page-password")
	r, err := page.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	if p := r.Header.Get("Content-Security-Policy"); strings.Contains(p, "script-src") || strings.Contains(p, "https:") ||
		!strings.Contains(string(b), "&lt;script&gt;") {
		t.Fatalf("data page: %s %s", p, b)
	}

	// A restart must keep the session, and a stale token must refresh once.
	for range 2 {
		if c, err = xpeng.NewClient(api.Client(), saved, func(s xpeng.Session) error { saved = s; return nil }); err != nil {
			t.Fatal(err)
		}
		c.Base, f.stale = api.URL, true
		before, login := f.refreshes, saved.LoginAt
		v, err := c.Vehicles()
		if err != nil || len(v) != 1 || v[0].VIN != "TESTVIN" {
			t.Fatalf("vehicles: %v %v", v, err)
		}
		if f.refreshes != before+1 || !saved.LoginAt.Equal(login) {
			t.Fatal("refresh count or login time is wrong")
		}
	}
	f.stale, f.dead = true, true
	logins := f.logins
	if _, err := c.Vehicles(); !errors.Is(err, xpeng.ErrLoginRequired) {
		t.Fatalf("a dead session gives %v", err)
	}
	if f.logins != logins {
		t.Fatal("reading the car sent the password")
	}

	// A session that ends is replaced once, unless XPENG wants a captcha.
	f.slider = false
	later := saved.LoginAt.Add(2 * time.Hour)
	if err := c.LoginAgain("a@b.test", "synthetic", saved.LoginAt.Add(time.Minute)); err == nil || f.logins != logins {
		t.Fatal("a session that has just started was replaced")
	}
	if err := c.LoginAgain("a@b.test", "synthetic", later); !errors.Is(err, xpeng.ErrCaptcha) || f.logins != logins+1 {
		t.Fatalf("captcha wanted: %v, %d logins", err, f.logins-logins)
	}
	if c, err = xpeng.NewClient(api.Client(), saved, func(s xpeng.Session) error { saved = s; return nil }); err != nil {
		t.Fatal(err)
	}
	c.Base, f.trusted = api.URL, true
	if err := c.LoginAgain("a@b.test", "synthetic", later.Add(time.Hour)); err == nil || f.logins != logins+1 {
		t.Fatal("a second attempt was made after a restart")
	}
	saved.RetryAt = time.Time{}
	if c, err = xpeng.NewClient(api.Client(), saved, func(s xpeng.Session) error { saved = s; return nil }); err != nil {
		t.Fatal(err)
	}
	c.Base = api.URL
	if err := c.LoginAgain("a@b.test", "synthetic", later); err != nil || saved.DeviceID != f.device {
		t.Fatalf("no captcha wanted: %v", err)
	}
	if v, err := c.Vehicles(); err != nil || len(v) != 1 {
		t.Fatalf("after the new login: %v %v", v, err)
	}
}

// Every text the script asks for must exist, and the page must carry them.
func TestPageTexts(t *testing.T) {
	texts, err := i18n.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	var js []byte
	for _, name := range []string{"page.js", "import.js", "history.js", "setup.js"} {
		b, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		js = append(js, b...)
	}
	asked := regexp.MustCompile(`'((?:import|check|setup|download|auto)_\w+)'|\bt\('(\w+)'`).FindAllStringSubmatch(string(js), -1)
	if len(asked) < 10 {
		t.Fatalf("only %d texts found in the script", len(asked))
	}
	for _, m := range asked {
		if texts.Page[m[1]+m[2]] == "" {
			t.Errorf("no text for %s", m[1]+m[2])
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.SetBasicAuth("x", "page-password")
	(&Server{Live: true, Texts: texts, PagePassword: "page-password"}).Handler().ServeHTTP(w, r)
	_, rest, _ := strings.Cut(w.Body.String(), `type="application/json">`)
	embedded, _, _ := strings.Cut(rest, "</script>")
	got := map[string]string{}
	if err := json.Unmarshal([]byte(embedded), &got); err != nil || got["done"] != texts.Page["done"] || !strings.Contains(w.Body.String(), `<html lang="en" dir="ltr">`) {
		t.Fatalf("page: %v\n%s", err, w.Body)
	}
}

func TestImport(t *testing.T) {
	texts, err := i18n.Load("fr")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Live: true, Texts: texts, PagePassword: "page-password"}
	h := s.Handler()
	call := func(method, path, pw, file string, header ...string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("file", "a.csv")
		_, _ = part.Write([]byte(file))
		_ = form.Close()
		r := httptest.NewRequest(method, path, &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.SetBasicAuth("x", pw)
		if len(header) > 0 {
			r.Header.Set(header[0], header[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const file = "timer,cdcu_totalodometer\n1795999980,33000\n"
	if w := call("GET", "/import", "page-password", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Sans base") || strings.Contains(w.Body.String(), `id="add"`) || strings.Contains(w.Body.String(), "history.js") {
		t.Fatalf("page without a database: %d %s", w.Code, w.Body)
	}
	if w := call("POST", "/api/import", "page-password", file); w.Code != 404 {
		t.Fatalf("import without a database: %d", w.Code)
	}
	if w := call("POST", "/api/check", "page-password", file); w.Code != 200 || !strings.Contains(w.Body.String(), `"working":1`) || strings.Contains(w.Body.String(), "33000") {
		t.Fatalf("check without a database: %d %s", w.Code, w.Body)
	}
	if w := call("POST", "/api/check", "wrong", file); w.Code != 401 {
		t.Fatal("a check works without the password")
	}
	imports := 0
	s.Import = func(context.Context, *export.Data) (export.Summary, error) {
		imports++
		return export.Summary{Added: 3, Points: 12}, nil
	}
	w := call("GET", "/import", "page-password", "")
	if p := w.Header().Get("Content-Security-Policy"); strings.Contains(p, "https:") || !strings.Contains(p, "script-src 'self'") || !strings.Contains(w.Body.String(), `id="files"`) {
		t.Fatalf("page: %s %s", p, w.Body)
	}
	if w := call("POST", "/api/import", "wrong", file); w.Code != 401 || imports != 0 {
		t.Fatal("an import works without the password")
	}
	if w := call("POST", "/api/import", "page-password", file, "Sec-Fetch-Site", "cross-site"); w.Code != 403 || imports != 0 {
		t.Fatal("another site can import")
	}
	if w := call("POST", "/api/import", "page-password", "timer\nyesterday\n"); w.Code != 400 || imports != 0 {
		t.Fatalf("a wrong file: %d %s", w.Code, w.Body)
	}
	if w := call("POST", "/api/import", "page-password", file); w.Code != 200 || imports != 1 || !strings.Contains(w.Body.String(), `"added":3`) {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
}

func TestDownload(t *testing.T) {
	texts, err := i18n.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Texts: texts, PagePassword: "page-password"}
	h := s.Handler()
	call := func(query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/download?"+query, nil)
		r.SetBasicAuth("x", "page-password")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("from=2026-12-01&to=2026-12-01"); w.Code != 404 {
		t.Errorf("without a database: %d", w.Code)
	}
	var asked time.Duration
	var fail error
	s.Download = func(_ context.Context, from, to time.Time) (io.ReadCloser, error) {
		asked = to.Sub(from)
		return io.NopCloser(strings.NewReader("a,b\n")), fail
	}
	if w := call("from=2026-12-01&to=2026-12-02"); w.Code != 200 || w.Body.String() != "a,b\n" || asked != 48*time.Hour-time.Second ||
		!strings.Contains(w.Header().Get("Content-Disposition"), "xpeng-2026-12-01-2026-12-02.csv") {
		t.Errorf("two days: %d %s %v", w.Code, w.Body, asked)
	}
	for _, query := range []string{"", "from=2026-12-02&to=2026-12-01", "from=x&to=2026-12-01"} {
		if w := call(query); w.Code != 400 {
			t.Errorf("%q: %d", query, w.Code)
		}
	}
	fail = export.ErrNoData
	if w := call("from=2026-12-01&to=2026-12-01"); w.Code != 404 {
		t.Errorf("nothing there: %d", w.Code)
	}
}

func TestExportsAlone(t *testing.T) {
	texts, err := i18n.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	h := (&Server{Texts: texts, PagePassword: "page-password"}).Handler()
	call := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.SetBasicAuth("x", "page-password")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/"); w.Code != 303 || w.Header().Get("Location") != "/import" {
		t.Errorf("first page: %d", w.Code)
	}
	if w := call("GET", "/import"); w.Code != 200 || strings.Contains(w.Body.String(), `href="/"`) || strings.Contains(w.Body.String(), "<summary>"+texts.Page["share_how"]) {
		t.Errorf("import page: %d %s", w.Code, w.Body)
	}
	for _, path := range []string{"GET /data", "GET /api/fields", "GET /api/status", "POST /api/start", "POST /api/finish", "POST /api/ask-full"} {
		method, path, _ := strings.Cut(path, " ")
		if w := call(method, path); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestAutomaticExport(t *testing.T) {
	texts, err := i18n.Load("fr")
	if err != nil {
		t.Fatal(err)
	}
	const cookie = "0123456789abcdef0123456789abcdef"
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("wasxid-xp_website_oversea"); err != nil || c.Value != cookie {
			_, _ = w.Write([]byte(`{"code":12150008,"data":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":2000,"data":{"vehicles":[{"vin":"TESTVIN","vinToken":"token"}]}}`))
	}))
	defer site.Close()
	s := &Server{Live: true, Texts: texts, PagePassword: "page-password"}
	h := s.Handler()
	call := func(method, path, body string, header ...string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.SetBasicAuth("x", "page-password")
		if len(header) > 0 {
			r.Header.Set(header[0], header[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := call("GET", "/api/export", ""); code != 404 {
		t.Fatalf("without a database: %d", code)
	}
	s.Portal = portal.New(portal.State{})
	s.Portal.Site = site.URL
	s.Portal.Save = func(portal.State) error { return nil }
	good := `{"cookie":"` + cookie + `"}`
	if code, _ := call("POST", "/api/export", good, "Sec-Fetch-Site", "cross-site"); code != 403 || s.Portal.Status().On {
		t.Fatal("another site can connect")
	}
	if code, body := call("POST", "/api/export", `{"cookie":"no"}`); code != 502 || !strings.Contains(body, texts.Page["auto_wrong_cookie"]) {
		t.Errorf("not a cookie: %d %s", code, body)
	}
	if code, body := call("POST", "/api/export", `{"cookie":"ffffffffffffffffffffffffffffffff"}`); code != 502 || !strings.Contains(body, "n’accepte pas cette session") || s.Portal.Status().On {
		t.Errorf("an old cookie: %d %s", code, body)
	}
	if code, body := call("POST", "/api/export", good); code != 200 || !strings.Contains(body, `"on":true`) || strings.Contains(body, cookie) {
		t.Errorf("connect: %d %s", code, body)
	}
	if code, body := call("POST", "/api/export/off", "{}"); code != 200 || !strings.Contains(body, `"on":false`) {
		t.Errorf("turn off: %d %s", code, body)
	}
}

func TestSoftware(t *testing.T) {
	f := newFake(t)
	f.trusted = true
	api := httptest.NewServer(f)
	defer api.Close()
	c, err := xpeng.NewClient(api.Client(), xpeng.Session{DeviceID: f.device}, func(xpeng.Session) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	c.Base = api.URL
	if err := c.Login("a@b.test", "synthetic", ""); err != nil {
		t.Fatal(err)
	}
	car := xpeng.Vehicle{VIN: "TESTVIN"}
	for _, f.none = range []int{14000002, 14000027} {
		if s, err := c.Software(car); err != nil || s.Version != "5.9.0" || s.Latest != "5.9.0" {
			t.Fatalf("up to date, code %d: %+v %v", f.none, s, err)
		}
	}
	f.offered = "5.10.0"
	if s, err := c.Software(car); err != nil || s.Version != "5.9.0" || s.Latest != "5.10.0" {
		t.Fatalf("update waiting: %+v %v", s, err)
	}
	// XPENG can refuse this to a shared account with any code: the session stays.
	for _, f.denied = range []int{5000000, 12010101, 12110009} {
		_, err := c.Software(car)
		if err == nil || errors.Is(err, xpeng.ErrLoginRequired) || strings.Contains(err.Error(), "TESTVIN") || f.refreshes != 0 {
			t.Fatalf("refused with %d: %v, %d refreshes", f.denied, err, f.refreshes)
		}
		if _, err := c.Vehicles(); err != nil {
			t.Fatalf("after a refusal with %d: %v", f.denied, err)
		}
	}
}

func TestMessages(t *testing.T) {
	f := newFake(t)
	f.trusted = true
	api := httptest.NewServer(f)
	defer api.Close()
	c, err := xpeng.NewClient(api.Client(), xpeng.Session{DeviceID: f.device}, func(xpeng.Session) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	c.Base = api.URL
	if err := c.Login("a@b.test", "synthetic", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListMessages(); err == nil {
		t.Fatal("messages without a client for them")
	}
	c.Messages, c.MessagesBase = api.Client(), api.URL
	if list, err := c.ListMessages(); err != nil || len(list) != 0 {
		t.Fatalf("no message: %v %v", list, err)
	}
	f.messages = []map[string]any{
		{"id": "2", "createTime": "2026-10-27 10:05:20.0000", "messageContent": `{"msgContent":{"title":"T","description":"<p>a &amp; b<br/>c</p><p class=\"x\">d</p>"}}`},
		{"id": "1", "createTime": "2026-10-26 10:05:20.0000", "messageContent": "not JSON"},
	}
	list, err := c.ListMessages()
	if err != nil || len(list) != 2 {
		t.Fatalf("messages: %v %v", list, err)
	}
	if list[0].Text != "not JSON" || list[1] != (xpeng.Message{ID: "2", Category: "XPMOBILE-VEH", Time: "2026-10-27 10:05:20", Title: "T", Text: "a & b\nc\nd"}) {
		t.Fatalf("messages: %+v", list)
	}
}
