// Package clock is the clock row of the analyzer's stress grid (TRG0301).
//
// Each case is a function marked //tribrach:pure that reaches the clock one
// way (its "column"), next to a clean twin that takes the time as an
// argument instead. The line markers are the answer key:
//
//   - a want comment: the analyzer reports this (checked by analysistest)
//   - a gap: comment: the analyzer should report this but doesn't yet; once
//     it does, analysistest fails until the marker becomes a want
//   - no marker: clean, the analyzer must report nothing
//
// The grid: line in each doc comment names the column for the coverage
// table in analyzer/GRID.md.
package clock

import (
	"time"

	"example.com/grid/clockutil"
)

// Booking is a neutral record with a time window.
type Booking struct {
	Starts, Ends time.Time
}

// grid: direct
//
//tribrach:pure
func OpenDirect(b Booking) bool {
	return time.Now().Before(b.Ends) // want "TRG0301 OpenDirect uses time.Now"
}

// grid: direct (clean twin)
//
//tribrach:pure
func OpenGiven(b Booking, now time.Time) bool { return now.Before(b.Ends) }

// grid: other clock functions
//
//tribrach:pure
func Elapsed(b Booking) time.Duration {
	return time.Since(b.Starts) // want "TRG0301 Elapsed uses time.Since"
}

// grid: other clock functions (clean twin)
//
//tribrach:pure
func ElapsedAt(b Booking, now time.Time) time.Duration { return now.Sub(b.Starts) }

// grid: chained call
//
//tribrach:pure
func OpenUTC(b Booking) bool {
	return time.Now().UTC().Before(b.Ends) // want "TRG0301 OpenUTC uses time.Now"
}

// grid: closure
//
//tribrach:pure
func OpenClosure(b Booking) bool {
	now := func() time.Time { return time.Now() } // want "TRG0301 OpenClosure uses time.Now"
	return now().Before(b.Ends)
}

// grid: closure (clean twin)
//
//tribrach:pure
func OpenClosureGiven(b Booking, now time.Time) bool {
	before := func(t time.Time) bool { return now.Before(t) }
	return before(b.Ends)
}

// grid: defer
//
//tribrach:pure
func OpenDefer(b Booking) (open bool) {
	defer func() { open = open && time.Now().Before(b.Ends) }() // want "TRG0301 OpenDefer uses time.Now"
	return b.Starts.Before(b.Ends)
}

// grid: function value
//
//tribrach:pure
func OpenViaValue(b Booking) bool {
	f := time.Now // gap: a function value is called, not time.Now itself
	return f().Before(b.Ends)
}

// grid: function value as argument
//
//tribrach:pure
func OpenViaArg(b Booking) bool {
	return before(time.Now, b.Ends) // gap: time.Now is passed, not called
}

//tribrach:pure
func before(now func() time.Time, t time.Time) bool { return now().Before(t) }

// grid: function value as argument (clean twin)
//
//tribrach:pure
func OpenViaArgGiven(b Booking, now time.Time) bool {
	return before(func() time.Time { return now }, b.Ends)
}

// Clock is an injected clock.
type Clock interface{ Now() time.Time }

// grid: interface
//
// Interface methods are trusted today: the caller chose the implementation.
//
//tribrach:pure
func OpenViaIface(b Booking, c Clock) bool {
	return c.Now().Before(b.Ends) // gap: an interface method may read the clock
}

// Service holds an injected clock function, a common Go pattern.
type Service struct{ now func() time.Time }

// grid: struct field function
//
//tribrach:pure
func (s Service) Open(b Booking) bool {
	return s.now().Before(b.Ends) // gap: a struct field holding a function
}

// grid: generic helper
//
//tribrach:pure
func OpenGeneric(b Booking) bool {
	return stampOf(b).Before(b.Ends) // want "TRG0307 OpenGeneric uses example.com/grid/clock.stampOf"
}

func stampOf[T any](T) time.Time { return time.Now() }

// grid: generic helper (clean twin)
//
//tribrach:pure
func OpenGenericGiven(b Booking, now time.Time) bool { return id(now).Before(b.Ends) }

//tribrach:pure
func id[T any](x T) T { return x }

// grid: unmarked helper, same package
//
//tribrach:pure
func OpenHelper(b Booking) bool {
	return today().Before(b.Ends) // want "TRG0307 OpenHelper uses example.com/grid/clock.today"
}

func today() time.Time { return time.Now() }

// grid: other package
//
//tribrach:pure
func OpenOtherPkg(b Booking) bool {
	return clockutil.Today().Before(b.Ends) // gap: helpers in other packages aren't followed
}

// grid: other package (clean twin)
//
// clockutil.Midnight is pure but unmarked; a fix must not flag it.
//
//tribrach:pure
func OpenOtherPkgGiven(b Booking, now time.Time) bool {
	return clockutil.Midnight(now).Before(b.Ends)
}

var started = time.Now()

// grid: package variable set from the clock
//
//tribrach:pure
func OpenSinceStart(b Booking) bool {
	return started.Before(b.Ends) // want "TRG0304 OpenSinceStart uses the package variable example.com/grid/clock.started"
}

// fakeClock is a user type whose method is named Now.
type fakeClock struct{ t time.Time }

//tribrach:pure
func (f fakeClock) Now() time.Time { return f.t }

// grid: shadowed name
//
// A local named time with a method named Now is not the clock.
//
//tribrach:pure
func OpenShadowed(b Booking, at time.Time) bool {
	time := fakeClock{at}
	return time.Now().Before(b.Ends)
}

// grid: until a time
//
//tribrach:pure
func UntilStart(b Booking) time.Duration {
	return time.Until(b.Starts) // want "TRG0301 UntilStart uses time.Until"
}

// IsOpenNow reads the clock; unmarked.
func (b Booking) IsOpenNow() bool { return time.Now().Before(b.Ends) }

// grid: method on a value
//
//tribrach:pure
func OpenMethod(b Booking) bool {
	return b.IsOpenNow() // want "TRG0307 OpenMethod uses \\(example.com/grid/clock.Booking\\).IsOpenNow"
}
