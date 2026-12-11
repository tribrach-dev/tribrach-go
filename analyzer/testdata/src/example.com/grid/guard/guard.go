// Package guard is the "one rule, every path" row of the stress grid
// (TRG1201): every function that reads data guarded by Access.visible must
// apply that rule. The source is registry.Registry.Servers; the rule is
// access.Visible. Markers as in ../grid/clock.
//
// The check is reachability through static calls: a function passes if it
// reaches the rule's linked function at all, not on every path.
package guard

import (
	"example.com/access"
	"example.com/registry"
)

type caller struct {
	grant, pin map[string]bool
	admin      bool
}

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

// grid: forgets the rule
func Count(r *registry.Registry) int {
	return len(r.Servers()) // want `TRG1201 Count reads Registry.Servers, which is guarded by Access.visible, but never applies it`
}

// grid: forgets the rule (clean twin)
func CountVisible(r *registry.Registry, c caller) int { // want CountVisible:"reaches Access.visible"
	return len(filter(c, r.Servers()))
}

// grid: inside a closure
func Lazy(r *registry.Registry) func() []string {
	return func() []string {
		return r.Servers() // want `TRG1201 Lazy reads Registry.Servers, which is guarded by Access.visible, but never applies it`
	}
}

// grid: in a goroutine
func Prefetch(r *registry.Registry, out chan<- []string) { // want Prefetch:"effect TRG0305 a goroutine"
	go func() { out <- r.Servers() }() // want `TRG1201 Prefetch reads Registry.Servers, which is guarded by Access.visible, but never applies it`
}

// grid: early return skips the rule on one path
func List(r *registry.Registry, c caller) []string { // want List:"reaches Access.visible"
	if c.admin {
		return r.Servers() // gap: one path skips the rule; the check is reachability, not every path
	}
	return filter(c, r.Servers())
}

// grid: early return (clean twin)
//
// An admin bypass the owner decided on is written as its own exempt
// function, so the decision is visible.
func ListAll(r *registry.Registry, c caller) []string { // want ListAll:"reaches Access.visible"
	if c.admin {
		return adminList(r)
	}
	return filter(c, r.Servers())
}

//tribrach:exempt Access.visible
func adminList(r *registry.Registry) []string {
	return r.Servers() // trusted: exempt, the owner's recorded decision
}

// grid: the rule's answer is ignored
func Ignored(r *registry.Registry, c caller) []string { // want Ignored:"reaches Access.visible"
	_ = canSee(c, "any")
	return r.Servers() // gap: the rule is called but its answer isn't used
}

// grid: method value
func ViaValue(r *registry.Registry) []string {
	f := r.Servers
	return f() // gap: a method value is called, not Registry.Servers itself
}

type lister interface{ Servers() []string }

// grid: interface
func ViaIface(l lister) []string {
	return l.Servers() // gap: interface calls aren't followed
}

// grid: interface, at the call site
func ViaIfaceRegistry(r *registry.Registry) []string {
	return ViaIface(r) // gap: passing the guarded source as an interface isn't checked
}
