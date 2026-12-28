package export

import (
	"bytes"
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
