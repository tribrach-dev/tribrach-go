// Package clockutil is a helper package that a pure function in another
// package calls. It has no Tribrach directives of its own.
package clockutil

import "time"

// Today reads the clock.
func Today() time.Time { return time.Now().Truncate(24 * time.Hour) } // want Today:"effect TRG0301 time.Now"

// Midnight is pure: it only rounds the time it is given.
func Midnight(t time.Time) time.Time { return t.Truncate(24 * time.Hour) }

// Now is the clock, held in a variable nobody reassigns.
var Now = time.Now // want Now:"const" Now:"effect TRG0301 time.Now \\(through example.com/grid/clockutil.Now\\)"

// Days is a lookup table nobody writes.
var Days = [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"} // want Days:"const"
