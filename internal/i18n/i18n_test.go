package i18n

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var placeholder = regexp.MustCompile(`\{\w+\}`)

func read(t *testing.T, lang string) (name string, sections map[string]map[string]string) {
	t.Helper()
	b, err := files.ReadFile(lang + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var texts Texts
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&texts); err != nil {
		t.Fatalf("%s: %v", lang, err)
	}
	return texts.Name, map[string]map[string]string{
		"fields": texts.Fields, "notes": texts.Notes, "values": texts.Values, "entities": texts.Entities, "page": texts.Page,
	}
}

func TestLanguagesMatchEnglish(t *testing.T) {
	_, en := read(t, "en")
	names := map[string]string{}
	for _, lang := range Languages() {
		name, got := read(t, lang)
		if name == "" || names[name] != "" {
			t.Errorf("%s: its name %q is empty or the one of %q", lang, name, names[name])
		}
		names[name] = lang
		for section, texts := range got {
			for key, text := range texts {
				want, ok := en[section][key]
				if !ok || text == "" {
					t.Errorf("%s: %s %s is empty or not in English", lang, section, key)
				}
				a, b := placeholder.FindAllString(text, -1), placeholder.FindAllString(want, -1)
				slices.Sort(a)
				slices.Sort(b)
				if !slices.Equal(a, b) {
					t.Errorf("%s: %s has %v, want %v", lang, key, a, b)
				}
			}
		}
		if page := got["page"]; len(page) > 0 && (page["lang"] != lang || page["dir"] != "ltr" && page["dir"] != "rtl") {
			t.Errorf("%s: its pages say lang %q and dir %q", lang, page["lang"], page["dir"])
		}
		for section, texts := range en {
			for key := range texts {
				if got[section][key] != "" {
					continue
				}
				if lang != "fr" && (section == "notes" || section == "page") {
					if len(got[section]) > 0 {
						t.Logf("%s: %s %s is shown in English", lang, section, key)
					}
					continue // the pages may stay in English
				}
				t.Errorf("%s: %s %s is missing", lang, section, key)
			}
		}
	}
}

func TestMatch(t *testing.T) {
	for header, want := range map[string]string{
		"fr-CA,en;q=0.8": "fr", "no": "nb", "nn-NO, en": "nb", "xx, de;q=0.5": "de", "SV-se": "sv", "xx": "", "": "",
	} {
		if got, ok := Match(header); got != want || ok != (want != "") {
			t.Errorf("Match(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestExplain(t *testing.T) {
	fr, err := Load("fr")
	if err != nil {
		t.Fatal(err)
	}
	short := Problem("password_short", "name", "LOGIN_PASSWORD", "count", "12")
	if got := short.Error(); got != "LOGIN_PASSWORD must have at least 12 characters" {
		t.Error(got)
	}
	wrapped := errors.Join(short, fmt.Errorf("%w: %w", Problem("not_export"), errors.New("line 3")))
	if got, want := fr.Explain(wrapped), "LOGIN_PASSWORD doit avoir au moins 12 caractères\nce n’est pas un export de XPENG: line 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if fr.Explain(nil) != "" {
		t.Error("no error has a text")
	}
}

func TestLoad(t *testing.T) {
	if _, err := Load("xx"); err == nil {
		t.Error("an unknown language was accepted")
	}
	fr, err := Load("fr")
	if err != nil {
		t.Fatal(err)
	}
	if fr.Value("charging") != "en charge" || fr.Value("WLTP") != "WLTP" || fr.Entity("soc", "charge.battery_soc") != "Batterie" ||
		fr.Entity("plugged", "calc.plugged") != "Câble" {
		t.Error("wrong texts")
	}
}

// The places that list the languages, so that a new one is not forgotten.
func TestLanguagesAreListed(t *testing.T) {
	for path, form := range map[string]string{
		"../../README.md":                              "`%s`",
		"../../docs/translations.md":                   "\n| `%s` |",
		"../../.github/ISSUE_TEMPLATE/translation.yml": " (%s)\n",
		"../../docs/images/languages.svg":              `data-lang="%s"`,
		"../../site/index.html":                        `data-lang="%s"`,
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, code := range Languages() {
			if want := fmt.Sprintf(form, code); !strings.Contains(string(b), want) {
				t.Errorf("%s does not list %s", path, code)
			}
		}
	}
}
