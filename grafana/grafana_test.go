package grafana

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDashboards(t *testing.T) {
	dir := t.TempDir()
	for range 2 { // the second time replaces the files
		if err := Write(dir); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "datasources", "xpeng.yaml")); err != nil {
		t.Error(err)
	}
	list, _ := filepath.Glob(filepath.Join(dir, "dashboards", "*.json"))
	if len(list) != 3 {
		t.Fatalf("%d dashboards", len(list))
	}
	for _, path := range list {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var d struct {
			UID, Title string
			Panels     []struct {
				Title      string
				Datasource struct{ UID string }
				Targets    []struct{ Expr string }
			}
		}
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if d.UID+".json" != filepath.Base(path) || d.Title == "" || len(d.Panels) == 0 {
			t.Errorf("%s: %q %q", path, d.UID, d.Title)
		}
		for _, p := range d.Panels {
			// The person chooses the database, so that they work in any Grafana.
			if p.Datasource.UID != "${datasource}" || len(p.Targets) == 0 {
				t.Errorf("%s: %s", d.Title, p.Title)
			}
			for _, q := range p.Targets {
				if strings.Contains(q.Expr, "LATITUDE") || strings.Contains(q.Expr, "LONGITUDE") {
					t.Errorf("%s: %s shows the position", d.Title, p.Title)
				}
			}
		}
	}
}
