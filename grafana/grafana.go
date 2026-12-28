// Package grafana holds the dashboards, and what a Grafana needs to load them by
// itself.
package grafana

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed dashboards datasources
var files embed.FS

// Write puts the files in dir, in place of those of another version.
func Write(dir string) error {
	return fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(dir, path)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		b, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o644)
	})
}
