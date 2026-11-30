package storeplan

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Dialect is the part of a tribrach.store-dialect.v1 document a runner
// needs: how the store names a not-null failure, which codes report a
// name rather than a constraint, and the probe queries.
type Dialect struct {
	Format string `json:"format"`
	Store  string `json:"store"`
	ID     string `json:"id"`
	Naming struct {
		NotNull string `json:"notNull"`
	} `json:"naming"`
	Errors []ErrorMap        `json:"errors"`
	Probes map[string]string `json:"probes"`
}

// ErrorMap is a code the store reports and the core refusal reason it
// means. Lookup false (it defaults to true) means the store names a table
// or column rather than a constraint.
type ErrorMap struct {
	Code   string `json:"code"`
	On     string `json:"on,omitempty"`
	Reason string `json:"reason"`
	Lookup *bool  `json:"lookup,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

// ReadDialect reads a dialect file.
func ReadDialect(path string) (Dialect, error) {
	var d Dialect
	data, err := os.ReadFile(path)
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return d, fmt.Errorf("%s: %w", path, err)
	}
	if d.Format != "tribrach.store-dialect.v1" {
		return d, fmt.Errorf("%s: expected tribrach.store-dialect.v1, got %q", path, d.Format)
	}
	return d, nil
}

// ReadPlan reads a plan file.
func ReadPlan(path string) (Plan, error) {
	var p Plan
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	if p.Format != "tribrach.store-plan.v1" {
		return p, fmt.Errorf("%s: expected tribrach.store-plan.v1, got %q", path, p.Format)
	}
	return p, nil
}

// Fill fills {key} placeholders in one pass, as core does; values are not
// scanned again and unknown keys stay as written.
func Fill(tmpl string, vals map[string]string) string {
	parts := strings.Split(tmpl, "{")
	var b strings.Builder
	b.WriteString(parts[0])
	for _, part := range parts[1:] {
		if k, rest, ok := strings.Cut(part, "}"); ok {
			if v, ok := vals[k]; ok {
				b.WriteString(v + rest)
				continue
			}
		}
		b.WriteString("{" + part)
	}
	return b.String()
}

// NotNullName is how the dialect names a not-null failure.
func (d Dialect) NotNullName(table, column string) string {
	return Fill(d.Naming.NotNull, map[string]string{"table": table, "column": column})
}

// ReportsName reports whether the store gives a name (an unknown table or
// column) rather than a constraint for this code.
func (d Dialect) ReportsName(code string) bool {
	for _, e := range d.Errors {
		if e.Code == code && e.Lookup != nil && !*e.Lookup {
			return true
		}
	}
	return false
}
