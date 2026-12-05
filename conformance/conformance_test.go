package conformance

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/tribrach-dev/tribrach-go/annotation"
	"github.com/tribrach-dev/tribrach-go/drift"
	"github.com/tribrach-dev/tribrach-go/findings"
	"github.com/tribrach-dev/tribrach-go/guard"
	"github.com/tribrach-dev/tribrach-go/manifest"
	"github.com/tribrach-dev/tribrach-go/replay"
	"github.com/tribrach-dev/tribrach-go/storefacets"
	"github.com/tribrach-dev/tribrach-go/storeplan"
)

func load(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile("testdata/core/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

// toJSONMap renders a value the way the conformance files write it.
func toJSONMap(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAnnotations(t *testing.T) {
	var file struct {
		Cases []struct {
			Line   string `json:"line"`
			Expect any    `json:"expect"`
		} `json:"cases"`
	}
	load(t, "annotations.json", &file)
	for _, c := range file.Cases {
		d, ok := annotation.Parse(c.Line)
		var got any
		switch {
		case !ok:
			got = nil
		case d.Problem != "":
			got = map[string]any{"error": string(d.Problem)}
		case d.Kind == annotation.Link || d.Kind == annotation.Guard || d.Kind == annotation.Exempt:
			got = map[string]any{"directive": string(d.Kind), "lean": d.Lean}
		case d.Kind == annotation.Stamp:
			got = map[string]any{"directive": "stamp", "stamp": d.Stamp}
		case d.Kind == annotation.Step:
			got = map[string]any{"directive": "step", "step": d.Step}
		default:
			got = map[string]any{"directive": "pure"}
		}
		if !reflect.DeepEqual(got, c.Expect) {
			t.Errorf("%q: got %v, want %v", c.Line, got, c.Expect)
		}
	}
}

func TestDrift(t *testing.T) {
	var file struct {
		Owner string `json:"owner"`
		Cases []struct {
			ID       string          `json:"id"`
			Manifest []manifest.Link `json:"manifest"`
			Host     []drift.Host    `json:"host"`
			Expect   any             `json:"expect"`
		} `json:"cases"`
	}
	load(t, "drift.json", &file)
	if file.Owner != manifest.Owner {
		t.Fatalf("cases are for %s", file.Owner)
	}
	for _, c := range file.Cases {
		got := toJSONMap(t, drift.Compare(file.Owner, c.Manifest, c.Host))
		if got == nil {
			got = []any{}
		}
		if !reflect.DeepEqual(got, c.Expect) {
			t.Errorf("%s: got %v, want %v", c.ID, got, c.Expect)
		}
	}
}

// fixed replays states given in advance, as the conformance file's host.
type fixed struct {
	states []json.RawMessage
	cur    json.RawMessage
	step   int
}

func (f *fixed) Start(s json.RawMessage) error { f.cur = s; return nil }
func (f *fixed) Apply(replay.Op) error         { f.cur = f.states[f.step]; f.step++; return nil }
func (f *fixed) State() (any, error)           { return f.cur, nil }

func TestReplay(t *testing.T) {
	var file struct {
		Vectors json.RawMessage              `json:"vectors"`
		Host    map[string][]json.RawMessage `json:"host"`
		Expect  any                          `json:"expect"`
	}
	load(t, "replay.json", &file)
	v, err := manifest.ParseVectors(file.Vectors)
	if err != nil {
		t.Fatal(err)
	}
	var results []replay.Result
	for _, c := range v.Cases {
		one := &manifest.Vectors{Format: v.Format, Model: v.Model, Cases: []manifest.Case{c}}
		results = append(results, replay.Check(one, func() replay.Harness { return &fixed{states: file.Host[c.ID]} })...)
	}
	if got := toJSONMap(t, results); !reflect.DeepEqual(got, file.Expect) {
		t.Errorf("got %v, want %v", got, file.Expect)
	}
}

func TestStorePlan(t *testing.T) {
	var file struct {
		Plan storeplan.Plan `json:"plan"`
		Runs []struct {
			ID       string          `json:"id"`
			Run      storeplan.Run   `json:"run"`
			Outcomes json.RawMessage `json:"outcomes"`
			Claim    json.RawMessage `json:"claim"`
		} `json:"runs"`
	}
	load(t, "store-plan.json", &file)
	if len(file.Runs) == 0 {
		t.Fatal("no runs")
	}
	for _, c := range file.Runs {
		os, err := storeplan.Outcomes(file.Plan, c.Run)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		var want any
		_ = json.Unmarshal(c.Outcomes, &want)
		if got := toJSONMap(t, os); !reflect.DeepEqual(got, want) {
			t.Errorf("%s outcomes:\n got  %v\n want %v", c.ID, got, want)
		}
		claim, err := storeplan.Evidence(file.Plan, c.Run)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		_ = json.Unmarshal(c.Claim, &want)
		if got := toJSONMap(t, claim); !reflect.DeepEqual(got, want) {
			t.Errorf("%s claim:\n got  %v\n want %v", c.ID, got, want)
		}
		// A run reads back as it was written.
		b, _ := json.Marshal(c.Run)
		var again storeplan.Run
		if err := json.Unmarshal(b, &again); err != nil || !reflect.DeepEqual(toJSONMap(t, again), toJSONMap(t, c.Run)) {
			t.Errorf("%s: run doesn't read back: %v", c.ID, err)
		}
	}
}

func TestStoreDialectFill(t *testing.T) {
	var file struct {
		Dialects []storeplan.Dialect `json:"dialects"`
		Plan     struct {
			Plan storeplan.Plan `json:"plan"`
		} `json:"plan"`
	}
	load(t, "store-dialect.json", &file)
	d := file.Dialects[0]
	if got := d.NotNullName("items", "name"); got != "items.name" {
		t.Errorf("not-null name: %q", got)
	}
	if !d.ReportsName("X0001") || d.ReportsName("23514") {
		t.Error("ReportsName disagrees with the dialect's lookup flags")
	}
	if got := storeplan.Fill("{a}-{b}-{c}", map[string]string{"a": "{b}", "b": "x"}); got != "{b}-x-{c}" {
		t.Errorf("Fill: %q", got)
	}
	// Every expectation in the table suite's plan parses.
	for _, c := range file.Plan.Plan.Cases {
		for i, s := range c.Steps {
			if _, err := storeplan.ParseExpect(s.Expect); err != nil {
				t.Errorf("%s step %d: %v", c.ID, i+1, err)
			}
		}
	}
}

func TestFindings(t *testing.T) {
	var file struct {
		Verdicts []struct {
			Kind        string   `json:"kind"`
			Level       string   `json:"level"`
			Without     string   `json:"without"`
			Assumptions []string `json:"assumptions"`
			Count       *struct {
				Rows    int64 `json:"rows"`
				Failing int64 `json:"failing"`
			} `json:"count"`
			Verdict string `json:"verdict"`
		} `json:"verdicts"`
		Findings findings.File     `json:"findings"`
		Counts   findings.Counts   `json:"counts"`
		Expect   map[string]string `json:"expect"`
	}
	load(t, "findings.json", &file)
	for i, c := range file.Verdicts {
		f := findings.Finding{Kind: c.Kind, Level: c.Level, Without: c.Without}
		for _, st := range c.Assumptions {
			f.Assumptions = append(f.Assumptions, findings.Assumption{State: st})
		}
		var cnt *findings.Count
		if c.Count != nil {
			cnt = &findings.Count{Rows: c.Count.Rows, Failing: c.Count.Failing}
		}
		if got := findings.Verdict(f, cnt); got != c.Verdict {
			t.Errorf("verdict case %d (%+v): got %s, want %s", i, c, got, c.Verdict)
		}
	}
	for _, f := range file.Findings.Findings {
		if got := findings.Verdict(f, nil); got != f.Verdict {
			t.Errorf("%s with no count: got %s, want %s", f.ID, got, f.Verdict)
		}
		if got := findings.Verdict(f, file.Counts.Lookup(f.ID)); got != file.Expect[f.ID] {
			t.Errorf("%s on %s: got %s, want %s", f.ID, file.Counts.Database, got, file.Expect[f.ID])
		}
	}
}

func TestStoreFacets(t *testing.T) {
	var file struct {
		Facets storefacets.Facets `json:"facets"`
		Issues struct {
			Facets storefacets.Facets `json:"facets"`
			Expect []string           `json:"expect"`
		} `json:"issues"`
		Classify []struct {
			Statement string          `json:"statement"`
			Store     string          `json:"store"`
			Major     int             `json:"major"`
			Expect    json.RawMessage `json:"expect"`
		} `json:"classify"`
		Imports []struct {
			ID      string          `json:"id"`
			Tool    string          `json:"tool"`
			Version string          `json:"version"`
			Files   []string        `json:"files"`
			Report  json.RawMessage `json:"report"`
			Expect  json.RawMessage `json:"expect"`
		} `json:"imports"`
	}
	load(t, "store-facets.json", &file)
	if got := file.Issues.Facets.Issues(); !reflect.DeepEqual(got, file.Issues.Expect) {
		t.Errorf("issues: got %v, want %v", got, file.Issues.Expect)
	}
	if got := file.Facets.Issues(); len(got) != 0 {
		t.Errorf("the cases' facets have issues: %v", got)
	}
	for _, c := range file.Classify {
		var want any
		_ = json.Unmarshal(c.Expect, &want)
		if got := toJSONMap(t, file.Facets.Classify(c.Store, c.Major, c.Statement)); !reflect.DeepEqual(got, want) {
			t.Errorf("classify %q: got %v, want %v", c.Statement, got, want)
		}
	}
	for _, c := range file.Imports {
		l, ok := file.Facets.Linter(c.Tool)
		if !ok {
			t.Fatalf("%s: no linter %s", c.ID, c.Tool)
		}
		var got any
		fds, err := l.ReadReport(c.Report)
		if err != nil {
			got = map[string]any{"error": err.Error()}
		} else {
			rep, unmapped := file.Facets.Claims(l, c.Version, c.Tool+" "+c.Version, c.Files, fds)
			got = toJSONMap(t, map[string]any{"findings": fds, "report": rep, "unmapped": unmapped,
				"statementFindings": file.Facets.StatementFindings(l, c.Version, fds)})
		}
		var want any
		_ = json.Unmarshal(c.Expect, &want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("import %s:\n got  %v\n want %v", c.ID, got, want)
		}
	}
}

func TestGuards(t *testing.T) {
	var file struct {
		Cases []struct {
			ID        string          `json:"id"`
			Functions []guard.Func    `json:"functions"`
			Expect    []guard.Finding `json:"expect"`
		} `json:"cases"`
	}
	load(t, "guards.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no guard cases")
	}
	for _, c := range file.Cases {
		got := guard.Check(c.Functions)
		if got == nil {
			got = []guard.Finding{}
		}
		if !reflect.DeepEqual(got, c.Expect) {
			t.Errorf("%s: got %+v, want %+v", c.ID, got, c.Expect)
		}
	}
}
