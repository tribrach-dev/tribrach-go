// Package storeplan reads Tribrach run plans (tribrach.store-plan.v1) and
// store dialects (tribrach.store-dialect.v1), runs a plan against a store
// through a small driver interface, writes what it saw
// (tribrach.store-run.v1), and reads a run back as Tribrach.StorePlan
// does: one outcome per case and the evidence claim.
//
// The package has no database code. Drivers for particular stores live in
// their own modules (store/postgres), so this module stays free of
// database dependencies.
package storeplan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Plan is a tribrach.store-plan.v1 document.
type Plan struct {
	Format  string    `json:"format"`
	Store   string    `json:"store"`
	Dialect string    `json:"dialect"`
	Servers string    `json:"servers"`
	Source  string    `json:"source,omitempty"`
	Claim   ClaimSpec `json:"claim"`
	Setup   []string  `json:"setup"`
	Cases   []Case    `json:"cases"`
}

// ClaimSpec is the claim a run of the plan supports.
type ClaimSpec struct {
	Section   string `json:"section"`
	Subject   string `json:"subject"`
	Statement string `json:"statement"`
}

// Case is one case: its sessions and steps.
type Case struct {
	ID       string   `json:"id"`
	About    string   `json:"about"`
	Sessions []string `json:"sessions"`
	Steps    []Step   `json:"steps"`
}

// Step is one action on a session and what must happen. Exactly one of
// SQL, Await, Begin, Commit, Rollback and Probe is set.
type Step struct {
	Session  string            `json:"session"`
	SQL      *string           `json:"sql,omitempty"`
	Params   []json.RawMessage `json:"params,omitempty"`
	Await    bool              `json:"await,omitempty"`
	Begin    bool              `json:"begin,omitempty"`
	Commit   bool              `json:"commit,omitempty"`
	Rollback bool              `json:"rollback,omitempty"`
	Probe    string            `json:"probe,omitempty"`
	Args     []json.RawMessage `json:"args,omitempty"`
	Expect   json.RawMessage   `json:"expect"`
}

// Expect is a step's expectation, decoded.
type Expect struct {
	Ok         bool
	Refused    bool
	Code       string
	Constraint string // empty: the store names no constraint
	BlocksMs   int
	Rows       []json.RawMessage
	HasRows    bool
	Value      json.RawMessage
	HasValue   bool
}

// ParseExpect decodes a step's expectation.
func ParseExpect(raw json.RawMessage) (Expect, error) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if s == "ok" {
			return Expect{Ok: true}, nil
		}
		return Expect{}, fmt.Errorf("unknown expectation %q", s)
	}
	var o struct {
		Refused    json.RawMessage   `json:"refused"`
		Code       string            `json:"code"`
		Constraint string            `json:"constraint"`
		Blocks     *int              `json:"blocks"`
		Rows       []json.RawMessage `json:"rows"`
		Value      json.RawMessage   `json:"value"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return Expect{}, err
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	switch {
	case o.Refused != nil:
		return Expect{Refused: true, Code: o.Code, Constraint: o.Constraint}, nil
	case o.Blocks != nil:
		return Expect{BlocksMs: *o.Blocks}, nil
	case m["rows"] != nil:
		return Expect{Rows: o.Rows, HasRows: true}, nil
	case m["value"] != nil:
		return Expect{Value: o.Value, HasValue: true}, nil
	}
	return Expect{}, fmt.Errorf("unknown expectation %s", raw)
}

// Observed is what a runner saw at one step.
type Observed struct {
	Kind       string // ok, blocked, refused, rows, value, failed
	Code       string
	Constraint string
	Rows       []json.RawMessage
	Value      json.RawMessage
	Message    string
}

func Ok() Observed               { return Observed{Kind: "ok"} }
func Blocked() Observed          { return Observed{Kind: "blocked"} }
func Failed(msg string) Observed { return Observed{Kind: "failed", Message: msg} }
func Refused(code, constraint string) Observed {
	return Observed{Kind: "refused", Code: code, Constraint: constraint}
}

// MarshalJSON writes an observation as tribrach.store-run.v1 does.
func (o Observed) MarshalJSON() ([]byte, error) {
	switch o.Kind {
	case "ok", "blocked":
		return json.Marshal(o.Kind)
	case "refused":
		r := map[string]string{"code": o.Code}
		if o.Constraint != "" {
			r["constraint"] = o.Constraint
		}
		return json.Marshal(map[string]any{"refused": r})
	case "rows":
		rows := o.Rows
		if rows == nil {
			rows = []json.RawMessage{}
		}
		return json.Marshal(map[string]any{"rows": rows})
	case "value":
		return json.Marshal(map[string]any{"value": o.Value})
	case "failed":
		return json.Marshal(map[string]string{"failed": o.Message})
	}
	return nil, fmt.Errorf("unknown observation %q", o.Kind)
}

// UnmarshalJSON reads an observation.
func (o *Observed) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) == nil {
		if s != "ok" && s != "blocked" {
			return fmt.Errorf("unknown observation %q", s)
		}
		*o = Observed{Kind: s}
		return nil
	}
	var m struct {
		Refused *struct {
			Code       string `json:"code"`
			Constraint string `json:"constraint"`
		} `json:"refused"`
		Rows   []json.RawMessage `json:"rows"`
		Value  json.RawMessage   `json:"value"`
		Failed *string           `json:"failed"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(data, &keys)
	switch {
	case m.Refused != nil:
		*o = Refused(m.Refused.Code, m.Refused.Constraint)
	case keys["rows"] != nil:
		*o = Observed{Kind: "rows", Rows: m.Rows}
	case keys["value"] != nil:
		*o = Observed{Kind: "value", Value: m.Value}
	case m.Failed != nil:
		*o = Failed(*m.Failed)
	default:
		return fmt.Errorf("unknown observation %s", data)
	}
	return nil
}

// Run is a tribrach.store-run.v1 document.
type Run struct {
	Format string    `json:"format"`
	Server string    `json:"server"`
	Cases  []RunCase `json:"cases"`
}

// RunCase is what a runner saw in one case, one observation per step it
// ran, stopping at the first that disagrees with the plan.
type RunCase struct {
	ID       string     `json:"id"`
	Observed []Observed `json:"observed"`
}

// Agrees reports whether an observation is what a step expects.
func Agrees(e Expect, o Observed) bool {
	switch {
	case e.Ok:
		return o.Kind == "ok"
	case e.BlocksMs > 0:
		return o.Kind == "blocked"
	case e.Refused:
		return o.Kind == "refused" && o.Code == e.Code && o.Constraint == e.Constraint
	case e.HasRows:
		if o.Kind != "rows" || len(o.Rows) != len(e.Rows) {
			return false
		}
		for i := range e.Rows {
			if !SameJSON(e.Rows[i], o.Rows[i]) {
				return false
			}
		}
		return true
	case e.HasValue:
		return o.Kind == "value" && SameJSON(e.Value, o.Value)
	}
	return false
}

// SameJSON reports whether two JSON texts are the same value.
func SameJSON(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return compact(x) == compact(y)
}

// compact renders JSON with sorted keys and no spaces, as core's traces do.
func compact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

func compactRaw(raw []byte) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	return compact(v)
}

// Outcome is what core reads from one case of a run.
type Outcome struct {
	Case    string          `json:"case"`
	Outcome string          `json:"outcome"` // ok, differs, error
	Step    int             `json:"step,omitempty"`
	Want    json.RawMessage `json:"want,omitempty"`
	Got     *Observed       `json:"got,omitempty"`
	Message string          `json:"message,omitempty"`
}

// MarshalJSON writes step 0 (a case not run) too.
func (o Outcome) MarshalJSON() ([]byte, error) {
	m := map[string]any{"case": o.Case, "outcome": o.Outcome}
	if o.Outcome != "ok" {
		m["step"] = o.Step
	}
	if o.Outcome == "differs" {
		m["want"] = o.Want
		m["got"] = o.Got
	}
	if o.Outcome == "error" {
		m["message"] = o.Message
	}
	return json.Marshal(m)
}

func (o Outcome) render() string {
	switch o.Outcome {
	case "ok":
		return o.Case + ": ok"
	case "differs":
		got, _ := json.Marshal(o.Got)
		return fmt.Sprintf("%s: step %d wanted %s, got %s", o.Case, o.Step, compactRaw(o.Want), compactRaw(got))
	}
	return fmt.Sprintf("%s: step %d failed: %s", o.Case, o.Step, o.Message)
}

// CaseOutcome walks a case's steps from 1: the first failed observation is
// an error, the first disagreement differs, a missing observation is an
// error.
func CaseOutcome(c Case, observed []Observed) (Outcome, error) {
	for i, s := range c.Steps {
		n := i + 1
		if i >= len(observed) {
			return Outcome{Case: c.ID, Outcome: "error", Step: n, Message: "no observation"}, nil
		}
		o := observed[i]
		if o.Kind == "failed" {
			return Outcome{Case: c.ID, Outcome: "error", Step: n, Message: o.Message}, nil
		}
		e, err := ParseExpect(s.Expect)
		if err != nil {
			return Outcome{}, fmt.Errorf("case %s step %d: %w", c.ID, n, err)
		}
		if !Agrees(e, o) {
			o := o
			return Outcome{Case: c.ID, Outcome: "differs", Step: n, Want: s.Expect, Got: &o}, nil
		}
	}
	return Outcome{Case: c.ID, Outcome: "ok"}, nil
}

// Outcomes is one outcome per plan case; a case not in the run is an error
// at step 0.
func Outcomes(p Plan, r Run) ([]Outcome, error) {
	seen := map[string][]Observed{}
	for _, c := range r.Cases {
		seen[c.ID] = c.Observed
	}
	var out []Outcome
	for _, c := range p.Cases {
		obs, ok := seen[c.ID]
		if !ok {
			out = append(out, Outcome{Case: c.ID, Outcome: "error", Step: 0, Message: "not run"})
			continue
		}
		o, err := CaseOutcome(c, obs)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// Claim is an evidence claim (tribrach.evidence.v1).
type Claim struct {
	Subject   string   `json:"subject"`
	Statement string   `json:"statement"`
	Level     string   `json:"level"`
	Source    string   `json:"source"`
	Scope     string   `json:"scope,omitempty"`
	Trace     []string `json:"trace,omitempty"`
}

// Evidence is the claim a run supports: refuted if any case differs,
// tested if every case is ok, otherwise unknown.
func Evidence(p Plan, r Run) (Claim, error) {
	os, err := Outcomes(p, r)
	if err != nil {
		return Claim{}, err
	}
	level, trace := "tested", []string(nil)
	for _, o := range os {
		if o.Outcome == "differs" {
			level = "refuted"
		}
	}
	for _, o := range os {
		if (level == "refuted" && o.Outcome == "differs") || (level != "refuted" && o.Outcome != "ok") {
			trace = append(trace, o.render())
			if level != "refuted" {
				level = "unknown"
			}
		}
	}
	return Claim{
		Subject: p.Claim.Subject, Statement: p.Claim.Statement, Level: level,
		Source: fmt.Sprintf("%s run plan (%s)", p.Store, p.Dialect),
		Scope:  fmt.Sprintf("%d cases on %s", len(p.Cases), r.Server), Trace: trace,
	}, nil
}
