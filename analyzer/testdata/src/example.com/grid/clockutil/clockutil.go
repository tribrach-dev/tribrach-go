// Package clockutil is a helper package that a pure function in another
// package calls. It has no Tribrach directives of its own.
package clockutil

import "time"

// Today reads the clock.
func Today() time.Time { return time.Now().Truncate(24 * time.Hour) } // want Today:"effect TRG0301 time.Now"

// Midnight is pure: it only rounds the time it is given.
func Midnight(t time.Time) time.Time { return t.Truncate(24 * time.Hour) }
