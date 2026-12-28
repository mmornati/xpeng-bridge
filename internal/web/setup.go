package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/export"
	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

// started tells one run of the program from the next.
var started = strconv.FormatInt(time.Now().UnixNano(), 36)

// Setup reads and changes the settings.
type Setup interface {
	Current() (SetupState, error)
	// Problem says why the program does not run, if so.
	Problem() string
	// Save checks and writes a change.
	Save(SetupChange) error
	// Test tries the "database", the "broker" or the "certificate" of a change.
	Test(ctx context.Context, part string, change SetupChange) error
	// Restart starts the program again. It returns at once.
	Restart()
}

// SetupField is a setting as the page shows it. Value is empty for a password.
type SetupField struct {
	Name, Value string
	Set         bool
	Locked      bool // set by the environment
}

// SetupState is what the page shows.
type SetupState struct {
	Fields            map[string]SetupField
	Certificate       bool // there is one that can be read
	CertificateLocked bool // it is not one the page can replace
}

// SetupChange holds what the person changed: a name that is not there stays as it
// is, an empty value is forgotten.
type SetupChange struct {
	Values      map[string]string `json:"values"`
	Certificate map[string]string `json:"certificate"` // content, by name of the file
}

// languageNames are shown in the language itself.
var languageNames = map[string]string{
	"en": "English", "fr": "Français", "de": "Deutsch", "nl": "Nederlands", "sv": "Svenska", "da": "Dansk", "nb": "Norsk bokmål", "sk": "Slovenčina",
}

type option struct{ Value, Name string }

// setupField gives a template what one field needs: its texts, and either its
// options or an example.
func setupField(page map[string]string, f SetupField, key string, more any) map[string]any {
	kind := "text"
	if strings.HasSuffix(f.Name, "PASSWORD") {
		kind = "password"
	}
	m := map[string]any{"T": page, "F": f, "Label": page[key], "Help": page[key+"_help"], "Type": kind, "Example": "", "Options": nil}
	if example, ok := more.(string); ok {
		m["Example"] = example
	} else {
		m["Options"] = more
	}
	return m
}

// guess gives the texts in the first language of the browser that exists.
func (s *Server) guess(r *http.Request) i18n.Texts {
	if !s.GuessLanguage {
		return s.Texts
	}
	for _, tag := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		code, _, _ := strings.Cut(strings.TrimSpace(tag), ";")
		code, _, _ = strings.Cut(code, "-")
		if code == "no" {
			code = "nb"
		}
		if t, err := i18n.Load(strings.ToLower(code)); err == nil {
			return t
		}
	}
	return s.Texts
}

func (s *Server) setupRoutes(mux *http.ServeMux, show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /setup", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", importPolicy)
		state, err := s.Setup.Current()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		t := s.guess(r)
		var languages, streams []option
		for _, code := range i18n.Languages() {
			languages = append(languages, option{code, languageNames[code]})
		}
		for _, mode := range []string{"off", "listen", "query", "follow"} {
			streams = append(streams, option{mode, t.Page["setup_stream_"+mode]})
		}
		if f := state.Fields["LANGUAGE"]; f.Value == "" {
			f.Value = t.Code
			state.Fields["LANGUAGE"] = f
		}
		show(w, "setup.html", struct {
			SetupState
			Texts              i18n.Texts
			Languages, Streams []option
			Problem            string
			First              bool
		}{state, t, languages, streams, s.Setup.Problem(), s.SetupOnly})
	})
	read := func(w http.ResponseWriter, r *http.Request) (c SetupChange, ok bool) {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&c); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return c, false
		}
		return c, true
	}
	mux.HandleFunc("POST /api/setup/test/{part}", func(w http.ResponseWriter, r *http.Request) {
		c, ok := read(w, r)
		if !ok {
			return
		}
		if err := s.Setup.Test(r.Context(), r.PathValue("part"), c); err != nil {
			reply(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		reply(w, http.StatusOK, map[string]string{})
	})
	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		c, ok := read(w, r)
		if !ok {
			return
		}
		done, ok := export.Begin() // a restart would cut an import
		if !ok {
			reply(w, http.StatusConflict, map[string]string{"error": s.Texts.Page["import_busy"]})
			return
		}
		defer done()
		if err := s.Setup.Save(c); err != nil {
			slog.Warn("settings not saved", "error", err)
			reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		reply(w, http.StatusOK, map[string]string{"started": started})
		s.Setup.Restart()
	})
}
