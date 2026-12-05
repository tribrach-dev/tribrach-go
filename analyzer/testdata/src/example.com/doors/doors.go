// Package doors reads servers on behalf of callers.
package doors

import (
	"example.com/access"
	"example.com/registry"
)

type caller struct{ grant, pin map[string]bool }

// canSee reads the caller's state and applies the linked decision.
func canSee(c caller, name string) bool { // want canSee:"reaches Access.visible"
	return access.Visible(c.grant[name], c.pin[name])
}

func filter(c caller, names []string) []string { // want filter:"reaches Access.visible"
	var out []string
	for _, n := range names {
		if canSee(c, n) {
			out = append(out, n)
		}
	}
	return out
}

// RestServers applies the rule through two helpers.
func RestServers(r *registry.Registry, c caller) []string { // want RestServers:"reaches Access.visible"
	return filter(c, r.Servers())
}

// RestStatus forgot it.
func RestStatus(r *registry.Registry, c caller) int {
	return len(r.Servers()) // want `TRG1201 RestStatus reads Registry.Servers, which is guarded by Access.visible, but never applies it`
}

// McpSearch goes through the wrapper and filters.
func McpSearch(r *registry.Registry, c caller, q string) []string { // want McpSearch:"reaches Access.visible"
	return filter(c, r.Search(q))
}

// McpLexical returns hits unfiltered; the owner decided this.
//
//tribrach:exempt Access.visible
func McpLexical(r *registry.Registry, q string) []string {
	return r.Search(q)
}

// Health is exempt from a rule it never touches.
//
//tribrach:exempt Access.visible
func Health(c caller) bool { // want `TRG1203 Health is exempt from Access.visible but calls no source guarded by it` Health:"reaches Access.visible"
	return canSee(c, "x")
}
