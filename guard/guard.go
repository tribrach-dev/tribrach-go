// Package guard is core's "one rule, every path" check over an abstract
// call graph (tribrach/tests/conformance/guards.json).
//
// A function marked //tribrach:guard X is a source of data rule X governs.
// Every function that calls a source directly must also reach a function
// linked to X (//tribrach:link X) through static calls, unless it is linked
// to X, guards X itself (a wrapper, whose callers are then checked) or is
// marked //tribrach:exempt X.
package guard

import "sort"

// Func is one function: what it links, guards and is exempt from, and the
// functions it calls statically.
type Func struct {
	Name   string   `json:"name"`
	Links  []string `json:"links,omitempty"`
	Guards []string `json:"guards,omitempty"`
	Exempt []string `json:"exempt,omitempty"`
	Calls  []string `json:"calls,omitempty"`
}

// Finding codes, as in the conformance file.
const (
	Unguarded    = "unguarded"
	NoPredicate  = "no-predicate"
	ExemptUnused = "exempt-unused"
)

// Finding is one problem.
type Finding struct {
	Code   string `json:"code"`
	Caller string `json:"caller,omitempty"`
	Source string `json:"source,omitempty"`
	Lean   string `json:"lean"`
}

// Reach returns, for each function, the Lean names linked by functions it
// reaches through static calls, its own link included. Calls to names not
// in fs are ignored.
func Reach(fs []Func) map[string]map[string]bool {
	by := map[string]Func{}
	for _, f := range fs {
		by[f.Name] = f
	}
	out := map[string]map[string]bool{}
	for _, f := range fs {
		seen := map[string]bool{}
		r := map[string]bool{}
		todo := []string{f.Name}
		for len(todo) > 0 {
			n := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			g, ok := by[n]
			if seen[n] || !ok {
				continue
			}
			seen[n] = true
			for _, x := range g.Links {
				r[x] = true
			}
			todo = append(todo, g.Calls...)
		}
		out[f.Name] = r
	}
	return out
}

// Check returns the findings, sorted by code, caller, source and lean.
func Check(fs []Func) []Finding {
	by := map[string]Func{}
	linked := map[string]bool{}
	guarded := map[string]bool{}
	for _, f := range fs {
		by[f.Name] = f
		for _, x := range f.Links {
			linked[x] = true
		}
		for _, x := range f.Guards {
			guarded[x] = true
		}
	}
	reach := Reach(fs)
	seen := map[Finding]bool{}
	var out []Finding
	add := func(f Finding) {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	for x := range guarded {
		if !linked[x] {
			add(Finding{Code: NoPredicate, Lean: x})
		}
	}
	for _, c := range fs {
		ok := map[string]bool{}
		for _, xs := range [][]string{c.Links, c.Guards, c.Exempt} {
			for _, x := range xs {
				ok[x] = true
			}
		}
		for _, n := range c.Calls {
			for x := range reach[n] {
				ok[x] = true
			}
		}
		called := map[string]bool{}
		for _, n := range c.Calls {
			for _, x := range by[n].Guards {
				called[x] = true
				if !ok[x] {
					add(Finding{Code: Unguarded, Caller: c.Name, Source: n, Lean: x})
				}
			}
		}
		for _, x := range c.Exempt {
			if !called[x] {
				add(Finding{Code: ExemptUnused, Caller: c.Name, Lean: x})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Caller != b.Caller {
			return a.Caller < b.Caller
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Lean < b.Lean
	})
	return out
}
