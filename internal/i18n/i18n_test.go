package i18n

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"testing"
)

var placeholder = regexp.MustCompile(`\{\w+\}`)

func read(t *testing.T, lang string) (sections map[string]map[string]string) {
	t.Helper()
	b, err := files.ReadFile(lang + ".json")
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&Texts{}); err != nil {
		t.Fatalf("%s: %v", lang, err)
	}
	if err := json.Unmarshal(b, &sections); err != nil {
		t.Fatalf("%s: %v", lang, err)
	}
	return sections
}

func TestLanguagesMatchEnglish(t *testing.T) {
	en := read(t, "en")
	for _, lang := range Languages() {
		got := read(t, lang)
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
		for section, texts := range en {
			if lang != "fr" && (section == "notes" || section == "page") {
				continue // the pages may stay in English
			}
			for key := range texts {
				if got[section][key] == "" {
					t.Errorf("%s: %s %s is missing", lang, section, key)
				}
			}
		}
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
