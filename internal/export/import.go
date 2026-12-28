package export

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// source marks what comes from an export, so that it can be told apart and
// taken out again.
const source = "xpeng_export"

var busy sync.Mutex

// Begin reserves the memory an import needs: one at a time, and with a low peak,
// because the rest of the program is small. It says no while another one runs.
// The caller calls done after the import.
func Begin() (done func(), ok bool) {
	if !busy.TryLock() {
		return nil, false
	}
	percent := debug.SetGCPercent(20)
	return func() {
		debug.SetGCPercent(percent)
		debug.FreeOSMemory()
		busy.Unlock()
	}, true
}

// Summary says what an import did.
type Summary struct {
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Added  int       `json:"added"` // times the car was awake
	Known  int       `json:"known"` // the same, already in the database
	Points int       `json:"points"`
	// Skipped counts the rows left out because their time is not in seconds.
	Skipped int `json:"skipped,omitempty"`
	// Missing lists the columns the export does not have.
	Missing []string `json:"missing,omitempty"`
	// Unusable lists those that are there without one usable value.
	Unusable []string `json:"unusable,omitempty"`
}

// Import adds the data to the VictoriaMetrics server at base. What is already
// there is not written again. The data can be used only once.
func Import(ctx context.Context, base string, d *Data) (Summary, error) {
	vm := database{url: strings.TrimRight(base, "/"), client: &http.Client{Timeout: time.Minute}}
	sum := Summary{Missing: d.Missing(), Unusable: d.Unusable(), Skipped: d.Skipped}
	for i, v := range d.values[odometer] {
		if !known(v) {
			continue
		}
		at := time.Unix(d.times[i], 0)
		if sum.From.IsZero() || at.Before(sum.From) {
			sum.From = at
		}
		if at.After(sum.To) {
			sum.To = at
		}
	}
	if sum.From.IsZero() {
		if len(d.times) > 0 && !d.found[odometer] {
			return sum, fmt.Errorf("the export has no column %s, which this program needs. Add the whole ZIP, not one of its files. If you did, your car names it differently: please check its compatibility and open an issue with the report", columns[odometer].name)
		}
		if len(d.times) > 0 {
			return sum, fmt.Errorf("the column %s, which this program needs, has no usable value: please check the compatibility and open an issue with the report", columns[odometer].name)
		}
		return sum, ErrNotExport
	}
	from, to := sum.From.Unix(), sum.To.Unix()
	var l logged
	var err error
	if l.dongle, err = vm.minutes(ctx, carMetric+`{param=~"SOC|ODOMETER|SPEED|HV_A"}`, from, to); err != nil {
		return sum, err
	}
	for param, set := range map[string]*map[int64]bool{"ACCEL_LONG": &l.driving, "TYRE_FL": &l.tyres} {
		list, err := vm.minutes(ctx, cloudMetric+`{param="`+param+`"}`, from, to)
		if err != nil {
			return sum, err
		}
		*set = make(map[int64]bool, len(list))
		for _, m := range list {
			(*set)[m] = true
		}
	}
	sum.Added, sum.Known, err = d.prepare(l, func(s series) error {
		for part := range slices.Chunk(s.points, 50_000) {
			if err := vm.write(ctx, s.metric, s.param, part); err != nil {
				return err
			}
			sum.Points += len(part)
		}
		return nil
	})
	return sum, err
}

type database struct {
	url    string
	client *http.Client
}

func (vm database) post(ctx context.Context, path, kind, body string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", vm.url+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", kind)
	resp, err := vm.client.Do(req)
	if err != nil {
		return fmt.Errorf("the database: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the database answered %s", resp.Status)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// minutes gives the ends of the minutes in which the series has something.
func (vm database) minutes(ctx context.Context, selector string, from, to int64) (list []int64, err error) {
	const span = 20 * 24 * 3600 // a query gives at most 30,000 points
	end := to + 10*minute
	for at := from - from%minute - 10*minute; at < end; at += span + minute {
		var answer struct {
			Data struct {
				Result []struct{ Values [][2]any }
			}
		}
		q := url.Values{"query": {"sum(count_over_time(" + selector + "[1m]))"}, "step": {"60"}, "nocache": {"1"},
			"start": {strconv.FormatInt(at, 10)}, "end": {strconv.FormatInt(min(at+span, end), 10)}}
		if err := vm.post(ctx, "/api/v1/query_range", "application/x-www-form-urlencoded", q.Encode(), &answer); err != nil {
			return nil, err
		}
		for _, r := range answer.Data.Result {
			for _, v := range r.Values {
				if t, ok := v[0].(float64); ok {
					list = append(list, int64(t))
				}
			}
		}
	}
	return list, nil
}

func (vm database) write(ctx context.Context, metric, param string, points []point) error {
	line := struct {
		Metric     map[string]string `json:"metric"`
		Values     []float32         `json:"values"`
		Timestamps []int64           `json:"timestamps"`
	}{Metric: map[string]string{"__name__": metric, "param": param, "source": source}}
	for _, p := range points {
		line.Values = append(line.Values, p.value)
		line.Timestamps = append(line.Timestamps, p.at*1000)
	}
	b, err := json.Marshal(line)
	if err != nil {
		return err
	}
	return vm.post(ctx, "/api/v1/import", "application/json", string(b), nil)
}
