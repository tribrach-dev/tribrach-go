// Package state is the shared-state row of the stress grid (TRG0304).
// Markers as in ../clock; a false-alarm: line marks a report that is wrong.
package state

import (
	"encoding/binary"
	"math/big"
	"sync"
)

var total int

var rates = map[string]int{"standard": 3}

const fee = 2

var once sync.Once

// grid: package variable write
//
//tribrach:pure
func Add(n int) int {
	total += n // want "TRG0304 Add uses the package variable example.com/grid/state.total"
	return n
}

// grid: package variable read
//
//tribrach:pure
func Total() int {
	return total // want "TRG0304 Total uses the package variable example.com/grid/state.total"
}

// grid: constant (clean twin)
//
//tribrach:pure
func WithFee(n int) int { return n + fee }

// grid: read-only lookup table
//
// The table is never written or passed on after init, but Go can't
// declare it constant, so the read is reported until core #136 lets it
// be recorded as an assumption backed by a test.
//
//tribrach:pure
func Rate(kind string) int {
	// false-alarm: an assumed constant Go can't declare (core #136)
	return rates[kind] // want "TRG0304 Rate uses the package variable example.com/grid/state.rates"
}

// grid: table passed in (clean twin)
//
//tribrach:pure
func RateIn(table map[string]int, kind string) int { return table[kind] }

// grid: write through a pointer parameter
//
// The caller's value changes: an effect the model can't see.
//
//tribrach:pure
func Reset(n *int) int {
	*n = 0 // gap: writing through a pointer parameter
	return 0
}

// grid: write through a pointer parameter (clean twin)
//
//tribrach:pure
func Reset2(n int) int { return 0 * n }

// grid: write to a slice parameter
//
//tribrach:pure
func Zero(xs []int) []int {
	for i := range xs {
		xs[i] = 0 // gap: the caller's backing array changes
	}
	return xs
}

// grid: write to a slice parameter (clean twin)
//
//tribrach:pure
func Zeroed(xs []int) []int { return make([]int, len(xs)) }

// grid: unmarked helper that writes state
//
//tribrach:pure
func AddVia(n int) int {
	return bump(n) // want "TRG0307 AddVia uses example.com/grid/state.bump"
}

func bump(n int) int { total += n; return total } // want bump:"effect TRG0304 the package variable example.com/grid/state.total"

// grid: sync.Once
//
//tribrach:pure
func Init() int {
	once.Do(func() {}) // want "TRG0304 Init uses the package variable example.com/grid/state.once" "TRG0305 Init uses \\(\\*sync.Once\\).Do"
	return 0
}

var limits = map[string]int{"standard": 10}

// Limits hands the table out, so anyone may change it.
func Limits() map[string]int { return limits }

// grid: table that escapes
//
//tribrach:pure
func Limit(kind string) int {
	return limits[kind] // want "TRG0304 Limit uses the package variable example.com/grid/state.limits"
}

var codes = [4]byte{'a', 'b', 'c', 'd'}

// grid: array table
//
//tribrach:pure
func Code(i int) byte {
	// false-alarm: an assumed constant Go can't declare (core #136)
	return codes[i%4] // want "TRG0304 Code uses the package variable example.com/grid/state.codes"
}

// grid: standard library constant variable
//
//tribrach:pure
func Word(b []byte) uint16 {
	// false-alarm: an assumed constant Go can't declare (core #136)
	return binary.BigEndian.Uint16(b) // want "TRG0304 Word uses the package variable encoding/binary.BigEndian"
}

var one = big.NewInt(1)

// grid: shared pointer constant
//
//tribrach:pure
func IsOne(n *big.Int) bool {
	// false-alarm: one is never changed, but a pointer passed on could be
	return n.Cmp(one) == 0 // want "TRG0304 IsOne uses the package variable example.com/grid/state.one"
}
