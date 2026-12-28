// Package web serves the login page, the data read and the import of an export.
package web

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/bridge"
	"github.com/mmornati/xpeng-bridge/internal/export"
	"github.com/mmornati/xpeng-bridge/internal/i18n"
	"github.com/mmornati/xpeng-bridge/internal/portal"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

//go:embed page.html page.js style.css data.html import.html import.js history.js setup.html setup.js
var files embed.FS

// The captcha vendor's scripts run in this page, so the page holds no secret
// and the browser may only talk to the vendor and to us.
const vendor = "https://*.126.net https://*.127.net https://*.163.com https://*.163yun.com https://xp-static-eur.oss-eu-central-1.aliyuncs.com"
const policy = "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; " +
	"script-src 'self' 'unsafe-eval' " + vendor + "; connect-src 'self' " + vendor +
	"; img-src 'self' data: blob: " + vendor + "; media-src " + vendor + "; font-src data: " + vendor +
	"; style-src 'self' 'unsafe-inline' " + vendor

// The data page runs no script at all: it shows where the car is.
const dataPolicy = "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; style-src 'self'"

// The import page only runs our own script and only talks to us.
const importPolicy = dataPolicy + "; script-src 'self'; connect-src 'self'"

var pages = template.Must(template.New("").Option("missingkey=error").Funcs(template.FuncMap{
	"clock": func(t time.Time) string { return t.Local().Format("2006-01-02 15:04:05") },
	"field": setupField,
}).ParseFS(files, "page.html", "data.html", "import.html", "setup.html"))

// Server is the login page and its small API.
type Server struct {
	Client          *xpeng.Client
	Email, Password string
	PagePassword    string
	// Texts is the language of the pages.
	Texts i18n.Texts
	// Live is whether the car is read through the app's API. Without it there is
	// no login and no data page, and what follows until Done is not used.
	Live bool
	// Valid reports whether XPENG still accepts the session.
	Valid func() bool
	// Readings lists what has been read from the car.
	Readings func() []bridge.Reading
	// Ask sends the car one passive query.
	Ask func(time.Time) error
	// AskFull sends one query that can wake the car.
	AskFull func(time.Time) error
	// Done runs after a successful login.
	Done func()
	// Import adds an export from XPENG to the history, nil without a database.
	Import func(context.Context, *export.Data) (export.Summary, error)
	// Download gives the history between two times as CSV, nil without a database.
	Download func(ctx context.Context, from, to time.Time) (io.ReadCloser, error)
	// Portal asks XPENG for the exports, nil without a database.
	Portal *portal.Portal

	// Setup changes the settings. It may be nil.
	Setup Setup
	// SetupOnly serves only the settings, which the program waits for, and the check
	// of an export.
	SetupOnly bool
	// GuessLanguage shows the setup page in the browser's language.
	GuessLanguage bool

	mu sync.Mutex
}

func same(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// Handler returns the protected routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for path, name := range map[string]string{"GET /page.js": "page.js", "GET /style.css": "style.css", "GET /import.js": "import.js", "GET /history.js": "history.js", "GET /setup.js": "setup.js"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, files, name) })
	}
	show := func(w http.ResponseWriter, page string, data any) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pages.ExecuteTemplate(w, page, data); err != nil {
			slog.Warn("page not shown", "page", page, "error", err)
		}
	}
	if s.Setup != nil {
		s.setupRoutes(mux, show)
	}
	s.checkRoutes(mux, show)
	if s.SetupOnly {
		mux.Handle("GET /{$}", http.RedirectHandler("/setup", http.StatusSeeOther))
	} else {
		s.importRoutes(mux, show)
	}
	var csrf http.CrossOriginProtection
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/alive" { // tells the setup page that the program started again
			reply(w, http.StatusOK, map[string]string{"started": started})
			return
		}
		if _, pw, _ := r.BasicAuth(); !same(pw, s.PagePassword) {
			w.Header().Set("WWW-Authenticate", `Basic realm="xpeng-bridge"`)
			text := s.Texts.Page["password_needed"]
			if s.SetupOnly {
				text = s.guess(r).Page["setup_code"]
			}
			http.Error(w, text, http.StatusUnauthorized)
			return
		}
		csrf.Handler(mux).ServeHTTP(w, r)
	})
}

// checkRoutes adds what needs no settings: the page of the exports, which then only
// checks them.
func (s *Server) checkRoutes(mux *http.ServeMux, show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /import", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", importPolicy)
		show(w, "import.html", struct {
			Texts i18n.Texts
			Ready bool
			Live  bool
			Setup bool
		}{s.guess(r), s.Import != nil, s.Live, s.Setup != nil})
	})
	mux.HandleFunc("POST /api/check", s.checkExport)
}

func (s *Server) importRoutes(mux *http.ServeMux, show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("POST /api/import", s.addExport)
	mux.HandleFunc("GET /api/download", s.download)
	mux.HandleFunc("GET /api/export", s.automatic(nil))
	mux.HandleFunc("POST /api/export", s.automatic(func(r *http.Request, cookie string) error { return s.Portal.Connect(r.Context(), cookie) }))
	mux.HandleFunc("POST /api/export/off", s.automatic(func(*http.Request, string) error { return s.Portal.Disconnect() }))
	if s.Live {
		s.liveRoutes(mux, show)
	} else {
		mux.Handle("GET /{$}", http.RedirectHandler("/import", http.StatusSeeOther))
	}
}

// liveRoutes adds the login and what is read from the car.
func (s *Server) liveRoutes(mux *http.ServeMux, show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { show(w, "page.html", s.Texts) })
	mux.HandleFunc("GET /data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", dataPolicy)
		show(w, "data.html", struct {
			Texts    i18n.Texts
			Readings []bridge.Reading
		}{s.Texts, s.Readings()})
	})
	mux.Handle("GET /donnees", http.RedirectHandler("/data", http.StatusMovedPermanently)) // its first address
	mux.HandleFunc("GET /api/fields", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, s.Readings()) })
	for path, ask := range map[string]func(time.Time) error{"POST /api/ask": s.Ask, "POST /api/ask-full": s.AskFull} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if err := ask(time.Now()); err != nil {
				reply(w, 409, map[string]string{"error": err.Error()})
				return
			}
			reply(w, 200, map[string]string{})
		})
	}
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"connected": s.Valid(), "since": s.Client.Session().LoginAt})
	})
	mux.HandleFunc("POST /api/start", s.step(func(map[string]string) (any, error) {
		err := s.Client.Login(s.Email, s.Password, "")
		if errors.Is(err, xpeng.ErrCaptcha) {
			return map[string]string{"captchaId": xpeng.CaptchaID}, nil
		}
		return s.finished(err)
	}))
	mux.HandleFunc("POST /api/slider", s.step(func(in map[string]string) (any, error) {
		if in["validate"] == "" {
			return nil, errors.New("empty captcha answer")
		}
		return map[string]string{}, s.Client.SubmitSlider(in["validate"])
	}))
	mux.HandleFunc("POST /api/finish", s.step(func(in map[string]string) (any, error) {
		if in["guardian"] == "" {
			return nil, errors.New("empty token")
		}
		return s.finished(s.Client.Login(s.Email, s.Password, in["guardian"]))
	}))
}

const maxUpload = 1 << 30 // the unpacked files of 30 days are about 175 MB

// upload hands over the files that were sent. It says no while another one is read,
// and answers itself when something is wrong. The caller calls done at the end.
func (s *Server) upload(w http.ResponseWriter, r *http.Request, add func(name string, r io.Reader) error) (done func(), ok bool) {
	done, ok = export.Begin()
	if !ok {
		reply(w, http.StatusConflict, map[string]string{"error": s.guess(r).Page["import_busy"]})
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	parts, err := r.MultipartReader()
	for err == nil {
		var part *multipart.Part
		if part, err = parts.NextPart(); err == nil {
			err = add(part.FileName(), part) // in memory only: the files carry the VIN
		}
	}
	if err != io.EOF {
		slog.Warn("export not read", "error", err)
		reply(w, http.StatusBadRequest, map[string]string{"error": s.guess(r).Explain(err)})
		done()
		return nil, false
	}
	return done, true
}

// checkExport reports how well an export suits the program. Nothing is kept.
func (s *Server) checkExport(w http.ResponseWriter, r *http.Request) {
	check := &export.Check{}
	done, ok := s.upload(w, r, check.Add)
	if !ok {
		return
	}
	defer done()
	reply(w, http.StatusOK, check.Result())
}

func (s *Server) addExport(w http.ResponseWriter, r *http.Request) {
	refuse := func(code int, text string) { reply(w, code, map[string]string{"error": text}) }
	if s.Import == nil {
		refuse(http.StatusNotFound, s.Texts.Page["import_no_database"])
		return
	}
	data := &export.Data{}
	done, ok := s.upload(w, r, data.Add)
	if !ok {
		return
	}
	defer done()
	sum, err := s.Import(r.Context(), data)
	if err != nil {
		slog.Warn("export not added", "error", err)
		refuse(http.StatusBadGateway, s.Texts.Explain(err))
		return
	}
	slog.Info("export added", "stretches", sum.Added, "known", sum.Known, "points", sum.Points)
	reply(w, http.StatusOK, sum)
}

// download sends the history of whole days, both included.
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	if s.Download == nil {
		http.Error(w, s.Texts.Page["import_no_database"], http.StatusNotFound)
		return
	}
	from, err1 := time.ParseInLocation(time.DateOnly, r.FormValue("from"), time.Local)
	to, err2 := time.ParseInLocation(time.DateOnly, r.FormValue("to"), time.Local)
	if err1 != nil || err2 != nil || to.Before(from) {
		http.Error(w, s.Texts.Page["download_dates"], http.StatusBadRequest)
		return
	}
	body, err := s.Download(r.Context(), from, to.AddDate(0, 0, 1).Add(-time.Second))
	if errors.Is(err, export.ErrNoData) {
		http.Error(w, s.Texts.Page["download_nothing"], http.StatusNotFound)
		return
	}
	if err != nil {
		slog.Warn("history not downloaded", "error", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="xpeng-`+from.Format(time.DateOnly)+"-"+to.Format(time.DateOnly)+`.csv"`)
	if _, err := io.Copy(w, body); err != nil {
		if r.Context().Err() == nil { // not the person who stopped it
			slog.Warn("history cut while downloading", "error", err)
		}
		panic(http.ErrAbortHandler) // so that the browser does not take it for the whole file
	}
}

// automatic runs f, then answers with the state of the automatic exports.
func (s *Server) automatic(f func(r *http.Request, cookie string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Portal == nil {
			reply(w, http.StatusNotFound, map[string]string{"error": s.Texts.Page["import_no_database"]})
			return
		}
		if f != nil {
			var in struct {
				Cookie string `json:"cookie"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
				reply(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
				return
			}
			if err := f(r, in.Cookie); err != nil {
				text := err.Error()
				switch {
				case errors.Is(err, portal.ErrCookie):
					text = s.Texts.Page["auto_wrong_cookie"]
				case errors.Is(err, portal.ErrSignedOut):
					text = s.Texts.Page["auto_refused"]
				case errors.Is(err, portal.ErrBroken):
					text = strings.ReplaceAll(s.Texts.Page["auto_broken"], "{error}", err.Error())
				}
				reply(w, http.StatusBadGateway, map[string]string{"error": text})
				return
			}
		}
		reply(w, http.StatusOK, s.Portal.Status())
	}
}

func (s *Server) finished(err error) (any, error) {
	if err == nil {
		s.Done()
	}
	return map[string]string{}, err
}

func (s *Server) step(f func(map[string]string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		in := map[string]string{}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			reply(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		out, err := f(in)
		if err != nil {
			slog.Warn("login step failed", "step", r.URL.Path, "error", err)
			msg := strings.ReplaceAll(s.Texts.Page["refused"], "{error}", err.Error())
			if errors.Is(err, xpeng.ErrCaptcha) {
				msg = s.Texts.Page["captcha_again"]
			}
			reply(w, 502, map[string]string{"error": msg})
			return
		}
		reply(w, 200, out)
	}
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
