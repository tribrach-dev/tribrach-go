// Package registry is the source of the governed data.
package registry

type Registry struct{ names []string }

// Servers returns every configured server, before any caller's view.
//
//tribrach:guard Access.visible
func (r *Registry) Servers() []string { return r.names } // want Servers:"guard Access.visible"

// Search returns matching servers; a wrapper, so its callers are checked.
//
//tribrach:guard Access.visible
func (r *Registry) Search(q string) []string { // want Search:"guard Access.visible"
	var out []string
	for _, n := range r.Servers() {
		if n == q {
			out = append(out, n)
		}
	}
	return out
}
