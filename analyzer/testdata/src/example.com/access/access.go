// Package access holds the decision a rule is about, printed or written to
// match Lean.
package access

// Visible reports whether a caller with this grant and pin sees a server.
//
//tribrach:link Access.visible
//tribrach:stamp 0123456789abcdef
func Visible(granted, pinned bool) bool { // want Visible:"reaches Access.visible"
	return granted && pinned
}
