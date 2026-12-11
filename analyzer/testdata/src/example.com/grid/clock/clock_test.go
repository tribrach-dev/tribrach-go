package clock

import (
	"testing"
	"time"
)

// Tests swap the clock; that doesn't make timeNow shared state in the
// code under test.
func TestOpenViaPkgVar(t *testing.T) {
	timeNow = func() time.Time { return time.Unix(0, 0) }
	if !OpenViaPkgVar(Booking{Ends: time.Unix(1, 0)}) {
		t.Fatal("closed")
	}
}
