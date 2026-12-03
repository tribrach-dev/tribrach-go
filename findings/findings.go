// Package findings reads Tribrach findings (tribrach.findings.v1) and one
// database's counts (tribrach.finding-counts.v1), and gives each finding's
// verdict by core's rule (Tribrach.Finding.verdictOf). It decides nothing of
// its own: the rule is core's, and the conformance cases in core's
// tests/conformance/findings.json hold it to that.
package findings

import (
	"encoding/json"
	"fmt"
	"os"
)

const (
	Format       = "tribrach.findings.v1"
	CountsFormat = "tribrach.finding-counts.v1"
)

// Queries are read-only: Count gives one row with rows and failing, Sample a
// few failing rows.
type Queries struct {
	Count  string `json:"count"`
	Sample string `json:"sample"`
}

type Remedy struct {
	ID     string   `json:"id"`
	About  string   `json:"about"`
	Level  string   `json:"level"`
	Source string   `json:"source,omitempty"`
	SQL    []string `json:"sql,omitempty"`
}

type Assumption struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
	State     string `json:"state"`
}

type Finding struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Kind        string          `json:"kind"`
	Location    json.RawMessage `json:"location"`
	Level       string          `json:"level"`
	Without     string          `json:"without"`
	Source      string          `json:"source"`
	Why         string          `json:"why"`
	Example     json.RawMessage `json:"example,omitempty"`
	Queries     *Queries        `json:"queries,omitempty"`
	Remedies    []Remedy        `json:"remedies"`
	Assumptions []Assumption    `json:"assumptions"`
	Verdict     string          `json:"verdict"`
}

type File struct {
	Format   string    `json:"format"`
	About    string    `json:"about"`
	Source   string    `json:"source,omitempty"`
	Findings []Finding `json:"findings"`
}

type Count struct {
	Finding string            `json:"finding"`
	Rows    int64             `json:"rows"`
	Failing int64             `json:"failing"`
	Sample  []json.RawMessage `json:"sample"`
}

type Counts struct {
	Format   string  `json:"format"`
	Database string  `json:"database"`
	Server   string  `json:"server"`
	At       string  `json:"at"`
	Counts   []Count `json:"counts"`
}

// Read reads a findings file.
func Read(path string) (File, error) {
	var f File
	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, err
	}
	if f.Format != Format {
		return f, fmt.Errorf("%s: expected %s, got %q", path, Format, f.Format)
	}
	return f, nil
}

func strong(level string) bool {
	return level == "tested" || level == "checked" || level == "proved"
}

// Verdict is core's verdictOf: safe, blocked, needs-decision or unknown, for
// a finding and its count on one database (nil when there is none).
func Verdict(f Finding, c *Count) string {
	rejected, unconfirmed := false, false
	for _, a := range f.Assumptions {
		rejected = rejected || a.State == "rejected"
		unconfirmed = unconfirmed || a.State == "unconfirmed"
	}
	if f.Kind == "rows" && c != nil && c.Failing > 0 {
		return "blocked"
	}
	level := f.Level
	if rejected {
		level = f.Without
	}
	switch {
	case level == "refuted":
		if f.Kind == "statement" || c != nil {
			return "needs-decision"
		}
		return "unknown"
	case strong(level):
		if unconfirmed {
			return "needs-decision"
		}
		return "safe"
	}
	return "unknown"
}

// Lookup is a finding's count in cs, or nil.
func (cs Counts) Lookup(id string) *Count {
	for i := range cs.Counts {
		if cs.Counts[i].Finding == id {
			return &cs.Counts[i]
		}
	}
	return nil
}
