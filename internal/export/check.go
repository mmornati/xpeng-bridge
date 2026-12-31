package export

import (
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mmornati/xpeng-bridge/internal/i18n"
)

// Check looks at how well an export suits this program, and keeps none of it. What
// it reports is meant for a public issue: names of columns and shares of values,
// and never the VIN, a date, the mileage or how the car is driven.
type Check struct {
	files, rows int
	badTimes    int             // not in seconds
	untrusted   bool            // a file has too many of them
	timeShape   string          // of the first time that is not in seconds
	steps       map[int64]int   // the seconds between two rows
	models      map[string]bool // what the export calls the car
	readings    [quantities]reading
	others      map[string]*filled // the columns that are not used
	foreign     []string           // the files without a time, by their columns
	problems    []string
	broken      bool // a file that an import refuses
}

type filled struct{ rows, values int }

// A reading is what a column of the program has in the export.
type reading struct {
	filled
	found         bool
	used, zeros   int
	text          int // not numbers
	textShape     string
	low, high     float64 // of the values used
	refused       int
	refusedLow    float64
	refusedHigh   float64
	refusedValues map[float64]int // to find the most common
}

// Result is what the check says.
type Result struct {
	Working int `json:"working"` // of the quantities read by this program
	Total   int `json:"total"`
	// Missing and Unusable are names of columns.
	Missing  []string `json:"missing"`
	Unusable []string `json:"unusable"`
	// Refused says why an import would add nothing: "time", "number", "file" or
	// "odometer". Data.Add and Import refuse the same.
	Refused []string `json:"refused"`
	// Skipped counts the rows an import leaves out, for their time.
	Skipped int `json:"skipped"`
	// Report is in Markdown and in English, for an issue.
	Report string `json:"report"`
}

// Add reads one file, like Data.Add. What it cannot read goes in the report.
func (c *Check) Add(name string, r io.Reader) error {
	err := eachCSV(name, r, c.addCSV)
	if errors.Is(err, ErrNotExport) {
		c.broken = true
		c.problems = append(c.problems, "a ZIP that cannot be opened")
		return nil
	}
	return err
}

var (
	columnName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,60}$`)
	modelName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._+-]{0,19}$`)
	vin        = regexp.MustCompile(`(?i)[A-HJ-NPR-Z0-9]{17}`)
)

// safeName tells the name of a column from a value, in a file without its first line.
func safeName(s string) bool { return columnName.MatchString(s) && !vin.MatchString(s) }

// shape shows how a text is written without what it says: 2026-01-31 is 9999-99-99.
func shape(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return '9'
		case strings.ContainsRune(" .,:;+-/", r):
			return r
		}
		return 'a'
	}, s)
	return s[:min(len(s), 40)]
}

func (c *Check) addCSV(r io.Reader) error {
	limited := &io.LimitedReader{R: r, N: maxCSV}
	rows := csv.NewReader(limited)
	rows.ReuseRecord = true
	c.files++
	head, err := rows.Read()
	if err != nil {
		c.broken = true
		c.problems = append(c.problems, fmt.Sprintf("file %d is empty or not a CSV file", c.files))
		return nil
	}
	clock, model := -1, -1
	names := make([]string, len(head))
	for i, name := range head {
		if name = strings.TrimPrefix(name, "\ufeff"); safeName(name) {
			names[i] = name
		}
		switch name {
		case "timer":
			clock = i
		case "vmodel":
			model = i
		}
	}
	if clock < 0 {
		list := slices.DeleteFunc(names, func(s string) bool { return s == "" })
		if len(list)*5 < len(head)*4 || !slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, "_") }) {
			c.problems = append(c.problems, fmt.Sprintf("file %d does not start with names of columns", c.files))
		} else if text := "`" + strings.Join(list, "`, `") + "`"; !slices.Contains(c.foreign, text) && len(c.foreign) < 20 {
			c.foreign = append(c.foreign, text)
		}
		return nil
	}
	if c.steps == nil {
		c.steps, c.models, c.others = map[int64]int{}, map[string]bool{}, map[string]*filled{}
	}
	read, others := make([]int, len(head)), make([]*filled, len(head)) // by field
	for i, name := range names {
		read[i] = slices.IndexFunc(columns[:], func(c column) bool { return c.name == name })
		if read[i] >= 0 {
			c.readings[read[i]].found = true
		} else if name != "" && i != clock && i != model && name != "vin" {
			if c.others[name] == nil {
				c.others[name] = &filled{}
			}
			others[i] = c.others[name]
		}
	}
	last, badTimes := int64(0), 0
	for row := 1; ; row++ {
		record, err := rows.Read()
		if err == io.EOF {
			if limited.N <= 0 {
				return i18n.Problem("csv_large")
			}
			c.untrusted = c.untrusted || tooManyBadTimes(badTimes, row-1)
			return nil
		}
		if err != nil {
			why := "it is not a CSV file"
			if errors.Is(err, csv.ErrFieldCount) {
				why = "another number of columns than in the first line"
			}
			c.broken = true
			c.problems = append(c.problems, fmt.Sprintf("file %d stops at row %d: %s", c.files, row, why))
			return nil
		}
		c.rows++
		if at, ok := seconds(record[clock]); !ok {
			if c.badTimes == 0 {
				c.timeShape = shape(record[clock])
			}
			c.badTimes++
			badTimes++
		} else {
			if step := at - last; step > 0 && step <= minute {
				c.steps[step]++
			}
			last = at
		}
		if model >= 0 && len(c.models) < 5 && modelName.MatchString(record[model]) && !vin.MatchString(record[model]) {
			c.models[record[model]] = true
		}
		for i, text := range record {
			if q := read[i]; q >= 0 {
				c.readings[q].add(text, columns[q])
			} else if others[i] != nil {
				others[i].add(text)
			}
		}
	}
}

func (f *filled) add(text string) {
	f.rows++
	if text != "" {
		f.values++
	}
}

func (r *reading) add(text string, c column) {
	r.filled.add(text)
	if text == "" {
		return
	}
	v, err := strconv.ParseFloat(text, 32)
	switch {
	case err != nil:
		if r.text == 0 {
			r.textShape = shape(text)
		}
		r.text++
	case float32(v) >= c.lowest && float32(v) <= c.highest:
		if r.used == 0 {
			r.low, r.high = v, v
		}
		r.low, r.high = min(r.low, v), max(r.high, v)
		r.used++
	case v == 0:
		r.zeros++
	default:
		if r.refused == 0 {
			r.refusedLow, r.refusedHigh, r.refusedValues = v, v, map[float64]int{}
		}
		r.refusedLow, r.refusedHigh = min(r.refusedLow, v), max(r.refusedHigh, v)
		r.refused++
		if _, seen := r.refusedValues[v]; seen || len(r.refusedValues) < 1000 {
			r.refusedValues[v]++
		}
	}
}

// works says whether the program gets something from the column. Without a charge,
// its power is always zero.
func (r *reading) works(q quantity) bool {
	return r.used > 0 || q == chargePower && r.zeros > 0
}

// shown says whether the report may give the values of a quantity: not the
// mileage, nor how the car is driven.
func shown(q quantity) bool {
	return q == soc || q >= current && q <= chargePower || q >= tyreFL
}

func percent(part, whole int) string {
	switch {
	case part == 0 || whole == 0:
		return "0%"
	case part*1000 < whole:
		return "<0.1%"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(part)/float64(whole))
}

func number(v float64) string { return strconv.FormatFloat(v, 'g', 5, 64) }

func most[K comparable](counts map[K]int) (value K, count int) {
	for v, n := range counts {
		if n > count {
			value, count = v, n
		}
	}
	return value, count
}

func (c *Check) refused() []string {
	list := []string{}
	if c.untrusted {
		list = append(list, "time")
	}
	if slices.ContainsFunc(c.readings[:], func(r reading) bool { return r.text > 0 }) {
		list = append(list, "number")
	}
	if c.broken {
		list = append(list, "file")
	}
	if c.readings[odometer].used == 0 {
		list = append(list, "odometer")
	}
	return list
}

// Result closes the check.
func (c *Check) Result() Result {
	res := Result{Total: int(quantities), Missing: []string{}, Unusable: []string{}, Refused: c.refused(), Skipped: c.badTimes}
	var table, b strings.Builder
	for i := range c.readings {
		q, r, name := quantity(i), &c.readings[i], columns[i].name
		state := "ok"
		switch {
		case !r.found:
			state = "**missing**"
			res.Missing = append(res.Missing, name)
		case !r.works(q):
			state = "**no usable value**"
			res.Unusable = append(res.Unusable, name)
		default:
			res.Working++
		}
		used, refused := "not shown", "not shown"
		if shown(q) || r.used == 0 {
			used = "-"
			if r.used > 0 {
				used = number(r.low) + " to " + number(r.high)
			}
		}
		if shown(q) || r.refused == 0 {
			refused = "-"
			if r.refused > 0 {
				common, _ := most(r.refusedValues)
				refused = fmt.Sprintf("%s to %s, most often %s", number(r.refusedLow), number(r.refusedHigh), number(common))
			}
		}
		if r.text > 0 {
			refused += fmt.Sprintf("; %s not a number, like `%s`", percent(r.text, r.values), r.textShape)
		}
		fmt.Fprintf(&table, "| %s | `%s` | %s | %s | %s | %s | %s | %s | %s |\n", columns[i].param, name, state,
			percent(r.values, r.rows), percent(r.used, r.values), percent(r.zeros, r.values), percent(r.refused, r.values), used, refused)
	}

	fmt.Fprintf(&b, "- Model in the export: %s\n", cmp.Or(strings.Join(slices.Sorted(maps.Keys(c.models)), ", "), "none"))
	if len(res.Refused) > 0 {
		fmt.Fprintf(&b, "- **An import refuses this export**, because of: %s\n", strings.Join(res.Refused, ", "))
	}
	fmt.Fprintf(&b, "- Quantities that work: %d of %d\n", res.Working, res.Total)
	fmt.Fprintf(&b, "- Files: %d, rows: %d\n", c.files, c.rows)
	if step, n := most(c.steps); n > 0 {
		fmt.Fprintf(&b, "- Usual time between two rows: %d s\n", step)
	}
	if c.badTimes > 0 {
		fmt.Fprintf(&b, "- **Times that are not in seconds: %d (%s)**, like `%s`\n", c.badTimes, percent(c.badTimes, c.rows), c.timeShape)
	}
	for _, p := range c.problems[:min(len(c.problems), 10)] {
		fmt.Fprintf(&b, "- **Problem:** %s\n", p)
	}
	b.WriteString("\n| Quantity | Column | State | Filled | Used | Zero | Refused | Values used | Values refused |\n|---|---|---|---|---|---|---|---|---|\n")
	b.WriteString(table.String())
	if len(c.others) > 0 {
		b.WriteString("\n<details><summary>Columns this program does not use, and how many rows have a value</summary>\n\n")
		for _, name := range slices.Sorted(maps.Keys(c.others)) {
			fmt.Fprintf(&b, "- `%s` %s\n", name, percent(c.others[name].values, c.others[name].rows))
		}
		b.WriteString("\n</details>\n")
	}
	if len(c.foreign) > 0 {
		b.WriteString("\nFiles without a `timer` column, by their columns:\n\n")
		for _, list := range c.foreign {
			fmt.Fprintf(&b, "- %s\n", list)
		}
	}
	res.Report = b.String()
	return res
}
