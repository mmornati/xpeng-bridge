// Package i18n holds every text that Home Assistant or a person sees. Each
// language is one JSON file, built into the program.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

//go:embed *.json
var files embed.FS

const fallback = "en"

// Texts is one language, with English where a text is missing. Page.lang and
// Page.dir are the language of the pages and its direction: English too when a file
// does not translate them.
type Texts struct {
	Name     string            `json:"name"`     // the language, in the language itself
	Fields   map[string]string `json:"fields"`   // names, by path of the field
	Notes    map[string]string `json:"notes"`    // remarks, by path of the field
	Values   map[string]string `json:"values"`   // what a value means
	Entities map[string]string `json:"entities"` // names that differ from the field's
	Page     map[string]string `json:"page"`
	Code     string            `json:"-"` // the language asked for
}

// Languages lists the codes that Load accepts.
func Languages() (codes []string) {
	list, _ := files.ReadDir(".")
	for _, f := range list {
		codes = append(codes, strings.TrimSuffix(f.Name(), ".json"))
	}
	return codes
}

// Load reads one language over English.
func Load(lang string) (Texts, error) {
	if !slices.Contains(Languages(), lang) {
		return Texts{}, fmt.Errorf("LANGUAGE must be one of %s", strings.Join(Languages(), ", "))
	}
	t := Texts{Code: lang}
	for _, code := range []string{fallback, lang} { // the second adds to the maps of the first
		b, err := files.ReadFile(code + ".json")
		if err != nil {
			return t, err
		}
		if err := json.Unmarshal(b, &t); err != nil {
			return t, fmt.Errorf("%s.json: %w", code, err)
		}
	}
	return t, nil
}

// aliases are other codes that browsers send for some languages.
var aliases = map[string]string{"no": "nb", "nn": "nb", "iw": "he", "in": "id"}

// Match gives the first language of an Accept-Language header that exists: with its
// region if there is a file for it, else without.
func Match(header string) (code string, ok bool) {
	for _, tag := range strings.Split(header, ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		base, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if other, ok := aliases[base]; ok {
			base = other
		}
		for _, want := range []string{tag, base} {
			for _, code := range Languages() {
				if strings.EqualFold(code, want) {
					return code, true
				}
			}
		}
	}
	return "", false
}

// Value gives the text of a value. Some need none, such as WLTP or the gear D:
// they are their own text.
func (t Texts) Value(key string) string {
	if s, ok := t.Values[key]; ok {
		return s
	}
	return key
}

// Entity gives the name of an entity, by default the name of its field.
func (t Texts) Entity(key, path string) string {
	if s, ok := t.Entities[key]; ok {
		return s
	}
	return t.Fields[path]
}
