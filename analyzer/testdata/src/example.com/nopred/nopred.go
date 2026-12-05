// Package nopred guards data with a rule nothing in Go applies.
package nopred

// Secrets returns credentials.
//
//tribrach:guard Secrets.masked
func Secrets() []string { return nil } // want `TRG1202 Secrets is guarded by Secrets.masked, but the manifest links Secrets.masked to no Go function` Secrets:"guard Secrets.masked"
