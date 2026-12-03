// Package storefacets reads Tribrach store facets (tribrach.store-facets.v1)
// and turns a migration linter's own JSON report into evidence claims
// (tribrach.evidence.v1), as Tribrach.StoreFacets does. It has no
// linter-specific code: the facets file says where a tool's report keeps
// each finding and which facets its rules are about.
//
// It passes core's store-facets.json cases, so a project can run its linter
// as it does today and add this step in CI without Lean.
package storefacets

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/tribrach-dev/tribrach-go/findings"
	"github.com/tribrach-dev/tribrach-go/storeplan"
)

// Facets is a tribrach.store-facets.v1 document.
type Facets struct {
	Format  string   `json:"format"`
	Facets  []Facet  `json:"facets"`
	Rules   []Rule   `json:"rules"`
	Linters []Linter `json:"linters"`
}

type Facet struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
	Safer     string `json:"safer,omitempty"`
}

type Value struct {
	Facet string `json:"facet"`
	Value string `json:"value"`
}

// Rule is a catalog entry: keywords in order, none of Excluding, for a store
// and server majors [Since, Before).
type Rule struct {
	ID        string   `json:"id"`
	Store     string   `json:"store"`
	Since     *int     `json:"since,omitempty"`
	Before    *int     `json:"before,omitempty"`
	Keywords  []string `json:"keywords"`
	Excluding []string `json:"excluding,omitempty"`
	Values    []Value  `json:"values"`
}

// Shape says where a report keeps its findings: Findings is the dotted path
// to the array (empty when the report is the array), the rest are dotted
// paths inside one finding.
type Shape struct {
	Findings string `json:"findings"`
	File     string `json:"file"`
	Line     string `json:"line"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	// LineBase is the number the linter gives the first line (default 1);
	// findings are read with lines counted from 1.
	LineBase *int `json:"lineBase,omitempty"`
}

type LinterRule struct {
	Rule   string   `json:"rule"`
	Facets []string `json:"facets"`
}

type Linter struct {
	Tool     string       `json:"tool"`
	Versions string       `json:"versions"`
	Store    string       `json:"store"`
	Report   Shape        `json:"report"`
	Rules    []LinterRule `json:"rules"`
}

// Read reads a facets file.
func Read(path string) (Facets, error) {
	var f Facets
	data, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("%s: %w", path, err)
	}
	if f.Format != "tribrach.store-facets.v1" {
		return f, fmt.Errorf("%s: expected tribrach.store-facets.v1, got %q", path, f.Format)
	}
	return f, nil
}

// Linter returns the mapping for a tool.
func (f Facets) Linter(tool string) (Linter, bool) {
	for _, l := range f.Linters {
		if l.Tool == tool {
			return l, true
		}
	}
	return Linter{}, false
}

// Normalize puts a statement in upper case with runs of whitespace as one
// space.
func Normalize(s string) string { return strings.Join(strings.Fields(strings.ToUpper(s)), " ") }

func inOrder(s string, keywords []string) bool {
	for _, k := range keywords {
		k = Normalize(k)
		i := strings.Index(s, k)
		if i < 0 {
			return false
		}
		s = s[i+len(k):]
	}
	return true
}

// Match is a catalog rule that matched, with its values.
type Match struct {
	Rule   string  `json:"rule"`
	Values []Value `json:"values"`
}

// Classify lists every catalog rule matching a statement, in order.
func (f Facets) Classify(store string, major int, stmt string) []Match {
	s := Normalize(stmt)
	out := []Match{}
	for _, r := range f.Rules {
		if r.Store != store || (r.Since != nil && major < *r.Since) || (r.Before != nil && major >= *r.Before) {
			continue
		}
		if !inOrder(s, r.Keywords) {
			continue
		}
		excluded := false
		for _, k := range r.Excluding {
			excluded = excluded || inOrder(s, []string{k})
		}
		if !excluded {
			out = append(out, Match{Rule: r.ID, Values: r.Values})
		}
	}
	return out
}

// Finding is one finding from a linter's report.
type Finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

func at(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, k := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[k]; !ok {
			return nil, false
		}
	}
	return v, true
}

// ReadReport reads a linter's report into findings.
func (l Linter) ReadReport(report []byte) ([]Finding, error) {
	var doc any
	dec := json.NewDecoder(strings.NewReader(string(report)))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s report: %w", l.Tool, err)
	}
	arr, ok := at(doc, l.Report.Findings)
	if !ok {
		return nil, fmt.Errorf("%s report has no %s", l.Tool, l.Report.Findings)
	}
	items, ok := arr.([]any)
	if !ok {
		return nil, fmt.Errorf("%s report: findings are not an array", l.Tool)
	}
	out := []Finding{}
	for _, it := range items {
		var f Finding
		n, ok := at(it, l.Report.Line)
		num, isNum := n.(json.Number)
		line, err := num.Int64()
		if !ok || !isNum || err != nil || line < 0 {
			return nil, fmt.Errorf("%s finding has no line at %s", l.Tool, l.Report.Line)
		}
		base := 1
		if l.Report.LineBase != nil {
			base = *l.Report.LineBase
		}
		f.Line = int(line) + 1 - base
		if f.Line < 0 {
			f.Line = 0
		}
		for _, field := range []struct {
			what, path string
			dst        *string
		}{{"file", l.Report.File, &f.File}, {"rule", l.Report.Rule, &f.Rule}, {"message", l.Report.Message, &f.Message}} {
			v, ok := at(it, field.path)
			s, isStr := v.(string)
			if !ok || !isStr {
				return nil, fmt.Errorf("%s finding has no %s at %s", l.Tool, field.what, field.path)
			}
			*field.dst = s
		}
		out = append(out, f)
	}
	return out, nil
}

func (l Linter) facetsOf(rule string) []string {
	for _, r := range l.Rules {
		if r.Rule == rule {
			return r.Facets
		}
	}
	return nil
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Section is a report section.
type Section struct {
	Name   string            `json:"name"`
	Claims []storeplan.Claim `json:"claims"`
}

// Report is a tribrach.evidence.v1 report.
type Report struct {
	Format   string    `json:"format"`
	Title    string    `json:"title"`
	Level    string    `json:"level"`
	Sections []Section `json:"sections"`
}

// Claims makes one claim per facet the linter covers (in the facets file's
// order) and file (the files checked, then any a finding names): refuted
// with a trace line per finding in that file whose rule names the facet,
// else tested. Findings whose rule the mapping doesn't name come back as
// unmapped.
func (f Facets) Claims(l Linter, version, title string, checked []string, findings []Finding) (Report, []Finding) {
	files := []string{}
	for _, x := range append(append([]string{}, checked...), fileNames(findings)...) {
		if !contains(files, x) {
			files = append(files, x)
		}
	}
	rep := Report{Format: "tribrach.evidence.v1", Title: title, Level: "proved", Sections: []Section{}}
	for _, fc := range f.Facets {
		covered := false
		for _, r := range l.Rules {
			covered = covered || contains(r.Facets, fc.ID)
		}
		if !covered {
			continue
		}
		sec := Section{Name: fc.ID, Claims: []storeplan.Claim{}}
		for _, file := range files {
			c := storeplan.Claim{Subject: file, Statement: fc.Statement, Level: "tested",
				Source: l.Tool + " report", Scope: l.Tool + " " + version}
			for _, h := range findings {
				if h.File == file && contains(l.facetsOf(h.Rule), fc.ID) {
					c.Level = "refuted"
					t := fmt.Sprintf("line %d: %s: %s", h.Line, h.Rule, h.Message)
					if fc.Safer != "" {
						t += " (safer: " + fc.Safer + ")"
					}
					c.Trace = append(c.Trace, t)
				}
			}
			sec.Claims = append(sec.Claims, c)
		}
		rep.Sections = append(rep.Sections, sec)
	}
	rep.Level = weakest(rep)
	unmapped := []Finding{}
	for _, h := range findings {
		if len(l.facetsOf(h.Rule)) == 0 {
			unmapped = append(unmapped, h)
		}
	}
	return rep, unmapped
}

var levels = []string{"refuted", "unknown", "assumed", "observed", "tested", "checked", "proved"}

func rank(l string) int {
	for i, x := range levels {
		if x == l {
			return i
		}
	}
	return 0
}

// weakest is a report's level: the weakest of its claims, proved when it
// has none.
func weakest(r Report) string {
	out := "proved"
	for _, s := range r.Sections {
		for _, c := range s.Claims {
			if rank(c.Level) < rank(out) {
				out = c.Level
			}
		}
	}
	return out
}

func fileNames(fs []Finding) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.File
	}
	return out
}

// Issues reports facets a rule or mapping names but the file doesn't define
// (TR0811) and duplicate ids (TR0812), with core's wording.
func (f Facets) Issues() []string {
	known := map[string]bool{}
	for _, fc := range f.Facets {
		known[fc.ID] = true
	}
	var out []string
	for _, r := range f.Rules {
		for _, v := range r.Values {
			if !known[v.Facet] {
				out = append(out, fmt.Sprintf("TR0811 rule %s names facet %s, which isn't defined", r.ID, v.Facet))
			}
		}
	}
	for _, l := range f.Linters {
		for _, r := range l.Rules {
			for _, fc := range r.Facets {
				if !known[fc] {
					out = append(out, fmt.Sprintf("TR0811 %s rule %s names facet %s, which isn't defined", l.Tool, r.Rule, fc))
				}
			}
		}
	}
	dup := func(what string, ids []string) {
		seen := map[string]int{}
		for _, i := range ids {
			seen[i]++
		}
		done := map[string]bool{}
		for _, i := range ids {
			if seen[i] > 1 && !done[i] {
				out = append(out, fmt.Sprintf("TR0812 %s %s appears twice", what, i))
				done[i] = true
			}
		}
	}
	var ids []string
	for _, r := range f.Rules {
		ids = append(ids, r.ID)
	}
	dup("rule", ids)
	for _, l := range f.Linters {
		var rs []string
		for _, r := range l.Rules {
			rs = append(rs, r.Rule)
		}
		dup(l.Tool+" rule", rs)
	}
	return out
}

// StatementFindings turns the findings whose rule the mapping knows into
// statement findings (tribrach.findings.v1), as
// Tribrach.StoreFacets.Linter.findings does: each breaks the facets its rule
// names, so it is refuted and needs a decision; a facet's safer way is an
// assumed remedy.
func (f Facets) StatementFindings(l Linter, version string, fds []Finding) findings.File {
	out := findings.File{Format: findings.Format, About: l.Tool + " " + version, Findings: []findings.Finding{}}
	for _, h := range fds {
		ids := l.facetsOf(h.Rule)
		if len(ids) == 0 {
			continue
		}
		var parts []string
		remedies := []findings.Remedy{}
		for _, fc := range f.Facets {
			if !contains(ids, fc.ID) {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s (%s)", fc.ID, fc.Statement))
			if fc.Safer != "" {
				remedies = append(remedies, findings.Remedy{ID: "safer." + fc.ID, About: fc.Safer, Level: "assumed", Source: "facets file"})
			}
		}
		loc, _ := json.Marshal(map[string]any{"statement": map[string]any{"file": h.File, "line": h.Line}})
		fd := findings.Finding{
			ID: fmt.Sprintf("%s:%d:%s", h.File, h.Line, h.Rule), Title: h.Message, Kind: "statement",
			Location: loc, Level: "refuted", Without: "unknown",
			Source:   fmt.Sprintf("%s %s, rule %s", l.Tool, version, h.Rule),
			Why:      fmt.Sprintf("%s reports %s, so the statement breaks: %s", l.Tool, h.Rule, strings.Join(parts, "; ")),
			Remedies: remedies, Assumptions: []findings.Assumption{},
		}
		fd.Verdict = findings.Verdict(fd, nil)
		out.Findings = append(out.Findings, fd)
	}
	return out
}
