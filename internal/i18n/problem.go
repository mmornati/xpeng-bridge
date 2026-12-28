package i18n

import (
	"strings"
	"sync"
)

// problem is an error that the person can solve. It is written in English, for the
// logs, and Explain gives it in another language.
type problem struct {
	key    string
	values []string
}

var english = sync.OnceValue(func() Texts {
	t, err := Load(fallback)
	if err != nil {
		panic(err) // the file is part of the program
	}
	return t
})

// Problem makes an error from the text "error_" + key of the pages. The values are
// names and what replaces them: "count", "12".
func Problem(key string, values ...string) error {
	p := problem{"error_" + key, values}
	for i := range p.values[:len(values)/2] {
		p.values[2*i] = "{" + p.values[2*i] + "}"
	}
	return &p
}

func (p *problem) in(t Texts) string { return strings.NewReplacer(p.values...).Replace(t.Page[p.key]) }

func (p *problem) Error() string { return p.in(english()) }

// Explain gives the text of an error, with every Problem in it translated. The rest
// stays as it is.
func (t Texts) Explain(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	var walk func(error)
	walk = func(err error) {
		if p, ok := err.(*problem); ok {
			text = strings.ReplaceAll(text, p.Error(), p.in(t))
		}
		switch err := err.(type) {
		case interface{ Unwrap() error }:
			if inner := err.Unwrap(); inner != nil {
				walk(inner)
			}
		case interface{ Unwrap() []error }:
			for _, inner := range err.Unwrap() {
				walk(inner)
			}
		}
	}
	walk(err)
	return text
}
