// Package history keeps a small, sanitized log of past scans so results can
// be compared over time. Entries never contain plan values.
package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Entry is one recorded check.
type Entry struct {
	Time    time.Time      `json:"time"`
	Verdict string         `json:"verdict"`
	Changes int            `json:"changes"`
	Drift   int            `json:"drift"`
	Policy  string         `json:"policy"`
	Counts  map[string]int `json:"counts"`
}

// Append stores an entry in dir and returns the file path.
func Append(dir string, e Entry) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	name := e.Time.UTC().Format("20060102T150405.000000") + "Z.json"
	path := filepath.Join(dir, name)
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, append(data, '\n'), 0o644)
}

// List returns up to limit entries, newest first. A missing dir is not an error.
func List(dir string, limit int) ([]Entry, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".json") {
			names = append(names, f.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	var out []Entry
	for _, n := range names {
		if limit > 0 && len(out) >= limit {
			break
		}
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return nil, err
		}
		var e Entry
		if err := json.Unmarshal(data, &e); err != nil {
			continue // skip corrupt entries rather than failing the whole listing
		}
		out = append(out, e)
	}
	return out, nil
}
