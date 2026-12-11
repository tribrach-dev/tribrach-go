// Package random is the randomness row of the stress grid (TRG0302).
// Markers as in ../clock; a false-alarm: line marks a report that is wrong.
package random

import (
	crand "crypto/rand"
	"hash/maphash"
	"io"
	mrand "math/rand"
	rand2 "math/rand/v2"
)

// grid: math/rand
//
//tribrach:pure
func Roll() int {
	return mrand.Intn(6) // want "TRG0302 Roll uses math/rand.Intn"
}

// grid: math/rand (clean twin)
//
//tribrach:pure
func RollGiven(r int) int { return r % 6 }

// grid: math/rand/v2
//
//tribrach:pure
func RollV2() int {
	return rand2.IntN(6) // want "TRG0302 RollV2 uses math/rand/v2.IntN"
}

// grid: seeded generator passed in
//
// A generator built from a seed the caller passes is deterministic.
//
//tribrach:pure
func RollSeeded(seed int64) int {
	// false-alarm: a seeded generator is deterministic, but all of math/rand is listed
	return mrand.New(mrand.NewSource(seed)).Intn(6) // want "TRG0302 RollSeeded uses math/rand.New;" "TRG0302 RollSeeded uses math/rand.NewSource" "TRG0302 RollSeeded uses \\(\\*math/rand.Rand\\).Intn"
}

// grid: hash with a random seed
//
// maphash seeds itself randomly, so the same input hashes differently
// in each process.
//
//tribrach:pure
func Bucket(s string) uint64 {
	return maphash.String(maphash.MakeSeed(), s) // gap: maphash.MakeSeed is random
}

// grid: hash with a random seed (clean twin)
//
//tribrach:pure
func BucketGiven(seed maphash.Seed, s string) uint64 { return maphash.String(seed, s) }

// rander is set once from crypto/rand and never written.
var rander = crand.Reader

// grid: package variable holding a random source
//
//tribrach:pure
func Token() []byte {
	b := make([]byte, 16)
	io.ReadFull(rander, b) // want "TRG0302 Token uses crypto/rand.Reader \\(through example.com/grid/random.rander\\)" "TRG0304 Token uses the package variable example.com/grid/random.rander"
	return b
}

// TokenFrom is pure given a pure reader.
//
// grid: random source passed in (clean twin)
//
//tribrach:pure
func TokenFrom(r io.Reader) []byte { // want TokenFrom:"pure"
	b := make([]byte, 16)
	io.ReadFull(r, b)
	return b
}

// grid: random source passed at the call site
func NewToken() []byte { // want NewToken:"effect TRG0302 crypto/rand.Reader \\(through example.com/grid/random.rander\\)"
	return TokenFrom(rander) // want "TRG0302 TokenFrom is pure, but is passed example.com/grid/random.rander, which uses crypto/rand.Reader"
}
