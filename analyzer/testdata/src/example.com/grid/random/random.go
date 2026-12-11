// Package random is the randomness row of the stress grid (TRG0302).
// Markers as in ../clock; a false-alarm: line marks a report that is wrong.
package random

import (
	"hash/maphash"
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
