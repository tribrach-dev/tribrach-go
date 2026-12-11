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
	f := time.Now // want "TRG0301 OpenViaValue uses time.Now"
	return f().Before(b.Ends)
}

// grid: function value as argument
//
//tribrach:pure
func OpenViaArg(b Booking) bool {
	return before(time.Now, b.Ends) // want "TRG0301 OpenViaArg uses time.Now"
}

//tribrach:pure
func before(now func() time.Time, t time.Time) bool { return now().Before(t) } // want before:"pure"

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
// Inside a pure function an interface method is trusted; every call site
// is checked instead (below).
//
//tribrach:pure
func OpenViaIface(b Booking, c Clock) bool { // want OpenViaIface:"pure"
	return c.Now().Before(b.Ends) // trusted: checked where OpenViaIface is called
}

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() } // want Now:"effect TRG0301 time.Now"

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// grid: interface, at the call site
func CheckOut(b Booking) bool {
	return OpenViaIface(b, wallClock{}) // want "TRG0301 OpenViaIface is pure, but is passed wallClock \\(its Now method\\), which uses time.Now"
}

// grid: interface, at the call site (clean twin)
func CheckOutAt(b Booking, at time.Time) bool { return OpenViaIface(b, fixedClock{at}) }

// grid: interface, unknown value at the call site
//
// The concrete clock isn't known here, so it is trusted; its own callers
// are where it gets decided.
func CheckOutWith(b Booking, c Clock) bool {
	return OpenViaIface(b, c) // trusted: the value's type isn't known here
}

// grid: function value, at the call site
func Schedule(b Booking) bool { // want Schedule:"effect TRG0301 time.Now"
	return before(time.Now, b.Ends) // want "TRG0301 before is pure, but is passed time.Now; the model has no clock"
}

// grid: function value, at the call site (clean twin)
func ScheduleAt(b Booking, at time.Time) bool {
	return before(func() time.Time { return at }, b.Ends)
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

func stampOf[T any](T) time.Time { return time.Now() } // want stampOf:"effect TRG0301 time.Now"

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

func today() time.Time { return time.Now() } // want today:"effect TRG0301 time.Now"

// grid: other package
//
//tribrach:pure
func OpenOtherPkg(b Booking) bool {
	return clockutil.Today().Before(b.Ends) // want "TRG0301 OpenOtherPkg uses time.Now \\(through example.com/grid/clockutil.Today\\)"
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
	return started.Before(b.Ends) // want "TRG0301 OpenSinceStart uses time.Now \\(through example.com/grid/clock.started\\)" "TRG0304 OpenSinceStart uses the package variable example.com/grid/clock.started"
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
func (b Booking) IsOpenNow() bool { return time.Now().Before(b.Ends) } // want IsOpenNow:"effect TRG0301 time.Now"

// grid: method on a value
//
//tribrach:pure
func OpenMethod(b Booking) bool {
	return b.IsOpenNow() // want "TRG0307 OpenMethod uses \\(example.com/grid/clock.Booking\\).IsOpenNow"
}

// timeNow is never written outside tests (clock_test.go swaps it), and it
// holds the clock.
var timeNow = time.Now

// grid: package function variable
//
//tribrach:pure
func OpenViaPkgVar(b Booking) bool {
	return timeNow().Before(b.Ends) // want "TRG0301 OpenViaPkgVar uses time.Now \\(through example.com/grid/clock.timeNow\\)" "TRG0304 OpenViaPkgVar uses the package variable example.com/grid/clock.timeNow"
}

// hook is written by setHook, so it is shared state as well as the clock.
var hook = time.Now

func setHook(f func() time.Time) { hook = f } // want setHook:"effect TRG0304 the package variable example.com/grid/clock.hook"

// grid: package function variable that is reassigned
//
//tribrach:pure
func OpenViaHook(b Booking) bool {
	return hook().Before(b.Ends) // want "TRG0301 OpenViaHook uses time.Now \\(through example.com/grid/clock.hook\\)" "TRG0304 OpenViaHook uses the package variable example.com/grid/clock.hook"
}

// grid: other package's function variable
//
//tribrach:pure
func OpenViaOtherPkgVar(b Booking) bool {
	return clockutil.Now().Before(b.Ends) // want "TRG0301 OpenViaOtherPkgVar uses time.Now \\(through example.com/grid/clockutil.Now\\)" "TRG0304 OpenViaOtherPkgVar uses the package variable example.com/grid/clockutil.Now"
}

// grid: other package's constant table
//
//tribrach:pure
func DayName(b Booking) string {
	// false-alarm: an assumed constant Go can't declare (core #136)
	return clockutil.Days[b.Ends.Weekday()] // want "TRG0304 DayName uses the package variable example.com/grid/clockutil.Days"
}

// grid: method named like a clock function (clean twin)
//
// (time.Time).After compares two times; only the function time.After
// reads the clock.
//
//tribrach:pure
func StartedBy(b Booking, now time.Time) bool { return now.After(b.Starts) }
