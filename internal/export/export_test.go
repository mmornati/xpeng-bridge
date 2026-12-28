package export

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Two invented drives of 20 minutes, two hours apart, at 100 A: one percent of
// the battery every 300 s.
const start = 1_795_999_980

func level(at int64) float64 {
	driven := at - start
	if driven >= 7200 {
		driven += 1200 - 7200
	}
	return 80.2 - float64(driven)/300
}

func files() (operation, power string) {
	var a, b strings.Builder
	a.WriteString("\ufeffvin,vmodel,timer,ds,esp_vehspd,cdcu_totalodometer,esp_vehlongaccel,ldcu_tpmsprfl\n")
	b.WriteString("\ufeffvin,vmodel,timer,ds,bms_battvolt,bms_battcurr,ldcu_bms_soc_disp\n")
	for _, from := range []int64{start, start + 7200} {
		for at := from; at < from+1200; at++ {
			speed, volts := 60, 560.0
			if at == from {
				speed, volts = 255, 1023 // not known yet
			}
			fmt.Fprintf(&a, "TESTVIN,X,%d,x,%d,%d,-0.12345,220\n", at, speed, 33000+(at-start)/60)
			fmt.Fprintf(&b, "TESTVIN,X,%d,x,%g,100,%g\n", at, volts, math.Round(level(at)))
		}
	}
	return a.String(), b.String()
}

func archive(t *testing.T, content map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range content {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(text))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type sent struct {
	Metric     map[string]string
	Values     []float64
	Timestamps []int64
}

// fakeDB has something logged in the given minutes, by part of the selector.
func fakeDB(t *testing.T, minutes map[string]int64) (*httptest.Server, map[string]sent) {
	got := map[string]sent{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/import" {
			var s sent
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				t.Error(err)
			}
			got[s.Metric["param"]] = s
			w.WriteHeader(http.StatusNoContent)
			return
		}
		from, _ := strconv.ParseInt(r.FormValue("start"), 10, 64)
		to, _ := strconv.ParseInt(r.FormValue("end"), 10, 64)
		values := [][2]any{}
		for part, at := range minutes {
			if strings.Contains(r.FormValue("query"), part) && at >= from && at <= to {
				values = append(values, [2]any{at, "1"})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"result": []any{map[string]any{"values": values}}}})
	})), got
}

func TestImport(t *testing.T) {
	a, b := files()
	d := &Data{}
	if err := d.Add("export.ZIP", bytes.NewReader(archive(t, map[string]string{"x/a.csv": a, "x/b.csv": b, "x/read.csv": "a,b\n1,2\n", "x/note.txt": "hello"}))); err != nil {
		t.Fatal(err)
	}
	// The second drive is known, and the first minute of the first has its accelerations
	db, got := fakeDB(t, map[string]int64{"HV_A": start + 7260, "ACCEL_LONG": start + 60})
	defer db.Close()
	sum, err := Import(t.Context(), db.URL+"/", d)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Added != 1 || sum.Known != 1 || sum.From.Unix() != start || sum.To.Unix() != start+8399 || sum.Points == 0 {
		t.Fatalf("summary: %+v", sum)
	}
	for param, metric := range map[string]string{"SPEED": carMetric, "ODOMETER": carMetric, "SOC": carMetric, "HV_A": carMetric, "HV_V": carMetric, "ACCEL_LONG": cloudMetric, "TYRE_FL": cloudMetric} {
		s, ok := got[param]
		if !ok || s.Metric["__name__"] != metric || s.Metric["source"] != source || len(s.Metric) != 3 {
			t.Errorf("%s: %v", param, s.Metric)
			continue
		}
		if last := s.Timestamps[len(s.Timestamps)-1]; (last > (start+1200)*1000) != (metric == cloudMetric) {
			t.Errorf("%s: written until %d", param, last)
		}
	}
	if len(got) != 7 {
		t.Errorf("%d series", len(got))
	}
	if v := got["HV_V"].Values; len(v) != 20 || v[0] != 560 {
		t.Errorf("a value of a car that wakes up, or one that does not change: %v", v)
	}
	if s := got["ACCEL_LONG"]; s.Timestamps[0] != (start+61)*1000 || s.Values[0] != -0.123 || len(s.Values) != 1139+1199 {
		t.Errorf("accelerations: %d, from %d, %v", len(s.Values), s.Timestamps[0], s.Values[0])
	}
	for i, at := range got["SOC"].Timestamps {
		if v := got["SOC"].Values[i]; math.Abs(v-level(at/1000)) > 0.1 {
			t.Fatalf("state of charge at %d: %v, want %v", at, v, level(at/1000))
		}
	}
}

func TestStateOfChargeUpThenDown(t *testing.T) {
	d := &Data{}
	var b strings.Builder
	b.WriteString("timer,bms_battcurr,ldcu_bms_soc_disp,cdcu_totalodometer\n")
	for i := range 3000 {
		amps, v := -100, 50.8+float64(min(i, 1800))/900
		if i >= 1800 {
			amps, v = 100, v-float64(i-1800)/900
		}
		fmt.Fprintf(&b, "%d,%d,%g,33000\n", start+i, amps, math.Round(v))
	}
	if err := d.Add("a.csv", strings.NewReader(b.String())); err != nil {
		t.Fatal(err)
	}
	d.sort()
	d.refineSOC(d.stretches())
	if top := d.values[soc][1800]; math.Abs(float64(top)-52.8) > 0.35 {
		t.Errorf("the top of a charge between two equal changes: %v", top)
	}
}

func TestRefused(t *testing.T) {
	locked := archive(t, map[string]string{"a.csv": "timer\n"})
	for _, header := range []string{"PK\x03\x04", "PK\x01\x02"} { // set the encryption flag
		i := bytes.Index(locked, []byte(header))
		locked[i+map[string]int{"PK\x03\x04": 6, "PK\x01\x02": 8}[header]] |= 1
	}
	for name, file := range map[string]struct {
		name, text, want string
	}{
		"not a ZIP":    {"a.zip", "hello", ErrNotExport.Error()},
		"password":     {"a.zip", string(locked), "password"},
		"empty":        {"a.csv", "", ErrNotExport.Error()},
		"milliseconds": {"a.csv", "timer,esp_vehspd\n1795999980000,3\n", ErrNotExport.Error()},
		"not a number": {"a.csv", "timer,esp_vehspd\n1795999980,fast\n", "esp_vehspd"},
	} {
		if err := new(Data).Add(file.name, strings.NewReader(file.text)); err == nil || !strings.Contains(err.Error(), file.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Import(t.Context(), "http://127.0.0.1:1", &Data{}); !errors.Is(err, ErrNotExport) {
		t.Errorf("nothing to import: %v", err)
	}
	d := &Data{}
	a, _ := files()
	if err := d.Add("a.csv", strings.NewReader(a)); err != nil {
		t.Fatal(err)
	}
	down := httptest.NewServer(http.NotFoundHandler())
	defer down.Close()
	if _, err := Import(t.Context(), down.URL, d); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a database that refuses: %v", err)
	}
}

func TestMissingColumns(t *testing.T) {
	db, _ := fakeDB(t, nil)
	d := &Data{}
	if err := d.Add("a.csv", strings.NewReader("timer,cdcu_totalodometer,esp_vehspd\n1795999980,33000,50\n")); err != nil {
		t.Fatal(err)
	}
	sum, err := Import(t.Context(), db.URL, d)
	if err != nil || len(sum.Missing) != int(quantities)-2 || !slices.Contains(sum.Missing, "ldcu_bms_soc_disp") || slices.Contains(sum.Missing, "esp_vehspd") {
		t.Errorf("missing: %v %v", sum.Missing, err)
	}
	empty := &Data{}
	if err := empty.Add("a.csv", strings.NewReader("timer,cdcu_totalodometer,bms_battvolt,ldcu_chrgpwr,ldcu_tpmsprfl\n1795999980,33000,1023,0,\n")); err != nil {
		t.Fatal(err)
	}
	if sum, err := Import(t.Context(), db.URL, empty); err != nil || !slices.Equal(sum.Unusable, []string{"bms_battvolt", "ldcu_tpmsprfl"}) {
		t.Errorf("unusable: %v %v", sum.Unusable, err)
	}
	other := &Data{}
	if err := other.Add("a.csv", strings.NewReader("timer,odo\n1795999980,33000\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(t.Context(), db.URL, other); err == nil || !strings.Contains(err.Error(), "cdcu_totalodometer") {
		t.Errorf("another car: %v", err)
	}
}

func TestDownload(t *testing.T) {
	answer := ""
	db := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/export/csv" || r.FormValue("start") != "100" || r.FormValue("end") != "200" {
			t.Errorf("asked for %s", r.URL)
		}
		_, _ = io.WriteString(w, answer)
	}))
	defer db.Close()
	read := func() (string, error) {
		body, err := Download(t.Context(), db.URL+"/", time.Unix(100, 0), time.Unix(200, 0))
		if err != nil {
			return "", err
		}
		defer body.Close()
		b, err := io.ReadAll(body)
		return string(b), err
	}
	const names, row = "__timestamp__:rfc3339,param,__name__,source,__value__\n", "2026-12-01T10:00:00Z,SOC,wican_log_value,xpeng_export,54\n"
	for _, answer = range []string{row, names + row} {
		if got, err := read(); err != nil || got != "time,quantity,series,source,value\n"+row {
			t.Errorf("%q %v", got, err)
		}
	}
	for _, answer = range []string{"", names} {
		if _, err := read(); !errors.Is(err, ErrNoData) {
			t.Errorf("no data: %v", err)
		}
	}
}
