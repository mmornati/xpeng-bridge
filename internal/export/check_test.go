package export

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	a, b := files()
	// Another car: more than 1000 V, a renamed odometer, an empty column, a file of
	// something else and one without its first line.
	b = strings.ReplaceAll(strings.ReplaceAll(b, ",560,", ",1010.5,"), "bms_battcurr", "bms_current_new")
	c := &Check{}
	if err := c.Add("export.zip", bytes.NewReader(archive(t, map[string]string{
		"a.csv": a, "b.csv": b,
		"c.csv": "vin,timer,ldcu_tpmsprfr,front_torque\nLTESTVN0000000001,1795999980,,\nLTESTVN0000000001,2026-01-31 10:20:30,,12\n",
		"d.csv": "vin,charge_start,place\nLTESTVN0000000001,2026-01-31,Home\n",
		"e.csv": "LTESTVN0000000001,1795999980,43\n",
	}))); err != nil {
		t.Fatal(err)
	}
	res := c.Result()
	if res.Total != int(quantities) || res.Working != 5 {
		t.Errorf("%d of %d", res.Working, res.Total)
	}
	if got := strings.Join(res.Unusable, " "); got != "bms_battvolt ldcu_tpmsprfr" {
		t.Errorf("unusable: %s", got)
	}
	if !strings.Contains(strings.Join(res.Missing, " "), "bms_battcurr") {
		t.Errorf("missing: %v", res.Missing)
	}
	for _, want := range []string{"export: X\n", "1010.5 to 1023, most often 1010.5", "| TYRE_FL | `ldcu_tpmsprfl` | ok | 100.0% | 100.0% | 0% | 0% | 220 to 220 | - |",
		"`9999-99-99 99:99:99`", "between two rows: 1 s", "- `bms_current_new` 100.0%", "- `front_torque` 50.0%", "- `vin`, `charge_start`, `place`", "does not start with names"} {
		if !strings.Contains(res.Report, want) {
			t.Errorf("no %q", want)
		}
	}
	for _, private := range []string{"TESTV", "2026", "17959", "33000", "33140", "Home", "-0.12"} {
		if strings.Contains(res.Report, private) {
			t.Errorf("the report has %s", private)
		}
	}
	if t.Failed() {
		t.Log(res.Report)
	}
}

func TestCheckWrongFiles(t *testing.T) {
	c := &Check{}
	for name, text := range map[string]string{"a.zip": "no", "b.csv": "", "c.csv": "timer;esp_vehspd\n1;2\n", "d.csv": "timer,esp_vehspd\n1795999980,50\n1\n"} {
		if err := c.Add(name, strings.NewReader(text)); err != nil {
			t.Fatal(err)
		}
	}
	if res := c.Result(); res.Working != 1 || strings.Count(res.Report, "**Problem:**") != 4 {
		t.Errorf("%s", res.Report)
	}
}

// The check must never promise what an import refuses, nor the reverse.
func TestCheckAgreesWithImport(t *testing.T) {
	const head = "timer,cdcu_totalodometer,esp_vehspd\n"
	const row = "1795999980,33000,50\n"
	db, _ := fakeDB(t, nil)
	defer db.Close()
	for _, c := range []struct{ name, text, refused string }{
		{"a.csv", head + row, ""},
		{"a.csv", head + row + "2026-12-01 10:00:00,33000,50\n", "time"},
		{"a.csv", head + strings.Repeat(row, 99) + ",33000,50\n", ""},
		{"a.csv", head + strings.Repeat(row, 98) + ",33000,50\n", "time"},
		{"a.csv", head + "1795999980000,33000,50\n", "time"},
		{"a.csv", head + "1795999980,33000,\"50,5\"\n", "number"},
		{"a.csv", head + row + "1795999981\n", "file"},
		{"a.csv", "", "file odometer"},
		{"a.zip", "no", "file odometer"},
		{"a.csv", head + "1795999980,0,50\n", "odometer"},
		{"a.csv", "timer,odo\n1795999980,33000\n", "odometer"},
		{"a.csv", "name,place\nx,y\n", "odometer"},
	} {
		check, data := &Check{}, &Data{}
		if err := check.Add(c.name, strings.NewReader(c.text)); err != nil {
			t.Fatal(err)
		}
		res := check.Result()
		if got := strings.Join(res.Refused, " "); got != c.refused || strings.Contains(res.Report, "refuses this export") != (c.refused != "") {
			t.Errorf("%q: refused for %q, not %q", c.text, got, c.refused)
		}
		err := data.Add(c.name, strings.NewReader(c.text))
		if err == nil {
			_, err = Import(t.Context(), db.URL, data)
		}
		if (err != nil) != (c.refused != "") {
			t.Errorf("%q: the import says %v", c.text, err)
		}
	}
}

func TestSkippedRows(t *testing.T) {
	db, got := fakeDB(t, nil)
	defer db.Close()
	text := "timer,cdcu_totalodometer,esp_vehspd\n" + strings.Repeat("1795999980,33000,50\n", 199) + "2026-12-01 10:00:00,44000,90\n"
	check, data := &Check{}, &Data{}
	if err := errors.Join(check.Add("a.csv", strings.NewReader(text)), data.Add("a.csv", strings.NewReader(text))); err != nil {
		t.Fatal(err)
	}
	if res := check.Result(); res.Skipped != 1 || !strings.Contains(res.Report, "1 (0.5%)**, like `9999-99-99 99:99:99`") {
		t.Errorf("check: %d\n%s", res.Skipped, res.Report)
	}
	sum, err := Import(t.Context(), db.URL, data)
	if err != nil || sum.Skipped != 1 || len(got["SPEED"].Values) != 1 || got["SPEED"].Values[0] != 50 {
		t.Errorf("import: %+v %v %v", sum, err, got["SPEED"])
	}
}
